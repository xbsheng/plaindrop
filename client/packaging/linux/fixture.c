#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

int main(int argc, char **argv) {
    if (argc != 3)
        return 2;
    const char *mode = argv[1];
    const char *text = argv[2];
    const char *markup = "<p><strong>synthetic</strong></p>";
    int rich = strcmp(mode, "plain") != 0;
    int unchanged = strcmp(mode, "race") != 0;
    Display *x = XOpenDisplay(NULL);
    if (!x)
        return 1;

    Window w = XCreateSimpleWindow(x, DefaultRootWindow(x), 0, 0, 1, 1, 0, 0, 0);
    Atom clipboard = XInternAtom(x, "CLIPBOARD", False);
    Atom targets = XInternAtom(x, "TARGETS", False);
    Atom utf8 = XInternAtom(x, "UTF8_STRING", False);
    Atom html = XInternAtom(x, "text/html", False);
    Atom extra = None;
    if (strcmp(mode, "mixed") == 0) extra = XInternAtom(x, "image/png", False);
    if (strcmp(mode, "files") == 0) extra = XInternAtom(x, "text/uri-list", False);
    if (strcmp(mode, "sensitive") == 0) extra = XInternAtom(x, "x-kde-passwordManagerHint", False);
    if (strcmp(mode, "unknown") == 0) extra = XInternAtom(x, "application/x-custom", False);
    if (strcmp(mode, "embedded") == 0) markup = "<p>Text<img src='file:///test.png'></p>";
    if (strcmp(mode, "bad-utf8") == 0) text = "\xff";

    XSetSelectionOwner(x, clipboard, w, CurrentTime);
    XSync(x, False);
    if (XGetSelectionOwner(x, clipboard) != w)
        return 1;
    puts("READY");
    fflush(stdout);

    for (;;) {
        XEvent incoming;
        XNextEvent(x, &incoming);
        if (incoming.type != SelectionRequest)
            continue;
        XSelectionRequestEvent *request = &incoming.xselectionrequest;
        XEvent response = {0};
        response.xselection.type = SelectionNotify;
        response.xselection.display = x;
        response.xselection.requestor = request->requestor;
        response.xselection.selection = request->selection;
        response.xselection.target = request->target;
        response.xselection.time = request->time;
        Atom prop = request->property ? request->property : request->target;
        if (request->target == targets) {
            Atom values[4] = { targets, utf8, html, extra };
            int count = rich ? 3 : 2;
            if (extra != None)
                values[count++] = extra;
            XChangeProperty(x, request->requestor, prop, XA_ATOM, 32,
                PropModeReplace, (unsigned char *)values, count);
            response.xselection.property = prop;
        } else if (request->target == html && rich) {
            XChangeProperty(x, request->requestor, prop, html, 8, PropModeReplace,
                (const unsigned char *)markup, strlen(markup));
            response.xselection.property = prop;
        } else if (request->target == utf8) {
            const char *reply = text;
            if (!unchanged) {
                unchanged = 1;
                usleep(30000);
                extra = XInternAtom(x, "image/png", False);
                text = "newer copy";
                XSetSelectionOwner(x, clipboard, w, CurrentTime);
            }
            if (strcmp(mode, "incremental") == 0) {
                Atom incr = XInternAtom(x, "INCR", False);
                unsigned long size = strlen(reply);
                XChangeProperty(x, request->requestor, prop, incr, 32, PropModeReplace,
                    (unsigned char *)&size, 1);
            } else {
                XChangeProperty(x, request->requestor, prop, utf8, 8, PropModeReplace,
                    (const unsigned char *)reply, strlen(reply));
            }
            response.xselection.property = prop;
        }
        XSendEvent(x, request->requestor, False, NoEventMask, &response);
        XFlush(x);
    }
}
