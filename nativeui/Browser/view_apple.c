//go:build darwin && cgo

// WKWebView, as a subview of Godot's content view (macOS) or of its view
// controller's view (iOS). Plain C through the Objective-C runtime, so
// that no SDK headers are needed to cross-compile it, and nothing is
// linked: the runtime and WebKit are looked up as the first view opens.
// Everything runs on the main thread, where Godot runs the run loop; the
// navigation delegate's callbacks queue events for the frame's service.

#include <dlfcn.h>
#include <stddef.h>
#include <stdlib.h>
#include <string.h>
#include "view_c.h"

typedef void *id;
typedef void *SEL;
typedef void *Class;
typedef signed char BOOL_; // ObjC's BOOL is a signed char on x86_64 and a bool on arm64: return values are read as their low byte.
typedef struct { double x, y, w, h; } Rect;
typedef struct { double x, y; } Point;
struct objc_super_ { id receiver; Class super_class; };

// The runtime's functions, looked up in the process (Godot loads libobjc),
// so nothing needs linking.
static Class (*objc_getClass)(const char *name);
static SEL (*sel_registerName)(const char *name);
static void (*objc_msgSend)(void);
static void (*objc_msgSendSuper)(void);
#if defined(__x86_64__)
static void (*objc_msgSend_stret)(void);
#endif
static Class (*objc_allocateClassPair)(Class superclass, const char *name, size_t extra);
static void (*objc_registerClassPair)(Class cls);
static int (*class_addMethod)(Class cls, SEL name, void (*imp)(void), const char *types);
static void *(*objc_autoreleasePoolPush)(void);
static void (*objc_autoreleasePoolPop)(void *pool);

#define MSG(ret, ...) ((ret (*)(id, SEL, ##__VA_ARGS__))objc_msgSend)
static SEL sel(const char *name) { return sel_registerName(name); }
static Class cls(const char *name) { return objc_getClass(name); }
static int yes(BOOL_ b) { return (b & 0xff) != 0; }

static Rect bounds(id view) {
	Rect r;
#if defined(__x86_64__)
	((void (*)(Rect *, id, SEL))objc_msgSend_stret)(&r, view, sel("bounds"));
#else
	r = MSG(Rect)(view, sel("bounds"));
#endif
	return r;
}

static id nsstring(const char *s) { return MSG(id, const char *)((id)cls("NSString"), sel("stringWithUTF8String:"), s); }

static void copy(char *dst, int n, const char *src) {
	int i = 0;
	if (src) {
		for (; i < n - 1 && src[i]; i++) dst[i] = src[i];
	}
	if (n > 0) dst[i] = 0;
}

static void copy_nsstring(char *dst, int n, id s) {
	copy(dst, n, s ? MSG(const char *)(s, sel("UTF8String")) : NULL);
}

#define VIEWS 32

static struct {
	id webview;
	int shown;
	Rect frame;
	// Where a transparent page takes input, in CSS pixels: all of it, or
	// n rectangles of x, y, w, h; width is the page's.
	int all;
	int *hits, n, width;
} views[VIEWS];

static int slot_of(id webview) {
	for (int i = 0; i < VIEWS; i++) {
		if (views[i].webview && views[i].webview == webview) return i;
	}
	return -1;
}

#define EVENTS 256
static struct {
	int view, kind, id;
	char *text; // malloc'd
} events[EVENTS];
static unsigned events_head, events_tail;

// push queues an event with a copy of text.
static void push(int view, int kind, int id, const char *text) {
	if (events_head - events_tail >= EVENTS) return; // full: drop it
	unsigned i = events_head % EVENTS;
	events[i].view = view;
	events[i].kind = kind;
	events[i].id = id;
	events[i].text = text ? strdup(text) : NULL;
	events_head++;
}

static const char *utf8(id s) { return s ? MSG(const char *)(s, sel("UTF8String")) : NULL; }

// The navigation delegate.

static void did_finish(id self, SEL cmd, id webview, id navigation) {
	int v = slot_of(webview);
	if (v >= 0) push(v, BV_FINISHED, 0, NULL);
}

static void did_fail(id self, SEL cmd, id webview, id navigation, id error) {
	if (MSG(long)(error, sel("code")) == -999) return; // NSURLErrorCancelled: another load replaced it
	void *pool = objc_autoreleasePoolPush();
	id text = MSG(id)(error, sel("localizedDescription"));
	int v = slot_of(webview);
	if (v >= 0) push(v, BV_FAILED, 0, text ? utf8(text) : "the page could not be loaded");
	objc_autoreleasePoolPop(pool);
}

// create_webview, the UI delegate's, is a page opening a new window: Go
// opens it elsewhere.
static id create_webview(id self, SEL cmd, id webview, id config, id action, id features) {
	void *pool = objc_autoreleasePoolPush();
	int v = slot_of(webview);
	id url = MSG(id)(MSG(id)(action, sel("request")), sel("URL"));
	if (v >= 0 && url) push(v, BV_OPEN, 0, utf8(MSG(id)(url, sel("absoluteString"))));
	objc_autoreleasePoolPop(pool);
	return NULL;
}

// The script message handler, for gd.postMessage.
static void did_receive_message(id self, SEL cmd, id controller, id message) {
	void *pool = objc_autoreleasePoolPush();
	int v = slot_of(MSG(id)(message, sel("webView")));
	id body = MSG(id)(message, sel("body"));
	if (body && !yes(MSG(BOOL_, Class)(body, sel("isKindOfClass:"), cls("NSString")))) body = MSG(id)(body, sel("description"));
	if (v >= 0) push(v, BV_MESSAGE, 0, utf8(body));
	objc_autoreleasePoolPop(pool);
}

