//go:build linux && !android

package Browser

//go:generate go run ./internal/wlgen -o wayland_protocol.go /usr/share/wayland/wayland.xml /usr/share/wayland-protocols/stable/xdg-shell/xdg-shell.xml /usr/share/wayland-protocols/stable/linux-dmabuf/linux-dmabuf-v1.xml /usr/share/wayland-protocols/unstable/xdg-decoration/xdg-decoration-unstable-v1.xml

// The Browser's Wayland compositor, on Wayland: the display that GTK (and
// WebKit, from its own processes) shows pages on, so that Godot can draw
// them (see wl_compositor.go). This file is the protocol's wire: Unix
// socket connections, whose messages are 32-bit words (an object, then
// the message's size and opcode, then its arguments), with file
// descriptors passed beside them.

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// wlInterface is a protocol interface, as wayland_protocol.go has it.
type wlInterface struct {
	name     string
	version  int
	requests []wlMessage
	events   []wlMessage
}

// wlMessage is a request or an event: its signature (see internal/wlgen),
// the interface version it came in, and whether it destroys its object.
type wlMessage struct {
	name       string
	sig        string
	since      int
	destructor bool
}

// serverIDs are the ids the server picks for the objects it makes.
const serverIDs = 0xff000000

// wlServer is a compositor's display: its socket, clients and globals.
// Its state is guarded by mu, which request handlers run under.
type wlServer struct {
	mu       sync.Mutex
	listener *net.UnixListener
	path     string
	clients  map[*wlClient]bool
	globals  []*wlGlobal
	serial   uint32
	start    time.Time
	closed   bool

	comp wlCompositor // the compositor's state (wl_compositor.go)
}

// wlGlobal is an object of the display's that clients bind to, through
// the registry.
type wlGlobal struct {
	name    uint32
	iface   *wlInterface
	version uint32
	bind    func(c *wlClient, id, version uint32)
}

// wlClient is a connection.
type wlClient struct {
	s       *wlServer
	conn    *net.UnixConn
	objects map[uint32]*wlResource
	zombies map[uint32]*wlInterface // destroyed by the server: the client may not know yet
	fds     []int                   // received, not yet taken by a message
	nextID  uint32
	dead    bool

	outMu   sync.Mutex
	outCond *sync.Cond
	out     []wlOut
	closing bool
}

// wlOut is a message to send, with the file descriptors it carries
// (ours: closed once sent).
type wlOut struct {
	data []byte
	fds  []int
}

// wlResource is an object of a client's.
type wlResource struct {
	c       *wlClient
	id      uint32
	iface   *wlInterface
	version uint32
	dead    bool
	// on handles the object's requests, other than destructors that need
	// no handling, under the server's lock.
	on func(op uint16, a wlArgs)
	// gone is called once the object is destroyed (by a request, or as its
	// client goes), under the server's lock.
	gone func()
	data any
}

// wlArg is a request's argument.
type wlArg struct {
	u   uint32 // int, uint, fixed (as sent), object or new_id
	s   string
	a   []byte
	fd  int
	obj *wlResource
	// N (a new_id of any interface): which, and at which version.
	iface   string
	version uint32
}

// wlArgs are a request's arguments, in order.
type wlArgs []wlArg

func (a wlArgs) uint(i int) uint32        { return a[i].u }
func (a wlArgs) int(i int) int32          { return int32(a[i].u) }
func (a wlArgs) fixed(i int) float64      { return float64(int32(a[i].u)) / 256 }
func (a wlArgs) str(i int) string         { return a[i].s }
func (a wlArgs) array(i int) []byte       { return a[i].a }
func (a wlArgs) fd(i int) int             { return a[i].fd }
func (a wlArgs) object(i int) *wlResource { return a[i].obj }
func (a wlArgs) newID(i int) uint32       { return a[i].u }

// wlError is a protocol error: the client is told, then disconnected.
type wlError struct {
	obj  *wlResource
	code uint32
	msg  string
}

func (e *wlError) Error() string { return e.msg }

