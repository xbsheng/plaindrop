#include "native_linux.h"
#include "_cgo_export.h"

#include <gdk/gdkx.h>
#include <glib-unix.h>
#include <gtk/gtk.h>
#include <libayatana-appindicator/app-indicator.h>
#include <signal.h>
#include <string.h>

static GApplication *application;
static AppIndicator *indicator;
static GtkWidget *menu, *auto_item, *skip_item, *urls_item, *clean_item;
static GtkWidget *window, *auto_button, *skip_button, *urls_button, *excluded_view;
static char *excluded_setting;
static gboolean chinese, clipboard_available, startup_failed, syncing;
static gboolean automatic, skip, urls;

typedef AppIndicator PlainDropIndicator;
typedef AppIndicatorClass PlainDropIndicatorClass;
G_DEFINE_TYPE(PlainDropIndicator, plain_drop_indicator, APP_INDICATOR_TYPE)

static GtkStatusIcon *indicator_fallback(AppIndicator *app_indicator) {
    if (!GDK_IS_X11_DISPLAY(gdk_display_get_default()))
        return NULL;
    AppIndicatorClass *parent = APP_INDICATOR_CLASS(plain_drop_indicator_parent_class);
    return parent->fallback(app_indicator);
}

static void plain_drop_indicator_class_init(PlainDropIndicatorClass *klass) {
    klass->fallback = indicator_fallback;
}

static void plain_drop_indicator_init(PlainDropIndicator *indicator_instance) {}

static const char *label(const char *english, const char *zh) {
    return chinese ? zh : english;
}

static void quit_action(GtkWidget *item, gpointer data) {
    g_application_quit(application);
}

static gboolean quit_signal(gpointer data) {
    quit_action(NULL, data);
    return G_SOURCE_REMOVE;
}

static void close_settings(GtkWidget *widget, gpointer data) {
    window = auto_button = skip_button = urls_button = excluded_view = NULL;
}

static void set_excluded_buffer(void) {
    if (excluded_view)
        gtk_text_buffer_set_text(gtk_text_view_get_buffer(GTK_TEXT_VIEW(excluded_view)), excluded_setting, -1);
}

void pd_sync(int next_auto, int next_skip, int next_urls, const char *excluded) {
    syncing = TRUE;
    automatic = next_auto;
    skip = next_skip;
    urls = next_urls;
    gtk_check_menu_item_set_active(GTK_CHECK_MENU_ITEM(auto_item), automatic);
    gtk_check_menu_item_set_active(GTK_CHECK_MENU_ITEM(skip_item), skip);
    gtk_check_menu_item_set_active(GTK_CHECK_MENU_ITEM(urls_item), urls);
    if (window) {
        gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(auto_button), automatic);
        gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(skip_button), skip);
        gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(urls_button), urls);
    }
    if (g_strcmp0(excluded_setting, excluded) != 0) {
        g_free(excluded_setting);
        excluded_setting = g_strdup(excluded);
        set_excluded_buffer();
    }
    syncing = FALSE;
}

void pd_settings_error(void) {
    GtkWidget *dialog = gtk_message_dialog_new(window ? GTK_WINDOW(window) : NULL,
        GTK_DIALOG_DESTROY_WITH_PARENT, GTK_MESSAGE_ERROR, GTK_BUTTONS_CLOSE,
        "%s", label("Could not save PlainDrop settings.", "无法保存 PlainDrop 设置。"));
    g_signal_connect_swapped(dialog, "response", G_CALLBACK(gtk_widget_destroy), dialog);
    gtk_widget_show(dialog);
}

static void menu_toggle(GtkCheckMenuItem *item, gpointer action) {
    if (!syncing)
        pdGoAction(GPOINTER_TO_INT(action), gtk_check_menu_item_get_active(item), NULL);
}

static void button_toggle(GtkToggleButton *button, gpointer action) {
    if (!syncing)
        pdGoAction(GPOINTER_TO_INT(action), gtk_toggle_button_get_active(button), NULL);
}

static void save_exclusions(GtkButton *button, gpointer data) {
    GtkTextBuffer *buffer = gtk_text_view_get_buffer(GTK_TEXT_VIEW(excluded_view));
    GtkTextIter start, end;
    gtk_text_buffer_get_bounds(buffer, &start, &end);
    char *value = gtk_text_buffer_get_text(buffer, &start, &end, FALSE);
    pdGoAction(PD_EXCLUDED, 0, value);
    g_free(value);
}

