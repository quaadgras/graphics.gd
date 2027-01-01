//go:build linux && !android && cgo

package Browser

// #include <stdlib.h>
// #include "gpu_c.h"
// #include "view_c.h"
import "C"

import (
	"encoding/binary"
	"math"
	"os"
	"strconv"
	"unsafe"

	"golang.org/x/sys/unix"

	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/Image"
	"graphics.gd/classdb/ImageTexture"
	"graphics.gd/classdb/Input"
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/classdb/InputEventKey"
	"graphics.gd/classdb/InputEventMouse"
	"graphics.gd/classdb/InputEventMouseButton"
	"graphics.gd/classdb/InputEventMouseMotion"
	"graphics.gd/classdb/InputEventPanGesture"
	"graphics.gd/classdb/InputEventWithModifiers"
	"graphics.gd/classdb/RDTextureView"
	"graphics.gd/classdb/Rendering"
	"graphics.gd/classdb/RenderingDevice"
	"graphics.gd/classdb/RenderingServer"
	"graphics.gd/classdb/Texture2D"
	"graphics.gd/classdb/Texture2DRD"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/RID"
	"graphics.gd/variant/Vector2"
)

// compositor is the Browser's Wayland compositor, where Godot runs on
// Wayland: GTK shows the views' windows on it, and Godot draws their
// surfaces. gpuOn is whether WebKit draws them with the GPU, and Vulkan
// copies them (gpu_gtk.c), which needs Godot to draw with Vulkan; gpuWhy
// says why not, if not.
var (
	compositor *wlServer
	gpuOn      bool
	gpuWhy     string
)

// startCompositor starts the compositor, before cInit opens GTK's display.
func startCompositor() {
	s, err := newWlServer("gd-browser-" + strconv.Itoa(os.Getpid()))
	if err != nil {
		gpuWhy = "Browser: no compositor: " + err.Error()
		return
	}
	if d, why := gpuDmabufs(); d != nil {
		s.comp.offerDmabufs(d)
		gpuOn = true
	} else {
		gpuWhy = why
	}
	runCompositor(s)
}

// runCompositor has GTK's windows be on s.
func runCompositor(s *wlServer) {
	compositor = s
	go s.serve()
	csocket := C.CString(s.path)
	defer C.free(unsafe.Pointer(csocket))
	gpu := C.int(0)
	if gpuOn {
		gpu = 1
	}
	C.bv_wayland(csocket, gpu)
}

// gpuDmabufs readies the GPU route, if Godot draws with Vulkan: the
// dmabufs that clients may draw to.
func gpuDmabufs() (*wlDmabufs, string) {
	if driver := RenderingServer.GetCurrentRenderingDriverName(); driver != "vulkan" {
		return nil, "Browser: Godot draws with " + driver + ", not Vulkan"
	}
	rd := RenderingServer.GetRenderingDevice()
	if rd == RenderingDevice.Nil {
		return nil, "Browser: Godot has no RenderingDevice"
	}
	instance := rd.GetDriverResource(Rendering.DriverResourceTopmostObject, 0, 0)
	physical := rd.GetDriverResource(Rendering.DriverResourcePhysicalDevice, 0, 0)
	device := rd.GetDriverResource(Rendering.DriverResourceLogicalDevice, 0, 0)
	if instance == 0 || physical == 0 || device == 0 {
		return nil, "Browser: Godot's Vulkan device is unknown"
	}
	var (
		buf   [512]C.char
		dev   C.uint64_t
		table C.int
		size  C.uint32_t
	)
	if C.bv_gpu_init(&buf[0], C.int(len(buf)), C.uint64_t(instance), C.uint64_t(physical), C.uint64_t(device), &dev, &table, &size) != 0 {
		return nil, C.GoString(&buf[0])
	}
	d := &wlDmabufs{table: int(table), tableSize: uint32(size), device: uint64(dev)}
	// The table's entries: a format, padding, and a modifier.
	data := make([]byte, size)
	if n, err := unix.Pread(int(table), data, 0); err != nil || n != len(data) {
		return nil, "Browser: could not read the dmabuf formats"
	}
	for i := 0; i+16 <= len(data); i += 16 {
		d.entries = append(d.entries, wlFormatModifier{
			format:   binary.LittleEndian.Uint32(data[i:]),
			modifier: binary.LittleEndian.Uint64(data[i+8:]),
		})
	}
	return d, ""
}