// A block literal, made by hand for evaluateJavaScript:completionHandler:
// as plain C has no blocks: a global block (never copied or freed), with
// the eval's id after the standard fields. They are reused once called.
struct block_descriptor { unsigned long reserved, size; };
struct block {
	void *isa;
	int flags, reserved;
	void (*invoke)(struct block *, id result, id error);
	struct block_descriptor *descriptor;
	int id, busy;
};
static struct block_descriptor block_descriptor = {0, sizeof(struct block)};
static struct block blocks[256];
static void *global_block_isa; // _NSConcreteGlobalBlock
static void *(*_Block_copy_)(const void *);
static void (*_Block_release_)(const void *);

// json converts a script's value, as WebKit gives it (NSString, NSNumber,
// NSArray, NSDictionary, NSNull, NSDate or nil), to JSON: inside an array,
// as NSJSONSerialization only writes arrays and objects at the top.
static void push_result(int eid, id value) {
	id array = MSG(id, id)((id)cls("NSArray"), sel("arrayWithObject:"), value ? value : MSG(id)((id)cls("NSNull"), sel("null")));
	if (!yes(MSG(BOOL_, id)((id)cls("NSJSONSerialization"), sel("isValidJSONObject:"), array))) {
		push(-1, BV_RESULT, eid, "null");
		return;
	}
	id data = MSG(id, id, unsigned long, id *)((id)cls("NSJSONSerialization"), sel("dataWithJSONObject:options:error:"), array, 0, NULL);
	unsigned long n = data ? MSG(unsigned long)(data, sel("length")) : 0;
	const char *bytes = data ? MSG(const char *)(data, sel("bytes")) : NULL;
	if (!bytes || n < 2) {
		push(-1, BV_RESULT, eid, "null");
		return;
	}
	char *text = malloc(n - 1);
	memcpy(text, bytes + 1, n - 2); // without the brackets
	text[n - 2] = 0;
	push(-1, BV_RESULT, eid, text);
	free(text);
}

static void did_evaluate(struct block *b, id result, id error) {
	void *pool = objc_autoreleasePoolPush();
	if (error) {
		push(-1, BV_ERROR, b->id, utf8(MSG(id)(error, sel("localizedDescription"))));
	} else {
		push_result(b->id, result);
	}
	b->busy = 0;
	objc_autoreleasePoolPop(pool);
}

// Serve's origin: a URL scheme handler's tasks, waiting for bv_respond,
// each retained. A request's id is its slot plus REQUESTS times its
// generation, so that an old id doesn't answer the slot's next task.
#define REQUESTS 256
static struct {
	id task;
	unsigned generation;
} requests[REQUESTS];

static void start_task(id self, SEL cmd, id webview, id task) {
	int v = slot_of(webview);
	int slot = 0;
	for (; slot < REQUESTS && requests[slot].task; slot++) {}
	if (v < 0 || slot == REQUESTS || events_head - events_tail >= EVENTS) {
		void *pool = objc_autoreleasePoolPush();
		id error = MSG(id, id, long, id)((id)cls("NSError"), sel("errorWithDomain:code:userInfo:"), nsstring("Browser"), 1, NULL);
		MSG(void, id)(task, sel("didFailWithError:"), error);
		objc_autoreleasePoolPop(pool);
		return;
	}
	requests[slot].task = MSG(id)(task, sel("retain"));
	requests[slot].generation = (requests[slot].generation + 1) % (1 << 20);
	push(v, BV_REQUEST, (int)(slot + REQUESTS * requests[slot].generation), NULL);
}

// stop_task forgets a task that WebKit no longer wants answered: answering
// it would raise an exception.
static void stop_task(id self, SEL cmd, id webview, id task) {
	for (int i = 0; i < REQUESTS; i++) {
		if (requests[i].task == task) {
			MSG(void)(task, sel("release"));
			requests[i].task = NULL;
		}
	}
}

// What pages ask for, waiting for an answer: each holds the block that
// takes it. WebKit raises an exception if one is never called.
#define ASKS 64
enum { ASK_NONE, ASK_ALERT, ASK_CONFIRM, ASK_PROMPT, ASK_FILES };
static struct ask {
	int kind, view;
	struct block *answer;
	id alert, field;
	struct block done[2]; // the dialog's own: its buttons
} asks[ASKS];

static struct ask *hold(id webview, int kind, id answer) {
	for (int i = 0; i < ASKS; i++) {
		if (asks[i].kind) continue;
		asks[i].kind = kind;
		asks[i].view = slot_of(webview);
		asks[i].answer = _Block_copy_(answer);
		return &asks[i];
	}
	return NULL;
}

// answer_page gives the page the user's answer: yes or no, a prompt's text,
// or files (an NSArray of NSURLs, or nil).
static void answer_page(struct ask *a, int yes, id value) {
	int kind = a->kind;
	struct block *b = a->answer;
	a->kind = ASK_NONE;
	a->answer = NULL;
	if (!b) return;
	void (*call)(void) = (void (*)(void))b->invoke;
	switch (kind) {
	case ASK_ALERT: ((void (*)(void *))call)(b); break;
	case ASK_CONFIRM: ((void (*)(void *, BOOL_))call)(b, yes ? 1 : 0); break;
	case ASK_PROMPT: ((void (*)(void *, id))call)(b, yes ? value : NULL); break;
	case ASK_FILES: ((void (*)(void *, id))call)(b, value); break;
	}
	_Block_release_(b);
}

static void finish_dialog(struct ask *a, int yes) {
	void *pool = objc_autoreleasePoolPush();
	id text = NULL;
	if (a->field) {
#ifdef BV_IOS
		text = MSG(id)(a->field, sel("text"));
#else
		text = MSG(id)(a->field, sel("stringValue"));
#endif
	}
	answer_page(a, yes, text ? text : nsstring(""));
	if (a->alert) MSG(void)(a->alert, sel("release"));
	a->alert = a->field = NULL;
	objc_autoreleasePoolPop(pool);
}

