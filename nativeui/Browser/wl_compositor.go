//go:build linux && !android

package Browser

// The compositor's objects: surfaces and their buffers (in shared memory,
// or dmabufs on the GPU), their roles (xdg-shell windows and popups,
// subsurfaces, cursors), and the outputs and data devices clients expect.
// Godot's thread takes each view's latest frames from here (frame), and
// lets clients draw their next (tick).

import (
	"encoding/binary"
	"runtime/debug"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// The protocol versions served.
const (
	wlCompositorVersion    = 5
	wlSubcompositorVersion = 1
	wlShmVersion           = 1
	wlOutputVersion        = 4
	wlSeatVersion          = 7
	wlDataManagerVersion   = 3
	xdgWmBaseVersion       = 3
	zxdgDecorationVersion  = 1
	zwpDmabufVersion       = 4
)

// The DRM formats served, as wl_shm and dmabufs name them.
const (
	drmFormatARGB8888 = 0x34325241
	drmFormatXRGB8888 = 0x34325258
)

// wlDmabufs are the dmabufs clients may draw to, if the GPU route is on:
// a table of formats and modifiers (a memfd), and the GPU's render node.
type wlDmabufs struct {
	table     int // fd
	tableSize uint32
	device    uint64 // dev_t
	entries   []wlFormatModifier
}

type wlFormatModifier struct {
	format   uint32
	modifier uint64
}

// wlCompositor is the compositor's state, guarded by the server's lock.
type wlCompositor struct {
	s       *wlServer
	dmabufs *wlDmabufs
	views   map[int]*wlView
	frames  []*wlResource // frame callbacks, done at the next tick
	seat    wlSeat
	serials uint64   // of buffers
	spare   [][]byte // pixel memory that frames came in, to reuse
	output  struct{ w, h int32 }
	scale   float64       // of the screen: its pixels to the windows' units
	scales  []*wlResource // who is told it
}

// wlView is a Browser's page: the toplevel window its client shows it in.
type wlView struct {
	id       int
	toplevel *wlXdgSurface
	w, h     int32 // the size it's configured to, if not zero
	shown    bool
}

// wlRect is a rectangle, in a surface's coordinates.
type wlRect struct{ x, y, w, h int32 }

func (r wlRect) has(x, y float64) bool {
	return x >= float64(r.x) && y >= float64(r.y) && x < float64(r.x+r.w) && y < float64(r.y+r.h)
}

// wlRegion is a wl_region: rectangles added and subtracted, in turn.
type wlRegion []wlRegionOp

type wlRegionOp struct {
	r   wlRect
	add bool
}

func (rg wlRegion) has(x, y float64) bool {
	in := false
	for _, op := range rg {
		if op.r.has(x, y) {
			in = op.add
		}
	}
	return in
}

// wlBuffer is a wl_buffer: of a shm pool's memory, or a dmabuf.
type wlBuffer struct {
	r      *wlResource
	w, h   int32
	format uint32
	serial uint64

	pool   *wlShmPool
	offset int32
	stride int32

	fd       int // a dmabuf's, or -1
	modifier uint64
	refs     int // the resource's, and a frame's that Godot hasn't copied
}

func (b *wlBuffer) unref() {
	b.refs--
	if b.refs == 0 && b.fd >= 0 {
		unix.Close(b.fd)
		b.fd = -1
	}
}

// release tells the client it may draw to b again.
func (b *wlBuffer) release() {
	if b.r != nil && !b.r.dead {
		b.r.send(wlBufferReleaseEvent)
	}
}

// wlShmPool is memory a client shares, mapped.
type wlShmPool struct {
	fd   int
	data []byte
	refs int // the resource's, and its buffers'
}

func (p *wlShmPool) unref() {
	p.refs--
	if p.refs == 0 {
		if p.data != nil {
			unix.Munmap(p.data)
		}
		unix.Close(p.fd)
	}
}

// wlSurfaceState is what a surface's requests set, which a commit makes
// its own.
type wlSurfaceState struct {
	attached   bool
	buffer     *wlBuffer
	dx, dy     int32
	scale      int32
	frames     []*wlResource
	input      wlRegion
	inputSet   bool
	inputClear bool // to the whole surface
	// a viewport's
	srcSet, dstSet bool
	src            wlSource
	dstW, dstH     int32
	// a subsurface's position
	moved  bool
	sx, sy int32
}

// wlSurface is a wl_surface.
type wlSurface struct {
	r       *wlResource
	pending wlSurfaceState
	cached  *wlSurfaceState // a synchronized subsurface's, until its parent commits

	w, h   int32 // in surface coordinates, if it has a buffer
	scale  int32
	input  wlRegion
	hasIn  bool // input is set (else all of it takes input)
	mapped bool

	viewport   *wlResource // its wp_viewport, if any
	bw, bh     int32       // its buffer's size
	src        wlSource
	dstW, dstH int32
	part       [4]float64 // what it shows of its buffer: x, y, w, h, of 1

	// Its latest frame, for Godot to take: a dmabuf (held), or pixels.
	dmabuf *wlBuffer
	pixels []byte // RGBA, premultiplied
	pw, ph int32

	role   string // "xdg", "subsurface" or "cursor"
	xdg    *wlXdgSurface
	sub    *wlSubsurface
	below  []*wlSubsurface // children drawn below it, bottom first
	above  []*wlSubsurface // and above, bottom first
	killed bool
}

// wlSubsurface is a surface's place in its parent's.
type wlSubsurface struct {
	r      *wlResource
	surf   *wlSurface
	parent *wlSurface
	x, y   int32
	sync   bool
}

// wlXdgSurface is a window's or popup's surface.
type wlXdgSurface struct {
	r       *wlResource
	surf    *wlSurface
	role    string // "toplevel" or "popup"
	top     *wlResource
	popup   *wlXdgPopup
	geom    wlRect
	hasGeom bool
	popups  []*wlXdgPopup
	title   string
	view    *wlView
	full    bool // a toplevel that asked to be fullscreen
}

// wlXdgPopup is a popup, placed by its positioner.
type wlXdgPopup struct {
	r      *wlResource
	xs     *wlXdgSurface
	parent *wlXdgSurface
	place  wlPositioner
	x, y   int32 // relative to its parent's window geometry
	grab   bool
}

type wlPositioner struct {
	w, h       int32
	anchor     wlRect
	anchorEdge uint32
	gravity    uint32
	adjust     uint32
	offX, offY int32
}

func (c *wlCompositor) init(s *wlServer) {
	c.s = s
	c.views = make(map[int]*wlView)
	c.output.w, c.output.h = 1920, 1080
	c.seat.init(c)
	s.global("wl_compositor", wlCompositorVersion, c.bindCompositor)
	s.global("wl_subcompositor", wlSubcompositorVersion, c.bindSubcompositor)
	s.global("wl_shm", wlShmVersion, c.bindShm)
	s.global("wl_output", wlOutputVersion, c.bindOutput)
	s.global("wl_seat", wlSeatVersion, c.seat.bind)
	s.global("wl_data_device_manager", wlDataManagerVersion, c.seat.bindDataManager)
	s.global("xdg_wm_base", xdgWmBaseVersion, c.bindWm)
	s.global("zxdg_decoration_manager_v1", zxdgDecorationVersion, c.bindDecorations)
	s.global("wp_viewporter", 1, c.bindViewporter)
	s.global("wp_fractional_scale_manager_v1", 1, c.bindFractionalScale)
	s.global("zwp_text_input_manager_v3", 1, c.seat.bindTextInput)
}

// offerDmabufs adds linux-dmabuf, before any client connects.
func (c *wlCompositor) offerDmabufs(d *wlDmabufs) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.dmabufs = d
	c.s.global("zwp_linux_dmabuf_v1", zwpDmabufVersion, c.bindDmabuf)
}