// tickCompositor lets the views draw their next frames, once a Godot
// frame, and gives Godot what a page put in the clipboard.
func tickCompositor() {
	if compositor == nil {
		return
	}
	compositor.comp.tick()
	if gpuOn {
		C.bv_gpu_tick()
	}
	if text, ok := compositor.comp.clipboard(); ok {
		DisplayServer.ClipboardSet(text)
	}
}

// gpuLayers are the layers of bv_gpu_copy's in use.
var gpuLayers [C.BV_GPU_LAYERS]bool

// wlLayers are a view's surfaces, as Godot's textures.
type wlLayers struct {
	states map[*wlSurface]*wlLayerState
	list   []wlLayer
	drawn  []drawnLayer
}

// wlLayerState is a surface's textures.
type wlLayerState struct {
	gpu      int // its layer of bv_gpu_copy's, or -1
	rids     [C.BV_GPU_RING]RID.Texture
	textures [C.BV_GPU_RING]Texture2DRD.Instance
	opaque   bool // the textures ignore the images' alpha
	w, h     int
	copying  *wlBuffer // the frame the GPU is copying
	next     *wlBuffer // the latest frame, to copy next
	nextOp   bool      // whether next is opaque

	image   Image.Instance // its frames in memory
	texture ImageTexture.Instance
	iw, ih  int32

	tex Texture2D.Instance // its latest frame
}

// compView is a view whose window is on the compositor: GTK's, or a
// browser's.
type compView struct {
	cid int      // its view's id on the compositor
	wl  wlLayers // its window's surfaces

	placedW, placedH int     // the size Go places it at, in Godot's pixels
	scale            float64 // Godot's pixels to the window's units, 1 if 0
	secret           bool    // a password is being typed, as the page says
	composing        string  // an input method's text, as last shown
	typed            string  // and what it has finished, to insert at once
	frameW, frameH   float64 // its window's, less top, in the compositor's units
	// top is the window's rows above the page (a browser's UI), which
	// Godot doesn't draw: the window is that much taller than the view.
	top int
	// winH is the window's height, as it last drew.
	winH int
	// inner is the page's height, as it last reported it, if it does:
	// top is winH less inner, once that has held for a few frames (the
	// page and its window report their sizes apart, as it resizes).
	inner, cutTo, cutFrames int
}

func (v *compView) composited() bool { return compositor != nil }

// layers takes the view's latest frames.
func (v *compView) layers() (out []drawnLayer, w, h float64, changed bool) {
	ls := &v.wl
	if ls.states == nil {
		ls.states = make(map[*wlSurface]*wlLayerState)
	}
	// Keep the textures: Go holds them where graphics.gd doesn't look.
	for _, st := range ls.states {
		for _, t := range st.textures {
			if t != Texture2DRD.Nil {
				Object.Use(t)
			}
		}
		if st.texture != ImageTexture.Nil {
			Object.Use(st.texture)
			Object.Use(st.image)
		}
	}
	list, ww, wh := compositor.comp.frame(v.cid, ls.list)
	v.winH = int(wh)
	if v.inner > 0 && v.winH > 0 {
		if top := v.winH - v.inner; top != v.cutTo {
			v.cutTo, v.cutFrames = top, 0
		} else if v.cutFrames++; v.cutFrames == 4 {
			v.cut(top)
		}
	}
	wh -= int32(v.top)
	ls.list = list
	seen := make(map[*wlSurface]bool, len(list))
	out = ls.drawn[:0]
	for _, l := range list {
		seen[l.key] = true
		st := ls.states[l.key]
		if st == nil {
			st = &wlLayerState{gpu: -1}
			ls.states[l.key] = st
			changed = true
		}
		if l.dmabuf != nil {
			if st.next != nil { // never copied: a newer frame came first
				compositor.comp.frameDone(st.next)
			}
			st.next, st.nextOp = l.dmabuf, l.opaque
		}
		if st.copied() {
			changed = true
		}
		if l.pixels != nil {
			st.upload(l)
			compositor.comp.spareFrame(l.pixels)
			changed = true
		}
		if st.tex == Texture2D.Nil {
			continue
		}
		out = append(out, drawnLayer{tex: st.tex, x: float64(l.x), y: float64(l.y - int32(v.top)), w: float64(l.w), h: float64(l.h), part: l.part})
	}
	for key, st := range ls.states {
		if !seen[key] {
			st.free()
			delete(ls.states, key)
			changed = true
		}
	}
	if len(out) != len(ls.drawn) {
		changed = true
	}
	ls.drawn = out
	v.frameW, v.frameH = float64(ww), float64(wh)
	return out, v.frameW, v.frameH, changed
}