static void clean(GtkWidget *item, gpointer data) {
    if (clipboard_available)
        pd_x11_clean();
}

static GtkWidget *check_button(GtkWidget *box, const char *caption, gboolean active, int action) {
    GtkWidget *button = gtk_check_button_new_with_label(caption);
    gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(button), active);
    gtk_widget_set_sensitive(button, clipboard_available);
    g_signal_connect(button, "toggled", G_CALLBACK(button_toggle), GINT_TO_POINTER(action));
    gtk_box_pack_start(GTK_BOX(box), button, FALSE, FALSE, 0);
    return button;
}

static void add_label(GtkWidget *box, const char *caption) {
    GtkWidget *text = gtk_label_new(caption);
    gtk_label_set_line_wrap(GTK_LABEL(text), TRUE);
    gtk_label_set_max_width_chars(GTK_LABEL(text), 52);
    gtk_label_set_xalign(GTK_LABEL(text), 0);
    gtk_box_pack_start(GTK_BOX(box), text, FALSE, FALSE, 0);
}

static GtkWidget *text_area(GtkWidget *box, int height) {
    GtkWidget *scroller = gtk_scrolled_window_new(NULL, NULL);
    GtkWidget *view = gtk_text_view_new();
    gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(view), GTK_WRAP_WORD_CHAR);
    gtk_scrolled_window_set_min_content_height(GTK_SCROLLED_WINDOW(scroller), height);
    gtk_scrolled_window_set_shadow_type(GTK_SCROLLED_WINDOW(scroller), GTK_SHADOW_IN);
    gtk_container_add(GTK_CONTAINER(scroller), view);
    gtk_box_pack_start(GTK_BOX(box), scroller, TRUE, TRUE, 0);
    return view;
}

static void add_button(GtkWidget *box, const char *caption, GCallback callback) {
    GtkWidget *button = gtk_button_new_with_label(caption);
    gtk_widget_set_halign(button, GTK_ALIGN_START);
    gtk_box_pack_start(GTK_BOX(box), button, FALSE, FALSE, 0);
    g_signal_connect(button, "clicked", callback, NULL);
}

static void open_settings(GtkWidget *item, gpointer data) {
    if (window) {
        gtk_window_present(GTK_WINDOW(window));
        return;
    }
    window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), "PlainDrop");
    gtk_window_set_default_size(GTK_WINDOW(window), 420, -1);
    g_signal_connect(window, "destroy", G_CALLBACK(close_settings), NULL);

    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 10);
    gtk_container_set_border_width(GTK_CONTAINER(box), 16);
    gtk_container_add(GTK_CONTAINER(window), box);
    if (!clipboard_available) {
        add_label(box, label("Background cleaning is unavailable in this session. Paste text into the box, then select and copy it to get plain text.",
                             "此会话不支持后台清理。将文字粘贴到下方文本框，再选中并复制即可得到纯文本。"));
        text_area(box, 100);
    }
    auto_button = check_button(box, label("Clean automatically", "自动清理"), automatic, PD_AUTO);
    skip_button = check_button(box, label("Skip next eligible copy", "仅跳过下次符合条件的复制"), skip, PD_SKIP);
    urls_button = check_button(box, label("Remove URL tracking", "移除链接追踪参数"), urls, PD_URLS);
    if (clipboard_available)
        add_button(box, label("Clean clipboard now", "立即清理剪贴板"), G_CALLBACK(clean));

    add_label(box, label("Excluded X11 applications. Enter one executable name per line.",
                         "排除的 X11 应用。每行输入一个可执行文件名。"));
    excluded_view = text_area(box, 74);
    set_excluded_buffer();
    add_button(box, label("Save exclusions", "保存排除列表"), G_CALLBACK(save_exclusions));
    add_button(box, label("Quit PlainDrop", "退出 PlainDrop"), G_CALLBACK(quit_action));
    gtk_widget_show_all(window);
    gtk_window_present(GTK_WINDOW(window));
}

static GtkWidget *menu_entry(const char *caption, GCallback handler) {
    GtkWidget *item = gtk_menu_item_new_with_label(caption);
    g_signal_connect(item, "activate", handler, NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), item);
    return item;
}

static GtkWidget *menu_check(const char *caption, int action) {
    GtkWidget *item = gtk_check_menu_item_new_with_label(caption);
    g_signal_connect(item, "toggled", G_CALLBACK(menu_toggle), GINT_TO_POINTER(action));
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), item);
    gtk_widget_set_sensitive(item, clipboard_available);
    return item;
}