// view is the Browser's view by id, made if new.
func (c *wlCompositor) view(id int) *wlView {
	v := c.views[id]
	if v == nil {
		v = &wlView{id: id, shown: true}
		c.views[id] = v
	}
	return v
}

// Surfaces.

func (c *wlCompositor) bindCompositor(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_compositor"], version)
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case wlCompositorCreateSurface:
			c.newSurface(r.child(a.newID(0), "wl_surface"))
		case wlCompositorCreateRegion:
			c.newRegion(r.child(a.newID(0), "wl_region"))
		}
	}
}

func (c *wlCompositor) newRegion(r *wlResource) {
	region := new(wlRegion)
	r.data = region
	r.on = func(op uint16, a wlArgs) {
		rect := func() wlRect { return wlRect{a.int(0), a.int(1), a.int(2), a.int(3)} }
		switch op {
		case wlRegionAdd:
			*region = append(*region, wlRegionOp{rect(), true})
		case wlRegionSubtract:
			*region = append(*region, wlRegionOp{rect(), false})
		}
	}
}

func (c *wlCompositor) newSurface(r *wlResource) {
	s := &wlSurface{r: r, scale: 1}
	s.pending.scale = 0
	r.data = s
	r.on = func(op uint16, a wlArgs) {
		p := &s.pending
		switch op {
		case wlSurfaceAttach:
			p.attached = true
			p.buffer = nil
			if b := a.object(0); b != nil {
				p.buffer = as[*wlBuffer](r, b)
			}
			if r.version < 5 {
				p.dx, p.dy = a.int(1), a.int(2)
			}
		case wlSurfaceOffset:
			p.dx, p.dy = a.int(0), a.int(1)
		case wlSurfaceFrame:
			cb := r.child(a.newID(0), "wl_callback")
			cb.version = 1
			cb.data = s
			p.frames = append(p.frames, cb)
		case wlSurfaceSetInputRegion:
			p.inputSet = true
			p.inputClear = a.object(0) == nil
			p.input = nil
			if region := a.object(0); region != nil {
				p.input = append(wlRegion(nil), *as[*wlRegion](r, region)...)
			}
		case wlSurfaceSetBufferScale:
			if a.int(0) < 1 {
				r.fail(wlSurfaceErrorInvalidScale, "scale %d", a.int(0))
			}
			p.scale = a.int(0)
		case wlSurfaceCommit:
			c.commit(s)
		}
	}
	r.gone = func() {
		s.killed = true
		c.unmap(s)
		for _, cb := range s.pending.frames {
			cb.destroy()
		}
		if s.cached != nil {
			for _, cb := range s.cached.frames {
				cb.destroy()
			}
		}
		if s.sub != nil && s.sub.parent != nil {
			s.sub.parent.removeChild(s.sub)
		}
		for _, sub := range append(append([]*wlSubsurface(nil), s.below...), s.above...) {
			sub.parent = nil
		}
		c.seat.surfaceGone(s)
	}
}

