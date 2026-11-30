//go:build cpp && !precision_double

package gdunsafe

// The functions of the builtin types that are called directly, by their C++
// names: the ones that graphics.gd itself calls. The others are called with
// variants (see gd_builtin_call). A handle has its function from when it is
// looked up, so it does not matter who calls it.

import (
	"unsafe"

	"graphics.gd/variant"
)

// direct is a function of a builtin type: self is what it is a method of, args
// are its packed arguments, and result is memory that is zero, for what it
// returns or constructs.
type direct func(self, args, result unsafe.Pointer)

type methodKey struct {
	vtype variant.Type
	name  string
}

type constructorKey struct {
	vtype variant.Type
	index int32
}

// directMethod returns the function of a method, nil if it is not one of these.
func directMethod(vtype uint32, name word) direct {
	var text word
	string_name_text(unsafe.Pointer(&text), unsafe.Pointer(&name))
	method := UTF8.EncodeToString(String{raw: text})
	string_destroy(unsafe.Pointer(&text))
	return directMethods[methodKey{variant.Type(vtype), method}]
}

//go:linkname string_copy github.com/splizard/godot.c__ZN6StringC1ERKS_
func string_copy(self, from unsafe.Pointer)

//go:linkname string_substr github.com/splizard/godot.c__ZNK6String6substrEii
func string_substr(result, self unsafe.Pointer, from, chars int32)

//go:linkname string_casecmp_to github.com/splizard/godot.c__ZNK6String10casecmp_toERKS_
func string_casecmp_to(self, other unsafe.Pointer) int8

//go:linkname string_name_text github.com/splizard/godot.c__ZNK10StringNamecv6StringEv
func string_name_text(result, self unsafe.Pointer)

//go:linkname node_path_text github.com/splizard/godot.c__ZNK8NodePathcv6StringEv
func node_path_text(result, self unsafe.Pointer)

//go:linkname node_path_new github.com/splizard/godot.c__ZN8NodePathC1ERK6String
func node_path_new(self, text unsafe.Pointer)

//go:linkname signal_new github.com/splizard/godot.c__ZN6SignalC1EPK6ObjectRK10StringName
func signal_new(self unsafe.Pointer, object word, name unsafe.Pointer)

//go:linkname signal_connect github.com/splizard/godot.c__ZN6Signal7connectERK8Callablej
func signal_connect(self, callable unsafe.Pointer, flags uint32) uint32

//go:linkname signal_disconnect github.com/splizard/godot.c__ZN6Signal10disconnectERK8Callable
func signal_disconnect(self, callable unsafe.Pointer)

//go:linkname signal_get_name github.com/splizard/godot.c__ZNK6Signal8get_nameEv
func signal_get_name(result, self unsafe.Pointer)

//go:linkname signal_get_connections github.com/splizard/godot.c__ZNK6Signal15get_connectionsEv
func signal_get_connections(result, self unsafe.Pointer)

//go:linkname signal_get_object github.com/splizard/godot.c__ZNK6Signal10get_objectEv
func signal_get_object(self unsafe.Pointer) word

//go:linkname callable_get_method github.com/splizard/godot.c__ZNK8Callable10get_methodEv
func callable_get_method(result, self unsafe.Pointer)

//go:linkname callable_get_bound_arguments github.com/splizard/godot.c__ZNK8Callable19get_bound_argumentsEv
func callable_get_bound_arguments(result, self unsafe.Pointer)

//go:linkname callable_get_argument_count github.com/splizard/godot.c__ZNK8Callable18get_argument_countEPb
func callable_get_argument_count(self unsafe.Pointer, valid *uint8) int32

//go:linkname callable_bindv github.com/splizard/godot.c__ZN8Callable5bindvERK5Array
func callable_bindv(result, self, args unsafe.Pointer)

//go:linkname array_new github.com/splizard/godot.c__ZN5ArrayC1Ev
func array_new(self unsafe.Pointer)

