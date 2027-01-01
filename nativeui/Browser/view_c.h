enum { BV_FINISHED, BV_FAILED, BV_MESSAGE, BV_RESULT, BV_ERROR, BV_REQUEST, BV_OPEN, BV_ASK, BV_FILES, BV_PRINTED };

// bv_init loads the platform's browser engine; offscreen (GTK only) is for
// a Godot that can't have a child window (Wayland): every view is then
// made with bv_new_offscreen.
int bv_init(char *err, int errlen, const char *prgname, const char *data_dir, int offscreen);
// bv_wayland (GTK only), before bv_init, has offscreen views made as
// windows on the Wayland display at socket instead (the Browser's
// compositor, wl_*.go), which WebKit draws with the GPU if gpu.
void bv_wayland(const char *socket, int gpu);
// bv_autoplay lets the pages of the views made from then on play sound
// before the user has done anything in them, if on.
void bv_autoplay(int on);
// bv_new makes a view whose pages run shim before their own scripts.
int bv_new(unsigned long parent, unsigned long godot_display, const char *shim);
// bv_script (GTK only) has every frame of the view's pages also run source
// before their own scripts, in the page's world or another, where it shares
// the page's document but not its scripts' objects.
void bv_script(int v, const char *source, const char *world);
// bv_version (GTK only), after bv_init, is the major version of the WebKitGTK
// that runs, which isn't the one of any headers, and the rest of it.
int bv_version(int *minor, int *micro);
void bv_close(int v);
void bv_load(int v, const char *uri);
void bv_back(int v);
void bv_forward(int v);
void bv_reload(int v);
void bv_stop(int v);
int bv_loading(int v);
void bv_uri(int v, char *buf, int n);
void bv_title(int v, char *buf, int n);
void bv_place(int v, int x, int y, int w, int h, int window_width);
void bv_show(int v, int shown);
// bv_eval runs script in the page and queues a BV_RESULT (its value as
// JSON) or BV_ERROR with id, unless id is 0.
void bv_eval(int v, const char *script, int id);
// bv_transparent clears the page's background (on) or makes it opaque.
void bv_transparent(int v, int on);
// bv_hits sets where the view takes input: n rectangles of x, y, w, h in
// CSS pixels, or everywhere if n < 0; elsewhere input goes to Godot.
// width is the page's, in CSS pixels.
void bv_hits(int v, const int *xywh, int n, int width);
void bv_pump(void);
// bv_event takes the next event: its text (n bytes) stays valid until the
// next call. Results have no view (-1), only their id.
int bv_event(int *view, int *kind, int *id, const char **text, int *n);
void bv_focus(void);

// Requests to the views' own origin (Serve's) are BV_REQUEST events,
// whose id names the request. bv_request reads one: its method, URL and
// header (lines of "Name: value"), each NUL-terminated, and its body, all
// malloc'd for bv_free; 0 if the request is gone. bv_respond answers it,
// with header in the same form, and lets it go.
int bv_request(int id, char **method, char **url, char **header);
void bv_body(int id, void **body, long *body_n); // before bv_respond

// A page's BV_ASK event asks for the permissions its text names, and its
// BV_FILES for files (see asker), each answered once by its id: paths are
// separated by newlines, or NULL if the user chose none.
void bv_print(int v); // where window.print does nothing
void bv_allow(int id, int yes);
void bv_files(int id, const char *paths);
void bv_respond(int id, int status, const char *header, const void *body, long body_n);
void bv_free(void *p);

// Offscreen views (GTK, on Wayland): drawn into memory, that Go copies into
// a texture, and sent Godot's input. bv_place only sizes them.
int bv_new_offscreen(const char *shim);
void bv_zoom(int v, double zoom);
// bv_frame measures the view's frame, if drawn since it was last copied:
// 1 and its size, for bv_frame_copy to copy it as premultiplied BGRA rows.
int bv_frame(int v, int *w, int *h);
void bv_frame_copy(int v, void *dst);
// bv_input sends the view a GDK event of kind (its type), at x, y in its
// pixels: button is the button, or for a focus change, 1 in and 0 out.
void bv_input(int v, int kind, double x, double y, int button, unsigned state, unsigned keyval, double dx, double dy);
// bv_cursor is the index of the page's cursor in view_gtk.c's cursors.
int bv_cursor(int v);
// bv_menu reports a <select>'s menu the page opened (1, with its number
// of items and the <select>'s place in the view's pixels), or that WebKit
// closed the one reported (-1), or neither (0). bv_menu_item reads item i
// (1 enabled, 2 selected, 4 a group's label) and bv_menu_choose picks one
// (or none, below 0) and closes the menu.
int bv_menu(int v, int *n, int *x, int *y, int *w, int *h);
int bv_menu_item(int v, int i, char *buf, int n);
void bv_menu_choose(int v, int i);