func (s *wlSurface) removeChild(sub *wlSubsurface) {
	if s == nil {
		return
	}
	remove := func(list []*wlSubsurface) []*wlSubsurface {
		for i, x := range list {
			if x == sub {
				return append(list[:i:i], list[i+1:]...)
			}
		}
		return list
	}
	s.below = remove(s.below)
	s.above = remove(s.above)
}

// synced reports whether a subsurface's commits wait for its parent's.
func (s *wlSurface) synced() bool {
	for sub := s.sub; sub != nil; {
		if sub.sync {
			return true
		}
		if sub.parent == nil {
			return false
		}
		sub = sub.parent.sub
	}
	return false
}

func (c *wlCompositor) commit(s *wlSurface) {
	state := s.pending
	s.pending = wlSurfaceState{}
	if s.synced() {
		if s.cached != nil { // merged: later wins, callbacks add up
			old := s.cached
			if !state.attached {
				state.attached, state.buffer = old.attached, old.buffer
			}
			if !state.inputSet {
				state.inputSet, state.input, state.inputClear = old.inputSet, old.input, old.inputClear
			}
			if state.scale == 0 {
				state.scale = old.scale
			}
			if !state.srcSet {
				state.srcSet, state.src = old.srcSet, old.src
			}
			if !state.dstSet {
				state.dstSet, state.dstW, state.dstH = old.dstSet, old.dstW, old.dstH
			}
			state.frames = append(old.frames, state.frames...)
		}
		s.cached = &state
		return
	}
	c.apply(s, &state)
}

// apply makes a commit's state the surface's, and its synchronized
// subsurfaces' cached state theirs.
func (c *wlCompositor) apply(s *wlSurface, state *wlSurfaceState) {
	if state.scale != 0 {
		s.scale = state.scale
	}
	if state.srcSet {
		s.src = state.src
	}
	if state.dstSet {
		s.dstW, s.dstH = state.dstW, state.dstH
	}
	if state.inputSet {
		s.hasIn = !state.inputClear
		s.input = state.input
	}
	c.frames = append(c.frames, state.frames...)
	if state.attached {
		if b := state.buffer; b == nil {
			c.unmap(s)
		} else {
			was := s.mapped
			s.mapped = true
			s.bw, s.bh = b.w, b.h
			c.take(s, b)
			if !was && s.xdg != nil && s.xdg.popup != nil {
				c.seat.refocus() // a grabbing popup takes the keyboard
			}
		}
	}
	s.measure()
	for _, sub := range append(append([]*wlSubsurface(nil), s.below...), s.above...) {
		if sub.surf.cached != nil {
			cached := sub.surf.cached
			sub.surf.cached = nil
			c.apply(sub.surf, cached)
		}
	}
}

// take makes b the surface's latest frame: a dmabuf is held until Godot
// copies it; shared memory is copied now, and let go.
func (c *wlCompositor) take(s *wlSurface, b *wlBuffer) {
	if b.fd >= 0 {
		if s.dmabuf != nil && s.dmabuf != b {
			s.dmabuf.release()
			s.dmabuf.unref()
		}
		if s.dmabuf != b {
			b.refs++
			s.dmabuf = b
		}
		s.pixels = nil
		return
	}
	if s.dmabuf != nil {
		s.dmabuf.release()
		s.dmabuf.unref()
		s.dmabuf = nil
	}
	n := int(b.w) * int(b.h) * 4
	pix := s.pixels
	if cap(pix) < n {
		pix = nil
		for i, spare := range c.spare {
			if cap(spare) >= n {
				pix = spare[:n]
				c.spare = append(c.spare[:i], c.spare[i+1:]...)
				break
			}
		}
		if pix == nil {
			pix = make([]byte, n)
		}
	}
	pix = pix[:n]
	if copyShm(pix, b) {
		s.pixels, s.pw, s.ph = pix, b.w, b.h
	}
	b.release()
}

// copyShm copies a shm buffer's pixels, as RGBA, unless the client made
// its memory unreadable (by shrinking the file under it, say).
func copyShm(dst []byte, b *wlBuffer) (ok bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	src := b.pool.data
	opaque := b.format == wlShmFormatXrgb8888
	w := int(b.w) * 4
	for y := 0; y < int(b.h); y++ {
		row := src[int(b.offset)+y*int(b.stride):][:w]
		out := dst[y*w:][:w]
		for x := 0; x < w; x += 4 {
			// ARGB8888 is B, G, R, A in memory.
			out[x], out[x+1], out[x+2], out[x+3] = row[x+2], row[x+1], row[x], row[x+3]
			if opaque {
				out[x+3] = 255
			}
		}
	}
	return true
}

