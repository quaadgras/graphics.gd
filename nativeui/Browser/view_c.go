//go:build ((linux && !android) || freebsd || netbsd || openbsd || dragonfly || darwin) && cgo

package Browser

// The platforms whose view is written in C (view_gtk.c, view_apple.c),
// behind the same functions (view_c.h).

// #cgo linux LDFLAGS: -ldl
// #include <stdlib.h>
// #include "view_c.h"
import "C"

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"unsafe"

	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/ProjectSettings"
)

var (
	cTried  bool
	cErr    error
	cViews  = map[C.int]*cView{}
	cFailed []func() // evals refused, reported by the next service
)

type cView struct {
	id     C.int
	report func(event)
}

func open(report func(event), page pageSetup) (view, error) {
	if err := platformCheck(); err != nil {
		return nil, err
	}
	if useChrome() {
		if firefoxChosen {
			return openFirefox(report, page)
		}
		return openChrome(report, page)
	}
	if cErr != nil {
		return nil, cErr
	}
	script := ""
	if errScripts == nil {
		page.saves, page.prints = true, !printsItself
		script = shim(cShimSend, true, page) + "\n" + bodiesScript
	}
	allowAutoplay()
	if offscreen {
		return openOffscreen(report, script)
	}
	parent := DisplayServer.WindowGetNativeHandle(DisplayServer.WindowHandle, DisplayServer.MainWindowId)
	display := DisplayServer.WindowGetNativeHandle(DisplayServer.DisplayHandle, DisplayServer.MainWindowId)
	if parent == 0 {
		return nil, errors.New("Browser: the window has no native handle")
	}
	cshim := C.CString(script)
	defer C.free(unsafe.Pointer(cshim))
	id := C.bv_new(C.ulong(parent), C.ulong(display), cshim)
	if id < 0 {
		return nil, errors.New("Browser: the browser view could not be made")
	}
	addMedia(id)
	v := &cView{id: id, report: report}
	cViews[id] = v
	return v, nil
}

// allowAutoplay has the views made from now on do as SetAutoplay says.
func allowAutoplay() {
	on := C.int(0)
	if autoplay {
		on = 1
	}
	C.bv_autoplay(on)
}

// programName is the project's name, as a file name.
func programName() string {
	name, _ := ProjectSettings.GetSetting("application/config/name", "").(string)
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < ' ' {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		name = "godot"
	}
	return name
}

func cInit() error {
	folder := dataFolder()
	if folder != "" {
		folder = filepath.Join(folder, "webkit")
	}
	if offscreen {
		startCompositor()
	}
	return cStart(programName(), folder)
}

// cStart loads the platform's browser, whose data is in folder, or else
// where it keeps that of a program called name.
func cStart(name, folder string) error {
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	cfolder := C.CString(folder)
	defer C.free(unsafe.Pointer(cfolder))
	var buf [512]C.char
	off := C.int(0)
	if offscreen {
		off = 1
	}
	if C.bv_init(&buf[0], C.int(len(buf)), cname, cfolder, off) != 0 {
		return errors.New(C.GoString(&buf[0]))
	}
	return nil
}

func service() {
	failed := cFailed
	cFailed = nil
	for _, f := range failed {
		f()
	}
	chromeService()
	firefoxService()
	if len(cViews) == 0 {
		if chromeActive() || firefoxActive() {
			tickCompositor()
		}
		return
	}
	C.bv_pump()
	tickCompositor()
	var (
		view, kind, id, n C.int
		text              *C.char
	)
	for C.bv_event(&view, &kind, &id, &text, &n) != 0 {
		e := event{id: int(id)}
		if text != nil {
			e.text = C.GoStringN(text, n)
		}
		switch kind {
		case C.BV_FINISHED:
			e.kind = eventLoaded
		case C.BV_FAILED:
			e.kind = eventFailed
		case C.BV_MESSAGE:
			e.kind = eventMessage
		case C.BV_RESULT:
			e.kind = eventResult
		case C.BV_ERROR:
			e.kind = eventError
		case C.BV_REQUEST:
			e.kind = eventRequest
		case C.BV_OPEN:
			e.kind = eventOpen
		case C.BV_ASK:
			e.kind = eventAsk
		case C.BV_FILES:
			e.kind = eventFiles
		case C.BV_PRINTED:
			e.kind = eventPrinted
		}
		if e.kind == eventResult || e.kind == eventError {
			// Results are the eval's, whichever view it was.
			for _, v := range cViews {
				v.report(e)
			}
			continue
		}
		if v, ok := cViews[view]; ok {
			v.report(e)
		}
	}
	C.bv_focus()
}

