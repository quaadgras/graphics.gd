//go:build !generate && cpp

package gd

import (
	"sync/atomic"
	"unsafe"

	gdunsafe "graphics.gd"
	cppColor "graphics.gd/variant/Color"
	cppVector2 "graphics.gd/variant/Vector2"
	cppVector3 "graphics.gd/variant/Vector3"
	cppVector4 "graphics.gd/variant/Vector4"
)

// PointerOf returns an address in the engine's memory that a program has as an
// integer, and AddressOf the integer.
func PointerOf(address uintptr) gdunsafe.Pointer { return gdunsafe.Pointer{}.Add(address) }
func AddressOf(ptr gdunsafe.Pointer) uintptr {
	return uintptr(*(*unsafe.Pointer)(unsafe.Pointer(&ptr)))
}

// Frames are what a method that is called by its C++ name (see
// internal/tool/cpplinks) is given and returns in memory, where that has
// pointers. The engine converts the addresses of its values to pointers to its
// own types, as where it calls a function through a pointer, which is refused
// of memory that has other types of Go's. So a frame is C's memory, which has
// the types that it is converted to first; and it is kept, as the types are
// those of one method. The calls of a method that are made while there is one
// have frames of their own.
type Frames[T any] struct{ free atomic.Pointer[T] }

// Take returns a frame that is zero.
func (f *Frames[T]) Take() *T {
	if frame := f.free.Swap(nil); frame != nil {
		return frame
	}
	memory := gdunsafe.Allocation(unsafe.Sizeof(*new(T)))
	memory.Clear(unsafe.Sizeof(*new(T)))
	return (*T)(*(*unsafe.Pointer)(unsafe.Pointer(&memory)))
}

// Put returns a frame, when the values in it are another's, or freed.
func (f *Frames[T]) Put(frame *T) {
	var zero T
	*frame = zero
	f.free.Store(frame)
}

// The functions below are the engine's, for values in frames: Copy makes a copy
// of a value where there is none, Own one for a method to keep what it likes of,
// and Free frees what it left.

//go:linkname CopyString github.com/splizard/godot.c_gd_string_copy
//go:noescape
func CopyString(to, from *gdunsafe.String)

//go:linkname FreeString github.com/splizard/godot.c_gd_string_free
//go:noescape
func FreeString(value *gdunsafe.String)

//go:linkname CopyStringName github.com/splizard/godot.c_gd_string_name_copy
//go:noescape
func CopyStringName(to, from *gdunsafe.StringName)

//go:linkname FreeStringName github.com/splizard/godot.c_gd_string_name_free
//go:noescape
func FreeStringName(value *gdunsafe.StringName)

//go:linkname CopyNodePath github.com/splizard/godot.c_gd_node_path_copy
//go:noescape
func CopyNodePath(to, from *gdunsafe.NodePath)

//go:linkname FreeNodePath github.com/splizard/godot.c_gd_node_path_free
//go:noescape
func FreeNodePath(value *gdunsafe.NodePath)

//go:linkname CopyArray github.com/splizard/godot.c_gd_array_copy
//go:noescape
func CopyArray(to, from *gdunsafe.Array)

//go:linkname FreeArray github.com/splizard/godot.c_gd_array_free
//go:noescape
func FreeArray(value *gdunsafe.Array)

//go:linkname CopyDictionary github.com/splizard/godot.c_gd_dictionary_copy
//go:noescape
func CopyDictionary(to, from *gdunsafe.Dictionary)

//go:linkname FreeDictionary github.com/splizard/godot.c_gd_dictionary_free
//go:noescape
func FreeDictionary(value *gdunsafe.Dictionary)

//go:linkname CopyVariant github.com/splizard/godot.c_gd_variant_copy
//go:noescape
func CopyVariant(to, from *gdunsafe.Variant)

//go:linkname FreeVariant github.com/splizard/godot.c_gd_variant_free
//go:noescape
func FreeVariant(value *gdunsafe.Variant)

//go:linkname CopyCallable github.com/splizard/godot.c_gd_callable_copy
//go:noescape
func CopyCallable(to, from *gdunsafe.Callable)

//go:linkname FreeCallable github.com/splizard/godot.c_gd_callable_free
//go:noescape
func FreeCallable(value *gdunsafe.Callable)

//go:linkname CopySignal github.com/splizard/godot.c_gd_signal_copy
//go:noescape
func CopySignal(to, from *gdunsafe.Signal)

//go:linkname FreeSignal github.com/splizard/godot.c_gd_signal_free
//go:noescape
func FreeSignal(value *gdunsafe.Signal)

//go:linkname CopyRef github.com/splizard/godot.c_gd_ref_copy
//go:noescape
func CopyRef(to, from *gdunsafe.Object)

//go:linkname FreeRef github.com/splizard/godot.c_gd_ref_free
//go:noescape
func FreeRef(value *gdunsafe.Object)

//go:linkname CopyBytes github.com/splizard/godot.c_gd_bytes_copy
//go:noescape
func CopyBytes(to, from *gdunsafe.PackedArray[byte])

//go:linkname FreeBytes github.com/splizard/godot.c_gd_bytes_free
//go:noescape
func FreeBytes(value *gdunsafe.PackedArray[byte])

//go:linkname CopyInt32s github.com/splizard/godot.c_gd_int32s_copy
//go:noescape
func CopyInt32s(to, from *gdunsafe.PackedArray[int32])

