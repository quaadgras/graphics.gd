//go:build linux && !android

package Browser

import (
	"encoding/binary"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// wlTestClient is just enough of a Wayland client to drive the compositor.
type wlTestClient struct {
	t        *testing.T
	conn     *net.UnixConn
	next     uint32
	buf      []byte
	fds      []int
	events   []wlTestEvent
	keyboard uint32
}

type wlTestEvent struct {
	obj  uint32
	op   uint16
	body []byte
	fds  []int
}

func (e wlTestEvent) u(i int) uint32 { return binary.LittleEndian.Uint32(e.body[4*i:]) }

func (c *wlTestClient) id() uint32 {
	c.next++
	return c.next
}

// send sends a request: uint32/int32 words, strings, and fds (as int).
func (c *wlTestClient) send(obj uint32, op uint16, args ...any) {
	c.t.Helper()
	data := make([]byte, 8)
	var fds []int
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			data = binary.LittleEndian.AppendUint32(data, v)
		case int32:
			data = binary.LittleEndian.AppendUint32(data, uint32(v))
		case string:
			data = binary.LittleEndian.AppendUint32(data, uint32(len(v)+1))
			data = append(data, v...)
			data = append(data, 0)
			for len(data)%4 != 0 {
				data = append(data, 0)
			}
		case int:
			fds = append(fds, v)
		}
	}
	binary.LittleEndian.PutUint32(data, obj)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data))<<16|uint32(op))
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	if _, _, err := c.conn.WriteMsgUnix(data, oob, nil); err != nil {
		c.t.Fatal(err)
	}
}