// unmap drops a surface's content.
func (c *wlCompositor) unmap(s *wlSurface) {
	if s.mapped && s.xdg != nil && s.xdg.popup != nil {
		defer c.seat.refocus()
	}
	s.mapped = false
	if s.dmabuf != nil {
		s.dmabuf.release()
		s.dmabuf.unref()
		s.dmabuf = nil
	}
	if s.pixels != nil {
		c.spare = append(c.spare, s.pixels)
		if len(c.spare) > 8 {
			c.spare = c.spare[1:]
		}
		s.pixels = nil
	}
}

// Shared memory.

func (c *wlCompositor) bindShm(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_shm"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != wlShmCreatePool {
			return
		}
		fd, size := a.fd(1), a.int(2)
		if size <= 0 {
			unix.Close(fd)
			r.fail(wlShmErrorInvalidStride, "pool size %d", size)
		}
		data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
		if err != nil {
			unix.Close(fd)
			r.fail(wlShmErrorInvalidFd, "can't map the pool: %v", err)
		}
		pool := &wlShmPool{fd: fd, data: data, refs: 1}
		pr := r.child(a.newID(0), "wl_shm_pool")
		pr.on = func(op uint16, a wlArgs) {
			switch op {
			case wlShmPoolCreateBuffer:
				offset, w, h, stride, format := a.int(1), a.int(2), a.int(3), a.int(4), a.uint(5)
				if format != wlShmFormatArgb8888 && format != wlShmFormatXrgb8888 {
					pr.fail(wlShmErrorInvalidFormat, "format %#x", format)
				}
				if w <= 0 || h <= 0 || stride < w*4 || offset < 0 || int64(offset)+int64(stride)*int64(h) > int64(len(pool.data)) {
					pr.fail(wlShmErrorInvalidStride, "buffer %dx%d stride %d at %d", w, h, stride, offset)
				}
				pool.refs++
				b := &wlBuffer{w: w, h: h, format: format, pool: pool, offset: offset, stride: stride, fd: -1, refs: 1}
				c.newBuffer(pr.child(a.newID(0), "wl_buffer"), b)
			case wlShmPoolResize:
				size := a.int(0)
				if int(size) < len(pool.data) {
					pr.fail(wlShmErrorInvalidStride, "pools can't shrink")
				}
				data, err := unix.Mmap(pool.fd, 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
				if err != nil {
					pr.fail(wlShmErrorInvalidFd, "can't map the pool: %v", err)
				}
				unix.Munmap(pool.data)
				pool.data = data
			}
		}
		pr.gone = pool.unref
	}
	r.send(wlShmFormatEvent, uint32(wlShmFormatArgb8888))
	r.send(wlShmFormatEvent, uint32(wlShmFormatXrgb8888))
}

func (c *wlCompositor) newBuffer(r *wlResource, b *wlBuffer) {
	c.serials++
	b.serial = c.serials
	b.r = r
	r.data = b
	r.gone = func() {
		b.r = nil
		b.unref()
		if b.pool != nil {
			b.pool.unref()
		}
	}
}

// Dmabufs.

func (c *wlCompositor) bindDmabuf(cl *wlClient, id, version uint32) {
	d := c.dmabufs
	r := cl.add(id, wlInterfaces["zwp_linux_dmabuf_v1"], version)
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case zwpLinuxDmabufV1CreateParams:
			c.newParams(r.child(a.newID(0), "zwp_linux_buffer_params_v1"))
		case zwpLinuxDmabufV1GetDefaultFeedback, zwpLinuxDmabufV1GetSurfaceFeedback:
			f := r.child(a.newID(0), "zwp_linux_dmabuf_feedback_v1")
			dev := binary.LittleEndian.AppendUint64(nil, d.device)
			f.send(zwpLinuxDmabufFeedbackV1FormatTableEvent, wlFD(d.table), d.tableSize)
			f.send(zwpLinuxDmabufFeedbackV1MainDeviceEvent, dev)
			f.send(zwpLinuxDmabufFeedbackV1TrancheTargetDeviceEvent, dev)
			indices := make([]byte, 0, 2*len(d.entries))
			for i := range d.entries {
				indices = binary.LittleEndian.AppendUint16(indices, uint16(i))
			}
			f.send(zwpLinuxDmabufFeedbackV1TrancheFormatsEvent, indices)
			f.send(zwpLinuxDmabufFeedbackV1TrancheFlagsEvent, uint32(0))
			f.send(zwpLinuxDmabufFeedbackV1TrancheDoneEvent)
			f.send(zwpLinuxDmabufFeedbackV1DoneEvent)
		}
	}
	if version < 4 {
		seen := map[uint32]bool{}
		for _, e := range d.entries {
			r.send(zwpLinuxDmabufV1ModifierEvent, e.format, uint32(e.modifier>>32), uint32(e.modifier))
			if !seen[e.format] {
				seen[e.format] = true
				if version < 3 {
					r.send(zwpLinuxDmabufV1FormatEvent, e.format)
				}
			}
		}
	}
}