//go:linkname FreeInt32s github.com/splizard/godot.c_gd_int32s_free
//go:noescape
func FreeInt32s(value *gdunsafe.PackedArray[int32])

//go:linkname CopyInt64s github.com/splizard/godot.c_gd_int64s_copy
//go:noescape
func CopyInt64s(to, from *gdunsafe.PackedArray[int64])

//go:linkname FreeInt64s github.com/splizard/godot.c_gd_int64s_free
//go:noescape
func FreeInt64s(value *gdunsafe.PackedArray[int64])

//go:linkname CopyFloat32s github.com/splizard/godot.c_gd_float32s_copy
//go:noescape
func CopyFloat32s(to, from *gdunsafe.PackedArray[float32])

//go:linkname FreeFloat32s github.com/splizard/godot.c_gd_float32s_free
//go:noescape
func FreeFloat32s(value *gdunsafe.PackedArray[float32])

//go:linkname CopyFloat64s github.com/splizard/godot.c_gd_float64s_copy
//go:noescape
func CopyFloat64s(to, from *gdunsafe.PackedArray[float64])

//go:linkname FreeFloat64s github.com/splizard/godot.c_gd_float64s_free
//go:noescape
func FreeFloat64s(value *gdunsafe.PackedArray[float64])

//go:linkname CopyStrings github.com/splizard/godot.c_gd_strings_copy
//go:noescape
func CopyStrings(to, from *gdunsafe.PackedArray[gdunsafe.String])

//go:linkname FreeStrings github.com/splizard/godot.c_gd_strings_free
//go:noescape
func FreeStrings(value *gdunsafe.PackedArray[gdunsafe.String])

//go:linkname CopyVector2s github.com/splizard/godot.c_gd_vector2s_copy
//go:noescape
func CopyVector2s(to, from *gdunsafe.PackedArray[cppVector2.XY])

//go:linkname FreeVector2s github.com/splizard/godot.c_gd_vector2s_free
//go:noescape
func FreeVector2s(value *gdunsafe.PackedArray[cppVector2.XY])

//go:linkname CopyVector3s github.com/splizard/godot.c_gd_vector3s_copy
//go:noescape
func CopyVector3s(to, from *gdunsafe.PackedArray[cppVector3.XYZ])

//go:linkname FreeVector3s github.com/splizard/godot.c_gd_vector3s_free
//go:noescape
func FreeVector3s(value *gdunsafe.PackedArray[cppVector3.XYZ])

//go:linkname CopyColors github.com/splizard/godot.c_gd_colors_copy
//go:noescape
func CopyColors(to, from *gdunsafe.PackedArray[cppColor.RGBA])

//go:linkname FreeColors github.com/splizard/godot.c_gd_colors_free
//go:noescape
func FreeColors(value *gdunsafe.PackedArray[cppColor.RGBA])

//go:linkname CopyVector4s github.com/splizard/godot.c_gd_vector4s_copy
//go:noescape
func CopyVector4s(to, from *gdunsafe.PackedArray[cppVector4.XYZW])

//go:linkname FreeVector4s github.com/splizard/godot.c_gd_vector4s_free
//go:noescape
func FreeVector4s(value *gdunsafe.PackedArray[cppVector4.XYZW])

//go:linkname array_typed github.com/splizard/godot.c_gd_array_typed
//go:noescape
func array_typed(to, from *gdunsafe.Array, vtype uint32, class *int8)

// OwnTyped makes an array of what is in another for a method that takes one of
// the type: the other, if it is.
func OwnTyped(to, from *gdunsafe.Array, vtype uint32, class string) {
	array_typed(to, from, vtype, ctext(class))
}

//go:linkname dictionary_typed github.com/splizard/godot.c_gd_dictionary_typed
//go:noescape
func dictionary_typed(to, from *gdunsafe.Dictionary, key uint32, keyClass *int8, value uint32, valueClass *int8)

// OwnTypedDictionary is [OwnTyped] for dictionaries.
func OwnTypedDictionary(to, from *gdunsafe.Dictionary, key uint32, keyClass string, value uint32, valueClass string) {
	dictionary_typed(to, from, key, ctext(keyClass), value, ctext(valueClass))
}

// ctext returns text as C has it.
func ctext(text string) *int8 {
	buf := make([]int8, len(text)+1)
	for i := range len(text) {
		buf[i] = int8(text[i])
	}
	return &buf[0]
}

// Address is an IPAddress as the engine has it, which is a string here.
type Address struct {
	words           [4]uint32
	valid, wildcard bool
}

//go:linkname OwnAddress github.com/splizard/godot.c_gd_address_parse
//go:noescape
func OwnAddress(to *Address, from *gdunsafe.String)

//go:linkname MakeAddress github.com/splizard/godot.c_gd_address_format
//go:noescape
func MakeAddress(to *gdunsafe.String, from *Address)

// Variants is a Vector of variants, which is an array here.
type Variants struct {
	write uint8
	data  unsafe.Pointer
}

//go:linkname OwnVariants github.com/splizard/godot.c_gd_variants_from
//go:noescape
func OwnVariants(to *Variants, from *gdunsafe.Array)

//go:linkname variants_into github.com/splizard/godot.c_gd_variants_into
//go:noescape
func variants_into(to *gdunsafe.Array, from *Variants)

//go:linkname FreeVariants github.com/splizard/godot.c_gd_variants_free
//go:noescape
func FreeVariants(value *Variants)

func MakeVariants(to *gdunsafe.Array, from *Variants) {
	variants_into(to, from)
	FreeVariants(from)
}
