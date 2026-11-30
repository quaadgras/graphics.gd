//go:build cpp && !precision_double

package gdunsafe

// With the cpp tag the engine is part of the program: compiler.gd's cmd/cc
// translates its C++ to Go, as the package github.com/splizard/godot, which
// graphics.gd/startup imports and the program's go.mod has.
// There is no cgo, no extension interface and no second heap. A function of
// the engine's is a Go function with the name that C++ gives it, which this
// file links to and calls, and a value of the engine's is memory that Go's
// collector looks at, so every handle is a pointer and keeps what it refers
// to alive.
//
// What the linked functions take is declared as they are translated: a
// result that is a class is written through the first parameter, a reference
// is a pointer and a bool is a byte. Nothing checks that, but for the linker
// that the name exists.
//
// The engine checks every pointer that it converts. What it is given as a
// void * it converts to a pointer to what it expects, which the memory has
// to have been made as: a handle here is a pointer to no type, and is refused.
// So nothing is called that takes the address of a value as a void *: not a
// method's ptrcall, nor the functions of the builtin types that the engine
// gives to extensions. Those calls are made with variants, which costs more.
// A call that has to be fast is a call of the method itself, by its C++ name.

/*
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// cc keeps what of a union is a pointer in an object of its own, which the
// union has a pointer to: these are laid out as the engine's are because cc
// lays them out too.
struct gd_variant {
	uint32_t type;
	union { uint64_t words[2]; void *ref; } data;
};
struct gd_callable {
	void *method;
	union { uint64_t object; void *custom; } data;
};
// so that cc gives Go the types.
static void gd_layouts(struct gd_variant *v, struct gd_callable *c) { (void)v; (void)c; }

static void *gd_alloc(uint64_t size) { return malloc(size); }
static void *gd_resize(void *p, uint64_t size) { return realloc(p, size); }
static void gd_release(void *p) { free(p); }
static void gd_copy(void *dst, void *src, uint64_t size) { memcpy(dst, src, size); }
static void gd_clear(void *p, uint64_t size) { memset(p, 0, size); }
*/
import "C"

import (
	"reflect"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"graphics.gd/variant"
)

// word is what the engine keeps a pointer or a handle in, address is an
// address in the engine's memory (a struct, as a type of a pointer has no
// methods), token is an id of the program's, and the others are the values
// that take more than a word.
type (
	word    = unsafe.Pointer
	address = struct{ raw unsafe.Pointer }
	token   = uintptr
	packed  = struct {
		write uint8 // the engine's write proxy
		ptr   unsafe.Pointer
	}
	callableWords = C.struct_gd_callable
	signalWords   = struct {
		name   unsafe.Pointer
		object uint64
	}
)

// Variant can hold a value of any type in [Any]. It is released with
// [Variant.Free].
type Variant struct {
	_   [0]distinct[Variant]
	raw C.struct_gd_variant
}

const (
	wide          = 1         // 1 where a pointer is 8 bytes, 0 where it is 4
	bytesCallable = bytes8x3  // a [Callable]
	bytes4x6      = Shape(10) // six 4-byte values
	bytes4x9      = Shape(11) // nine 4-byte values
	bytes4x12     = Shape(12) // twelve 4-byte values
	bytes4x16     = Shape(13) // sixteen 4-byte values
	bytes8x4      = Shape(14) // four 8-byte values
)

const (
	ShapeVariant     Shape = bytes8x4  // shape of a [Variant]
	ShapeVector2     Shape = bytes4x2  // shape of a [Vector2.XY]
	ShapeVector3     Shape = bytes4x3  // shape of a [Vector3.XYZ]
	ShapeVector4     Shape = bytes4x4  // shape of a [Vector4.XYZW]
	ShapeRect2       Shape = bytes4x4  // shape of a [Rect2.PositionSize]
	ShapeTransform2D Shape = bytes4x6  // shape of a [Transform2D.OriginXY]
	ShapePlane       Shape = bytes4x4  // shape of a [Plane.NormalD]
	ShapeQuaternion  Shape = bytes4x4  // shape of a [Quaternion.IJKX]
	ShapeAABB        Shape = bytes4x6  // shape of an [AABB.PositionSize]
	ShapeBasis       Shape = bytes4x9  // shape of a [Basis.XYZ]
	ShapeTransform3D Shape = bytes4x12 // shape of a [Transform3D.BasisOrigin]
	ShapeProjection  Shape = bytes4x16 // shape of a [Projection.XYZW]
)

// the size and alignment of each shape code.
var (
	shapeSizes  = [16]uint8{0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 24, 36, 48, 64, 32, 0}
	shapeAligns = [16]uint8{1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 4, 8, 1}
)

// advance returns the address offset bytes further on.
func advance[P ~address](ptr P, offset uintptr) P {
	return P(address{unsafe.Add(address(ptr).raw, offset)})
}

// addressOf returns the address as an integer.
func addressOf[P ~address](ptr P) uintptr { return uintptr(address(ptr).raw) }

// missing is what is not here yet.
func missing(name string) { panic("gdunsafe: " + name + " is not in the cpp build yet") }

// Init has the engine call impl. The engine is started by the program, not the
// program by the engine: see engineNew.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return true
}

func bool8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

// Variants.

//go:linkname variant_copy github.com/splizard/godot.c__ZN7VariantC1ERKS_
func variant_copy(self, from *Variant)

//go:linkname variant_destroy github.com/splizard/godot.c__ZN7VariantD1Ev
func variant_destroy(self *Variant)

//go:linkname variant_duplicate github.com/splizard/godot.c__ZNK7Variant9duplicateEb
func variant_duplicate(result, self *Variant, deep uint8)

//go:linkname variant_booleanize github.com/splizard/godot.c__ZNK7Variant10booleanizeEv
func variant_booleanize(self *Variant) uint8

//go:linkname variant_stringify github.com/splizard/godot.c__ZNK7Variant9stringifyEi
func variant_stringify(result *word, self *Variant, recursion int32)

//go:linkname variant_recursive_hash github.com/splizard/godot.c__ZNK7Variant14recursive_hashEi
func variant_recursive_hash(self *Variant, recursion int32) uint32

//go:linkname variant_hash_compare github.com/splizard/godot.c__ZNK7Variant12hash_compareERKS_ib
func variant_hash_compare(self, other *Variant, recursion int32, semantic uint8) uint8

//go:linkname variant_callp github.com/splizard/godot.c__ZN7Variant5callpERK10StringNamePPKS_iRS_RN8Callable9CallErrorE
func variant_callp(self *Variant, method *word, args **Variant, count int32, result *Variant, err *Error)

//go:linkname variant_call_static github.com/splizard/godot.c__ZN7Variant11call_staticENS_4TypeERK10StringNamePPKS_iRS_RN8Callable9CallErrorE
func variant_call_static(vtype uint32, method *word, args **Variant, count int32, result *Variant, err *Error)

//go:linkname variant_construct github.com/splizard/godot.c__ZN7Variant9constructENS_4TypeERS_PPKS_iRN8Callable9CallErrorE
func variant_construct(vtype uint32, result *Variant, args **Variant, count int32, err *Error)

//go:linkname variant_evaluate github.com/splizard/godot.c__ZN7Variant8evaluateERKNS_8OperatorERKS_S4_RS_Rb
func variant_evaluate(op *uint32, a, b, result *Variant, valid *uint8)

//go:linkname variant_has_method github.com/splizard/godot.c__ZNK7Variant10has_methodERK10StringName
func variant_has_method(self *Variant, method *word) uint8

//go:linkname variant_get github.com/splizard/godot.c__ZNK7Variant3getERKS_PbPNS_15VariantGetErrorE
func variant_get(result, self, key *Variant, valid *uint8, code *uint32)

//go:linkname variant_set github.com/splizard/godot.c__ZN7Variant3setERKS_S1_PbPNS_15VariantSetErrorE
func variant_set(self, key, value *Variant, valid *uint8, code *uint32)

//go:linkname variant_get_named github.com/splizard/godot.c__ZNK7Variant9get_namedERK10StringNameRb
func variant_get_named(result, self *Variant, name *word, valid *uint8)

//go:linkname variant_set_named github.com/splizard/godot.c__ZN7Variant9set_namedERK10StringNameRKS_Rb
func variant_set_named(self *Variant, name *word, value *Variant, valid *uint8)

//go:linkname variant_get_keyed github.com/splizard/godot.c__ZNK7Variant9get_keyedERKS_Rb
func variant_get_keyed(result, self, key *Variant, valid *uint8)

