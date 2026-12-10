//go:build godot && thasm && !precision_double

package gdunsafe

import (
	"unsafe"

	"graphics.gd/internal/callerpc"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// ringDrained is whether the engine makes the main thread's buffered
// calls as a callback returns to it (never, here).
const ringDrained = false

// gd_method_send makes a call that has no result: at once on the main
// thread and on the engine's threads (a call costs little here, there is
// nothing to save by holding it back), and from a goroutine of the
// program's own in the ring that the main thread drains.
func gd_method_send(method, object word, shape Shape, args unsafe.Pointer) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		ring.Threads.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	gd_method_call_now(method, object, shape, args, nil)
}

// armVirtualEntry is for a program of the machine's own instructions.
func armVirtualEntry() {}
