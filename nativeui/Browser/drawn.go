package Browser

import (
	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/Image"
	"graphics.gd/classdb/ImageTexture"
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/classdb/InputEventMouseButton"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/PopupMenu"
	"graphics.gd/classdb/Shader"
	"graphics.gd/classdb/ShaderMaterial"
	"graphics.gd/classdb/Texture2D"
	"graphics.gd/classdb/Window"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Rect2"
	"graphics.gd/variant/Rect2i"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
	"graphics.gd/variant/Vector3"
)

// A drawnView is a page that Godot draws (into the Browser's rectangle,
// from a texture) and sends its input to, where the platform can't show
// its own view in Godot's window (GTK on Wayland).
type drawnView interface {
	view
	// zoom sets how many of the view's pixels make a CSS pixel.
	zoom(z float64)
	// frame copies the view's frame into pix, reusing it if it's big
	// enough, if the view has drawn since it was last copied: rows of
	// premultiplied BGRA.
	frame(pix []byte) (w, h int, out []byte, ok bool)
	// input sends the page an event of Godot's, whose position scale
	// turns into the view's pixels, and reports whether it took it.
	input(event InputEvent.Instance, scale Vector2.XY) bool
	// focus tells the page it has the keyboard, or no longer has.
	focus(in bool)
	// leave tells the page the mouse has left it.
	leave()
	// takes reports whether a transparent page takes input at x, y in
	// the view's pixels.
	takes(x, y float64) bool
	cursor() Control.CursorShape
	// menu reports a <select>'s menu that the page opened (state 1), with
	// its items and the <select>'s place in the view's pixels, or that the
	// page closed the one reported (state -1); choose picks its item i, or
	// none if i < 0, and closes it.
	menu() (items []menuItem, at rect, state int)
	choose(i int)
}

// A layeredView may be drawn as layers of textures, instead of frames
// copied into memory: if composited says so (GTK on the Browser's
// compositor, where they're its window's surfaces).
type layeredView interface {
	composited() bool
	// layers is what to draw, bottom first, in a window of size w, h (in
	// its own units, which the layers are in): changed if it isn't what
	// was last drawn. Each texture stays its frame's for a few of Godot's
	// frames.
	layers() (list []drawnLayer, w, h float64, changed bool)
}

// A keyedView's transparent page is drawn over a key color, which Godot
// takes as transparent: a browser that can't draw a transparent window.
type keyedView interface {
	chromaKey() (key Vector3.XYZ, on bool)
}

// drawnLayer is a texture where a layeredView's window has it.
type drawnLayer struct {
	tex        Texture2D.Instance
	x, y, w, h float64
	part       [4]float64 // what it shows of tex: x, y, w, h, of 1 (all of it if zero)
}

// A typedView takes an input method's text.
type typedView interface {
	// editing is where the caret is, in the view's pixels, if text is being
	// edited in the page.
	editing() (caret rect, ok bool)
	// compose shows text being composed, with its caret from byte from to
	// to.
	compose(text string, from, to int)
}

// menuItem is an <option> of a <select>, or the label of an <optgroup>.
type menuItem struct {
	label                    string
	enabled, selected, group bool
}

// drawn is the state of a Browser whose page is a drawnView.
type drawn struct {
	// An input method's: on while the page's text is edited, with its
	// caret, and what is being composed.
	typing     bool
	caret      rect
	composed   string
	composedAt Vector2i.XY

	view     drawnView
	texture  ImageTexture.Instance
	image    Image.Instance
	pix      []byte
	w, h     int
	layers   []drawnLayer // a layeredView's
	window   Vector2.XY   // its window's size
	material ShaderMaterial.Instance
	keyed    bool // drawn with its view's chroma key
	cursor   Control.CursorShape
	hooked   bool // to the Control's focus and mouse signals

	popup  PopupMenu.Instance // a <select>'s menu
	open   bool               // the page's menu is shown in popup
	chosen int                // its item picked, or -1
}

