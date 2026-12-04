//go:build cpp && !precision_double

package gdunsafe

// Calls of the engine's methods in the cpp build, and which thread makes them.

import (
	"reflect"
	"slices"
	"unsafe"

	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// elsewhere reports whether the caller is a goroutine of the program's own,
// which is to have the main thread make its calls: the engine has its methods
// called by its own threads only.
func elsewhere() bool { return !threadcheck.Main() && !threadcheck.Engine() }

//go:linkname thread_is_engines github.com/splizard/godot.c_gd_thread_is_engines
func thread_is_engines() uint8

func init() {
	threadcheck.IsMain = gd_thread_is_main
	threadcheck.IsEngine = func() bool { return thread_is_engines() != 0 }
}

func gd_object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	if elsewhere() {
		args := slices.Clone(args)
		var r struct {
			result Variant
			err    Error
		}
		ring.Threads.Run(func() { object_call(method, object, args, &r.result, &r.err) })
		*result, *err = r.result, r.err
		return
	}
	object_call(method, object, args, result, err)
}

func object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	method_call(method, object, frame, count, result, err)
}

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: use
// struct{} for a method with no result.
//
// A goroutine that is neither the main thread nor one of the engine's has the
// main thread make the call, in the order of its calls, and waits for it if
// there is a result.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	values := boxedArguments(shape, 1, args, func(i int32) uint32 { return method_get_argument(method.raw, i) })
	if elsewhere() {
		if _, ok := any(result).(struct{}); ok {
			id := obj.ID()
			ring.Threads.Defer(func() {
				if id.Object() == obj {
					callBoxed[T](obj, method, values)
				}
			})
			return result
		}
		ring.Threads.Run(func() { result = callBoxed[T](obj, method, values) })
		return result
	}
	return callBoxed[T](obj, method, values)
}

// callBoxed makes a call of CallShaped's, and lets go of its arguments.
func callBoxed[T Returnable](obj Object, method Method, values []Variant) (result T) {
	var v Variant
	var err Error
	object_call(method.raw, obj.raw, values, &v, &err)
	checkCall("a method", err)
	release(values)
	switch r := any(&result).(type) {
	case *struct{}:
		variant_destroy(&v)
	case *Variant:
		*r = v
	case *Object:
		r.raw = variant_to_object(&v)
		if gd_object_id(r.raw)>>63 != 0 {
			refcounted_reference(r.raw) // the variant's own is let go of
		}
		variant_destroy(&v)
	default:
		unboxed(uint32(typeOf(reflect.TypeFor[T]())), &v, unsafe.Pointer(&result))
	}
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use: the caller makes the call, at once.
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) T {
	return callBoxed[T](obj, method, boxedArguments(shape, 1, args, func(i int32) uint32 { return method_get_argument(method.raw, i) }))
}