// as is an object argument's server-side state, which a request of r's
// expects to be a T: a protocol error if it's another interface's.
func as[T any](r *wlResource, obj *wlResource) T {
	v, ok := obj.data.(T)
	if !ok {
		r.fail(wlDisplayErrorInvalidObject, "%s@%d is the wrong kind of object", obj.iface.name, obj.id)
	}
	return v
}

// fail raises a protocol error on r, from a request handler.
func (r *wlResource) fail(code uint32, format string, args ...any) {
	panic(&wlError{r, code, fmt.Sprintf(format, args...)})
}

// wlRuntimeDir is where the display's socket goes.
func wlRuntimeDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return os.TempDir()
}

// newWlServer listens on a socket by the name, in XDG_RUNTIME_DIR.
func newWlServer(name string) (*wlServer, error) {
	dir := wlRuntimeDir()
	removeStaleSockets(dir)
	path := filepath.Join(dir, name)
	os.Remove(path)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	listener.SetUnlinkOnClose(true)
	s := &wlServer{listener: listener, path: path, clients: make(map[*wlClient]bool), start: time.Now()}
	s.comp.init(s)
	return s, nil
}

// removeStaleSockets removes the sockets of programs that have exited
// without removing theirs.
func removeStaleSockets(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		pid, ok := strings.CutPrefix(e.Name(), "gd-browser-")
		if !ok {
			continue
		}
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		if _, err := os.Stat("/proc/" + pid); err == nil {
			continue // still running
		}
		os.Remove(filepath.Join(dir, e.Name()))
	}
}

// serve accepts clients until the server is closed.
func (s *wlServer) serve() {
	for {
		conn, err := s.listener.AcceptUnix()
		if err != nil {
			return
		}
		s.connect(conn)
	}
}

// connect serves a client on conn.
func (s *wlServer) connect(conn *net.UnixConn) *wlClient {
	c := &wlClient{s: s, conn: conn, objects: make(map[uint32]*wlResource), zombies: make(map[uint32]*wlInterface), nextID: serverIDs}
	c.outCond = sync.NewCond(&c.outMu)
	s.mu.Lock()
	s.clients[c] = true
	display := c.add(1, wlInterfaces["wl_display"], 1)
	display.on = func(op uint16, a wlArgs) { s.displayRequest(c, op, a) }
	s.mu.Unlock()
	go c.write()
	go c.read()
	return c
}