// drawnShader shows a frame's premultiplied colors as they are: from
// BGRA rows in memory (cairo's), or a layeredView's textures.
const drawnShader = `shader_type canvas_item;
render_mode blend_premul_alpha;
uniform bool bgra = true;
uniform bool keyed = false;
uniform vec3 key;
void fragment() {
	vec4 c = texture(TEXTURE, UV);
	if (bgra) {
		c = c.bgra;
	}
	if (keyed && all(lessThan(abs(c.rgb - key), vec3(0.5 / 255.0)))) {
		c = vec4(0.0);
	}
	COLOR = c;
}
`

// startDrawn readies the Browser to draw a drawnView.
func (b *Instance) startDrawn(v drawnView) {
	b.drawn.view = v
	b.drawn.w, b.drawn.h = 0, 0
	c := b.AsControl()
	c.SetFocusMode(Control.FocusAll)
	if b.drawn.material == ShaderMaterial.Nil {
		shader := Shader.New()
		shader.SetCode(drawnShader)
		b.drawn.material = ShaderMaterial.New()
		b.drawn.material.SetShader(shader)
	}
	b.AsCanvasItem().SetMaterial(b.drawn.material.AsMaterial())
	if !b.drawn.hooked {
		b.drawn.hooked = true
		c.OnFocusEntered(func() {
			if b.drawn.view != nil {
				b.drawn.view.focus(true)
			}
		})
		c.OnFocusExited(func() {
			if b.drawn.view != nil {
				b.drawn.view.focus(false)
			}
		})
		c.OnMouseExited(func() {
			if b.drawn.view != nil {
				b.drawn.view.leave()
			}
		})
	}
	if c.HasFocus() {
		v.focus(true)
	}
}

func (b *Instance) stopDrawn() {
	if b.drawn.view == nil {
		return
	}
	if b.drawn.open {
		b.drawn.open = false
		b.drawn.popup.AsWindow().Hide()
	}
	b.drawn.view = nil
	b.drawn.layers = nil // the view's, which it let go
	b.AsCanvasItem().SetMaterial(ShaderMaterial.Nil.AsMaterial())
	b.AsCanvasItem().QueueRedraw()
}

// processDrawn sizes the page to the Control (in the window's pixels, as
// far as they can be told) and takes its latest frame.
func (b *Instance) processDrawn() {
	v := b.drawn.view
	r, _, ok := b.windowRect()
	size := b.AsControl().Size()
	if !ok { // in a SubViewport, say: the Control's own units
		r = rect{w: round(size.X), h: round(size.Y)}
	}
	if r.w > 0 && r.h > 0 {
		if r != b.placed {
			b.placed = r
			v.place(r, r.w)
		}
		v.zoom(float64(DisplayServer.ScreenGetScaleOptions(DisplayServer.ScreenOfMainWindow)))
	}
	visible := r.w > 0 && r.h > 0 && b.AsCanvasItem().IsVisibleInTree()
	if visible != b.visible {
		b.visible = visible
		v.show(visible)
		shownChanged(b, visible)
		b.AsCanvasItem().QueueRedraw()
	}
	if lv, ok := v.(layeredView); ok && lv.composited() {
		layers, w, h, changed := lv.layers()
		if b.drawn.layers == nil {
			b.drawn.material.SetShaderParameter("bgra", false)
		}
		b.drawn.layers = layers
		b.drawn.window = Vector2.XY{X: Float.X(w), Y: Float.X(h)}
		if kv, ok := v.(keyedView); ok {
			if key, on := kv.chromaKey(); on != b.drawn.keyed {
				b.drawn.keyed = on
				b.drawn.material.SetShaderParameter("keyed", on)
				b.drawn.material.SetShaderParameter("key", key)
				changed = true
			}
		}
		if changed {
			b.AsCanvasItem().QueueRedraw()
		}
	} else if w, h, pix, ok := v.frame(b.drawn.pix); ok {
		b.drawn.pix = pix
		if w != b.drawn.w || h != b.drawn.h || b.drawn.image == Image.Nil {
			b.drawn.w, b.drawn.h = w, h
			b.drawn.image = Image.CreateFromData(w, h, false, Image.FormatRgba8, pix)
			b.drawn.texture = ImageTexture.CreateFromImage(b.drawn.image)
		} else {
			b.drawn.image.SetData(w, h, false, Image.FormatRgba8, pix)
			b.drawn.texture.Update(b.drawn.image)
		}
		b.AsCanvasItem().QueueRedraw()
	}
	b.processTyping()
	b.processMenu()
	if shape := v.cursor(); shape != b.drawn.cursor {
		b.drawn.cursor = shape
		b.AsControl().SetMouseDefaultCursorShape(shape)
	}
}

