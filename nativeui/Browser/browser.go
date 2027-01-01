// Package Browser shows web pages inside a Godot window, drawn by the
// platform's own browser engine:
//
//   - Windows: Microsoft Edge WebView2 (part of Windows 11, and of Edge on
//     Windows 10).
//   - macOS and iOS: WKWebView, Safari's engine.
//   - Android 8 and later: the system WebView.
//   - Linux and the BSDs: WebKitGTK (libwebkit2gtk-4.1 or 4.0), on X11
//     (or XWayland) and on Wayland. Without it, on Linux, an installed
//     browser of Chromium's family (Chromium, Chrome, Edge, Brave), run
//     as a program of its own and drawn in the Browser's place, or
//     Firefox, driven over WebDriver BiDi.
//   - Web: an iframe over the canvas.
//
// A Browser is a Control: the page covers the rectangle the Control has in
// the window, and follows it as it moves and resizes.
//
//	page := Browser.New()
//	page.Load("https://godotengine.org")
//	page.AsControl().SetSizeFlagsVertical(Control.SizeExpand | Control.SizeFill)
//	parent.AsNode().AddChild(page.AsNode())
//
// # Talking to the page
//
// Every page has a gd object, which it sends strings to Go with, and
// receives Go's from, much like a window's postMessage:
//
//	gd.postMessage("hello")          // the Browser emits Message("hello")
//	gd.onmessage = e => use(e.data)  // or gd.addEventListener("message", ...)
//
// PostMessage sends to the page, and Eval runs a script in it and reports
// the script's value as JSON. Bind goes further: it gives the page Go
// functions to call, which return Promises of their results:
//
//	page.Bind("scores", struct{ Score func(name string) (int, error) }{score})
//
//	const points = await scores.Score("ada");
//
// Any page that is loaded can talk to Go these ways, not only the
// program's own: a Browser that may show other sites should check URL in
// its functions before doing anything that matters.
//
// # Drawing
//
// The page is a native view on top of the window, not a texture that Godot
// draws, so it is above Godot's own drawing (except on Wayland: see the
// platform notes). SetTransparent lets what
// Godot draws show through wherever the page draws nothing, for an HTML
// interface over a game. Overlay is a Control whose children Godot draws
// over the page instead; with both, the page sits between two layers of
// Godot. A Browser hides its
// page while one of Godot's embedded windows is open (a PopupMenu, a
// dialog...), so those aren't hidden underneath it. It also hides the page
// while the Control isn't visible, isn't in the window's own viewport (in
// a SubViewport, say) or the window is minimized.
//
// Err reports why there is no page: the platform has no browser engine
// (consoles), or the system doesn't have the engine installed (WebKitGTK
// nor a Chromium, or WebView2 on an old Windows 10).
//
// # Platform notes
//
//   - macOS and iOS only load http:// pages (as opposed to https://) when
//     the app's Info.plist allows it, with NSAppTransportSecurity →
//     NSAllowsArbitraryLoadsInWebContent.
//   - On the web, sites that refuse to be framed (X-Frame-Options or a
//     frame-ancestors policy) show the browser's error page, and the URL,
//     title and history of another origin's page can't be read: URL is the
//     address that was loaded, Title is empty, Back and Forward do nothing.
//     Pages that fail to load aren't reported.
//   - gd is defined before the page's own scripts run, except on Android
//     and the web, where it's added as early as possible, which may be
//     after the page's first scripts: a page can wait for window.gd.
//   - On the web, only a page of the game's origin gets gd, and Eval only
//     runs in such a page. A page of another origin talks to the game
//     with window.parent.postMessage and message events instead, which is
//     what PostMessage sends it, and can't call bound functions.
//   - A script that doesn't parse is an error from Eval except on Windows
//     and Android, where its result is null.
//   - A transparent page on Linux blends over Godot only when the desktop
//     composites its windows: without a compositor, its clear areas are
//     black, though clicks there still go to Godot. On Windows, making a
//     page transparent after it's shown loads it again.
//   - On the web, a transparent page of another origin takes every click,
//     as the game can't see what it draws.
//   - On Wayland, where a window can't be put inside Godot's, Godot draws
//     the page, as a texture in the Browser's place, and sends it the
//     Browser's input. So the page is drawn in the scene like any Control,
//     under Godot's embedded windows too, and a transparent page always
//     blends. When Godot draws with Vulkan (the Forward+ and Mobile
//     renderers), WebKit draws the page on the GPU and Godot draws it from
//     there, at the page's full frame rate. With the Compatibility
//     renderer, WebKit draws it into memory, without the GPU, and WebGL,
//     video and large animated pages are slow. A <select>'s options are a
//     PopupMenu of Godot's. The page shares Godot's clipboard.
//   - A Chromium is drawn as WebKit is on Wayland, wherever Godot runs,
//     at the page's full frame rate with Vulkan (and faster than WebKit
//     with the Compatibility renderer). Its pages are of
//     https://app.localhost/ where Serve's are, its <select>s are its
//     own, and it has no context menu. A transparent page is drawn over a key
//     color that Godot takes as transparent: what the page draws
//     translucent is drawn opaque, over a near black. Its site data is
//     kept in user://browser/chromium.
//   - Firefox, when neither WebKitGTK nor a Chromium-family browser is
//     installed (or GD_BROWSER=firefox), is driven over WebDriver BiDi
//     instead. It is drawn as a Chromium is, its pages are of
//     https://app.localhost/ where Serve's are, its <select>s are its
//     own, and it has no context menu. Its UI is hidden with
//     userChrome.css, with the crop of the browser's UI above the page
//     as a fallback. A transparent page is drawn over the same key
//     color, painted behind the page only where the page's own
//     backgrounds are transparent: what the page draws
//     translucent is drawn opaque, over a near black. Its site data is
//     kept in user://browser/firefox.
//   - A page that opens a new window (a link with target=_blank, or
//     window.open), as the user clicks or types, opens it in the user's
//     default browser if it's an http:// or https:// address. Any other,
//     Serve's included, doesn't open. window.open returns null, or a
//     window that closes at once. On the web, the browser that the game
//     runs in opens the window itself. SetDomains changes this.
//   - Serve's pages may use the camera, microphone, location, clipboard
//     and notifications without the user being asked; for another site's,
//     the user is, by the browser or by a dialog of Godot's (WebKitGTK,
//     Android). The operating system may still ask for the program, which
//     needs a reason in its export on macOS and iOS (privacy/...), and the
//     permissions on Android (permissions/camera, record_audio,
//     modify_audio_settings, access_fine_location). WebKit has no
//     notifications on macOS and iOS, nor location on macOS, and Android's
//     WebView no notifications, nor lets pages read the clipboard.
//   - Where Godot draws the page (on Wayland, and with a Chromium or
//     Firefox), it's as fine as the screen, at the desktop's scale, and
//     Chinese, Japanese and others are typed with Godot's input method.
//   - window.print shows the browser's or the system's print dialog, but
//     with WebKitGTK, whose own would stop the game: it opens the page as a
//     PDF in the user's viewer.
//   - Downloads go to the user's downloads folder. On macOS, iOS and
//     Android, that's those of Serve's pages, and what pages make
//     themselves (blob: and data: links with a download attribute).
//   - Pages start no sound until the user has clicked or typed in them,
//     except on macOS and with Firefox. SetAutoplay changes this.
//   - WebKitGTK before 2.54.5 can't play video and audio of Serve's, so
//     there the package fetches each file whole and has the page play that:
//     it starts once all of it is there, and stays in memory as long as its
//     element. preload="none" leaves a file until it's played. This is for
//     <video> and <audio> of Serve's in Serve's own pages (in another
//     site's, the handler must allow it with Access-Control-Allow-Origin),
//     not for HLS playlists, nor in a sandboxed frame.
//   - With NVIDIA's driver, WebKitGTK can show videos as plain green, so
//     there the package has it draw them without OpenGL, which takes more of
//     the processor. WEBKIT_GST_DISABLE_GL_SINK=0 in the environment undoes
//     this.
//   - SetDomains works in a page's own links, not in those of its frames.
//     On the web it works in pages of the game's origin, Serve's, but not
//     in another site's.
//   - Overlay's children are drawn over the page on Windows, macOS and
//     Linux. On X11 that's by a transparent window of their own, as on
//     Windows and macOS: this needs the project setting
//     display/window/per_pixel_transparency/allowed and, on Linux, a
//     desktop that composites its windows. On Wayland, Godot draws them
//     over the page as any child. On Android, iOS and the web, and
//     without the setting, the overlay is drawn under the page.
//   - A Chromium's or Firefox's home directory is user://browser, or
//     SetDataDir's, not the user's: it doesn't open their own browser's
//     data, nor see fonts and certificates that are only installed in
//     their home.
//   - Each platform keeps the site data (cookies, storage) of the program
//     in its usual place, unless SetDataDir says where:
//     ~/.local/share/<project name> on Linux (WebKitGTK's),
//     %LOCALAPPDATA%\<project name>\WebView2 on Windows, the app's own
//     container on macOS, iOS and Android.
package Browser

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"graphics.gd/classdb"
	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/OS"
	"graphics.gd/classdb/Viewport"
	"graphics.gd/classdb/Window"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
)

