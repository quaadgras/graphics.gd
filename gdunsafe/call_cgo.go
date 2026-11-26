//go:build cgo && !wasm

package gdunsafe

import (
	"unsafe"

	"graphics.gd/internal/callerpc"
	"graphics.gd/internal/fastcb"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// ShapedCall calls a method of obj with the arguments at args, packed as
// shape says, and returns its result, which the caller knows to be a T: use
// struct{} for a method with no result. It is [Object.ShapedCall] for a
// result whose type is known where the call is written, which costs less:
// nothing about the result is worked out as the program runs.
//
// The rules of [Object.ShapedCall] apply: a call with no result may be held
// back, and a goroutine that is on neither the main thread nor one of the
// engine's has the main thread make the call.
func ShapedCall[T any](obj Object, method Method, shape Shape, args unsafe.Pointer) T {
	var result T
	if unsafe.Sizeof(result) == 0 {
		if threadcheck.Main() {
			ring.Main.Buffer(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc())
			return result
		}
		if !threadcheck.Engine() {
			ring.Threads.Buffer(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc())
			return result
		}
		method_call_8(method.raw, obj.raw, shape, args)
		return result
	}
	if threadcheck.Main() {
		if ring.Main.Pending() {
			ring.Main.Flush()
		}
		if fastcb.Resident() && callDepth < len(callPacks) {
			if n := shape.SizeArguments(); n <= len(callPacks[0].args) && unsafe.Sizeof(result) <= maxResult {
				// residentCall, written out: this is the way nearly every
				// call with a result goes, and it is too large to be
				// inlined.
				p := &callPacks[callDepth]
				callDepth++
				p.object = obj.raw
				p.method = method.raw
				p.shape = uint64(shape)
				if n > 0 && args != nil {
					copy(p.args[:n], unsafe.Slice((*byte)(args), n))
				}
				fastcb.CallC(residentCallAddr, unsafe.Pointer(p))
				callDepth--
				return *(*T)(unsafe.Pointer(&p.result))
			}
		}
	} else if !threadcheck.Engine() {
		ring.Threads.Call(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc(), unsafe.Pointer(&result), unsafe.Sizeof(result))
		return result
	}
	return crossingCall[T](obj.raw, method.raw, shape, args)
}

// ShapedCallNow is [ShapedCall] on the calling thread and at once, whatever
// thread that is and whatever calls are being held back: for the methods
// the engine itself guards against concurrent use.
func ShapedCallNow[T any](obj Object, method Method, shape Shape, args unsafe.Pointer) T {
	if threadcheck.Main() && fastcb.Resident() && callDepth < len(callPacks) {
		if n := shape.SizeArguments(); n <= len(callPacks[0].args) {
			return residentCall[T](obj.raw, method.raw, shape, n, args)
		}
	}
	return crossingCall[T](obj.raw, method.raw, shape, args)
}

// residentCall crosses without leaving Go's scheduler, which the main
// thread can while it is resident. The call is staged in a pack: the engine
// holds pointers to the arguments and the result while Go code the method
// runs can move this goroutine's stack.
func residentCall[T any](object, method uintptr, shape Shape, n int, args unsafe.Pointer) T {
	p := &callPacks[callDepth]
	callDepth++
	p.object = object
	p.method = method
	p.shape = uint64(shape)
	if n > 0 && args != nil {
		copy(p.args[:n], unsafe.Slice((*byte)(args), n))
	}
	fastcb.CallC(residentCallAddr, unsafe.Pointer(p))
	callDepth--
	var result T
	if unsafe.Sizeof(result) > maxResult {
		panic("gdunsafe: result too large")
	}
	if unsafe.Sizeof(result) > 0 {
		result = *(*T)(unsafe.Pointer(&p.result))
	}
	return result
}

// crossingCall crosses through cgo, with the result coming back by value.
func crossingCall[T any](object, method uintptr, shape Shape, args unsafe.Pointer) T {
	var result T
	switch {
	case unsafe.Sizeof(result) <= 8:
		r := method_call_8(method, object, shape, args)
		if unsafe.Sizeof(result) > 0 {
			result = *(*T)(unsafe.Pointer(&r))
		}
	case unsafe.Sizeof(result) <= maxResult:
		r := method_call_any(method, object, shape, args)
		result = *(*T)(unsafe.Pointer(&r))
	default:
		panic("gdunsafe: result too large")
	}
	return result
}