// processMenu shows the menus of the page's <select>s, as a PopupMenu.
func (b *Instance) processMenu() {
	v := b.drawn.view
	items, at, state := v.menu()
	switch state {
	case 1:
		if b.drawn.popup == PopupMenu.Nil {
			b.drawn.popup = PopupMenu.New()
			b.drawn.popup.OnIndexPressed(func(i int) { b.drawn.chosen = i })
			b.AsNode().MoreArgs().AddChild(b.drawn.popup.AsNode(), false, Node.InternalModeBack)
		}
		p := b.drawn.popup
		p.Clear()
		for i, item := range items {
			if item.group {
				p.AddItem(item.label)
				p.SetItemDisabled(i, true)
				continue
			}
			p.AddRadioCheckItem(item.label)
			p.SetItemChecked(i, item.selected)
			p.SetItemDisabled(i, !item.enabled)
			if item.selected {
				p.SetFocusedItem(i) // the keys move on from the <select>'s option
			}
		}
		// Under the <select>, as wide, in the window's units.
		scale := b.pixelScale()
		t := b.AsCanvasItem().GetScreenTransform()
		from := Transform2D.Vector(Vector2.XY{X: Float.X(at.x) / scale.X, Y: Float.X(at.y+at.h) / scale.Y}, t)
		to := Transform2D.Vector(Vector2.XY{X: Float.X(at.x+at.w) / scale.X, Y: Float.X(at.y+at.h) / scale.Y}, t)
		b.drawn.chosen = -1
		b.drawn.open = true
		p.AsWindow().MoreArgs().Popup(Rect2i.PositionSize{
			Position: Vector2i.XY{X: int32(from.X), Y: int32(from.Y)},
			Size:     Vector2i.XY{X: int32(to.X - from.X), Y: 0},
		})
	case -1:
		if b.drawn.open {
			b.drawn.open = false
			b.drawn.popup.AsWindow().Hide()
		}
	}
	// Once the menu is hidden, by a pick or not.
	if b.drawn.open && !b.drawn.popup.AsWindow().Visible() {
		b.drawn.open = false
		v.choose(b.drawn.chosen)
	}
}

// Draw draws a drawn page.
func (b *Instance) Draw() {
	if b.drawn.view == nil || !b.visible {
		return
	}
	size := b.AsControl().Size()
	if b.drawn.layers != nil {
		if b.drawn.window.X <= 0 || b.drawn.window.Y <= 0 {
			return
		}
		ww, wh := float64(b.drawn.window.X), float64(b.drawn.window.Y)
		sx, sy := float64(size.X)/ww, float64(size.Y)/wh
		for _, l := range b.drawn.layers {
			if l.w <= 0 || l.h <= 0 {
				continue
			}
			// Only what's in the window: not a window's shadow, nor a
			// browser's UI above the page.
			x0, y0 := max(l.x, 0), max(l.y, 0)
			x1, y1 := min(l.x+l.w, ww), min(l.y+l.h, wh)
			if x1 <= x0 || y1 <= y0 {
				continue
			}
			to := Rect2.PositionSize{
				Position: Vector2.XY{X: Float.X(x0 * sx), Y: Float.X(y0 * sy)},
				Size:     Vector2.XY{X: Float.X((x1 - x0) * sx), Y: Float.X((y1 - y0) * sy)},
			}
			part := l.part
			if part == ([4]float64{}) {
				part = [4]float64{0, 0, 1, 1}
			}
			if x0 == l.x && y0 == l.y && x1 == l.x+l.w && y1 == l.y+l.h && part == ([4]float64{0, 0, 1, 1}) {
				b.AsCanvasItem().DrawTextureRect(l.tex, to, false)
				continue
			}
			ts := l.tex.GetSize()
			px, py := float64(ts.X)*part[2]/l.w, float64(ts.Y)*part[3]/l.h
			ox, oy := float64(ts.X)*part[0], float64(ts.Y)*part[1]
			b.AsCanvasItem().DrawTextureRectRegion(l.tex, to, Rect2.PositionSize{
				Position: Vector2.XY{X: Float.X(ox + (x0-l.x)*px), Y: Float.X(oy + (y0-l.y)*py)},
				Size:     Vector2.XY{X: Float.X((x1 - x0) * px), Y: Float.X((y1 - y0) * py)},
			})
		}
		return
	}
	if b.drawn.texture == ImageTexture.Nil {
		return
	}
	b.AsCanvasItem().DrawTextureRect(b.drawn.texture.AsTexture2D(), Rect2.PositionSize{Size: size}, false)
}