//go:linkname array_size github.com/splizard/godot.c__ZNK5Array4sizeEv
func array_size(self unsafe.Pointer) int32

//go:linkname array_resize github.com/splizard/godot.c__ZN5Array6resizeEi
func array_resize(self unsafe.Pointer, size int32) uint32

//go:linkname array_is_read_only github.com/splizard/godot.c__ZNK5Array12is_read_onlyEv
func array_is_read_only(self unsafe.Pointer) uint8

//go:linkname array_make_read_only github.com/splizard/godot.c__ZN5Array14make_read_onlyEv
func array_make_read_only(self unsafe.Pointer)

//go:linkname dictionary_new github.com/splizard/godot.c__ZN10DictionaryC1Ev
func dictionary_new(self unsafe.Pointer)

//go:linkname dictionary_keys github.com/splizard/godot.c__ZNK10Dictionary4keysEv
func dictionary_keys(result, self unsafe.Pointer)

//go:linkname dictionary_has github.com/splizard/godot.c__ZNK10Dictionary3hasERK7Variant
func dictionary_has(self, key unsafe.Pointer) uint8

//go:linkname dictionary_clear github.com/splizard/godot.c__ZN10Dictionary5clearEv
func dictionary_clear(self unsafe.Pointer)

//go:linkname dictionary_sort github.com/splizard/godot.c__ZN10Dictionary4sortEv
func dictionary_sort(self unsafe.Pointer)

//go:linkname dictionary_erase github.com/splizard/godot.c__ZN10Dictionary5eraseERK7Variant
func dictionary_erase(self, key unsafe.Pointer) uint8

//go:linkname dictionary_hash github.com/splizard/godot.c__ZNK10Dictionary4hashEv
func dictionary_hash(self unsafe.Pointer) uint32

//go:linkname dictionary_size github.com/splizard/godot.c__ZNK10Dictionary4sizeEv
func dictionary_size(self unsafe.Pointer) int32

//go:linkname dictionary_is_read_only github.com/splizard/godot.c__ZNK10Dictionary12is_read_onlyEv
func dictionary_is_read_only(self unsafe.Pointer) uint8

//go:linkname dictionary_make_read_only github.com/splizard/godot.c__ZN10Dictionary14make_read_onlyEv
func dictionary_make_read_only(self unsafe.Pointer)

//go:linkname bytes_size github.com/splizard/godot.c__ZNK6VectorIhE4sizeEv
func bytes_size(self unsafe.Pointer) int64

//go:linkname bytes_resize github.com/splizard/godot.c__ZN6VectorIhE18resize_initializedEl
func bytes_resize(self unsafe.Pointer, size int64) uint32

//go:linkname bytes_set github.com/splizard/godot.c__ZN6VectorIhE3setElRKh
func bytes_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname bytes_copy github.com/splizard/godot.c__ZN6VectorIhEC1ERKS_
func bytes_copy(self, from unsafe.Pointer)

//go:linkname int32s_size github.com/splizard/godot.c__ZNK6VectorIiE4sizeEv
func int32s_size(self unsafe.Pointer) int64

//go:linkname int32s_resize github.com/splizard/godot.c__ZN6VectorIiE18resize_initializedEl
func int32s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname int32s_set github.com/splizard/godot.c__ZN6VectorIiE3setElRKi
func int32s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname int32s_copy github.com/splizard/godot.c__ZN6VectorIiEC1ERKS_
func int32s_copy(self, from unsafe.Pointer)

//go:linkname int64s_size github.com/splizard/godot.c__ZNK6VectorIlE4sizeEv
func int64s_size(self unsafe.Pointer) int64

//go:linkname int64s_resize github.com/splizard/godot.c__ZN6VectorIlE18resize_initializedEl
func int64s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname int64s_set github.com/splizard/godot.c__ZN6VectorIlE3setElRKl
func int64s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname int64s_copy github.com/splizard/godot.c__ZN6VectorIlEC1ERKS_
func int64s_copy(self, from unsafe.Pointer)

