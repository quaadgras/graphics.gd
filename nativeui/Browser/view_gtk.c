//go:build ((linux && !android) || freebsd || netbsd || openbsd || dragonfly) && cgo

// WebKitGTK (the GTK 3 API, webkit2gtk-4.1 or 4.0) in a GTK popup window,
// made a child of Godot's X11 window; or, where Godot runs on Wayland and
// can't have a child window, in an offscreen window that Go copies into a
// texture and sends Godot's input to (an offscreen view). Every library is opened at runtime,
// so programs start where WebKitGTK isn't installed, and no headers are
// needed to build: the few types used are declared here.
//
// In graphics.gd's static musl builds, dlopen loads the host's (glibc)
// libraries through trampolines that switch to glibc's thread-local
// storage for each call, and GTK's callbacks into this file run while
// glibc's is installed. So the callbacks below must not call libc or Go:
// they only write to static memory (the event ring and per-view flags),
// which the frame's service reads, and call GLib (which, like every
// function in the gtk table, goes through the trampolines, and these
// handle being called back into).

#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include <dlfcn.h>
#include <stddef.h>
#include <sys/stat.h>
#include "view_c.h"

typedef int gboolean;
typedef unsigned long gulong;
typedef unsigned long XWindow;

typedef struct {
	unsigned int domain;
	int code;
	char *message;
} GError;

// The start of GdkEventButton.
typedef struct {
	int type;
	void *window;
	signed char send_event;
} GdkEventButtonHead;

typedef struct {
	double red, green, blue, alpha;
} GdkRGBA;

// GDK 3's events, as an offscreen view is sent them.
typedef struct {
	int type;
	void *window;
	signed char send_event;
	unsigned int time;
	double x, y;
	double *axes;
	unsigned int state;
	unsigned int button;
	void *device;
	double x_root, y_root;
} GdkEventButton;

typedef struct {
	int type;
	void *window;
	signed char send_event;
	unsigned int time;
	double x, y;
	double *axes;
	unsigned int state;
	short is_hint;
	void *device;
	double x_root, y_root;
} GdkEventMotion;

typedef struct {
	int type;
	void *window;
	signed char send_event;
	unsigned int time;
	double x, y;
	unsigned int state;
	int direction;
	void *device;
	double x_root, y_root;
	double delta_x, delta_y;
	unsigned int is_stop : 1;
} GdkEventScroll;

typedef struct {
	int type;
	void *window;
	signed char send_event;
	unsigned int time;
	unsigned int state;
	unsigned int keyval;
	int length;
	char *string;
	unsigned short hardware_keycode;
	unsigned char group;
	unsigned int is_modifier : 1;
} GdkEventKey;

typedef struct {
	int type;
	void *window;
	signed char send_event;
	unsigned int time;
	void *subwindow;
	double x, y, x_root, y_root;
	int mode, detail;
	gboolean focus;
	unsigned int state;
} GdkEventCrossing;

typedef struct {
	int type;
	void *window;
	signed char send_event;
	short in;
} GdkEventFocus;

typedef struct {
	unsigned int keycode;
	int group, level;
} GdkKeymapKey;

typedef struct {
	int x, y, width, height;
} cairo_rectangle_int_t;

// Xlib's XWindowChanges.
typedef struct {
	int x, y, width, height, border_width;
	XWindow sibling;
	int stack_mode;
} XWindowChanges;

// Xlib's XWindowAttributes.
typedef struct {
	int x, y, width, height, border_width, depth;
	void *visual;
	XWindow root;
	int class_;
	int bit_gravity, win_gravity, backing_store;
	unsigned long backing_planes, backing_pixel;
	int save_under;
	unsigned long colormap;
	int map_installed, map_state;
	long all_event_masks, your_event_mask, do_not_propagate_mask;
	int override_redirect;
	void *screen;
} XWindowAttributes;

static struct {
	// GLib, GObject
	gboolean (*g_main_context_iteration)(void *context, gboolean may_block);
	gboolean (*g_setenv)(const char *name, const char *value, gboolean overwrite);
	const char *(*g_getenv)(const char *name);
	void (*g_unsetenv)(const char *name);
	void (*g_set_prgname)(const char *name);
	char *(*g_strdup)(const char *s);
	void (*g_free)(void *p);
	void (*g_error_free)(GError *error);
	void (*g_object_unref)(void *object);
	void *(*g_object_ref)(void *object);
	void *(*g_malloc)(size_t n);
	void *(*g_realloc)(void *p, size_t n);
	unsigned (*g_quark_from_static_string)(const char *s);
	GError *(*g_error_new_literal)(unsigned domain, int code, const char *message);
	void *(*g_memory_input_stream_new_from_data)(const void *data, long len, void (*destroy)(void *));
	gboolean (*g_input_stream_read_all)(void *stream, void *buffer, size_t count, size_t *bytes_read, void *cancellable, GError **error);
	// libsoup (3, or 2.4 under webkit2gtk-4.0)
	void *(*soup_message_headers_new)(int type);
	void (*soup_message_headers_append)(void *headers, const char *name, const char *value);
	void (*soup_message_headers_iter_init)(void *iter, void *headers);
	gboolean (*soup_message_headers_iter_next)(void *iter, const char **name, const char **value);
	gulong (*g_signal_connect_data)(void *instance, const char *signal, void *handler, void *data, void *destroy, int flags);
	// GDK, GTK
	gboolean (*gtk_init_check)(int *argc, char ***argv);
	void *(*gdk_display_get_default)(void);
	void *(*gdk_display_open)(const char *name);
	void *(*gdk_display_manager_get)(void);
	void (*gdk_display_manager_set_default_display)(void *manager, void *display);
	void *(*gdk_x11_display_get_xdisplay)(void *display);
	XWindow (*gdk_x11_window_get_xid)(void *window);
	int (*gdk_window_get_scale_factor)(void *window);
	void *(*gtk_window_new)(int type);
	void (*gtk_container_add)(void *container, void *widget);
	void (*gtk_widget_realize)(void *widget);
	void (*gtk_widget_show_all)(void *widget);
	void (*gtk_widget_hide)(void *widget);
	void (*gtk_widget_destroy)(void *widget);
	void (*gtk_widget_grab_focus)(void *widget);
	void *(*gtk_widget_get_window)(void *widget);
	void (*gtk_window_move)(void *window, int x, int y);
	void (*gtk_window_resize)(void *window, int w, int h);
	void (*gtk_widget_set_size_request)(void *widget, int w, int h);
	void *(*gdk_screen_get_default)(void);
	void *(*gdk_screen_get_rgba_visual)(void *screen);
	void (*gtk_widget_set_visual)(void *widget, void *visual);
	void (*gtk_widget_set_app_paintable)(void *widget, gboolean app_paintable);
	void (*gdk_window_input_shape_combine_region)(void *window, void *region, int x, int y);
	// Offscreen views
	void *(*gtk_offscreen_window_new)(void);
	void (*gtk_window_set_decorated)(void *window, gboolean decorated);
	void (*gtk_window_set_title)(void *window, const char *title);
	void *(*gtk_offscreen_window_get_surface)(void *window);
	void *(*webkit_web_view_get_settings)(void *view);
	void (*webkit_settings_set_hardware_acceleration_policy)(void *settings, int policy);
	void (*webkit_web_view_set_zoom_level)(void *view, double zoom);
	void *(*gdk_event_new)(int type);
	void (*gdk_event_free)(void *event);
	void (*gdk_event_set_device)(void *event, void *device);
	void (*gtk_main_do_event)(void *event);
	void *(*gdk_display_get_default_seat)(void *display);
	void *(*gdk_seat_get_pointer)(void *seat);
	void *(*gdk_seat_get_keyboard)(void *seat);
	void *(*gdk_keymap_get_for_display)(void *display);
	gboolean (*gdk_keymap_get_entries_for_keyval)(void *keymap, unsigned int keyval, GdkKeymapKey **keys, int *n);
	void *(*gdk_window_get_cursor)(void *window);
	void *(*gdk_cursor_new_from_name)(void *display, const char *name);
	long long (*g_get_monotonic_time)(void);
	void (*cairo_surface_flush)(void *surface);
	int (*cairo_surface_get_type)(void *surface);
	unsigned char *(*cairo_image_surface_get_data)(void *surface);
	int (*cairo_image_surface_get_width)(void *surface);
	int (*cairo_image_surface_get_height)(void *surface);
	int (*cairo_image_surface_get_stride)(void *surface);
	void *(*cairo_image_surface_create)(int format, int w, int h);
	void *(*cairo_create)(void *surface);
	void (*cairo_set_source_surface)(void *cr, void *surface, double x, double y);
	void (*cairo_set_operator)(void *cr, int op);
	void (*cairo_paint)(void *cr);
	void (*cairo_destroy)(void *cr);
	void (*cairo_surface_destroy)(void *surface);
	void (*webkit_web_view_get_snapshot)(void *view, int region, int options, void *cancellable, void *callback, void *data);
	void *(*webkit_web_view_get_snapshot_finish)(void *view, void *result, GError **error);
	void *(*cairo_surface_reference)(void *surface);
	// <select>'s menus (2.18)
	unsigned (*webkit_option_menu_get_n_items)(void *menu);
	void *(*webkit_option_menu_get_item)(void *menu, unsigned index);
	const char *(*webkit_option_menu_item_get_label)(void *item);
	gboolean (*webkit_option_menu_item_is_group_label)(void *item);
	gboolean (*webkit_option_menu_item_is_enabled)(void *item);
	gboolean (*webkit_option_menu_item_is_selected)(void *item);
	void (*webkit_option_menu_activate_item)(void *menu, unsigned index);
	void (*webkit_option_menu_close)(void *menu);
	// cairo
	void *(*cairo_region_create)(void);
	int (*cairo_region_union_rectangle)(void *region, const cairo_rectangle_int_t *rectangle);
	void (*cairo_region_destroy)(void *region);
	// WebKitGTK
	void (*webkit_web_view_load_uri)(void *view, const char *uri);
	void (*webkit_web_view_go_back)(void *view);
	void (*webkit_web_view_go_forward)(void *view);
	void (*webkit_web_view_reload)(void *view);
	void (*webkit_web_view_stop_loading)(void *view);
	const char *(*webkit_web_view_get_uri)(void *view);
	void *(*webkit_navigation_action_get_request)(void *action);
	const char *(*g_type_name_from_instance)(void *instance);
	void (*webkit_permission_request_allow)(void *request);
	void *(*gtk_print_settings_new)(void);
	void (*gtk_print_settings_set)(void *settings, const char *key, const char *value);
	void (*webkit_print_operation_set_print_settings)(void *operation, void *settings);
	void (*webkit_print_operation_print)(void *operation);
	const char *(*g_dgettext)(const char *domain, const char *text);
	char *(*g_filename_to_uri)(const char *path, const char *host, GError **error);
	void (*webkit_permission_request_deny)(void *request);
	gboolean (*webkit_user_media_permission_is_for_audio_device)(void *request);
	gboolean (*webkit_user_media_permission_is_for_video_device)(void *request);
	const char *const *(*webkit_file_chooser_request_get_mime_types)(void *request);
	gboolean (*webkit_file_chooser_request_get_select_multiple)(void *request);
	void (*webkit_file_chooser_request_select_files)(void *request, const char *const *files);
	void (*webkit_file_chooser_request_cancel)(void *request);
	const char *(*webkit_uri_request_get_uri)(void *request);
	const char *(*webkit_web_view_get_title)(void *view);
	gboolean (*webkit_web_view_is_loading)(void *view);
	void (*webkit_web_view_set_background_color)(void *view, const GdkRGBA *rgba);
	void *(*webkit_web_view_get_user_content_manager)(void *view);
	gboolean (*webkit_user_content_manager_register_script_message_handler)(void *manager, const char *name, const char *world); // world is new in 2.40, ignored before
	void *(*webkit_user_script_new)(const char *source, int frames, int time, const char *const *allow, const char *const *block);
	void (*webkit_user_content_manager_add_script)(void *manager, void *script);
	void (*webkit_user_script_unref)(void *script);
	void *(*webkit_user_script_new_for_world)(const char *source, int frames, int time, const char *world, const char *const *allow, const char *const *block);
	unsigned (*webkit_get_major_version)(void);
	unsigned (*webkit_get_minor_version)(void);
	unsigned (*webkit_get_micro_version)(void);
	void *(*webkit_javascript_result_get_js_value)(void *result);
	void (*webkit_javascript_result_unref)(void *result);
	// One of these two: evaluate_javascript is new in 2.40, run_javascript
	// is deprecated by it.
	void (*webkit_web_view_evaluate_javascript)(void *view, const char *script, long length, const char *world, const char *source_uri, void *cancellable, void *callback, void *data);
	void *(*webkit_web_view_evaluate_javascript_finish)(void *view, void *result, GError **error);
	void (*webkit_web_view_run_javascript)(void *view, const char *script, void *cancellable, void *callback, void *data);
	void *(*webkit_web_view_run_javascript_finish)(void *view, void *result, GError **error);
	// The origin of Serve: a scheme of the views' own.
	void *(*webkit_web_context_get_default)(void);
	void *(*webkit_website_data_manager_new)(const char *option, ...);
	void *(*webkit_web_context_new_with_website_data_manager)(void *manager);
	void *(*webkit_web_view_new_with_context)(void *context);
	size_t (*webkit_web_view_get_type)(void);
	void *(*g_object_new)(size_t type, const char *property, ...);
	void *(*webkit_website_policies_new_with_policies)(const char *policy, ...); // new in 2.30
	void (*webkit_web_context_register_uri_scheme)(void *context, const char *scheme, void *callback, void *data, void *destroy);
	void *(*webkit_web_context_get_security_manager)(void *context);
	void (*webkit_security_manager_register_uri_scheme_as_secure)(void *manager, const char *scheme);
	void (*webkit_security_manager_register_uri_scheme_as_cors_enabled)(void *manager, const char *scheme);
	const char *(*webkit_uri_scheme_request_get_uri)(void *request);
	void *(*webkit_uri_scheme_request_get_web_view)(void *request);
	void (*webkit_uri_scheme_request_finish)(void *request, void *stream, long length, const char *content_type);
	void (*webkit_uri_scheme_request_finish_error)(void *request, GError *error);
	// New in 2.36 (2.40 for the body): without them, requests are GETs
	// that are answered with their body and content type only.
	const char *(*webkit_uri_scheme_request_get_http_method)(void *request);
	void *(*webkit_uri_scheme_request_get_http_headers)(void *request);
	void *(*webkit_uri_scheme_request_get_http_body)(void *request);
	void *(*webkit_uri_scheme_response_new)(void *stream, long length);
	void (*webkit_uri_scheme_response_set_status)(void *response, unsigned status, const char *reason);
	void (*webkit_uri_scheme_response_set_content_type)(void *response, const char *content_type);
	void (*webkit_uri_scheme_response_set_http_headers)(void *response, void *headers);
	void (*webkit_uri_scheme_request_finish_with_response)(void *request, void *response);
	// JavaScriptCore
	char *(*jsc_value_to_string)(void *value);
	char *(*jsc_value_to_json)(void *value, unsigned indent);
	// Xlib
	int (*XReparentWindow)(void *display, XWindow w, XWindow parent, int x, int y);
	int (*XSetInputFocus)(void *display, XWindow focus, int revert_to, unsigned long time);
	int (*XGetInputFocus)(void *display, XWindow *focus, int *revert_to);
	int (*XQueryPointer)(void *display, XWindow w, XWindow *root, XWindow *child, int *root_x, int *root_y, int *win_x, int *win_y, unsigned int *mask);
	int (*XFlush)(void *display);
	int (*XGetWindowAttributes)(void *display, XWindow w, XWindowAttributes *attributes);
	int (*XSelectInput)(void *display, XWindow w, long event_mask);
	XWindow (*XDefaultRootWindow)(void *display);
	int (*XTranslateCoordinates)(void *display, XWindow src, XWindow dst, int x, int y, int *dst_x, int *dst_y, XWindow *child);
	int (*XQueryTree)(void *display, XWindow w, XWindow *root, XWindow *parent, XWindow **children, unsigned int *n);
	int (*XFree)(void *data);
	int (*XConfigureWindow)(void *display, XWindow w, unsigned int mask, XWindowChanges *changes);
	gboolean (*gdk_screen_is_composited)(void *screen);
	void (*gdk_x11_display_error_trap_push)(void *display);
	void (*gdk_x11_display_error_trap_pop_ignored)(void *display);
} gtk;