// Instance of a Browser; its page is created as it enters the tree and
// closed as it leaves.
type Instance struct {
	Control.Extension[Instance] `gd:"Browser"`

	// Loaded is emitted when a page has finished loading.
	Loaded Signal.Void `gd:"loaded"`
	// Failed is emitted with the reason when a page could not be loaded,
	// or when there is no browser to load it in (see Err).
	Failed Signal.Solo[string] `gd:"failed(reason)"`
	// Message is emitted with the data the page sends with
	// gd.postMessage(data).
	Message Signal.Solo[string] `gd:"message(data)"`

	want string // the URL to load, kept to reload it after re-entering the tree.

	view     view
	err      error
	placed   rect
	placedIn Vector2i.XY // the window's size
	visible  bool
	evals    map[int]func(string, error) // waiting for their result

	clear bool // SetTransparent

	domains []string // SetDomains', nil if it wasn't called
	key     string   // openFrame's

	dialogs []dialog // what the page asks the user, in turn

	bodies []sentBody // bodyFrame's, for their requests

	// Bind's.
	binds   map[string]*binding
	names   []string // of binds, in the order bound
	session string   // the page's, whose calls are running
	ctx     context.Context
	cancel  context.CancelFunc
	mutex   sync.Mutex
	settled []settlement // by goroutines, for the next frame

	served []served // Serve's responses, by goroutines, for the next frame

	// Overlay's.
	overlay       Control.Instance
	overlayWindow Window.Instance // where it's a window of its own
	overlayHits   []rect          // where it takes the mouse

	drawn drawn // where Godot draws the page
}

