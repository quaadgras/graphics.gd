//go:build windows

package Browser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	win "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/ProjectSettings"
)

// Microsoft Edge WebView2, from Go through COM, without WebView2Loader.dll:
// the runtime is found in the registry, as the loader does. Godot's own
// message loop delivers WebView2's callbacks on the main thread.

const pumpedByFrames = false

var (
	user32               = win.NewLazySystemDLL("user32.dll")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procGetFocus         = user32.NewProc("GetFocus")
	procSetFocus         = user32.NewProc("SetFocus")
	procGetAncestor      = user32.NewProc("GetAncestor")
	procWindowFromPoint  = user32.NewProc("WindowFromPoint")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procScreenToClient   = user32.NewProc("ScreenToClient")
	procGetDpiForWindow  = user32.NewProc("GetDpiForWindow")
	procSetCapture       = user32.NewProc("SetCapture")
	procReleaseCapture   = user32.NewProc("ReleaseCapture")
	procSetCursor        = user32.NewProc("SetCursor")
	procCallWindowProcW  = user32.NewProc("CallWindowProcW")
	procTrackMouseEvent  = user32.NewProc("TrackMouseEvent")
	procSetWindowLongPtr = user32.NewProc(map[bool]string{true: "SetWindowLongW", false: "SetWindowLongPtrW"}[runtime.GOARCH == "386"])

	procDCompositionCreateDevice2 = win.NewLazySystemDLL("dcomp.dll").NewProc("DCompositionCreateDevice2")
)

