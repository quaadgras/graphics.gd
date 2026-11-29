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

// The calls here keep what they are given on the caller's stack: graphics.gd
// does not let the pointers escape (see its noescape).

func (v *Variant) LoadNative(vtype gdextension.VariantType, size gdextension.Shape, ptr unsafe.Pointer) {
	*v = Variant(gdunsafe.TypeFrom(variant.Type(vtype)).VariantFromUnsafe(ptr))
}

func LoadNative[T gdextension.AnyVariant](vtype gdextension.VariantType, variant gdextension.Variant) T {
	var result T
	gdunsafe.Variant(variant).ToUnsafe(gdunsafe.TypeFrom(gdunsafeType(vtype)), unsafe.Pointer(&result))
	return result
}

func Free[T gdextension.AnyVariant](vtype gdextension.VariantType, val *T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		// user goroutine (typically a garbage-collector cleanup): queue the
		// destructor behind any buffered calls that still reference the value.
		v := *val
		ring.Threads.Defer(func() {
			gdunsafe.TypeFrom(gdunsafeType(vtype)).FreeUnsafe(unsafe.Pointer(&v))
		})
		return
	}
	gdunsafe.TypeFrom(gdunsafeType(vtype)).FreeUnsafe(unsafe.Pointer(val))
}

func Make[T gdextension.AnyVariant](constructor gdextension.FunctionID, size gdextension.Shape, ptr unsafe.Pointer) T {
	var result T
	gdcast.To[gdunsafe.DynamicConstructor](constructor).CallShaped(gdunsafe.Shape(gdextension.SizeOf[T]()|size), ptr, unsafe.Pointer(&result))
	return result
}

func gdunsafeType(vtype gdextension.VariantType) variant.Type { return variant.Type(vtype) }

func CallStatic[T any](method gdextension.MethodForClass, shape gdextension.Shape, args any) T {
	return Call[T](0, method, shape, args)
}
