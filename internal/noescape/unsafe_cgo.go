//go:build cgo && !(gd && wasm)

package noescape

import (
	"unsafe"

	"graphics.gd/gdunsafe"
	"graphics.gd/internal/gdextension"
	"graphics.gd/variant"
)

// ViaUnsafe reports that the calls made through this package go to the
// gdunsafe package, which they do wherever gdunsafe has an implementation.
const ViaUnsafe = true

// The handles this package is given are the engine's own pointers, which is
// also what gdunsafe's handle types hold: one is viewed as the other.

func unsafeCall[T any](object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, argptr unsafe.Pointer) T {
	return gdunsafe.ShapedCall[T](*(*gdunsafe.Object)(unsafe.Pointer(&object)), *(*gdunsafe.Method)(unsafe.Pointer(&method)), gdunsafe.Shape(shape), argptr)
}

func unsafeCallNow[T any](object gdextension.Object, method gdextension.MethodForClass, shape gdextension.Shape, argptr unsafe.Pointer) T {
	return gdunsafe.ShapedCallNow[T](*(*gdunsafe.Object)(unsafe.Pointer(&object)), *(*gdunsafe.Method)(unsafe.Pointer(&method)), gdunsafe.Shape(shape), argptr)
}

func unsafeVariantCall(object gdextension.Object, method gdextension.MethodForClass, args []gdextension.Variant) (gdextension.Variant, error) {
	result, err := (*gdunsafe.Object)(unsafe.Pointer(&object)).Call(*(*gdunsafe.Method)(unsafe.Pointer(&method)),
		unsafe.Slice((*gdunsafe.Variant)(unsafe.Pointer(unsafe.SliceData(args))), len(args))...)
	return gdextension.Variant(result), (*gdextension.CallError)(unsafe.Pointer(&err)).Err()
}

// UnsafeBuiltinCall calls a method of a builtin type through gdunsafe.
func UnsafeBuiltinCall(self unsafe.Pointer, method gdextension.MethodForBuiltinType, shape gdextension.Shape, args, result unsafe.Pointer) {
	(*gdunsafe.BuiltinMethod[bool])(unsafe.Pointer(&method)).Call((*bool)(self), gdunsafe.Shape(shape), args, result)
}

func unsafeVariantFrom(vtype gdextension.VariantType, result *gdextension.Variant, ptr unsafe.Pointer) {
	*result = gdextension.Variant(gdunsafe.VariantFromUnsafe(variant.Type(vtype), ptr))
}

func unsafeVariantInto(vtype gdextension.VariantType, v gdextension.Variant, ptr unsafe.Pointer) {
	gdunsafe.Variant(v).IntoUnsafe(variant.Type(vtype), ptr)
}

func unsafeFree(vtype gdextension.VariantType, ptr unsafe.Pointer) {
	gdunsafe.FreeUnsafe(variant.Type(vtype), ptr)
}

func unsafeMake(constructor gdextension.FunctionID, shape gdextension.Shape, args, result unsafe.Pointer) {
	(*gdunsafe.Constructor[bool])(unsafe.Pointer(&constructor)).CallUnsafe(gdunsafe.Shape(shape), args, result)
}