var register sync.Once

// New returns a Browser with no page loaded.
func New() *Instance {
	register.Do(func() { classdb.Register[Instance]() })
	return new(Instance)
}

// SetTransparent clears the page's background, so that what Godot draws
// under the Browser shows wherever the page draws nothing. Clicks and touches
// there go to Godot too: wherever the page has only its own background (its
// html and body elements), or elements with the CSS pointer-events: none.
// So an HTML interface over a game only has to give pointer-events: none
// to the elements that cover the screen without being part of it.
func (b *Instance) SetTransparent(transparent bool) {
	if transparent == b.clear {
		return
	}
	b.clear = transparent
	if b.view != nil {
		b.applyTransparent()
	}
}

// Transparent reports whether the page's background is clear (see
// SetTransparent).
func (b *Instance) Transparent() bool { return b.clear }

// applyTransparent tells the view and the page whether the page is
// transparent. Until the page reports where its elements are, all of it
// takes input.
func (b *Instance) applyTransparent() {
	b.view.transparent(b.clear)
	b.view.hits(nil, true, 0)
	b.view.eval(hitsScript(b.clear), 0)
}

// Err reports why the Browser has no page, nil if it has (or will once it
// enters the tree).
func (b *Instance) Err() error { return b.err }

// Load navigates to url.
func (b *Instance) Load(url string) {
	b.want = url
	if b.view != nil {
		b.view.load(url)
	}
}

// Back goes back in the page's history.
func (b *Instance) Back() {
	if b.view != nil {
		b.view.back()
	}
}

// Forward goes forward in the page's history.
func (b *Instance) Forward() {
	if b.view != nil {
		b.view.forward()
	}
}

// Reload loads the page again.
func (b *Instance) Reload() {
	if b.view != nil {
		b.view.reload()
	}
}

// Stop stops loading the page.
func (b *Instance) Stop() {
	if b.view != nil {
		b.view.stop()
	}
}

// URL is the address of the page shown, which changes as the user follows
// links.
func (b *Instance) URL() string {
	if b.view != nil {
		if url := b.view.url(); url != "" {
			return url
		}
	}
	return b.want
}

// Title of the page shown.
func (b *Instance) Title() string {
	if b.view != nil {
		return b.view.title()
	}
	return ""
}

