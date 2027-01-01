//go:build ((linux && !android) || freebsd || netbsd || openbsd || dragonfly) && cgo

package Browser

// #include <stdlib.h>
// #include "view_c.h"
import "C"

import (
	"errors"
	"unsafe"

	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/Input"
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/classdb/InputEventKey"
	"graphics.gd/classdb/InputEventMouse"
	"graphics.gd/classdb/InputEventMouseButton"
	"graphics.gd/classdb/InputEventMouseMotion"
	"graphics.gd/classdb/InputEventPanGesture"
	"graphics.gd/classdb/InputEventWithModifiers"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Vector2"
)

// GTK's event loop runs from service, once a frame.
const pumpedByFrames = true

// offscreen is true where Godot runs on Wayland: a GTK window can only be
// put inside Godot's when both are X11 windows, so the page is drawn
// offscreen instead, into a texture.
var offscreen bool

func platformCheck() error {
	switch name := DisplayServer.GetName(); name {
	case "X11":
	case "Wayland":
		offscreen = true
	default:
		return errors.New("Browser: WebKitGTK needs Godot to run on X11 or Wayland, not " + name)
	}
	return nil
}

// drawnPlatform reports whether pages are drawn by Godot here, before any is
// opened.
func drawnPlatform() bool {
	if DisplayServer.GetName() == "Wayland" {
		return true
	}
	return platformCheck() == nil && useChrome()
}

// gtkDrawn is an offscreen view.
type gtkDrawn struct {
	*cView
	hitRects []rect // where a transparent page takes input, in CSS pixels
	hitAll   bool
	scale    float64 // the zoom: view pixels to a CSS pixel
	hover    bool
	compView // its window, on the compositor
}

func (v *gtkDrawn) place(r rect, windowWidth int) {
	v.cView.place(r, windowWidth)
	v.configure(r.w, r.h)
}

func (v *gtkDrawn) show(visible bool) {
	v.shown(visible)
	v.cView.show(visible)
}

func openOffscreen(report func(event), script string) (view, error) {
	cshim := C.CString(script)
	defer C.free(unsafe.Pointer(cshim))
	id := C.bv_new_offscreen(cshim)
	if id < 0 {
		return nil, errors.New("Browser: the browser view could not be made")
	}
	addMedia(id)
	v := &cView{id: id, report: report}
	cViews[id] = v
	return &gtkDrawn{cView: v, hitAll: true, scale: 1, compView: compView{cid: int(id)}}, nil
}

func (v *gtkDrawn) zoom(z float64) {
	if z <= 0 || z == v.scale {
		return
	}
	v.scale = z
	C.bv_zoom(v.id, C.double(z))
}

func (v *gtkDrawn) frame(pix []byte) (w, h int, out []byte, ok bool) {
	var cw, ch C.int
	if C.bv_frame(v.id, &cw, &ch) == 0 {
		return 0, 0, pix, false
	}
	w, h = int(cw), int(ch)
	if n := w * h * 4; cap(pix) < n {
		pix = make([]byte, n)
	} else {
		pix = pix[:n]
	}
	C.bv_frame_copy(v.id, unsafe.Pointer(&pix[0]))
	return w, h, pix, true
}

func (v *gtkDrawn) hits(rs []rect, all bool, width int) {
	v.hitRects, v.hitAll = rs, all
}

func (v *gtkDrawn) takes(x, y float64) bool {
	if v.hitAll {
		return true
	}
	x, y = x/v.scale, y/v.scale
	for _, r := range v.hitRects {
		if x >= float64(r.x) && y >= float64(r.y) && x < float64(r.x+r.w) && y < float64(r.y+r.h) {
			return true
		}
	}
	return false
}

// GDK's event types, buttons and modifier masks.
const (
	gdkMotion      = 3
	gdkPress       = 4
	gdkDoublePress = 5
	gdkRelease     = 7
	gdkKeyPress    = 8
	gdkKeyRelease  = 9
	gdkEnter       = 10
	gdkLeave       = 11
	gdkFocus       = 12
	gdkScroll      = 31

	gdkShiftMask   = 1 << 0
	gdkControlMask = 1 << 2
	gdkAltMask     = 1 << 3
	gdkButton1Mask = 1 << 8
	gdkButton2Mask = 1 << 9
	gdkButton3Mask = 1 << 10
	gdkSuperMask   = 1 << 26
	gdkMetaMask    = 1 << 28
)

func (v *gtkDrawn) send(kind int, x, y float64, button int, state uint, keyval uint, dx, dy float64) {
	C.bv_input(v.id, C.int(kind), C.double(x), C.double(y), C.int(button), C.uint(state), C.uint(keyval), C.double(dx), C.double(dy))
}

func (v *gtkDrawn) focus(in bool) {
	if v.composited() {
		v.wlFocus(in)
		return
	}
	b := 0
	if in {
		b = 1
	}
	v.send(gdkFocus, 0, 0, b, 0, 0, 0, 0)
}