//go:linkname float32s_size github.com/splizard/godot.c__ZNK6VectorIfE4sizeEv
func float32s_size(self unsafe.Pointer) int64

//go:linkname float32s_resize github.com/splizard/godot.c__ZN6VectorIfE18resize_initializedEl
func float32s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname float32s_set github.com/splizard/godot.c__ZN6VectorIfE3setElRKf
func float32s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname float32s_copy github.com/splizard/godot.c__ZN6VectorIfEC1ERKS_
func float32s_copy(self, from unsafe.Pointer)

//go:linkname float64s_size github.com/splizard/godot.c__ZNK6VectorIdE4sizeEv
func float64s_size(self unsafe.Pointer) int64

//go:linkname float64s_resize github.com/splizard/godot.c__ZN6VectorIdE18resize_initializedEl
func float64s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname float64s_set github.com/splizard/godot.c__ZN6VectorIdE3setElRKd
func float64s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname float64s_copy github.com/splizard/godot.c__ZN6VectorIdEC1ERKS_
func float64s_copy(self, from unsafe.Pointer)

//go:linkname strings_size github.com/splizard/godot.c__ZNK6VectorI6StringE4sizeEv
func strings_size(self unsafe.Pointer) int64

//go:linkname strings_resize github.com/splizard/godot.c__ZN6VectorI6StringE18resize_initializedEl
func strings_resize(self unsafe.Pointer, size int64) uint32

//go:linkname strings_set github.com/splizard/godot.c__ZN6VectorI6StringE3setElRK6String
func strings_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname strings_copy github.com/splizard/godot.c__ZN6VectorI6StringEC1ERKS_
func strings_copy(self, from unsafe.Pointer)

//go:linkname vector2s_size github.com/splizard/godot.c__ZNK6VectorI7Vector2E4sizeEv
func vector2s_size(self unsafe.Pointer) int64

//go:linkname vector2s_resize github.com/splizard/godot.c__ZN6VectorI7Vector2E18resize_initializedEl
func vector2s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname vector2s_set github.com/splizard/godot.c__ZN6VectorI7Vector2E3setElRK7Vector2
func vector2s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname vector2s_copy github.com/splizard/godot.c__ZN6VectorI7Vector2EC1ERKS_
func vector2s_copy(self, from unsafe.Pointer)

//go:linkname vector3s_size github.com/splizard/godot.c__ZNK6VectorI7Vector3E4sizeEv
func vector3s_size(self unsafe.Pointer) int64

//go:linkname vector3s_resize github.com/splizard/godot.c__ZN6VectorI7Vector3E18resize_initializedEl
func vector3s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname vector3s_set github.com/splizard/godot.c__ZN6VectorI7Vector3E3setElRK7Vector3
func vector3s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname vector3s_copy github.com/splizard/godot.c__ZN6VectorI7Vector3EC1ERKS_
func vector3s_copy(self, from unsafe.Pointer)

//go:linkname colors_size github.com/splizard/godot.c__ZNK6VectorI5ColorE4sizeEv
func colors_size(self unsafe.Pointer) int64

//go:linkname colors_resize github.com/splizard/godot.c__ZN6VectorI5ColorE18resize_initializedEl
func colors_resize(self unsafe.Pointer, size int64) uint32

//go:linkname colors_set github.com/splizard/godot.c__ZN6VectorI5ColorE3setElRK5Color
func colors_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname colors_copy github.com/splizard/godot.c__ZN6VectorI5ColorEC1ERKS_
func colors_copy(self, from unsafe.Pointer)

//go:linkname vector4s_size github.com/splizard/godot.c__ZNK6VectorI7Vector4E4sizeEv
func vector4s_size(self unsafe.Pointer) int64