// A dialog's block: id is the ask's slot, twice, plus the button.
static void dialog_done(struct block *b, id result, id error) {
	struct ask *a = &asks[b->id / 2];
#ifdef BV_IOS
	finish_dialog(a, b->id % 2 == 0);
#else
	finish_dialog(a, (long)result == 1000); // NSAlertFirstButtonReturn
#endif
}

static struct block *done_block(struct ask *a, int button) {
	struct block *b = &a->done[button];
	b->isa = global_block_isa;
	b->flags = 1 << 28; // BLOCK_IS_GLOBAL
	b->invoke = dialog_done;
	b->descriptor = &block_descriptor;
	b->id = (int)(a - asks) * 2 + button;
	return b;
}

// show_dialog shows a page's alert, confirm or prompt over its window.
static void show_dialog(id webview, int kind, id message, id initial, id frame, id answer) {
	void *pool = objc_autoreleasePoolPush();
	struct ask *a = hold(webview, kind, answer);
	if (!a) { // too many: as if dismissed
		struct ask now = {kind, 0, _Block_copy_(answer)};
		answer_page(&now, 0, NULL);
		objc_autoreleasePoolPop(pool);
		return;
	}
	id window = MSG(id)(webview, sel("window"));
	id host = MSG(id)(MSG(id)(frame, sel("securityOrigin")), sel("host"));
	id title = host && MSG(unsigned long)(host, sel("length")) ? host : nsstring("");
#ifdef BV_IOS
	id alert = MSG(id, id, id, long)((id)cls("UIAlertController"), sel("alertControllerWithTitle:message:preferredStyle:"), title, message, 1);
	a->alert = MSG(id)(alert, sel("retain"));
	if (kind == ASK_PROMPT) {
		MSG(void, id)(alert, sel("addTextFieldWithConfigurationHandler:"), NULL);
		a->field = MSG(id)(MSG(id)(alert, sel("textFields")), sel("firstObject"));
		MSG(void, id)(a->field, sel("setText:"), initial);
	}
	for (int button = 0; button < (kind == ASK_ALERT ? 1 : 2); button++) {
		id action = MSG(id, id, long, id)((id)cls("UIAlertAction"), sel("actionWithTitle:style:handler:"),
			nsstring(button ? "Cancel" : "OK"), (long)button, (id)done_block(a, button));
		MSG(void, id)(alert, sel("addAction:"), action);
	}
	id from = window ? MSG(id)(window, sel("rootViewController")) : NULL;
	while (from && MSG(id)(from, sel("presentedViewController"))) from = MSG(id)(from, sel("presentedViewController"));
	if (from) MSG(void, id, BOOL_, id)(from, sel("presentViewController:animated:completion:"), alert, 1, NULL);
	else finish_dialog(a, 0);
#else
	id alert = MSG(id)(MSG(id)((id)cls("NSAlert"), sel("alloc")), sel("init"));
	a->alert = alert;
	MSG(void, id)(alert, sel("setMessageText:"), title);
	MSG(void, id)(alert, sel("setInformativeText:"), message ? message : nsstring(""));
	MSG(id, id)(alert, sel("addButtonWithTitle:"), nsstring("OK"));
	if (kind != ASK_ALERT) MSG(id, id)(alert, sel("addButtonWithTitle:"), nsstring("Cancel"));
	if (kind == ASK_PROMPT) {
		Rect r = {0, 0, 280, 24};
		id field = MSG(id, Rect)(MSG(id)((id)cls("NSTextField"), sel("alloc")), sel("initWithFrame:"), r);
		MSG(void, id)(field, sel("setStringValue:"), initial ? initial : nsstring(""));
		MSG(void, id)(alert, sel("setAccessoryView:"), field); // which holds it
		MSG(void)(field, sel("release"));
		MSG(void, id)(MSG(id)(alert, sel("window")), sel("setInitialFirstResponder:"), field);
		a->field = field;
	}
	if (window) MSG(void, id, id)(alert, sel("beginSheetModalForWindow:completionHandler:"), window, (id)done_block(a, 0));
	else finish_dialog(a, 0);
#endif
	objc_autoreleasePoolPop(pool);
}

static void run_alert(id self, SEL cmd, id webview, id message, id frame, id answer) {
	show_dialog(webview, ASK_ALERT, message, NULL, frame, answer);
}
static void run_confirm(id self, SEL cmd, id webview, id message, id frame, id answer) {
	show_dialog(webview, ASK_CONFIRM, message, NULL, frame, answer);
}
static void run_prompt(id self, SEL cmd, id webview, id message, id initial, id frame, id answer) {
	show_dialog(webview, ASK_PROMPT, message, initial, frame, answer);
}

#ifndef BV_IOS
// run_open_panel is an <input type=file>, on macOS: Go shows the panel.
static void run_open_panel(id self, SEL cmd, id webview, id parameters, id frame, id answer) {
	struct ask *a = hold(webview, ASK_FILES, answer);
	if (!a) {
		struct ask now = {ASK_FILES, 0, _Block_copy_(answer)};
		answer_page(&now, 0, NULL);
		return;
	}
	push(a->view, BV_FILES, (int)(a - asks), yes(MSG(BOOL_)(parameters, sel("allowsMultipleSelection"))) ? "1\n" : "0\n");
}
#endif

// media_permission lets Serve's pages use the camera and microphone, and
// has WebKit ask the user for the others.
static void media_permission(id self, SEL cmd, id webview, id origin, id frame, long type, id decide) {
	id protocol = MSG(id)(origin, sel("protocol"));
	int own = protocol && !strcmp(utf8(protocol), "gd");
	((void (*)(void *, long))(void (*)(void))((struct block *)decide)->invoke)(decide, own ? 1 : 0); // grant, or prompt
}

