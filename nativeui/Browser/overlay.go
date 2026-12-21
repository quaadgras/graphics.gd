package Browser

import (
	"slices"

	"graphics.gd/classdb/CanvasItem"
	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/DisplayServer"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Window"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
)

// Overlay is a Control that covers the page, for Godot to draw over it:
// add children to it as to any Control, in the Browser's own units (its
// size is the Browser's). Clicks go to the overlay's Controls where they
// take the mouse (their mouse filter isn't Ignore), and to the page, or
// through a transparent page to Godot, everywhere else.
//
// On Windows, macOS and Linux on X11 the overlay is a transparent window
// of its own that follows the page, which needs the project setting
// display/window/per_pixel_transparency/allowed, and on Linux a desktop
// that composites its windows. On Wayland, where Godot draws the page,
// Godot draws the overlay over it as any child. Elsewhere, and without
// them, the overlay is drawn as the Browser's children are, under the
// page.
func (b *Instance) Overlay() Control.Instance {
	if b.overlay != Control.Nil {
		return b.overlay
	}
	b.overlay = Control.New()
	b.overlay.AsNode().SetName("Overlay")
	b.overlay.SetMouseFilter(Control.MouseFilterIgnore)
	if overlayWindows && !drawnPlatform() && DisplayServer.IsWindowTransparencyAvailable() {
		w := Window.New()
		w.AsNode().SetName("OverlayWindow")
		w.SetVisible(false) // before force_native, which a shown window refuses
		w.SetForceNative(true)
		w.SetWrapControls(false)
		w.SetBorderless(true)
		w.SetTransparent(true)
		w.SetTransient(true)
		w.SetUnfocusable(true)
		w.AsViewport().SetTransparentBg(true)
		w.AsNode().AddChild(b.overlay.AsNode())
		b.overlay.SetAnchorsAndOffsetsPreset(Control.PresetFullRect)
		b.overlayWindow = w
		b.AsNode().MoreArgs().AddChild(w.AsNode(), false, Node.InternalModeBack)
	} else {
		b.overlay.SetAnchorsAndOffsetsPreset(Control.PresetFullRect)
		b.AsNode().MoreArgs().AddChild(b.overlay.AsNode(), false, Node.InternalModeBack)
	}
	return b.overlay
}

// placeOverlay keeps the overlay's window over the page, r in the main
// window's pixels, and lets the mouse through where it draws nothing that
// takes it.
func (b *Instance) placeOverlay(r rect, visible bool) {
	w := b.overlayWindow
	if w == Window.Nil {
		return
	}
	visible = visible && overlayDraws(b.overlay)
	if !visible {
		if w.Visible() {
			w.SetVisible(false)
		}
		return
	}
	origin := DisplayServer.WindowGetPosition(DisplayServer.MainWindowId)
	position := Vector2i.New(origin.X+int32(r.x), origin.Y+int32(r.y))
	size := Vector2i.New(int32(r.w), int32(r.h))
	if w.Position() != position {
		w.SetPosition(position)
	}
	if w.Size() != size {
		w.SetSize(size)
	}
	if width := b.AsControl().Size().X; width > 0 {
		if scale := Float.X(r.w) / width; w.ContentScaleFactor() != scale {
			w.SetContentScaleFactor(scale)
		}
	}
	if regions := b.overlayRegions(r); !slices.Equal(regions, b.overlayHits) || !w.Visible() {
		b.overlayHits = regions
		if len(regions) == 0 {
			w.SetMousePassthrough(true)
		} else {
			w.SetMousePassthrough(false)
			w.SetMousePassthroughPolygon(passthroughPolygon(regions))
		}
	}
	if !w.Visible() {
		w.SetVisible(true)
	}
}

// overlayDraws reports whether the overlay has anything to draw.
func overlayDraws(overlay Control.Instance) bool {
	return overlay != Control.Nil && overlay.AsNode().GetChildCount() > 0
}

// overlayRegions are where the overlay's Controls take the mouse, in its
// window's pixels, as rectangles that don't overlap.
func (b *Instance) overlayRegions(r rect) []rect {
	if b.overlay == Control.Nil {
		return nil
	}
	scale := Float.X(1)
	if width := b.AsControl().Size().X; width > 0 {
		scale = Float.X(r.w) / width
	}
	var rects []rect
	var walk func(n Node.Instance)
	walk = func(n Node.Instance) {
		for _, child := range n.GetChildren() {
			item, ok := Object.As[CanvasItem.Instance](child)
			if ok && !item.IsVisibleInTree() {
				continue
			}
			if c, ok := Object.As[Control.Instance](child); ok && c.MouseFilter() != Control.MouseFilterIgnore {
				t := c.AsCanvasItem().GetGlobalTransform()
				from := Transform2D.Vector(Vector2.Zero, t)
				to := Transform2D.Vector(c.Size(), t)
				x0, y0 := round(min(from.X, to.X)*scale), round(min(from.Y, to.Y)*scale)
				x1, y1 := round(max(from.X, to.X)*scale), round(max(from.Y, to.Y)*scale)
				x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, r.w), min(y1, r.h)
				if x1 > x0 && y1 > y0 {
					rects = append(rects, rect{x0, y0, x1 - x0, y1 - y0})
				}
			}
			walk(child)
		}
	}
	walk(b.overlay.AsNode())
	return disjoint(rects)
}

// disjoint covers the union of rs with rectangles that don't overlap: a
// band for each pair of neighbouring y edges, split where it's covered.
func disjoint(rs []rect) []rect {
	if len(rs) < 2 {
		return rs
	}
	var ys []int
	for _, r := range rs {
		ys = append(ys, r.y, r.y+r.h)
	}
	slices.Sort(ys)
	ys = slices.Compact(ys)
	var out []rect
	for i := 0; i+1 < len(ys); i++ {
		y0, y1 := ys[i], ys[i+1]
		var spans [][2]int
		for _, r := range rs {
			if r.y <= y0 && r.y+r.h >= y1 {
				spans = append(spans, [2]int{r.x, r.x + r.w})
			}
		}
		slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
		for j := 0; j < len(spans); {
			x0, x1 := spans[j][0], spans[j][1]
			for j++; j < len(spans) && spans[j][0] <= x1; j++ {
				x1 = max(x1, spans[j][1])
			}
			out = append(out, rect{x0, y0, x1 - x0, y1 - y0})
		}
	}
	return out
}

// passthroughPolygon is one polygon that covers rectangles that don't
// overlap, which is what a window's mouse passthrough takes: it goes
// round each in turn, reaching it from the origin and returning along
// the same line, which encloses nothing.
func passthroughPolygon(rs []rect) []Vector2.XY {
	var points []Vector2.XY
	at := func(x, y int) { points = append(points, Vector2.New(Float.X(x), Float.X(y))) }
	at(0, 0)
	for _, r := range rs {
		at(r.x, r.y)
		at(r.x+r.w, r.y)
		at(r.x+r.w, r.y+r.h)
		at(r.x, r.y+r.h)
		at(r.x, r.y)
		at(0, 0)
	}
	return points
}
