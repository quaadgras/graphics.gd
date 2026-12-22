//go:build linux && !android

package Browser

import "math"

// Screens of more pixels than CSS's: windows are configured in CSS pixels,
// told the scale (wp_fractional_scale_v1), and draw buffers that much
// larger, which wp_viewport says the size of.

func (c *wlCompositor) bindViewporter(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wp_viewporter"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != wpViewporterGetViewport {
			return
		}
		s := as[*wlSurface](r, a.object(1))
		if s.viewport != nil && !s.viewport.dead {
			r.fail(wpViewporterErrorViewportExists, "the surface has a viewport")
		}
		v := r.child(a.newID(0), "wp_viewport")
		s.viewport = v
		v.on = func(op uint16, a wlArgs) {
			if s.killed {
				v.fail(wpViewportErrorNoSurface, "the surface is gone")
			}
			switch op {
			case wpViewportSetSource:
				src := wlSource{a.fixed(0), a.fixed(1), a.fixed(2), a.fixed(3)}
				if src == (wlSource{-1, -1, -1, -1}) {
					src = wlSource{}
				} else if src.x < 0 || src.y < 0 || src.w <= 0 || src.h <= 0 {
					v.fail(wpViewportErrorBadValue, "source %v", src)
				}
				s.pending.srcSet, s.pending.src = true, src
			case wpViewportSetDestination:
				w, h := a.int(0), a.int(1)
				if w == -1 && h == -1 {
					w, h = 0, 0
				} else if w <= 0 || h <= 0 {
					v.fail(wpViewportErrorBadValue, "destination %dx%d", w, h)
				}
				s.pending.dstSet, s.pending.dstW, s.pending.dstH = true, w, h
			}
		}
		v.gone = func() {
			if s.viewport == v {
				s.viewport = nil
				s.pending.srcSet, s.pending.src = true, wlSource{}
				s.pending.dstSet, s.pending.dstW, s.pending.dstH = true, 0, 0
			}
		}
	}
}

// wlSource is the part of a buffer that a surface shows, in its pixels
// divided by the buffer's scale: all of it if zero.
type wlSource struct{ x, y, w, h float64 }

// measure sets a surface's size, from its buffer's and its viewport.
func (s *wlSurface) measure() {
	w, h := float64(s.bw)/float64(s.scale), float64(s.bh)/float64(s.scale)
	s.part = [4]float64{0, 0, 1, 1}
	if s.src != (wlSource{}) && w > 0 && h > 0 {
		x, y := min(s.src.x, w), min(s.src.y, h)
		s.part = [4]float64{x / w, y / h, min(s.src.w, w-x) / w, min(s.src.h, h-y) / h}
		w, h = s.src.w, s.src.h
	}
	s.w, s.h = int32(w), int32(h)
	if s.dstW > 0 {
		s.w, s.h = s.dstW, s.dstH
	}
}

func (c *wlCompositor) bindFractionalScale(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wp_fractional_scale_manager_v1"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != wpFractionalScaleManagerV1GetFractionalScale {
			return
		}
		f := r.child(a.newID(0), "wp_fractional_scale_v1")
		c.scales = append(c.scales, f)
		f.gone = func() {
			for i, x := range c.scales {
				if x == f {
					c.scales = append(c.scales[:i:i], c.scales[i+1:]...)
					break
				}
			}
		}
		f.send(wpFractionalScaleV1PreferredScaleEvent, c.scale120())
	}
}

func (c *wlCompositor) scale120() uint32 {
	if c.scale <= 0 {
		return 120
	}
	return uint32(math.Round(c.scale * 120))
}

// setScale sets the pixels that make one of the windows' units.
func (c *wlCompositor) setScale(scale float64) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if scale == c.scale {
		return
	}
	c.scale = scale
	for _, f := range c.scales {
		f.send(wpFractionalScaleV1PreferredScaleEvent, c.scale120())
	}
}
