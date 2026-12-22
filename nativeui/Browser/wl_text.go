//go:build linux && !android

package Browser

import "slices"

// Input methods, by which Chinese, Japanese, Korean and more are typed: a
// client says where text is being edited (zwp_text_input_v3), so that Go
// turns on Godot's, whose text it's then given, as it's composed and once
// it's done.

type wlTextInput struct {
	r       *wlResource
	commits uint32 // the client's, which done echoes
	on      bool
	rect    wlRect // the caret's, in the focused surface
	pending struct {
		on      bool
		rect    wlRect
		hasRect bool
		secret  bool // a password, which input methods mustn't see
	}
	entered *wlSurface
}

func (st *wlSeat) bindTextInput(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["zwp_text_input_manager_v3"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != zwpTextInputManagerV3GetTextInput {
			return
		}
		t := &wlTextInput{r: r.child(a.newID(0), "zwp_text_input_v3")}
		st.texts = append(st.texts, t)
		t.r.gone = func() { st.texts = slices.DeleteFunc(st.texts, func(x *wlTextInput) bool { return x == t }) }
		t.r.on = func(op uint16, a wlArgs) {
			switch op {
			case zwpTextInputV3Enable:
				t.pending.on, t.pending.secret = true, false
			case zwpTextInputV3Disable:
				t.pending.on = false
			case zwpTextInputV3SetContentType:
				purpose := a.uint(1)
				t.pending.secret = purpose == zwpTextInputV3ContentPurposePassword || purpose == zwpTextInputV3ContentPurposePin
			case zwpTextInputV3SetCursorRectangle:
				t.pending.rect, t.pending.hasRect = wlRect{a.int(0), a.int(1), a.int(2), a.int(3)}, true
			case zwpTextInputV3Commit:
				t.commits++
				t.on = t.pending.on && !t.pending.secret && t.entered != nil
				if t.pending.hasRect {
					t.rect = t.pending.rect
				}
			}
		}
		t.focus(st.keyFocus)
	}
}

// focus tells a client's text input which of its surfaces has the keyboard.
func (t *wlTextInput) focus(s *wlSurface) {
	if s != nil && s.r.c != t.r.c {
		s = nil
	}
	if t.entered == s {
		return
	}
	if old := t.entered; old != nil && !old.r.dead {
		t.r.send(zwpTextInputV3LeaveEvent, old.r)
	}
	t.entered, t.on, t.pending.on = s, false, false
	if s != nil {
		t.r.send(zwpTextInputV3EnterEvent, s.r)
	}
}

// textInput is the one being edited in, if any.
func (st *wlSeat) textInput() *wlTextInput {
	for _, t := range st.texts {
		if t.on && t.entered != nil && t.entered == st.keyFocus {
			return t
		}
	}
	return nil
}

// editing is where the view's caret is, in its window, if text is being
// edited in it.
func (c *wlCompositor) editing(id int) (caret wlRect, ok bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	t := c.seat.textInput()
	if t == nil || c.seat.keyView != id {
		return wlRect{}, false
	}
	caret = t.rect
	for _, p := range c.placed(c.views[id], nil) {
		if p.s == t.entered {
			caret.x += p.x
			caret.y += p.y
		}
	}
	return caret, true
}

// compose shows text being composed at the caret, with its own caret at
// begin to end, in bytes; "" ends it.
func (c *wlCompositor) compose(text string, begin, end int32) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if t := c.seat.textInput(); t != nil {
		var s any = text
		if text == "" {
			s, begin, end = uint32(0), 0, 0 // null
		}
		t.r.send(zwpTextInputV3PreeditStringEvent, s, begin, end)
		t.r.send(zwpTextInputV3DoneEvent, t.commits)
	}
}

// insert puts text that has been composed in the page, and reports whether
// it's being edited in.
func (c *wlCompositor) insert(text string) bool {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	t := c.seat.textInput()
	if t == nil {
		return false
	}
	t.r.send(zwpTextInputV3CommitStringEvent, text)
	t.r.send(zwpTextInputV3DoneEvent, t.commits)
	return true
}
