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
func loadVariant(v *gdextension.Variant, vtype gdextension.VariantType, ptr unsafe.Pointer) {
	*v = gdextension.Variant(gdunsafe.TypeFrom(variant.Type(vtype)).VariantFromUnsafe(ptr))
}

// variantValue returns the value of the type that v holds.
func variantValue[T any](vtype gdextension.VariantType, v gdextension.Variant) (value T) {
	gdunsafe.Variant(v).ToUnsafe(gdunsafe.TypeFrom(variant.Type(vtype)), unsafe.Pointer(&value))
	return value
}

// makeValue constructs a T with a builtin constructor from the arguments at
// ptr, packed as size says.
func makeValue[T gdextension.AnyVariant](constructor gdextension.FunctionID, size gdextension.Shape, ptr unsafe.Pointer) (value T) {
	gdcast.To[gdunsafe.DynamicConstructor](constructor).CallShaped(gdunsafe.Shape(gdextension.SizeOf[T]()|size), ptr, unsafe.Pointer(&value))
	return value
}

// freeValue releases the value at val, of the variant type. On a goroutine
// of the program's own (typically a garbage-collector cleanup), it is
// released behind the calls that are buffered, which may still refer to it.
func freeValue[T gdextension.AnyVariant](vtype gdextension.VariantType, val *T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		v := *val
		ring.Threads.Defer(func() { freeAs(vtype, unsafe.Pointer(&v)) })
		return
	}
	freeAs(vtype, unsafe.Pointer(val))
}

// free releases value, as freeValue does for a value whose type it knows.
func free[T gdunsafe.Freeable](value T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		ring.Threads.Defer(func() { gdunsafe.Free(value) })
		return
	}
	gdunsafe.Free(value)
}

// freeAs releases the value at p, of the variant type, as gdunsafe's own
// type for it.
func freeAs(vtype gdextension.VariantType, p unsafe.Pointer) {
	packed := func() gdextension.PackedArray[byte] { return *(*gdextension.PackedArray[byte])(p) }
	switch vtype {
	case gdextension.TypeString:
		gdunsafe.Free(gdcast.String(*(*gdextension.String)(p)))
	case gdextension.TypeStringName:
		gdunsafe.Free(gdcast.StringName(*(*gdextension.StringName)(p)))
	case gdextension.TypeNodePath:
		gdunsafe.Free(gdcast.To[gdunsafe.NodePath](*(*gdextension.NodePath)(p)))
	case gdextension.TypeArray:
		gdunsafe.Free(gdcast.Array(*(*gdextension.Array)(p)))
	case gdextension.TypeDictionary:
		gdunsafe.Free(gdcast.Dictionary(*(*gdextension.Dictionary)(p)))
	case gdextension.TypeCallable:
		gdunsafe.Free(gdcast.Callable(*(*gdextension.Callable)(p)))
	case gdextension.TypeSignal:
		gdunsafe.Free(gdcast.To[gdunsafe.Signal](*(*gdextension.Signal)(p)))
	case gdextension.TypePackedByteArray:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[byte]](packed()))
	case gdextension.TypePackedInt32Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[int32]](packed()))
	case gdextension.TypePackedInt64Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[int64]](packed()))
	case gdextension.TypePackedFloat32Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[float32]](packed()))
	case gdextension.TypePackedFloat64Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[float64]](packed()))
	case gdextension.TypePackedStringArray:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[gdunsafe.String]](packed()))
	case gdextension.TypePackedVector2Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[Vector2]](packed()))
	case gdextension.TypePackedVector3Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[Vector3]](packed()))
	case gdextension.TypePackedColorArray:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[Color]](packed()))
	case gdextension.TypePackedVector4Array:
		gdunsafe.Free(gdcast.To[gdunsafe.PackedArray[Vector4]](packed()))
	default:
		panic("gd: a value of type " + vtype.String() + " has nothing to free")
	}
}