func (s *wlServer) close() {
	s.mu.Lock()
	s.closed = true
	clients := make([]*wlClient, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.Unlock()
	s.listener.Close()
	for _, c := range clients {
		c.conn.Close()
	}
}

// nextSerial is a serial for an event, under the lock.
func (s *wlServer) nextSerial() uint32 {
	s.serial++
	return s.serial
}

// now is the time for events, in milliseconds.
func (s *wlServer) now() uint32 { return uint32(time.Since(s.start).Milliseconds()) }

// global adds a global, under the lock (before any client binds).
func (s *wlServer) global(name string, version uint32, bind func(c *wlClient, id, version uint32)) {
	iface := wlInterfaces[name]
	if iface == nil || int(version) > iface.version {
		panic("Browser: no " + name + " of version " + strconv.Itoa(int(version)))
	}
	s.globals = append(s.globals, &wlGlobal{name: uint32(len(s.globals) + 1), iface: iface, version: version, bind: bind})
}

func (s *wlServer) displayRequest(c *wlClient, op uint16, a wlArgs) {
	display := c.objects[1]
	switch op {
	case wlDisplaySync:
		cb := c.add(a.newID(0), wlInterfaces["wl_callback"], 1)
		cb.send(wlCallbackDoneEvent, s.serial)
		cb.destroy()
	case wlDisplayGetRegistry:
		registry := c.add(a.newID(0), wlInterfaces["wl_registry"], 1)
		registry.on = func(op uint16, a wlArgs) {
			if op != wlRegistryBind {
				return
			}
			name := a.uint(0)
			if name == 0 || int(name) > len(s.globals) {
				registry.fail(wlDisplayErrorInvalidObject, "no global %d", name)
			}
			g := s.globals[name-1]
			if a[1].iface != g.iface.name || a[1].version == 0 || a[1].version > g.version {
				registry.fail(wlDisplayErrorInvalidObject, "global %d is %s v%d, not %s v%d", name, g.iface.name, g.version, a[1].iface, a[1].version)
			}
			g.bind(c, a[1].u, a[1].version)
		}
		for _, g := range s.globals {
			registry.send(wlRegistryGlobalEvent, g.name, g.iface.name, g.version)
		}
	default:
		display.fail(wlDisplayErrorInvalidMethod, "wl_display has no request %d", op)
	}
}

// add makes a client's object, under the lock: id is the client's (from
// a new_id), or 0 for one of the server's.
func (c *wlClient) add(id uint32, iface *wlInterface, version uint32) *wlResource {
	if id == 0 {
		id = c.nextID
		c.nextID++
	} else if id >= serverIDs {
		panic(&wlError{c.objects[1], wlDisplayErrorInvalidObject, fmt.Sprintf("new id %d is the server's", id)})
	}
	if old, ok := c.objects[id]; ok && !old.dead {
		panic(&wlError{c.objects[1], wlDisplayErrorInvalidObject, fmt.Sprintf("id %d is in use", id)})
	}
	r := &wlResource{c: c, id: id, iface: iface, version: version}
	c.objects[id] = r
	delete(c.zombies, id)
	return r
}

// child makes an object for a new_id of r's request, of r's version.
func (r *wlResource) child(id uint32, iface string) *wlResource {
	return r.c.add(id, wlInterfaces[iface], r.version)
}

// destroy destroys r, under the lock: the client is told it may reuse a
// client's id.
func (r *wlResource) destroy() {
	if r.dead {
		return
	}
	r.dead = true
	delete(r.c.objects, r.id)
	if !r.c.dead {
		r.c.zombies[r.id] = r.iface
		if r.id < serverIDs {
			r.c.objects[1].send(wlDisplayDeleteIdEvent, r.id)
		}
	}
	if r.gone != nil {
		r.gone()
	}
}

// wlFD is a file descriptor to send in an event: the server's own, which
// stays open (a copy is sent).
type wlFD int

// wlNewID is an object the server made, sent as a new_id.
type wlNewID struct{ r *wlResource }

// send sends r's event op, under the lock, if r's version has it. The
// arguments are uint32 (uint), int32 (int), float64 (fixed), string,
// *wlResource (object, or null), wlNewID, []byte (array) and wlFD.
func (r *wlResource) send(op uint16, args ...any) {
	if r.dead || r.c.dead || int(op) >= len(r.iface.events) {
		return
	}
	m := r.iface.events[op]
	if uint32(m.since) > r.version {
		return
	}
	data := make([]byte, 8, 32)
	var fds []int
	put := func(v uint32) { data = binary.LittleEndian.AppendUint32(data, v) }
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			put(v)
		case int32:
			put(uint32(v))
		case int:
			put(uint32(int32(v)))
		case float64:
			put(uint32(int32(math.Round(v * 256))))
		case string:
			put(uint32(len(v) + 1))
			data = append(data, v...)
			data = append(data, 0)
			for len(data)%4 != 0 {
				data = append(data, 0)
			}
		case *wlResource:
			if v == nil {
				put(0)
			} else {
				put(v.id)
			}
		case wlNewID:
			put(v.r.id)
		case []byte:
			put(uint32(len(v)))
			data = append(data, v...)
			for len(data)%4 != 0 {
				data = append(data, 0)
			}
		case wlFD:
			fd, err := unix.FcntlInt(uintptr(v), unix.F_DUPFD_CLOEXEC, 0)
			if err != nil {
				return
			}
			fds = append(fds, fd) // fds take no space in the message
		default:
			panic(fmt.Sprintf("Browser: can't send %T", arg))
		}
	}
	binary.LittleEndian.PutUint32(data[0:], r.id)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data))<<16|uint32(op))
	r.c.queue(wlOut{data: data, fds: fds})
	if m.destructor {
		r.destroy()
	}
}

