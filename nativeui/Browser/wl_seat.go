//go:build linux && !android

package Browser

// The compositor's seat: the pointer and keyboard that Godot's input
// reaches pages through, and the clipboard, which it shares with Godot's.

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// The modifiers, as xkb's real modifiers.
const (
	wlModShift   = 1 << 0
	wlModLock    = 1 << 1
	wlModControl = 1 << 2
	wlModAlt     = 1 << 3 // Mod1
	wlModSuper   = 1 << 6 // Mod4
)

// Linux's mouse buttons.
const (
	btnLeft   = 0x110
	btnRight  = 0x111
	btnMiddle = 0x112
	btnSide   = 0x113
	btnExtra  = 0x114
)

// wlTextTypes are the clipboard's types of text, best first.
var wlTextTypes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING", "TEXT"}

type wlSeat struct {
	c         *wlCompositor
	pointers  map[*wlClient][]*wlResource
	keyboards map[*wlClient][]*wlResource
	devices   map[*wlClient][]*wlResource // data devices

	// The pointer: the surface it's over (and where that is in its view),
	// and the buttons held, whose surface keeps it until they're let go.
	focus          *wlSurface
	focusX, focusY float64
	sentX, sentY   float64 // where the focus was told the pointer is
	buttons        []uint32

	// The keyboard: the view that has it, if its window is up, and the
	// modifiers held.
	keyView  int
	keyWant  bool
	keyFocus *wlSurface
	mods     uint32
	keymap   wlKeymap
	texts    []*wlTextInput

	// The clipboard: the page's (a data source of a client's) and what it
	// holds as text, for Godot; and Godot's, as offered to pages.
	source  *wlResource
	clip    string
	clipNew bool
	offered string
}

func (st *wlSeat) init(c *wlCompositor) {
	st.c = c
	st.pointers = make(map[*wlClient][]*wlResource)
	st.keyboards = make(map[*wlClient][]*wlResource)
	st.devices = make(map[*wlClient][]*wlResource)
	st.keymap.init()
}

func removeResource(m map[*wlClient][]*wlResource, r *wlResource) {
	list := m[r.c]
	if i := slices.Index(list, r); i >= 0 {
		list = slices.Delete(list, i, i+1)
	}
	if len(list) == 0 {
		delete(m, r.c)
	} else {
		m[r.c] = list
	}
}

func (st *wlSeat) bind(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_seat"], version)
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case wlSeatGetPointer:
			p := r.child(a.newID(0), "wl_pointer")
			st.pointers[cl] = append(st.pointers[cl], p)
			p.on = func(op uint16, a wlArgs) {
				if op != wlPointerSetCursor {
					return
				}
				if s := a.object(1); s != nil {
					surf := as[*wlSurface](p, s)
					if surf.role != "" && surf.role != "cursor" {
						p.fail(wlPointerErrorRole, "the surface has a role")
					}
					surf.role = "cursor"
				}
			}
			p.gone = func() { removeResource(st.pointers, p) }
			if st.focus != nil && st.focus.r.c == cl {
				p.send(wlPointerEnterEvent, st.c.s.nextSerial(), st.focus.r, st.focusX, st.focusY)
				p.send(wlPointerFrameEvent)
			}
		case wlSeatGetKeyboard:
			k := r.child(a.newID(0), "wl_keyboard")
			st.keyboards[cl] = append(st.keyboards[cl], k)
			k.gone = func() { removeResource(st.keyboards, k) }
			st.keymap.send(k)
			k.send(wlKeyboardRepeatInfoEvent, int32(0), int32(0)) // Godot repeats keys
			if st.keyFocus != nil && st.keyFocus.r.c == cl {
				k.send(wlKeyboardEnterEvent, st.c.s.nextSerial(), st.keyFocus.r, []byte{})
				k.send(wlKeyboardModifiersEvent, st.c.s.nextSerial(), st.mods, uint32(0), uint32(0), uint32(0))
			}
		case wlSeatGetTouch:
			r.child(a.newID(0), "wl_touch")
		}
	}
	r.send(wlSeatCapabilitiesEvent, uint32(wlSeatCapabilityPointer|wlSeatCapabilityKeyboard))
	r.send(wlSeatNameEvent, "seat0")
}

