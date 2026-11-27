//go:build (cgo && !(gd && wasm)) || wasip1

package noescape

import (
	"sync/atomic"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// Call calls a method of an engine class: see [gdunsafe.ShapedCall], which
// buffers the call or routes it to the right thread. This has to stay small
// enough to be inlined where the call is written (a nil args has a nil
// pointer already).
func Call[T any](object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	return gdunsafe.ShapedCall[T](gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(shape), (*eface)(unsafe.Pointer(&args)).data)
}

// CallThreadSafe is like Call, for methods of the engine singletons that the
// engine guards internally against concurrent access (see
// gdfunc.ThreadSafeSingletons): goroutines cross into the engine directly
// instead of queueing for the main thread. On the main thread it behaves
// exactly like Call, preserving command-buffer ordering.
func CallThreadSafe[T any](object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	if threadcheck.Main() {
		return Call[T](object, method, shape, args)
	}
	return gdunsafe.ShapedCallNow[T](gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(shape), (*eface)(unsafe.Pointer(&args)).data)
}

// CallThreadSafeIf is CallThreadSafe gated on a runtime condition, for
// singletons that are only thread-safe under certain project settings (the
// physics servers); when the condition is false it behaves like Call.
func CallThreadSafeIf[T any](safe *atomic.Bool, object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	if safe.Load() && !threadcheck.Main() {
		return gdunsafe.ShapedCallNow[T](gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(shape), (*eface)(unsafe.Pointer(&args)).data)
	}
	return Call[T](object, method, shape, args)
}

// Call calls the method with variants, which the engine checks and
// converts.
func (method MethodForClass) Call(self gdextension.Object, args ...gdextension.Variant) (gdextension.Variant, error) {
	if threadcheck.Main() || threadcheck.Engine() {
		result, err := gdcast.Object(self).Call(gdcast.Method(gdextension.MethodForClass(method)), gdcast.Variants(args)...)
		return gdextension.Variant(result), gdcast.ErrorWord(err).Err()
	}
	// user goroutine: variadic variant calls cannot be encoded as a ring
	// entry, so run the whole call on the main thread in queue order.
	var result gdunsafe.Variant
	var err gdunsafe.Error
	ring.Threads.Run(func() {
		result, err = gdcast.Object(self).Call(gdcast.Method(gdextension.MethodForClass(method)), gdcast.Variants(args)...)
	})
	return gdextension.Variant(result), gdcast.ErrorWord(err).Err()
}