// Loading is true while a page is loading.
func (b *Instance) Loading() bool {
	if b.view != nil {
		return b.view.loading()
	}
	return false
}

// PostMessage sends data to the page, which receives it as the data of a
// message event on its gd object. A message sent while there is no page,
// or while one is loading, may be lost.
func (b *Instance) PostMessage(data string) {
	if b.view != nil {
		b.view.post(data)
	}
}

// Eval runs script in the page and calls result, in a later frame, with
// the script's value (its last expression's) as JSON, "null" when it has
// none or it can't be converted, or with the error the script threw. The
// script runs as a block, so its let and const declarations stay in it.
func (b *Instance) Eval(script string, result func(json string, err error)) {
	if result == nil {
		result = func(string, error) {}
	}
	if b.view == nil {
		err := b.err
		if err == nil {
			err = errNoPage
		}
		result("", err)
		return
	}
	evalIDs++
	if b.evals == nil {
		b.evals = map[int]func(string, error){}
	}
	b.evals[evalIDs] = result
	b.view.eval(evalScript(script), evalIDs)
}

var evalIDs int

var errNoPage = errors.New("Browser: there is no page, the Browser isn't in the tree")

// evalScript wraps a script so that its exceptions become its value,
// without eval (which a page's Content-Security-Policy may forbid): the
// value of a try statement is its block's.
func evalScript(script string) string {
	return "try{\n" + script + "\n}catch(e){({\"gd.error\":String(e)})}"
}

// evalResult is the result of an evalScript, from its value as JSON.
func evalResult(value string) (string, error) {
	if value == "" || value == "undefined" {
		value = "null"
	}
	if strings.HasPrefix(value, `{"gd.error":`) {
		var e map[string]string
		if json.Unmarshal([]byte(value), &e) == nil && len(e) == 1 {
			if text, ok := e["gd.error"]; ok {
				return "", errors.New(text)
			}
		}
	}
	return value, nil
}

// postScript delivers a PostMessage, on platforms where Go runs scripts in
// the page to do so.
func postScript(data string) string {
	quoted, _ := json.Marshal(data)
	return "window.gd&&window.gd._receive&&window.gd._receive(" + string(quoted) + ")"
}

// hitsScript starts or stops the page reporting where it takes input.
func hitsScript(on bool) string {
	if on {
		return "window.gd&&window.gd._hits&&window.gd._hits(true)"
	}
	return "window.gd&&window.gd._hits&&window.gd._hits(false)"
}

// The page's own frames to Go start with frameMark, which gd.postMessage
// doubles at the start of the page's messages to tell them apart.
const frameMark = "\x01"

// hitsFrame is the frame a page sends with where it takes input: "all",
// or x,y,w,h in CSS pixels for each of its rectangles, separated by
// commas. callFrame is a call of a bound function, as JSON (pageCall).
const (
	hitsFrame = frameMark + "h" // the page's hit regions
	callFrame = frameMark + "c" // a call of a bound function
)

// parseHits reads a hitsFrame: the page's width in CSS pixels, then its
// rectangles, or all if the page takes input everywhere.
func parseHits(text string) (rs []rect, all bool, width int) {
	w, text, ok := strings.Cut(text, ":")
	if !ok {
		return nil, true, 0
	}
	width, _ = strconv.Atoi(w)
	if text == "all" {
		return nil, true, width
	}
	rs = []rect{}
	if text == "" {
		return rs, false, width
	}
	var n [4]int
	i := 0
	for field := range strings.SplitSeq(text, ",") {
		v, err := strconv.Atoi(field)
		if err != nil {
			return nil, true, width
		}
		n[i] = v
		if i++; i == 4 {
			rs = append(rs, rect{n[0], n[1], n[2], n[3]})
			i = 0
		}
	}
	return rs, false, width
}