// surfaceGone lets go of a surface that the pointer or keyboard was on.
func (st *wlSeat) surfaceGone(s *wlSurface) {
	if st.focus == s {
		st.focus = nil
		st.buttons = nil
	}
	if st.keyFocus == s {
		st.keyFocus = nil
	}
	for _, t := range st.texts {
		if t.entered == s {
			t.focus(nil)
		}
	}
}

// viewReady gives a view's new window the keyboard, if it was given it
// before it had one.
func (st *wlSeat) viewReady(v *wlView) {
	if st.keyWant && st.keyView == v.id {
		st.setKeyFocus(v.toplevel.surf)
	}
}

// refocus gives the keyboard to the surface of the focused view's that
// should have it, as popups come and go.
func (st *wlSeat) refocus() {
	if v := st.c.views[st.keyView]; st.keyWant && v != nil && v.toplevel != nil {
		st.setKeyFocus(st.keyTarget(v))
	}
}

func (st *wlSeat) popupGone(pop *wlXdgPopup) {
	if st.keyFocus == pop.xs.surf {
		st.keyFocus = nil
		if v := st.c.views[st.keyView]; st.keyWant && v != nil && v.toplevel != nil {
			st.setKeyFocus(st.keyTarget(v))
		}
	}
}

// Pointer.

// wlPlaced is a surface where it is in its view.
type wlPlaced struct {
	s    *wlSurface
	x, y int32
}

// placed is the view's surfaces, bottom first.
func (c *wlCompositor) placed(v *wlView, out []wlPlaced) []wlPlaced {
	if v == nil || v.toplevel == nil || !v.toplevel.surf.mapped {
		return out
	}
	var walk func(s *wlSurface, x, y int32)
	walk = func(s *wlSurface, x, y int32) {
		for _, sub := range s.below {
			walk(sub.surf, x+sub.x, y+sub.y)
		}
		if s.mapped {
			out = append(out, wlPlaced{s, x, y})
		}
		for _, sub := range s.above {
			walk(sub.surf, x+sub.x, y+sub.y)
		}
	}
	var popups func(xs *wlXdgSurface)
	popups = func(xs *wlXdgSurface) {
		for _, pop := range xs.popups {
			if !pop.xs.surf.mapped {
				continue
			}
			ox, oy := c.windowOrigin(pop.xs)
			if pop.xs.hasGeom {
				ox, oy = ox-pop.xs.geom.x, oy-pop.xs.geom.y
			}
			walk(pop.xs.surf, ox, oy)
			popups(pop.xs)
		}
	}
	top := v.toplevel
	if top.hasGeom {
		walk(top.surf, -top.geom.x, -top.geom.y)
	} else {
		walk(top.surf, 0, 0)
	}
	popups(top)
	return out
}

// hit is the surface that takes input at x, y in the view, and where that
// surface is.
func (c *wlCompositor) hit(v *wlView, x, y float64) (s *wlSurface, ox, oy float64) {
	placed := c.placed(v, nil)
	for i := len(placed) - 1; i >= 0; i-- {
		p := placed[i]
		sx, sy := x-float64(p.x), y-float64(p.y)
		if !(wlRect{0, 0, p.s.w, p.s.h}).has(sx, sy) {
			continue
		}
		if p.s.hasIn && !p.s.input.has(sx, sy) {
			continue
		}
		return p.s, float64(p.x), float64(p.y)
	}
	return nil, 0, 0
}

func (st *wlSeat) eachPointer(s *wlSurface, f func(p *wlResource)) {
	if s == nil || s.r.dead {
		return
	}
	for _, p := range st.pointers[s.r.c] {
		f(p)
	}
}

// point moves the pointer to x, y in the view: onto the surface there,
// unless a button is held.
func (st *wlSeat) point(v *wlView, x, y float64) {
	if len(st.buttons) > 0 && st.focus != nil {
		return
	}
	s, ox, oy := st.c.hit(v, x, y)
	if s == st.focus {
		st.focusX, st.focusY = ox, oy
		return
	}
	if old := st.focus; old != nil {
		serial := st.c.s.nextSerial()
		st.eachPointer(old, func(p *wlResource) {
			p.send(wlPointerLeaveEvent, serial, old.r)
			p.send(wlPointerFrameEvent)
		})
	}
	st.focus, st.focusX, st.focusY = s, ox, oy
	if s != nil {
		serial := st.c.s.nextSerial()
		st.sentX, st.sentY = x-ox, y-oy
		st.eachPointer(s, func(p *wlResource) {
			p.send(wlPointerEnterEvent, serial, s.r, x-ox, y-oy)
		})
	}
}