//go:linkname vector4s_resize github.com/splizard/godot.c__ZN6VectorI7Vector4E18resize_initializedEl
func vector4s_resize(self unsafe.Pointer, size int64) uint32

//go:linkname vector4s_set github.com/splizard/godot.c__ZN6VectorI7Vector4E3setElRK7Vector4
func vector4s_set(self unsafe.Pointer, index int64, value unsafe.Pointer)

//go:linkname vector4s_copy github.com/splizard/godot.c__ZN6VectorI7Vector4EC1ERKS_
func vector4s_copy(self, from unsafe.Pointer)

// intAt returns the integer at an offset of packed arguments.
func intAt(args unsafe.Pointer, offset uintptr) int64 { return *(*int64)(unsafe.Add(args, offset)) }

var directConstructors = map[constructorKey]direct{
	{variant.TypeString, 1}:     func(_, args, result unsafe.Pointer) { string_copy(result, args) },
	{variant.TypeString, 2}:     func(_, args, result unsafe.Pointer) { string_name_text(result, args) },
	{variant.TypeString, 3}:     func(_, args, result unsafe.Pointer) { node_path_text(result, args) },
	{variant.TypeStringName, 2}: func(_, args, result unsafe.Pointer) { string_name_new((*word)(result), (*word)(args), 0) },
	{variant.TypeNodePath, 2}:   func(_, args, result unsafe.Pointer) { node_path_new(result, args) },
	{variant.TypeSignal, 2}: func(_, args, result unsafe.Pointer) {
		signal_new(result, *(*word)(args), unsafe.Add(args, unsafe.Sizeof(args)))
	},
	{variant.TypeArray, 0}:      func(_, _, result unsafe.Pointer) { array_new(result) },
	{variant.TypeDictionary, 0}: func(_, _, result unsafe.Pointer) { dictionary_new(result) },

	// Empty packed arrays are zero.
	{variant.TypePackedByteArray, 0}:    func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedInt32Array, 0}:   func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedInt64Array, 0}:   func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedFloat32Array, 0}: func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedFloat64Array, 0}: func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedStringArray, 0}:  func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedVector2Array, 0}: func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedVector3Array, 0}: func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedColorArray, 0}:   func(_, _, _ unsafe.Pointer) {},
	{variant.TypePackedVector4Array, 0}: func(_, _, _ unsafe.Pointer) {},
}

// named returns a function that is given a name as the text of it.
func named(method func(text, args, result unsafe.Pointer)) direct {
	return func(self, args, result unsafe.Pointer) {
		var text word
		string_name_text(unsafe.Pointer(&text), self)
		method(unsafe.Pointer(&text), args, result)
		string_destroy(unsafe.Pointer(&text))
	}
}

func stringLength(self, _, result unsafe.Pointer) {
	*(*int64)(result) = int64(string_length((*word)(self)))
}
func stringSubstr(self, args, result unsafe.Pointer) {
	string_substr(result, self, int32(intAt(args, 0)), int32(intAt(args, 8)))
}
func stringCasecmpTo(self, args, result unsafe.Pointer) {
	*(*int64)(result) = int64(string_casecmp_to(self, args))
}