// shim is the script that defines gd in a page, before the page's own
// scripts run where the platform allows, given a JavaScript function that
// sends a string to Go. topOnly leaves frames inside the page without it.
func shim(send string, topOnly bool, page pageSetup) string {
	top := ""
	if topOnly {
		top = "if(w!==w.top)return;"
	}
	list, _ := json.Marshal(page.names)
	if page.names == nil {
		list = []byte("[]")
	}
	return `(function(w){` + top + `if(w.gd&&w.gd._receive)return;
var toGo=` + send + `,ls=[],d=w.document;
var gd={onmessage:null,
postMessage:function(data){var s=String(data);toGo(s.charAt(0)==="\u0001"?"\u0001"+s:s)},
addEventListener:function(t,f){if(t==="message"&&typeof f==="function"&&ls.indexOf(f)<0)ls.push(f)},
removeEventListener:function(t,f){var i=ls.indexOf(f);if(t==="message"&&i>=0)ls.splice(i,1)}};
Object.defineProperty(gd,"_receive",{value:function(data){
var e=new MessageEvent("message",{data:data});
var fs=ls.slice();if(typeof gd.onmessage==="function")fs.unshift(gd.onmessage);
fs.forEach(function(f){try{f.call(gd,e)}catch(x){setTimeout(function(){throw x})}})}});
var hitsOn=false,watched=false,queued=false,last=null;
function measure(){queued=false;if(!hitsOn||!d.body)return;
var out=[],all=false,els=d.body.getElementsByTagName("*"),vw=w.innerWidth,vh=w.innerHeight;
for(var i=0;i<els.length&&!all;i++){var s=w.getComputedStyle(els[i]);
if(s.pointerEvents==="none"||s.visibility!=="visible")continue;
var rs=els[i].getClientRects();
for(var j=0;j<rs.length;j++){var r=rs[j],x=Math.max(0,Math.floor(r.left)),y=Math.max(0,Math.floor(r.top)),
x1=Math.min(vw,Math.ceil(r.right)),y1=Math.min(vh,Math.ceil(r.bottom)),k,inside=false;
if(x1<=x||y1<=y)continue;
for(k=out.length-4;k>=0&&k>=out.length-64;k-=4)if(out[k]<=x&&out[k+1]<=y&&out[k]+out[k+2]>=x1&&out[k+1]+out[k+3]>=y1){inside=true;break}
if(inside)continue;
if(out.length>=4096){all=true;break}
out.push(x,y,x1-x,y1-y)}}
var t=vw+":"+(all?"all":out.join(","));if(t!==last){last=t;toGo("\u0001h"+t)}}
function run(){if(queued)measure()}
function queue(){if(hitsOn&&!queued){queued=true;if(w.requestAnimationFrame)w.requestAnimationFrame(run);setTimeout(run,100)}}
Object.defineProperty(gd,"_hits",{value:function(on){hitsOn=!!on;last=null;
if(hitsOn&&!watched){watched=true;
new MutationObserver(queue).observe(d,{childList:true,subtree:true,attributes:true,characterData:true});
["resize","scroll","load","transitionend","animationend"].forEach(function(t){w.addEventListener(t,queue,true)});
setInterval(queue,250)}
queue()}});
var calls={},callN=0,session=Math.random().toString(36).slice(2);
Object.defineProperty(gd,"_define",{value:function(ns){ns.forEach(function(n){
var p=n.split("."),o=w[p[0]];if((typeof o!=="object"&&typeof o!=="function")||o===null)o=w[p[0]]={};
o[p[1]]=function(){var a=Array.prototype.slice.call(arguments);
return new Promise(function(ok,no){var i=++callN;calls[i]=[ok,no];
try{toGo("\u0001c"+JSON.stringify({s:session,i:i,n:n,a:a}))}catch(x){delete calls[i];no(x)}})}})}});
Object.defineProperty(gd,"_settle",{value:function(s,i,ok,v){if(s!==session)return;
var c=calls[i];if(!c)return;delete calls[i];if(ok)c[0](v);else c[1](new Error(v))}});
gd._define(` + string(list) + `);
` + domainsShim(!topOnly, page) + savesShim(page) + printShim(page) + `w.gd=gd})(window);`
}

// view is a platform's browser view, at the top left of the main window
// and hidden until placed and shown. Every method is called on the main
// thread.
type view interface {
	load(url string)
	// place sets the rectangle in the window's pixels, origin at the top
	// left of its content, with the width of the window as Godot measures
	// it, which the platform divides its own measure of the window by to
	// convert to its units.
	place(r rect, windowWidth int)
	show(visible bool)
	back()
	forward()
	reload()
	stop()
	url() string
	title() string
	loading() bool
	// post sends a PostMessage to the page.
	post(data string)
	// eval runs an evalScript, and reports its value with id, unless id
	// is 0.
	eval(script string, id int)
	// transparent clears the page's background, or makes it opaque again.
	transparent(on bool)
	// hits sets where a transparent page takes input, in CSS pixels from
	// its top left: everywhere if all, else only rs; the rest goes to
	// Godot. width is the page's in CSS pixels, for a view whose own
	// units differ (a page iOS lays out wider than the screen).
	hits(rs []rect, all bool, width int)
	// request reads a request to the Browser's origin that an
	// eventRequest named, and respond answers it, once; a view closed
	// answers its requests itself.
	request(id int) (pageRequest, bool)
	respond(id int, status int, header http.Header, body []byte)
	close()
}