func (c *wlCompositor) newParams(r *wlResource) {
	type plane struct {
		fd             int
		offset, stride uint32
		modifier       uint64
	}
	var planes []plane
	used := false
	closeAll := func() {
		for _, p := range planes {
			unix.Close(p.fd)
		}
		planes = nil
	}
	// build makes the buffer, or reports why not.
	build := func(w, h int32, format uint32) (*wlBuffer, string) {
		if used {
			r.fail(zwpLinuxBufferParamsV1ErrorAlreadyUsed, "params already used")
		}
		used = true
		if len(planes) != 1 {
			return nil, "only single-plane dmabufs are taken"
		}
		p := planes[0]
		ok := false
		for _, e := range c.dmabufs.entries {
			if e.format == format && e.modifier == p.modifier {
				ok = true
			}
		}
		if !ok {
			return nil, "format " + strconv.FormatUint(uint64(format), 16) + " with that modifier isn't taken"
		}
		if w <= 0 || h <= 0 {
			return nil, "bad size"
		}
		planes = nil
		return &wlBuffer{w: w, h: h, format: format, fd: p.fd, offset: int32(p.offset), stride: int32(p.stride), modifier: p.modifier, refs: 1}, ""
	}
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case zwpLinuxBufferParamsV1Add:
			if used {
				unix.Close(a.fd(0))
				r.fail(zwpLinuxBufferParamsV1ErrorAlreadyUsed, "params already used")
			}
			planes = append(planes, plane{a.fd(0), a.uint(2), a.uint(3), uint64(a.uint(4))<<32 | uint64(a.uint(5))})
			if a.uint(1) != uint32(len(planes)-1) {
				r.fail(zwpLinuxBufferParamsV1ErrorPlaneIdx, "plane %d out of order", a.uint(1))
			}
		case zwpLinuxBufferParamsV1Create:
			b, why := build(a.int(0), a.int(1), a.uint(2))
			if b == nil {
				_ = why
				closeAll()
				r.send(zwpLinuxBufferParamsV1FailedEvent)
				return
			}
			br := r.c.add(0, wlInterfaces["wl_buffer"], 1)
			c.newBuffer(br, b)
			r.send(zwpLinuxBufferParamsV1CreatedEvent, wlNewID{br})
		case zwpLinuxBufferParamsV1CreateImmed:
			b, why := build(a.int(1), a.int(2), a.uint(3))
			if b == nil {
				closeAll()
				r.fail(zwpLinuxBufferParamsV1ErrorInvalidWlBuffer, "%s", why)
			}
			br := r.c.add(a.newID(0), wlInterfaces["wl_buffer"], 1)
			c.newBuffer(br, b)
		}
	}
	r.gone = closeAll
}

// Subsurfaces.

func (c *wlCompositor) bindSubcompositor(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_subcompositor"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != wlSubcompositorGetSubsurface {
			return
		}
		surf := as[*wlSurface](r, a.object(1))
		parent := as[*wlSurface](r, a.object(2))
		if surf.role != "" {
			r.fail(wlSubcompositorErrorBadSurface, "the surface has a role")
		}
		for p := parent; p != nil; {
			if p == surf {
				r.fail(wlSubcompositorErrorBadParent, "a surface can't be its own ancestor")
			}
			if p.sub == nil {
				break
			}
			p = p.sub.parent
		}
		sub := &wlSubsurface{surf: surf, parent: parent, sync: true}
		sub.r = r.child(a.newID(0), "wl_subsurface")
		surf.role, surf.sub = "subsurface", sub
		parent.above = append(parent.above, sub)
		sub.r.on = func(op uint16, a wlArgs) {
			switch op {
			case wlSubsurfaceSetPosition:
				sub.x, sub.y = a.int(0), a.int(1) // applied at once: near enough
			case wlSubsurfacePlaceAbove, wlSubsurfacePlaceBelow:
				sibling := as[*wlSurface](sub.r, a.object(0))
				if sub.parent == nil {
					return
				}
				p := sub.parent
				p.removeChild(sub)
				if sibling == p {
					if op == wlSubsurfacePlaceAbove {
						p.above = append([]*wlSubsurface{sub}, p.above...)
					} else {
						p.below = append(p.below, sub)
					}
					return
				}
				for _, list := range []*[]*wlSubsurface{&p.below, &p.above} {
					for i, x := range *list {
						if x.surf == sibling {
							if op == wlSubsurfacePlaceAbove {
								i++
							}
							*list = append((*list)[:i:i], append([]*wlSubsurface{sub}, (*list)[i:]...)...)
							return
						}
					}
				}
				p.above = append(p.above, sub) // not a sibling: on top
			case wlSubsurfaceSetSync:
				sub.sync = true
			case wlSubsurfaceSetDesync:
				sub.sync = false
				if !surf.synced() && surf.cached != nil {
					cached := surf.cached
					surf.cached = nil
					c.apply(surf, cached)
				}
			}
		}
		sub.r.gone = func() {
			if sub.parent != nil {
				sub.parent.removeChild(sub)
			}
			surf.sub = nil
			surf.role = ""
			c.unmap(surf)
		}
	}
}