// copied moves the layer's frames along the GPU: it takes the frame
// copied, if done, and starts copying the next. It reports whether there
// is a new frame to draw.
func (st *wlLayerState) copied() (changed bool) {
	if st.copying != nil {
		var slot C.int
		switch C.bv_gpu_done(C.int(st.gpu), &slot) {
		case 0:
			return false // still copying: the next waits
		case 1:
			if st.textures[slot] != Texture2DRD.Nil {
				st.tex = st.textures[slot].AsTexture2D()
				changed = true
			}
		}
		compositor.comp.frameDone(st.copying)
		st.copying = nil
	}
	if st.next == nil {
		return changed
	}
	if st.gpu < 0 {
		for i, used := range gpuLayers {
			if !used {
				gpuLayers[i] = true
				st.gpu = i
				break
			}
		}
		if st.gpu < 0 { // too many layers: this one isn't drawn
			compositor.comp.frameDone(st.next)
			st.next = nil
			return changed
		}
	}
	b := st.next
	result := C.bv_gpu_copy(C.int(st.gpu), C.int(b.fd), C.uint32_t(b.offset), C.uint32_t(b.stride), C.uint64_t(b.modifier), C.int(b.w), C.int(b.h), C.uint64_t(b.serial))
	if result&2 != 0 || st.nextOp != st.opaque {
		st.opaque = st.nextOp
		st.images(int(b.w), int(b.h))
	}
	switch {
	case result&4 != 0:
		st.copying, st.next = b, nil
	case result&8 != 0: // the client is still drawing it: next frame
	default:
		compositor.comp.frameDone(b)
		st.next = nil
	}
	return changed
}

// images wraps the layer's new images in textures of Godot's: views of
// them that take alpha as 1, if its frames are opaque.
func (st *wlLayerState) images(w, h int) {
	rd := RenderingServer.GetRenderingDevice()
	for i := range st.rids {
		old := st.rids[i]
		st.rids[i] = 0
		image := uint64(C.bv_gpu_image(C.int(st.gpu), C.int(i)))
		if image != 0 {
			st.rids[i] = rd.TextureCreateFromExtension(Rendering.TextureType2d, Rendering.DataFormatB8g8r8a8Unorm,
				Rendering.TextureSamples1, Rendering.TextureUsageSamplingBit|Rendering.TextureUsageCanCopyFromBit,
				int(int64(image)), w, h, 1, 1)
		}
		if st.textures[i] == Texture2DRD.Nil {
			st.textures[i] = Texture2DRD.New()
		}
		rid := st.rids[i]
		if rid != 0 && st.opaque {
			// Shared with st.rids[i], and freed with it.
			rid = rd.TextureCreateShared(RDTextureView.New().SetSwizzleA(Rendering.TextureSwizzleOne), rid)
		}
		// The texture lets the old image go before it's freed: it only
		// views it.
		st.textures[i].SetTextureRdRid(rid)
		if old != 0 {
			rd.FreeRid(RID.Any(old))
		}
	}
	st.w, st.h = w, h
}