// rect in the window's pixels.
type rect struct{ x, y, w, h int }

// event a view reports, delivered by the next frame's service.
type event struct {
	kind eventKind
	text string // why it failed, the message, or the result's JSON
	id   int    // of the eval, for a result
}

type eventKind int

const (
	eventLoaded eventKind = iota
	eventFailed
	eventMessage
	eventResult  // text is the JSON value of an evalScript
	eventError   // the eval could not run, text says why
	eventRequest // the page asked the Browser's origin for id
	eventOpen    // the page wants text, an address, in a new window
	eventAsk     // the page asks for a permission (asker)
	eventFiles   // the page asks for files (asker)
	eventPrinted // the page was printed to the PDF file text, for the user's viewer
)

// openOutside opens a page that a view's page wants in a new window (a
// link with target=_blank, window.open) in the user's own browser.
func openOutside(address string) {
	if isOutside(address) {
		_ = OS.ShellOpen(address)
	}
}

// isOutside reports whether openOutside may open address: pages choose
// it, so nothing but web pages, which other programs or files may not be,
// and none of Serve's, which only the game can answer.
func isOutside(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Host != "app.localhost"
}

// errUnavailable is the error on platforms with no browser engine.
var errUnavailable = errors.New("Browser: there is no web browser on this platform")

// open is each platform's constructor of a view, in the main window. The
// view calls report with its events, from within service.
//
// service is called once per frame on the main thread, before any view is
// placed: it runs the platform's event loop where Godot doesn't (GTK),
// delivers events and fixes up keyboard focus.

func (b *Instance) EnterTree() {
	if b.view != nil || b.err != nil {
		return
	}
	b.view, b.err = open(b.report, b.setup())
	if b.err != nil {
		b.view = nil
		b.Failed.Emit(b.err.Error())
		return
	}
	b.placed, b.placedIn, b.visible = rect{}, Vector2i.XY{}, false
	if d, ok := b.view.(drawnView); ok {
		b.startDrawn(d)
	}
	if b.clear {
		b.applyTransparent()
	}
	if b.want != "" {
		b.view.load(b.want)
	}
}

func (b *Instance) ExitTree() {
	if b.view != nil {
		b.stopDrawn()
		b.closeDialogs()
		b.view.close()
		b.view = nil
		shownChanged(b, false)
	}
	b.err = nil
	b.stopCalls()
	evals := b.evals
	b.evals = nil
	for _, result := range evals {
		result("", errors.New("Browser: the page was closed"))
	}
}

func (b *Instance) report(e event) {
	switch e.kind {
	case eventLoaded:
		if b.clear && b.view != nil {
			b.view.eval(hitsScript(true), 0)
		}
		if len(b.names) > 0 && b.view != nil {
			b.view.eval(defineScript(b.names), 0) // for those bound since gd was made
		}
		if b.domains != nil && b.view != nil {
			b.view.eval(domainsScript(b.domains, ""), 0) // if set since
		}
		b.Loaded.Emit()
	case eventFailed:
		b.Failed.Emit(e.text)
	case eventMessage:
		if strings.HasPrefix(e.text, frameMark) && !strings.HasPrefix(e.text, frameMark+frameMark) {
			if text, ok := strings.CutPrefix(e.text, hitsFrame); ok && b.clear && b.view != nil {
				b.view.hits(parseHits(text))
			}
			if text, ok := strings.CutPrefix(e.text, callFrame); ok {
				b.called(text)
			}
			if text, ok := strings.CutPrefix(e.text, bodyFrame); ok {
				b.bodySent(text)
			}
			if text, ok := strings.CutPrefix(e.text, printFrame); ok {
				b.printed(text)
			}
			if text, ok := strings.CutPrefix(e.text, saveFrame); ok {
				b.saved(text)
			}
			if text, ok := strings.CutPrefix(e.text, openFrame); ok {
				b.clicked(text)
			}
			return
		}
		b.Message.Emit(strings.TrimPrefix(e.text, frameMark))
	case eventRequest:
		b.request(e.id)
	case eventOpen:
		b.opened(e.text)
	case eventAsk:
		b.ask(e.id, e.text)
	case eventFiles:
		b.askFiles(e.id, e.text)
	case eventPrinted:
		_ = OS.ShellOpen(e.text)
	case eventResult, eventError:
		result, ok := b.evals[e.id]
		if !ok {
			return
		}
		delete(b.evals, e.id)
		if e.kind == eventError {
			result("", errors.New(e.text))
		} else {
			result(evalResult(e.text))
		}
	}
}