// Outputs.

func (c *wlCompositor) bindOutput(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["wl_output"], version)
	r.send(wlOutputGeometryEvent, int32(0), int32(0), int32(0), int32(0), int32(wlOutputSubpixelUnknown), "graphics.gd", "Browser", int32(wlOutputTransformNormal))
	r.send(wlOutputModeEvent, uint32(wlOutputModeCurrent|wlOutputModePreferred), c.output.w, c.output.h, int32(60000))
	r.send(wlOutputScaleEvent, int32(1))
	r.send(wlOutputNameEvent, "gd-browser")
	r.send(wlOutputDescriptionEvent, "Godot's window")
	r.send(wlOutputDoneEvent)
}

// Windows and popups.

// bindDecorations tells windows that they're drawn without decorations
// (the compositor's to draw, and it draws none): a browser's window, then,
// is only its page.
func (c *wlCompositor) bindDecorations(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["zxdg_decoration_manager_v1"], version)
	r.on = func(op uint16, a wlArgs) {
		if op != zxdgDecorationManagerV1GetToplevelDecoration {
			return
		}
		xs := as[*wlXdgSurface](r, a.object(1))
		d := r.child(a.newID(0), "zxdg_toplevel_decoration_v1")
		configure := func() {
			d.send(zxdgToplevelDecorationV1ConfigureEvent, uint32(zxdgToplevelDecorationV1ModeServerSide))
			xs.r.send(xdgSurfaceConfigureEvent, c.s.nextSerial())
		}
		d.on = func(op uint16, a wlArgs) {
			if op == zxdgToplevelDecorationV1SetMode || op == zxdgToplevelDecorationV1UnsetMode {
				configure()
			}
		}
		configure()
	}
}

func (c *wlCompositor) bindWm(cl *wlClient, id, version uint32) {
	r := cl.add(id, wlInterfaces["xdg_wm_base"], version)
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case xdgWmBaseCreatePositioner:
			p := new(wlPositioner)
			pr := r.child(a.newID(0), "xdg_positioner")
			pr.data = p
			pr.on = func(op uint16, a wlArgs) {
				switch op {
				case xdgPositionerSetSize:
					p.w, p.h = a.int(0), a.int(1)
				case xdgPositionerSetAnchorRect:
					p.anchor = wlRect{a.int(0), a.int(1), a.int(2), a.int(3)}
				case xdgPositionerSetAnchor:
					p.anchorEdge = a.uint(0)
				case xdgPositionerSetGravity:
					p.gravity = a.uint(0)
				case xdgPositionerSetConstraintAdjustment:
					p.adjust = a.uint(0)
				case xdgPositionerSetOffset:
					p.offX, p.offY = a.int(0), a.int(1)
				}
			}
		case xdgWmBaseGetXdgSurface:
			surf := as[*wlSurface](r, a.object(1))
			if surf.role != "" && surf.role != "xdg" {
				r.fail(xdgWmBaseErrorRole, "the surface has a role")
			}
			xs := &wlXdgSurface{surf: surf}
			xs.r = r.child(a.newID(0), "xdg_surface")
			surf.role, surf.xdg = "xdg", xs
			c.newXdgSurface(xs)
		}
	}
}

func (c *wlCompositor) newXdgSurface(xs *wlXdgSurface) {
	r := xs.r
	r.on = func(op uint16, a wlArgs) {
		switch op {
		case xdgSurfaceGetToplevel:
			if xs.role != "" {
				r.fail(xdgSurfaceErrorAlreadyConstructed, "already a %s", xs.role)
			}
			xs.role = "toplevel"
			xs.top = r.child(a.newID(0), "xdg_toplevel")
			xs.top.data = xs
			xs.top.on = func(op uint16, a wlArgs) {
				switch op {
				case xdgToplevelSetTitle:
					c.titled(xs, a.str(0))
				case xdgToplevelSetFullscreen, xdgToplevelUnsetFullscreen:
					// A kiosk browser's window, without its UI: fullscreen in
					// the view.
					xs.full = op == xdgToplevelSetFullscreen
					c.configureToplevel(xs)
				}
			}
			xs.top.gone = func() { c.toplevelGone(xs) }
			c.configureToplevel(xs)
		case xdgSurfaceGetPopup:
			if xs.role != "" {
				r.fail(xdgSurfaceErrorAlreadyConstructed, "already a %s", xs.role)
			}
			var parent *wlXdgSurface
			if p := a.object(1); p != nil {
				parent = as[*wlXdgSurface](r, p)
			}
			pos := *as[*wlPositioner](r, a.object(2))
			xs.role = "popup"
			pop := &wlXdgPopup{xs: xs, parent: parent, place: pos}
			pop.r = r.child(a.newID(0), "xdg_popup")
			pop.r.data = pop
			xs.popup = pop
			if parent != nil {
				parent.popups = append(parent.popups, pop)
			}
			pop.r.on = func(op uint16, a wlArgs) {
				switch op {
				case xdgPopupGrab:
					pop.grab = true
				case xdgPopupReposition:
					pop.place = *as[*wlPositioner](pop.r, a.object(0))
					pop.r.send(xdgPopupRepositionedEvent, a.uint(1))
					c.configurePopup(pop)
				}
			}
			pop.r.gone = func() { c.popupGone(pop) }
			c.configurePopup(pop)
		case xdgSurfaceSetWindowGeometry:
			xs.geom = wlRect{a.int(0), a.int(1), a.int(2), a.int(3)}
			xs.hasGeom = xs.geom.w > 0 && xs.geom.h > 0
		}
	}
	r.gone = func() {
		if xs.surf.xdg == xs {
			xs.surf.xdg = nil
			xs.surf.role = ""
		}
	}
	r.data = xs
}