static id delegate, message_handler, scheme_handler;
static Class webview_class;

// hit is true when the page takes input at p, in the web view's points.
static int hit(id self, Point p) {
	int v = slot_of(self);
	if (v < 0 || views[v].all) return 1;
	// iOS lays out a page that doesn't set its viewport wider than the
	// view, and shrinks it to fit: its CSS pixels aren't points.
	double w = bounds(self).w;
	if (views[v].width > 0 && w > 0) {
		p.x *= views[v].width / w;
		p.y *= views[v].width / w;
	}
	for (int i = 0; i < views[v].n; i++) {
		int *r = views[v].hits + 4 * i;
		if (p.x >= r[0] && p.y >= r[1] && p.x < r[0] + r[2] && p.y < r[1] + r[3]) return 1;
	}
	return 0;
}

// hit_test leaves the points where a transparent page doesn't take input
// to the views under it, Godot's.
#ifndef BV_IOS
// accepts_first_mouse lets a click on the page work while the window is
// inactive, as a click on Godot does, so a page over the game behaves as
// the game does.
static signed char accepts_first_mouse(id self, SEL cmd, id event) { return 1; }
#endif

#ifdef BV_IOS
static id hit_test(id self, SEL cmd, Point p, id event) { // p is in the view's points
	if (!hit(self, p)) return NULL;
	struct objc_super_ super = {self, cls("WKWebView")};
	return ((id (*)(struct objc_super_ *, SEL, Point, id))objc_msgSendSuper)(&super, cmd, p, event);
}
#else
static id hit_test(id self, SEL cmd, Point p) { // p is in the superview's
	id superview = MSG(id)(self, sel("superview"));
	Point local = superview ? MSG(Point, Point, id)(self, sel("convertPoint:fromView:"), p, superview) : p;
	if (!yes(MSG(BOOL_)(self, sel("isFlipped")))) local.y = bounds(self).h - local.y;
	if (!hit(self, local)) return NULL;
	struct objc_super_ super = {self, cls("WKWebView")};
	return ((id (*)(struct objc_super_ *, SEL, Point))objc_msgSendSuper)(&super, cmd, p);
}
#endif

#ifndef BV_IOS
// Godot's macOS app has no Edit menu, which is where AppKit finds the
// Command key shortcuts, so a web view would never cut, copy, paste,
// select all or undo: the subclass sends those actions itself.
static BOOL_ perform_key_equivalent(id self, SEL cmd, id event) {
	if (MSG(unsigned long)(event, sel("type")) == 10) { // NSEventTypeKeyDown
		unsigned long flags = MSG(unsigned long)(event, sel("modifierFlags")) & 0xffff0000UL;
		const unsigned long command = 1UL << 20, shift = 1UL << 17, capslock = 1UL << 16;
		id window = MSG(id)(self, sel("window"));
		id responder = window ? MSG(id)(window, sel("firstResponder")) : NULL;
		int focused = responder && (responder == self ||
			(yes(MSG(BOOL_, Class)(responder, sel("isKindOfClass:"), cls("NSView"))) &&
			 yes(MSG(BOOL_, id)(responder, sel("isDescendantOf:"), self))));
		if (focused && (flags & command) && !(flags & ~(command | shift | capslock))) {
			id chars = MSG(id)(event, sel("charactersIgnoringModifiers"));
			const char *c = chars ? MSG(const char *)(chars, sel("UTF8String")) : NULL;
			const char *action = NULL;
			if (c && c[0] && !c[1]) {
				switch (c[0] | 0x20) {
				case 'x': action = "cut:"; break;
				case 'c': action = "copy:"; break;
				case 'v': action = "paste:"; break;
				case 'a': action = "selectAll:"; break;
				case 'z': action = (flags & shift) ? "redo:" : "undo:"; break;
				}
			}
			if (action) {
				id app = MSG(id)((id)cls("NSApplication"), sel("sharedApplication"));
				if (yes(MSG(BOOL_, SEL, id, id)(app, sel("sendAction:to:from:"), sel(action), NULL, self))) return 1;
			}
		}
	}
	struct objc_super_ super = {self, cls("WKWebView")};
	return ((BOOL_ (*)(struct objc_super_ *, SEL, id))objc_msgSendSuper)(&super, cmd, event);
}
#endif

