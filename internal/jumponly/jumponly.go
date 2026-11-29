//go:build go1.26 && (amd64 || arm64) && !O0

package jumponly

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// PtrcallFn holds the address of gdextension_object_method_bind_ptrcall,
// set during engine CORE-level init.
var PtrcallFn uintptr

// Call invokes a trivial Godot method via a direct assembly trampoline,
// bypassing cgo and the ring buffer. The method must have zero function
// calls in its C++ body (field reads/writes only).
//
// Call has the same signature as gdunsafe.Object.CallShaped, with the
// object as its first argument.
func Call[T gdunsafe.Returnable](object gdunsafe.Object, method gdunsafe.Method, shape gdunsafe.Shape, args unsafe.Pointer) T {
	// Off the main thread, defer to gdunsafe: engine-owned threads make the
	// call directly, user goroutines are routed through the cross-thread
	// dispatch ring so they observe their own queued writes in order.
	if !threadcheck.Main() {
		return object.CallShaped[T](method, shape, args)
	}
	var result T
	// Flush any pending ring buffer entries to maintain ordering.
	if threadcheck.Main() && ring.Main.Pending() {
		if unsafe.Sizeof(result) > 0 {
			ring.Main.Flush()
		} else {
			return object.CallShaped[T](method, shape, args)
		}
	}
	argptr := args
	// Decode shape to build the ptrcall args pointer array.
	var ptrs [16]unsafe.Pointer
	offset := uintptr(0)
	for i := 1; i < 16; i++ {
		code := gdextension.Shape((uint64(shape) >> (i * 4)) & 0xF)
		if code == gdextension.ShapeEmpty {
			break
		}
		align := uintptr(code.Alignment())
		offset = (offset + align - 1) &^ (align - 1)
		ptrs[i-1] = unsafe.Add(argptr, offset)
		offset += uintptr(code.SizeResult())
	}
	call(uintptr(gdcast.MethodWord(method)), uintptr(gdcast.ObjectWord(object)), unsafe.Pointer(&ptrs[0]), unsafe.Pointer(&result))
	return result
}

// call is the assembly trampoline that directly CALLs the ptrcall function
// pointer on the goroutine stack.
//
//go:nosplit
//go:noescape
func call(method, obj uintptr, args, ret unsafe.Pointer)