static void *gdk_xdisplay; // GDK's own connection to the X server.

#define VIEWS 32

static struct {
	int used;
	void *window;  // GtkWindow (popup)
	void *webview; // WebKitWebView
	XWindow xid;   // the GtkWindow's X window
	XWindow parent;
	int x, y, w, h; // in GTK's units: X pixels divided by scale
	int scale;
	int shown;
	// A transparent page is a window of its own over Godot's, as X
	// doesn't blend a child window over its parent: overlay, kept above
	// top (Godot's window, or the frame the window manager put it in),
	// with Godot's window at ox, oy on the screen.
	int overlay;
	XWindow top;
	int ox, oy;
	int frames; // since the stacking was last checked
	volatile int failed;  // the current load has failed
	volatile int clicked; // the user clicked in the view
	// An offscreen view: drawn since its frame was last copied.
	int offscreen;
	volatile int damaged;
	void *copy;            // a cairo image surface, when GTK's isn't one
	void *frame;           // the surface of the frame bv_frame measured
	// A <select>'s menu, for Go to show: new until bv_menu reads it,
	// closed when WebKit takes it back.
	// A transparent offscreen view is copied from WebKit's snapshots: its
	// own surface adds each translucent repaint to the last.
	int clear;
	unsigned gen;                 // made, for snapshots of a closed view
	volatile int snapping;        // a snapshot is on its way
	void *volatile snapshot;      // the latest, until bv_frame takes it
	void *volatile menu;
	volatile int menu_new, menu_closed;
	int menu_x, menu_y, menu_w, menu_h;
} views[VIEWS];

static int offscreen_mode; // GTK runs without X11: every view is offscreen

// Where bv_wayland named a display of our own (the Browser's compositor,
// wl_*.go), GTK runs on it instead: the views are windows there, shown,
// and the compositor hands their frames to Godot, and Godot's input to
// them. WebKit's processes find it by WAYLAND_DISPLAY, which is ours only
// while GTK runs (in the calls below that may start one), so that the
// programs Godot starts open on the desktop.
static char our_display[108]; // as long as a socket's path can be
static char *their_display, *their_backend, *their_im; // GLib's, or NULL if unset
static int composited;
// GTK may already be running on the desktop's display: Godot loads libdecor
// on Wayland, whose GTK plugin starts it. Then our display is a second one,
// and GDK's default only while GTK runs for the views. NULL where GTK has
// only the one.
static void *our_gdk, *their_gdk;
static int composited_gpu; // WebKit draws with the GPU there

static void copy(char *dst, int n, const char *src);

void bv_wayland(const char *socket, int gpu) {
	copy(our_display, sizeof our_display, socket);
	composited_gpu = gpu;
}

// GTK and WebKit make GL contexts of their own current on Godot's thread
// and leave them so: Godot's (in its Compatibility renderer) is made
// current again after each call that runs them.
static struct {
	void *(*eglGetCurrentDisplay)(void);
	void *(*eglGetCurrentContext)(void);
	void *(*eglGetCurrentSurface)(int which);
	unsigned (*eglMakeCurrent)(void *display, void *draw, void *read, void *context);
	void *(*glXGetCurrentDisplay)(void);
	void *(*glXGetCurrentContext)(void);
	unsigned long (*glXGetCurrentDrawable)(void);
	unsigned long (*glXGetCurrentReadDrawable)(void);
	int (*glXMakeContextCurrent)(void *display, unsigned long draw, unsigned long read, void *context);
} glf;

static struct {
	void *egl_display, *egl_context, *egl_draw, *egl_read;
	void *glx_display, *glx_context;
	unsigned long glx_draw, glx_read;
} saved;

// gl_load finds EGL's and GLX's functions, if Godot loaded them.
static void gl_load(void) {
	void *egl = dlopen("libEGL.so.1", RTLD_NOW | RTLD_GLOBAL | RTLD_NOLOAD);
	if (egl) {
		*(void **)&glf.eglGetCurrentDisplay = dlsym(egl, "eglGetCurrentDisplay");
		*(void **)&glf.eglGetCurrentContext = dlsym(egl, "eglGetCurrentContext");
		*(void **)&glf.eglGetCurrentSurface = dlsym(egl, "eglGetCurrentSurface");
		*(void **)&glf.eglMakeCurrent = dlsym(egl, "eglMakeCurrent");
		if (!glf.eglGetCurrentDisplay || !glf.eglGetCurrentContext || !glf.eglGetCurrentSurface || !glf.eglMakeCurrent) glf.eglGetCurrentContext = NULL;
	}
	void *glx = dlopen("libGLX.so.0", RTLD_NOW | RTLD_GLOBAL | RTLD_NOLOAD);
	if (!glx) glx = dlopen("libGL.so.1", RTLD_NOW | RTLD_GLOBAL | RTLD_NOLOAD);
	if (glx) {
		*(void **)&glf.glXGetCurrentDisplay = dlsym(glx, "glXGetCurrentDisplay");
		*(void **)&glf.glXGetCurrentContext = dlsym(glx, "glXGetCurrentContext");
		*(void **)&glf.glXGetCurrentDrawable = dlsym(glx, "glXGetCurrentDrawable");
		*(void **)&glf.glXGetCurrentReadDrawable = dlsym(glx, "glXGetCurrentReadDrawable");
		*(void **)&glf.glXMakeContextCurrent = dlsym(glx, "glXMakeContextCurrent");
		if (!glf.glXGetCurrentDisplay || !glf.glXGetCurrentDrawable || !glf.glXGetCurrentReadDrawable || !glf.glXMakeContextCurrent) glf.glXGetCurrentContext = NULL;
	}
}

static void ours(void);
static void theirs(void);

// enter readies Godot's thread for GTK and WebKit to run on, and leave
// puts it back as Godot had it.
static void enter(void) {
	saved.egl_context = glf.eglGetCurrentContext ? glf.eglGetCurrentContext() : NULL;
	if (saved.egl_context) {
		saved.egl_display = glf.eglGetCurrentDisplay();
		saved.egl_draw = glf.eglGetCurrentSurface(0x3059 /* EGL_DRAW */);
		saved.egl_read = glf.eglGetCurrentSurface(0x305A /* EGL_READ */);
	}
	saved.glx_context = glf.glXGetCurrentContext ? glf.glXGetCurrentContext() : NULL;
	if (saved.glx_context) {
		saved.glx_display = glf.glXGetCurrentDisplay();
		saved.glx_draw = glf.glXGetCurrentDrawable();
		saved.glx_read = glf.glXGetCurrentReadDrawable();
	}
	ours();
}

