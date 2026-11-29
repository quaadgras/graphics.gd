//go:build cgo || wasm

package noescape

import (
	"sync/atomic"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector4"
)

// Call calls a method of an engine class: see [gdunsafe.Object.CallShaped], which
// buffers the call or routes it to the right thread. T is one of this
// module's own types (a handle, a value or an enumeration), and the call is
// made with the type of gdunsafe's that the engine returns in as many bytes,
// which is what the T is underneath. The size of a T is known where this is
// compiled, so one case is left of the switch, with the call in it.
func Call[T any](object gdextension.Object, method gdextension.MethodForClass, sig gdextension.Shape, arguments any) (result T) {
	obj, fn, shape, args := gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(sig), (*eface)(unsafe.Pointer(&arguments)).data
	switch size := unsafe.Sizeof(result); {
	case size == 0:
		*(*struct{})(unsafe.Pointer(&result)) = obj.CallShaped[struct{}](fn, shape, args)
	case size == 1:
		*(*bool)(unsafe.Pointer(&result)) = obj.CallShaped[bool](fn, shape, args)
	case size == 8:
		*(*int64)(unsafe.Pointer(&result)) = obj.CallShaped[int64](fn, shape, args)
	case size == 4 && size == unsafe.Sizeof(gdextension.Pointer(0)):
		// A handle, on the web: gdunsafe's types for one are padded there.
		handle := obj.CallShaped[gdunsafe.Object](fn, shape, args)
		*(*uint32)(unsafe.Pointer(&result)) = *(*uint32)(unsafe.Pointer(&handle))
	case size == unsafe.Sizeof(Vector2.XY{}):
		*(*Vector2.XY)(unsafe.Pointer(&result)) = obj.CallShaped[Vector2.XY](fn, shape, args)
	case size == unsafe.Sizeof(Vector3.XYZ{}):
		*(*Vector3.XYZ)(unsafe.Pointer(&result)) = obj.CallShaped[Vector3.XYZ](fn, shape, args)
	case size == unsafe.Sizeof(gdunsafe.Callable{}):
		*(*gdunsafe.Callable)(unsafe.Pointer(&result)) = obj.CallShaped[gdunsafe.Callable](fn, shape, args)
	case size == unsafe.Sizeof(Vector4.XYZW{}):
		*(*Vector4.XYZW)(unsafe.Pointer(&result)) = obj.CallShaped[Vector4.XYZW](fn, shape, args)
	case size == unsafe.Sizeof(gdunsafe.Variant{}):
		*(*gdunsafe.Variant)(unsafe.Pointer(&result)) = obj.CallShaped[gdunsafe.Variant](fn, shape, args)
	case size == unsafe.Sizeof(Transform2D.OriginXY{}):
		*(*Transform2D.OriginXY)(unsafe.Pointer(&result)) = obj.CallShaped[Transform2D.OriginXY](fn, shape, args)
	case size == unsafe.Sizeof(Basis.XYZ{}):
		*(*Basis.XYZ)(unsafe.Pointer(&result)) = obj.CallShaped[Basis.XYZ](fn, shape, args)
	case size == unsafe.Sizeof(Transform3D.BasisOrigin{}):
		*(*Transform3D.BasisOrigin)(unsafe.Pointer(&result)) = obj.CallShaped[Transform3D.BasisOrigin](fn, shape, args)
	case size == unsafe.Sizeof(Projection.XYZW{}):
		*(*Projection.XYZW)(unsafe.Pointer(&result)) = obj.CallShaped[Projection.XYZW](fn, shape, args)
	default:
		panic("noescape: the engine returns nothing of this size")
	}
	return result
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
	return shapedAnywhere[T](gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(shape), (*eface)(unsafe.Pointer(&args)).data)
}

// CallThreadSafeIf is CallThreadSafe gated on a runtime condition, for
// singletons that are only thread-safe under certain project settings (the
// physics servers); when the condition is false it behaves like Call.
func CallThreadSafeIf[T any](safe *atomic.Bool, object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	if safe.Load() && !threadcheck.Main() {
		return shapedAnywhere[T](gdcast.Object(object), gdcast.Method(method), gdunsafe.Shape(shape), (*eface)(unsafe.Pointer(&args)).data)
	}
	return Call[T](object, method, shape, args)
}

// shapedAnywhere is gdunsafe.Object.CallShapedAnywhere for a T that is one of this module's
// own types (a handle, a value or an enumeration): the call is made with the
// type of gdunsafe's that the engine returns in as many bytes, which is what
// the T is underneath. The size of a T is known where this is compiled, so
// one case is left of the switch. [Call] has the same switch written out, so
// that nothing stands between it and the call (which measures).
func shapedAnywhere[T any](obj gdunsafe.Object, fn gdunsafe.Method, shape gdunsafe.Shape, args unsafe.Pointer) (result T) {
	switch size := unsafe.Sizeof(result); {
	case size == 0:
		*(*struct{})(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[struct{}](fn, shape, args)
	case size == 1:
		*(*bool)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[bool](fn, shape, args)
	case size == 8:
		*(*int64)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[int64](fn, shape, args)
	case size == 4 && size == unsafe.Sizeof(gdextension.Pointer(0)):
		// A handle, on the web: gdunsafe's types for one are padded there.
		handle := obj.CallShapedAnywhere[gdunsafe.Object](fn, shape, args)
		*(*uint32)(unsafe.Pointer(&result)) = *(*uint32)(unsafe.Pointer(&handle))
	case size == unsafe.Sizeof(Vector2.XY{}):
		*(*Vector2.XY)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Vector2.XY](fn, shape, args)
	case size == unsafe.Sizeof(Vector3.XYZ{}):
		*(*Vector3.XYZ)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Vector3.XYZ](fn, shape, args)
	case size == unsafe.Sizeof(gdunsafe.Callable{}):
		*(*gdunsafe.Callable)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[gdunsafe.Callable](fn, shape, args)
	case size == unsafe.Sizeof(Vector4.XYZW{}):
		*(*Vector4.XYZW)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Vector4.XYZW](fn, shape, args)
	case size == unsafe.Sizeof(gdunsafe.Variant{}):
		*(*gdunsafe.Variant)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[gdunsafe.Variant](fn, shape, args)
	case size == unsafe.Sizeof(Transform2D.OriginXY{}):
		*(*Transform2D.OriginXY)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Transform2D.OriginXY](fn, shape, args)
	case size == unsafe.Sizeof(Basis.XYZ{}):
		*(*Basis.XYZ)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Basis.XYZ](fn, shape, args)
	case size == unsafe.Sizeof(Transform3D.BasisOrigin{}):
		*(*Transform3D.BasisOrigin)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Transform3D.BasisOrigin](fn, shape, args)
	case size == unsafe.Sizeof(Projection.XYZW{}):
		*(*Projection.XYZW)(unsafe.Pointer(&result)) = obj.CallShapedAnywhere[Projection.XYZW](fn, shape, args)
	default:
		panic("noescape: the engine returns nothing of this size")
	}
	return result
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
