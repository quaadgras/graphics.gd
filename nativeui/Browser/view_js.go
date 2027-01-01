//go:build js

package Browser

import (
	"fmt"
	"strconv"
	"syscall/js"
)

// An iframe above Godot's canvas. Sites that forbid being framed (with
// X-Frame-Options or a frame-ancestors policy) show the browser's error
// page instead, and the URL, title and history of a page from another
// origin can't be read or used: URL is then the address it was asked
// for, Title is empty and Back and Forward do nothing.

const pumpedByFrames = false

var (
	webEvents []func()
	webViews  = map[*iframeView]bool{}
	onmessage js.Func // the window's message listener
)

// A page of this origin gets gd from the frame's service once it's
// loaded, made in this window, so that it calls Go directly. One of
// another origin has none: it talks to this window with
// window.parent.postMessage and message events.

type iframeView struct {
	report    func(event)
	installer js.Value // installs the shim in a window, from this realm
	frame     js.Value
	onload    js.Func
	send      js.Func // gd's, for pages of this origin
	want      string
	busy      bool
	visible   bool

	// A transparent page lets the pointer through to the canvas, with
	// pointer-events: none on the iframe, where it isn't over the page's
	// elements (hitRects, in CSS pixels, or all of it). pointer follows the
	// pointer, over this window and over a page of this origin.
	clear    bool
	all      bool
	hitRects []rect
	pointer  js.Func
	through  bool
}

func open(report func(event), page pageSetup) (view, error) {
	document := js.Global().Get("document")
	if !document.Truthy() || !document.Get("body").Truthy() {
		return nil, errUnavailable
	}
	v := &iframeView{report: report, all: true}
	// Made in this realm, so that the page's gd calls Go directly.
	v.installer = js.Global().Get("Function").New("window", "send", shim("send", false, page))
	v.frame = document.Call("createElement", "iframe")
	if autoplay {
		v.frame.Set("allow", "autoplay")
	}
	style := v.frame.Get("style")
	style.Set("position", "fixed")
	style.Set("border", "0")
	style.Set("margin", "0")
	style.Set("padding", "0")
	style.Set("display", "none")
	style.Set("zIndex", "10")
	style.Set("background", "white")
	style.Set("left", "0px")
	style.Set("top", "0px")
	style.Set("width", "100px")
	style.Set("height", "100px")
	// Delivered by the next frame's service, as Godot isn't calling Go
	// when the browser fires the event.
	v.onload = js.FuncOf(func(this js.Value, args []js.Value) any {
		if v.want != "" {
			webEvents = append(webEvents, func() {
				v.busy = false
				v.report(event{})
			})
		}
		return nil
	})
	v.frame.Call("addEventListener", "load", v.onload)
	v.send = js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) > 0 {
			text := args[0].String()
			webEvents = append(webEvents, func() { v.report(event{kind: eventMessage, text: text}) })
		}
		return nil
	})
	v.pointer = js.FuncOf(func(this js.Value, args []js.Value) any {
		v.follow(args[0], this)
		return nil
	})
	js.Global().Call("addEventListener", "pointermove", v.pointer, true)
	js.Global().Call("addEventListener", "pointerdown", v.pointer, true)
	document.Get("body").Call("appendChild", v.frame)
	if len(webViews) == 0 {
		onmessage = js.FuncOf(func(this js.Value, args []js.Value) any {
			e := args[0]
			data := e.Get("data")
			if data.Type() != js.TypeString {
				return nil
			}
			source := e.Get("source")
			for v := range webViews {
				if source.Equal(v.frame.Get("contentWindow")) {
					text := data.String()
					webEvents = append(webEvents, func() { v.report(event{kind: eventMessage, text: text}) })
				}
			}
			return nil
		})
		js.Global().Call("addEventListener", "message", onmessage)
	}
	webViews[v] = true
	return v, nil
}