// titled matches a window to its view, by the title view_gtk.c gives it.
func (c *wlCompositor) titled(xs *wlXdgSurface, title string) {
	xs.title = title
	n, ok := strings.CutPrefix(title, "gd-browser-")
	if !ok || xs.view != nil {
		return
	}
	// The number, and whatever a browser adds after it (" - Chromium").
	digits := len(n) - len(strings.TrimLeft(n, "0123456789"))
	id, err := strconv.Atoi(n[:digits])
	if err != nil {
		return
	}
	v := c.view(id)
	if v.toplevel != nil && v.toplevel != xs {
		return
	}
	v.toplevel = xs
	xs.view = v
	c.configureToplevel(xs)
	c.seat.viewReady(v)
}

func (c *wlCompositor) toplevelGone(xs *wlXdgSurface) {
	if xs.view != nil && xs.view.toplevel == xs {
		xs.view.toplevel = nil
	}
	xs.view = nil
	c.unmap(xs.surf)
}

// configureToplevel sends a window its size (or 0, 0: its own choice),
// and tells it it's the active window.
func (c *wlCompositor) configureToplevel(xs *wlXdgSurface) {
	var w, h int32
	if xs.view != nil {
		w, h = xs.view.w, xs.view.h
	}
	states := binary.LittleEndian.AppendUint32(nil, xdgToplevelStateActivated)
	if xs.full {
		states = binary.LittleEndian.AppendUint32(states, xdgToplevelStateFullscreen)
	}
	xs.top.send(xdgToplevelConfigureEvent, w, h, states)
	xs.r.send(xdgSurfaceConfigureEvent, c.s.nextSerial())
}

// configurePopup places a popup as its positioner asks, then slides it
// into the view, where it can be seen.
func (c *wlCompositor) configurePopup(pop *wlXdgPopup) {
	p := pop.place
	ax, ay := p.anchor.x+p.anchor.w/2, p.anchor.y+p.anchor.h/2
	switch p.anchorEdge {
	case xdgPositionerAnchorLeft, xdgPositionerAnchorTopLeft, xdgPositionerAnchorBottomLeft:
		ax = p.anchor.x
	case xdgPositionerAnchorRight, xdgPositionerAnchorTopRight, xdgPositionerAnchorBottomRight:
		ax = p.anchor.x + p.anchor.w
	}
	switch p.anchorEdge {
	case xdgPositionerAnchorTop, xdgPositionerAnchorTopLeft, xdgPositionerAnchorTopRight:
		ay = p.anchor.y
	case xdgPositionerAnchorBottom, xdgPositionerAnchorBottomLeft, xdgPositionerAnchorBottomRight:
		ay = p.anchor.y + p.anchor.h
	}
	x, y := ax-p.w/2, ay-p.h/2
	switch p.gravity {
	case xdgPositionerGravityLeft, xdgPositionerGravityTopLeft, xdgPositionerGravityBottomLeft:
		x = ax - p.w
	case xdgPositionerGravityRight, xdgPositionerGravityTopRight, xdgPositionerGravityBottomRight:
		x = ax
	}
	switch p.gravity {
	case xdgPositionerGravityTop, xdgPositionerGravityTopLeft, xdgPositionerGravityTopRight:
		y = ay - p.h
	case xdgPositionerGravityBottom, xdgPositionerGravityBottomLeft, xdgPositionerGravityBottomRight:
		y = ay
	}
	x += p.offX
	y += p.offY
	// Into the view, where its window is known.
	if pop.parent != nil {
		if v := c.viewOf(pop.parent); v != nil && v.toplevel != nil {
			px, py := c.windowOrigin(pop.parent)
			vw, vh := c.windowSize(v.toplevel)
			if px+x+p.w > vw {
				x = vw - p.w - px
			}
			if py+y+p.h > vh {
				y = vh - p.h - py
			}
			if px+x < 0 {
				x = -px
			}
			if py+y < 0 {
				y = -py
			}
		}
	}
	pop.x, pop.y = x, y
	pop.r.send(xdgPopupConfigureEvent, x, y, p.w, p.h)
	pop.xs.r.send(xdgSurfaceConfigureEvent, c.s.nextSerial())
}