// upload uploads a frame in memory.
func (st *wlLayerState) upload(l wlLayer) {
	if l.pw != st.iw || l.ph != st.ih || st.image == Image.Nil {
		st.iw, st.ih = l.pw, l.ph
		st.image = Image.CreateFromData(int(l.pw), int(l.ph), false, Image.FormatRgba8, l.pixels)
		st.texture = ImageTexture.CreateFromImage(st.image)
	} else {
		st.image.SetData(int(l.pw), int(l.ph), false, Image.FormatRgba8, l.pixels)
		st.texture.Update(st.image)
	}
	st.tex = st.texture.AsTexture2D()
}

func (st *wlLayerState) free() {
	// bv_gpu_close waits for the copy, before the client may draw again.
	defer func() {
		for _, b := range []*wlBuffer{st.copying, st.next} {
			if b != nil {
				compositor.comp.frameDone(b)
			}
		}
		st.copying, st.next = nil, nil
	}()
	if st.gpu >= 0 {
		rd := RenderingServer.GetRenderingDevice()
		for i := range st.rids {
			if st.textures[i] != Texture2DRD.Nil {
				st.textures[i].SetTextureRdRid(0)
			}
			if st.rids[i] != 0 {
				rd.FreeRid(RID.Any(st.rids[i]))
				st.rids[i] = 0
			}
		}
		C.bv_gpu_close(C.int(st.gpu))
		gpuLayers[st.gpu] = false
		st.gpu = -1
	}
	st.tex = Texture2D.Nil
}

// configure sizes the view's window, as Go places the view.
func (v *compView) configure(w, h int) {
	v.placedW, v.placedH = w, h
	if compositor != nil {
		z := v.pixels()
		compositor.comp.configure(v.cid, int32(math.Round(float64(w)/z)), int32(math.Round(float64(h)/z))+int32(v.top))
	}
}

// pixels is how many of Godot's pixels make one of the window's units.
func (v *compView) pixels() float64 {
	if v.scale <= 0 {
		return 1
	}
	return v.scale
}

// rescale sets pixels, and tells the browser, which draws that much finer.
func (v *compView) rescale(z float64) {
	if z <= 0 || z == v.pixels() {
		return
	}
	v.scale = z
	if compositor != nil {
		compositor.comp.setScale(z)
	}
	v.configure(v.placedW, v.placedH)
}

// typing's: an input method's text, as it's composed.

func (v *compView) editing() (caret rect, ok bool) {
	if compositor == nil {
		return rect{}, false
	}
	v.insert()
	r, ok := compositor.comp.editing(v.cid)
	if !ok || v.secret {
		return rect{}, false
	}
	z := v.pixels()
	px := func(n int32) int { return int(math.Round(float64(n) * z)) }
	return rect{px(r.x), px(r.y - int32(v.top)), px(r.w), px(r.h)}, true
}

// insert gives the page what an input method has typed.
func (v *compView) insert() {
	if v.typed == "" {
		return
	}
	if compositor.comp.insert(v.typed) {
		v.composing = "" // it took the place of what was
	}
	v.typed = ""
}

func (v *compView) compose(text string, from, to int) {
	if text == "" && v.composing == "" {
		return
	}
	v.composing = text
	compositor.comp.compose(text, int32(from), int32(to))
}

// cut sets the window's rows above the page.
func (v *compView) cut(top int) {
	if top < 0 || top == v.top {
		return
	}
	v.top = top
	v.configure(v.placedW, v.placedH)
}

// shown lets the view's window draw, or not.
func (v *compView) shown(on bool) {
	if compositor != nil {
		compositor.comp.show(v.cid, on)
	}
}

// wlFocus gives the view's window the keyboard, and Godot's clipboard.
func (v *compView) wlFocus(in bool) {
	if in {
		compositor.comp.offerClipboard(DisplayServer.ClipboardGet())
	}
	compositor.comp.keyboardFocus(v.cid, in)
}

func (v *compView) wlLeave() { compositor.comp.pointerLeave(v.cid) }

func (v *compView) closeLayers() {
	if compositor == nil {
		return
	}
	for key, st := range v.wl.states {
		st.free()
		delete(v.wl.states, key)
	}
	compositor.comp.forget(v.cid)
}

// Input, through the compositor's seat.

