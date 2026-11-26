//go:build !cgo || (gd && wasm)

package noescape

import (
	"unsafe"

	"graphics.gd/internal/gdextension"
)

// ViaUnsafe reports that the calls made through this package go to the
// gdunsafe package, which has no implementation here yet.
const ViaUnsafe = false

// UnsafeBuiltinCall calls a method of a builtin type through gdunsafe.
func UnsafeBuiltinCall(self unsafe.Pointer, method gdextension.MethodForBuiltinType, shape gdextension.Shape, args, result unsafe.Pointer) {
	panic("gdunsafe is not available in this build")
}

func unsafeVariantFrom(vtype gdextension.VariantType, result *gdextension.Variant, ptr unsafe.Pointer) {
	panic("gdunsafe is not available in this build")
}

func unsafeVariantInto(vtype gdextension.VariantType, v gdextension.Variant, ptr unsafe.Pointer) {
	panic("gdunsafe is not available in this build")
}

func unsafeFree(vtype gdextension.VariantType, ptr unsafe.Pointer) {
	panic("gdunsafe is not available in this build")
}

func unsafeMake(constructor gdextension.FunctionID, shape gdextension.Shape, args, result unsafe.Pointer) {
	panic("gdunsafe is not available in this build")
}