func (v *cView) load(url string) {
	curl := C.CString(url)
	defer C.free(unsafe.Pointer(curl))
	C.bv_load(v.id, curl)
}

func (v *cView) place(r rect, windowWidth int) {
	C.bv_place(v.id, C.int(r.x), C.int(r.y), C.int(r.w), C.int(r.h), C.int(windowWidth))
}

func (v *cView) show(visible bool) {
	on := C.int(0)
	if visible {
		on = 1
	}
	C.bv_show(v.id, on)
}

func (v *cView) back()         { C.bv_back(v.id) }
func (v *cView) forward()      { C.bv_forward(v.id) }
func (v *cView) reload()       { C.bv_reload(v.id) }
func (v *cView) stop()         { C.bv_stop(v.id) }
func (v *cView) loading() bool { return C.bv_loading(v.id) != 0 }

func (v *cView) url() string {
	var buf [8192]C.char
	C.bv_uri(v.id, &buf[0], C.int(len(buf)))
	return C.GoString(&buf[0])
}

func (v *cView) title() string {
	var buf [1024]C.char
	C.bv_title(v.id, &buf[0], C.int(len(buf)))
	return C.GoString(&buf[0])
}

func (v *cView) post(data string) {
	if errScripts == nil {
		v.eval(postScript(data), 0)
	}
}

func (v *cView) eval(script string, id int) {
	if errScripts != nil {
		if id != 0 {
			cFailed = append(cFailed, func() { v.report(event{kind: eventError, id: id, text: errScripts.Error()}) })
		}
		return
	}
	cscript := C.CString(script)
	defer C.free(unsafe.Pointer(cscript))
	C.bv_eval(v.id, cscript, C.int(id))
}

func (v *cView) transparent(on bool) {
	c := C.int(0)
	if on {
		c = 1
	}
	C.bv_transparent(v.id, c)
}

func (v *cView) hits(rs []rect, all bool, width int) {
	if all {
		C.bv_hits(v.id, nil, -1, C.int(width))
		return
	}
	if len(rs) == 0 {
		C.bv_hits(v.id, nil, 0, C.int(width))
		return
	}
	xywh := make([]C.int, 0, 4*len(rs))
	for _, r := range rs {
		xywh = append(xywh, C.int(r.x), C.int(r.y), C.int(r.w), C.int(r.h))
	}
	C.bv_hits(v.id, &xywh[0], C.int(len(rs)), C.int(width))
}

func (v *cView) close() {
	C.bv_close(v.id)
	delete(cViews, v.id)
}

// cShimSend is how pages send to Go: WebKit's script message handler,
// which both backends register as "gd".
const cShimSend = `function(s){window.webkit.messageHandlers.gd.postMessage(s)}`

func (v *cView) request(id int) (pageRequest, bool) {
	var (
		method, url, header *C.char
		body                unsafe.Pointer
		n                   C.long
	)
	if C.bv_request(C.int(id), &method, &url, &header) == 0 {
		return pageRequest{}, false
	}
	defer C.bv_free(unsafe.Pointer(method))
	defer C.bv_free(unsafe.Pointer(url))
	defer C.bv_free(unsafe.Pointer(header))
	pr := pageRequest{method: C.GoString(method), url: C.GoString(url), header: parseHeader(C.GoString(header))}
	if pr.method != "GET" && pr.method != "HEAD" {
		if !bodiesCrash || plainBody(pr.header, strings.HasPrefix(v.url(), serveURL)) {
			C.bv_body(C.int(id), &body, &n)
			defer C.bv_free(body)
		}
		if body != nil && n > 0 {
			pr.body = C.GoBytes(body, C.int(n))
		}
		pr.lost = lostBody(pr)
	}
	return pr, true
}

func (v *cView) respond(id int, status int, header http.Header, body []byte) {
	if needsMedia() {
		body = allowMedia(header, body)
	}
	cheader := C.CString(headerText(header))
	defer C.free(unsafe.Pointer(cheader))
	var p unsafe.Pointer
	if len(body) > 0 {
		p = C.CBytes(body)
		defer C.free(p)
	}
	C.bv_respond(C.int(id), C.int(status), cheader, p, C.long(len(body)))
}

func (v *cView) allow(id int, yes bool) {
	on := C.int(0)
	if yes {
		on = 1
	}
	C.bv_allow(C.int(id), on)
}

func (v *cView) files(id int, paths []string) {
	if len(paths) == 0 {
		C.bv_files(C.int(id), nil)
		return
	}
	text := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(text))
	C.bv_files(C.int(id), text)
}

func (v *cView) saves() {}
func (v *cView) print() { C.bv_print(v.id) }