// move tells the pointer's surface it's at x, y in the view, if that's
// news: buttons and axes are where it last heard.
func (st *wlSeat) move(x, y float64) {
	s := st.focus
	if s == nil {
		return
	}
	sx, sy := x-st.focusX, y-st.focusY
	if sx == st.sentX && sy == st.sentY {
		return
	}
	st.sentX, st.sentY = sx, sy
	now := st.c.s.now()
	st.eachPointer(s, func(p *wlResource) {
		p.send(wlPointerMotionEvent, now, sx, sy)
		p.send(wlPointerFrameEvent)
	})
}

// pointerMotion moves the pointer to x, y in the view.
func (c *wlCompositor) pointerMotion(id int, x, y float64) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	st.point(c.views[id], x, y)
	st.move(x, y)
}

// pointerButton presses or lets go of a button, at x, y in the view.
func (c *wlCompositor) pointerButton(id int, x, y float64, button uint32, pressed bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	v := c.views[id]
	st.point(v, x, y)
	if pressed && len(st.buttons) == 0 && st.dismissPopups(v, st.focus) {
		return
	}
	st.move(x, y)
	if pressed {
		if !slices.Contains(st.buttons, button) {
			st.buttons = append(st.buttons, button)
		}
	} else {
		i := slices.Index(st.buttons, button)
		if i < 0 {
			return
		}
		st.buttons = slices.Delete(st.buttons, i, i+1)
	}
	s := st.focus
	if s == nil {
		return
	}
	state := uint32(wlPointerButtonStateReleased)
	if pressed {
		state = wlPointerButtonStatePressed
	}
	serial, now := c.s.nextSerial(), c.s.now()
	st.eachPointer(s, func(p *wlResource) {
		p.send(wlPointerButtonEvent, serial, now, button, state)
		p.send(wlPointerFrameEvent)
	})
	if !pressed && len(st.buttons) == 0 {
		st.point(v, x, y)
	}
}

// dismissPopups closes the view's grabbing popups when a press lands
// outside them, as a click outside a menu closes it: and reports whether
// it did, so the press goes no further.
func (st *wlSeat) dismissPopups(v *wlView, on *wlSurface) bool {
	if v == nil || v.toplevel == nil {
		return false
	}
	var grabbing []*wlXdgPopup
	var walk func(xs *wlXdgSurface)
	walk = func(xs *wlXdgSurface) {
		for _, pop := range xs.popups {
			if pop.grab {
				grabbing = append(grabbing, pop)
			}
			walk(pop.xs)
		}
	}
	walk(v.toplevel)
	if len(grabbing) == 0 {
		return false
	}
	root := on
	for root != nil && root.sub != nil && root.sub.parent != nil {
		root = root.sub.parent
	}
	for _, pop := range grabbing {
		if root == pop.xs.surf {
			return false
		}
	}
	for i := len(grabbing) - 1; i >= 0; i-- {
		grabbing[i].r.send(xdgPopupPopupDoneEvent)
	}
	return true
}

// pointerAxis scrolls at x, y in the view: by dx, dy wheel steps, or
// pixels if from a touchpad (fingers).
func (c *wlCompositor) pointerAxis(id int, x, y, dx, dy float64, fingers bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	st.point(c.views[id], x, y)
	st.move(x, y)
	s := st.focus
	if s == nil {
		return
	}
	now := c.s.now()
	st.eachPointer(s, func(p *wlResource) {
		source := uint32(wlPointerAxisSourceWheel)
		if fingers {
			source = wlPointerAxisSourceFinger
		}
		p.send(wlPointerAxisSourceEvent, source)
		for _, ax := range []struct {
			axis uint32
			d    float64
		}{{wlPointerAxisVerticalScroll, dy}, {wlPointerAxisHorizontalScroll, dx}} {
			if ax.d == 0 {
				continue
			}
			if fingers {
				p.send(wlPointerAxisEvent, now, ax.axis, ax.d)
				continue
			}
			p.send(wlPointerAxisDiscreteEvent, ax.axis, int32(ax.d))
			p.send(wlPointerAxisEvent, now, ax.axis, ax.d*10)
		}
		p.send(wlPointerFrameEvent)
	})
}