func service() {
	for v := range webViews {
		v.install()
	}
	events := webEvents
	webEvents = nil
	for _, e := range events {
		e()
	}
}

// install adds gd to the page, when it's of this origin and doesn't have
// it yet: the iframe's contentDocument is null for another origin's.
func (v *iframeView) install() {
	if !v.frame.Get("contentDocument").Truthy() {
		return
	}
	window := v.frame.Get("contentWindow")
	if gd := window.Get("gd"); gd.Truthy() && gd.Get("_receive").Truthy() {
		return
	}
	try(func() js.Value { v.installer.Invoke(window, v.send); return js.Null() })
	// The page's window is new with each page, and so are its listeners.
	try(func() js.Value {
		window.Call("addEventListener", "pointermove", v.pointer, true)
		window.Call("addEventListener", "pointerdown", v.pointer, true)
		return js.Null()
	})
}

// follow lets the pointer through the iframe, or not, for where e (a
// pointer event over this window, or over the page's, as this says) is.
// A button held down keeps it as it is, for drags.
func (v *iframeView) follow(e, this js.Value) {
	if !v.clear || !v.visible || e.Get("buttons").Int() != 0 {
		return
	}
	if v.all {
		v.passThrough(false)
		return
	}
	x, y := e.Get("clientX").Float(), e.Get("clientY").Float()
	if this.Equal(js.Global()) {
		box := v.frame.Call("getBoundingClientRect")
		x -= box.Get("left").Float()
		y -= box.Get("top").Float()
	}
	in := false
	for _, r := range v.hitRects {
		if x >= float64(r.x) && y >= float64(r.y) && x < float64(r.x+r.w) && y < float64(r.y+r.h) {
			in = true
			break
		}
	}
	v.passThrough(!in)
}

func (v *iframeView) passThrough(on bool) {
	if on == v.through {
		return
	}
	v.through = on
	value := "auto"
	if on {
		value = "none"
	}
	v.frame.Get("style").Set("pointerEvents", value)
}

func (v *iframeView) transparent(on bool) {
	v.clear = on
	background := "white"
	if on {
		background = "transparent"
	}
	v.frame.Get("style").Set("background", background)
	// Browsers only show what's under a frame whose color scheme is the
	// same as its parent's.
	v.frame.Get("style").Set("colorScheme", "normal")
	if !on {
		v.passThrough(false)
	}
}

func (v *iframeView) hits(rs []rect, all bool, width int) { v.hitRects, v.all = rs, all }

// post gives data to gd in a page of this origin, else posts it to the
// page's window.
func (v *iframeView) post(data string) {
	window := v.frame.Get("contentWindow")
	if !window.Truthy() {
		return
	}
	if v.frame.Get("contentDocument").Truthy() {
		v.install()
		if gd := window.Get("gd"); gd.Truthy() && gd.Get("_receive").Truthy() {
			try(func() js.Value { gd.Call("_receive", data); return js.Null() })
			return
		}
	}
	try(func() js.Value { window.Call("postMessage", data, "*"); return js.Null() })
}

func (v *iframeView) eval(script string, id int) {
	queue := func(e event) {
		if id != 0 {
			e.id = id
			webEvents = append(webEvents, func() { v.report(e) })
		}
	}
	if !v.frame.Get("contentDocument").Truthy() {
		queue(event{kind: eventError, text: "Browser: scripts can't run in a page of another origin"})
		return
	}
	var (
		value js.Value
		err   error
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				if e, ok := r.(js.Error); ok {
					err = e
				} else {
					err = fmt.Errorf("%v", r)
				}
			}
		}()
		value = v.frame.Get("contentWindow").Call("eval", script)
		value = js.Global().Get("JSON").Call("stringify", value)
	}()
	switch {
	case err != nil:
		queue(event{kind: eventError, text: err.Error()})
	case value.Type() == js.TypeString:
		queue(event{kind: eventResult, text: value.String()})
	default:
		queue(event{kind: eventResult, text: "null"})
	}
}