static void leave(void) {
	theirs();
	if (saved.egl_context && (glf.eglGetCurrentContext() != saved.egl_context || glf.eglGetCurrentSurface(0x3059) != saved.egl_draw || glf.eglGetCurrentSurface(0x305A) != saved.egl_read)) {
		glf.eglMakeCurrent(saved.egl_display, saved.egl_draw, saved.egl_read, saved.egl_context);
	}
	if (saved.glx_context && (glf.glXGetCurrentContext() != saved.glx_context || glf.glXGetCurrentDrawable() != saved.glx_draw)) {
		glf.glXMakeContextCurrent(saved.glx_display, saved.glx_draw, saved.glx_read, saved.glx_context);
	}
}

static void ours(void) {
	if (!composited) return;
	gtk.g_setenv("WAYLAND_DISPLAY", our_display, 1);
	gtk.g_setenv("GDK_BACKEND", "wayland", 1);
	gtk.g_setenv("GTK_IM_MODULE", "wayland", 1); // input methods are the compositor's, from Godot
	if (our_gdk) gtk.gdk_display_manager_set_default_display(gtk.gdk_display_manager_get(), our_gdk);
}

static void theirs(void) {
	if (!composited) return;
	if (their_display) gtk.g_setenv("WAYLAND_DISPLAY", their_display, 1);
	else gtk.g_unsetenv("WAYLAND_DISPLAY");
	if (their_backend) gtk.g_setenv("GDK_BACKEND", their_backend, 1);
	else gtk.g_unsetenv("GDK_BACKEND");
	if (their_im) gtk.g_setenv("GTK_IM_MODULE", their_im, 1);
	else gtk.g_unsetenv("GTK_IM_MODULE");
	if (our_gdk) gtk.gdk_display_manager_set_default_display(gtk.gdk_display_manager_get(), their_gdk);
}

// The event ring, written by callbacks and read by bv_event. The text of
// each event is GLib's (g_free).
#define EVENTS 256
static struct {
	int view, kind, id;
	char *text;
} events[EVENTS];
static volatile unsigned events_head, events_tail;

// push queues an event, taking text, which is GLib's.
static void push(int view, int kind, int id, char *text) {
	if (events_head - events_tail >= EVENTS) { // full: drop it
		gtk.g_free(text);
		return;
	}
	unsigned i = events_head % EVENTS;
	events[i].view = view;
	events[i].kind = kind;
	events[i].id = id;
	events[i].text = text;
	events_head++;
}

// Requests to Serve's origin, waiting for bv_respond: each holds a
// reference to its WebKitURISchemeRequest. A request's id is its slot plus
// REQUESTS times its generation, so that an old id doesn't answer the
// slot's next request.
#define REQUESTS 256
static struct {
	void *request;
	int view;
	unsigned generation;
} requests[REQUESTS];

static void finish_error(void *request, const char *message) {
	GError *error = gtk.g_error_new_literal(gtk.g_quark_from_static_string("Browser"), 1, message);
	gtk.webkit_uri_scheme_request_finish_error(request, error);
	gtk.g_error_free(error);
}

static void copy(char *dst, int n, const char *src) {
	int i = 0;
	if (src) {
		for (; i < n - 1 && src[i]; i++) dst[i] = src[i];
	}
	if (n > 0) dst[i] = 0;
}

// Callbacks (glibc TLS: static memory only).

static void on_load_changed(void *webview, int load_event, void *data) {
	int v = (int)(size_t)data;
	switch (load_event) {
	case 0: // WEBKIT_LOAD_STARTED
		views[v].failed = 0;
		break;
	case 3: // WEBKIT_LOAD_FINISHED, also after a failure
		if (!views[v].failed) push(v, BV_FINISHED, 0, NULL);
		break;
	}
}

static gboolean on_load_failed(void *webview, int load_event, const char *uri, GError *error, void *data) {
	int v = (int)(size_t)data;
	if (error && error->code == 302) { // cancelled: another load replaced it, or it was a download
		views[v].failed = 1; // not finished either
		return 0;
	}
	views[v].failed = 1;
	push(v, BV_FAILED, 0, gtk.g_strdup(error ? error->message : "the page could not be loaded"));
	return 0;
}

// on_create is a page opening a new window: Go opens it elsewhere.
static void *on_create(void *webview, void *action, void *data) {
	void *request = gtk.webkit_navigation_action_get_request(action);
	const char *uri = request ? gtk.webkit_uri_request_get_uri(request) : NULL;
	if (uri) push((int)(size_t)data, BV_OPEN, 0, gtk.g_strdup(uri));
	return NULL;
}

// What pages ask for, waiting for bv_allow or bv_files, each held.
#define ASKS 64
static void *asks[ASKS];

static int hold(void *request) {
	for (int i = 0; i < ASKS; i++) {
		if (!asks[i]) {
			asks[i] = gtk.g_object_ref(request);
			return i;
		}
	}
	return -1;
}

static gboolean on_permission(void *webview, void *request, void *data) {
	const char *type = gtk.g_type_name_from_instance(request), *kind = NULL;
	if (!strcmp(type, "WebKitUserMediaPermissionRequest")) {
		int audio = gtk.webkit_user_media_permission_is_for_audio_device(request);
		int video = gtk.webkit_user_media_permission_is_for_video_device(request);
		kind = audio && video ? "camera,microphone" : audio ? "microphone" : video ? "camera" : "screen";
	} else if (!strcmp(type, "WebKitGeolocationPermissionRequest")) {
		kind = "location";
	} else if (!strcmp(type, "WebKitNotificationPermissionRequest")) {
		kind = "notifications";
	} else if (!strcmp(type, "WebKitClipboardPermissionRequest")) {
		kind = "clipboard";
	} else if (!strcmp(type, "WebKitWebsiteDataAccessPermissionRequest")) {
		kind = "storage";
	} else {
		return 0; // the default: names of devices, taking the pointer
	}
	int id = hold(request);
	if (id < 0) return 0;
	push((int)(size_t)data, BV_ASK, id, gtk.g_strdup(kind));
	return 1;
}

// slot_of_print is the view in a print's file name.
static int slot_of_print(const char *path) {
	int pid, v = -1, n;
	const char *name = strrchr(path, '/');
	if (!name || sscanf(name, "/gd-print-%d-%d-%d.pdf", &pid, &v, &n) != 3) return -1;
	return v;
}

// on_print prints a page to a PDF, for Go to open: GTK's own dialog runs an
// event loop until it's closed, and nothing else would.
int getpid(void); // unistd.h has another dup
static void print_finished(void *operation, void *data) {
	char *path = data;
	if (path[0]) push(slot_of_print(path), BV_PRINTED, 0, gtk.g_strdup(path));
	free(path);
	gtk.g_object_unref(operation);
}

static void print_failed(void *operation, GError *error, void *data) {
	((char *)data)[0] = 0; // print_finished follows
}

static gboolean on_print(void *webview, void *operation, void *data) {
	const char *dir = gtk.g_getenv("XDG_RUNTIME_DIR");
	static int n;
	char path[4096];
	if (snprintf(path, sizeof path, "%s/gd-print-%d-%d-%d.pdf", dir ? dir : "/tmp", (int)getpid(), (int)(size_t)data, ++n) >= (int)sizeof path) return 1;
	char *uri = gtk.g_filename_to_uri(path, NULL, NULL);
	if (!uri) return 1;
	void *settings = gtk.gtk_print_settings_new();
	gtk.gtk_print_settings_set(settings, "printer", gtk.g_dgettext("gtk30", "Print to File"));
	gtk.gtk_print_settings_set(settings, "output-file-format", "pdf");
	gtk.gtk_print_settings_set(settings, "output-uri", uri);
	gtk.webkit_print_operation_set_print_settings(operation, settings);
	gtk.g_object_unref(settings);
	gtk.g_free(uri);
	gtk.g_object_ref(operation);
	char *mine = strdup(path);
	gtk.g_signal_connect_data(operation, "failed", (void *)print_failed, mine, NULL, 0);
	gtk.g_signal_connect_data(operation, "finished", (void *)print_finished, mine, NULL, 0);
	gtk.webkit_print_operation_print(operation);
	return 1;
}

static gboolean on_file_chooser(void *webview, void *request, void *data) {
	int id = hold(request);
	if (id < 0) return 0;
	const char *const *types = gtk.webkit_file_chooser_request_get_mime_types(request);
	size_t n = 3;
	for (int i = 0; types && types[i]; i++) n += strlen(types[i]) + 1;
	char *text = gtk.g_malloc(n);
	strcpy(text, gtk.webkit_file_chooser_request_get_select_multiple(request) ? "1\n" : "0\n");
	for (int i = 0; types && types[i]; i++) {
		if (i) strcat(text, ",");
		strcat(text, types[i]);
	}
	push((int)(size_t)data, BV_FILES, id, text);
	return 1;
}

static void on_script_message(void *manager, void *result, void *data) {
	void *value = gtk.webkit_javascript_result_get_js_value(result);
	push((int)(size_t)data, BV_MESSAGE, 0, value ? gtk.jsc_value_to_string(value) : NULL);
}

// on_evaluated is the callback of either way of running a script.
static void on_evaluated(void *webview, void *async_result, void *data) {
	int id = (int)(size_t)data;
	GError *error = NULL;
	void *value = NULL, *result = NULL;
	if (gtk.webkit_web_view_evaluate_javascript) {
		value = gtk.webkit_web_view_evaluate_javascript_finish(webview, async_result, &error);
	} else {
		result = gtk.webkit_web_view_run_javascript_finish(webview, async_result, &error);
		if (result) value = gtk.webkit_javascript_result_get_js_value(result);
	}
	if (error) {
		push(-1, BV_ERROR, id, gtk.g_strdup(error->message));
		gtk.g_error_free(error);
	} else {
		push(-1, BV_RESULT, id, value ? gtk.jsc_value_to_json(value, 0) : NULL); // NULL: undefined
	}
	if (result) {
		gtk.webkit_javascript_result_unref(result);
	} else if (value) {
		gtk.g_object_unref(value);
	}
}

// on_request queues a request to Serve's origin for Go.
static void on_request(void *request, void *data) {
	void *webview = gtk.webkit_uri_scheme_request_get_web_view(request);
	int v = 0;
	for (; v < VIEWS && !(views[v].used && views[v].webview == webview); v++) {}
	int slot = 0;
	for (; slot < REQUESTS && requests[slot].request; slot++) {}
	if (v == VIEWS || slot == REQUESTS || events_head - events_tail >= EVENTS) {
		finish_error(request, v == VIEWS ? "Browser: no view made this request" : "Browser: too many requests at once");
		return;
	}
	requests[slot].request = gtk.g_object_ref(request);
	requests[slot].view = v;
	requests[slot].generation = (requests[slot].generation + 1) % (1 << 20);
	push(v, BV_REQUEST, (int)(slot + REQUESTS * requests[slot].generation), NULL);
}

static gboolean on_button_press(void *widget, GdkEventButtonHead *event, void *data) {
	if (event && !event->send_event) views[(int)(size_t)data].clicked = 1;
	return 0; // WebKit still handles the click
}

static gboolean on_damage(void *widget, void *event, void *data) {
	views[(int)(size_t)data].damaged = 1;
	return 0;
}

static void on_snapshot(void *webview, void *result, void *data) {
	int v = (int)((size_t)data & 0xff);
	unsigned gen = (unsigned)((size_t)data >> 8);
	void *surface = gtk.webkit_web_view_get_snapshot_finish(webview, result, NULL);
	if (!views[v].used || views[v].gen != gen) {
		if (surface) gtk.cairo_surface_destroy(surface);
		return;
	}
	if (views[v].snapshot) gtk.cairo_surface_destroy(views[v].snapshot);
	views[v].snapshot = surface;
	views[v].snapping = 0;
}