func (c *wlClient) queue(out wlOut) {
	c.outMu.Lock()
	if c.closing {
		c.outMu.Unlock()
		for _, fd := range out.fds {
			unix.Close(fd)
		}
		return
	}
	c.out = append(c.out, out)
	c.outMu.Unlock()
	c.outCond.Signal()
}

// write sends the client's messages, as they're queued: never under the
// server's lock, so that a client that's slow to read can't stall it.
func (c *wlClient) write() {
	for {
		c.outMu.Lock()
		for len(c.out) == 0 && !c.closing {
			c.outCond.Wait()
		}
		if len(c.out) == 0 {
			c.outMu.Unlock()
			c.conn.Close()
			return
		}
		batch := c.out
		c.out = nil
		c.outMu.Unlock()
		// Messages are sent together, but no more than 28 fds at a time
		// (as libwayland's clients take them), each with its message.
		for len(batch) > 0 {
			var data []byte
			var fds []int
			n := 0
			for ; n < len(batch); n++ {
				if len(fds)+len(batch[n].fds) > 28 && n > 0 {
					break
				}
				data = append(data, batch[n].data...)
				fds = append(fds, batch[n].fds...)
			}
			batch = batch[n:]
			err := c.send(data, fds)
			for _, fd := range fds {
				unix.Close(fd)
			}
			if err != nil {
				c.conn.Close()
				for _, out := range batch {
					for _, fd := range out.fds {
						unix.Close(fd)
					}
				}
				c.outMu.Lock()
				c.closing = true
				for _, out := range c.out {
					for _, fd := range out.fds {
						unix.Close(fd)
					}
				}
				c.out = nil
				c.outMu.Unlock()
				return
			}
		}
	}
}

func (c *wlClient) send(data []byte, fds []int) error {
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	for len(data) > 0 {
		n, _, err := c.conn.WriteMsgUnix(data, oob, nil)
		if err != nil {
			return err
		}
		data = data[n:]
		oob = nil
	}
	return nil
}

// read reads and handles the client's requests until it goes.
func (c *wlClient) read() {
	defer c.disconnect()
	buf := make([]byte, 0, 1<<16)
	in := make([]byte, 1<<16)
	oob := make([]byte, unix.CmsgSpace(253*4))
	for {
		n, oobn, _, _, err := c.conn.ReadMsgUnix(in, oob)
		if oobn > 0 {
			if msgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil {
				for i := range msgs {
					if fds, err := unix.ParseUnixRights(&msgs[i]); err == nil {
						c.fds = append(c.fds, fds...)
					}
				}
			}
		}
		if n == 0 || err != nil {
			return
		}
		buf = append(buf, in[:n]...)
		for len(buf) >= 8 {
			size := int(binary.LittleEndian.Uint32(buf[4:]) >> 16)
			if size < 8 || size%4 != 0 {
				return
			}
			if len(buf) < size {
				break
			}
			if !c.handle(buf[:size]) {
				return
			}
			buf = buf[:copy(buf, buf[size:])]
		}
	}
}