// pointerLeave takes the pointer off the view, unless a button is held.
func (c *wlCompositor) pointerLeave(id int) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	if len(st.buttons) > 0 {
		return
	}
	st.point(nil, -1, -1)
}

// Keyboard.

// keyTarget is the surface of a view's that keys go to: its topmost
// grabbing popup's (a menu's), or its window's.
func (st *wlSeat) keyTarget(v *wlView) *wlSurface {
	target := v.toplevel.surf
	var walk func(xs *wlXdgSurface)
	walk = func(xs *wlXdgSurface) {
		for _, pop := range xs.popups {
			if pop.grab && pop.xs.surf.mapped {
				target = pop.xs.surf
			}
			walk(pop.xs)
		}
	}
	walk(v.toplevel)
	return target
}

func (st *wlSeat) setKeyFocus(s *wlSurface) {
	if s == st.keyFocus {
		return
	}
	if old := st.keyFocus; old != nil && !old.r.dead {
		serial := st.c.s.nextSerial()
		for _, k := range st.keyboards[old.r.c] {
			k.send(wlKeyboardLeaveEvent, serial, old.r)
		}
	}
	st.keyFocus = s
	defer func() {
		for _, t := range st.texts {
			t.focus(s)
		}
	}()
	if s == nil {
		return
	}
	serial := st.c.s.nextSerial()
	for _, k := range st.keyboards[s.r.c] {
		k.send(wlKeyboardEnterEvent, serial, s.r, []byte{})
		k.send(wlKeyboardModifiersEvent, serial, st.mods, uint32(0), uint32(0), uint32(0))
	}
	st.offerClip(s.r.c)
}

// keyboardFocus gives the view the keyboard, or takes it away.
func (c *wlCompositor) keyboardFocus(id int, in bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	if !in {
		if st.keyView == id {
			st.keyWant = false
			st.setKeyFocus(nil)
		}
		return
	}
	st.keyView, st.keyWant = id, true
	if v := c.views[id]; v != nil && v.toplevel != nil {
		st.setKeyFocus(st.keyTarget(v))
	}
}

// key presses or lets go of the key with Linux's code, which is to type
// sym (an xkb keysym, at its level with Shift held or not), if not 0,
// with the modifiers mods held.
func (c *wlCompositor) key(code uint32, pressed bool, sym uint32, mods uint32) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	s := st.keyFocus
	if s == nil || s.r.dead {
		return
	}
	if sym != 0 && st.keymap.set(code, mods&wlModShift != 0, sym) {
		for _, list := range st.keyboards {
			for _, k := range list {
				st.keymap.send(k)
			}
		}
	}
	keyboards := st.keyboards[s.r.c]
	if mods != st.mods {
		st.mods = mods
		serial := c.s.nextSerial()
		for _, k := range keyboards {
			k.send(wlKeyboardModifiersEvent, serial, mods, uint32(0), uint32(0), uint32(0))
		}
	}
	state := uint32(wlKeyboardKeyStateReleased)
	if pressed {
		state = wlKeyboardKeyStatePressed
	}
	serial, now := c.s.nextSerial(), c.s.now()
	for _, k := range keyboards {
		k.send(wlKeyboardKeyEvent, serial, now, code, state)
	}
}

// wlKeymap is the keyboard's xkb keymap: a keysym for each Linux key
// code, with Shift held and not. It starts as a US keyboard's, and learns
// each key's as Godot reports what it types.
type wlKeymap struct {
	syms map[uint32][2]uint32
	fd   int
	size uint32
}

func (km *wlKeymap) init() {
	km.fd = -1
	km.syms = make(map[uint32][2]uint32, len(wlUSKeys))
	for code, syms := range wlUSKeys {
		km.syms[code] = syms
	}
}

// set makes the key type sym, and reports whether that's a change.
func (km *wlKeymap) set(code uint32, shifted bool, sym uint32) bool {
	syms, ok := km.syms[code]
	level := 0
	if shifted {
		level = 1
	}
	if ok && (syms[level] == sym || level == 1 && syms[1] == 0 && syms[0] == sym) {
		return false
	}
	syms[level] = sym
	km.syms[code] = syms
	if km.fd >= 0 {
		unix.Close(km.fd)
		km.fd = -1
	}
	return true
}