// Interface IDs, from WebView2.h.
var (
	iidEnvironmentCompleted = mustGUID("{4e8a3389-c9d8-4bd2-b6b5-124fee6cc14d}")
	iidControllerCompleted  = mustGUID("{6c4819f3-c9b7-4260-8127-c9f5bde7f68c}")
	iidNavigationStarting   = mustGUID("{9adbe429-f36d-432b-9ddc-f8881fbd76e3}")
	iidNavigationCompleted  = mustGUID("{d33a35bf-1c49-4f98-93ab-006e0533fe1c}")
	iidEnvironmentOptions   = mustGUID("{2fde08a8-1e9a-4766-8c05-95a9ceb9d1c5}")
	iidScriptAdded          = mustGUID("{b99369f3-9b11-47b5-bc6f-8e7895fcea17}")
	iidScriptExecuted       = mustGUID("{49511172-cc67-4bca-9923-137112f4c4cc}")
	iidPermissionRequested  = mustGUID("{15e1c6a3-c72a-4df3-91d7-d097fbec6bfd}")
	iidWebView4             = mustGUID("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
	iidDownloadStarting     = mustGUID("{efedc989-c396-41ca-83f7-07f845a55724}")
	iidNewWindowRequested   = mustGUID("{d4c185fe-c81c-4989-97af-2d3fa7ab5651}")
	iidWebMessageReceived   = mustGUID("{57213f19-00e6-49fa-8e07-898ea01ecbd2}")
	iidController2          = mustGUID("{c979903e-d4ca-4228-92eb-47ee3fa96eab}")
	iidController           = mustGUID("{4d00c0d1-9434-4eb6-8078-8697a560334f}")
	iidEnvironment3         = mustGUID("{80a22ae3-be7c-4ce2-afe1-5a50056cdeeb}")
	iidCompositionCompleted = mustGUID("{02fab84b-1428-4fb7-ad45-1b2e64736184}")
	iidCursorChanged        = mustGUID("{9da43ccc-26e1-4dad-b56c-d8961c94c571}")
	// From dcomp.h.
	iidDCompDesktopDevice = mustGUID("{5f4633fe-1e08-4cb8-8c75-ce24333f5602}")
)

// Vtable indices, from WebView2.h.
const (
	environmentCreateController = 3

	controllerPutIsVisible   = 4
	controllerPutBounds      = 6
	controllerClose          = 24
	controllerGetCoreWebView = 25

	controllerMoveFocus = 12

	controller2PutDefaultBackgroundColor = 27

	environment3CreateCompositionController = 9

	compositionPutRootVisualTarget = 4
	compositionSendMouseInput      = 5
	compositionGetCursor           = 7
	compositionAddCursorChanged    = 9

	// IDCompositionDesktopDevice, IDCompositionTarget, IDCompositionVisual.
	dcompCommit              = 3
	dcompCreateVisual        = 6
	dcompCreateTargetForHwnd = 24
	targetSetRoot            = 3
	visualAddVisual          = 16
	visualRemoveVisual       = 17

	webviewGetSource              = 4
	webviewNavigate               = 5
	webviewAddNavigationStarting  = 7
	webviewAddNavigationCompleted = 15
	webviewAddScript              = 27 // AddScriptToExecuteOnDocumentCreated
	webviewExecuteScript          = 29
	webviewReload                 = 31
	webviewAddWebMessageReceived  = 34
	webviewGoBack                 = 40
	webviewGoForward              = 41
	webviewStop                   = 43
	webviewAddPermissionRequested = 23
	webview4AddDownloadStarting   = 75
	webviewAddNewWindowRequested  = 44
	webviewGetDocumentTitle       = 48

	navigationGetIsSuccess      = 3
	navigationGetWebErrorStatus = 4

	messageTryGetWebMessageAsString = 5

	permissionGetUri   = 3
	permissionPutState = 7

	newWindowGetUri             = 3
	newWindowPutHandled         = 6
	newWindowGetIsUserInitiated = 8
)

// shimSend is how pages send to Go.
const shimSend = `function(s){window.chrome.webview.postMessage(s)}`

// The WebView2 environment (its browser process) is shared by every view
// and made once, asynchronously; views opened meanwhile wait for it.
var webview2 struct {
	tried   bool
	err     error
	env     unsafe.Pointer
	waiting []*edgeView
	events  []edgeEvent
	mouse   bool // a mouse button was down last frame
	views   map[*edgeView]bool

	// For transparent pages: DirectComposition's device, and its target
	// over Godot's window, whose root visual holds each view's.
	dcomp, target, root unsafe.Pointer
	// Godot's window procedure, which visual's views take the mouse from.
	subclassed win.HWND
	godotProc  uintptr
	capture    *edgeView // a button went down in its page
	forwarded  bool      // a button press went to a page this frame
}

type edgeEvent struct {
	view  *edgeView
	event event
}

type edgeView struct {
	page       pageSetup // for the shim
	report     func(event)
	parent     win.HWND
	controller unsafe.Pointer
	webview    unsafe.Pointer
	handlers   []*comObject
	closed     bool
	ready      bool // the shim is added, pages can be loaded

	want     string // URL to load once ready
	bounds   win.Rect
	visible  bool
	isLoaded bool      // loading, as the navigation events say
	aborted  time.Time // when its connection was, which a download that starts explains

	// A transparent page is a composition visual over Godot's window,
	// which gets the mouse's messages: those over the page's elements
	// (hitRects, in CSS pixels, or all of it) are sent to the page.
	clear       bool
	all         bool
	hitRects    []rect
	composition unsafe.Pointer // ICoreWebView2CompositionController
	visual      unsafe.Pointer // IDCompositionVisual
	cursor      uintptr        // the page's, over its elements
	inside      bool           // the mouse is over the page's elements
}

func open(report func(event), page pageSetup) (view, error) {
	if !webview2.tried {
		webview2.tried = true
		webview2.err = startWebView2()
	}
	if webview2.err != nil {
		return nil, webview2.err
	}
	v := &edgeView{
		page:   page,
		report: report,
		parent: win.HWND(DisplayServer.WindowGetNativeHandle(DisplayServer.WindowHandle, DisplayServer.MainWindowId)),
		bounds: win.Rect{Right: 100, Bottom: 100},
		all:    true,
	}
	if webview2.views == nil {
		webview2.views = map[*edgeView]bool{}
	}
	webview2.views[v] = true
	if webview2.env != nil {
		v.create()
	} else {
		webview2.waiting = append(webview2.waiting, v)
	}
	return v, nil
}

// startWebView2 finds the runtime and starts making the environment.
func startWebView2() error {
	switch err := win.CoInitializeEx(0, win.COINIT_APARTMENTTHREADED); {
	case err == nil, err == syscall.Errno(1): // S_OK, S_FALSE (already)
	case err == syscall.Errno(0x80010106): // RPC_E_CHANGED_MODE
		return errors.New("Browser: WebView2 needs the main thread to be a single-threaded COM apartment, it is multi-threaded")
	default:
		return fmt.Errorf("Browser: CoInitializeEx: %w", err)
	}
	create, internal, err := findWebView2()
	if err != nil {
		return err
	}
	folder, _ := os.UserCacheDir() // %LOCALAPPDATA%
	name, _ := ProjectSettings.GetSetting("application/config/name", "").(string)
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < ' ' {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	}
	folder = filepath.Join(folder, name, "WebView2")
	if dir := dataFolder(); dir != "" {
		folder = filepath.Join(dir, "WebView2")
	}
	folder16, _ := win.UTF16PtrFromString(folder)
	options := newEnvironmentOptions()
	var completed *comObject
	completed = newHandler(iidEnvironmentCompleted, func(hr, env uintptr) uintptr {
		completed.forget()
		waiting := webview2.waiting
		webview2.waiting = nil
		if uint32(hr) != sOK || env == 0 {
			webview2.err = fmt.Errorf("Browser: WebView2 would not start (%#x)", uint32(hr))
			for _, v := range waiting {
				v.fail(webview2.err.Error())
			}
			return sOK
		}
		webview2.env = asPointer(env)
		comAddRef(webview2.env)
		for _, v := range waiting {
			if !v.closed {
				v.create()
			}
		}
		return sOK
	})
	var hr uintptr
	if internal {
		hr, _, _ = create.Call(1, 0, uintptr(unsafe.Pointer(folder16)), options.ptr(), completed.ptr())
	} else {
		hr, _, _ = create.Call(0, uintptr(unsafe.Pointer(folder16)), options.ptr(), completed.ptr())
	}
	runtime.KeepAlive(folder16)
	if uint32(hr) != sOK {
		return fmt.Errorf("Browser: WebView2 would not start (%#x)", uint32(hr))
	}
	return nil
}

// findWebView2 finds the installed runtime's own entry point, where
// EdgeUpdate says it is, for each release channel, else a
// WebView2Loader.dll that the program ships beside it.
func findWebView2() (create *win.Proc, internal bool, err error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64", "386": "x86"}[runtime.GOARCH]
	channels := []string{
		"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", // stable
		"{2CD8A007-E189-409D-A2C8-9AF4EF3C72AA}", // beta
		"{0D50BFEC-CD6A-4F9A-964C-C7416E3ACB10}", // dev
		"{65C35B14-6C1D-4122-AC46-7148CC9D6497}", // canary
	}
	for _, channel := range channels {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			key, err := registry.OpenKey(root, `Software\Microsoft\EdgeUpdate\ClientState\`+channel, registry.QUERY_VALUE|registry.WOW64_32KEY)
			if err != nil {
				continue
			}
			dir, _, err := key.GetStringValue("EBWebView")
			key.Close()
			if err != nil || dir == "" {
				continue
			}
			for _, path := range []string{
				filepath.Join(dir, "EBWebView", arch, "EmbeddedBrowserWebView.dll"),
				filepath.Join(dir, arch, "EmbeddedBrowserWebView.dll"),
			} {
				dll, err := win.LoadDLL(path)
				if err != nil {
					continue
				}
				if proc, err := dll.FindProc("CreateWebViewEnvironmentWithOptionsInternal"); err == nil {
					return proc, true, nil
				}
			}
		}
	}
	if dll, err := win.LoadDLL("WebView2Loader.dll"); err == nil {
		if proc, err := dll.FindProc("CreateCoreWebView2EnvironmentWithOptions"); err == nil {
			return proc, false, nil
		}
	}
	return nil, false, errors.New("Browser: Microsoft Edge WebView2 is not installed, get it from https://go.microsoft.com/fwlink/p/?LinkId=2124703")
}

// newEnvironmentOptions is ICoreWebView2EnvironmentOptions, with nothing
// set but SetAutoplay's: no other browser arguments, the user's language.
func newEnvironmentOptions() *comObject {
	empty := syscall.NewCallback(func(this, out uintptr) uintptr {
		*(*uintptr)(asPointer(out)) = comAllocString("")
		return sOK
	})
	arguments := syscall.NewCallback(func(this, out uintptr) uintptr {
		text := ""
		if autoplay {
			text = chromeAutoplay
		}
		*(*uintptr)(asPointer(out)) = comAllocString(text)
		return sOK
	})
	version := syscall.NewCallback(func(this, out uintptr) uintptr {
		*(*uintptr)(asPointer(out)) = comAllocString("86.0.616.0") // the oldest runtime with these interfaces
		return sOK
	})
	falseBool := syscall.NewCallback(func(this, out uintptr) uintptr {
		*(*int32)(asPointer(out)) = 0
		return sOK
	})
	notImpl := syscall.NewCallback(func(this, value uintptr) uintptr { return eNotImpl })
	vtbl := []uintptr{
		comQueryInterface, comRefCount, comRefCount,
		arguments, notImpl, // AdditionalBrowserArguments
		empty, notImpl, // Language
		version, notImpl, // TargetCompatibleBrowserVersion
		falseBool, notImpl, // AllowSingleSignOnUsingOSPrimaryAccount
	}
	return newComObject(vtbl, iidEnvironmentOptions, nil)
}

func (v *edgeView) fail(reason string) {
	v.queue(event{kind: eventFailed, text: reason})
}

func (v *edgeView) queue(e event) {
	webview2.events = append(webview2.events, edgeEvent{v, e})
}

// create makes the view's controller, in the Godot window: a window of
// WebView2's in it, or for a transparent page a composition visual over
// it, as a window's transparency would show Godot's GDI surface, not what
// it renders.
func (v *edgeView) create() {
	if v.clear {
		v.createVisual()
		return
	}
	var completed *comObject
	completed = newHandler(iidControllerCompleted, func(hr, controller uintptr) uintptr {
		completed.forget()
		if uint32(hr) != sOK || controller == 0 {
			if !v.closed {
				v.fail(fmt.Sprintf("Browser: WebView2 would not start (%#x)", uint32(hr)))
			}
			return sOK
		}
		c := asPointer(controller)
		if v.closed || v.clear { // made transparent meanwhile: a visual instead
			comCall(c, controllerClose)
			if !v.closed {
				v.createVisual()
			}
			return sOK
		}
		comAddRef(c)
		v.attach(c)
		return sOK
	})
	if hr := comCall(webview2.env, environmentCreateController, uintptr(v.parent), completed.ptr()); hr != sOK {
		completed.forget()
		v.fail(fmt.Sprintf("Browser: WebView2 would not start (%#x)", hr))
	}
}

// attach sets the view up with its controller, c.
func (v *edgeView) attach(c unsafe.Pointer) {
	{
		v.controller = c
		if v.clear {
			v.applyBackground()
		}
		var webview unsafe.Pointer
		comCall(c, controllerGetCoreWebView, uintptr(unsafe.Pointer(&webview)))
		v.webview = webview
		if webview == nil {
			v.fail("Browser: WebView2 would not start")
			return
		}
		var token int64
		starting := newHandler(iidNavigationStarting, func(sender, args uintptr) uintptr {
			v.isLoaded, v.aborted = true, time.Time{}
			return sOK
		})
		comCall(webview, webviewAddNavigationStarting, starting.ptr(), uintptr(unsafe.Pointer(&token)))
		completedNav := newHandler(iidNavigationCompleted, func(sender, args uintptr) uintptr {
			v.navigated(asPointer(args))
			return sOK
		})
		comCall(webview, webviewAddNavigationCompleted, completedNav.ptr(), uintptr(unsafe.Pointer(&token)))
		message := newHandler(iidWebMessageReceived, func(sender, args uintptr) uintptr {
			var p *uint16
			if comCall(asPointer(args), messageTryGetWebMessageAsString, uintptr(unsafe.Pointer(&p))) == sOK {
				v.queue(event{kind: eventMessage, text: comString(p)})
			}
			return sOK
		})
		comCall(webview, webviewAddWebMessageReceived, message.ptr(), uintptr(unsafe.Pointer(&token)))
		newWindow := newHandler(iidNewWindowRequested, func(sender, args uintptr) uintptr {
			a := asPointer(args)
			comCall(a, newWindowPutHandled, 1) // or WebView2 opens one of its own
			var byUser int32
			comCall(a, newWindowGetIsUserInitiated, uintptr(unsafe.Pointer(&byUser)))
			var p *uint16
			if comCall(a, newWindowGetUri, uintptr(unsafe.Pointer(&p))) == sOK {
				if address := comString(p); byUser != 0 {
					v.queue(event{kind: eventOpen, text: address})
				}
			}
			return sOK
		})
		comCall(webview, webviewAddNewWindowRequested, newWindow.ptr(), uintptr(unsafe.Pointer(&token)))
		// Serve's pages may use anything; WebView2 asks the user for the others.
		permission := newHandler(iidPermissionRequested, func(sender, args uintptr) uintptr {
			a := asPointer(args)
			var p *uint16
			if comCall(a, permissionGetUri, uintptr(unsafe.Pointer(&p))) == sOK && ownPage(comString(p)) {
				comCall(a, permissionPutState, 1) // COREWEBVIEW2_PERMISSION_STATE_ALLOW
			}
			return sOK
		})
		comCall(webview, webviewAddPermissionRequested, permission.ptr(), uintptr(unsafe.Pointer(&token)))
		v.handlers = append(v.handlers, starting, completedNav, message, newWindow, permission)
		// A download ends the navigation to it, whose page stays.
		var webview4 unsafe.Pointer
		if comCall(webview, 0, uintptr(unsafe.Pointer(&iidWebView4)), uintptr(unsafe.Pointer(&webview4))) == sOK && webview4 != nil {
			download := newHandler(iidDownloadStarting, func(sender, args uintptr) uintptr {
				v.aborted = time.Time{}
				return sOK
			})
			comCall(webview4, webview4AddDownloadStarting, download.ptr(), uintptr(unsafe.Pointer(&token)))
			comRelease(webview4)
			v.handlers = append(v.handlers, download)
		}
		v.serveFrom(webview)
		// What was asked for while it was starting.
		comCall(c, controllerPutBounds, rectArgs(&v.bounds)...)
		comCall(c, controllerPutIsVisible, boolArg(v.visible))
		// Pages are loaded once the shim is there for them.
		script, _ := win.UTF16PtrFromString(shim(shimSend, true, v.page))
		var added *comObject
		added = newHandler(iidScriptAdded, func(hr, id uintptr) uintptr {
			added.forget()
			if v.closed {
				return sOK
			}
			v.ready = true
			if v.want != "" {
				v.navigate(v.want)
			}
			return sOK
		})
		if hr := comCall(webview, webviewAddScript, uintptr(unsafe.Pointer(script)), added.ptr()); hr != sOK {
			added.forget()
			v.ready = true
			if v.want != "" {
				v.navigate(v.want)
			}
		}
		runtime.KeepAlive(script)
	}
}

// connectionAborted is also the status of a download.
const connectionAborted = 9

var webErrors = []string{
	"the page could not be loaded",
	"the site's certificate is for another name",
	"the site's certificate has expired",
	"the site asked for a client certificate",
	"the site's certificate has been revoked",
	"the site's certificate is not valid",
	"the server is unreachable",
	"the server took too long to answer",
	"the server's answer was not valid HTTP",
	"the connection was aborted",
	"the connection was reset",
	"the network connection was lost",
	"could not connect to the server",
	"the server's name could not be found",
	"", // cancelled: another navigation replaced it
	"a redirect failed",
	"an unexpected error happened",
	"the site needs a username and password",
	"the proxy needs a username and password",
}

func (v *edgeView) navigated(args unsafe.Pointer) {
	v.isLoaded = false
	var ok int32
	comCall(args, navigationGetIsSuccess, uintptr(unsafe.Pointer(&ok)))
	if ok != 0 {
		v.queue(event{kind: eventLoaded})
		return
	}
	var status int32
	comCall(args, navigationGetWebErrorStatus, uintptr(unsafe.Pointer(&status)))
	reason := webErrors[0]
	if status >= 0 && int(status) < len(webErrors) {
		reason = webErrors[status]
	}
	if status == connectionAborted {
		v.aborted = time.Now()
		return
	}
	if reason != "" {
		v.fail(reason)
	}
}

// applyBackground makes the page's background clear or white.
func (v *edgeView) applyBackground() {
	var c2 unsafe.Pointer
	if comCall(v.controller, 0, uintptr(unsafe.Pointer(&iidController2)), uintptr(unsafe.Pointer(&c2))) != sOK || c2 == nil {
		return // older than WebView2 1.0.774
	}
	color := uintptr(0xffffffff) // A, R, G, B bytes from the lowest
	if v.clear {
		color = 0xffffff00 // A 0
	}
	comCall(c2, controller2PutDefaultBackgroundColor, color)
	comRelease(c2)
}

// repaint paints the page now: WebView2 shows a new background at the
// page's next paint, which a still page may never have.
func (v *edgeView) repaint() {
	if v.visible {
		comCall(v.controller, controllerPutIsVisible, 0)
		comCall(v.controller, controllerPutIsVisible, 1)
	}
}

// createVisual makes the view's controller as a composition visual over
// Godot's window, which forwards the mouse to it.
func (v *edgeView) createVisual() {
	if err := startComposition(v.parent); err != nil {
		v.fail(err.Error())
		return
	}
	var env3 unsafe.Pointer
	if comCall(webview2.env, 0, uintptr(unsafe.Pointer(&iidEnvironment3)), uintptr(unsafe.Pointer(&env3))) != sOK || env3 == nil {
		v.fail("Browser: this WebView2 is too old for transparent pages (1.0.774 or later is needed)")
		return
	}
	defer comRelease(env3)
	var completed *comObject
	completed = newHandler(iidCompositionCompleted, func(hr, controller uintptr) uintptr {
		completed.forget()
		if uint32(hr) != sOK || controller == 0 {
			if !v.closed {
				v.fail(fmt.Sprintf("Browser: WebView2 would not start (%#x)", uint32(hr)))
			}
			return sOK
		}
		composition := asPointer(controller)
		var c unsafe.Pointer
		comCall(composition, 0, uintptr(unsafe.Pointer(&iidController)), uintptr(unsafe.Pointer(&c)))
		if v.closed || c == nil {
			if c != nil {
				comCall(c, controllerClose)
				comRelease(c)
			}
			return sOK
		}
		comAddRef(composition)
		v.composition = composition
		comCall(webview2.dcomp, dcompCreateVisual, uintptr(unsafe.Pointer(&v.visual)))
		comCall(webview2.root, visualAddVisual, uintptr(v.visual), 1, 0)
		comCall(composition, compositionPutRootVisualTarget, uintptr(v.visual))
		comCall(webview2.dcomp, dcompCommit)
		var token int64
		cursor := newHandler(iidCursorChanged, func(sender, args uintptr) uintptr {
			comCall(composition, compositionGetCursor, uintptr(unsafe.Pointer(&v.cursor)))
			return sOK
		})
		comCall(composition, compositionAddCursorChanged, cursor.ptr(), uintptr(unsafe.Pointer(&token)))
		v.handlers = append(v.handlers, cursor)
		v.attach(c)
		return sOK
	})
	if hr := comCall(env3, environment3CreateCompositionController, uintptr(v.parent), completed.ptr()); hr != sOK {
		completed.forget()
		v.fail(fmt.Sprintf("Browser: WebView2 would not start (%#x)", hr))
	}
}

// startComposition makes the DirectComposition target over Godot's
// window, and takes its mouse messages.
func startComposition(parent win.HWND) error {
	if webview2.dcomp == nil {
		if procDCompositionCreateDevice2.Find() != nil {
			return errors.New("Browser: transparent pages need Windows 8.1 or later")
		}
		var device, target, root unsafe.Pointer
		if hr, _, _ := procDCompositionCreateDevice2.Call(0, uintptr(unsafe.Pointer(&iidDCompDesktopDevice)), uintptr(unsafe.Pointer(&device))); uint32(hr) != sOK {
			return fmt.Errorf("Browser: DirectComposition would not start (%#x)", uint32(hr))
		}
		if hr := comCall(device, dcompCreateTargetForHwnd, uintptr(parent), 1, uintptr(unsafe.Pointer(&target))); hr != sOK {
			comRelease(device)
			return fmt.Errorf("Browser: DirectComposition would not start (%#x)", hr)
		}
		comCall(device, dcompCreateVisual, uintptr(unsafe.Pointer(&root)))
		comCall(target, targetSetRoot, uintptr(root))
		comCall(device, dcompCommit)
		webview2.dcomp, webview2.target, webview2.root = device, target, root
	}
	if webview2.subclassed != parent {
		webview2.subclassed = parent
		webview2.godotProc, _, _ = procSetWindowLongPtr.Call(uintptr(parent), ^uintptr(3) /* GWLP_WNDPROC, -4 */, windowProc)
	}
	return nil
}

// recreate makes the view again, keeping its page, to change how it's
// hosted.
func (v *edgeView) recreate() {
	if url := v.url(); url != "" {
		v.want = url
	}
	v.release()
	for _, h := range v.handlers {
		h.forget()
	}
	v.handlers = nil
	v.ready = false
	v.create()
}

// windowProc takes the mouse messages of Godot's window that are over a
// transparent page's elements, and sends them to the page: the event kinds
// WebView2 takes are the messages' numbers, its keys their wParam's.
var windowProc = syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
	const (
		wmSetCursor  = 0x20
		wmMouseMove  = 0x200
		wmMouseWheel = 0x20a
		wmMouseLast  = 0x20e // WM_MOUSEHWHEEL
		wmMouseLeave = 0x2a3
		buttons      = 0x73 // MK_LBUTTON, RBUTTON, MBUTTON, XBUTTON1, XBUTTON2
	)
	switch {
	case msg == wmSetCursor && lparam&0xffff == 1: // HTCLIENT
		for v := range webview2.views {
			if v.inside && v.cursor != 0 {
				procSetCursor.Call(v.cursor)
				return 1
			}
		}
	case msg == wmMouseLeave:
		for v := range webview2.views {
			v.leave()
		}
	case msg >= wmMouseMove && msg <= wmMouseLast:
		x, y := int32(int16(lparam)), int32(int16(lparam>>16))
		if msg == wmMouseWheel || msg == wmMouseLast { // in screen coordinates
			pt := struct{ X, Y int32 }{x, y}
			procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
			x, y = pt.X, pt.Y
		}
		for v := range webview2.views {
			if v.composition == nil || !v.visible {
				continue
			}
			if webview2.capture != v && !v.hit(x, y) {
				v.leave()
				continue
			}
			if !v.inside {
				v.inside = true
				// WM_MOUSELEAVE, for when the mouse leaves the window.
				track := struct {
					Size, Flags uint32
					Window      uintptr
					Hover       uint32
				}{Flags: 2 /* TME_LEAVE */, Window: hwnd}
				track.Size = uint32(unsafe.Sizeof(track))
				procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&track)))
			}
			data := uintptr(0)
			if msg == wmMouseWheel || msg >= 0x20b { // wheels, X buttons
				data = (wparam >> 16) & 0xffff
			}
			v.mouse(msg, wparam&0xffff, data, x-v.bounds.Left, y-v.bounds.Top)
			switch msg {
			case 0x201, 0x203, 0x204, 0x206, 0x207, 0x209, 0x20b, 0x20d: // a button down
				webview2.capture = v
				webview2.forwarded = true
				procSetCapture.Call(hwnd)
				comCall(v.controller, controllerMoveFocus, 0) // COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC
			case 0x202, 0x205, 0x208, 0x20c: // up
				if wparam&buttons == 0 {
					webview2.capture = nil
					procReleaseCapture.Call()
				}
			}
			return 0
		}
	}
	ret, _, _ := procCallWindowProcW.Call(webview2.godotProc, hwnd, msg, wparam, lparam)
	return ret
})

// hit is true when x, y (in Godot's window) is over the page's elements.
func (v *edgeView) hit(x, y int32) bool {
	if x < v.bounds.Left || y < v.bounds.Top || x >= v.bounds.Right || y >= v.bounds.Bottom {
		return false
	}
	if v.all || !v.clear {
		return true
	}
	dpi := uintptr(96)
	if procGetDpiForWindow.Find() == nil { // Windows 10 1607
		if d, _, _ := procGetDpiForWindow.Call(uintptr(v.parent)); d > 0 {
			dpi = d
		}
	}
	// CSS pixels are 96 DPI ones.
	cx := float64(x-v.bounds.Left) * 96 / float64(dpi)
	cy := float64(y-v.bounds.Top) * 96 / float64(dpi)
	for _, r := range v.hitRects {
		if cx >= float64(r.x) && cy >= float64(r.y) && cx < float64(r.x+r.w) && cy < float64(r.y+r.h) {
			return true
		}
	}
	return false
}

// mouse sends a mouse event to the page, at x, y from its top left.
func (v *edgeView) mouse(kind, keys, data uintptr, x, y int32) {
	if runtime.GOARCH == "386" { // POINT is two arguments
		comCall(v.composition, compositionSendMouseInput, kind, keys, data, uintptr(x), uintptr(y))
		return
	}
	comCall(v.composition, compositionSendMouseInput, kind, keys, data, uintptr(uint64(uint32(x))|uint64(uint32(y))<<32))
}

func (v *edgeView) leave() {
	if v.inside {
		v.inside = false
		v.mouse(0x2a3, 0, 0, 0, 0) // COREWEBVIEW2_MOUSE_EVENT_KIND_LEAVE
	}
}

func (v *edgeView) transparent(on bool) {
	if on == v.clear {
		return
	}
	v.clear = on
	switch {
	case on && v.controller != nil && v.composition == nil:
		v.recreate() // as a visual
	case v.controller != nil:
		v.applyBackground()
		v.repaint()
	}
}

func (v *edgeView) hits(rs []rect, all bool, width int) { v.hitRects, v.all = rs, all }

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func service() {
	for v := range webview2.views {
		if !v.aborted.IsZero() && time.Since(v.aborted) > time.Second/2 {
			v.aborted = time.Time{}
			v.fail(webErrors[connectionAborted])
		}
	}
	events := webview2.events
	webview2.events = nil
	for _, e := range events {
		if !e.view.closed {
			e.view.report(e.event)
		}
	}
	refocus()
}

// refocus gives the keyboard back to Godot's window when the user clicks
// on it: the WebView2 window keeps it after it was clicked otherwise.
func refocus() {
	left, _, _ := procGetAsyncKeyState.Call(0x01) // VK_LBUTTON
	right, _, _ := procGetAsyncKeyState.Call(0x02)
	down := left&0x8000 != 0 || right&0x8000 != 0
	pressed := down && !webview2.mouse
	webview2.mouse = down
	forwarded := webview2.forwarded
	webview2.forwarded = false
	if !pressed || forwarded {
		return
	}
	parent := win.HWND(DisplayServer.WindowGetNativeHandle(DisplayServer.WindowHandle, DisplayServer.MainWindowId))
	focus, _, _ := procGetFocus.Call()
	if focus == 0 || win.HWND(focus) == parent {
		return
	}
	if root, _, _ := procGetAncestor.Call(focus, 2 /* GA_ROOT */); win.HWND(root) != parent {
		return
	}
	var pt struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	var under uintptr
	if runtime.GOARCH == "386" {
		under, _, _ = procWindowFromPoint.Call(uintptr(pt.X), uintptr(pt.Y))
	} else {
		under, _, _ = procWindowFromPoint.Call(uintptr(uint64(uint32(pt.X)) | uint64(uint32(pt.Y))<<32))
	}
	if win.HWND(under) == parent {
		procSetFocus.Call(uintptr(parent))
	}
}

func (v *edgeView) navigate(url string) {
	u, err := win.UTF16PtrFromString(url)
	if err != nil {
		return
	}
	v.isLoaded = true
	comCall(v.webview, webviewNavigate, uintptr(unsafe.Pointer(u)))
	runtime.KeepAlive(u)
}

func (v *edgeView) load(url string) {
	v.want = url
	if v.ready {
		v.navigate(url)
	}
}

func (v *edgeView) post(data string) { v.eval(postScript(data), 0) }

func (v *edgeView) eval(script string, id int) {
	if v.webview == nil {
		if id != 0 {
			v.queue(event{kind: eventError, id: id, text: "Browser: the page isn't ready yet"})
		}
		return
	}
	s, err := win.UTF16PtrFromString(script)
	if err != nil {
		if id != 0 {
			v.queue(event{kind: eventError, id: id, text: "Browser: the script has a NUL character"})
		}
		return
	}
	var done *comObject
	done = newHandler(iidScriptExecuted, func(hr, result uintptr) uintptr {
		done.forget()
		if id == 0 {
			return sOK
		}
		if uint32(hr) != sOK {
			v.queue(event{kind: eventError, id: id, text: fmt.Sprintf("Browser: the script could not run (%#x)", uint32(hr))})
			return sOK
		}
		// The result is WebView2's, not ours to free.
		json := ""
		if result != 0 {
			json = win.UTF16PtrToString((*uint16)(asPointer(result)))
		}
		v.queue(event{kind: eventResult, id: id, text: json})
		return sOK
	})
	if hr := comCall(v.webview, webviewExecuteScript, uintptr(unsafe.Pointer(s)), done.ptr()); hr != sOK {
		done.forget()
		if id != 0 {
			v.queue(event{kind: eventError, id: id, text: fmt.Sprintf("Browser: the script could not run (%#x)", hr)})
		}
	}
	runtime.KeepAlive(s)
}

func (v *edgeView) place(r rect, windowWidth int) {
	// Godot's pixels are the window's, unless the window is scaled.
	scale := 1.0
	var client win.Rect
	if ok, _, _ := procGetClientRect.Call(uintptr(v.parent), uintptr(unsafe.Pointer(&client))); ok != 0 && windowWidth > 0 && client.Right > 0 {
		scale = float64(client.Right) / float64(windowWidth)
	}
	px := func(x int) int32 { return int32(float64(x)*scale + 0.5) }
	v.bounds = win.Rect{Left: px(r.x), Top: px(r.y), Right: px(r.x + r.w), Bottom: px(r.y + r.h)}
	if v.controller != nil {
		comCall(v.controller, controllerPutBounds, rectArgs(&v.bounds)...)
	}
}

func (v *edgeView) show(visible bool) {
	v.visible = visible
	if v.controller != nil {
		comCall(v.controller, controllerPutIsVisible, boolArg(visible))
	}
}

func (v *edgeView) do(method int) {
	if v.webview != nil {
		comCall(v.webview, method)
	}
}

func (v *edgeView) back()    { v.do(webviewGoBack) }
func (v *edgeView) forward() { v.do(webviewGoForward) }
func (v *edgeView) reload()  { v.do(webviewReload) }
func (v *edgeView) stop()    { v.do(webviewStop) }

func (v *edgeView) loading() bool {
	if v.webview == nil {
		return v.want != "" && webview2.err == nil
	}
	return v.isLoaded
}

func (v *edgeView) url() string {
	if v.webview == nil {
		return v.want
	}
	var p *uint16
	comCall(v.webview, webviewGetSource, uintptr(unsafe.Pointer(&p)))
	url := comString(p)
	// It's about:blank until the first page is committed.
	if url == "about:blank" && v.isLoaded && v.want != "" {
		return v.want
	}
	return url
}

func (v *edgeView) title() string {
	if v.webview == nil {
		return ""
	}
	var p *uint16
	comCall(v.webview, webviewGetDocumentTitle, uintptr(unsafe.Pointer(&p)))
	return comString(p)
}

func (v *edgeView) close() {
	if v.closed {
		return
	}
	v.closed = true
	delete(webview2.views, v)
	v.closeRequests()
	if webview2.capture == v {
		webview2.capture = nil
		procReleaseCapture.Call()
	}
	v.release()
	for _, h := range v.handlers {
		h.forget()
	}
	v.handlers = nil
}

// release closes and lets go of the view's controller.
func (v *edgeView) release() {
	if v.controller != nil {
		comCall(v.controller, controllerClose)
	}
	if v.webview != nil {
		comRelease(v.webview)
		v.webview = nil
	}
	if v.controller != nil {
		comRelease(v.controller)
		v.controller = nil
	}
	if v.composition != nil {
		comRelease(v.composition)
		v.composition = nil
	}
	if v.visual != nil {
		comCall(webview2.root, visualRemoveVisual, uintptr(v.visual))
		comCall(webview2.dcomp, dcompCommit)
		comRelease(v.visual)
		v.visual = nil
	}
}