typedef struct {
	int x, y, width, height;
} GdkRectangle;

static void on_menu_close(void *menu, void *data) {
	views[(int)(size_t)data].menu_closed = 1;
}

// on_show_option_menu keeps a <select>'s menu for Go to show.
static gboolean on_show_option_menu(void *webview, void *menu, void *event, GdkRectangle *rect, void *data) {
	int v = (int)(size_t)data;
	if (!gtk.webkit_option_menu_close) return 0;
	if (views[v].menu) {
		gtk.webkit_option_menu_close(views[v].menu);
		gtk.g_object_unref(views[v].menu);
	}
	views[v].menu = gtk.g_object_ref(menu);
	gtk.g_signal_connect_data(menu, "close", (void *)on_menu_close, data, NULL, 0);
	views[v].menu_x = rect->x, views[v].menu_y = rect->y, views[v].menu_w = rect->width, views[v].menu_h = rect->height;
	views[v].menu_closed = 0;
	views[v].menu_new = 1;
	return 1;
}

// on_context_menu refuses WebKit's context menu in an offscreen window,
// which has no screen to show it on; on the compositor, it's a popup.
static gboolean on_context_menu(void *webview, void *menu, void *event, void *hit, void *data) {
	return !composited;
}

// Loading.

#define OPTIONAL(lib, name) *(void **)&gtk.name = dlsym(lib, #name);

