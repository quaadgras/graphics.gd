package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant"
)

// Values of the engine's builtin types, made, converted and freed through
// graphics.gd, which keeps what they are given on the caller's stack.

// loadVariant makes v hold the value of the type that ptr points to.
func loadVariant(v *gdunsafe.Variant, vtype gdextension.VariantType, ptr unsafe.Pointer) {
	*v = gdunsafe.TypeFrom(variant.Type(vtype)).VariantFromUnsafe(ptr)
}

// variantValue returns the value of the type that v holds.
func variantValue[T any](vtype gdextension.VariantType, v gdunsafe.Variant) (value T) {
	v.ToUnsafe(gdunsafe.TypeFrom(variant.Type(vtype)), unsafe.Pointer(&value))
	return value
}

// makeValue constructs a T with a builtin constructor from the arguments at
// ptr, packed as size says.
func makeValue[T any](constructor gdextension.FunctionID, size gdextension.Shape, ptr unsafe.Pointer) (value T) {
	gdcast.To[gdunsafe.DynamicConstructor](constructor).CallShaped(gdunsafe.Shape(gdextension.SizeOf[T]()|size), ptr, unsafe.Pointer(&value))
	return value
}

// free releases value. On a goroutine of the program's own (typically a
// garbage-collector cleanup), it is released behind the calls that are
// buffered, which may still refer to it.
func free[T gdunsafe.Freeable](value T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		ring.Threads.Defer(func() { gdunsafe.Free(value) })
		return
	}
	gdunsafe.Free(value)
}

// isZero reports whether v is the zero value of its type.
func isZero[T comparable](v T) bool {
	var zero T
	return v == zero
}