//go:linkname variant_set_keyed github.com/splizard/godot.c__ZN7Variant9set_keyedERKS_S1_Rb
func variant_set_keyed(self, key, value *Variant, valid *uint8)

//go:linkname variant_has_key github.com/splizard/godot.c__ZNK7Variant7has_keyERKS_Rb
func variant_has_key(self, key *Variant, valid *uint8) uint8

//go:linkname variant_get_indexed github.com/splizard/godot.c__ZNK7Variant11get_indexedElRbS0_
func variant_get_indexed(result, self *Variant, index int64, valid, outOfBounds *uint8)

//go:linkname variant_set_indexed github.com/splizard/godot.c__ZN7Variant11set_indexedElRKS_RbS2_
func variant_set_indexed(self *Variant, index int64, value *Variant, valid, outOfBounds *uint8)

//go:linkname variant_iter_init github.com/splizard/godot.c__ZNK7Variant9iter_initERS_Rb
func variant_iter_init(self, iter *Variant, valid *uint8) uint8

//go:linkname variant_iter_next github.com/splizard/godot.c__ZNK7Variant9iter_nextERS_Rb
func variant_iter_next(self, iter *Variant, valid *uint8) uint8

//go:linkname variant_iter_get github.com/splizard/godot.c__ZNK7Variant8iter_getERKS_Rb
func variant_iter_get(result, self, iter *Variant, valid *uint8)

// Variant types.

//go:linkname type_get_name github.com/splizard/godot.c__ZN7Variant13get_type_nameENS_4TypeE
func type_get_name(result *word, vtype uint32)

//go:linkname type_by_name github.com/splizard/godot.c__ZN7Variant16get_type_by_nameERK6String
func type_by_name(name *word) uint32

//go:linkname type_can_convert github.com/splizard/godot.c__ZN7Variant11can_convertENS_4TypeES0_
func type_can_convert(from, to uint32) uint8

//go:linkname type_can_convert_strict github.com/splizard/godot.c__ZN7Variant18can_convert_strictENS_4TypeES0_
func type_can_convert_strict(from, to uint32) uint8

//go:linkname type_has_member github.com/splizard/godot.c__ZN7Variant10has_memberENS_4TypeERK10StringName
func type_has_member(vtype uint32, member *word) uint8

//go:linkname type_get_member_type github.com/splizard/godot.c__ZN7Variant15get_member_typeENS_4TypeERK10StringName
func type_get_member_type(vtype uint32, member *word) uint32

//go:linkname type_get_element_type github.com/splizard/godot.c__ZN7Variant24get_indexed_element_typeENS_4TypeE
func type_get_element_type(vtype uint32) uint32

//go:linkname type_get_constant github.com/splizard/godot.c__ZN7Variant18get_constant_valueENS_4TypeERK10StringNamePb
func type_get_constant(result *Variant, vtype uint32, name *word, valid *uint8)

//go:linkname type_get_constructor_count github.com/splizard/godot.c__ZN7Variant21get_constructor_countENS_4TypeE
func type_get_constructor_count(vtype uint32) int32

//go:linkname type_get_constructor_argument github.com/splizard/godot.c__ZN7Variant29get_constructor_argument_typeENS_4TypeEii
func type_get_constructor_argument(vtype uint32, constructor, argument int32) uint32

//go:linkname type_has_builtin_method github.com/splizard/godot.c__ZN7Variant18has_builtin_methodENS_4TypeERK10StringName
func type_has_builtin_method(vtype uint32, method *word) uint8

//go:linkname type_is_builtin_method_const github.com/splizard/godot.c__ZN7Variant23is_builtin_method_constENS_4TypeERK10StringName
func type_is_builtin_method_const(vtype uint32, method *word) uint8

//go:linkname type_is_builtin_method_static github.com/splizard/godot.c__ZN7Variant24is_builtin_method_staticENS_4TypeERK10StringName
func type_is_builtin_method_static(vtype uint32, method *word) uint8

//go:linkname type_is_builtin_method_vararg github.com/splizard/godot.c__ZN7Variant24is_builtin_method_varargENS_4TypeERK10StringName
func type_is_builtin_method_vararg(vtype uint32, method *word) uint8

//go:linkname type_get_builtin_method_argument github.com/splizard/godot.c__ZN7Variant32get_builtin_method_argument_typeENS_4TypeERK10StringNamei
func type_get_builtin_method_argument(vtype uint32, method *word, argument int32) uint32

//go:linkname type_get_builtin_method_result github.com/splizard/godot.c__ZN7Variant30get_builtin_method_return_typeENS_4TypeERK10StringName
func type_get_builtin_method_result(vtype uint32, method *word) uint32

//go:linkname type_get_operator_result github.com/splizard/godot.c__ZN7Variant24get_operator_return_typeENS_8OperatorENS_4TypeES1_
func type_get_operator_result(op, a, b uint32) uint32

//go:linkname utility_exists github.com/splizard/godot.c__ZN7Variant20has_utility_functionERK10StringName
func utility_exists(name *word) uint8

//go:linkname utility_is_vararg github.com/splizard/godot.c__ZN7Variant26is_utility_function_varargERK10StringName
func utility_is_vararg(name *word) uint8

//go:linkname utility_get_argument github.com/splizard/godot.c__ZN7Variant34get_utility_function_argument_typeERK10StringNamei
func utility_get_argument(name *word, argument int32) uint32

//go:linkname utility_get_result github.com/splizard/godot.c__ZN7Variant32get_utility_function_return_typeERK10StringName
func utility_get_result(name *word) uint32

//go:linkname utility_call github.com/splizard/godot.c__ZN7Variant21call_utility_functionERK10StringNamePS_PPKS_iRN8Callable9CallErrorE
func utility_call(name *word, result *Variant, args **Variant, count int32, err *Error)

// From a value to a variant.

//go:linkname variant_from_bool github.com/splizard/godot.c__ZN7VariantC1Eb
func variant_from_bool(result *Variant, value uint8)

//go:linkname variant_from_int github.com/splizard/godot.c__ZN7VariantC1El
func variant_from_int(result *Variant, value int64)

//go:linkname variant_from_float github.com/splizard/godot.c__ZN7VariantC1Ed
func variant_from_float(result *Variant, value float64)