func (v *gtkDrawn) leave() {
	if v.composited() {
		v.wlLeave()
		return
	}
	if v.hover {
		v.hover = false
		v.send(gdkLeave, -1, -1, 0, 0, 0, 0, 0)
	}
}

func modifiers(event InputEvent.Instance) (state uint) {
	m, ok := Object.As[InputEventWithModifiers.Instance](event)
	if !ok {
		return 0
	}
	if m.ShiftPressed() {
		state |= gdkShiftMask
	}
	if m.CtrlPressed() {
		state |= gdkControlMask
	}
	if m.AltPressed() {
		state |= gdkAltMask
	}
	if m.MetaPressed() {
		state |= gdkSuperMask | gdkMetaMask
	}
	if mouse, ok := Object.As[InputEventMouse.Instance](event); ok {
		mask := mouse.ButtonMask()
		if mask&Input.MouseButtonMaskLeft != 0 {
			state |= gdkButton1Mask
		}
		if mask&Input.MouseButtonMaskMiddle != 0 {
			state |= gdkButton2Mask
		}
		if mask&Input.MouseButtonMaskRight != 0 {
			state |= gdkButton3Mask
		}
	}
	return state
}

func (v *gtkDrawn) input(event InputEvent.Instance, scale Vector2.XY) bool {
	if v.composited() {
		return v.wlInput(event, scale)
	}
	state := modifiers(event)
	if mouse, ok := Object.As[InputEventMouse.Instance](event); ok {
		p := mouse.Position()
		x, y := float64(p.X*scale.X), float64(p.Y*scale.Y)
		if !v.hover {
			v.hover = true
			v.send(gdkEnter, x, y, 0, state, 0, 0, 0)
		}
		if _, ok := Object.As[InputEventMouseMotion.Instance](event); ok {
			v.send(gdkMotion, x, y, 0, state, 0, 0, 0)
			return true
		}
		mb, ok := Object.As[InputEventMouseButton.Instance](event)
		if !ok {
			return false
		}
		factor := float64(mb.Factor())
		if factor == 0 {
			factor = 1
		}
		switch mb.ButtonIndex() {
		case Input.MouseButtonWheelUp:
			if mb.AsInputEvent().IsPressed() {
				v.send(gdkScroll, x, y, 0, state, 0, 0, -factor)
			}
			return true
		case Input.MouseButtonWheelDown:
			if mb.AsInputEvent().IsPressed() {
				v.send(gdkScroll, x, y, 0, state, 0, 0, factor)
			}
			return true
		case Input.MouseButtonWheelLeft:
			if mb.AsInputEvent().IsPressed() {
				v.send(gdkScroll, x, y, 0, state, 0, -factor, 0)
			}
			return true
		case Input.MouseButtonWheelRight:
			if mb.AsInputEvent().IsPressed() {
				v.send(gdkScroll, x, y, 0, state, 0, factor, 0)
			}
			return true
		}
		var button int
		switch mb.ButtonIndex() {
		case Input.MouseButtonLeft:
			button = 1
		case Input.MouseButtonMiddle:
			button = 2
		case Input.MouseButtonRight:
			button = 3
		case Input.MouseButtonXbutton1:
			button = 8
		case Input.MouseButtonXbutton2:
			button = 9
		default:
			return false
		}
		if mb.AsInputEvent().IsPressed() {
			v.send(gdkPress, x, y, button, state, 0, 0, 0)
			if mb.DoubleClick() { // as X follows a second press with one
				v.send(gdkDoublePress, x, y, button, state, 0, 0, 0)
			}
		} else {
			v.send(gdkRelease, x, y, button, state, 0, 0, 0)
		}
		return true
	}
	if pan, ok := Object.As[InputEventPanGesture.Instance](event); ok {
		d := pan.Delta()
		v.send(gdkScroll, 0, 0, 0, state, 0, float64(d.X), float64(d.Y))
		return true
	}
	if key, ok := Object.As[InputEventKey.Instance](event); ok {
		keyval := keyvalOf(key)
		if keyval == 0 {
			return false
		}
		kind := gdkKeyRelease
		if key.AsInputEvent().IsPressed() {
			kind = gdkKeyPress
		}
		v.send(kind, 0, 0, 0, state, keyval, 0, 0)
		return true
	}
	return false
}

// keyvals are GDK's for Godot's keys that aren't characters.
var keyvals = map[Input.Key]uint{
	Input.KeyEscape: 0xff1b, Input.KeyTab: 0xff09, Input.KeyBacktab: 0xfe20,
	Input.KeyBackspace: 0xff08, Input.KeyEnter: 0xff0d, Input.KeyKpEnter: 0xff8d,
	Input.KeyInsert: 0xff63, Input.KeyDelete: 0xffff, Input.KeyPause: 0xff13,
	Input.KeyPrint: 0xff61, Input.KeyHome: 0xff50, Input.KeyEnd: 0xff57,
	Input.KeyLeft: 0xff51, Input.KeyUp: 0xff52, Input.KeyRight: 0xff53, Input.KeyDown: 0xff54,
	Input.KeyPageup: 0xff55, Input.KeyPagedown: 0xff56,
	Input.KeyShift: 0xffe1, Input.KeyCtrl: 0xffe3, Input.KeyMeta: 0xffeb, Input.KeyAlt: 0xffe9,
	Input.KeyCapslock: 0xffe5, Input.KeyNumlock: 0xff7f, Input.KeyScrolllock: 0xff14,
	Input.KeyMenu: 0xff67,
}