// wlPoint is where an event of Godot's is in the view's window.
func (v *compView) wlPoint(mouse InputEventMouse.Instance, scale Vector2.XY) (x, y float64) {
	p := mouse.Position()
	x, y = float64(p.X*scale.X), float64(p.Y*scale.Y)
	if v.placedW > 0 && v.placedH > 0 && v.frameW > 0 && v.frameH > 0 {
		x *= v.frameW / float64(v.placedW)
		y *= v.frameH / float64(v.placedH)
	}
	return x, y + float64(v.top)
}

func wlMods(event InputEvent.Instance) uint32 {
	m, ok := Object.As[InputEventWithModifiers.Instance](event)
	if !ok {
		return 0
	}
	var mods uint32
	if m.ShiftPressed() {
		mods |= wlModShift
	}
	if m.CtrlPressed() {
		mods |= wlModControl
	}
	if m.AltPressed() {
		mods |= wlModAlt
	}
	if m.MetaPressed() {
		mods |= wlModSuper
	}
	return mods
}

func (v *compView) wlInput(event InputEvent.Instance, scale Vector2.XY) bool {
	c := &compositor.comp
	id := v.cid
	if mouse, ok := Object.As[InputEventMouse.Instance](event); ok {
		x, y := v.wlPoint(mouse, scale)
		if _, ok := Object.As[InputEventMouseMotion.Instance](event); ok {
			c.pointerMotion(id, x, y)
			return true
		}
		mb, ok := Object.As[InputEventMouseButton.Instance](event)
		if !ok {
			return false
		}
		pressed := mb.AsInputEvent().IsPressed()
		steps := float64(mb.Factor())
		if steps == 0 {
			steps = 1
		}
		switch mb.ButtonIndex() {
		case Input.MouseButtonWheelUp:
			if pressed {
				c.pointerAxis(id, x, y, 0, -steps, false)
			}
			return true
		case Input.MouseButtonWheelDown:
			if pressed {
				c.pointerAxis(id, x, y, 0, steps, false)
			}
			return true
		case Input.MouseButtonWheelLeft:
			if pressed {
				c.pointerAxis(id, x, y, -steps, 0, false)
			}
			return true
		case Input.MouseButtonWheelRight:
			if pressed {
				c.pointerAxis(id, x, y, steps, 0, false)
			}
			return true
		}
		var button uint32
		switch mb.ButtonIndex() {
		case Input.MouseButtonLeft:
			button = btnLeft
		case Input.MouseButtonRight:
			button = btnRight
		case Input.MouseButtonMiddle:
			button = btnMiddle
		case Input.MouseButtonXbutton1:
			button = btnSide
		case Input.MouseButtonXbutton2:
			button = btnExtra
		default:
			return false
		}
		c.pointerButton(id, x, y, button, pressed)
		return true
	}
	if pan, ok := Object.As[InputEventPanGesture.Instance](event); ok {
		d := pan.Delta()
		p := pan.AsInputEventGesture().Position()
		x, y := float64(p.X*scale.X), float64(p.Y*scale.Y)+float64(v.top)
		c.pointerAxis(id, x, y, float64(d.X)*10, float64(d.Y)*10, true)
		return true
	}
	if key, ok := Object.As[InputEventKey.Instance](event); ok {
		code := linuxKey(key)
		pressed := key.AsInputEvent().IsPressed()
		if code != 0 {
			v.insert()
		}
		mods := wlMods(event)
		var sym uint32
		if pressed {
			sym = uint32(keyvalOf(key))
			if mods&wlModControl != 0 {
				// A paste, maybe: of what's in Godot's clipboard now.
				c.offerClipboard(DisplayServer.ClipboardGet())
			}
		}
		if code == 0 {
			if sym == 0 {
				return false
			}
			if text := key.Unicode(); text > 0 {
				if _, ok := c.editing(id); ok && !v.secret {
					v.typed += string(rune(text)) // with the rest of it, that follows
					return true
				}
			}
			// A key Godot can't place, typing a character: a key of no
			// keyboard's, pressed and let go.
			c.key(wlSpareKey, true, sym, mods)
			c.key(wlSpareKey, false, 0, mods)
			return true
		}
		c.key(code, pressed, sym, mods)
		return true
	}
	return false
}