// wait reads events until one for obj with opcode op comes, and returns
// it: those before it are kept in c.events.
func (c *wlTestClient) wait(obj uint32, op uint16) wlTestEvent {
	c.t.Helper()
	for i, e := range c.events {
		if e.obj == obj && e.op == op {
			c.events = append(c.events[:i:i], c.events[i+1:]...)
			return e
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	in := make([]byte, 1<<16)
	oob := make([]byte, unix.CmsgSpace(28*4))
	for {
		for len(c.buf) >= 8 {
			size := int(binary.LittleEndian.Uint32(c.buf[4:]) >> 16)
			if len(c.buf) < size {
				break
			}
			e := wlTestEvent{obj: binary.LittleEndian.Uint32(c.buf), op: uint16(binary.LittleEndian.Uint32(c.buf[4:])), body: append([]byte(nil), c.buf[8:size]...)}
			c.buf = c.buf[size:]
			if e.obj == 1 && e.op == wlDisplayErrorEvent {
				c.t.Fatalf("protocol error: %q", e.body[12:])
			}
			if e.obj == c.keyboard && e.op == wlKeyboardKeymapEvent {
				e.fds, c.fds = c.fds[:1], c.fds[1:]
			}
			if e.obj == obj && e.op == op {
				return e
			}
			c.events = append(c.events, e)
		}
		c.conn.SetReadDeadline(deadline)
		n, oobn, _, _, err := c.conn.ReadMsgUnix(in, oob)
		if err != nil {
			c.t.Fatalf("waiting for %d.%d: %v", obj, op, err)
		}
		if oobn > 0 {
			msgs, _ := unix.ParseSocketControlMessage(oob[:oobn])
			for i := range msgs {
				fds, _ := unix.ParseUnixRights(&msgs[i])
				c.fds = append(c.fds, fds...)
			}
		}
		c.buf = append(c.buf, in[:n]...)
	}
}

// roundtrip waits until the compositor has handled all that was sent.
func (c *wlTestClient) roundtrip() {
	c.t.Helper()
	cb := c.id()
	c.send(1, wlDisplaySync, cb)
	c.wait(cb, wlCallbackDoneEvent)
	c.wait(1, wlDisplayDeleteIdEvent)
}

func TestCompositor(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	s, err := newWlServer("gd-browser-test")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	go s.serve()
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: s.path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	c := &wlTestClient{t: t, conn: conn, next: 1}

	// The globals.
	registry := c.id()
	c.send(1, wlDisplayGetRegistry, registry)
	globals := map[string][2]uint32{}
	done := c.id()
	c.send(1, wlDisplaySync, done)
	c.wait(done, wlCallbackDoneEvent)
	for _, e := range c.events {
		if e.obj == registry && e.op == wlRegistryGlobalEvent {
			n := e.u(1)
			name := string(e.body[8 : 8+n-1])
			globals[name] = [2]uint32{e.u(0), binary.LittleEndian.Uint32(e.body[8+(n+3)&^3:])}
		}
	}
	c.events = nil
	bind := func(name string, version uint32) uint32 {
		g, ok := globals[name]
		if !ok {
			t.Fatalf("no %s", name)
		}
		id := c.id()
		c.send(registry, wlRegistryBind, g[0], name, version, id)
		return id
	}
	compositor := bind("wl_compositor", 4)
	shm := bind("wl_shm", 1)
	wm := bind("xdg_wm_base", 2)
	seat := bind("wl_seat", 5)

	// A window, which becomes view 3's.
	surface := c.id()
	c.send(compositor, wlCompositorCreateSurface, surface)
	xdgSurface := c.id()
	c.send(wm, xdgWmBaseGetXdgSurface, xdgSurface, surface)
	toplevel := c.id()
	c.send(xdgSurface, xdgSurfaceGetToplevel, toplevel)
	c.send(toplevel, xdgToplevelSetTitle, "gd-browser-3")
	s.comp.configure(3, 4, 2)
	configure := c.wait(toplevel, xdgToplevelConfigureEvent)
	for configure.u(0) != 4 {
		configure = c.wait(toplevel, xdgToplevelConfigureEvent)
	}
	if configure.u(1) != 2 {
		t.Fatalf("configured %dx%d", configure.u(0), configure.u(1))
	}
	serial := c.wait(xdgSurface, xdgSurfaceConfigureEvent).u(0)
	c.send(xdgSurface, xdgSurfaceAckConfigure, serial)

	// A frame in shared memory: 4x2 ARGB, a pixel of each of B, G, R, A.
	fd, err := unix.MemfdCreate("test", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 4*2*4)
	for i := 0; i < len(pixels); i += 4 {
		copy(pixels[i:], []byte{1, 2, 3, 4}) // B G R A
	}
	unix.Write(fd, pixels)
	pool := c.id()
	c.send(shm, wlShmCreatePool, pool, fd, int32(len(pixels)))
	unix.Close(fd)
	buffer := c.id()
	c.send(pool, wlShmPoolCreateBuffer, buffer, int32(0), int32(4), int32(2), int32(16), uint32(wlShmFormatArgb8888))
	c.send(surface, wlSurfaceAttach, buffer, int32(0), int32(0))
	frame := c.id()
	c.send(surface, wlSurfaceFrame, frame)
	c.send(surface, wlSurfaceCommit)
	c.wait(buffer, wlBufferReleaseEvent) // copied at once
	c.roundtrip()

	layers, w, h := s.comp.frame(3, nil)
	if len(layers) != 1 || w != 4 || h != 2 {
		t.Fatalf("frame: %d layers, %dx%d", len(layers), w, h)
	}
	if l := layers[0]; l.pw != 4 || l.ph != 2 || string(l.pixels[:4]) != "\x03\x02\x01\x04" {
		t.Fatalf("layer %+v", l)
	}
	if again, _, _ := s.comp.frame(3, nil); again[0].pixels != nil {
		t.Fatal("the same frame was taken twice")
	}
	s.comp.tick()
	c.wait(frame, wlCallbackDoneEvent)
	c.wait(1, wlDisplayDeleteIdEvent)

	// A hidden view's frames wait.
	frame = c.id()
	c.send(surface, wlSurfaceFrame, frame)
	c.send(surface, wlSurfaceCommit)
	c.roundtrip()
	s.comp.show(3, false)
	s.comp.tick()
	s.comp.show(3, true)
	s.comp.tick()
	c.wait(frame, wlCallbackDoneEvent)

	// The keyboard: its keymap, and keys.
	keyboard := c.id()
	c.keyboard = keyboard
	c.send(seat, wlSeatGetKeyboard, keyboard)
	keymap := c.wait(keyboard, wlKeyboardKeymapEvent)
	text := make([]byte, keymap.u(1))
	unix.Pread(keymap.fds[0], text, 0)
	if !strings.Contains(string(text), "<K38> { type = \"TWO_LEVEL\", symbols[Group1] = [ 0x61, 0x41 ] }") {
		t.Fatalf("keymap:\n%s", text)
	}
	if dir := os.Getenv("GD_KEYMAP_DIR"); dir != "" { // to check with xkbcommon
		os.WriteFile(dir+"/keymap.xkb", text[:len(text)-1], 0o644)
	}
	s.comp.keyboardFocus(3, true)
	enter := c.wait(keyboard, wlKeyboardEnterEvent)
	if enter.u(1) != surface {
		t.Fatalf("keyboard entered %d", enter.u(1))
	}
	s.comp.key(30, true, 'a', 0)
	if key := c.wait(keyboard, wlKeyboardKeyEvent); key.u(2) != 30 || key.u(3) != 1 {
		t.Fatalf("key %d state %d", key.u(2), key.u(3))
	}
	// A key that types what the US keymap doesn't: a new keymap first.
	s.comp.key(16, true, 0x01000000|'é', 0)
	keymap = c.wait(keyboard, wlKeyboardKeymapEvent)
	text = make([]byte, keymap.u(1))
	unix.Pread(keymap.fds[0], text, 0)
	if !strings.Contains(string(text), "<K24> { type = \"TWO_LEVEL\", symbols[Group1] = [ 0x10000e9, 0x51 ] }") {
		t.Fatalf("keymap after é:\n%s", text)
	}
	c.wait(keyboard, wlKeyboardKeyEvent)

	// The pointer.
	pointer := c.id()
	c.send(seat, wlSeatGetPointer, pointer)
	c.roundtrip()
	s.comp.pointerMotion(3, 1.5, 1)
	if e := c.wait(pointer, wlPointerEnterEvent); e.u(1) != surface || e.u(2) != 384 {
		t.Fatalf("pointer entered %d at %d", e.u(1), e.u(2))
	}
	s.comp.pointerButton(3, 1.5, 1, btnLeft, true)
	if e := c.wait(pointer, wlPointerButtonEvent); e.u(2) != btnLeft || e.u(3) != 1 {
		t.Fatalf("button %#x state %d", e.u(2), e.u(3))
	}
	s.comp.pointerMotion(3, 10, 10) // held: still the surface's
	c.wait(pointer, wlPointerMotionEvent)
	s.comp.pointerButton(3, 10, 10, btnLeft, false)
	c.wait(pointer, wlPointerButtonEvent)
	c.wait(pointer, wlPointerLeaveEvent) // let go off the surface

	// A protocol error disconnects, and says why.
	c.send(surface, 99)
	in := make([]byte, 4096)
	c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	all := append([]byte(nil), c.buf...)
	for {
		n, err := c.conn.Read(in)
		all = append(all, in[:n]...)
		if err != nil {
			break
		}
	}
	if !strings.Contains(string(all), "has no request 99") {
		t.Fatalf("no error before the disconnect: %q", all)
	}
}

// Destroying a parent surface before its subsurface's surface must not
// panic in removeChild (Firefox tears down in that order).
func TestSubsurfaceParentDestroyedFirst(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	s, err := newWlServer("gd-browser-sub-test")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	go s.serve()
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: s.path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := &wlTestClient{t: t, conn: conn, next: 1}
	registry := c.id()
	c.send(1, wlDisplayGetRegistry, registry)
	done := c.id()
	c.send(1, wlDisplaySync, done)
	c.wait(done, wlCallbackDoneEvent)
	globals := map[string]uint32{}
	for _, e := range c.events {
		if e.obj == registry && e.op == wlRegistryGlobalEvent {
			globals[string(e.body[8:8+e.u(1)-1])] = e.u(0)
		}
	}
	bind := func(name string, version uint32) uint32 {
		g, ok := globals[name]
		if !ok {
			t.Fatalf("no %s", name)
		}
		id := c.id()
		c.send(registry, wlRegistryBind, g, name, version, id)
		return id
	}
	compositor := bind("wl_compositor", 4)
	subcompositor := bind("wl_subcompositor", 1)
	parent := c.id()
	c.send(compositor, wlCompositorCreateSurface, parent)
	child := c.id()
	c.send(compositor, wlCompositorCreateSurface, child)
	sub := c.id()
	c.send(subcompositor, wlSubcompositorGetSubsurface, sub, child, parent)
	c.send(child, wlSurfaceCommit)
	c.roundtrip()
	// Parent first, then the child's surface: the subsurface's
	// parent is already nil when the child's gone handler runs.
	c.send(parent, wlSurfaceDestroy)
	c.send(child, wlSurfaceDestroy)
	c.roundtrip()
}