//go:linkname variant_from_string github.com/splizard/godot.c__ZN7VariantC1ERK6String
func variant_from_string(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector2 github.com/splizard/godot.c__ZN7VariantC1ERK7Vector2
func variant_from_vector2(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector2i github.com/splizard/godot.c__ZN7VariantC1ERK8Vector2i
func variant_from_vector2i(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_rect2 github.com/splizard/godot.c__ZN7VariantC1ERK5Rect2
func variant_from_rect2(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_rect2i github.com/splizard/godot.c__ZN7VariantC1ERK6Rect2i
func variant_from_rect2i(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector3 github.com/splizard/godot.c__ZN7VariantC1ERK7Vector3
func variant_from_vector3(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector3i github.com/splizard/godot.c__ZN7VariantC1ERK8Vector3i
func variant_from_vector3i(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_transform2d github.com/splizard/godot.c__ZN7VariantC1ERK11Transform2D
func variant_from_transform2d(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector4 github.com/splizard/godot.c__ZN7VariantC1ERK7Vector4
func variant_from_vector4(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector4i github.com/splizard/godot.c__ZN7VariantC1ERK8Vector4i
func variant_from_vector4i(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_plane github.com/splizard/godot.c__ZN7VariantC1ERK5Plane
func variant_from_plane(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_quaternion github.com/splizard/godot.c__ZN7VariantC1ERK10Quaternion
func variant_from_quaternion(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_aabb github.com/splizard/godot.c__ZN7VariantC1ERK4AABB
func variant_from_aabb(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_basis github.com/splizard/godot.c__ZN7VariantC1ERK5Basis
func variant_from_basis(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_transform3d github.com/splizard/godot.c__ZN7VariantC1ERK11Transform3D
func variant_from_transform3d(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_projection github.com/splizard/godot.c__ZN7VariantC1ERK10Projection
func variant_from_projection(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_color github.com/splizard/godot.c__ZN7VariantC1ERK5Color
func variant_from_color(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_string_name github.com/splizard/godot.c__ZN7VariantC1ERK10StringName
func variant_from_string_name(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_node_path github.com/splizard/godot.c__ZN7VariantC1ERK8NodePath
func variant_from_node_path(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_rid github.com/splizard/godot.c__ZN7VariantC1ERK3RID
func variant_from_rid(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_object github.com/splizard/godot.c__ZN7VariantC1EPK6Object
func variant_from_object(result *Variant, object word)

//go:linkname variant_from_callable github.com/splizard/godot.c__ZN7VariantC1ERK8Callable
func variant_from_callable(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_signal github.com/splizard/godot.c__ZN7VariantC1ERK6Signal
func variant_from_signal(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_dictionary github.com/splizard/godot.c__ZN7VariantC1ERK10Dictionary
func variant_from_dictionary(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_array github.com/splizard/godot.c__ZN7VariantC1ERK5Array
func variant_from_array(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_bytes github.com/splizard/godot.c__ZN7VariantC1ERK6VectorIhE
func variant_from_bytes(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_int32s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorIiE
func variant_from_int32s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_int64s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorIlE
func variant_from_int64s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_float32s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorIfE
func variant_from_float32s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_float64s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorIdE
func variant_from_float64s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_strings github.com/splizard/godot.c__ZN7VariantC1ERK6VectorI6StringE
func variant_from_strings(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector2s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorI7Vector2E
func variant_from_vector2s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector3s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorI7Vector3E
func variant_from_vector3s(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_colors github.com/splizard/godot.c__ZN7VariantC1ERK6VectorI5ColorE
func variant_from_colors(result *Variant, value unsafe.Pointer)

//go:linkname variant_from_vector4s github.com/splizard/godot.c__ZN7VariantC1ERK6VectorI7Vector4E
func variant_from_vector4s(result *Variant, value unsafe.Pointer)

// From a variant to a value.

//go:linkname variant_to_bool github.com/splizard/godot.c__ZNK7VariantcvbEv
func variant_to_bool(self *Variant) uint8

//go:linkname variant_to_int github.com/splizard/godot.c__ZNK7VariantcvlEv
func variant_to_int(self *Variant) int64

//go:linkname variant_to_float github.com/splizard/godot.c__ZNK7VariantcvdEv
func variant_to_float(self *Variant) float64

//go:linkname variant_to_string github.com/splizard/godot.c__ZNK7Variantcv6StringEv
func variant_to_string(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector2 github.com/splizard/godot.c__ZNK7Variantcv7Vector2Ev
func variant_to_vector2(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector2i github.com/splizard/godot.c__ZNK7Variantcv8Vector2iEv
func variant_to_vector2i(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_rect2 github.com/splizard/godot.c__ZNK7Variantcv5Rect2Ev
func variant_to_rect2(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_rect2i github.com/splizard/godot.c__ZNK7Variantcv6Rect2iEv
func variant_to_rect2i(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector3 github.com/splizard/godot.c__ZNK7Variantcv7Vector3Ev
func variant_to_vector3(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector3i github.com/splizard/godot.c__ZNK7Variantcv8Vector3iEv
func variant_to_vector3i(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_transform2d github.com/splizard/godot.c__ZNK7Variantcv11Transform2DEv
func variant_to_transform2d(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector4 github.com/splizard/godot.c__ZNK7Variantcv7Vector4Ev
func variant_to_vector4(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector4i github.com/splizard/godot.c__ZNK7Variantcv8Vector4iEv
func variant_to_vector4i(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_plane github.com/splizard/godot.c__ZNK7Variantcv5PlaneEv
func variant_to_plane(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_quaternion github.com/splizard/godot.c__ZNK7Variantcv10QuaternionEv
func variant_to_quaternion(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_aabb github.com/splizard/godot.c__ZNK7Variantcv4AABBEv
func variant_to_aabb(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_basis github.com/splizard/godot.c__ZNK7Variantcv5BasisEv
func variant_to_basis(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_transform3d github.com/splizard/godot.c__ZNK7Variantcv11Transform3DEv
func variant_to_transform3d(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_projection github.com/splizard/godot.c__ZNK7Variantcv10ProjectionEv
func variant_to_projection(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_color github.com/splizard/godot.c__ZNK7Variantcv5ColorEv
func variant_to_color(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_string_name github.com/splizard/godot.c__ZNK7Variantcv10StringNameEv
func variant_to_string_name(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_node_path github.com/splizard/godot.c__ZNK7Variantcv8NodePathEv
func variant_to_node_path(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_rid github.com/splizard/godot.c__ZNK7Variantcv3RIDEv
func variant_to_rid(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_object github.com/splizard/godot.c__ZNK7VariantcvP6ObjectEv
func variant_to_object(self *Variant) word

//go:linkname variant_to_object_id github.com/splizard/godot.c__ZNK7Variantcv8ObjectIDEv
func variant_to_object_id(result *uint64, self *Variant)

//go:linkname variant_to_callable github.com/splizard/godot.c__ZNK7Variantcv8CallableEv
func variant_to_callable(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_signal github.com/splizard/godot.c__ZNK7Variantcv6SignalEv
func variant_to_signal(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_dictionary github.com/splizard/godot.c__ZNK7Variantcv10DictionaryEv
func variant_to_dictionary(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_array github.com/splizard/godot.c__ZNK7Variantcv5ArrayEv
func variant_to_array(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_bytes github.com/splizard/godot.c__ZNK7Variantcv6VectorIhEEv
func variant_to_bytes(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_int32s github.com/splizard/godot.c__ZNK7Variantcv6VectorIiEEv
func variant_to_int32s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_int64s github.com/splizard/godot.c__ZNK7Variantcv6VectorIlEEv
func variant_to_int64s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_float32s github.com/splizard/godot.c__ZNK7Variantcv6VectorIfEEv
func variant_to_float32s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_float64s github.com/splizard/godot.c__ZNK7Variantcv6VectorIdEEv
func variant_to_float64s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_strings github.com/splizard/godot.c__ZNK7Variantcv6VectorI6StringEEv
func variant_to_strings(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector2s github.com/splizard/godot.c__ZNK7Variantcv6VectorI7Vector2EEv
func variant_to_vector2s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector3s github.com/splizard/godot.c__ZNK7Variantcv6VectorI7Vector3EEv
func variant_to_vector3s(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_colors github.com/splizard/godot.c__ZNK7Variantcv6VectorI5ColorEEv
func variant_to_colors(result unsafe.Pointer, self *Variant)

//go:linkname variant_to_vector4s github.com/splizard/godot.c__ZNK7Variantcv6VectorI7Vector4EEv
func variant_to_vector4s(result unsafe.Pointer, self *Variant)

// Destructors.

//go:linkname string_destroy github.com/splizard/godot.c__ZN6StringD1Ev
func string_destroy(self unsafe.Pointer)

//go:linkname string_name_destroy github.com/splizard/godot.c__ZN10StringNameD1Ev
func string_name_destroy(self unsafe.Pointer)

//go:linkname node_path_destroy github.com/splizard/godot.c__ZN8NodePathD1Ev
func node_path_destroy(self unsafe.Pointer)

//go:linkname callable_destroy github.com/splizard/godot.c__ZN8CallableD1Ev
func callable_destroy(self unsafe.Pointer)

//go:linkname signal_destroy github.com/splizard/godot.c__ZN6SignalD1Ev
func signal_destroy(self unsafe.Pointer)

//go:linkname dictionary_destroy github.com/splizard/godot.c__ZN10DictionaryD1Ev
func dictionary_destroy(self unsafe.Pointer)

//go:linkname array_destroy github.com/splizard/godot.c__ZN5ArrayD1Ev
func array_destroy(self unsafe.Pointer)

//go:linkname bytes_destroy github.com/splizard/godot.c__ZN6VectorIhED1Ev
func bytes_destroy(self unsafe.Pointer)

//go:linkname int32s_destroy github.com/splizard/godot.c__ZN6VectorIiED1Ev
func int32s_destroy(self unsafe.Pointer)

//go:linkname int64s_destroy github.com/splizard/godot.c__ZN6VectorIlED1Ev
func int64s_destroy(self unsafe.Pointer)

//go:linkname float32s_destroy github.com/splizard/godot.c__ZN6VectorIfED1Ev
func float32s_destroy(self unsafe.Pointer)

//go:linkname float64s_destroy github.com/splizard/godot.c__ZN6VectorIdED1Ev
func float64s_destroy(self unsafe.Pointer)

//go:linkname strings_destroy github.com/splizard/godot.c__ZN6VectorI6StringED1Ev
func strings_destroy(self unsafe.Pointer)

//go:linkname vector2s_destroy github.com/splizard/godot.c__ZN6VectorI7Vector2ED1Ev
func vector2s_destroy(self unsafe.Pointer)

//go:linkname vector3s_destroy github.com/splizard/godot.c__ZN6VectorI7Vector3ED1Ev
func vector3s_destroy(self unsafe.Pointer)

//go:linkname colors_destroy github.com/splizard/godot.c__ZN6VectorI5ColorED1Ev
func colors_destroy(self unsafe.Pointer)

//go:linkname vector4s_destroy github.com/splizard/godot.c__ZN6VectorI7Vector4ED1Ev
func vector4s_destroy(self unsafe.Pointer)

// The elements of packed arrays, for writing.

//go:linkname bytes_ptrw github.com/splizard/godot.c__ZN6VectorIhE4ptrwEv
func bytes_ptrw(self *packed) unsafe.Pointer

//go:linkname int32s_ptrw github.com/splizard/godot.c__ZN6VectorIiE4ptrwEv
func int32s_ptrw(self *packed) unsafe.Pointer

//go:linkname int64s_ptrw github.com/splizard/godot.c__ZN6VectorIlE4ptrwEv
func int64s_ptrw(self *packed) unsafe.Pointer

//go:linkname float32s_ptrw github.com/splizard/godot.c__ZN6VectorIfE4ptrwEv
func float32s_ptrw(self *packed) unsafe.Pointer

//go:linkname float64s_ptrw github.com/splizard/godot.c__ZN6VectorIdE4ptrwEv
func float64s_ptrw(self *packed) unsafe.Pointer

//go:linkname strings_ptrw github.com/splizard/godot.c__ZN6VectorI6StringE4ptrwEv
func strings_ptrw(self *packed) unsafe.Pointer

//go:linkname vector2s_ptrw github.com/splizard/godot.c__ZN6VectorI7Vector2E4ptrwEv
func vector2s_ptrw(self *packed) unsafe.Pointer

//go:linkname vector3s_ptrw github.com/splizard/godot.c__ZN6VectorI7Vector3E4ptrwEv
func vector3s_ptrw(self *packed) unsafe.Pointer

//go:linkname colors_ptrw github.com/splizard/godot.c__ZN6VectorI5ColorE4ptrwEv
func colors_ptrw(self *packed) unsafe.Pointer

//go:linkname vector4s_ptrw github.com/splizard/godot.c__ZN6VectorI7Vector4E4ptrwEv
func vector4s_ptrw(self *packed) unsafe.Pointer

// Strings.

//go:linkname string_resize github.com/splizard/godot.c__ZN6String20resize_uninitializedEl
func string_resize(self *word, size int64) uint32

//go:linkname string_length github.com/splizard/godot.c__ZNK6String6lengthEv
func string_length(self *word) int32

//go:linkname string_ptrw github.com/splizard/godot.c__ZN6String4ptrwEv
func string_ptrw(self *word) *uint32

//go:linkname string_append github.com/splizard/godot.c__ZN6StringpLERKS_
func string_append(self, other *word) *word

//go:linkname string_append_rune github.com/splizard/godot.c__ZN6StringpLEDi
func string_append_rune(self *word, r uint32) *word

//go:linkname string_name_new github.com/splizard/godot.c__ZN10StringNameC1ERK6Stringb
func string_name_new(self, name *word, static uint8)

//go:linkname string_name_copy github.com/splizard/godot.c__ZN10StringNameC1ERKS_
func string_name_copy(self, from *word)

// Arrays and dictionaries.

//go:linkname array_at github.com/splizard/godot.c__ZNK5Array3getEi
func array_at(self *word, index int32) *Variant

//go:linkname array_set github.com/splizard/godot.c__ZN5Array3setEiRK7Variant
func array_set(self *word, index int32, value *Variant)

//go:linkname array_ref github.com/splizard/godot.c__ZNK5Array4_refERKS_
func array_ref(self, from *word)

//go:linkname array_set_typed github.com/splizard/godot.c__ZN5Array9set_typedEjRK10StringNameRK7Variant
func array_set_typed(self *word, vtype uint32, class *word, script *Variant)

//go:linkname dictionary_getptr github.com/splizard/godot.c__ZNK10Dictionary6getptrERK7Variant
func dictionary_getptr(self *word, key *Variant) *Variant

//go:linkname dictionary_set github.com/splizard/godot.c__ZN10Dictionary3setERK7VariantS2_
func dictionary_set(self *word, key, value *Variant) uint8

//go:linkname dictionary_set_typed github.com/splizard/godot.c__ZN10Dictionary9set_typedEjRK10StringNameRK7VariantjS2_S5_
func dictionary_set_typed(self *word, keyType uint32, keyClass *word, keyScript *Variant, valueType uint32, valueClass *word, valueScript *Variant)

// Objects.

//go:linkname class_exists github.com/splizard/godot.c__ZN7ClassDB12class_existsERK10StringName
func class_exists(name *word) uint8

//go:linkname class_is_parent github.com/splizard/godot.c__ZN7ClassDB15is_parent_classERK10StringNameS2_
func class_is_parent(class, inherits *word) uint8

//go:linkname class_instantiate github.com/splizard/godot.c__ZN7ClassDB52instantiate_without_postinitialization_with_refcountERK10StringName
func class_instantiate(name *word) word

//go:linkname class_get_method github.com/splizard/godot.c__ZN7ClassDB29get_method_with_compatibilityERK10StringNameS2_mPbS3_
func class_get_method(class, name *word, hash uint64, exists, deprecated *uint8) word

//go:linkname method_call github.com/splizard/godot.c_gd_method_call
func method_call(method, object word, args **Variant, count int32, result *Variant, err *Error)

//go:linkname method_get_argument github.com/splizard/godot.c_gd_method_argument
func method_get_argument(method word, argument int32) uint32

//go:linkname object_destroy github.com/splizard/godot.c__Z9memdeleteI6ObjectEP6Object
func object_destroy(object word)

//go:linkname object_get_class_name github.com/splizard/godot.c__ZNK6Object14get_class_nameEv
func object_get_class_name(object word) *word

//go:linkname object_get_instance_id github.com/splizard/godot.c__ZNK6Object15get_instance_idEv
func object_get_instance_id(result *uint64, object word)

//go:linkname object_by_id github.com/splizard/godot.c__ZN8ObjectDB12get_instanceE8ObjectID
func object_by_id(id *uint64) word

//go:linkname refcounted_reference github.com/splizard/godot.c__ZN10RefCounted9referenceEv
func refcounted_reference(object word) uint8

//go:linkname engine_singleton github.com/splizard/godot.c__ZN6Engine13get_singletonEv
func engine_singleton() word

//go:linkname engine_get_singleton github.com/splizard/godot.c__ZNK6Engine20get_singleton_objectERK10StringName
func engine_get_singleton(engine word, name *word) word

//go:linkname engine_version_info github.com/splizard/godot.c__ZNK6Engine16get_version_infoEv
func engine_version_info(result *word, engine word)

//go:linkname thread_is_main github.com/splizard/godot.c__ZN6Thread14is_main_threadEv
func thread_is_main() uint8

//go:linkname err_print_error github.com/splizard/godot.c__Z16_err_print_errorPKcS0_iS0_RK6Stringb16ErrorHandlerType
func err_print_error(fn, file *int8, line int32, text *int8, message *word, notifyEditor uint8, kind uint32)

// Engine memory, which is memory that C's malloc gives: what is in it is what
// the first use of it says, and the collector frees it.

// read copies size bytes from the engine's memory to dst.
func (ptr Pointer) read(dst unsafe.Pointer, size uintptr) {
	C.gd_copy(dst, ptr.raw, C.uint64_t(size))
}

// write copies size bytes from src to the engine's memory.
func (ptr MutablePointer) write(src unsafe.Pointer, size uintptr) {
	C.gd_copy(ptr.raw, src, C.uint64_t(size))
}

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() T { return *(*T)(ptr.raw) }

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) { *(*T)(ptr.raw) = v }

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	return MutablePointer{C.gd_alloc(C.uint64_t(size))}
}
func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	return MutablePointer{C.gd_resize(ptr.raw, C.uint64_t(size))}
}
func gd_memory_free(ptr MutablePointer, padded bool) { C.gd_release(ptr.raw) }
func gd_memory_clear(ptr MutablePointer, size int64) {
	C.gd_clear(ptr.raw, C.uint64_t(size))
}
func gd_memory_sizeof(native_struct word) (_ int64) { missing("gd_memory_sizeof"); return }

// versionInfo returns an entry of what Engine.get_version_info returns.
func versionInfo(key string) (value Variant) {
	var info word
	engine_version_info(&info, engine_singleton())
	text := UTF8.Decode(key)
	name := NewVariant(text)
	gd_dictionary_get(info, name, &value)
	name.Free()
	Free(text)
	dictionary_destroy(unsafe.Pointer(&info))
	return value
}

func versionText(key string) word {
	value := versionInfo(key)
	defer value.Free()
	return value.EngineString().raw
}

func gd_version_major() uint32     { v := versionInfo("major"); return uint32(variant_to_int(&v)) }
func gd_version_minor() uint32     { v := versionInfo("minor"); return uint32(variant_to_int(&v)) }
func gd_version_patch() uint32     { v := versionInfo("patch"); return uint32(variant_to_int(&v)) }
func gd_version_hex() uint32       { v := versionInfo("hex"); return uint32(variant_to_int(&v)) }
func gd_version_timestamp() uint64 { v := versionInfo("timestamp"); return uint64(variant_to_int(&v)) }
func gd_version_string() word      { return versionText("string") }
func gd_version_status() word      { return versionText("status") }
func gd_version_build() word       { return versionText("build") }
func gd_version_hash() word        { return versionText("hash") }

func gd_library_location() (_ word) { missing("gd_library_location"); return }

func gd_thread_is_main() bool { return thread_is_main() != 0 }

// ctext returns text as C has it.
func ctext(text string) *int8 {
	buf := make([]int8, len(text)+1)
	for i := range len(text) {
		buf[i] = int8(text[i])
	}
	return &buf[0]
}

func gd_log(level uint32, text string, code string, fn string, file string, line int32, notify_editor bool) {
	if code == "" { // the engine wants a description: the text is all there is
		code, text = text, ""
	}
	message := UTF8.Decode(text)
	err_print_error(ctext(fn), ctext(file), line, ctext(code), &message.raw, bool8(notify_editor), min(level, 2))
	Free(message)
}

// The text of a string is read and written where it is.

// runesOf returns the code points of a string, without the terminator.
func runesOf(s *word) []uint32 {
	n := string_length(s)
	if n <= 0 {
		return nil
	}
	return unsafe.Slice((*uint32)(*s), n)
}

// stringOf returns a new string with the code points.
func stringOf(text []rune) (s word) {
	if len(text) == 0 {
		return nil
	}
	string_resize(&s, int64(len(text))+1)
	buf := unsafe.Slice(string_ptrw(&s), len(text)+1)
	for i, r := range text {
		buf[i] = uint32(r)
	}
	buf[len(text)] = 0
	return s
}

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) word {
	if text == nil || size <= 0 {
		return nil
	}
	buf := unsafe.Slice((*byte)(text), size)
	var runes []rune
	switch Encoding(encoding) {
	case Latin1:
		runes = make([]rune, len(buf))
		for i, b := range buf {
			runes[i] = rune(b)
		}
	case UTF8:
		runes = []rune(string(buf))
	case UTF16, UTF16LE, UTF16BE:
		units := make([]uint16, len(buf)/2)
		for i := range units {
			lo, hi := buf[2*i], buf[2*i+1]
			if Encoding(encoding) == UTF16BE {
				lo, hi = hi, lo
			}
			units[i] = uint16(lo) | uint16(hi)<<8
		}
		runes = utf16.Decode(units)
	case UTF32, Wide:
		runes = make([]rune, len(buf)/4)
		for i := range runes {
			runes[i] = rune(uint32(buf[4*i]) | uint32(buf[4*i+1])<<8 | uint32(buf[4*i+2])<<16 | uint32(buf[4*i+3])<<24)
		}
	}
	return stringOf(runes)
}

func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) (n int64) {
	var out []byte
	if buf != nil && size > 0 {
		out = unsafe.Slice((*byte)(buf), size)
	}
	// put writes the bytes of one code unit if there is room for all of it.
	put := func(unit ...byte) {
		if n+int64(len(unit)) <= int64(len(out)) {
			copy(out[n:], unit)
		}
		n += int64(len(unit))
	}
	for _, r := range runesOf(&s) {
		switch Encoding(encoding) {
		case Latin1:
			if r > 0xFF {
				r = ' '
			}
			put(byte(r))
		case UTF8:
			var enc [utf8.UTFMax]byte
			put(enc[:utf8.EncodeRune(enc[:], rune(r))]...)
		case UTF16, UTF16LE, UTF16BE:
			if hi, lo := utf16.EncodeRune(rune(r)); hi != utf8.RuneError {
				put(byte(hi), byte(hi>>8))
				put(byte(lo), byte(lo>>8))
			} else {
				put(byte(r), byte(r>>8))
			}
		case UTF32, Wide:
			put(byte(r), byte(r>>8), byte(r>>16), byte(r>>24))
		}
	}
	return n
}

func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) (name word) {
	s := gd_string_decode(encoding, text, size)
	string_name_new(&name, &s, 0)
	string_destroy(unsafe.Pointer(&s))
	return name
}

func gd_string_at(s word, index int64) int32 {
	text := runesOf(&s)
	if index < 0 || index >= int64(len(text)) {
		return 0
	}
	return int32(text[index])
}
func gd_string_data(s word) Pointer { return Pointer{s} }
func gd_string_edit(s *word, index int64) MutablePointer {
	return MutablePointer{unsafe.Add(unsafe.Pointer(string_ptrw(s)), index*4)}
}
func gd_string_resize(s word, size int64) word {
	string_resize(&s, size)
	return s
}
func gd_string_append(s word, other word) word {
	string_append(&s, &other)
	return s
}
func gd_string_append_rune(s word, r rune) word {
	string_append_rune(&s, uint32(r))
	return s
}

// Variants.

func gd_variant_nil(result *Variant)     { *result = Variant{} }
func gd_variant_type(v Variant) uint32   { return uint32(v.raw._type) }
func gd_variant_free(v Variant)          { variant_destroy(&v) }
func gd_variant_bool(v Variant) bool     { return variant_booleanize(&v) != 0 }
func gd_variant_text(v Variant) (s word) { variant_stringify(&s, &v, 0); return s }
func gd_variant_hash(v Variant, recursion_count int64) int64 {
	return int64(variant_recursive_hash(&v, int32(recursion_count)))
}

func gd_variant_copy(v Variant, deep bool, result *Variant) {
	if deep {
		variant_duplicate(result, &v, 1)
	} else {
		variant_copy(result, &v)
	}
}

func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	switch variant.Type(vtype) {
	case variant.TypeBool:
		variant_from_bool(result, *(*uint8)(value))
	case variant.TypeInt:
		variant_from_int(result, *(*int64)(value))
	case variant.TypeFloat:
		variant_from_float(result, *(*float64)(value))
	case variant.TypeString:
		variant_from_string(result, value)
	case variant.TypeVector2:
		variant_from_vector2(result, value)
	case variant.TypeVector2i:
		variant_from_vector2i(result, value)
	case variant.TypeRect2:
		variant_from_rect2(result, value)
	case variant.TypeRect2i:
		variant_from_rect2i(result, value)
	case variant.TypeVector3:
		variant_from_vector3(result, value)
	case variant.TypeVector3i:
		variant_from_vector3i(result, value)
	case variant.TypeTransform2D:
		variant_from_transform2d(result, value)
	case variant.TypeVector4:
		variant_from_vector4(result, value)
	case variant.TypeVector4i:
		variant_from_vector4i(result, value)
	case variant.TypePlane:
		variant_from_plane(result, value)
	case variant.TypeQuaternion:
		variant_from_quaternion(result, value)
	case variant.TypeAABB:
		variant_from_aabb(result, value)
	case variant.TypeBasis:
		variant_from_basis(result, value)
	case variant.TypeTransform3D:
		variant_from_transform3d(result, value)
	case variant.TypeProjection:
		variant_from_projection(result, value)
	case variant.TypeColor:
		variant_from_color(result, value)
	case variant.TypeStringName:
		variant_from_string_name(result, value)
	case variant.TypeNodePath:
		variant_from_node_path(result, value)
	case variant.TypeRID:
		variant_from_rid(result, value)
	case variant.TypeObject:
		variant_from_object(result, *(*word)(value))
	case variant.TypeCallable:
		variant_from_callable(result, value)
	case variant.TypeSignal:
		variant_from_signal(result, value)
	case variant.TypeDictionary:
		variant_from_dictionary(result, value)
	case variant.TypeArray:
		variant_from_array(result, value)
	case variant.TypePackedByteArray:
		variant_from_bytes(result, value)
	case variant.TypePackedInt32Array:
		variant_from_int32s(result, value)
	case variant.TypePackedInt64Array:
		variant_from_int64s(result, value)
	case variant.TypePackedFloat32Array:
		variant_from_float32s(result, value)
	case variant.TypePackedFloat64Array:
		variant_from_float64s(result, value)
	case variant.TypePackedStringArray:
		variant_from_strings(result, value)
	case variant.TypePackedVector2Array:
		variant_from_vector2s(result, value)
	case variant.TypePackedVector3Array:
		variant_from_vector3s(result, value)
	case variant.TypePackedColorArray:
		variant_from_colors(result, value)
	case variant.TypePackedVector4Array:
		variant_from_vector4s(result, value)
	default:
		*result = Variant{}
	}
}

func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	switch variant.Type(vtype) {
	case variant.TypeBool:
		*(*uint8)(result) = variant_to_bool(&v)
	case variant.TypeInt:
		*(*int64)(result) = variant_to_int(&v)
	case variant.TypeFloat:
		*(*float64)(result) = variant_to_float(&v)
	case variant.TypeString:
		variant_to_string(result, &v)
	case variant.TypeVector2:
		variant_to_vector2(result, &v)
	case variant.TypeVector2i:
		variant_to_vector2i(result, &v)
	case variant.TypeRect2:
		variant_to_rect2(result, &v)
	case variant.TypeRect2i:
		variant_to_rect2i(result, &v)
	case variant.TypeVector3:
		variant_to_vector3(result, &v)
	case variant.TypeVector3i:
		variant_to_vector3i(result, &v)
	case variant.TypeTransform2D:
		variant_to_transform2d(result, &v)
	case variant.TypeVector4:
		variant_to_vector4(result, &v)
	case variant.TypeVector4i:
		variant_to_vector4i(result, &v)
	case variant.TypePlane:
		variant_to_plane(result, &v)
	case variant.TypeQuaternion:
		variant_to_quaternion(result, &v)
	case variant.TypeAABB:
		variant_to_aabb(result, &v)
	case variant.TypeBasis:
		variant_to_basis(result, &v)
	case variant.TypeTransform3D:
		variant_to_transform3d(result, &v)
	case variant.TypeProjection:
		variant_to_projection(result, &v)
	case variant.TypeColor:
		variant_to_color(result, &v)
	case variant.TypeStringName:
		variant_to_string_name(result, &v)
	case variant.TypeNodePath:
		variant_to_node_path(result, &v)
	case variant.TypeRID:
		variant_to_rid(result, &v)
	case variant.TypeObject:
		*(*word)(result) = variant_to_object(&v)
	case variant.TypeCallable:
		variant_to_callable(result, &v)
	case variant.TypeSignal:
		variant_to_signal(result, &v)
	case variant.TypeDictionary:
		variant_to_dictionary(result, &v)
	case variant.TypeArray:
		variant_to_array(result, &v)
	case variant.TypePackedByteArray:
		variant_to_bytes(result, &v)
	case variant.TypePackedInt32Array:
		variant_to_int32s(result, &v)
	case variant.TypePackedInt64Array:
		variant_to_int64s(result, &v)
	case variant.TypePackedFloat32Array:
		variant_to_float32s(result, &v)
	case variant.TypePackedFloat64Array:
		variant_to_float64s(result, &v)
	case variant.TypePackedStringArray:
		variant_to_strings(result, &v)
	case variant.TypePackedVector2Array:
		variant_to_vector2s(result, &v)
	case variant.TypePackedVector3Array:
		variant_to_vector3s(result, &v)
	case variant.TypePackedColorArray:
		variant_to_colors(result, &v)
	case variant.TypePackedVector4Array:
		variant_to_vector4s(result, &v)
	}
}

func gd_variant_data(vtype uint32, v Variant) (_ Pointer) { missing("gd_variant_data"); return }

func gd_variant_object_id(v Variant) (id uint64) {
	if variant.Type(gd_variant_type(v)) == variant.TypeObject {
		variant_to_object_id(&id, &v)
	}
	return id
}

// pointersTo returns the pointers to arguments that the engine takes them as.
func pointersTo(args []Variant) (**Variant, int32) {
	if len(args) == 0 {
		return nil, 0
	}
	frame := make([]*Variant, len(args))
	for i := range args {
		frame[i] = &args[i]
	}
	return &frame[0], int32(len(args))
}

func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	variant_callp(&v, &method, frame, count, result, err)
}
func gd_variant_evaluate(op uint32, a Variant, b Variant, result *Variant) bool {
	var valid uint8
	variant_evaluate(&op, &a, &b, result, &valid)
	return valid != 0
}
func gd_variant_has_method(v Variant, method word) bool {
	return variant_has_method(&v, &method) != 0
}
func gd_variant_hash_compare(a Variant, b Variant) bool {
	return variant_hash_compare(&a, &b, 0, 1) != 0
}
func gd_variant_get(v Variant, key Variant, result *Variant) bool {
	var valid uint8
	variant_get(result, &v, &key, &valid, nil)
	return valid != 0
}
func gd_variant_set(v *Variant, key Variant, value Variant) bool {
	var valid uint8
	variant_set(v, &key, &value, &valid, nil)
	return valid != 0
}
func gd_variant_get_named(v Variant, name word, result *Variant) bool {
	var valid uint8
	variant_get_named(result, &v, &name, &valid)
	return valid != 0
}
func gd_variant_set_named(v *Variant, name word, value Variant) bool {
	var valid uint8
	variant_set_named(v, &name, &value, &valid)
	return valid != 0
}
func gd_variant_get_keyed(v Variant, key Variant, result *Variant) bool {
	var valid uint8
	variant_get_keyed(result, &v, &key, &valid)
	return valid != 0
}
func gd_variant_set_keyed(v *Variant, key Variant, value Variant) bool {
	var valid uint8
	variant_set_keyed(v, &key, &value, &valid)
	return valid != 0
}
func gd_variant_has_key(v Variant, key Variant, valid *bool) bool {
	var ok uint8
	has := variant_has_key(&v, &key, &ok)
	if valid != nil {
		*valid = ok != 0
	}
	return has != 0
}
func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	var valid, oob uint8
	variant_get_indexed(result, &v, index, &valid, &oob)
	if out_of_bounds != nil {
		*out_of_bounds = oob != 0
	}
	return valid != 0 && oob == 0
}
func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	var valid, oob uint8
	variant_set_indexed(v, index, &value, &valid, &oob)
	if out_of_bounds != nil {
		*out_of_bounds = oob != 0
	}
	return valid != 0 && oob == 0
}
func gd_variant_iter_init(v Variant, iter *Variant) bool {
	var valid uint8
	return variant_iter_init(&v, iter, &valid) != 0 && valid != 0
}
func gd_variant_iter_next(v Variant, iter *Variant) bool {
	var valid uint8
	return variant_iter_next(&v, iter, &valid) != 0 && valid != 0
}
func gd_variant_iter_get(v Variant, iter Variant, result *Variant) bool {
	var valid uint8
	variant_iter_get(result, &v, &iter, &valid)
	return valid != 0
}

// Variant types.

func gd_type_name(vtype uint32) (name word) { type_get_name(&name, vtype); return name }
func gd_type_find(name word) uint32 {
	// The engine answers with the number of types for a name that is no type's.
	if vtype := type_by_name(&name); vtype < uint32(len(shapes)) {
		return vtype
	}
	return uint32(variant.TypeNil)
}
func gd_type_convertible(from uint32, to uint32, strict bool) bool {
	if strict {
		return type_can_convert_strict(from, to) != 0
	}
	return type_can_convert(from, to) != 0
}
func gd_type_has_member(vtype uint32, member word) bool {
	return type_has_member(vtype, &member) != 0
}
func gd_type_constant(vtype uint32, constant word, result *Variant) {
	var valid uint8
	type_get_constant(result, vtype, &constant, &valid)
}
func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	variant_construct(vtype, result, frame, count, err)
}
func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	variant_call_static(vtype, &method, frame, count, result, err)
}

// Calls with packed arguments are made with variants.

// boxed returns a variant of the value at p, which is of the type: for nil's
// type the value is a variant.
func boxed(vtype uint32, p unsafe.Pointer) (v Variant) {
	if variant.Type(vtype) == variant.TypeNil {
		variant_copy(&v, (*Variant)(p))
	} else {
		gd_variant_from(vtype, p, &v)
	}
	return v
}

// boxedArguments returns variants of the arguments at args, packed as shape
// says after its first skip codes, that are of the types that typeOf returns.
func boxedArguments(shape Shape, skip int, args unsafe.Pointer, typeOf func(i int32) uint32) []Variant {
	var values []Variant
	var offset uintptr
	for rest := shape >> (4 * skip); rest != 0; rest >>= 4 {
		align := uintptr(shapeAligns[rest&0xF])
		offset = (offset + align - 1) &^ (align - 1)
		values = append(values, boxed(typeOf(int32(len(values))), unsafe.Add(args, offset)))
		offset += uintptr(shapeSizes[rest&0xF])
	}
	return values
}

// release frees variants.
func release(values []Variant) {
	for i := range values {
		variant_destroy(&values[i])
	}
}

// unboxed writes the variant to result as a value of the type, and frees it.
func unboxed(vtype uint32, v *Variant, result unsafe.Pointer) {
	if variant.Type(vtype) == variant.TypeNil {
		*(*Variant)(result) = *v
		return
	}
	gd_variant_into(vtype, *v, result)
	variant_destroy(v)
}

// checkCall panics for a call that the engine could not make.
func checkCall(what string, err Error) {
	if err != (Error{}) {
		panic("gdunsafe: the engine does not make the call of " + what)
	}
}

// builtin is what the handle of a function of a builtin type points to.
type builtin struct {
	vtype uint32
	name  word // of the method or the member
	index int32
	op    uint32
	other uint32
	call  direct // if it is called directly
}

func gd_builtin_constructor_find(vtype uint32, n int64) word {
	if n < 0 || n >= int64(type_get_constructor_count(vtype)) {
		return nil
	}
	return word(&builtin{vtype: vtype, index: int32(n), call: directConstructors[constructorKey{variant.Type(vtype), int32(n)}]})
}
func gd_builtin_method_find(vtype uint32, method word, hash int64) word {
	if type_has_builtin_method(vtype, &method) == 0 {
		return nil
	}
	return word(&builtin{vtype: vtype, name: keptName(method), call: directMethod(vtype, method)})
}
func gd_builtin_operator_find(op uint32, a uint32, b uint32) word {
	return word(&builtin{vtype: a, other: b, op: op})
}
func gd_builtin_getter_find(vtype uint32, member word) word {
	if type_has_member(vtype, &member) == 0 {
		return nil
	}
	return word(&builtin{vtype: vtype, name: keptName(member)})
}
func gd_builtin_setter_find(vtype uint32, member word) word {
	return gd_builtin_getter_find(vtype, member)
}
func gd_utility_find(name word, hash int64) word {
	if utility_exists(&name) == 0 {
		return nil
	}
	return word(&builtin{name: keptName(name)})
}

// keptName returns a reference to a name that is kept for good.
func keptName(name word) (kept word) {
	string_name_copy(&kept, &name)
	return kept
}

func gd_builtin_construct(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	f := (*builtin)(fn)
	if f.call != nil {
		f.call(nil, args, result)
		return
	}
	values := boxedArguments(shape, 1, args, func(i int32) uint32 {
		return type_get_constructor_argument(f.vtype, f.index, i)
	})
	frame, count := pointersTo(values)
	var v Variant
	var err Error
	variant_construct(f.vtype, &v, frame, count, &err)
	checkCall("a constructor", err)
	release(values)
	unboxed(f.vtype, &v, result)
}

func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	f := (*builtin)(fn)
	if f.call != nil {
		f.call(self, args, result)
		return
	}
	vararg := type_is_builtin_method_vararg(f.vtype, &f.name) != 0
	values := boxedArguments(shape, 2, args, func(i int32) uint32 {
		if vararg {
			return uint32(variant.TypeNil)
		}
		return type_get_builtin_method_argument(f.vtype, &f.name, i)
	})
	frame, count := pointersTo(values)
	var v Variant
	var err Error
	if type_is_builtin_method_static(f.vtype, &f.name) != 0 {
		variant_call_static(f.vtype, &f.name, frame, count, &v, &err)
	} else {
		on := boxed(f.vtype, self)
		variant_callp(&on, &f.name, frame, count, &v, &err)
		if type_is_builtin_method_const(f.vtype, &f.name) == 0 {
			replace(f.vtype, self, on)
		}
		variant_destroy(&on)
	}
	checkCall("a builtin method", err)
	release(values)
	if shape&0xF != empty && result != nil {
		unboxed(type_get_builtin_method_result(f.vtype, &f.name), &v, result)
	} else {
		variant_destroy(&v)
	}
}

func gd_builtin_operate(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	f := (*builtin)(fn)
	values := boxedArguments(shape, 1, args, func(i int32) uint32 {
		if i == 0 {
			return f.vtype
		}
		return f.other
	})
	for len(values) < 2 {
		values = append(values, Variant{})
	}
	var v Variant
	var valid uint8
	variant_evaluate(&f.op, &values[0], &values[1], &v, &valid)
	release(values)
	unboxed(type_get_operator_result(f.op, f.vtype, f.other), &v, result)
}

func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	f := (*builtin)(fn)
	on := boxed(f.vtype, self)
	var v Variant
	var valid uint8
	variant_get_named(&v, &on, &f.name, &valid)
	variant_destroy(&on)
	unboxed(type_get_member_type(f.vtype, &f.name), &v, result)
}

// modify makes the value at self what edit makes of a variant of it.
func modify(vtype uint32, self unsafe.Pointer, edit func(on *Variant)) {
	on := boxed(vtype, self)
	edit(&on)
	replace(vtype, self, on)
	variant_destroy(&on)
}

// replace makes the value at self the variant's, freeing the one there was.
func replace(vtype uint32, self unsafe.Pointer, with Variant) {
	gd_builtin_free(vtype, self)
	// The engine constructs the value, in memory that has to be zero.
	switch shapes[vtype] {
	case ShapePointer:
		if vtype := variant.Type(vtype); vtype >= variant.TypeStringName || vtype == variant.TypeString {
			*(*word)(self) = nil
		}
	case ShapePackedArray:
		switch vtype := variant.Type(vtype); {
		case vtype == variant.TypeSignal:
			*(*signalWords)(self) = signalWords{}
		case vtype >= variant.TypePackedByteArray:
			*(*packed)(self) = packed{}
		}
	case ShapeCallable:
		*(*callableWords)(self) = callableWords{}
	}
	gd_variant_into(vtype, with, self)
}

func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	f := (*builtin)(fn)
	value := boxed(type_get_member_type(f.vtype, &f.name), args)
	modify(f.vtype, self, func(on *Variant) {
		var valid uint8
		variant_set_named(on, &f.name, &value, &valid)
	})
	variant_destroy(&value)
}

func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	on := boxed(vtype, self)
	var v Variant
	var valid, oob uint8
	variant_get_indexed(&v, &on, index, &valid, &oob)
	variant_destroy(&on)
	unboxed(type_get_element_type(vtype), &v, result)
}

func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	value := boxed(type_get_element_type(vtype), args)
	modify(vtype, self, func(on *Variant) {
		var valid, oob uint8
		variant_set_indexed(on, index, &value, &valid, &oob)
	})
	variant_destroy(&value)
}

func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	on := boxed(vtype, self)
	var v Variant
	var valid uint8
	variant_get_keyed(&v, &on, (*Variant)(args), &valid)
	variant_destroy(&on)
	*(*Variant)(result) = v
}

func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	pair := (*[2]Variant)(args)
	on := boxed(vtype, self) // a dictionary or an object, which is shared
	var valid uint8
	variant_set_keyed(&on, &pair[0], &pair[1], &valid)
	variant_destroy(&on)
}

func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	on := boxed(vtype, self)
	var valid uint8
	has := variant_has_key(&on, (*Variant)(args), &valid)
	variant_destroy(&on)
	return has != 0
}

func gd_builtin_free(vtype uint32, value unsafe.Pointer) {
	switch variant.Type(vtype) {
	case variant.TypeString:
		string_destroy(value)
	case variant.TypeStringName:
		string_name_destroy(value)
	case variant.TypeNodePath:
		node_path_destroy(value)
	case variant.TypeCallable:
		callable_destroy(value)
	case variant.TypeSignal:
		signal_destroy(value)
	case variant.TypeDictionary:
		dictionary_destroy(value)
	case variant.TypeArray:
		array_destroy(value)
	case variant.TypePackedByteArray:
		bytes_destroy(value)
	case variant.TypePackedInt32Array:
		int32s_destroy(value)
	case variant.TypePackedInt64Array:
		int64s_destroy(value)
	case variant.TypePackedFloat32Array:
		float32s_destroy(value)
	case variant.TypePackedFloat64Array:
		float64s_destroy(value)
	case variant.TypePackedStringArray:
		strings_destroy(value)
	case variant.TypePackedVector2Array:
		vector2s_destroy(value)
	case variant.TypePackedVector3Array:
		vector3s_destroy(value)
	case variant.TypePackedColorArray:
		colors_destroy(value)
	case variant.TypePackedVector4Array:
		vector4s_destroy(value)
	}
}

func gd_utility_call(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	f := (*builtin)(fn)
	vararg := utility_is_vararg(&f.name) != 0
	values := boxedArguments(shape, 1, args, func(i int32) uint32 {
		if vararg {
			return uint32(variant.TypeNil)
		}
		return utility_get_argument(&f.name, i)
	})
	frame, count := pointersTo(values)
	var v Variant
	var err Error
	utility_call(&f.name, &v, frame, count, &err)
	checkCall("a utility function", err)
	release(values)
	if shape&0xF != empty && result != nil {
		unboxed(utility_get_result(&f.name), &v, result)
	} else {
		variant_destroy(&v)
	}
}

// Arrays, dictionaries and packed arrays.

func gd_array_get(array word, index int64, result *Variant) {
	variant_copy(result, array_at(&array, int32(index)))
}
func gd_array_set(array word, index int64, value Variant) { array_set(&array, int32(index), &value) }
func gd_array_ref(array *word, from word)                 { array_ref(array, &from) }
func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	array_set_typed(&array, vtype, &class_name, &script)
}
func gd_dictionary_get(dictionary word, key Variant, result *Variant) bool {
	value := dictionary_getptr(&dictionary, &key)
	if value == nil {
		*result = Variant{}
		return false
	}
	variant_copy(result, value)
	return true
}
func gd_dictionary_set(dictionary word, key Variant, value Variant) {
	dictionary_set(&dictionary, &key, &value)
}
func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	dictionary_set_typed(&dictionary, key_type, &key_class, &key_script, value_type, &value_class, &value_script)
}

// packedSize returns the size of an element of a packed array.
func packedSize(vtype uint32) int64 {
	switch variant.Type(vtype) {
	case variant.TypePackedByteArray:
		return 1
	case variant.TypePackedInt32Array, variant.TypePackedFloat32Array:
		return 4
	case variant.TypePackedVector3Array:
		return 12
	case variant.TypePackedColorArray, variant.TypePackedVector4Array:
		return 16
	}
	return 8
}

func gd_packed_array_data(vtype uint32, array packed, index int64) Pointer {
	return Pointer{unsafe.Add(array.ptr, index*packedSize(vtype))}
}
func gd_packed_array_edit(vtype uint32, array *packed, index int64) MutablePointer {
	var data unsafe.Pointer
	switch variant.Type(vtype) {
	case variant.TypePackedByteArray:
		data = bytes_ptrw(array)
	case variant.TypePackedInt32Array:
		data = int32s_ptrw(array)
	case variant.TypePackedInt64Array:
		data = int64s_ptrw(array)
	case variant.TypePackedFloat32Array:
		data = float32s_ptrw(array)
	case variant.TypePackedFloat64Array:
		data = float64s_ptrw(array)
	case variant.TypePackedStringArray:
		data = strings_ptrw(array)
	case variant.TypePackedVector2Array:
		data = vector2s_ptrw(array)
	case variant.TypePackedVector3Array:
		data = vector3s_ptrw(array)
	case variant.TypePackedColorArray:
		data = colors_ptrw(array)
	case variant.TypePackedVector4Array:
		data = vector4s_ptrw(array)
	}
	return MutablePointer{unsafe.Add(data, index*packedSize(vtype))}
}

// Objects.

// A class's tag is its name, which is kept for good.
func gd_class_find(name word) word {
	if class_exists(&name) == 0 {
		return nil
	}
	return keptName(name)
}
func gd_method_find(class_name word, method word, hash int64) word {
	var exists, deprecated uint8
	return class_get_method(&class_name, &method, uint64(hash), &exists, &deprecated)
}
func gd_object_new(class_name word) word { return class_instantiate(&class_name) }
func gd_object_free(object word)         { object_destroy(object) }
func gd_object_class(object word) word {
	if object == nil {
		return nil
	}
	return keptName(*object_get_class_name(object))
}
func gd_object_cast(object word, to word) word {
	if object == nil || to == nil || class_is_parent(object_get_class_name(object), &to) == 0 {
		return nil
	}
	return object
}
func gd_object_id(object word) (id uint64) {
	if object != nil {
		object_get_instance_id(&id, object)
	}
	return id
}
func gd_object_from_id(id uint64) word   { return object_by_id(&id) }
func gd_object_singleton(name word) word { return engine_get_singleton(engine_singleton(), &name) }

func gd_object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	method_call(method, object, frame, count, result, err)
}

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: use
// struct{} for a method with no result.
//
// The call is made at once, on the caller's thread.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	values := boxedArguments(shape, 1, args, func(i int32) uint32 { return method_get_argument(method.raw, i) })
	var v Variant
	var err Error
	gd_object_call(method.raw, obj.raw, values, &v, &err)
	checkCall("a method", err)
	release(values)
	switch r := any(&result).(type) {
	case *struct{}:
		variant_destroy(&v)
	case *Variant:
		*r = v
	case *Object:
		r.raw = variant_to_object(&v)
		if gd_object_id(r.raw)>>63 != 0 {
			refcounted_reference(r.raw) // the variant's own is let go of
		}
		variant_destroy(&v)
	default:
		unboxed(uint32(typeOf(reflect.TypeFor[T]())), &v, unsafe.Pointer(&result))
	}
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use.
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) T {
	return obj.CallShaped[T](method, shape, args)
}

// What is not here yet.

func gd_method_call(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	missing("gd_method_call")
}

func gd_method_send(method word, object word, shape Shape, args unsafe.Pointer) {
	missing("gd_method_send")
}

func gd_method_call_now(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	missing("gd_method_call_now")
}

func gd_ref_get(ref Pointer) (_ word) {
	missing("gd_ref_get")
	return
}

func gd_object_associate(object word, association token) {
	missing("gd_object_associate")
}

func gd_object_dissociate(object word) {
	missing("gd_object_dissociate")
}

func gd_script_instance_new(instance token) (_ word) {
	missing("gd_script_instance_new")
	return
}

func gd_script_placeholder_new(language word, script word, owner word) (_ word) {
	missing("gd_script_placeholder_new")
	return
}

func gd_script_placeholder_update(placeholder word, properties word, values word) {
	missing("gd_script_placeholder_update")
}

func gd_object_set_script_instance(object word, instance word) {
	missing("gd_object_set_script_instance")
}

func gd_object_get_script_instance(object word, language word) (_ token) {
	missing("gd_object_get_script_instance")
	return
}

func gd_object_has_script_method(object word, method word) (_ bool) {
	missing("gd_object_has_script_method")
	return
}

func gd_object_call_script_method(object word, method word, args []Variant, result *Variant, err *Error) {
	missing("gd_object_call_script_method")
}

func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	missing("gd_script_property_add")
}

func gd_editor_add_documentation(xml string) {
	missing("gd_editor_add_documentation")
}

func gd_editor_add_plugin(class_name word) {
	missing("gd_editor_add_plugin")
}

func gd_editor_remove_plugin(class_name word) {
	missing("gd_editor_remove_plugin")
}

func gd_file_access_write(file word, buf []byte) {
	missing("gd_file_access_write")
}

func gd_file_access_read(file word, buf []byte) (_ int64) {
	missing("gd_file_access_read")
	return
}

func gd_image_data(image word) (_ Pointer) {
	missing("gd_image_data")
	return
}

func gd_image_edit(image word) (_ MutablePointer) {
	missing("gd_image_edit")
	return
}

func gd_image_byte(image word, offset int64) (_ byte) {
	missing("gd_image_byte")
	return
}

func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) (_ int64) {
	missing("gd_xml_parser_load")
	return
}

func gd_worker_thread_pool_add_task(pool word, task token, high_priority bool, description word) {
	missing("gd_worker_thread_pool_add_task")
}

func gd_worker_thread_pool_add_group_task(pool word, task token, elements int32, tasks int32, high_priority bool, description word) {
	missing("gd_worker_thread_pool_add_group_task")
}
