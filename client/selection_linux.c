#include "native_linux.h"
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>
#include "_cgo_export.h"

#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <X11/extensions/Xfixes.h>
#include <X11/extensions/XRes.h>
#include <glib.h>
#include <libxml/HTMLparser.h>
#include <string.h>
#include <unistd.h>

enum { MAX_BYTES = 128 * 1024, MAX_TARGETS = 128, JOB_TIMEOUT_MS = 1000 };

typedef enum { READ_TARGETS, READ_HTML, READ_TEXT } ReadPhase;

typedef struct {
    Window window, owner;
    Time time;
    guint timeout;
    gboolean manual, rich;
    ReadPhase phase;
    Atom pending, html, plain;
    char *source;
} Job;

typedef struct {
    GSource source;
    GPollFD pollfd;
} EventSource;

static Display *display;
static Window owner_window;
static Atom clipboard, targets, timestamp, utf8, plain_mime, property, clock_property;
static int fixes_event;
static long max_write;
static GSource *event_source;
static XErrorHandler previous_error_handler;
static gboolean manual_requested;
static Job job;
static char *owned;
static int owned_size;
static Time owned_time;

static gboolean name_in(const char *name, const char *const *names) {
    for (; *names; ++names) {
        if (strcmp(name, *names) == 0)
            return TRUE;
    }
    return FALSE;
}

int pd_source_safe(const char *source) {
    char *lower = g_ascii_strdown(source, -1);
    const char *const denied[] = {
        "1password", "bitwarden", "keepass", "lastpass", "enpass", "proton-pass",
        "protonpass", "dashlane", "authenticator", "secret", "password", "credential",
        "gnome-shell", "mutter", "klipper", "copyq", "cliphist", "xfce4-clipman",
        "clipit", "parcellite", "diodon", "greenclip", "gpaste", "xwayland", "xclip",
        "xsel", "qemu", "remote-desktop", "xrdp", "vmtoolsd", "spice-vdagent", NULL
    };
    gboolean safe = *source != '\0';
    for (size_t i = 0; safe && denied[i]; ++i)
        safe = strstr(lower, denied[i]) == NULL;
    g_free(lower);
    return safe;
}

