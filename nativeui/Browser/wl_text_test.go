//go:build linux && !android

package Browser

import (
	"encoding/binary"
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

// A window at twice the scale, whose client says where its caret is.
func TestScaleAndTextInput(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	s, err := newWlServer("gd-browser-text-test")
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
	c.roundtrip()
	globals := map[string]uint32{}
	for _, e := range c.events {
		if e.obj == registry && e.op == wlRegistryGlobalEvent {
			globals[string(e.body[8:8+e.u(1)-1])] = e.u(0)
		}
	}
	bind := func(name string, version uint32) uint32 {
		id := c.id()
		c.send(registry, wlRegistryBind, globals[name], name, version, id)
		return id
	}
	compositor, shm, wm := bind("wl_compositor", 4), bind("wl_shm", 1), bind("xdg_wm_base", 2)
	seat := bind("wl_seat", 5)
	viewporter, scales, texts := bind("wp_viewporter", 1), bind("wp_fractional_scale_manager_v1", 1), bind("zwp_text_input_manager_v3", 1)

	surface := c.id()
	c.send(compositor, wlCompositorCreateSurface, surface)
	scale := c.id()
	c.send(scales, wpFractionalScaleManagerV1GetFractionalScale, scale, surface)
	if got := c.wait(scale, wpFractionalScaleV1PreferredScaleEvent).u(0); got != 120 {
		t.Fatalf("scale %d/120 at first", got)
	}
	s.comp.setScale(1.5)
	if got := c.wait(scale, wpFractionalScaleV1PreferredScaleEvent).u(0); got != 180 {
		t.Fatalf("scale %d/120, want 180", got)
	}
	viewport := c.id()
	c.send(viewporter, wpViewporterGetViewport, viewport, surface)
	xdgSurface, toplevel := c.id(), uint32(0)
	c.send(wm, xdgWmBaseGetXdgSurface, xdgSurface, surface)
	toplevel = c.id()
	c.send(xdgSurface, xdgSurfaceGetToplevel, toplevel)
	c.send(toplevel, xdgToplevelSetTitle, "gd-browser-5")
	text := c.id()
	c.send(texts, zwpTextInputManagerV3GetTextInput, text, seat)

	// 8x4 pixels, of which the right half is shown, as 2x2.
	fd, err := unix.MemfdCreate("test", unix.MFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	unix.Write(fd, make([]byte, 8*4*4))
	pool, buffer := c.id(), uint32(0)
	c.send(shm, wlShmCreatePool, pool, fd, int32(8*4*4))
	unix.Close(fd)
	buffer = c.id()
	c.send(pool, wlShmPoolCreateBuffer, buffer, int32(0), int32(8), int32(4), int32(32), uint32(wlShmFormatArgb8888))
	c.send(surface, wlSurfaceAttach, buffer, int32(0), int32(0))
	c.send(viewport, wpViewportSetSource, int32(4*256), int32(0), int32(4*256), int32(4*256))
	c.send(viewport, wpViewportSetDestination, int32(2), int32(2))
	c.send(surface, wlSurfaceCommit)
	c.roundtrip()
	layers, w, h := s.comp.frame(5, nil)
	if len(layers) != 1 || w != 2 || h != 2 || layers[0].pw != 8 || layers[0].part != [4]float64{0.5, 0, 0.5, 1} {
		t.Fatalf("%dx%d, %+v", w, h, layers)
	}

	// Text is only for who is editing, with the keyboard.
	if s.comp.insert("x") {
		t.Fatal("inserted with no one editing")
	}
	s.comp.keyboardFocus(5, true)
	if got := c.wait(text, zwpTextInputV3EnterEvent).u(0); got != surface {
		t.Fatalf("entered %d", got)
	}
	enable := func(purpose uint32) {
		c.send(text, zwpTextInputV3Enable)
		c.send(text, zwpTextInputV3SetContentType, uint32(0), purpose)
		c.send(text, zwpTextInputV3SetCursorRectangle, int32(1), int32(2), int32(3), int32(4))
		c.send(text, zwpTextInputV3Commit)
		c.roundtrip()
	}
	enable(zwpTextInputV3ContentPurposePassword)
	if _, ok := s.comp.editing(5); ok {
		t.Fatal("an input method would see a password")
	}
	enable(zwpTextInputV3ContentPurposeNormal)
	if caret, ok := s.comp.editing(5); !ok || caret != (wlRect{1, 2, 3, 4}) {
		t.Fatalf("caret %v, %v", caret, ok)
	}
	s.comp.compose("你", 0, 3)
	if e := c.wait(text, zwpTextInputV3PreeditStringEvent); string(e.body[4:7]) != "你" || binary.LittleEndian.Uint32(e.body[12:]) != 3 {
		t.Fatalf("composing %q", e.body)
	}
	if got := c.wait(text, zwpTextInputV3DoneEvent).u(0); got != 2 { // the client's commits
		t.Fatalf("done %d", got)
	}
	if !s.comp.insert("你好") {
		t.Fatal("not inserted")
	}
	if e := c.wait(text, zwpTextInputV3CommitStringEvent); string(e.body[4:10]) != "你好" {
		t.Fatalf("inserted %q", e.body)
	}
	s.comp.keyboardFocus(5, false)
	c.wait(text, zwpTextInputV3LeaveEvent)
	if _, ok := s.comp.editing(5); ok {
		t.Fatal("editing without the keyboard")
	}
	c.send(surface, wlSurfaceDestroy) // before its viewport, scale and window
	c.roundtrip()
}

func TestComposedBytes(t *testing.T) {
	for _, x := range [][5]int{{0, 0, 0, 0}, {1, 1, 3, 4}, {0, -1, 0, 4}, {5, 5, 4, 4}, {-1, 1, 0, 3}} {
		if from, to := composedBytes("你a", x[0], x[1]); from != x[2] || to != x[3] {
			t.Errorf("%v: %d, %d", x, from, to)
		}
	}
}
