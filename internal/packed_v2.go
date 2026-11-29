package gd

import (
	gdunsafe "graphics.gd"
	"graphics.gd/internal/pointers"
	ArrayType "graphics.gd/variant/Array"
	ArrayVariant "graphics.gd/variant/Array"
	PackedType "graphics.gd/variant/Packed"
	StringType "graphics.gd/variant/String"
)

type Packed[T any, V gdunsafe.Packable] interface {
	PackedByteArray | PackedInt32Array | PackedInt64Array | PackedFloat32Array |
		PackedFloat64Array | PackedStringArray |
		PackedVector2Array | PackedVector3Array | PackedVector4Array |
		PackedColorArray

	pointers.Generic[T, gdunsafe.PackedArray[V]]

	New() T
	Len() int
	Resize(Int) Int
	Index(Int) V
	SetIndex(Int, V)
}

func (p PackedByteArray) New() PackedByteArray       { return NewPackedByteArray() }
func (p PackedFloat32Array) New() PackedFloat32Array { return NewPackedFloat32Array() }
func (p PackedFloat64Array) New() PackedFloat64Array { return NewPackedFloat64Array() }
func (p PackedInt32Array) New() PackedInt32Array     { return NewPackedInt32Array() }
func (p PackedInt64Array) New() PackedInt64Array     { return NewPackedInt64Array() }
func (p PackedColorArray) New() PackedColorArray     { return NewPackedColorArray() }
func (p PackedVector2Array) New() PackedVector2Array { return NewPackedVector2Array() }
func (p PackedVector3Array) New() PackedVector3Array { return NewPackedVector3Array() }
func (p PackedVector4Array) New() PackedVector4Array { return NewPackedVector4Array() }

func InternalPacked[P Packed[P, V], V packable](array PackedType.Array[V]) P {
	_, state := ArrayVariant.As(ArrayType.Contains[V](array), NewPackedProxy[P, V])
	return pointers.Load[P, gdunsafe.PackedArray[V]](state)
}

func InternalPackedStrings(array PackedType.Strings) PackedStringArray {
	_, state := ArrayVariant.As(ArrayType.Contains[StringType.Unicode](array), NewPackedStringProxy)
	return pointers.Load[PackedStringArray](state)
}

func NewPackedProxy[P Packed[P, V], V gdunsafe.Packable]() (PackedProxy[P, V], complex128) {
	return WrapPacked[P, V]([1]P{}[0].New())
}

// PackedProxy is engine-backed proxy state for a packed array, the anchor
// carries the GC lifetime of goroutine-created arrays — see anchors.go.
type PackedProxy[P Packed[P, V], V gdunsafe.Packable] struct {
	anchor *P
}

func (PackedProxy[P, V]) Any(raw complex128) ArrayType.Any {
	panic("cannot convert packed array to any array! NOT IMPLEMENTED")
}
func (PackedProxy[P, V]) Resize(raw complex128, n int) {
	pointers.Load[P, gdunsafe.PackedArray[V]](raw).Resize(Int(n))
}
func (PackedProxy[P, V]) Index(raw complex128, i int) V {
	return pointers.Load[P, gdunsafe.PackedArray[V]](raw).Index(Int(i))
}
func (PackedProxy[P, V]) SetIndex(raw complex128, i int, v V) {
	pointers.Load[P, gdunsafe.PackedArray[V]](raw).SetIndex(Int(i), v)
}

// SetSlice replaces the array's contents with src in a single bulk host copy
// (the [Array.As] bulk fast path). The packed types implement CopyFromSlice via
// LoadSlice (one memcpy); anything that doesn't falls back to a per-element loop,
// so this is always correct even if a type lacks the bulk method.
func (PackedProxy[P, V]) SetSlice(raw complex128, src []V) {
	// Re-Load raw for each operation (matching the per-element path); a handle is
	// not necessarily valid to reuse across a Resize that reallocates the buffer.
	pointers.Load[P, gdunsafe.PackedArray[V]](raw).Resize(Int(len(src)))
	if bulk, ok := any(pointers.Load[P, gdunsafe.PackedArray[V]](raw)).(interface{ CopyFromSlice([]V) }); ok {
		bulk.CopyFromSlice(src)
		return
	}
	for i := range src {
		pointers.Load[P, gdunsafe.PackedArray[V]](raw).SetIndex(Int(i), src[i])
	}
}
func (PackedProxy[P, V]) Len(raw complex128) int {
	return int(pointers.Load[P, gdunsafe.PackedArray[V]](raw).Len())
}
func (PackedProxy[P, V]) IsReadOnly(complex128) bool {
	return false
}
func (PackedProxy[P, V]) MakeReadOnly(complex128) {}

// PackedStringArrayProxy is engine-backed proxy state for a packed string
// array, the anchor carries the GC lifetime of goroutine-created arrays —
// see anchors.go.
type PackedStringArrayProxy struct {
	anchor *PackedStringArray
}

func NewPackedStringProxy() (PackedStringArrayProxy, complex128) {
	return WrapPackedStrings(NewPackedStringArray())
}

func (PackedStringArrayProxy) Any(raw complex128) ArrayType.Any {
	panic("cannot convert packed array to any array! NOT IMPLEMENTED")
}
func (PackedStringArrayProxy) Resize(raw complex128, n int) {
	pointers.Load[PackedStringArray](raw).Resize(Int(n))
}
func (PackedStringArrayProxy) Index(raw complex128, i int) StringType.Unicode {
	s := pointers.Load[PackedStringArray](raw).Index(Int(i))
	return StringType.Via(WrapString(s))
}
func (PackedStringArrayProxy) SetIndex(raw complex128, i int, v StringType.Unicode) {
	_, s := StringType.Proxy(v, StringCacheCheck, NewStringProxy)
	pointers.Load[PackedStringArray](raw).SetIndex(Int(i), pointers.Load[String](s))
}
func (PackedStringArrayProxy) Len(raw complex128) int {
	return int(pointers.Load[PackedStringArray](raw).Size())
}
func (PackedStringArrayProxy) IsReadOnly(complex128) bool {
	return false
}
func (PackedStringArrayProxy) MakeReadOnly(complex128) {}