// send sends a keyboard the keymap.
func (km *wlKeymap) send(k *wlResource) {
	if km.fd < 0 {
		if err := km.write(); err != nil {
			fmt.Fprintln(os.Stderr, "Browser: the keymap:", err)
			return
		}
	}
	k.send(wlKeyboardKeymapEvent, uint32(wlKeyboardKeymapFormatXkbV1), wlFD(km.fd), km.size)
}

func (km *wlKeymap) write() error {
	text := km.text()
	fd, err := unix.MemfdCreate("gd-browser-keymap", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "keymap")
	if _, err := io.WriteString(f, text+"\x00"); err != nil {
		f.Close()
		return err
	}
	// Clients map it as they please, but none may change it.
	unix.FcntlInt(uintptr(fd), unix.F_ADD_SEALS, unix.F_SEAL_SHRINK|unix.F_SEAL_GROW|unix.F_SEAL_WRITE|unix.F_SEAL_SEAL)
	newFD, err := unix.Dup(fd)
	f.Close()
	if err != nil {
		return err
	}
	km.fd, km.size = newFD, uint32(len(text)+1)
	return nil
}

// text is the keymap, in xkb's text format: keysyms as numbers.
func (km *wlKeymap) text() string {
	codes := make([]uint32, 0, len(km.syms))
	for code := range km.syms {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	var b strings.Builder
	b.WriteString("xkb_keymap {\nxkb_keycodes \"gd\" {\n\tminimum = 8;\n\tmaximum = 255;\n")
	for _, code := range codes {
		fmt.Fprintf(&b, "\t<K%d> = %d;\n", code+8, code+8)
	}
	b.WriteString("};\nxkb_types \"gd\" {\n")
	b.WriteString("\ttype \"ONE_LEVEL\" {\n\t\tmodifiers = none;\n\t\tlevel_name[Level1] = \"Any\";\n\t};\n")
	b.WriteString("\ttype \"TWO_LEVEL\" {\n\t\tmodifiers = Shift;\n\t\tmap[Shift] = Level2;\n\t\tlevel_name[Level1] = \"Base\";\n\t\tlevel_name[Level2] = \"Shift\";\n\t};\n")
	b.WriteString("};\nxkb_compatibility \"gd\" {\n")
	b.WriteString("\tinterpret Any + AnyOf(all) {\n\t\taction = SetMods(modifiers=modMapMods,clearLocks);\n\t};\n")
	b.WriteString("};\nxkb_symbols \"gd\" {\n")
	for _, code := range codes {
		syms := km.syms[code]
		if syms[1] == 0 || syms[1] == syms[0] {
			fmt.Fprintf(&b, "\tkey <K%d> { type = \"ONE_LEVEL\", symbols[Group1] = [ %#x ] };\n", code+8, syms[0])
		} else {
			fmt.Fprintf(&b, "\tkey <K%d> { type = \"TWO_LEVEL\", symbols[Group1] = [ %#x, %#x ] };\n", code+8, syms[0], syms[1])
		}
	}
	for _, m := range []struct {
		name  string
		codes []uint32
	}{{"Shift", []uint32{42, 54}}, {"Lock", []uint32{58}}, {"Control", []uint32{29, 97}}, {"Mod1", []uint32{56, 100}}, {"Mod4", []uint32{125, 126}}} {
		var keys []string
		for _, code := range m.codes {
			if _, ok := km.syms[code]; ok {
				keys = append(keys, fmt.Sprintf("<K%d>", code+8))
			}
		}
		if len(keys) > 0 {
			fmt.Fprintf(&b, "\tmodifier_map %s { %s };\n", m.name, strings.Join(keys, ", "))
		}
	}
	b.WriteString("};\n};\n")
	return b.String()
}

// wlUSKeys are a US keyboard's keysyms, by Linux key code: unshifted and
// shifted (0 if the same).
var wlUSKeys = map[uint32][2]uint32{
	1: {0xff1b, 0}, // Escape
	2: {'1', '!'}, 3: {'2', '@'}, 4: {'3', '#'}, 5: {'4', '$'}, 6: {'5', '%'},
	7: {'6', '^'}, 8: {'7', '&'}, 9: {'8', '*'}, 10: {'9', '('}, 11: {'0', ')'},
	12: {'-', '_'}, 13: {'=', '+'},
	14: {0xff08, 0},      // BackSpace
	15: {0xff09, 0xfe20}, // Tab, ISO_Left_Tab
	16: {'q', 'Q'}, 17: {'w', 'W'}, 18: {'e', 'E'}, 19: {'r', 'R'}, 20: {'t', 'T'},
	21: {'y', 'Y'}, 22: {'u', 'U'}, 23: {'i', 'I'}, 24: {'o', 'O'}, 25: {'p', 'P'},
	26: {'[', '{'}, 27: {']', '}'},
	28: {0xff0d, 0}, // Return
	29: {0xffe3, 0}, // Control_L
	30: {'a', 'A'}, 31: {'s', 'S'}, 32: {'d', 'D'}, 33: {'f', 'F'}, 34: {'g', 'G'},
	35: {'h', 'H'}, 36: {'j', 'J'}, 37: {'k', 'K'}, 38: {'l', 'L'},
	39: {';', ':'}, 40: {'\'', '"'}, 41: {'`', '~'},
	42: {0xffe1, 0}, // Shift_L
	43: {'\\', '|'},
	44: {'z', 'Z'}, 45: {'x', 'X'}, 46: {'c', 'C'}, 47: {'v', 'V'}, 48: {'b', 'B'},
	49: {'n', 'N'}, 50: {'m', 'M'},
	51: {',', '<'}, 52: {'.', '>'}, 53: {'/', '?'},
	54: {0xffe2, 0}, // Shift_R
	55: {0xffaa, 0}, // KP_Multiply
	56: {0xffe9, 0}, // Alt_L
	57: {' ', 0},
	58: {0xffe5, 0},                                                                     // Caps_Lock
	59: {0xffbe, 0}, 60: {0xffbf, 0}, 61: {0xffc0, 0}, 62: {0xffc1, 0}, 63: {0xffc2, 0}, // F1-F5
	64: {0xffc3, 0}, 65: {0xffc4, 0}, 66: {0xffc5, 0}, 67: {0xffc6, 0}, 68: {0xffc7, 0}, // F6-F10
	69: {0xff7f, 0},                                   // Num_Lock
	70: {0xff14, 0},                                   // Scroll_Lock
	71: {0xffb7, 0}, 72: {0xffb8, 0}, 73: {0xffb9, 0}, // KP_7-9
	74: {0xffad, 0},                                   // KP_Subtract
	75: {0xffb4, 0}, 76: {0xffb5, 0}, 77: {0xffb6, 0}, // KP_4-6
	78: {0xffab, 0},                                   // KP_Add
	79: {0xffb1, 0}, 80: {0xffb2, 0}, 81: {0xffb3, 0}, // KP_1-3
	82: {0xffb0, 0}, // KP_0
	83: {0xffae, 0}, // KP_Decimal
	86: {'<', '>'},
	87: {0xffc8, 0}, 88: {0xffc9, 0}, // F11, F12
	96:  {0xff8d, 0},                                                       // KP_Enter
	97:  {0xffe4, 0},                                                       // Control_R
	98:  {0xffaf, 0},                                                       // KP_Divide
	99:  {0xff61, 0},                                                       // Print
	100: {0xffea, 0},                                                       // Alt_R
	102: {0xff50, 0},                                                       // Home
	103: {0xff52, 0},                                                       // Up
	104: {0xff55, 0},                                                       // Prior
	105: {0xff51, 0},                                                       // Left
	106: {0xff53, 0},                                                       // Right
	107: {0xff57, 0},                                                       // End
	108: {0xff54, 0},                                                       // Down
	109: {0xff56, 0},                                                       // Next
	110: {0xff63, 0},                                                       // Insert
	111: {0xffff, 0},                                                       // Delete
	117: {0xffbd, 0},                                                       // KP_Equal
	119: {0xff13, 0},                                                       // Pause
	125: {0xffeb, 0},                                                       // Super_L
	126: {0xffec, 0},                                                       // Super_R
	127: {0xff67, 0},                                                       // Menu
	183: {0xffca, 0}, 184: {0xffcb, 0}, 185: {0xffcc, 0}, 186: {0xffcd, 0}, // F13-F16
	187: {0xffce, 0}, 188: {0xffcf, 0}, 189: {0xffd0, 0}, 190: {0xffd1, 0}, // F17-F20
	191: {0xffd2, 0}, 192: {0xffd3, 0}, 193: {0xffd4, 0}, 194: {0xffd5, 0}, // F21-F24
}

// Clipboard.

func (st *wlSeat) bindDataManager(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_data_device_manager"], version)
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case wlDataDeviceManagerCreateDataSource:
			src := r.child(a.newID(0), "wl_data_source")
			var types []string
			src.data = &types
			src.on = func(op uint16, a wlArgs) {
				if op == wlDataSourceOffer {
					types = append(types, a.str(0))
				}
			}
			src.gone = func() {
				if st.source == src {
					st.source = nil
				}
			}
		case wlDataDeviceManagerGetDataDevice:
			d := r.child(a.newID(0), "wl_data_device")
			st.devices[cl] = append(st.devices[cl], d)
			d.gone = func() { removeResource(st.devices, d) }
			d.on = func(op uint16, a wlArgs) {
				switch op {
				case wlDataDeviceStartDrag:
					if src := a.object(0); src != nil {
						src.send(wlDataSourceCancelledEvent) // no dragging out of pages
					}
				case wlDataDeviceSetSelection:
					var src *wlResource
					if o := a.object(0); o != nil {
						as[*[]string](d, o)
						src = o
					}
					st.setSelection(src)
				}
			}
			if st.keyFocus != nil && st.keyFocus.r.c == cl {
				st.offerClip(cl)
			}
		}
	}
}