// handle handles a request, under the lock, or reports that the client
// was disconnected for it.
func (c *wlClient) handle(msg []byte) (ok bool) {
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if e := recover(); e != nil {
			err, isErr := e.(*wlError)
			if !isErr { // a bug of ours: the client goes, not the program
				fmt.Fprintf(os.Stderr, "Browser: the compositor failed a request: %v\n%s", e, debug.Stack())
				err = &wlError{nil, wlDisplayErrorImplementation, fmt.Sprint(e)}
			}
			obj := err.obj
			if obj == nil {
				obj = c.objects[1]
			}
			c.objects[1].send(wlDisplayErrorEvent, obj, err.code, err.msg)
			ok = false
		}
	}()
	id := binary.LittleEndian.Uint32(msg)
	op := uint16(binary.LittleEndian.Uint32(msg[4:]))
	r := c.objects[id]
	if r == nil {
		// An object the server destroyed, which the client hadn't heard
		// of yet: its requests are ignored, but their fds taken.
		if iface := c.zombies[id]; iface != nil && int(op) < len(iface.requests) {
			for _, a := range c.parse(&wlResource{c: c, id: id, iface: iface, dead: true}, iface.requests[op], msg[8:]) {
				if strings.Contains(iface.requests[op].sig, "h") && a.fd > 0 {
					unix.Close(a.fd)
				}
			}
			return true
		}
		panic(&wlError{nil, wlDisplayErrorInvalidObject, fmt.Sprintf("no object %d", id)})
	}
	if int(op) >= len(r.iface.requests) {
		r.fail(wlDisplayErrorInvalidMethod, "%s has no request %d", r.iface.name, op)
	}
	m := r.iface.requests[op]
	if uint32(m.since) > r.version {
		r.fail(wlDisplayErrorInvalidMethod, "%s.%s needs version %d", r.iface.name, m.name, m.since)
	}
	args := c.parse(r, m, msg[8:])
	if r.on != nil {
		r.on(op, args)
	}
	if m.destructor {
		r.destroy()
	}
	return true
}

// parse reads a request's arguments, as its signature has them.
func (c *wlClient) parse(r *wlResource, m wlMessage, body []byte) wlArgs {
	var args wlArgs
	word := func() uint32 {
		if len(body) < 4 {
			r.fail(wlDisplayErrorInvalidMethod, "%s.%s is too short", r.iface.name, m.name)
		}
		v := binary.LittleEndian.Uint32(body)
		body = body[4:]
		return v
	}
	bytes := func() []byte {
		n := int(word())
		padded := (n + 3) &^ 3
		if padded > len(body) {
			r.fail(wlDisplayErrorInvalidMethod, "%s.%s is too short", r.iface.name, m.name)
		}
		b := body[:n:n]
		body = body[padded:]
		return b
	}
	str := func(nullable bool) string {
		b := bytes()
		if len(b) == 0 {
			if !nullable {
				r.fail(wlDisplayErrorInvalidMethod, "%s.%s: a null string", r.iface.name, m.name)
			}
			return ""
		}
		return string(b[:len(b)-1])
	}
	nullable := false
	for _, ch := range m.sig {
		if ch == '?' {
			nullable = true
			continue
		}
		var a wlArg
		switch ch {
		case 'i', 'u', 'f':
			a.u = word()
		case 's':
			a.s = str(nullable)
		case 'a':
			a.a = append([]byte(nil), bytes()...)
		case 'h':
			a.fd = -1
			if len(c.fds) == 0 {
				r.fail(wlDisplayErrorInvalidMethod, "%s.%s: no fd sent", r.iface.name, m.name)
			}
			a.fd = c.fds[0]
			c.fds = c.fds[1:]
		case 'o':
			a.u = word()
			if a.u != 0 {
				a.obj = c.objects[a.u]
				if a.obj == nil || a.obj.dead {
					r.fail(wlDisplayErrorInvalidObject, "%s.%s: no object %d", r.iface.name, m.name, a.u)
				}
			} else if !nullable {
				r.fail(wlDisplayErrorInvalidObject, "%s.%s: a null object", r.iface.name, m.name)
			}
		case 'n':
			a.u = word()
		case 'N':
			a.iface = str(false)
			a.version = word()
			a.u = word()
		}
		args = append(args, a)
		nullable = false
	}
	return args
}

// disconnect destroys a client's objects as it goes.
func (c *wlClient) disconnect() {
	s := c.s
	s.mu.Lock()
	c.dead = true
	delete(s.clients, c)
	for _, r := range c.objects {
		if !r.dead {
			r.dead = true
			if r.gone != nil {
				r.gone()
			}
		}
	}
	c.objects = nil
	for _, fd := range c.fds {
		unix.Close(fd)
	}
	c.fds = nil
	s.mu.Unlock()
	c.outMu.Lock()
	c.closing = true
	c.outMu.Unlock()
	c.outCond.Signal()
}
