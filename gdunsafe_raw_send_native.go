//go:build godot && !thasm && !precision_double

package gdunsafe

import (
	"unsafe"

	"graphics.gd/internal/callerpc"
	"graphics.gd/internal/fastcb"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// A call of the engine leaves Go's scheduler and comes back to it here
// (a program of the machine's own instructions), which costs more than the
// method that is called does: the calls that have no result are kept in
// the main thread's ring, which the engine's side empties, in one go, as
// the callback that they were made in returns to it (gd_ring_adopt), or
// that is emptied before a call whose result is wanted.

//gd:unsafe gd_ring_flush
//go:noescape
func raw_ring_flush(entries unsafe.Pointer, tail, head uint32)

//gd:unsafe gd_ring_adopt
//go:noescape
func raw_ring_adopt(ring unsafe.Pointer)

// ringDrained is whether the engine's side has the main thread's ring.
var ringDrained bool

func init() {
	ring.FlushFunc = func(entries unsafe.Pointer, tail, head uint32) {
		threadcheck.EnterCall()
		raw_ring_flush(entries, tail, head)
		threadcheck.LeaveCall()
	}
}

// gd_method_send makes a call that has no result, which is buffered: on
// the main thread in the ring that one call of the engine empties, from a
// goroutine of the program's own in the ring that the main thread drains.
func gd_method_send(method, object word, shape Shape, args unsafe.Pointer) {
	if threadcheck.Main() {
		if !ringDrained {
			ringDrained = true
			raw_ring_adopt(unsafe.Pointer(&ring.Main))
		}
		ring.Main.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	if !threadcheck.Engine() {
		ring.Threads.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	gd_method_call_now(method, object, shape, args, nil)
}

//gd:unsafe gd_virtual_stock
func raw_virtual_stock() uintptr

//gd:unsafe gd_virtual_entry
func raw_virtual_entry(entry uintptr)

// armVirtualEntry has the engine's side call a virtual function that the
// extension has by id through the runtime's own entry for it (compiler.gd's
// runtime.fastcbentry), which is in Go, on the main thread, with nothing
// before it but a change of stack while the engine's calls are resident
// there (startup's frames), and is the stock callback otherwise.
func armVirtualEntry() {
	if virtualByID == nil {
		return
	}
	fastcb.ArmEntry(func(instance, function, result, args uintptr) {
		virtualByID(instance, function, PointerTo[Pointer](args), MutablePointer(result))
		if ring.Threads.Pending() {
			ring.Threads.Flush()
		}
	}, unsafe.Pointer(raw_virtual_stock()), raw_virtual_entry)
}