// get reads a property of the page, which throws for another origin's: a
// JavaScript exception only becomes a (recoverable) Go panic in a Call.
func get(v js.Value, names ...string) js.Value {
	reflect := js.Global().Get("Reflect")
	for _, name := range names {
		v = reflect.Call("get", v, name)
	}
	return v
}

// try reads a property of the page, which fails for another origin's.
func try(read func() js.Value) (v js.Value, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	v = read()
	return v, v.Truthy()
}

func (v *iframeView) load(url string) {
	v.want, v.busy = url, true
	if !isServed(url) {
		v.frame.Set("src", url)
		return
	}
	startServing(func() {
		if v.want != url || !webViews[v] {
			return // another load replaced it, or the view is closed
		}
		if web.err != nil {
			v.busy = false
			v.report(event{kind: eventFailed, text: web.err.Error()})
			return
		}
		v.frame.Set("src", url)
	})
}

func (v *iframeView) place(r rect, windowWidth int) {
	document := js.Global().Get("document")
	canvas := document.Call("querySelector", "#canvas")
	if !canvas.Truthy() {
		canvas = document.Call("querySelector", "canvas")
	}
	left, top, scale := 0.0, 0.0, 1.0
	if canvas.Truthy() && windowWidth > 0 {
		// Godot's pixels are the canvas's, in device pixels.
		box := canvas.Call("getBoundingClientRect")
		left, top = box.Get("left").Float(), box.Get("top").Float()
		scale = box.Get("width").Float() / float64(windowWidth)
	}
	px := func(x float64) string { return strconv.FormatFloat(x, 'f', 2, 64) + "px" }
	style := v.frame.Get("style")
	style.Set("left", px(left+float64(r.x)*scale))
	style.Set("top", px(top+float64(r.y)*scale))
	style.Set("width", px(float64(r.w)*scale))
	style.Set("height", px(float64(r.h)*scale))
}

func (v *iframeView) show(visible bool) {
	v.visible = visible
	display := "none"
	if visible {
		display = "block"
	}
	v.frame.Get("style").Set("display", display)
}

func (v *iframeView) history(method string) {
	if h, ok := try(func() js.Value { return get(v.frame, "contentWindow", "history") }); ok {
		try(func() js.Value { h.Call(method); return js.Null() })
	}
}

func (v *iframeView) back()    { v.history("back") }
func (v *iframeView) forward() { v.history("forward") }

func (v *iframeView) reload() {
	if l, ok := try(func() js.Value { return get(v.frame, "contentWindow", "location") }); ok {
		if _, ok := try(func() js.Value { l.Call("reload"); return js.ValueOf(true) }); ok {
			v.busy = true
			return
		}
	}
	if v.want != "" {
		v.load(v.want)
	}
}

func (v *iframeView) stop() {
	try(func() js.Value { get(v.frame, "contentWindow").Call("stop"); return js.Null() })
	v.busy = false
}

func (v *iframeView) url() string {
	if href, ok := try(func() js.Value { return get(v.frame, "contentWindow", "location", "href") }); ok {
		if s := href.String(); s != "about:blank" {
			return s
		}
	}
	return v.want
}

func (v *iframeView) title() string {
	if t, ok := try(func() js.Value { return get(v.frame, "contentDocument", "title") }); ok {
		return t.String()
	}
	return ""
}

func (v *iframeView) loading() bool { return v.busy }

func (v *iframeView) close() {
	v.frame.Call("removeEventListener", "load", v.onload)
	v.frame.Call("remove")
	js.Global().Call("removeEventListener", "pointermove", v.pointer, true)
	js.Global().Call("removeEventListener", "pointerdown", v.pointer, true)
	v.onload.Release()
	v.send.Release()
	v.pointer.Release()
	delete(webViews, v)
	if len(webViews) == 0 {
		js.Global().Call("removeEventListener", "message", onmessage)
		onmessage.Release()
	}
}