// pixelScale turns the Control's units into the drawn page's pixels.
func (b *Instance) pixelScale() Vector2.XY {
	size := b.AsControl().Size()
	if size.X <= 0 || size.Y <= 0 || b.placed.w <= 0 {
		return Vector2.XY{X: 1, Y: 1}
	}
	return Vector2.XY{X: Float.X(b.placed.w) / size.X, Y: Float.X(b.placed.h) / size.Y}
}

// GuiInput sends a drawn page Godot's input.
func (b *Instance) GuiInput(event InputEvent.Instance) {
	v := b.drawn.view
	if v == nil {
		return
	}
	if mb, ok := Object.As[InputEventMouseButton.Instance](event); ok && mb.AsInputEvent().IsPressed() {
		b.AsControl().GrabFocus()
	}
	if v.input(event, b.pixelScale()) {
		b.AsControl().AcceptEvent()
	}
}

// HasPoint lets the mouse through a transparent drawn page where the page
// takes none.
func (b *Instance) HasPoint(point Vector2.XY) bool {
	size := b.AsControl().Size()
	if point.X < 0 || point.Y < 0 || point.X >= size.X || point.Y >= size.Y {
		return false
	}
	if b.drawn.view == nil || !b.clear {
		return true
	}
	scale := b.pixelScale()
	return b.drawn.view.takes(float64(point.X*scale.X), float64(point.Y*scale.Y))
}

// processTyping turns Godot's input method on while text is being edited in
// the page, at its caret, and shows there what is being composed.
func (b *Instance) processTyping() {
	v, ok := b.drawn.view.(typedView)
	if !ok {
		return
	}
	caret, on := v.editing()
	on = on && b.visible && b.AsControl().HasFocus()
	win := Window.Get(b.AsNode())
	if win == Window.Nil {
		return
	}
	id := DisplayServer.Window(win.GetWindowId())
	if on != b.drawn.typing {
		b.drawn.typing = on
		b.drawn.caret = rect{}
		DisplayServer.WindowSetImeActive(on, id)
		if !on {
			v.compose("", 0, 0)
		}
	}
	if !on {
		return
	}
	if caret != b.drawn.caret {
		b.drawn.caret = caret
		at := Vector2i.XY{X: int32(b.placed.x + caret.x), Y: int32(b.placed.y + caret.y + caret.h)}
		DisplayServer.WindowSetImePosition(at, id)
		DisplayServer.WindowSetImeRect(Rect2i.PositionSize{
			Position: Vector2i.XY{X: at.X, Y: at.Y - int32(caret.h)},
			Size:     Vector2i.XY{X: int32(max(caret.w, 1)), Y: int32(max(caret.h, 1))},
		}, id)
	}
	text, selection := DisplayServer.ImeGetText(), DisplayServer.ImeGetSelection()
	if text != b.drawn.composed || selection != b.drawn.composedAt {
		b.drawn.composed, b.drawn.composedAt = text, selection
		from, to := composedBytes(text, int(selection.X), int(selection.Y))
		v.compose(text, from, to)
	}
}

// composedBytes turns Godot's selection in composed text, from character
// start for n (to the end if negative), into bytes.
func composedBytes(text string, start, n int) (from, to int) {
	runes := []rune(text)
	start = min(max(start, 0), len(runes))
	end := len(runes)
	if n >= 0 {
		end = min(start+n, len(runes))
	}
	return len(string(runes[:start])), len(string(runes[:end]))
}