var directMethods = map[methodKey]direct{
	{variant.TypeString, "length"}:         stringLength,
	{variant.TypeString, "substr"}:         stringSubstr,
	{variant.TypeString, "casecmp_to"}:     stringCasecmpTo,
	{variant.TypeStringName, "length"}:     named(stringLength),
	{variant.TypeStringName, "substr"}:     named(stringSubstr),
	{variant.TypeStringName, "casecmp_to"}: named(stringCasecmpTo),

	{variant.TypeSignal, "connect"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(signal_connect(self, args, uint32(intAt(args, unsafe.Sizeof(callableWords{})))))
	},
	{variant.TypeSignal, "disconnect"}:      func(self, args, _ unsafe.Pointer) { signal_disconnect(self, args) },
	{variant.TypeSignal, "get_name"}:        func(self, _, result unsafe.Pointer) { signal_get_name(result, self) },
	{variant.TypeSignal, "get_connections"}: func(self, _, result unsafe.Pointer) { signal_get_connections(result, self) },
	{variant.TypeSignal, "get_object"}:      func(self, _, result unsafe.Pointer) { *(*word)(result) = signal_get_object(self) },

	{variant.TypeCallable, "get_method"}:          func(self, _, result unsafe.Pointer) { callable_get_method(result, self) },
	{variant.TypeCallable, "get_bound_arguments"}: func(self, _, result unsafe.Pointer) { callable_get_bound_arguments(result, self) },
	{variant.TypeCallable, "get_argument_count"}: func(self, _, result unsafe.Pointer) {
		*(*int64)(result) = int64(callable_get_argument_count(self, nil))
	},
	{variant.TypeCallable, "bindv"}: func(self, args, result unsafe.Pointer) { callable_bindv(result, self, args) },

	{variant.TypeArray, "size"}: func(self, _, result unsafe.Pointer) { *(*int64)(result) = int64(array_size(self)) },
	{variant.TypeArray, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(array_resize(self, int32(intAt(args, 0))))
	},
	{variant.TypeArray, "is_read_only"}:   func(self, _, result unsafe.Pointer) { *(*uint8)(result) = array_is_read_only(self) },
	{variant.TypeArray, "make_read_only"}: func(self, _, _ unsafe.Pointer) { array_make_read_only(self) },

	{variant.TypeDictionary, "keys"}:           func(self, _, result unsafe.Pointer) { dictionary_keys(result, self) },
	{variant.TypeDictionary, "has"}:            func(self, args, result unsafe.Pointer) { *(*uint8)(result) = dictionary_has(self, args) },
	{variant.TypeDictionary, "clear"}:          func(self, _, _ unsafe.Pointer) { dictionary_clear(self) },
	{variant.TypeDictionary, "sort"}:           func(self, _, _ unsafe.Pointer) { dictionary_sort(self) },
	{variant.TypeDictionary, "erase"}:          func(self, args, result unsafe.Pointer) { *(*uint8)(result) = dictionary_erase(self, args) },
	{variant.TypeDictionary, "hash"}:           func(self, _, result unsafe.Pointer) { *(*int64)(result) = int64(dictionary_hash(self)) },
	{variant.TypeDictionary, "size"}:           func(self, _, result unsafe.Pointer) { *(*int64)(result) = int64(dictionary_size(self)) },
	{variant.TypeDictionary, "is_read_only"}:   func(self, _, result unsafe.Pointer) { *(*uint8)(result) = dictionary_is_read_only(self) },
	{variant.TypeDictionary, "make_read_only"}: func(self, _, _ unsafe.Pointer) { dictionary_make_read_only(self) },

	{variant.TypePackedByteArray, "size"}:   func(self, _, result unsafe.Pointer) { *(*int64)(result) = bytes_size(self) },
	{variant.TypePackedByteArray, "resize"}: func(self, args, result unsafe.Pointer) { *(*int64)(result) = int64(bytes_resize(self, intAt(args, 0))) },
	{variant.TypePackedByteArray, "set"}: func(self, args, _ unsafe.Pointer) {
		value := uint8(*(*int64)(unsafe.Add(args, 8)))
		bytes_set(self, intAt(args, 0), unsafe.Pointer(&value))
	},
	{variant.TypePackedByteArray, "duplicate"}: func(self, _, result unsafe.Pointer) { bytes_copy(result, self) },
	{variant.TypePackedInt32Array, "size"}:     func(self, _, result unsafe.Pointer) { *(*int64)(result) = int32s_size(self) },
	{variant.TypePackedInt32Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(int32s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedInt32Array, "set"}: func(self, args, _ unsafe.Pointer) {
		value := int32(*(*int64)(unsafe.Add(args, 8)))
		int32s_set(self, intAt(args, 0), unsafe.Pointer(&value))
	},
	{variant.TypePackedInt32Array, "duplicate"}: func(self, _, result unsafe.Pointer) { int32s_copy(result, self) },
	{variant.TypePackedInt64Array, "size"}:      func(self, _, result unsafe.Pointer) { *(*int64)(result) = int64s_size(self) },
	{variant.TypePackedInt64Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(int64s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedInt64Array, "set"}:       func(self, args, _ unsafe.Pointer) { int64s_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedInt64Array, "duplicate"}: func(self, _, result unsafe.Pointer) { int64s_copy(result, self) },
	{variant.TypePackedFloat32Array, "size"}:    func(self, _, result unsafe.Pointer) { *(*int64)(result) = float32s_size(self) },
	{variant.TypePackedFloat32Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(float32s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedFloat32Array, "set"}: func(self, args, _ unsafe.Pointer) {
		value := float32(*(*float64)(unsafe.Add(args, 8)))
		float32s_set(self, intAt(args, 0), unsafe.Pointer(&value))
	},
	{variant.TypePackedFloat32Array, "duplicate"}: func(self, _, result unsafe.Pointer) { float32s_copy(result, self) },
	{variant.TypePackedFloat64Array, "size"}:      func(self, _, result unsafe.Pointer) { *(*int64)(result) = float64s_size(self) },
	{variant.TypePackedFloat64Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(float64s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedFloat64Array, "set"}:       func(self, args, _ unsafe.Pointer) { float64s_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedFloat64Array, "duplicate"}: func(self, _, result unsafe.Pointer) { float64s_copy(result, self) },
	{variant.TypePackedStringArray, "size"}:       func(self, _, result unsafe.Pointer) { *(*int64)(result) = strings_size(self) },
	{variant.TypePackedStringArray, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(strings_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedStringArray, "set"}:       func(self, args, _ unsafe.Pointer) { strings_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedStringArray, "duplicate"}: func(self, _, result unsafe.Pointer) { strings_copy(result, self) },
	{variant.TypePackedVector2Array, "size"}:     func(self, _, result unsafe.Pointer) { *(*int64)(result) = vector2s_size(self) },
	{variant.TypePackedVector2Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(vector2s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedVector2Array, "set"}:       func(self, args, _ unsafe.Pointer) { vector2s_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedVector2Array, "duplicate"}: func(self, _, result unsafe.Pointer) { vector2s_copy(result, self) },
	{variant.TypePackedVector3Array, "size"}:      func(self, _, result unsafe.Pointer) { *(*int64)(result) = vector3s_size(self) },
	{variant.TypePackedVector3Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(vector3s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedVector3Array, "set"}:       func(self, args, _ unsafe.Pointer) { vector3s_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedVector3Array, "duplicate"}: func(self, _, result unsafe.Pointer) { vector3s_copy(result, self) },
	{variant.TypePackedColorArray, "size"}:        func(self, _, result unsafe.Pointer) { *(*int64)(result) = colors_size(self) },
	{variant.TypePackedColorArray, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(colors_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedColorArray, "set"}:       func(self, args, _ unsafe.Pointer) { colors_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedColorArray, "duplicate"}: func(self, _, result unsafe.Pointer) { colors_copy(result, self) },
	{variant.TypePackedVector4Array, "size"}:    func(self, _, result unsafe.Pointer) { *(*int64)(result) = vector4s_size(self) },
	{variant.TypePackedVector4Array, "resize"}: func(self, args, result unsafe.Pointer) {
		*(*int64)(result) = int64(vector4s_resize(self, intAt(args, 0)))
	},
	{variant.TypePackedVector4Array, "set"}:       func(self, args, _ unsafe.Pointer) { vector4s_set(self, intAt(args, 0), unsafe.Add(args, 8)) },
	{variant.TypePackedVector4Array, "duplicate"}: func(self, _, result unsafe.Pointer) { vector4s_copy(result, self) },
}