func (c *wlCompositor) popupGone(pop *wlXdgPopup) {
	if pop.parent != nil {
		for i, x := range pop.parent.popups {
			if x == pop {
				pop.parent.popups = append(pop.parent.popups[:i:i], pop.parent.popups[i+1:]...)
				break
			}
		}
	}
	for _, child := range pop.xs.popups {
		child.parent = nil
		child.r.send(xdgPopupPopupDoneEvent)
	}
	c.unmap(pop.xs.surf)
	c.seat.popupGone(pop)
}

// viewOf is the view an xdg surface is in, if any.
func (c *wlCompositor) viewOf(xs *wlXdgSurface) *wlView {
	for xs != nil {
		if xs.role == "toplevel" {
			return xs.view
		}
		if xs.popup == nil {
			return nil
		}
		xs = xs.popup.parent
	}
	return nil
}

// windowOrigin is where an xdg surface's window geometry is, in its view.
func (c *wlCompositor) windowOrigin(xs *wlXdgSurface) (x, y int32) {
	if xs.role == "popup" && xs.popup.parent != nil {
		px, py := c.windowOrigin(xs.popup.parent)
		return px + xs.popup.x, py + xs.popup.y
	}
	return 0, 0
}

// windowSize is a window's size: its geometry's, or its surface's.
func (c *wlCompositor) windowSize(xs *wlXdgSurface) (w, h int32) {
	if xs.hasGeom {
		return xs.geom.w, xs.geom.h
	}
	return xs.surf.w, xs.surf.h
}

// Godot's thread.

// wlLayer is a surface of a view's, where it is in the view's window (in
// its units), and its latest frame if it has drawn since it was last
// taken: a dmabuf to copy and then give back with frameDone, or pixels
// (RGBA) to give back with spareFrame.
type wlLayer struct {
	key        *wlSurface
	x, y, w, h int32
	dmabuf     *wlBuffer
	pixels     []byte
	pw, ph     int32
	opaque     bool
	part       [4]float64 // of the frame, that it shows
}

// frame is the view's surfaces, bottom first, and its window's size.
func (c *wlCompositor) frame(id int, layers []wlLayer) ([]wlLayer, int32, int32) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	layers = layers[:0]
	v := c.views[id]
	if v == nil || v.toplevel == nil || !v.toplevel.surf.mapped {
		return layers, 0, 0
	}
	for _, p := range c.placed(v, nil) {
		s := p.s
		l := wlLayer{key: s, x: p.x, y: p.y, w: s.w, h: s.h, part: s.part}
		if s.dmabuf != nil {
			l.dmabuf = s.dmabuf
			l.opaque = s.dmabuf.format == drmFormatXRGB8888
			s.dmabuf = nil
		} else if s.pixels != nil {
			l.pixels, l.pw, l.ph = s.pixels, s.pw, s.ph
			s.pixels = nil
		}
		layers = append(layers, l)
	}
	top := v.toplevel
	w, h := c.windowSize(top)
	return layers, w, h
}

// frameDone gives back a dmabuf that Godot has copied.
func (c *wlCompositor) frameDone(b *wlBuffer) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	b.release()
	b.unref()
}

// spareFrame gives back pixels that Godot has copied.
func (c *wlCompositor) spareFrame(pix []byte) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if len(c.spare) < 8 {
		c.spare = append(c.spare, pix)
	}
}

// tick lets clients draw their next frame, once a Godot frame: those of
// views not shown wait until they are.
func (c *wlCompositor) tick() {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if len(c.frames) == 0 {
		return
	}
	now := c.s.now()
	waiting := c.frames[:0]
	for _, cb := range c.frames {
		if cb.dead {
			continue
		}
		if s, ok := cb.data.(*wlSurface); ok {
			if v := c.surfaceView(s); v != nil && !v.shown {
				waiting = append(waiting, cb)
				continue
			}
		}
		cb.send(wlCallbackDoneEvent, now)
	}
	c.frames = waiting
}

// surfaceView is the view a surface is in, if any.
func (c *wlCompositor) surfaceView(s *wlSurface) *wlView {
	for s != nil {
		if s.sub != nil {
			s = s.sub.parent
			continue
		}
		if s.xdg != nil {
			return c.viewOf(s.xdg)
		}
		return nil
	}
	return nil
}

// configure sets the size of the view's window, in its units.
// hasWindow reports whether view id's window has drawn.
func (c *wlCompositor) hasWindow(id int) bool {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	v := c.views[id]
	return v != nil && v.toplevel != nil && v.toplevel.surf.mapped
}

func (c *wlCompositor) configure(id int, w, h int32) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	v := c.view(id)
	if v.w == w && v.h == h {
		return
	}
	v.w, v.h = w, h
	if v.toplevel != nil {
		c.configureToplevel(v.toplevel)
	}
}

// show lets the view's window draw, or stops it.
func (c *wlCompositor) show(id int, shown bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.view(id).shown = shown
}

// forget drops a view that's closed.
func (c *wlCompositor) forget(id int) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if v := c.views[id]; v != nil {
		if v.toplevel != nil {
			v.toplevel.view = nil
		}
		delete(c.views, id)
	}
}
