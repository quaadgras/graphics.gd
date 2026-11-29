package noescape

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/variant"

	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

type MethodForClass gdextension.MethodForClass

type Variant gdextension.Variant

func (v *Variant) LoadNative(vtype gdextension.VariantType, size gdextension.Shape, ptr unsafe.Pointer) {
	variant_from_native_noescape(vtype, (*gdextension.Variant)(v), size, ptr)
}

//go:noescape
func variant_from_native_noescape(vtype gdextension.VariantType, result *gdextension.Variant, size gdextension.Shape, ptr unsafe.Pointer)

//go:linkname variant_from_native graphics.gd/internal/noescape.variant_from_native_noescape
func variant_from_native(vtype gdextension.VariantType, result *gdextension.Variant, size gdextension.Shape, ptr unsafe.Pointer) {
	*result = gdextension.Variant(gdunsafe.TypeFrom(variant.Type(vtype)).VariantFromUnsafe(ptr))
}

func LoadNative[T gdextension.AnyVariant](vtype gdextension.VariantType, variant gdextension.Variant) T {
	var result T
	variant_into_native_noescape(vtype, variant, unsafe.Pointer(&result), gdextension.SizeOf[T]())
	return result
}

//go:noescape
func variant_into_native_noescape(vtype gdextension.VariantType, variant gdextension.Variant, ptr unsafe.Pointer, size gdextension.Shape)

//go:linkname variant_into_native graphics.gd/internal/noescape.variant_into_native_noescape
func variant_into_native(vtype gdextension.VariantType, v gdextension.Variant, ptr unsafe.Pointer, size gdextension.Shape) {
	gdunsafe.Variant(v).ToUnsafe(gdunsafe.TypeFrom(variant.Type(vtype)), ptr)
}

func Free[T gdextension.AnyVariant](vtype gdextension.VariantType, val *T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		// user goroutine (typically a garbage-collector cleanup): queue the
		// destructor behind any buffered calls that still reference the value.
		v := *val
		ring.Threads.Defer(func() {
			free_noescape(vtype, gdextension.SizeOf[T](), unsafe.Pointer(&v))
		})
		return
	}
	free_noescape(vtype, gdextension.SizeOf[T](), unsafe.Pointer(val))
}

//go:noescape
func free_noescape(vtype gdextension.VariantType, size gdextension.Shape, ptr unsafe.Pointer)

//go:linkname free graphics.gd/internal/noescape.free_noescape
func free(vtype gdextension.VariantType, size gdextension.Shape, ptr unsafe.Pointer) {
	gdunsafe.TypeFrom(variant.Type(vtype)).FreeUnsafe(ptr)
}

func Make[T gdextension.AnyVariant](constructor gdextension.FunctionID, size gdextension.Shape, ptr unsafe.Pointer) T {
	var result T
	make_native_noescape(constructor, unsafe.Pointer(&result), gdextension.SizeOf[T]()|size, ptr)
	return result
}

//go:noescape
func make_native_noescape(constructor gdextension.FunctionID, result unsafe.Pointer, shape gdextension.Shape, ptr unsafe.Pointer)

//go:linkname make_native graphics.gd/internal/noescape.make_native_noescape
func make_native(constructor gdextension.FunctionID, result unsafe.Pointer, shape gdextension.Shape, ptr unsafe.Pointer) {
	gdcast.To[gdunsafe.DynamicConstructor](constructor).ShapedCall(gdunsafe.Shape(shape), ptr, result)
}

func CallStatic[T any](method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	return Call[T](0, method, shape, args)
}