// keyvalOf is GDK's keyval for a key event of Godot's, or 0.
func keyvalOf(key InputEventKey.Instance) uint {
	code := key.Keycode()
	if kv, ok := keyvals[code]; ok {
		return kv
	}
	if code >= Input.KeyF1 && code <= Input.KeyF1+23 {
		return 0xffbe + uint(code-Input.KeyF1)
	}
	r := rune(key.Unicode())
	if r == 0 && code > 0 && code < Input.KeySpecial {
		r = rune(code) // a character with Ctrl held, say: Godot's are upper case
		if r >= 'A' && r <= 'Z' && !key.AsInputEventWithModifiers().ShiftPressed() {
			r += 'a' - 'A'
		}
	}
	if r == 0 {
		return 0
	}
	// GDK's keyvals are Latin-1 as they are, and other characters plus
	// 0x01000000.
	if r >= 0x20 && r <= 0x7e || r >= 0xa0 && r <= 0xff {
		return uint(r)
	}
	return 0x01000000 | uint(r)
}

// cursorShapes are Godot's for view_gtk.c's cursors, by index.
var cursorShapes = []Control.CursorShape{
	Control.CursorArrow, Control.CursorIbeam, Control.CursorPointingHand, Control.CursorCross,
	Control.CursorWait, Control.CursorBusy, Control.CursorDrag, Control.CursorCanDrop,
	Control.CursorForbidden, Control.CursorVsize, Control.CursorHsize, Control.CursorBdiagsize,
	Control.CursorFdiagsize, Control.CursorMove, Control.CursorVsplit, Control.CursorHsplit,
	Control.CursorHelp, Control.CursorForbidden, Control.CursorMove, Control.CursorVsize,
	Control.CursorVsize, Control.CursorHsize, Control.CursorHsize, Control.CursorBdiagsize,
	Control.CursorBdiagsize, Control.CursorFdiagsize, Control.CursorFdiagsize, Control.CursorIbeam,
	Control.CursorCanDrop, Control.CursorCanDrop, Control.CursorCross,
}

func (v *gtkDrawn) cursor() Control.CursorShape {
	i := int(C.bv_cursor(v.id))
	if i < 0 || i >= len(cursorShapes) {
		return Control.CursorArrow
	}
	return cursorShapes[i]
}

func (v *gtkDrawn) close() {
	v.closeLayers()
	v.cView.close()
}

func (v *gtkDrawn) menu() (items []menuItem, at rect, state int) {
	var n, x, y, w, h C.int
	state = int(C.bv_menu(v.id, &n, &x, &y, &w, &h))
	if state != 1 {
		return nil, rect{}, state
	}
	var buf [1024]C.char
	for i := 0; i < int(n); i++ {
		flags := C.bv_menu_item(v.id, C.int(i), &buf[0], C.int(len(buf)))
		items = append(items, menuItem{
			label:    C.GoString(&buf[0]),
			enabled:  flags&1 != 0,
			selected: flags&2 != 0,
			group:    flags&4 != 0,
		})
	}
	return items, rect{int(x), int(y), int(w), int(h)}, 1
}

func (v *gtkDrawn) choose(i int) { C.bv_menu_choose(v.id, C.int(i)) }

// needsMedia reports whether the user's WebKitGTK is too old to play media
// from Serve without mediaScript.
func needsMedia() bool { return !playsServed(webkitVersion()) }

// webkitVersion is the version of the WebKitGTK that runs: the user's own,
// whatever the program was made with.
func webkitVersion() (major, minor, micro int) {
	var cminor, cmicro C.int
	cmajor := C.bv_version(&cminor, &cmicro)
	return int(cmajor), int(cminor), int(cmicro)
}

// addMedia has the pages of a view just made play media from Serve, if they
// can't by themselves.
func addMedia(id C.int) {
	if !needsMedia() {
		return
	}
	script, fetcher, world := C.CString(mediaScript), C.CString(mediaFetchScript), C.CString("gd-media")
	defer C.free(unsafe.Pointer(script))
	defer C.free(unsafe.Pointer(fetcher))
	defer C.free(unsafe.Pointer(world))
	C.bv_script(id, fetcher, world)
	C.bv_script(id, script, nil)
}

// bodiesCrash is whether asking for a body with a Blob in it ends the
// program (plainBody).
const bodiesCrash = true

// printsItself is whether window.print does something: by on_print.
const printsItself = true