#define RUNTIME(name)                                     \
	if (!(*(void **)&name = dlsym(RTLD_DEFAULT, #name))) { \
		copy(err, errlen, "Browser: " #name " is missing"); \
		return -1;                                         \
	}

int bv_init(char *err, int errlen, const char *prgname, const char *data_dir, int offscreen) {
	(void)prgname;
	(void)data_dir;
	dlopen("/usr/lib/libobjc.A.dylib", RTLD_NOW | RTLD_GLOBAL);
	RUNTIME(objc_getClass)
	RUNTIME(sel_registerName)
	RUNTIME(objc_msgSend)
	RUNTIME(objc_msgSendSuper)
#if defined(__x86_64__)
	RUNTIME(objc_msgSend_stret)
#endif
	RUNTIME(objc_allocateClassPair)
	RUNTIME(objc_registerClassPair)
	RUNTIME(class_addMethod)
	RUNTIME(objc_autoreleasePoolPush)
	RUNTIME(objc_autoreleasePoolPop)
	if (!(global_block_isa = dlsym(RTLD_DEFAULT, "_NSConcreteGlobalBlock"))) {
		copy(err, errlen, "Browser: _NSConcreteGlobalBlock is missing");
		return -1;
	}
	*(void **)&_Block_copy_ = dlsym(RTLD_DEFAULT, "_Block_copy");
	*(void **)&_Block_release_ = dlsym(RTLD_DEFAULT, "_Block_release");
	if (!_Block_copy_ || !_Block_release_) {
		copy(err, errlen, "Browser: _Block_copy is missing");
		return -1;
	}
	dlopen("/System/Library/Frameworks/WebKit.framework/WebKit", RTLD_NOW | RTLD_GLOBAL);
	if (!cls("WKWebView")) {
		copy(err, errlen, "Browser: WebKit is not available");
		return -1;
	}
	Class d = objc_allocateClassPair(cls("NSObject"), "GDBrowserNavigationDelegate", 0);
	if (d) {
		class_addMethod(d, sel("webView:didFinishNavigation:"), (void (*)(void))did_finish, "v@:@@");
		class_addMethod(d, sel("webView:didFailNavigation:withError:"), (void (*)(void))did_fail, "v@:@@@");
		class_addMethod(d, sel("webView:didFailProvisionalNavigation:withError:"), (void (*)(void))did_fail, "v@:@@@");
		class_addMethod(d, sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), (void (*)(void))create_webview, "@@:@@@@");
		class_addMethod(d, sel("webView:runJavaScriptAlertPanelWithMessage:initiatedByFrame:completionHandler:"), (void (*)(void))run_alert, "v@:@@@@?");
		class_addMethod(d, sel("webView:runJavaScriptConfirmPanelWithMessage:initiatedByFrame:completionHandler:"), (void (*)(void))run_confirm, "v@:@@@@?");
		class_addMethod(d, sel("webView:runJavaScriptTextInputPanelWithPrompt:defaultText:initiatedByFrame:completionHandler:"), (void (*)(void))run_prompt, "v@:@@@@@?");
		class_addMethod(d, sel("webView:requestMediaCapturePermissionForOrigin:initiatedByFrame:type:decisionHandler:"), (void (*)(void))media_permission, "v@:@@@q@?");
#ifndef BV_IOS
		class_addMethod(d, sel("webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:"), (void (*)(void))run_open_panel, "v@:@@@@?");
#endif
		objc_registerClassPair(d);
	} else {
		d = cls("GDBrowserNavigationDelegate");
	}
	delegate = MSG(id)(MSG(id)((id)d, sel("alloc")), sel("init"));
	Class h = objc_allocateClassPair(cls("NSObject"), "GDBrowserScriptMessageHandler", 0);
	if (h) {
		class_addMethod(h, sel("userContentController:didReceiveScriptMessage:"), (void (*)(void))did_receive_message, "v@:@@");
		objc_registerClassPair(h);
	} else {
		h = cls("GDBrowserScriptMessageHandler");
	}
	message_handler = MSG(id)(MSG(id)((id)h, sel("alloc")), sel("init"));
	Class sh = objc_allocateClassPair(cls("NSObject"), "GDBrowserSchemeHandler", 0);
	if (sh) {
		class_addMethod(sh, sel("webView:startURLSchemeTask:"), (void (*)(void))start_task, "v@:@@");
		class_addMethod(sh, sel("webView:stopURLSchemeTask:"), (void (*)(void))stop_task, "v@:@@");
		objc_registerClassPair(sh);
	} else {
		sh = cls("GDBrowserSchemeHandler");
	}
	scheme_handler = MSG(id)(MSG(id)((id)sh, sel("alloc")), sel("init"));
	webview_class = cls("WKWebView");
	Class w = objc_allocateClassPair(cls("WKWebView"), "GDBrowserWebView", 0);
	if (w) {
#ifdef BV_IOS
		class_addMethod(w, sel("hitTest:withEvent:"), (void (*)(void))hit_test, "@@:{CGPoint=dd}@");
#else
		class_addMethod(w, sel("performKeyEquivalent:"), (void (*)(void))perform_key_equivalent, "c@:@");
		class_addMethod(w, sel("hitTest:"), (void (*)(void))hit_test, "@@:{CGPoint=dd}");
		class_addMethod(w, sel("acceptsFirstMouse:"), (void (*)(void))accepts_first_mouse, "c@:@");
#endif
		objc_registerClassPair(w);
		webview_class = w;
	} else if (cls("GDBrowserWebView")) {
		webview_class = cls("GDBrowserWebView");
	}
	return 0;
}

static int autoplay;
void bv_autoplay(int on) { autoplay = on; }

int bv_new(unsigned long parent, unsigned long display, const char *shim) {
	(void)display;
	int v = 0;
	for (; v < VIEWS && views[v].webview; v++) {}
	if (v == VIEWS) return -1;
	void *pool = objc_autoreleasePoolPush();
#ifdef BV_IOS
	id superview = MSG(id)((id)parent, sel("view")); // the window handle is Godot's view controller
#else
	id superview = MSG(id)((id)parent, sel("contentView")); // and here its NSWindow
#endif
	if (!superview) {
		objc_autoreleasePoolPop(pool);
		return -1;
	}
	id config = MSG(id)(MSG(id)((id)cls("WKWebViewConfiguration"), sel("alloc")), sel("init"));
	id controller = MSG(id)(config, sel("userContentController"));
	id script = MSG(id, id, long, BOOL_)(MSG(id)((id)cls("WKUserScript"), sel("alloc")), sel("initWithSource:injectionTime:forMainFrameOnly:"),
		nsstring(shim), 0 /* WKUserScriptInjectionTimeAtDocumentStart */, 0 /* every frame: gd is only made in the top one */);
	MSG(void, id)(controller, sel("addUserScript:"), script);
	MSG(void)(script, sel("release"));
	MSG(void, id, id)(controller, sel("addScriptMessageHandler:name:"), message_handler, nsstring("gd"));
	MSG(void, id, id)(config, sel("setURLSchemeHandler:forURLScheme:"), scheme_handler, nsstring("gd"));
	// macOS lets pages open windows that no one clicked for, by default.
	MSG(void, BOOL_)(MSG(id)(config, sel("preferences")), sel("setJavaScriptCanOpenWindowsAutomatically:"), 0);
	if (yes(MSG(BOOL_, SEL)(MSG(id)(config, sel("preferences")), sel("respondsToSelector:"), sel("setElementFullscreenEnabled:")))) { // macOS 12.3, iOS 15.4
		MSG(void, BOOL_)(MSG(id)(config, sel("preferences")), sel("setElementFullscreenEnabled:"), 1);
	}
	if (autoplay) { // the default on macOS
		MSG(void, unsigned long)(config, sel("setMediaTypesRequiringUserActionForPlayback:"), 0 /* WKAudiovisualMediaTypeNone */);
	}
	Rect frame = {0, 0, 100, 100};
	id webview = MSG(id, Rect, id)(MSG(id)((id)webview_class, sel("alloc")), sel("initWithFrame:configuration:"), frame, config);
	MSG(void)(config, sel("release"));
	if (!webview) {
		objc_autoreleasePoolPop(pool);
		return -1;
	}
	MSG(void, id)(webview, sel("setNavigationDelegate:"), delegate);
	MSG(void, id)(webview, sel("setUIDelegate:"), delegate);
	MSG(void, BOOL_)(webview, sel("setHidden:"), 1);
	MSG(void, id)(superview, sel("addSubview:"), webview);
	views[v].webview = webview;
	views[v].shown = 0;
	views[v].frame = frame;
	views[v].all = 1;
	views[v].n = 0;
	objc_autoreleasePoolPop(pool);
	return v;
}

void bv_close(int v) {
	void *pool = objc_autoreleasePoolPush();
	for (int i = 0; i < ASKS; i++) { // a dialog still shown answers no one
		if (asks[i].kind && asks[i].view == v) {
			int dialog = asks[i].alert != NULL;
			int kind = asks[i].kind;
			answer_page(&asks[i], 0, NULL);
			if (dialog) asks[i].kind = kind; // its slot is free once it's closed
		}
	}
	id webview = views[v].webview;
	MSG(void)(webview, sel("stopLoading"));
	MSG(void, id)(webview, sel("setNavigationDelegate:"), NULL);
	MSG(void, id)(webview, sel("setUIDelegate:"), NULL);
	// The controller holds its handler until it's removed.
	id controller = MSG(id)(MSG(id)(webview, sel("configuration")), sel("userContentController"));
	MSG(void, id)(controller, sel("removeScriptMessageHandlerForName:"), nsstring("gd"));
	MSG(void)(webview, sel("removeFromSuperview"));
	MSG(void)(webview, sel("release"));
	views[v].webview = NULL;
	free(views[v].hits);
	views[v].hits = NULL;
	views[v].n = 0;
	for (unsigned i = events_tail; i != events_head; i++) {
		if (events[i % EVENTS].view == v) events[i % EVENTS].view = -2; // dropped
	}
	objc_autoreleasePoolPop(pool);
}

void bv_eval(int v, const char *script, int eid) {
	void *pool = objc_autoreleasePoolPush();
	struct block *b = NULL;
	if (eid) {
		for (int i = 0; i < 256 && !b; i++) {
			if (!blocks[i].busy) b = &blocks[i];
		}
		if (!b) {
			push(-1, BV_ERROR, eid, "Browser: too many scripts are running");
			objc_autoreleasePoolPop(pool);
			return;
		}
		b->isa = global_block_isa;
		b->flags = 1 << 28; // BLOCK_IS_GLOBAL
		b->reserved = 0;
		b->invoke = did_evaluate;
		b->descriptor = &block_descriptor;
		b->id = eid;
		b->busy = 1;
	}
	MSG(void, id, void *)(views[v].webview, sel("evaluateJavaScript:completionHandler:"), nsstring(script), b);
	objc_autoreleasePoolPop(pool);
}

void bv_load(int v, const char *uri) {
	void *pool = objc_autoreleasePoolPush();
	id url = MSG(id, id)((id)cls("NSURL"), sel("URLWithString:"), nsstring(uri));
	if (url) {
		if (yes(MSG(BOOL_)(url, sel("isFileURL")))) {
			// File pages may read the files beside them.
			id dir = MSG(id)(url, sel("URLByDeletingLastPathComponent"));
			MSG(id, id, id)(views[v].webview, sel("loadFileURL:allowingReadAccessToURL:"), url, dir);
		} else {
			id request = MSG(id, id)((id)cls("NSURLRequest"), sel("requestWithURL:"), url);
			MSG(id, id)(views[v].webview, sel("loadRequest:"), request);
		}
	}
	objc_autoreleasePoolPop(pool);
}

static void call(int v, const char *name) {
	void *pool = objc_autoreleasePoolPush();
	MSG(id)(views[v].webview, sel(name));
	objc_autoreleasePoolPop(pool);
}

void bv_back(int v) { call(v, "goBack"); }
void bv_forward(int v) { call(v, "goForward"); }
void bv_reload(int v) { call(v, "reload"); }
void bv_stop(int v) { call(v, "stopLoading"); }
int bv_loading(int v) { return yes(MSG(BOOL_)(views[v].webview, sel("isLoading"))); }

void bv_uri(int v, char *buf, int n) {
	void *pool = objc_autoreleasePoolPush();
	id url = MSG(id)(views[v].webview, sel("URL"));
	copy_nsstring(buf, n, url ? MSG(id)(url, sel("absoluteString")) : NULL);
	objc_autoreleasePoolPop(pool);
}

void bv_title(int v, char *buf, int n) {
	void *pool = objc_autoreleasePoolPush();
	copy_nsstring(buf, n, MSG(id)(views[v].webview, sel("title")));
	objc_autoreleasePoolPop(pool);
}

void bv_place(int v, int x, int y, int w, int h, int window_width) {
	id webview = views[v].webview;
	id superview = MSG(id)(webview, sel("superview"));
	if (!superview || window_width <= 0) return;
	// Godot's pixels are backing pixels; views are in points.
	Rect b = bounds(superview);
	double scale = b.w / window_width;
	Rect frame = {x * scale, y * scale, w * scale, h * scale};
#ifndef BV_IOS
	if (!yes(MSG(BOOL_)(superview, sel("isFlipped")))) frame.y = b.h - frame.y - frame.h; // AppKit's origin is at the bottom
#endif
	if (frame.x == views[v].frame.x && frame.y == views[v].frame.y && frame.w == views[v].frame.w && frame.h == views[v].frame.h) return;
	views[v].frame = frame;
	MSG(void, Rect)(webview, sel("setFrame:"), frame);
}

void bv_show(int v, int shown) {
	if (shown == views[v].shown) return;
	views[v].shown = shown;
	MSG(void, BOOL_)(views[v].webview, sel("setHidden:"), shown ? 0 : 1);
}

void bv_transparent(int v, int on) {
	void *pool = objc_autoreleasePoolPush();
	id webview = views[v].webview;
#ifdef BV_IOS
	id color = MSG(id)((id)cls("UIColor"), sel(on ? "clearColor" : "whiteColor"));
	MSG(void, BOOL_)(webview, sel("setOpaque:"), on ? 0 : 1);
	MSG(void, id)(webview, sel("setBackgroundColor:"), color);
	MSG(void, id)(MSG(id)(webview, sel("scrollView")), sel("setBackgroundColor:"), color);
#else
	// drawsBackground isn't in WebKit's headers, but WKWebView has
	// answered to it since macOS 10.12.
	id no = MSG(id, BOOL_)((id)cls("NSNumber"), sel("numberWithBool:"), on ? 0 : 1);
	MSG(void, id, id)(webview, sel("setValue:forKey:"), no, nsstring("drawsBackground"));
	if (yes(MSG(BOOL_, SEL)(webview, sel("respondsToSelector:"), sel("setUnderPageBackgroundColor:")))) { // macOS 12
		MSG(void, id)(webview, sel("setUnderPageBackgroundColor:"), on ? MSG(id)((id)cls("NSColor"), sel("clearColor")) : NULL); // nil: the default
	}
#endif
	objc_autoreleasePoolPop(pool);
}

void bv_hits(int v, const int *xywh, int n, int width) {
	views[v].width = width;
	free(views[v].hits);
	views[v].hits = NULL;
	views[v].n = 0;
	views[v].all = n < 0;
	if (n > 0 && (views[v].hits = malloc(sizeof(int) * 4 * n))) {
		memcpy(views[v].hits, xywh, sizeof(int) * 4 * n);
		views[v].n = n;
	}
}

void bv_pump(void) {}
void bv_focus(void) {}

static char *taken; // the text of the event bv_event returned last

int bv_event(int *view, int *kind, int *id, const char **text, int *n) {
	free(taken);
	taken = NULL;
	while (events_tail != events_head) {
		unsigned i = events_tail % EVENTS;
		taken = events[i].text;
		events[i].text = NULL;
		events_tail++;
		if (events[i].view == -2) { // its view was closed
			free(taken);
			taken = NULL;
			continue;
		}
		*view = events[i].view;
		*kind = events[i].kind;
		*id = events[i].id;
		*text = taken;
		*n = taken ? (int)strlen(taken) : 0;
		return 1;
	}
	return 0;
}

// Serve's origin.

static int request_slot(int rid) {
	if (rid < 0) return -1;
	int slot = rid % REQUESTS;
	if (!requests[slot].task || requests[slot].generation != (unsigned)(rid / REQUESTS)) return -1;
	return slot;
}

static char *dup_utf8(id s) { return strdup(s ? MSG(const char *)(s, sel("UTF8String")) : ""); }

void bv_free(void *p) { free(p); }

int bv_request(int rid, char **method, char **url, char **header) {
	int slot = request_slot(rid);
	if (slot < 0) return 0;
	void *pool = objc_autoreleasePoolPush();
	id request = MSG(id)(requests[slot].task, sel("request"));
	id m = MSG(id)(request, sel("HTTPMethod"));
	*method = dup_utf8(m ? m : nsstring("GET"));
	id u = MSG(id)(request, sel("URL"));
	*url = dup_utf8(u ? MSG(id)(u, sel("absoluteString")) : NULL);

	size_t n = 0, size = 256;
	char *text = malloc(size);
	text[0] = 0;
	id fields = MSG(id)(request, sel("allHTTPHeaderFields"));
	id keys = fields ? MSG(id)(fields, sel("allKeys")) : NULL;
	unsigned long count = keys ? MSG(unsigned long)(keys, sel("count")) : 0;
	for (unsigned long i = 0; i < count; i++) {
		id key = MSG(id, unsigned long)(keys, sel("objectAtIndex:"), i);
		id value = MSG(id, id)(fields, sel("objectForKey:"), key);
		const char *k = utf8(key), *val = utf8(value);
		if (!k || !val) continue;
		size_t lk = strlen(k), lv = strlen(val);
		while (n + lk + lv + 4 > size) text = realloc(text, size *= 2);
		memcpy(text + n, k, lk), n += lk;
		text[n++] = ':', text[n++] = ' ';
		memcpy(text + n, val, lv), n += lv;
		text[n++] = '\n';
		text[n] = 0;
	}
	*header = text;
	objc_autoreleasePoolPop(pool);
	return 1;
}

void bv_body(int rid, void **body, long *body_n) {
	*body = NULL;
	*body_n = 0;
	int slot = request_slot(rid);
	if (slot < 0) return;
	void *pool = objc_autoreleasePoolPush();
	id request = MSG(id)(requests[slot].task, sel("request"));
	id data = MSG(id)(request, sel("HTTPBody"));
	if (data) {
		unsigned long len = MSG(unsigned long)(data, sel("length"));
		*body = malloc(len ? len : 1);
		if (len) memcpy(*body, MSG(const void *)(data, sel("bytes")), len);
		*body_n = (long)len;
	} else {
		id stream = MSG(id)(request, sel("HTTPBodyStream"));
		if (stream) {
			size_t have = 0, cap = 65536;
			char *buf = malloc(cap);
			MSG(void)(stream, sel("open"));
			for (;;) {
				if (cap - have < 16384) buf = realloc(buf, cap *= 2);
				long got = MSG(long, void *, unsigned long)(stream, sel("read:maxLength:"), buf + have, cap - have);
				if (got <= 0) break;
				have += (size_t)got;
			}
			MSG(void)(stream, sel("close"));
			*body = buf;
			*body_n = (long)have;
		}
	}
	objc_autoreleasePoolPop(pool);
}

void bv_respond(int rid, int status, const char *header, const void *body, long body_n) {
	int slot = request_slot(rid);
	if (slot < 0) return;
	id task = requests[slot].task;
	requests[slot].task = NULL;
	void *pool = objc_autoreleasePoolPush();
	if (!status) { // a download that Go saved: its page stays
		id error = MSG(id, id, long, id)((id)cls("NSError"), sel("errorWithDomain:code:userInfo:"), nsstring("NSURLErrorDomain"), -999, NULL); // did_fail's
		MSG(void, id)(task, sel("didFailWithError:"), error);
		MSG(void)(task, sel("release"));
		objc_autoreleasePoolPop(pool);
		return;
	}
	id fields = MSG(id)((id)cls("NSMutableDictionary"), sel("dictionary"));
	for (const char *line = header; line && *line;) {
		const char *end = strchr(line, '\n');
		size_t n = end ? (size_t)(end - line) : strlen(line);
		const char *colon = memchr(line, ':', n);
		if (colon) {
			char *name = strndup(line, (size_t)(colon - line));
			const char *v = colon + 1;
			while (v < line + n && *v == ' ') v++;
			char *value = strndup(v, (size_t)(line + n - v));
			id key = nsstring(name), val = nsstring(value);
			id old = MSG(id, id)(fields, sel("objectForKey:"), key);
			if (old) val = MSG(id, id)(MSG(id, id)(old, sel("stringByAppendingString:"), nsstring(", ")), sel("stringByAppendingString:"), val);
			MSG(void, id, id)(fields, sel("setObject:forKey:"), val, key);
			free(name);
			free(value);
		}
		line = end ? end + 1 : NULL;
	}
	id url = MSG(id)(MSG(id)(task, sel("request")), sel("URL"));
	id response = MSG(id, id, long, id, id)(MSG(id)((id)cls("NSHTTPURLResponse"), sel("alloc")), sel("initWithURL:statusCode:HTTPVersion:headerFields:"),
		url, (long)status, nsstring("HTTP/1.1"), fields);
	MSG(void, id)(task, sel("didReceiveResponse:"), response);
	MSG(void)(response, sel("release"));
	if (body_n > 0) {
		id data = MSG(id, const void *, unsigned long)((id)cls("NSData"), sel("dataWithBytes:length:"), body, (unsigned long)body_n);
		MSG(void, id)(task, sel("didReceiveData:"), data);
	}
	MSG(void)(task, sel("didFinish"));
	MSG(void)(task, sel("release"));
	objc_autoreleasePoolPop(pool);
}

void bv_allow(int id, int yes) {} // WebKit asks the user itself
void bv_files(int slot, const char *paths) {
	if (slot < 0 || slot >= ASKS || asks[slot].kind != ASK_FILES) return;
	void *pool = objc_autoreleasePoolPush();
	id urls = NULL;
	if (paths) {
		urls = MSG(id)((id)cls("NSMutableArray"), sel("array"));
		for (const char *p = paths; p;) {
			const char *end = strchr(p, '\n');
			char *path = strndup(p, end ? (size_t)(end - p) : strlen(p));
			MSG(void, id)(urls, sel("addObject:"), MSG(id, id)((id)cls("NSURL"), sel("fileURLWithPath:"), nsstring(path)));
			free(path);
			p = end ? end + 1 : NULL;
		}
	}
	answer_page(&asks[slot], 1, urls);
	objc_autoreleasePoolPop(pool);
}

// bv_print shows the system's print dialog for the page.
void bv_print(int v) {
	void *pool = objc_autoreleasePoolPush();
	id webview = views[v].webview;
#ifdef BV_IOS
	id printing = MSG(id)((id)cls("UIPrintInteractionController"), sel("sharedPrintController"));
	if (printing) {
		MSG(void, id)(printing, sel("setPrintFormatter:"), MSG(id)(webview, sel("viewPrintFormatter")));
		MSG(BOOL_, BOOL_, id)(printing, sel("presentAnimated:completionHandler:"), 1, NULL);
	}
#else
	id window = MSG(id)(webview, sel("window"));
	if (window && yes(MSG(BOOL_, SEL)(webview, sel("respondsToSelector:"), sel("printOperationWithPrintInfo:")))) { // macOS 11
		id info = MSG(id)((id)cls("NSPrintInfo"), sel("sharedPrintInfo"));
		id operation = MSG(id, id)(webview, sel("printOperationWithPrintInfo:"), info);
		MSG(void, Rect)(MSG(id)(operation, sel("view")), sel("setFrame:"), bounds(webview)); // it has none, and prints nothing without
		MSG(void, id, id, SEL, void *)(operation, sel("runOperationModalForWindow:delegate:didRunSelector:contextInfo:"), window, NULL, NULL, NULL);
	}
#endif
	objc_autoreleasePoolPop(pool);
}