static void startup(GApplication *app, gpointer data) {
    // A session bus is required for uniqueness and tray registration.
    if (!g_application_get_dbus_connection(app) || !gtk_init_check(NULL, NULL)) {
        g_printerr("PlainDrop needs a graphical desktop and a D-Bus session bus.\n");
        startup_failed = TRUE;
        return;
    }
    g_application_hold(app);
    GtkIconTheme *theme = gtk_icon_theme_get_default();
    const char *icon = gtk_icon_theme_has_icon(theme, "plaindrop-symbolic")
        ? "plaindrop-symbolic" : "edit-paste-symbolic";
    const char *type = g_getenv("XDG_SESSION_TYPE");
    const char *wayland = g_getenv("WAYLAND_DISPLAY");
    const char *wayland_socket = g_getenv("WAYLAND_SOCKET");
    clipboard_available = GDK_IS_X11_DISPLAY(gdk_display_get_default()) &&
        g_strcmp0(type, "wayland") != 0 && (!wayland || !*wayland) &&
        (!wayland_socket || !*wayland_socket) && pd_x11_start();

    menu = gtk_menu_new();
    g_object_ref_sink(menu);
    auto_item = menu_check(label("Clean automatically", "自动清理"), PD_AUTO);
    skip_item = menu_check(label("Skip next eligible copy", "仅跳过下次符合条件的复制"), PD_SKIP);
    clean_item = menu_entry(label("Clean clipboard now", "立即清理剪贴板"), G_CALLBACK(clean));
    gtk_widget_set_sensitive(clean_item, clipboard_available);
    urls_item = menu_check(label("Remove URL tracking", "移除链接追踪参数"), PD_URLS);
    menu_entry(label("Settings and excluded apps", "设置与排除应用"), G_CALLBACK(open_settings));
    menu_entry(label("Quit", "退出"), G_CALLBACK(quit_action));
    gtk_widget_show_all(menu);

    indicator = g_object_new(plain_drop_indicator_get_type(), "id", "plaindrop",
        "category", "ApplicationStatus", "icon-name", icon, NULL);
    app_indicator_set_title(indicator, "PlainDrop");
    app_indicator_set_menu(indicator, GTK_MENU(menu));
    app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);

    g_unix_signal_add(SIGINT, quit_signal, NULL);
    g_unix_signal_add(SIGTERM, quit_signal, NULL);
    pdGoReady();
}

static int command_line(GApplication *app, GApplicationCommandLine *call, gpointer data) {
    if (startup_failed)
        return 1;
    int argc;
    char **argv = g_application_command_line_get_arguments(call, &argc);
    if (argc > 2 || (argc == 2 && g_strcmp0(argv[1], "--settings") != 0 &&
                                 g_strcmp0(argv[1], "--clean") != 0)) {
        g_application_command_line_printerr(call, "Usage: plaindrop [--clean|--settings]\n");
        g_strfreev(argv);
        return 2;
    }
    if (argc == 2 && strcmp(argv[1], "--clean") == 0 && clipboard_available)
        clean(NULL, NULL);
    else if (argc == 2 || g_application_command_line_get_is_remote(call) || !clipboard_available)
        open_settings(NULL, NULL);
    g_strfreev(argv);
    return 0;
}

static void shutdown_app(GApplication *app, gpointer data) {
    pd_x11_stop();
    if (window)
        gtk_widget_destroy(window);
    if (indicator) {
        app_indicator_set_status(indicator, APP_INDICATOR_STATUS_PASSIVE);
        g_clear_object(&indicator);
    }
    if (menu)
        g_clear_object(&menu);
    g_clear_pointer(&excluded_setting, g_free);
}

int pd_run(const char *argument) {
    const char *const *languages = g_get_language_names();
    chinese = languages[0] && g_str_has_prefix(languages[0], "zh");
    application = g_application_new("io.github.plaindrop.PlainDrop", G_APPLICATION_HANDLES_COMMAND_LINE);
    g_signal_connect(application, "startup", G_CALLBACK(startup), NULL);
    g_signal_connect(application, "command-line", G_CALLBACK(command_line), NULL);
    g_signal_connect(application, "shutdown", G_CALLBACK(shutdown_app), NULL);
    char *argv[] = { "plaindrop", (char *)argument, NULL };
    int code = g_application_run(application, *argument ? 2 : 1, argv);
    g_clear_object(&application);
    return code;
}