#define SYM(lib, name)                                         \
	if (!(*(void **)&gtk.name = dlsym(lib, #name))) {          \
		copy(err, errlen, "Browser: WebKitGTK is too old (" #name " is missing)"); \
		return -1;                                             \
	}

static void *context; // the views' WebKitWebContext
static int start(char *err, int errlen, const char *data_dir, int offscreen);
int bv_init(char *err, int errlen, const char *prgname, const char *data_dir, int offscreen) {
	offscreen_mode = offscreen;
	const int flags = RTLD_NOW | RTLD_GLOBAL;
	void *glib = dlopen("libglib-2.0.so.0", flags);
	void *gobject = dlopen("libgobject-2.0.so.0", flags);
	void *gdk = dlopen("libgdk-3.so.0", flags);
	void *gtk3 = dlopen("libgtk-3.so.0", flags);
	if (!glib || !gobject || !gdk || !gtk3) {
		copy(err, errlen, "Browser: GTK 3 is not installed");
		return -1;
	}
	void *webkit = dlopen("libwebkit2gtk-4.1.so.0", flags);
	if (!webkit) webkit = dlopen("libwebkit2gtk-4.0.so.37", flags);
	if (!webkit) {
		copy(err, errlen, "Browser: WebKitGTK is not installed (apt install libwebkit2gtk-4.1-0, dnf install webkit2gtk4.1, pacman -S webkit2gtk-4.1)");
		return -1;
	}
	void *jsc = dlopen("libjavascriptcoregtk-4.1.so.0", flags);
	if (!jsc) jsc = dlopen("libjavascriptcoregtk-4.0.so.18", flags);
	if (!jsc) jsc = webkit;
	void *x11 = dlopen("libX11.so.6", flags);
	if (!x11 && !offscreen) {
		copy(err, errlen, "Browser: libX11 is not installed");
		return -1;
	}
	void *cairo = dlopen("libcairo.so.2", flags);
	if (!cairo) {
		copy(err, errlen, "Browser: cairo is not installed");
		return -1;
	}
	SYM(glib, g_main_context_iteration)
	SYM(glib, g_setenv)
	SYM(glib, g_getenv)
	SYM(glib, g_unsetenv)
	SYM(glib, g_set_prgname)
	SYM(glib, g_strdup)
	SYM(glib, g_free)
	SYM(glib, g_error_free)
	SYM(gobject, g_object_unref)
	SYM(gobject, g_signal_connect_data)
	SYM(gtk3, gtk_init_check)
	SYM(gdk, gdk_display_get_default)
	SYM(gdk, gdk_display_open)
	SYM(gdk, gdk_display_manager_get)
	SYM(gdk, gdk_display_manager_set_default_display)
	if (offscreen) {
		OPTIONAL(gdk, gdk_x11_display_get_xdisplay)
		OPTIONAL(gdk, gdk_x11_window_get_xid)
	} else {
		SYM(gdk, gdk_x11_display_get_xdisplay)
		SYM(gdk, gdk_x11_window_get_xid)
	}
	SYM(gdk, gdk_window_get_scale_factor)
	SYM(gtk3, gtk_window_new)
	SYM(gtk3, gtk_container_add)
	SYM(gtk3, gtk_widget_realize)
	SYM(gtk3, gtk_widget_show_all)
	SYM(gtk3, gtk_widget_hide)
	SYM(gtk3, gtk_widget_destroy)
	SYM(gtk3, gtk_widget_grab_focus)
	SYM(gtk3, gtk_widget_get_window)
	SYM(gtk3, gtk_window_move)
	SYM(gtk3, gtk_window_resize)
	SYM(gtk3, gtk_widget_set_size_request)
	SYM(gdk, gdk_screen_get_default)
	SYM(gdk, gdk_screen_get_rgba_visual)
	SYM(gtk3, gtk_widget_set_visual)
	SYM(gtk3, gtk_widget_set_app_paintable)
	SYM(gdk, gdk_window_input_shape_combine_region)
	SYM(cairo, cairo_region_create)
	SYM(cairo, cairo_region_union_rectangle)
	SYM(cairo, cairo_region_destroy)
	SYM(webkit, webkit_web_view_load_uri)
	SYM(webkit, webkit_web_view_go_back)
	SYM(webkit, webkit_web_view_go_forward)
	SYM(webkit, webkit_web_view_reload)
	SYM(webkit, webkit_web_view_stop_loading)
	SYM(webkit, webkit_web_view_get_uri)
	SYM(webkit, webkit_navigation_action_get_request)
	SYM(gobject, g_type_name_from_instance)
	SYM(webkit, webkit_permission_request_allow)
	SYM(gtk3, gtk_print_settings_new)
	SYM(gtk3, gtk_print_settings_set)
	SYM(webkit, webkit_print_operation_set_print_settings)
	SYM(webkit, webkit_print_operation_print)
	SYM(glib, g_dgettext)
	SYM(glib, g_filename_to_uri)
	SYM(webkit, webkit_permission_request_deny)
	SYM(webkit, webkit_user_media_permission_is_for_audio_device)
	SYM(webkit, webkit_user_media_permission_is_for_video_device)
	SYM(webkit, webkit_file_chooser_request_get_mime_types)
	SYM(webkit, webkit_file_chooser_request_get_select_multiple)
	SYM(webkit, webkit_file_chooser_request_select_files)
	SYM(webkit, webkit_file_chooser_request_cancel)
	SYM(webkit, webkit_uri_request_get_uri)
	SYM(webkit, webkit_web_view_get_title)
	SYM(webkit, webkit_web_view_is_loading)
	SYM(webkit, webkit_web_view_set_background_color)
	SYM(webkit, webkit_web_view_get_user_content_manager)
	SYM(webkit, webkit_user_content_manager_register_script_message_handler)
	SYM(webkit, webkit_user_script_new)
	SYM(webkit, webkit_user_content_manager_add_script)
	SYM(webkit, webkit_user_script_unref)
	SYM(webkit, webkit_user_script_new_for_world)
	SYM(webkit, webkit_get_major_version)
	SYM(webkit, webkit_get_minor_version)
	SYM(webkit, webkit_get_micro_version)
	SYM(webkit, webkit_javascript_result_get_js_value)
	SYM(webkit, webkit_javascript_result_unref)
	OPTIONAL(webkit, webkit_web_view_evaluate_javascript)
	OPTIONAL(webkit, webkit_web_view_evaluate_javascript_finish)
	if (!gtk.webkit_web_view_evaluate_javascript || !gtk.webkit_web_view_evaluate_javascript_finish) {
		gtk.webkit_web_view_evaluate_javascript = NULL;
		SYM(webkit, webkit_web_view_run_javascript)
		SYM(webkit, webkit_web_view_run_javascript_finish)
	}
	SYM(gobject, g_object_ref)
	SYM(glib, g_malloc)
	SYM(glib, g_realloc)
	SYM(glib, g_quark_from_static_string)
	SYM(glib, g_error_new_literal)
	void *gio = dlopen("libgio-2.0.so.0", flags);
	if (!gio) {
		copy(err, errlen, "Browser: GIO is not installed");
		return -1;
	}
	SYM(gio, g_memory_input_stream_new_from_data)
	SYM(gio, g_input_stream_read_all)
	SYM(webkit, webkit_web_context_get_default)
	SYM(webkit, webkit_website_data_manager_new)
	SYM(webkit, webkit_web_context_new_with_website_data_manager)
	SYM(webkit, webkit_web_view_new_with_context)
	SYM(webkit, webkit_web_view_get_type)
	SYM(gobject, g_object_new)
	OPTIONAL(webkit, webkit_website_policies_new_with_policies)
	SYM(webkit, webkit_web_context_register_uri_scheme)
	SYM(webkit, webkit_web_context_get_security_manager)
	SYM(webkit, webkit_security_manager_register_uri_scheme_as_secure)
	SYM(webkit, webkit_security_manager_register_uri_scheme_as_cors_enabled)
	SYM(webkit, webkit_uri_scheme_request_get_uri)
	SYM(webkit, webkit_uri_scheme_request_get_web_view)
	SYM(webkit, webkit_uri_scheme_request_finish)
	SYM(webkit, webkit_uri_scheme_request_finish_error)
	OPTIONAL(webkit, webkit_uri_scheme_request_get_http_method)
	OPTIONAL(webkit, webkit_uri_scheme_request_get_http_headers)
	OPTIONAL(webkit, webkit_uri_scheme_request_get_http_body)
	OPTIONAL(webkit, webkit_uri_scheme_response_new)
	OPTIONAL(webkit, webkit_uri_scheme_response_set_status)
	OPTIONAL(webkit, webkit_uri_scheme_response_set_content_type)
	OPTIONAL(webkit, webkit_uri_scheme_response_set_http_headers)
	OPTIONAL(webkit, webkit_uri_scheme_request_finish_with_response)
	// libsoup is already loaded, by WebKit: whichever one it uses.
	void *soup = dlopen("libsoup-3.0.so.0", flags);
	if (!soup || !dlsym(soup, "soup_message_headers_iter_init")) soup = dlopen("libsoup-2.4.so.1", flags);
	if (soup) {
		OPTIONAL(soup, soup_message_headers_new)
		OPTIONAL(soup, soup_message_headers_append)
		OPTIONAL(soup, soup_message_headers_iter_init)
		OPTIONAL(soup, soup_message_headers_iter_next)
	}
	if (!gtk.soup_message_headers_new || !gtk.soup_message_headers_append || !gtk.soup_message_headers_iter_init || !gtk.soup_message_headers_iter_next) {
		gtk.webkit_uri_scheme_request_get_http_headers = NULL;
		gtk.webkit_uri_scheme_response_set_http_headers = NULL;
	}
	if (!gtk.webkit_uri_scheme_response_new || !gtk.webkit_uri_scheme_response_set_status || !gtk.webkit_uri_scheme_response_set_content_type) {
		gtk.webkit_uri_scheme_request_finish_with_response = NULL;
	}
	SYM(jsc, jsc_value_to_string)
	SYM(jsc, jsc_value_to_json)
	SYM(gtk3, gtk_offscreen_window_new)
	SYM(gtk3, gtk_window_set_decorated)
	SYM(gtk3, gtk_window_set_title)
	SYM(gtk3, gtk_offscreen_window_get_surface)
	SYM(webkit, webkit_web_view_get_settings)
	SYM(webkit, webkit_settings_set_hardware_acceleration_policy)
	SYM(webkit, webkit_web_view_set_zoom_level)
	SYM(gdk, gdk_event_new)
	SYM(gdk, gdk_event_free)
	SYM(gdk, gdk_event_set_device)
	SYM(gtk3, gtk_main_do_event)
	SYM(gdk, gdk_display_get_default_seat)
	SYM(gdk, gdk_seat_get_pointer)
	SYM(gdk, gdk_seat_get_keyboard)
	SYM(gdk, gdk_keymap_get_for_display)
	SYM(gdk, gdk_keymap_get_entries_for_keyval)
	SYM(gdk, gdk_window_get_cursor)
	SYM(gdk, gdk_cursor_new_from_name)
	SYM(glib, g_get_monotonic_time)
	SYM(cairo, cairo_surface_flush)
	SYM(cairo, cairo_surface_get_type)
	SYM(cairo, cairo_image_surface_get_data)
	SYM(cairo, cairo_image_surface_get_width)
	SYM(cairo, cairo_image_surface_get_height)
	SYM(cairo, cairo_image_surface_get_stride)
	SYM(cairo, cairo_image_surface_create)
	SYM(cairo, cairo_create)
	SYM(cairo, cairo_set_source_surface)
	SYM(cairo, cairo_set_operator)
	SYM(cairo, cairo_paint)
	SYM(cairo, cairo_destroy)
	SYM(cairo, cairo_surface_destroy)
	SYM(webkit, webkit_web_view_get_snapshot)
	SYM(webkit, webkit_web_view_get_snapshot_finish)
	SYM(cairo, cairo_surface_reference)
	OPTIONAL(webkit, webkit_option_menu_get_n_items)
	OPTIONAL(webkit, webkit_option_menu_get_item)
	OPTIONAL(webkit, webkit_option_menu_item_get_label)
	OPTIONAL(webkit, webkit_option_menu_item_is_group_label)
	OPTIONAL(webkit, webkit_option_menu_item_is_enabled)
	OPTIONAL(webkit, webkit_option_menu_item_is_selected)
	OPTIONAL(webkit, webkit_option_menu_activate_item)
	OPTIONAL(webkit, webkit_option_menu_close)
	if (offscreen) goto x11_done;
	SYM(x11, XReparentWindow)
	SYM(x11, XSetInputFocus)
	SYM(x11, XGetInputFocus)
	SYM(x11, XQueryPointer)
	SYM(x11, XFlush)
	SYM(x11, XGetWindowAttributes)
	SYM(x11, XSelectInput)
	SYM(x11, XDefaultRootWindow)
	SYM(x11, XTranslateCoordinates)
	SYM(x11, XQueryTree)
	SYM(x11, XFree)
	SYM(x11, XConfigureWindow)
	SYM(gdk, gdk_screen_is_composited)
	SYM(gdk, gdk_x11_display_error_trap_push)
	SYM(gdk, gdk_x11_display_error_trap_pop_ignored)
x11_done:

	// The GTK window has to be an X11 window to be a child of Godot's. An
	// offscreen window isn't shown, so any display does.
	if (!offscreen) gtk.g_setenv("GDK_BACKEND", "x11", 1);
	// NVIDIA's driver refuses the buffers that GStreamer uploads for WebKit's
	// OpenGL video sink when a video is decoded on the processor, and GStreamer
	// doesn't notice: the picture stays empty, which is green. WebKit's other
	// sink converts each picture on the processor, whatever decoded it. This
	// is for the web processes, which WebKit may start at any time. What the
	// user has set stays.
	// https://gitlab.freedesktop.org/gstreamer/gstreamer/-/work_items/5313
	struct stat nvidia;
	if (!stat("/proc/driver/nvidia/version", &nvidia) || !stat("/dev/nvidiactl", &nvidia)) {
		gtk.g_setenv("WEBKIT_GST_DISABLE_GL_SINK", "1", 0);
	}
	if (offscreen && our_display[0]) {
		composited = 1;
		their_display = gtk.g_strdup(gtk.g_getenv("WAYLAND_DISPLAY"));
		their_backend = gtk.g_strdup(gtk.g_getenv("GDK_BACKEND"));
		their_im = gtk.g_strdup(gtk.g_getenv("GTK_IM_MODULE"));
	}
	// WebKit keeps the site data (cookies, storage) of the program by
	// this name, in ~/.local/share/<prgname>, unless given a data_dir.
	gtk.g_set_prgname(prgname);
	gl_load();
	enter();
	int ok = start(err, errlen, data_dir, offscreen);
	leave();
	return ok;
}

// start opens GTK's display and readies WebKit, for bv_init.
static int start(char *err, int errlen, const char *data_dir, int offscreen) {
	void *running = composited ? gtk.gdk_display_get_default() : NULL;
	if (!gtk.gtk_init_check(NULL, NULL)) {
		copy(err, errlen, composited ? "Browser: GTK cannot open the Browser's Wayland display" : offscreen ? "Browser: GTK cannot open the display" : "Browser: GTK cannot open the X11 display");
		return -1;
	}
	if (running) { // gtk_init_check did nothing
		void *display = gtk.gdk_display_open(our_display);
		if (!display) {
			copy(err, errlen, "Browser: GTK cannot open the Browser's Wayland display");
			return -1;
		}
		their_gdk = running;
		our_gdk = display;
		gtk.gdk_display_manager_set_default_display(gtk.gdk_display_manager_get(), our_gdk);
	}
	if (!offscreen) gdk_xdisplay = gtk.gdk_x11_display_get_xdisplay(gtk.gdk_display_get_default());

	context = gtk.webkit_web_context_get_default();
	if (data_dir[0]) {
		char cache[4096];
		snprintf(cache, sizeof cache, "%s/cache", data_dir);
		void *manager = gtk.webkit_website_data_manager_new("base-data-directory", data_dir, "base-cache-directory", cache, NULL);
		context = gtk.webkit_web_context_new_with_website_data_manager(manager); // it holds the manager
		gtk.g_object_unref(manager);
	}
	gtk.webkit_web_context_register_uri_scheme(context, "gd", (void *)on_request, NULL, NULL);
	void *security = gtk.webkit_web_context_get_security_manager(context);
	gtk.webkit_security_manager_register_uri_scheme_as_secure(security, "gd");
	gtk.webkit_security_manager_register_uri_scheme_as_cors_enabled(security, "gd");
	return 0;
}

// fix_parent stops Godot taking the view's resizes for its own window's.
// Godot asks for SubstructureNotify on its window, and handles a child's
// ConfigureNotify as if it were about the window itself (the event's
// window is the parent's), so it would shrink to the view's size.
static void fix_parent(void *godot_display, XWindow parent) {
	for (int i = 0; i < VIEWS; i++) {
		if (views[i].used && views[i].parent == parent) return; // already done
	}
	if (!godot_display) return;
	XWindowAttributes attributes;
	if (!gtk.XGetWindowAttributes(godot_display, parent, &attributes)) return;
	const long substructure = (1L << 19) | (1L << 20); // SubstructureNotifyMask, SubstructureRedirectMask
	if (attributes.your_event_mask & substructure) {
		gtk.XSelectInput(godot_display, parent, attributes.your_event_mask & ~substructure);
		gtk.XFlush(godot_display);
	}
}

static int autoplay;
void bv_autoplay(int on) { autoplay = on; }

static void *make_view(void) {
	if (!autoplay || !gtk.webkit_website_policies_new_with_policies) return gtk.webkit_web_view_new_with_context(context);
	void *policies = gtk.webkit_website_policies_new_with_policies("autoplay", 0 /* WEBKIT_AUTOPLAY_ALLOW */, NULL);
	void *webview = gtk.g_object_new(gtk.webkit_web_view_get_type(), "web-context", context, "website-policies", policies, NULL);
	gtk.g_object_unref(policies);
	return webview;
}

static int bv_new_(unsigned long parent, unsigned long godot_display, const char *shim) {
	int v = 0;
	for (; v < VIEWS && views[v].used; v++) {}
	if (v == VIEWS) return -1;
	fix_parent((void *)godot_display, parent);

	void *webview = make_view();
	if (shim && shim[0]) { // else the build can't run scripts (see errScripts)
		void *manager = gtk.webkit_web_view_get_user_content_manager(webview);
		void *script = gtk.webkit_user_script_new(shim, 0 /* every frame: gd is only made in the top one */, 0 /* document start */, NULL, NULL);
		gtk.webkit_user_content_manager_add_script(manager, script);
		gtk.webkit_user_script_unref(script);
		gtk.webkit_user_content_manager_register_script_message_handler(manager, "gd", NULL);
		gtk.g_signal_connect_data(manager, "script-message-received::gd", (void *)on_script_message, (void *)(size_t)v, NULL, 0);
	}
	void *window = gtk.gtk_window_new(1); // GTK_WINDOW_POPUP: not decorated, not managed
	// With an alpha channel, so that a transparent page can show Godot's
	// window under it.
	void *visual = gtk.gdk_screen_get_rgba_visual(gtk.gdk_screen_get_default());
	if (visual) {
		gtk.gtk_widget_set_visual(window, visual);
		gtk.gtk_widget_set_app_paintable(window, 1);
	}
	gtk.gtk_container_add(window, webview);
	gtk.gtk_window_resize(window, 100, 100);
	gtk.gtk_widget_realize(window);
	gtk.gtk_widget_grab_focus(webview);
	gtk.g_signal_connect_data(webview, "load-changed", (void *)on_load_changed, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "load-failed", (void *)on_load_failed, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "create", (void *)on_create, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "permission-request", (void *)on_permission, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "print", (void *)on_print, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "run-file-chooser", (void *)on_file_chooser, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "button-press-event", (void *)on_button_press, (void *)(size_t)v, NULL, 0);

	XWindow xid = gtk.gdk_x11_window_get_xid(gtk.gtk_widget_get_window(window));
	gtk.XReparentWindow(gdk_xdisplay, xid, (XWindow)parent, 0, 0);
	gtk.XFlush(gdk_xdisplay);

	views[v].used = 1;
	views[v].window = window;
	views[v].webview = webview;
	views[v].xid = xid;
	views[v].parent = parent;
	views[v].x = 0;
	views[v].y = 0;
	views[v].w = 100;
	views[v].h = 100;
	views[v].scale = 1;
	views[v].shown = 0;
	views[v].overlay = 0;
	views[v].failed = 0;
	views[v].clicked = 0;
	return v;
}

static void bv_script_(int v, const char *source, const char *world) {
	void *script = world ? gtk.webkit_user_script_new_for_world(source, 0, 0, world, NULL, NULL) : gtk.webkit_user_script_new(source, 0, 0, NULL, NULL);
	gtk.webkit_user_content_manager_add_script(gtk.webkit_web_view_get_user_content_manager(views[v].webview), script);
	gtk.webkit_user_script_unref(script);
}

int bv_version(int *minor, int *micro) {
	*minor = (int)gtk.webkit_get_minor_version();
	*micro = (int)gtk.webkit_get_micro_version();
	return (int)gtk.webkit_get_major_version();
}

static void bv_close_(int v) {
	gtk.webkit_web_view_stop_loading(views[v].webview);
	gtk.gtk_widget_destroy(views[v].window); // and the web view in it
	if (views[v].copy) gtk.cairo_surface_destroy(views[v].copy);
	views[v].copy = views[v].frame = NULL;
	if (views[v].menu) gtk.g_object_unref(views[v].menu);
	views[v].menu = NULL;
	if (views[v].snapshot) gtk.cairo_surface_destroy(views[v].snapshot);
	views[v].snapshot = NULL;
	views[v].gen++; // a snapshot on its way is dropped
	views[v].used = 0;
	views[v].window = views[v].webview = NULL;
	for (int i = 0; i < REQUESTS; i++) {
		if (requests[i].request && requests[i].view == v) {
			finish_error(requests[i].request, "Browser: the page was closed");
			gtk.g_object_unref(requests[i].request);
			requests[i].request = NULL;
		}
	}
	for (unsigned i = events_tail; i != events_head; i++) {
		if (events[i % EVENTS].view == v) events[i % EVENTS].view = -2; // dropped
	}
}

static void bv_eval_(int v, const char *script, int id) {
	void *callback = id ? (void *)on_evaluated : NULL;
	if (gtk.webkit_web_view_evaluate_javascript) {
		gtk.webkit_web_view_evaluate_javascript(views[v].webview, script, -1, NULL, NULL, NULL, callback, (void *)(size_t)id);
	} else {
		gtk.webkit_web_view_run_javascript(views[v].webview, script, NULL, callback, (void *)(size_t)id);
	}
}

static void bv_load_(int v, const char *uri) {
	gtk.webkit_web_view_load_uri(views[v].webview, uri);
}
static void bv_back_(int v) {
	gtk.webkit_web_view_go_back(views[v].webview);
}
static void bv_forward_(int v) {
	gtk.webkit_web_view_go_forward(views[v].webview);
}
static void bv_reload_(int v) {
	gtk.webkit_web_view_reload(views[v].webview);
}
static void bv_stop_(int v) { gtk.webkit_web_view_stop_loading(views[v].webview); }
static int bv_loading_(int v) { return gtk.webkit_web_view_is_loading(views[v].webview) != 0; }
static void bv_uri_(int v, char *buf, int n) { copy(buf, n, gtk.webkit_web_view_get_uri(views[v].webview)); }
static void bv_title_(int v, char *buf, int n) { copy(buf, n, gtk.webkit_web_view_get_title(views[v].webview)); }

// position moves the view to its place: GTK thinks its window is a
// toplevel, so it moves it in its X parent's coordinates, Godot's window's
// or the screen's.
static void position(int v) {
	int x = views[v].x, y = views[v].y;
	if (views[v].overlay) {
		XWindow child;
		gtk.XTranslateCoordinates(gdk_xdisplay, views[v].parent, gtk.XDefaultRootWindow(gdk_xdisplay), 0, 0, &views[v].ox, &views[v].oy, &child);
		x += views[v].ox / views[v].scale;
		y += views[v].oy / views[v].scale;
	}
	gtk.gtk_window_move(views[v].window, x, y);
}

// toplevel is the ancestor of w that is a child of the screen's root.
static XWindow toplevel(XWindow w) {
	for (;;) {
		XWindow root, parent, *children = NULL;
		unsigned int n;
		if (!gtk.XQueryTree(gdk_xdisplay, w, &root, &parent, &children, &n)) return w;
		if (children) gtk.XFree(children);
		if (!parent || parent == root) return w;
		w = parent;
	}
}

// restack puts an overlay just above Godot's window, so it stays under the
// windows above Godot's.
static void restack(int v) {
	XWindowChanges changes = {0};
	changes.sibling = views[v].top;
	changes.stack_mode = 0; // Above
	void *display = gtk.gdk_display_get_default();
	gtk.gdk_x11_display_error_trap_push(display);
	gtk.XConfigureWindow(gdk_xdisplay, views[v].xid, (1 << 5) | (1 << 6), &changes); // CWSibling, CWStackMode
	gtk.gdk_x11_display_error_trap_pop_ignored(display);
}

// below is true when an overlay isn't above Godot's window.
static int below(int v) {
	XWindow root, parent, *children = NULL;
	unsigned int n;
	if (!gtk.XQueryTree(gdk_xdisplay, gtk.XDefaultRootWindow(gdk_xdisplay), &root, &parent, &children, &n)) return 0;
	int top = -1, self = -1;
	for (unsigned int i = 0; i < n; i++) { // bottom to top
		if (children[i] == views[v].top) top = i;
		if (children[i] == views[v].xid) self = i;
	}
	if (children) gtk.XFree(children);
	return top >= 0 && self >= 0 && self < top;
}

static void bv_place_(int v, int x, int y, int w, int h, int window_width) {
	if (views[v].offscreen) { // drawn at Godot's size, wherever Go puts it
		if (w < 1) w = 1;
		if (h < 1) h = 1;
		if (w == views[v].w && h == views[v].h) return;
		views[v].w = w, views[v].h = h;
		// An offscreen window is the size its child asks for.
		gtk.gtk_widget_set_size_request(views[v].webview, w, h);
		gtk.gtk_window_resize(views[v].window, w, h);
		return;
	}
	// Godot's pixels are X pixels; GTK may scale by a whole number.
	int scale = gtk.gdk_window_get_scale_factor(gtk.gtk_widget_get_window(views[v].window));
	if (scale < 1) scale = 1;
	(void)window_width; // X pixels are Godot's
	x /= scale, y /= scale, w /= scale, h /= scale;
	if (w < 1) w = 1;
	if (h < 1) h = 1;
	views[v].scale = scale;
	if (x == views[v].x && y == views[v].y && w == views[v].w && h == views[v].h) return;
	views[v].x = x, views[v].y = y, views[v].w = w, views[v].h = h;
	position(v);
	gtk.gtk_window_resize(views[v].window, w, h);
}

static void bv_show_(int v, int shown) {
	if (shown == views[v].shown) return;
	views[v].shown = shown;
	if (views[v].offscreen) { // keeps drawing while hidden, for its next frame
		views[v].damaged = 1;
		return;
	}
	if (shown) {
		gtk.gtk_widget_show_all(views[v].window);
		// A move made while hidden may not stick.
		position(v);
		if (views[v].overlay) restack(v);
	} else {
		gtk.gtk_widget_hide(views[v].window);
	}
}

static void bv_transparent_(int v, int on) {
	GdkRGBA color = {1, 1, 1, on ? 0 : 1};
	gtk.webkit_web_view_set_background_color(views[v].webview, &color);
	if (views[v].offscreen) { // Godot blends it
		views[v].clear = on;
		views[v].damaged = 1;
		return;
	}
	// Without a compositor, nothing blends windows: the page stays in
	// Godot's window, with black for its background.
	if (on && !views[v].overlay && gtk.gdk_screen_is_composited(gtk.gdk_screen_get_default())) {
		views[v].overlay = 1;
		views[v].top = toplevel(views[v].parent);
		gtk.XReparentWindow(gdk_xdisplay, views[v].xid, gtk.XDefaultRootWindow(gdk_xdisplay), 0, 0);
		position(v);
		restack(v);
		gtk.XFlush(gdk_xdisplay);
	} else if (!on && views[v].overlay) {
		views[v].overlay = 0;
		gtk.XReparentWindow(gdk_xdisplay, views[v].xid, views[v].parent, 0, 0);
		position(v);
		gtk.XFlush(gdk_xdisplay);
	}
}

static void bv_hits_(int v, const int *xywh, int n, int width) {
	if (views[v].offscreen) return; // Go routes Godot's input itself
	void *window = gtk.gtk_widget_get_window(views[v].window);
	if (n < 0) {
		gtk.gdk_window_input_shape_combine_region(window, NULL, 0, 0);
		return;
	}
	void *region = gtk.cairo_region_create();
	for (int i = 0; i < n; i++) {
		cairo_rectangle_int_t r = {xywh[4 * i], xywh[4 * i + 1], xywh[4 * i + 2], xywh[4 * i + 3]};
		gtk.cairo_region_union_rectangle(region, &r);
	}
	gtk.gdk_window_input_shape_combine_region(window, region, 0, 0);
	gtk.cairo_region_destroy(region);
}

static void bv_pump_(void) {
	for (int i = 0; i < 100 && gtk.g_main_context_iteration(NULL, 0); i++) {}
	// Overlays follow Godot's window as it moves, and go back above it
	// when it's raised.
	for (int v = 0; v < VIEWS; v++) {
		if (!views[v].used || !views[v].overlay || !views[v].shown) continue;
		int ox, oy;
		XWindow child;
		gtk.XTranslateCoordinates(gdk_xdisplay, views[v].parent, gtk.XDefaultRootWindow(gdk_xdisplay), 0, 0, &ox, &oy, &child);
		if (ox != views[v].ox || oy != views[v].oy) {
			position(v);
			gtk.XFlush(gdk_xdisplay);
		}
		if (++views[v].frames >= 10) {
			views[v].frames = 0;
			if (below(v)) {
				restack(v);
				gtk.XFlush(gdk_xdisplay);
			}
		}
	}
}

static char *taken; // the text of the event bv_event returned last

int bv_event(int *view, int *kind, int *id, const char **text, int *n) {
	gtk.g_free(taken);
	taken = NULL;
	while (events_tail != events_head) {
		unsigned i = events_tail % EVENTS;
		taken = events[i].text;
		events[i].text = NULL;
		events_tail++;
		if (events[i].view == -2) { // its view was closed
			gtk.g_free(taken);
			taken = NULL;
			continue;
		}
		*view = events[i].view;
		*kind = events[i].kind;
		*id = events[i].id;
		*text = taken;
		*n = 0;
		if (taken) while (taken[*n]) (*n)++;
		return 1;
	}
	return 0;
}

// bv_focus gives a view keyboard focus when it's clicked, which no window
// manager does for a child window, and gives it back to Godot's window
// when the user clicks outside the view.
void bv_focus(void) {
	if (!gdk_xdisplay) return; // offscreen views get focus from Go
	int any = 0;
	for (int v = 0; v < VIEWS; v++) {
		if (!views[v].used) continue;
		any = 1;
		if (views[v].clicked) {
			views[v].clicked = 0;
			gtk.XSetInputFocus(gdk_xdisplay, views[v].xid, 2 /* RevertToParent */, 0 /* CurrentTime */);
			gtk.XFlush(gdk_xdisplay);
		}
	}
	if (!any) return;
	XWindow focus = 0;
	int revert;
	gtk.XGetInputFocus(gdk_xdisplay, &focus, &revert);
	for (int v = 0; v < VIEWS; v++) {
		if (!views[v].used || views[v].xid != focus) continue;
		XWindow root, child;
		int rx, ry, wx, wy;
		unsigned int mask;
		// An overlay is a child of the screen's root.
		XWindow in = views[v].overlay ? gtk.XDefaultRootWindow(gdk_xdisplay) : views[v].parent;
		if (gtk.XQueryPointer(gdk_xdisplay, in, &root, &child, &rx, &ry, &wx, &wy, &mask) &&
		    (mask & (0x1f << 8)) && child != views[v].xid) { // a button is held outside the view
			gtk.XSetInputFocus(gdk_xdisplay, views[v].parent, 2, 0);
			gtk.XFlush(gdk_xdisplay);
		}
		break;
	}
}

// Serve's origin. These run on Go's thread, so they can use libc.

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>

static int request_slot(int id) {
	if (id < 0) return -1;
	int slot = id % REQUESTS;
	if (!requests[slot].request || requests[slot].generation != (unsigned)(id / REQUESTS)) return -1;
	return slot;
}

static char *dup_n(const char *s, size_t n) {
	char *d = malloc(n + 1);
	if (n) memcpy(d, s, n);
	d[n] = 0;
	return d;
}

static char *dup(const char *s) { return dup_n(s ? s : "", s ? strlen(s) : 0); }

void bv_free(void *p) { free(p); }

int bv_request(int id, char **method, char **url, char **header) {
	int slot = request_slot(id);
	if (slot < 0) return 0;
	void *request = requests[slot].request;
	const char *m = gtk.webkit_uri_scheme_request_get_http_method ? gtk.webkit_uri_scheme_request_get_http_method(request) : NULL;
	*method = dup(m ? m : "GET");
	*url = dup(gtk.webkit_uri_scheme_request_get_uri(request));

	size_t n = 0, size = 256;
	char *text = malloc(size);
	text[0] = 0;
	void *headers = gtk.webkit_uri_scheme_request_get_http_headers ? gtk.webkit_uri_scheme_request_get_http_headers(request) : NULL;
	if (headers) {
		void *iter[8]; // SoupMessageHeadersIter: a few pointers
		const char *name, *value;
		gtk.soup_message_headers_iter_init(iter, headers);
		while (gtk.soup_message_headers_iter_next(iter, &name, &value)) {
			size_t ln = strlen(name), lv = strlen(value);
			while (n + ln + lv + 4 > size) text = realloc(text, size *= 2);
			memcpy(text + n, name, ln), n += ln;
			text[n++] = ':', text[n++] = ' ';
			memcpy(text + n, value, lv), n += lv;
			text[n++] = '\n';
			text[n] = 0;
		}
	}
	*header = text;
	return 1;
}

void bv_body(int id, void **body, long *body_n) {
	*body = NULL;
	*body_n = 0;
	int slot = request_slot(id);
	if (slot < 0) return;
	void *request = requests[slot].request;
	void *stream = gtk.webkit_uri_scheme_request_get_http_body ? gtk.webkit_uri_scheme_request_get_http_body(request) : NULL;
	if (stream) {
		size_t have = 0, cap = 0;
		char *data = NULL;
		for (;;) {
			if (cap - have < 65536) data = realloc(data, cap = cap * 2 + 65536);
			size_t got = 0;
			GError *error = NULL;
			gboolean ok = gtk.g_input_stream_read_all(stream, data + have, cap - have, &got, NULL, &error);
			if (error) gtk.g_error_free(error);
			have += got;
			if (!ok || got < cap - (have - got)) break;
		}
		gtk.g_object_unref(stream);
		*body = data;
		*body_n = (long)have;
	}
}

static void bv_respond_(int id, int status, const char *header, const void *body, long body_n) {
	int slot = request_slot(id);
	if (slot < 0) return;
	void *request = requests[slot].request;
	requests[slot].request = NULL;
	if (!status) { // a download that Go saved: its page stays
		GError *error = gtk.g_error_new_literal(gtk.g_quark_from_static_string("WebKitNetworkError"), 302, "cancelled");
		gtk.webkit_uri_scheme_request_finish_error(request, error);
		gtk.g_error_free(error);
		gtk.g_object_unref(request);
		return;
	}

	// The body is GLib's, which frees it with the stream.
	void *data = gtk.g_malloc(body_n > 0 ? (size_t)body_n : 1);
	if (body_n > 0) memcpy(data, body, (size_t)body_n);
	void *stream = gtk.g_memory_input_stream_new_from_data(data, body_n, gtk.g_free);

	char *content_type = NULL;
	void *headers = gtk.webkit_uri_scheme_response_set_http_headers ? gtk.soup_message_headers_new(1 /* SOUP_MESSAGE_HEADERS_RESPONSE */) : NULL;
	for (const char *line = header; line && *line;) {
		const char *end = strchr(line, '\n');
		size_t n = end ? (size_t)(end - line) : strlen(line);
		const char *colon = memchr(line, ':', n);
		if (colon) {
			char *name = dup_n(line, (size_t)(colon - line));
			const char *v = colon + 1;
			while (v < line + n && *v == ' ') v++;
			char *value = dup_n(v, (size_t)(line + n - v));
			if (strcasecmp(name, "Content-Type") == 0 && !content_type) content_type = dup(value);
			if (headers) gtk.soup_message_headers_append(headers, name, value);
			free(name);
			free(value);
		}
		line = end ? end + 1 : NULL;
	}

	if (gtk.webkit_uri_scheme_request_finish_with_response) {
		void *response = gtk.webkit_uri_scheme_response_new(stream, body_n);
		gtk.webkit_uri_scheme_response_set_status(response, (unsigned)status, NULL);
		if (content_type) gtk.webkit_uri_scheme_response_set_content_type(response, content_type);
		if (headers) {
			gtk.webkit_uri_scheme_response_set_http_headers(response, headers); // takes it
			headers = NULL;
		}
		gtk.webkit_uri_scheme_request_finish_with_response(request, response);
		gtk.g_object_unref(response);
	} else {
		gtk.webkit_uri_scheme_request_finish(request, stream, body_n, content_type);
	}
	gtk.g_object_unref(stream);
	free(content_type);
	gtk.g_object_unref(request);
}

// Offscreen views (Wayland). These run on Go's thread, like the above.

static int bv_new_offscreen_(const char *shim) {
	int v = 0;
	for (; v < VIEWS && views[v].used; v++) {}
	if (v == VIEWS) return -1;
	void *webview = make_view();
	// WebKit can't draw an offscreen window with the GPU: GDK has no GL
	// context for one. Our display's windows it can, if the compositor
	// takes dmabufs.
	gtk.webkit_settings_set_hardware_acceleration_policy(gtk.webkit_web_view_get_settings(webview), composited && composited_gpu ? 1 /* ALWAYS */ : 2 /* NEVER */);
	if (shim && shim[0]) {
		void *manager = gtk.webkit_web_view_get_user_content_manager(webview);
		void *script = gtk.webkit_user_script_new(shim, 0, 0, NULL, NULL);
		gtk.webkit_user_content_manager_add_script(manager, script);
		gtk.webkit_user_script_unref(script);
		gtk.webkit_user_content_manager_register_script_message_handler(manager, "gd", NULL);
		gtk.g_signal_connect_data(manager, "script-message-received::gd", (void *)on_script_message, (void *)(size_t)v, NULL, 0);
	}
	void *window;
	if (composited) {
		window = gtk.gtk_window_new(0 /* GTK_WINDOW_TOPLEVEL */);
		gtk.gtk_window_set_decorated(window, 0);
		char title[32] = "gd-browser-"; // how the compositor tells the view's window
		int n = 11;
		if (v >= 10) title[n++] = '0' + v / 10;
		title[n++] = '0' + v % 10;
		title[n] = 0;
		gtk.gtk_window_set_title(window, title);
	} else {
		window = gtk.gtk_offscreen_window_new();
	}
	void *visual = gtk.gdk_screen_get_rgba_visual(gtk.gdk_screen_get_default());
	if (visual) {
		gtk.gtk_widget_set_visual(window, visual);
		gtk.gtk_widget_set_app_paintable(window, 1);
	}
	gtk.gtk_container_add(window, webview);
	gtk.gtk_widget_set_size_request(webview, 100, 100);
	gtk.gtk_widget_show_all(window);
	gtk.gtk_widget_grab_focus(webview);
	gtk.g_signal_connect_data(webview, "load-changed", (void *)on_load_changed, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "load-failed", (void *)on_load_failed, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "create", (void *)on_create, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "permission-request", (void *)on_permission, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "print", (void *)on_print, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "run-file-chooser", (void *)on_file_chooser, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(webview, "context-menu", (void *)on_context_menu, (void *)(size_t)v, NULL, 0);
	gtk.g_signal_connect_data(window, "damage-event", (void *)on_damage, (void *)(size_t)v, NULL, 0);
	if (gtk.webkit_option_menu_get_n_items && gtk.webkit_option_menu_get_item && gtk.webkit_option_menu_item_get_label &&
	    gtk.webkit_option_menu_item_is_group_label && gtk.webkit_option_menu_item_is_enabled &&
	    gtk.webkit_option_menu_item_is_selected && gtk.webkit_option_menu_activate_item && gtk.webkit_option_menu_close) {
		gtk.g_signal_connect_data(webview, "show-option-menu", (void *)on_show_option_menu, (void *)(size_t)v, NULL, 0);
	}

	views[v].used = 1;
	views[v].offscreen = 1;
	views[v].window = window;
	views[v].webview = webview;
	views[v].xid = 0;
	views[v].parent = 0;
	views[v].x = views[v].y = 0;
	views[v].w = views[v].h = 100;
	views[v].scale = 1;
	views[v].shown = 0;
	views[v].overlay = 0;
	views[v].failed = 0;
	views[v].clicked = 0;
	views[v].damaged = 1;
	views[v].copy = views[v].frame = NULL;
	views[v].menu = NULL;
	views[v].menu_new = views[v].menu_closed = 0;
	views[v].clear = 0;
	views[v].gen++;
	views[v].snapping = 0;
	views[v].snapshot = NULL;
	return v;
}

static void bv_zoom_(int v, double zoom) { gtk.webkit_web_view_set_zoom_level(views[v].webview, zoom); }

// bv_frame reports the size of an offscreen view's frame, if it has been
// drawn since it was last copied, for bv_frame_copy to copy it.
static int bv_frame_(int v, int *w, int *h) {
	if (views[v].clear) {
		if (views[v].damaged && !views[v].snapping) {
			views[v].damaged = 0;
			views[v].snapping = 1;
			gtk.webkit_web_view_get_snapshot(views[v].webview, 0 /* VISIBLE */, 2 /* TRANSPARENT_BACKGROUND */, NULL, (void *)on_snapshot, (void *)(((size_t)views[v].gen << 8) | (size_t)v));
		}
		void *snapshot = views[v].snapshot;
		if (!snapshot) return 0;
		views[v].snapshot = NULL;
		if (views[v].copy) gtk.cairo_surface_destroy(views[v].copy);
		views[v].copy = snapshot; // bv_close or the next frame lets it go
		views[v].frame = snapshot;
		gtk.cairo_surface_flush(snapshot);
		*w = gtk.cairo_image_surface_get_width(snapshot);
		*h = gtk.cairo_image_surface_get_height(snapshot);
		return *w > 0 && *h > 0;
	}
	if (!views[v].damaged) return 0;
	void *surface = gtk.gtk_offscreen_window_get_surface(views[v].window);
	if (!surface) return 0;
	views[v].damaged = 0;
	gtk.cairo_surface_flush(surface);
	if (gtk.cairo_surface_get_type(surface) != 0 /* CAIRO_SURFACE_TYPE_IMAGE */) {
		int cw = views[v].w, ch = views[v].h;
		if (!views[v].copy || gtk.cairo_image_surface_get_width(views[v].copy) != cw || gtk.cairo_image_surface_get_height(views[v].copy) != ch) {
			if (views[v].copy) gtk.cairo_surface_destroy(views[v].copy);
			views[v].copy = gtk.cairo_image_surface_create(0 /* ARGB32 */, cw, ch);
		}
		void *cr = gtk.cairo_create(views[v].copy);
		gtk.cairo_set_operator(cr, 1 /* SOURCE */);
		gtk.cairo_set_source_surface(cr, surface, 0, 0);
		gtk.cairo_paint(cr);
		gtk.cairo_destroy(cr);
		surface = views[v].copy;
		gtk.cairo_surface_flush(surface);
	}
	views[v].frame = surface;
	*w = gtk.cairo_image_surface_get_width(surface);
	*h = gtk.cairo_image_surface_get_height(surface);
	return *w > 0 && *h > 0;
}

// bv_frame_copy copies the frame bv_frame measured into dst, w*4 bytes a
// row: premultiplied BGRA, as cairo keeps it (in a little-endian word).
static void bv_frame_copy_(int v, void *dst) {
	void *surface = views[v].frame;
	if (!surface) return;
	const unsigned char *src = gtk.cairo_image_surface_get_data(surface);
	int w = gtk.cairo_image_surface_get_width(surface);
	int h = gtk.cairo_image_surface_get_height(surface);
	int stride = gtk.cairo_image_surface_get_stride(surface);
	if (!src) return;
	for (int y = 0; y < h; y++) memcpy((unsigned char *)dst + (size_t)y * w * 4, src + (size_t)y * stride, (size_t)w * 4);
	views[v].frame = NULL;
}

// bv_input sends an offscreen view an event of Godot's, at x, y in its
// pixels: kind is a GDK event type.
static void bv_input_(int v, int kind, double x, double y, int button, unsigned state, unsigned keyval, double dx, double dy) {
	void *display = gtk.gdk_display_get_default();
	void *seat = gtk.gdk_display_get_default_seat(display);
	void *pointer = gtk.gdk_seat_get_pointer(seat);
	unsigned int time = (unsigned int)(gtk.g_get_monotonic_time() / 1000);
	void *target = gtk.gtk_widget_get_window(views[v].webview);
	if (kind == 8 || kind == 9 || kind == 12) target = gtk.gtk_widget_get_window(views[v].window); // keys and focus go to the toplevel
	if (!target) return;
	void *event = gtk.gdk_event_new(kind);
	if (!event) return;
	switch (kind) {
	case 3: { // GDK_MOTION_NOTIFY
		GdkEventMotion *e = event;
		e->time = time, e->x = x, e->y = y, e->x_root = x, e->y_root = y, e->state = state, e->device = pointer;
		break;
	}
	case 4: case 5: case 7: { // GDK_BUTTON_PRESS, GDK_2BUTTON_PRESS, GDK_BUTTON_RELEASE
		GdkEventButton *e = event;
		e->time = time, e->x = x, e->y = y, e->x_root = x, e->y_root = y, e->state = state, e->button = button, e->device = pointer;
		break;
	}
	case 31: { // GDK_SCROLL
		GdkEventScroll *e = event;
		e->time = time, e->x = x, e->y = y, e->x_root = x, e->y_root = y, e->state = state, e->device = pointer;
		e->direction = 4; // GDK_SCROLL_SMOOTH
		e->delta_x = dx, e->delta_y = dy;
		break;
	}
	case 10: case 11: { // GDK_ENTER_NOTIFY, GDK_LEAVE_NOTIFY
		GdkEventCrossing *e = event;
		e->time = time, e->x = x, e->y = y, e->x_root = x, e->y_root = y, e->state = state;
		break;
	}
	case 8: case 9: { // GDK_KEY_PRESS, GDK_KEY_RELEASE
		GdkEventKey *e = event;
		e->time = time, e->state = state, e->keyval = keyval;
		e->string = gtk.g_strdup("");
		GdkKeymapKey *keys = NULL;
		int n = 0;
		if (gtk.gdk_keymap_get_entries_for_keyval(gtk.gdk_keymap_get_for_display(display), keyval, &keys, &n) && n > 0) {
			e->hardware_keycode = keys[0].keycode;
			e->group = keys[0].group;
		}
		gtk.g_free(keys);
		e->is_modifier = (keyval >= 0xffe1 && keyval <= 0xffee) || keyval == 0xfe03;
		pointer = gtk.gdk_seat_get_keyboard(seat);
		break;
	}
	case 12: { // GDK_FOCUS_CHANGE
		GdkEventFocus *e = event;
		e->in = button;
		pointer = gtk.gdk_seat_get_keyboard(seat);
		break;
	}
	}
	((GdkEventButtonHead *)event)->window = gtk.g_object_ref(target);
	((GdkEventButtonHead *)event)->send_event = 1;
	if (pointer) gtk.gdk_event_set_device(event, pointer);
	gtk.gtk_main_do_event(event);
	gtk.gdk_event_free(event);
}

// The cursors bv_cursor tells apart, by their CSS names.
static const char *cursors[] = {"default", "text", "pointer", "crosshair", "wait", "progress", "grabbing", "grab", "not-allowed", "ns-resize", "ew-resize", "nesw-resize", "nwse-resize", "move", "row-resize", "col-resize", "help", "no-drop", "all-scroll", "n-resize", "s-resize", "e-resize", "w-resize", "ne-resize", "sw-resize", "nw-resize", "se-resize", "vertical-text", "copy", "alias", "cell"};

// bv_cursor is the index in cursors of the cursor the page shows, or -1.
static int bv_cursor_(int v) {
	void *window = gtk.gtk_widget_get_window(views[v].webview);
	void *cursor = window ? gtk.gdk_window_get_cursor(window) : NULL;
	if (!cursor) return 0;
	void *display = gtk.gdk_display_get_default();
	for (int i = 0; i < (int)(sizeof cursors / sizeof cursors[0]); i++) {
		void *named = gtk.gdk_cursor_new_from_name(display, cursors[i]); // GDK keeps one of each
		if (named) gtk.g_object_unref(named);
		if (named == cursor) return i;
	}
	return -1;
}

// bv_menu reports a <select>'s menu that the page has opened since it was
// last asked: its number of items and where the <select> is, in the
// view's pixels; 0 if none. It reports -1 once WebKit has closed the menu
// it reported last.
static int bv_menu_(int v, int *n, int *x, int *y, int *w, int *h) {
	if (views[v].menu && views[v].menu_new) {
		views[v].menu_new = 0;
		*n = (int)gtk.webkit_option_menu_get_n_items(views[v].menu);
		*x = views[v].menu_x, *y = views[v].menu_y, *w = views[v].menu_w, *h = views[v].menu_h;
		return 1;
	}
	if (views[v].menu && views[v].menu_closed) {
		gtk.g_object_unref(views[v].menu);
		views[v].menu = NULL;
		return -1;
	}
	return 0;
}

// bv_menu_item copies the label of the menu's item i into buf, and
// reports what it is: 1 enabled, 2 selected, 4 a group's label.
static int bv_menu_item_(int v, int i, char *buf, int n) {
	if (!views[v].menu) return 0;
	void *item = gtk.webkit_option_menu_get_item(views[v].menu, (unsigned)i);
	if (!item) return 0;
	copy(buf, n, gtk.webkit_option_menu_item_get_label(item));
	return (gtk.webkit_option_menu_item_is_enabled(item) ? 1 : 0) |
	       (gtk.webkit_option_menu_item_is_selected(item) ? 2 : 0) |
	       (gtk.webkit_option_menu_item_is_group_label(item) ? 4 : 0);
}

// bv_menu_choose picks item i of the menu, or none if i < 0, and closes it.
static void bv_menu_choose_(int v, int i) {
	void *menu = views[v].menu;
	if (!menu) return;
	views[v].menu = NULL;
	if (i >= 0) gtk.webkit_option_menu_activate_item(menu, (unsigned)i);
	gtk.webkit_option_menu_close(menu);
	gtk.g_object_unref(menu);
}

// The entry points above that run GTK or WebKit, as Go calls them: see
// enter.

int bv_new(unsigned long parent, unsigned long godot_display, const char *shim) {
	enter();
	int r = bv_new_(parent, godot_display, shim);
	leave();
	return r;
}

int bv_new_offscreen(const char *shim) {
	enter();
	int r = bv_new_offscreen_(shim);
	leave();
	return r;
}

void bv_script(int v, const char *source, const char *world) {
	enter();
	bv_script_(v, source, world);
	leave();
}

void bv_pump(void) {
	enter();
	bv_pump_();
	leave();
}

void bv_load(int v, const char *uri) {
	enter();
	bv_load_(v, uri);
	leave();
}

void bv_back(int v) {
	enter();
	bv_back_(v);
	leave();
}

void bv_forward(int v) {
	enter();
	bv_forward_(v);
	leave();
}

void bv_reload(int v) {
	enter();
	bv_reload_(v);
	leave();
}

void bv_stop(int v) {
	enter();
	bv_stop_(v);
	leave();
}

void bv_eval(int v, const char *script, int id) {
	enter();
	bv_eval_(v, script, id);
	leave();
}

void bv_close(int v) {
	enter();
	bv_close_(v);
	leave();
}

void bv_place(int v, int x, int y, int w, int h, int window_width) {
	enter();
	bv_place_(v, x, y, w, h, window_width);
	leave();
}

void bv_show(int v, int shown) {
	enter();
	bv_show_(v, shown);
	leave();
}

void bv_transparent(int v, int on) {
	enter();
	bv_transparent_(v, on);
	leave();
}

void bv_zoom(int v, double zoom) {
	enter();
	bv_zoom_(v, zoom);
	leave();
}

int bv_frame(int v, int *w, int *h) {
	enter();
	int r = bv_frame_(v, w, h);
	leave();
	return r;
}

void bv_input(int v, int kind, double x, double y, int button, unsigned state, unsigned keyval, double dx, double dy) {
	enter();
	bv_input_(v, kind, x, y, button, state, keyval, dx, dy);
	leave();
}

void bv_menu_choose(int v, int i) {
	enter();
	bv_menu_choose_(v, i);
	leave();
}

void bv_hits(int v, const int *xywh, int n, int width) {
	enter();
	bv_hits_(v, xywh, n, width);
	leave();
}

void bv_respond(int id, int status, const char *header, const void *body, long body_n) {
	enter();
	bv_respond_(id, status, header, body, body_n);
	leave();
}

void bv_frame_copy(int v, void *dst) {
	enter();
	bv_frame_copy_(v, dst);
	leave();
}

int bv_cursor(int v) {
	enter();
	int r = bv_cursor_(v);
	leave();
	return r;
}

int bv_menu(int v, int *n, int *x, int *y, int *w, int *h) {
	enter();
	int r = bv_menu_(v, n, x, y, w, h);
	leave();
	return r;
}

int bv_menu_item(int v, int i, char *buf, int n) {
	enter();
	int r = bv_menu_item_(v, i, buf, n);
	leave();
	return r;
}

int bv_loading(int v) {
	enter();
	int r = bv_loading_(v);
	leave();
	return r;
}

void bv_uri(int v, char *buf, int n) {
	enter();
	bv_uri_(v, buf, n);
	leave();
}

void bv_title(int v, char *buf, int n) {
	enter();
	bv_title_(v, buf, n);
	leave();
}


void bv_allow(int id, int yes) {
	if (id < 0 || id >= ASKS || !asks[id]) return;
	enter();
	if (yes) gtk.webkit_permission_request_allow(asks[id]);
	else gtk.webkit_permission_request_deny(asks[id]);
	gtk.g_object_unref(asks[id]);
	leave();
	asks[id] = NULL;
}

void bv_files(int id, const char *paths) {
	if (id < 0 || id >= ASKS || !asks[id]) return;
	enter();
	if (!paths) {
		gtk.webkit_file_chooser_request_cancel(asks[id]);
	} else {
		int n = 1;
		for (const char *p = paths; *p; p++) n += *p == '\n';
		char *text = strdup(paths);
		const char **files = calloc(n + 1, sizeof *files);
		int i = 0;
		for (char *p = text; p && i < n; i++) {
			files[i] = p;
			if ((p = strchr(p, '\n'))) *p++ = 0;
		}
		gtk.webkit_file_chooser_request_select_files(asks[id], files);
		free(files);
		free(text);
	}
	gtk.g_object_unref(asks[id]);
	leave();
	asks[id] = NULL;
}

void bv_print(int v) {} // on_print does