// setSelection makes a client's data source the clipboard's, and reads
// its text for Godot.
func (st *wlSeat) setSelection(src *wlResource) {
	if old := st.source; old != nil && old != src && !old.dead {
		old.send(wlDataSourceCancelledEvent)
	}
	st.source = src
	if src == nil {
		return
	}
	types := *src.data.(*[]string)
	kind := ""
	for _, t := range wlTextTypes {
		if slices.Contains(types, t) {
			kind = t
			break
		}
	}
	if kind == "" {
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	src.send(wlDataSourceSendEvent, kind, wlFD(w.Fd()))
	w.Close()
	go func() {
		defer r.Close()
		data, err := io.ReadAll(io.LimitReader(r, 64<<20))
		if err != nil {
			return
		}
		st.c.s.mu.Lock()
		defer st.c.s.mu.Unlock()
		if st.source == src {
			st.clip, st.clipNew = string(data), true
			st.offered = st.clip // the page has it already
		}
	}()
}

// offerClip offers a client Godot's clipboard, if the client didn't put it
// there.
func (st *wlSeat) offerClip(cl *wlClient) {
	if st.offered == "" || st.source != nil && st.source.c == cl {
		return
	}
	text := st.offered
	for _, d := range st.devices[cl] {
		offer := cl.add(0, wlInterfaces["wl_data_offer"], d.version)
		offer.on = func(op uint16, a wlArgs) {
			if op != wlDataOfferReceive {
				return
			}
			f := os.NewFile(uintptr(a.fd(1)), "clipboard")
			go func() {
				io.WriteString(f, text)
				f.Close()
			}()
		}
		d.send(wlDataDeviceDataOfferEvent, wlNewID{offer})
		for _, t := range wlTextTypes {
			offer.send(wlDataOfferOfferEvent, t)
		}
		d.send(wlDataDeviceSelectionEvent, offer)
	}
}

// clipboard is the text that a page last put in the clipboard, if Godot
// hasn't been given it.
func (c *wlCompositor) clipboard() (string, bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if !c.seat.clipNew {
		return "", false
	}
	c.seat.clipNew = false
	return c.seat.clip, true
}

// offerClipboard offers pages Godot's clipboard, as they next get the
// keyboard.
func (c *wlCompositor) offerClipboard(text string) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	st := &c.seat
	if text == st.offered || text == "" {
		return
	}
	st.offered = text
	if st.source != nil && !st.source.dead {
		st.source.send(wlDataSourceCancelledEvent)
		st.source = nil
	}
	if st.keyFocus != nil && !st.keyFocus.r.dead {
		st.offerClip(st.keyFocus.r.c)
	}
}