static char *desktop_identity(pid_t pid, const char *executable) {
    const char *snap = NULL;
    if (g_str_has_prefix(executable, "/snap/"))
        snap = executable + strlen("/snap/");
    else if (g_str_has_prefix(executable, "/var/lib/snapd/snap/"))
        snap = executable + strlen("/var/lib/snapd/snap/");
    if (snap) {
        const char *end = strchr(snap, '/');
        if (end && end > snap)
            return g_strdup_printf("snap:%.*s", (int)(end - snap), snap);
    }

    // Access the Flatpak instance metadata inside the owner's mount namespace
    // when the OS allows it. Keep the executable path for old exclusions.
    g_autofree char *info = g_strdup_printf("/proc/%ld/root/.flatpak-info", (long)pid);
    int fd = open(info, O_RDONLY | O_CLOEXEC | O_NONBLOCK | O_NOFOLLOW);
    if (fd < 0) return NULL;
    char data[16384];
    struct stat attributes;
    ssize_t count = -1;
    if (fstat(fd, &attributes) == 0 && S_ISREG(attributes.st_mode))
        count = read(fd, data, sizeof(data));
    close(fd);
    if (count <= 0 || (size_t)count == sizeof(data)) return NULL;
    g_autoptr(GKeyFile) metadata = g_key_file_new();
    if (g_key_file_load_from_data(metadata, data, count, G_KEY_FILE_NONE, NULL)) {
        g_autofree char *name = g_key_file_get_string(metadata, "Application", "name", NULL);
        if (name && *name && strspn(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") == strlen(name))
            return g_strconcat("flatpak:", name, NULL);
    }
    return NULL;
}

static char *source_for(Window owner) {
    XResClientIdSpec spec = { owner, XRES_CLIENT_ID_PID_MASK };
    long count = 0;
    XResClientIdValue *ids = NULL;
    if (XResQueryClientIds(display, 1, &spec, &count, &ids) != Success)
        return NULL;

    pid_t pid = -1;
    for (long i = 0; i < count; ++i) {
        if (XResGetClientIdType(&ids[i]) == XRES_CLIENT_ID_PID) {
            pid = XResGetClientPid(&ids[i]);
            break;
        }
    }
    XResClientIdsDestroy(count, ids);
    if (pid <= 0)
        return NULL;

    char *path = g_strdup_printf("/proc/%ld/exe", (long)pid);
    char *exe = g_file_read_link(path, NULL);
    g_free(path);
    if (!exe)
        return NULL;
    g_autofree char *base = g_path_get_basename(exe);
    if (!pd_source_safe(base)) {
        g_free(exe);
        return NULL;
    }
    g_autofree char *identity = desktop_identity(pid, exe);
    if (!identity) return exe;
    if (!pd_source_safe(identity)) {
        g_free(exe);
        return NULL;
    }
    char *source = g_strconcat(exe, "\n", identity, NULL);
    g_free(exe);
    return source;
}

static gboolean text_markup(xmlNode *node) {
    const char *const elements[] = {
        "html", "head", "body", "meta", "title", "a", "abbr", "b", "bdi", "bdo",
        "blockquote", "br", "caption", "cite", "code", "dd", "del", "dfn", "div",
        "dl", "dt", "em", "font", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i",
        "ins", "kbd", "li", "mark", "ol", "p", "pre", "q", "s", "samp", "small",
        "span", "strike", "strong", "sub", "sup", "table", "tbody", "td", "tfoot",
        "th", "thead", "tr", "tt", "u", "ul", "var", "wbr", NULL
    };
    const char *const attributes[] = {
        "align", "bgcolor", "charset", "class", "color", "colspan", "content",
        "dir", "face", "height", "href", "http-equiv", "id", "lang", "name",
        "rel", "rowspan", "size", "start", "style", "target", "title",
        "type", "valign", "value", "width", NULL
    };
    for (; node; node = node->next) {
        if (node->type == XML_TEXT_NODE)
            continue;
        if (node->type == XML_COMMENT_NODE) {
            if (node->content && (xmlStrEqual(node->content, BAD_CAST "StartFragment") ||
                                  xmlStrEqual(node->content, BAD_CAST "EndFragment")))
                continue;
            return FALSE;
        }
        if (node->type != XML_ELEMENT_NODE || !name_in((const char *)node->name, elements))
            return FALSE;
        for (xmlAttr *attr = node->properties; attr; attr = attr->next) {
            const char *name = (const char *)attr->name;
            if (!name_in(name, attributes))
                return FALSE;
            if (strcmp(name, "style") == 0 || strcmp(name, "http-equiv") == 0) {
                xmlChar *value = xmlNodeListGetString(node->doc, attr->children, 1);
                char *lower = g_ascii_strdown(value ? (const char *)value : "", -1);
                gboolean safe = strcmp(name, "style") == 0
                    ? !strpbrk(lower, "\\@/(")
                    : strcmp(lower, "content-type") == 0;
                g_free(lower);
                xmlFree(value);
                if (!safe)
                    return FALSE;
            }
        }
        if (!text_markup(node->children))
            return FALSE;
    }
    return TRUE;
}

int pd_html_safe(const char *data, size_t size) {
    if (!size || size > MAX_BYTES || !g_utf8_validate(data, size, NULL))
        return FALSE;
    htmlDocPtr document = htmlReadMemory(data, (int)size, NULL, "UTF-8",
        HTML_PARSE_NONET | HTML_PARSE_NOERROR | HTML_PARSE_NOWARNING | HTML_PARSE_NODEFDTD);
    if (!document)
        return FALSE;
    gboolean safe = FALSE;
    for (xmlNode *node = document->children; node; node = node->next) {
        if (node->type == XML_DTD_NODE)
            continue;
        safe = text_markup(node);
        break;
    }
    xmlFreeDoc(document);
    return safe;
}

static void clear_job(void) {
    if (job.timeout)
        g_source_remove(job.timeout);
    if (job.window)
        XDestroyWindow(display, job.window);
    g_free(job.source);
    memset(&job, 0, sizeof job);
}

static gboolean timeout_job(gpointer data) {
    job.timeout = 0;
    clear_job();
    XFlush(display);
    return G_SOURCE_REMOVE;
}

static void request(Atom target, ReadPhase phase) {
    job.pending = target;
    job.phase = phase;
    XDeleteProperty(display, job.window, property);
    XConvertSelection(display, clipboard, target, property, job.window, job.time);
    XFlush(display);
}

static void start_job(Window owner, Time time, gboolean manual) {
    clear_job();
    if (!owner || owner == owner_window || !time || !pdGoInterested(manual))
        return;

    char *source = source_for(owner);
    if (!source)
        return;

    job.window = XCreateSimpleWindow(display, DefaultRootWindow(display), 0, 0, 1, 1, 0, 0, 0);
    job.owner = owner;
    job.time = time;
    job.manual = manual;
    job.source = source;
    job.timeout = g_timeout_add(JOB_TIMEOUT_MS, timeout_job, NULL);
    request(targets, READ_TARGETS);
}

enum {
    TARGETS, TIMESTAMP, MULTIPLE, SAVE_TARGETS, COMPOUND_TEXT, TEXT, STRING,
    UTF8, PLAIN, PLAIN_UTF8, HTML, HTML_UTF8, MOZ_CONTEXT, MOZ_INFO, TARGET_COUNT
};
static Atom supported[TARGET_COUNT];

static gboolean inspect_targets(const Atom *values, unsigned long count) {
    gboolean offered[TARGET_COUNT] = { FALSE };
    for (unsigned long i = 0; i < count; ++i) {
        size_t index = 0;
        while (index < TARGET_COUNT && values[i] != supported[index])
            ++index;
        if (index == TARGET_COUNT || values[i] == None)
            return FALSE;
        offered[index] = TRUE;
    }
    if (offered[UTF8])
        job.plain = supported[UTF8];
    else if (offered[PLAIN_UTF8])
        job.plain = supported[PLAIN_UTF8];
    else if (offered[PLAIN])
        job.plain = supported[PLAIN];
    // Two distinct HTML encodings leave an unverified alternate payload.
    if (offered[HTML] && offered[HTML_UTF8])
        return FALSE;
    if (offered[HTML])
        job.html = supported[HTML];
    else if (offered[HTML_UTF8])
        job.html = supported[HTML_UTF8];
    job.rich = job.html != None;
    return job.plain != None && pdGoReadText(job.source, job.rich, job.manual);
}

static void claim(char *data, int length) {
    XEvent event;
    XGrabServer(display);
    // The round trip drains earlier server events into this connection's queue.
    Window current = XGetSelectionOwner(display, clipboard);
    gboolean changed = XCheckTypedEvent(display, fixes_event + XFixesSelectionNotify, &event);
    if (changed)
        XPutBackEvent(display, &event);
    if (current == job.owner && !changed) {
        // A selection timestamp older than the server's current one cannot acquire ownership.
        XSetSelectionOwner(display, clipboard, owner_window, job.time);
        if (XGetSelectionOwner(display, clipboard) == owner_window) {
            free(owned);
            owned = data;
            owned_size = length;
            owned_time = job.time;
            data = NULL;
        }
    }
    XUngrabServer(display);
    XFlush(display);
    free(data);
}

static void selection_response(const XSelectionEvent *event) {
    if (event->requestor != job.window || event->selection != clipboard || event->target != job.pending)
        return;
    if (event->property != property || event->time != job.time) {
        clear_job();
        return;
    }

    Atom type = None;
    int format = 0;
    unsigned long count = 0, remaining = 0;
    unsigned char *data = NULL;
    unsigned long limit = job.phase == READ_TARGETS ? MAX_TARGETS : MAX_BYTES / 4;
    int status = XGetWindowProperty(display, job.window, property, 0, (long)limit, True,
        AnyPropertyType, &type, &format, &count, &remaining, &data);
    gboolean next = FALSE;
    if (status == Success && data && count && !remaining) {
        if (job.phase == READ_TARGETS && type == XA_ATOM && format == 32 &&
            inspect_targets((Atom *)data, count)) {
            if (job.rich)
                request(job.html, READ_HTML);
            else
                request(job.plain, READ_TEXT);
            next = TRUE;
        } else if (job.phase == READ_HTML && type == job.html && format == 8 &&
                   pd_html_safe((char *)data, count)) {
            request(job.plain, READ_TEXT);
            next = TRUE;
        } else if (job.phase == READ_TEXT && type == job.plain && format == 8 && count <= MAX_BYTES) {
            // Check for supersession before consuming a skip or processing text.
            XEvent pending;
            gboolean changed = XCheckTypedEvent(display, fixes_event + XFixesSelectionNotify, &pending);
            if (changed)
                XPutBackEvent(display, &pending);
            if (!changed) {
                int length = 0;
                char *out = pdGoProcess((char *)data, (int)count, job.source, job.rich, job.manual, &length);
                if (out && length > 0 && length <= max_write)
                    claim(out, length);
                else
                    free(out);
            }
        }
    }
    if (data)
        XFree(data);
    if (!next)
        clear_job();
}

static void serve(const XSelectionRequestEvent *request_event) {
    XEvent event = {0};
    event.xselection.type = SelectionNotify;
    event.xselection.display = display;
    event.xselection.requestor = request_event->requestor;
    event.xselection.selection = request_event->selection;
    event.xselection.target = request_event->target;
    event.xselection.time = request_event->time;
    Atom target = request_event->target;
    Atom destination = request_event->property ? request_event->property : target;
    if (owned && request_event->selection == clipboard && request_event->requestor != owner_window) {
        if (target == targets) {
            Atom available[] = { targets, timestamp, utf8, plain_mime };
            XChangeProperty(display, request_event->requestor, destination, XA_ATOM, 32,
                PropModeReplace, (unsigned char *)available, G_N_ELEMENTS(available));
            event.xselection.property = destination;
        } else if (target == timestamp) {
            XChangeProperty(display, request_event->requestor, destination, XA_INTEGER, 32,
                PropModeReplace, (unsigned char *)&owned_time, 1);
            event.xselection.property = destination;
        } else if (target == utf8 || target == plain_mime) {
            XChangeProperty(display, request_event->requestor, destination, target, 8,
                PropModeReplace, (unsigned char *)owned, owned_size);
            event.xselection.property = destination;
        }
    }
    XSendEvent(display, request_event->requestor, False, NoEventMask, &event);
    XFlush(display);
}

static gboolean prepare_source(GSource *source, gint *timeout) {
    *timeout = -1;
    return XEventsQueued(display, QueuedAlready) > 0;
}

static gboolean check_source(GSource *source) {
    EventSource *events = (EventSource *)source;
    return events->pollfd.revents != 0 || XEventsQueued(display, QueuedAlready) > 0;
}

static gboolean dispatch_source(GSource *source, GSourceFunc callback, gpointer user_data) {
    for (unsigned int i = 0; i < 64 && XPending(display); ++i) {
        XEvent event;
        XNextEvent(display, &event);
        if (event.type == fixes_event + XFixesSelectionNotify) {
            XFixesSelectionNotifyEvent *selection = (XFixesSelectionNotifyEvent *)&event;
            if (selection->selection == clipboard)
                start_job(selection->owner, selection->timestamp, FALSE);
        } else if (event.type == SelectionNotify && job.window) {
            selection_response(&event.xselection);
        } else if (event.type == SelectionRequest) {
            serve(&event.xselectionrequest);
        } else if (event.type == SelectionClear && event.xselectionclear.selection == clipboard) {
            free(owned);
            owned = NULL;
        } else if (event.type == PropertyNotify && event.xproperty.window == owner_window &&
                   event.xproperty.atom == clock_property && manual_requested) {
            manual_requested = FALSE;
            start_job(XGetSelectionOwner(display, clipboard), event.xproperty.time, TRUE);
        }
    }
    XFlush(display);
    return G_SOURCE_CONTINUE;
}

static GSourceFuncs event_functions = {
    .prepare = prepare_source,
    .check = check_source,
    .dispatch = dispatch_source,
};

static int x_error(Display *connection, XErrorEvent *event) {
    if (connection != display && previous_error_handler)
        return previous_error_handler(connection, event);
    // Peer windows can disappear during asynchronous selection conversions.
    return 0;
}

int pd_x11_start(void) {
    display = XOpenDisplay(NULL);
    if (!display)
        return FALSE;
    int event, error, major = 0, minor = 0;
    if (!XFixesQueryExtension(display, &fixes_event, &error) ||
        !XFixesQueryVersion(display, &major, &minor) || major < 2 ||
        !XResQueryExtension(display, &event, &error) ||
        !XResQueryVersion(display, &major, &minor) || major < 1 || (major == 1 && minor < 2)) {
        XCloseDisplay(display);
        display = NULL;
        return FALSE;
    }
    previous_error_handler = XSetErrorHandler(x_error);
    max_write = MIN(MAX_BYTES, (XMaxRequestSize(display) - 32) * 4L);
    char *names[] = {
        "TARGETS", "TIMESTAMP", "MULTIPLE", "SAVE_TARGETS", "COMPOUND_TEXT", "TEXT", "STRING",
        "UTF8_STRING", "text/plain", "text/plain;charset=utf-8", "text/html",
        "text/html;charset=utf-8", "text/_moz_htmlcontext", "text/_moz_htmlinfo"
    };
    if (!XInternAtoms(display, names, G_N_ELEMENTS(names), False, supported)) {
        XCloseDisplay(display);
        XSetErrorHandler(previous_error_handler);
        display = NULL;
        return FALSE;
    }
    clipboard = XInternAtom(display, "CLIPBOARD", False);
    targets = supported[TARGETS];
    timestamp = supported[TIMESTAMP];
    utf8 = supported[UTF8];
    plain_mime = supported[PLAIN_UTF8];
    property = XInternAtom(display, "_PLAINDROP_DATA", False);
    clock_property = XInternAtom(display, "_PLAINDROP_CLOCK", False);
    owner_window = XCreateSimpleWindow(display, DefaultRootWindow(display), 0, 0, 1, 1, 0, 0, 0);
    XSelectInput(display, owner_window, PropertyChangeMask);
    XFixesSelectSelectionInput(display, owner_window, clipboard, XFixesSetSelectionOwnerNotifyMask |
        XFixesSelectionWindowDestroyNotifyMask | XFixesSelectionClientCloseNotifyMask);
    XSync(display, False);

    event_source = g_source_new(&event_functions, sizeof(EventSource));
    EventSource *events = (EventSource *)event_source;
    events->pollfd.fd = ConnectionNumber(display);
    events->pollfd.events = G_IO_IN | G_IO_HUP | G_IO_ERR;
    g_source_add_poll(event_source, &events->pollfd);
    g_source_attach(event_source, NULL);
    return TRUE;
}

void pd_x11_clean(void) {
    if (!display || manual_requested)
        return;
    manual_requested = TRUE;
    unsigned char counter = 1;
    XChangeProperty(display, owner_window, clock_property, XA_INTEGER, 8, PropModeReplace, &counter, 1);
    XFlush(display);
}

void pd_x11_stop(void) {
    if (!display)
        return;
    g_source_destroy(event_source);
    g_source_unref(event_source);
    clear_job();
    XCloseDisplay(display);
    XSetErrorHandler(previous_error_handler);
    display = NULL;
    free(owned);
    owned = NULL;
}