var lastFrame = -1

func (b *Instance) Process(delta Float.X) {
	if frame := Engine.GetProcessFrames(); frame != lastFrame {
		lastFrame = frame
		service()
	}
	b.settleAsync()
	b.respondAll()
	if b.view == nil {
		return
	}
	if b.drawn.view != nil {
		b.processDrawn()
		return
	}
	r, covered, ok := b.windowRect()
	if ok {
		// Pages lay out for the size of their view, so a hidden view is
		// kept at its place too.
		// The window's size matters too: macOS measures from the bottom.
		size := DisplayServer.WindowGetSize(DisplayServer.MainWindowId)
		if r != b.placed || size != b.placedIn {
			b.placed, b.placedIn = r, size
			b.view.place(r, int(size.X))
		}
	}
	visible := ok && !covered && b.AsCanvasItem().IsVisibleInTree()
	b.placeOverlay(r, visible)
	if visible != b.visible {
		b.visible = visible
		b.view.show(visible)
		shownChanged(b, visible)
	}
}

// windowRect is where the Control is in the main window's pixels; ok is
// false when it isn't drawn straight into the main window, covered is
// true while an embedded window could be under the page.
func (b *Instance) windowRect() (r rect, covered, ok bool) {
	if DisplayServer.WindowGetMode(DisplayServer.MainWindowId) == DisplayServer.WindowModeMinimized {
		return rect{}, false, false
	}
	win := Window.Get(b.AsNode())
	if win == Window.Nil || win.GetWindowId() != int(DisplayServer.MainWindowId) {
		return rect{}, false, false
	}
	vp := win.AsViewport()
	if Viewport.Get(b.AsNode()).ID() != vp.ID() {
		return rect{}, false, false // in a SubViewport
	}
	// The Control's own transform, any CanvasLayer's, and the window's
	// stretch (content scale).
	t := Transform2D.Mul(vp.GetFinalTransform(), b.AsCanvasItem().GetGlobalTransformWithCanvas())
	from := Transform2D.Vector(Vector2.Zero, t)
	to := Transform2D.Vector(b.AsControl().Size(), t)
	r = rect{x: round(min(from.X, to.X)), y: round(min(from.Y, to.Y))}
	r.w = round(max(from.X, to.X)) - r.x
	r.h = round(max(from.Y, to.Y)) - r.y
	if r.w <= 0 || r.h <= 0 {
		return rect{}, false, false
	}
	for _, sub := range win.GetEmbeddedInView(vp) {
		if sub.Visible() && !(b.overlayWindow != Window.Nil && sub.ID() == b.overlayWindow.ID()) && Object.Instance(sub.AsObject()).ClassName() != "TooltipPanel" {
			covered = true
			break
		}
	}
	return r, covered, true
}

func round(x Float.X) int {
	if x < 0 {
		return int(x - 0.5)
	}
	return int(x + 0.5)
}

var (
	shown      = map[*Instance]bool{}
	savedSleep = -1
)

// shownChanged keeps Godot's low processor mode from sleeping long between
// frames while a page is shown, on platforms whose browser is run by the
// frames (GTK's event loop): at the default 6900µs WebKit stays smooth.
func shownChanged(b *Instance, visible bool) {
	if visible {
		shown[b] = true
	} else {
		delete(shown, b)
	}
	if !pumpedByFrames {
		return
	}
	switch {
	case len(shown) > 0 && savedSleep < 0 && OS.LowProcessorUsageMode():
		savedSleep = OS.LowProcessorUsageModeSleepUsec()
		if savedSleep > 6900 {
			OS.SetLowProcessorUsageModeSleepUsec(6900)
		}
	case len(shown) == 0 && savedSleep >= 0:
		OS.SetLowProcessorUsageModeSleepUsec(savedSleep)
		savedSleep = -1
	}
}