// wlSpareKey is the Linux key code that types what Godot can't place: F24,
// which few keyboards have, and which Chromium takes (codes past 255, and
// those of no key it knows, it drops). The keymap takes it back as F24
// when F24 is pressed.
const wlSpareKey = 194

// linuxKey is Linux's code for the key of Godot's event, by where it is
// on the keyboard; or 0.
func linuxKey(key InputEventKey.Instance) uint32 {
	physical := key.PhysicalKeycode()
	right := key.Location() == Input.KeyLocationRight
	switch physical {
	case Input.KeyShift:
		if right {
			return 54
		}
		return 42
	case Input.KeyCtrl:
		if right {
			return 97
		}
		return 29
	case Input.KeyAlt:
		if right {
			return 100
		}
		return 56
	case Input.KeyMeta:
		if right {
			return 126
		}
		return 125
	}
	if physical >= Input.KeyF1 && physical <= Input.KeyF10 {
		return 59 + uint32(physical-Input.KeyF1)
	}
	if physical >= Input.KeyF13 && physical <= Input.KeyF24 {
		return 183 + uint32(physical-Input.KeyF13)
	}
	return linuxKeys[physical]
}

// linuxKeys are Linux's codes for the keys of Godot's, where they are on a
// US keyboard.
var linuxKeys = map[Input.Key]uint32{
	Input.KeyEscape: 1,
	Input.Key1:      2, Input.Key2: 3, Input.Key3: 4, Input.Key4: 5, Input.Key5: 6,
	Input.Key6: 7, Input.Key7: 8, Input.Key8: 9, Input.Key9: 10, Input.Key0: 11,
	Input.KeyMinus: 12, Input.KeyEqual: 13, Input.KeyBackspace: 14, Input.KeyTab: 15,
	Input.KeyQ: 16, Input.KeyW: 17, Input.KeyE: 18, Input.KeyR: 19, Input.KeyT: 20,
	Input.KeyY: 21, Input.KeyU: 22, Input.KeyI: 23, Input.KeyO: 24, Input.KeyP: 25,
	Input.KeyBracketleft: 26, Input.KeyBracketright: 27, Input.KeyEnter: 28,
	Input.KeyA: 30, Input.KeyS: 31, Input.KeyD: 32, Input.KeyF: 33, Input.KeyG: 34,
	Input.KeyH: 35, Input.KeyJ: 36, Input.KeyK: 37, Input.KeyL: 38,
	Input.KeySemicolon: 39, Input.KeyApostrophe: 40, Input.KeyQuoteleft: 41,
	Input.KeyBackslash: 43,
	Input.KeyZ:         44, Input.KeyX: 45, Input.KeyC: 46, Input.KeyV: 47, Input.KeyB: 48,
	Input.KeyN: 49, Input.KeyM: 50,
	Input.KeyComma: 51, Input.KeyPeriod: 52, Input.KeySlash: 53,
	Input.KeyKpMultiply: 55, Input.KeySpace: 57, Input.KeyCapslock: 58,
	Input.KeyNumlock: 69, Input.KeyScrolllock: 70,
	Input.KeyKp7: 71, Input.KeyKp8: 72, Input.KeyKp9: 73, Input.KeyKpSubtract: 74,
	Input.KeyKp4: 75, Input.KeyKp5: 76, Input.KeyKp6: 77, Input.KeyKpAdd: 78,
	Input.KeyKp1: 79, Input.KeyKp2: 80, Input.KeyKp3: 81, Input.KeyKp0: 82, Input.KeyKpPeriod: 83,
	Input.KeySection: 86, Input.KeyF11: 87, Input.KeyF12: 88,
	Input.KeyKpEnter: 96, Input.KeyKpDivide: 98, Input.KeyPrint: 99,
	Input.KeyHome: 102, Input.KeyUp: 103, Input.KeyPageup: 104, Input.KeyLeft: 105,
	Input.KeyRight: 106, Input.KeyEnd: 107, Input.KeyDown: 108, Input.KeyPagedown: 109,
	Input.KeyInsert: 110, Input.KeyDelete: 111, Input.KeyPause: 119, Input.KeyMenu: 127,
}
