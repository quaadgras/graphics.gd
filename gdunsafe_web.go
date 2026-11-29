//go:build (!cgo || wasm) && !wasip1

package gdunsafe

// Where this package does not yet reach the engine itself (the web, a
// WebAssembly guest of the reloading host, a build without cgo) it is
// implemented with the table of functions in
// graphics.gd/internal/gdextension, which those platforms still fill in.
// The table's functions lend where this package's give: the differences are
// made up here. What the rest of the program does not use yet is left out,
// and panics.

import (
	"unsafe"

	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/ring"
	"graphics.gd/variant"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector4"
)

func missing(name string) { panic("gdunsafe: " + name + " is not available on this platform yet") }

// Init sets what the engine calls (there is one for the program). Here the
// engine was set up before the program started, so there is nothing more
// to do: the engine's pointers are not needed, and may be nil.
func Init(impl Extension, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return true
}

func xString(s word) gdextension.String   { return gdextension.String{gdextension.Pointer(s)} }
func xName(s word) gdextension.StringName { return gdextension.StringName{gdextension.Pointer(s)} }
func xArray(a word) gdextension.Array     { return gdextension.Array{gdextension.Pointer(a)} }
func xDictionary(d word) gdextension.Dictionary {
	return gdextension.Dictionary{gdextension.Pointer(d)}
}
func xObject(o word) gdextension.Object          { return gdextension.Object(o) }
func xVariant(v Variant) gdextension.Variant     { return gdextension.Variant(v) }
func xType(vtype uint32) gdextension.VariantType { return gdextension.VariantType(vtype) }
func xReturns[T any](p *T) gdextension.CallReturns[T] {
	return gdextension.CallReturns[T](unsafe.Pointer(p))
}
func xError(err *Error) gdextension.CallReturns[gdextension.CallError] {
	return gdextension.CallReturns[gdextension.CallError](unsafe.Pointer(err))
}
func xVariants(args []Variant) gdextension.CallAccepts[gdextension.Variant] {
	return gdextension.CallAccepts[gdextension.Variant](unsafe.Pointer(unsafe.SliceData(args)))
}
func xPacked[T gdextension.Packable](array packed) gdextension.PackedArray[T] {
	return *(*gdextension.PackedArray[T])(unsafe.Pointer(&array))
}

// Engine memory is read and written a few bytes at a time: the engine's
// address space is not this program's.

func (ptr Pointer) Read(dst unsafe.Pointer, size uintptr) {
	at, done := gdextension.Pointer(ptr), uintptr(0)
	for ; size-done >= 4; done += 4 {
		*(*uint32)(unsafe.Add(dst, done)) = gdextension.Host.Memory.Load.Uint32(at + gdextension.Pointer(done))
	}
	for ; size-done >= 2; done += 2 {
		*(*uint16)(unsafe.Add(dst, done)) = gdextension.Host.Memory.Load.Uint16(at + gdextension.Pointer(done))
	}
	for ; done < size; done++ {
		*(*uint8)(unsafe.Add(dst, done)) = gdextension.Host.Memory.Load.Byte(at + gdextension.Pointer(done))
	}
}

func (ptr MutablePointer) Write(src unsafe.Pointer, size uintptr) {
	at, done := gdextension.Pointer(ptr), uintptr(0)
	for ; size-done >= 8; done += 8 {
		gdextension.Host.Memory.Edit.Uint64(at+gdextension.Pointer(done), *(*uint64)(unsafe.Add(src, done)))
	}
	for ; size-done >= 4; done += 4 {
		gdextension.Host.Memory.Edit.Uint32(at+gdextension.Pointer(done), *(*uint32)(unsafe.Add(src, done)))
	}
	for ; size-done >= 2; done += 2 {
		gdextension.Host.Memory.Edit.Uint16(at+gdextension.Pointer(done), *(*uint16)(unsafe.Add(src, done)))
	}
	for ; done < size; done++ {
		gdextension.Host.Memory.Edit.Byte(at+gdextension.Pointer(done), *(*uint8)(unsafe.Add(src, done)))
	}
}

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() (v T) {
	Pointer(ptr).Read(unsafe.Pointer(&v), unsafe.Sizeof(v))
	return v
}

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) {
	MutablePointer(ptr).Write(unsafe.Pointer(&v), unsafe.Sizeof(v))
}

// Engine.

func gd_version_major() uint32 { return gdextension.Host.Version.Major() }
func gd_version_minor() uint32 { return gdextension.Host.Version.Minor() }
func gd_version_patch() uint32 { return gdextension.Host.Version.Patch() }
func gd_version_hex() uint32   { return gdextension.Host.Version.Hex() }
func gd_version_timestamp() (t uint64) {
	gdextension.Host.Version.Timestamp(xReturns(&t))
	return t
}
func gd_version_string() word   { return word(gdextension.Host.Version.String()[0]) }
func gd_version_status() word   { return word(gdextension.Host.Version.Status()[0]) }
func gd_version_build() word    { return word(gdextension.Host.Version.Build()[0]) }
func gd_version_hash() word     { return word(gdextension.Host.Version.Hash()[0]) }
func gd_library_location() word { return word(gdextension.Host.Library.Location()[0]) }
func gd_thread_is_main() bool   { return gdextension.Host.Threads.Main() }

func gd_log(level uint32, text, code, fn, file string, line int32, notify_editor bool) {
	if level == 1 { // a warning
		gdextension.Host.Log.Warning(text, code, fn, file, line, notify_editor)
		return
	}
	gdextension.Host.Log.Error(text, code, fn, file, line, notify_editor)
}

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	return MutablePointer(gdextension.Host.Memory.Malloc(int(size)))
}
func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	return MutablePointer(gdextension.Host.Memory.Resize(gdextension.Pointer(ptr), int(size)))
}
func gd_memory_free(ptr MutablePointer, padded bool) {
	gdextension.Host.Memory.Free(gdextension.Pointer(ptr))
}
func gd_memory_clear(ptr MutablePointer, size int64) {
	gdextension.Host.Memory.Clear(gdextension.Pointer(ptr), int(size))
}
func gd_memory_sizeof(native_struct word) int64 {
	return int64(gdextension.Host.Memory.Sizeof(xName(native_struct)))
}

// Strings.

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) word {
	s := unsafe.String((*byte)(text), size)
	switch Encoding(encoding) {
	case Latin1:
		return word(gdextension.Host.Strings.Decode.Latin1(s)[0])
	case UTF8:
		return word(gdextension.Host.Strings.Decode.UTF8(s)[0])
	case UTF16, UTF16LE:
		return word(gdextension.Host.Strings.Decode.UTF16(s, true)[0])
	case UTF16BE:
		return word(gdextension.Host.Strings.Decode.UTF16(s, false)[0])
	case UTF32:
		return word(gdextension.Host.Strings.Decode.UTF32(s)[0])
	default:
		return word(gdextension.Host.Strings.Decode.Wide(s)[0])
	}
}
func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) int64 {
	b := unsafe.Slice((*byte)(buf), size)
	switch Encoding(encoding) {
	case Latin1:
		return int64(gdextension.Host.Strings.Encode.Latin1(xString(s), b))
	case UTF8:
		return int64(gdextension.Host.Strings.Encode.UTF8(xString(s), b))
	case UTF16, UTF16LE, UTF16BE:
		return 2 * int64(gdextension.Host.Strings.Encode.UTF16(xString(s), b))
	case UTF32:
		return 4 * int64(gdextension.Host.Strings.Encode.UTF32(xString(s), b))
	default:
		return 4 * int64(gdextension.Host.Strings.Encode.Wide(xString(s), b))
	}
}
func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) word {
	s := unsafe.String((*byte)(text), size)
	if Encoding(encoding) == Latin1 {
		return word(gdextension.Host.Strings.Intern.Latin1(s)[0])
	}
	return word(gdextension.Host.Strings.Intern.UTF8(s)[0])
}
func gd_string_at(s word, index int64) int32 {
	return int32(gdextension.Host.Strings.Access(xString(s), int(index)))
}
func gd_string_data(s word) Pointer { return Pointer(gdextension.Host.Strings.Unsafe(xString(s))) }
func gd_string_edit(s *word, index int64) MutablePointer {
	missing("String.Edit")
	return 0
}
func gd_string_resize(s word, size int64) word {
	return word(gdextension.Host.Strings.Resize(xString(s), int(size))[0])
}
func gd_string_append(s, other word) word {
	return word(gdextension.Host.Strings.Append.String(xString(s), xString(other))[0])
}
func gd_string_append_rune(s word, r rune) word {
	return word(gdextension.Host.Strings.Append.Rune(xString(s), r)[0])
}

// Variants.

// shapeFor returns the shape of a value of a variant type.
func shapeFor(vtype uint32) Shape {
	switch variant.Type(vtype) {
	case variant.TypeNil:
		return empty
	case variant.TypeBool:
		return ShapeBool
	case variant.TypeInt:
		return ShapeInt
	case variant.TypeFloat:
		return ShapeFloat
	case variant.TypeString:
		return ShapeString
	case variant.TypeVector2:
		return ShapeVector2
	case variant.TypeVector2i:
		return ShapeVector2i
	case variant.TypeRect2:
		return ShapeRect2
	case variant.TypeRect2i:
		return ShapeRect2i
	case variant.TypeVector3:
		return ShapeVector3
	case variant.TypeVector3i:
		return ShapeVector3i
	case variant.TypeTransform2D:
		return ShapeTransform2D
	case variant.TypeVector4:
		return ShapeVector4
	case variant.TypeVector4i:
		return ShapeVector4i
	case variant.TypePlane:
		return ShapePlane
	case variant.TypeQuaternion:
		return ShapeQuaternion
	case variant.TypeAABB:
		return ShapeAABB
	case variant.TypeBasis:
		return ShapeBasis
	case variant.TypeTransform3D:
		return ShapeTransform3D
	case variant.TypeProjection:
		return ShapeProjection
	case variant.TypeColor:
		return ShapeColor
	case variant.TypeStringName:
		return ShapeStringName
	case variant.TypeNodePath:
		return ShapeNodePath
	case variant.TypeRID:
		return ShapeRID
	case variant.TypeObject:
		return ShapeObject
	case variant.TypeCallable:
		return ShapeCallable
	case variant.TypeSignal:
		return ShapeSignal
	case variant.TypeDictionary:
		return ShapeDictionary
	case variant.TypeArray:
		return ShapeArray
	default:
		return ShapePackedArray
	}
}

func gd_variant_nil(result *Variant) {
	gdextension.Host.Variants.Zero(gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_variant_type(v Variant) uint32 { return uint32(gdextension.Host.Variants.Type(xVariant(v))) }
func gd_variant_copy(v Variant, deep bool, result *Variant) {
	if deep {
		gdextension.Host.Variants.Deep.Copy(xVariant(v), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
		return
	}
	gdextension.Host.Variants.Copy(xVariant(v), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_variant_free(v Variant) { gdextension.Host.Variants.Unsafe.Free(xVariant(v)) }
func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	gdextension.Host.Variants.Unsafe.FromNative(xType(vtype), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)),
		gdextension.Shape(ShapeVariant|shapeFor(vtype)<<4), gdextension.CallAccepts[any](value))
}
func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	gdextension.Host.Variants.Unsafe.MakeNative(xType(vtype), xVariant(v),
		gdextension.Shape(shapeFor(vtype)|ShapeVariant<<4), gdextension.CallReturns[any](result))
}
func gd_variant_data(vtype uint32, v Variant) Pointer {
	return Pointer(gdextension.Host.Variants.Unsafe.InternalPointer(xType(vtype), xVariant(v)))
}
func gd_variant_object_id(v Variant) (id uint64) {
	gdextension.Host.Objects.ID.InsideVariant(xVariant(v), gdextension.CallReturns[gdextension.ObjectID](unsafe.Pointer(&id)))
	return id
}
func gd_variant_bool(v Variant) bool { return gdextension.Host.Variants.Bool(xVariant(v)) }
func gd_variant_text(v Variant) word { return word(gdextension.Host.Variants.Text(xVariant(v))[0]) }
func gd_variant_hash(v Variant, recursion_count int64) (hash int64) {
	gdextension.Host.Variants.Deep.Hash(xVariant(v), int(recursion_count), xReturns(&hash))
	return hash
}
func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	gdextension.Host.Variants.Call(xVariant(v), xName(method), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), len(args), xVariants(args), xError(err))
}
func gd_variant_evaluate(op uint32, a, b Variant, result *Variant) bool {
	return gdextension.Host.Variants.Eval(gdextension.VariantOperator(op), xVariant(a), xVariant(b), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_variant_has_method(v Variant, method word) bool {
	return gdextension.Host.Variants.Has.Method(xVariant(v), xName(method))
}
func gd_variant_hash_compare(a, b Variant) bool {
	missing("Variant.HashCompare")
	return false
}
func gd_variant_get(v, key Variant, result *Variant) bool {
	return gd_variant_get_keyed(v, key, result)
}
func gd_variant_set(v *Variant, key, value Variant) bool { return gd_variant_set_keyed(v, key, value) }
func gd_variant_get_named(v Variant, name word, result *Variant) bool {
	return gdextension.Host.Variants.Get.Field(xVariant(v), xName(name), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_variant_set_named(v *Variant, name word, value Variant) bool {
	return gdextension.Host.Variants.Set.Field(xVariant(*v), xName(name), xVariant(value))
}
func gd_variant_get_keyed(v, key Variant, result *Variant) bool {
	return gdextension.Host.Variants.Get.Index(xVariant(v), xVariant(key), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_variant_set_keyed(v *Variant, key, value Variant) bool {
	return gdextension.Host.Variants.Set.Index(xVariant(*v), xVariant(key), xVariant(value))
}
func gd_variant_has_key(v, key Variant, valid *bool) bool {
	*valid = true
	return gdextension.Host.Variants.Has.Index(xVariant(v), xVariant(key))
}
func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	var err Error
	ok := gdextension.Host.Variants.Get.Array(xVariant(v), int(index), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), xError(&err))
	*out_of_bounds = err.Failed()
	return ok
}
func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	var err Error
	ok := gdextension.Host.Variants.Set.Array(xVariant(*v), int(index), xVariant(value), xError(&err))
	*out_of_bounds = err.Failed()
	return ok
}
func gd_variant_iter_init(v Variant, iter *Variant) bool {
	var err Error
	gdextension.Host.Iterators.Make(xVariant(v), gdextension.CallReturns[gdextension.Iterator](unsafe.Pointer(iter)), xError(&err))
	return !err.Failed()
}
func gd_variant_iter_next(v Variant, iter *Variant) bool {
	var err Error
	return gdextension.Host.Iterators.Next(xVariant(v), gdextension.CallMutates[gdextension.Iterator](unsafe.Pointer(iter)), xError(&err))
}
func gd_variant_iter_get(v, iter Variant, result *Variant) bool {
	var err Error
	gdextension.Host.Iterators.Load(xVariant(v), gdextension.Iterator(iter), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), xError(&err))
	return !err.Failed()
}

// Variant types.

func gd_type_name(vtype uint32) word {
	return word(gdextension.Host.Builtin.Types.Name(xType(vtype))[0])
}
// gd_type_find compares the name with each type's, as the table has no
// way to look one up.
func gd_type_find(name word) uint32 {
	want := UTF8.Text(String{raw: name})
	for vtype := variant.TypeBool; vtype <= variant.TypePackedVector4Array; vtype++ {
		typeName := String{raw: gd_type_name(uint32(vtype))}
		found := UTF8.Text(typeName) == want
		Free(typeName)
		if found {
			return uint32(vtype)
		}
	}
	return 0
}
func gd_type_convertible(from, to uint32, strict bool) bool {
	return gdextension.Host.Builtin.Types.Convertable(xType(from), xType(to), strict)
}
func gd_type_has_member(vtype uint32, member word) bool {
	return gdextension.Host.Builtin.Types.HasProperty(xType(vtype), xName(member))
}
func gd_type_constant(vtype uint32, constant word, result *Variant) {
	gdextension.Host.Builtin.Types.FetchConstant(xType(vtype), xName(constant), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)))
}
func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	gdextension.Host.Builtin.Types.Make(xType(vtype), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), len(args), xVariants(args), xError(err))
}
func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	gdextension.Host.Builtin.Types.Call(xType(vtype), xName(method), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), len(args), xVariants(args), xError(err))
}

// Builtin functions.

func gd_builtin_constructor_find(vtype uint32, n int64) word {
	return word(gdextension.Host.Builtin.Types.Constructor(xType(vtype), int(n)))
}
func gd_builtin_method_find(vtype uint32, method word, hash int64) word {
	return word(gdextension.Host.Builtin.Types.Method(xType(vtype), xName(method), hash))
}
func gd_builtin_operator_find(op, a, b uint32) word {
	return word(gdextension.Host.Builtin.Types.Evaluator(gdextension.VariantOperator(op), xType(a), xType(b)))
}
func gd_builtin_getter_find(vtype uint32, member word) word {
	return word(gdextension.Host.Builtin.Types.Getter(xType(vtype), xName(member)))
}
func gd_builtin_setter_find(vtype uint32, member word) word {
	return word(gdextension.Host.Builtin.Types.Setter(xType(vtype), xName(member)))
}
func gd_utility_find(name word, hash int64) word {
	return word(gdextension.Host.Builtin.Functions.Name(xName(name), hash))
}

func gd_builtin_construct(fn word, shape Shape, args, result unsafe.Pointer) {
	gdextension.Host.Builtin.Types.Unsafe.Make(gdextension.FunctionID(fn), gdextension.CallReturns[any](result), gdextension.Shape(shape), gdextension.CallAccepts[any](args))
}
func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	gdextension.Host.Builtin.Types.Unsafe.Call(gdextension.CallMutates[any](self), gdextension.MethodForBuiltinType(fn), gdextension.CallReturns[any](result), gdextension.Shape(shape), gdextension.CallAccepts[any](args))
}
func gd_builtin_operate(fn word, shape Shape, args, result unsafe.Pointer) {
	gdextension.Host.Variants.Unsafe.Eval(gdextension.FunctionID(fn), gdextension.CallReturns[any](result), gdextension.Shape(shape), gdextension.CallAccepts[any](args))
}
func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	missing("Getter.Call")
}
func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	missing("Setter.Call")
}
func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	missing("Index")
}
func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	missing("SetIndex")
}
func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	missing("Lookup")
}
func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	missing("Insert")
}
func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	missing("HasKey")
	return false
}
func gd_builtin_free(vtype uint32, value unsafe.Pointer) {
	gdextension.Host.Builtin.Types.Unsafe.Free(xType(vtype), gdextension.Shape(shapeFor(vtype)<<4), gdextension.CallAccepts[any](value))
}
func gd_utility_call(fn word, shape Shape, args, result unsafe.Pointer) {
	gdextension.Host.Builtin.Functions.Call(gdextension.FunctionID(fn), gdextension.CallReturns[any](result), gdextension.Shape(shape), gdextension.CallAccepts[any](args))
}

// Arrays, dictionaries and packed arrays. The table lends the elements it
// returns and takes over the ones it is given.

func gd_array_get(array word, index int64, result *Variant) {
	var lent Variant
	gdextension.Host.Array.Get(xArray(array), int(index), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(&lent)))
	gd_variant_copy(lent, false, result)
}
func gd_array_set(array word, index int64, value Variant) {
	var given Variant
	gd_variant_copy(value, false, &given)
	gdextension.Host.Array.Set(xArray(array), int(index), xVariant(given))
}
func gd_array_ref(array *word, from word) { missing("Array.Ref") }
func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	gdextension.Host.Builtin.Types.SetupArray(xArray(array), xType(vtype), xName(class_name), xVariant(script))
}
func gd_dictionary_get(dictionary word, key Variant, result *Variant) bool {
	var lent Variant
	gdextension.Host.Dictionaries.Get(xDictionary(dictionary), xVariant(key), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(&lent)))
	gd_variant_copy(lent, false, result)
	return true
}
func gd_dictionary_set(dictionary word, key, value Variant) {
	var given Variant
	gd_variant_copy(value, false, &given)
	gdextension.Host.Dictionaries.Set(xDictionary(dictionary), xVariant(key), xVariant(given))
}
func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	gdextension.Host.Builtin.Types.SetupDictionary(xDictionary(dictionary), xType(key_type), xName(key_class), xVariant(key_script), xType(value_type), xName(value_class), xVariant(value_script))
}
func gd_packed_array_data(vtype uint32, array packed, index int64) Pointer {
	var base gdextension.Pointer
	var size int64
	switch variant.Type(vtype) {
	case variant.TypePackedByteArray:
		base, size = gdextension.Host.Packed.Bytes.Unsafe(xPacked[byte](array)), 1
	case variant.TypePackedInt32Array:
		base, size = gdextension.Host.Packed.Int32s.Unsafe(xPacked[int32](array)), 4
	case variant.TypePackedInt64Array:
		base, size = gdextension.Host.Packed.Int64s.Unsafe(xPacked[int64](array)), 8
	case variant.TypePackedFloat32Array:
		base, size = gdextension.Host.Packed.Float32s.Unsafe(xPacked[float32](array)), 4
	case variant.TypePackedFloat64Array:
		base, size = gdextension.Host.Packed.Float64s.Unsafe(xPacked[float64](array)), 8
	case variant.TypePackedStringArray:
		base, size = gdextension.Host.Packed.Strings.Unsafe(xPacked[gdextension.String](array)), int64(unsafe.Sizeof(word(0)))
	case variant.TypePackedVector2Array:
		base, size = gdextension.Host.Packed.Vector2s.Unsafe(*(*gdextension.PackedArray[Vector2.XY])(unsafe.Pointer(&array))), int64(shapeSizes[ShapeVector2])
	case variant.TypePackedVector3Array:
		base, size = gdextension.Host.Packed.Vector3s.Unsafe(*(*gdextension.PackedArray[Vector3.XYZ])(unsafe.Pointer(&array))), int64(shapeSizes[ShapeVector3])
	case variant.TypePackedColorArray:
		base, size = gdextension.Host.Packed.Colors.Unsafe(*(*gdextension.PackedArray[Color.RGBA])(unsafe.Pointer(&array))), 16
	case variant.TypePackedVector4Array:
		base, size = gdextension.Host.Packed.Vector4s.Unsafe(*(*gdextension.PackedArray[Vector4.XYZW])(unsafe.Pointer(&array))), int64(shapeSizes[ShapeVector4])
	}
	return Pointer(base) + Pointer(index*size)
}
func gd_packed_array_edit(vtype uint32, array *packed, index int64) MutablePointer {
	return MutablePointer(gd_packed_array_data(vtype, *array, index))
}

// Objects.

func gd_class_find(name word) word { return word(gdextension.Host.Objects.Type(xName(name))) }
func gd_method_find(class_name, method word, hash int64) word {
	return word(gdextension.Host.Objects.Method.Lookup(xName(class_name), xName(method), hash))
}
func gd_object_new(class_name word) word {
	return word(gdextension.Host.Objects.Make(xName(class_name)))
}
func gd_object_free(object word) { gdextension.Host.Objects.Unsafe.Free(xObject(object)) }
func gd_object_class(object word) word {
	return word(gdextension.Host.Objects.Name(xObject(object))[0])
}
func gd_object_cast(object, to word) word {
	return word(gdextension.Host.Objects.Cast(xObject(object), gdextension.ObjectType(to)))
}
func gd_object_id(object word) (id uint64) {
	gdextension.Host.Objects.ID.Get(xObject(object), gdextension.CallReturns[gdextension.ObjectID](unsafe.Pointer(&id)))
	return id
}
func gd_object_from_id(id uint64) word {
	return word(gdextension.Host.Objects.Lookup(gdextension.ObjectID(id)))
}
func gd_object_singleton(name word) word {
	return word(gdextension.Host.Objects.Global(xName(name)))
}

func gd_method_send(method, object word, shape Shape, args unsafe.Pointer) {
	ring.Main.Buffer(uintptr(object), uintptr(method), uint64(shape), args, 0)
}
func gd_method_call(method, object word, shape Shape, args, result unsafe.Pointer) {
	if ring.Main.Pending() {
		ring.Main.Flush()
	}
	gd_method_call_now(method, object, shape, args, result)
}
func gd_method_call_now(method, object word, shape Shape, args, result unsafe.Pointer) {
	gdextension.Host.Objects.Unsafe.Call(xObject(object), gdextension.MethodForClass(method), gdextension.CallReturns[any](result), gdextension.Shape(shape), gdextension.CallAccepts[any](args))
}

// ShapedCall calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: see the
// one that cgo builds have.
func (obj Object) ShapedCall[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	if unsafe.Sizeof(result) == 0 {
		gd_method_send(method.raw, obj.raw, shape, args)
		return result
	}
	gd_method_call(method.raw, obj.raw, shape, args, unsafe.Pointer(&result))
	return result
}

// ShapedCallNow is [Object.ShapedCall] at once, whatever calls are being held
// back.
func (obj Object) ShapedCallNow[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	gd_method_call_now(method.raw, obj.raw, shape, args, unsafe.Pointer(&result))
	return result
}

func gd_object_call(method, object word, args []Variant, result *Variant, err *Error) {
	gdextension.Host.Objects.Call(xObject(object), gdextension.MethodForClass(method), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), len(args), xVariants(args), xError(err))
}
func gd_ref_get(ref Pointer) word {
	return word(gdextension.Host.RefCounted.Get(gdextension.RefCounted(ref)))
}
func gd_ref_set(ref MutablePointer, object word) {
	gdextension.Host.RefCounted.Set(gdextension.RefCounted(ref), xObject(object))
}

// Lifecycle: the table's callbacks are answered from this package's.

func init() {
	gdextension.On.Engine.Init = func(level gdextension.InitializationLevel) {
		if extension != nil {
			extension.EngineInit(InitializationLevel(level))
		}
	}
	gdextension.On.Engine.Exit = func(level gdextension.InitializationLevel) {
		if extension != nil {
			extension.EngineExit(InitializationLevel(level))
		}
	}
	gdextension.On.MainLoop.FirstFrame = func() {
		if extension != nil {
			extension.FirstFrame()
		}
	}
	gdextension.On.MainLoop.EveryFrame = func() {
		if extension != nil {
			extension.EveryFrame()
		}
	}
	gdextension.On.MainLoop.FinalFrame = func() {
		if extension != nil {
			extension.FinalFrame()
		}
	}
}

// Callables: the table's callbacks are answered from this package's.

func init() {
	gdextension.On.Callables = gdextension.CallbacksForCallables{
		Call: func(fn gdextension.FunctionID, result gdextension.Returns[gdextension.Variant], arg_count int, args gdextension.Accepts[gdextension.Variant], call_error gdextension.Returns[gdextension.CallError]) {
			v, err := callables.Get(word(fn)).Call(Variants{first: PointerTo[PointerTo[Variant]](args), count: arg_count})
			MutablePointerTo[Variant](result).Set(v)
			MutablePointerTo[Error](call_error).Set(err)
		},
		Validation: func(fn gdextension.FunctionID) bool { return callables.Get(word(fn)).IsValid() },
		Free: func(fn gdextension.FunctionID) {
			if freed, ok := callables.Get(word(fn)).(interface{ Free() }); ok {
				freed.Free()
			}
			callables.Del(word(fn))
		},
		Hash: func(fn gdextension.FunctionID) uint32 { return callables.Get(word(fn)).Hash() },
		Compare: func(fn, other gdextension.FunctionID) bool {
			return callables.Get(word(fn)).Compare(callables.Get(word(other))) == 0
		},
		LessThan: func(fn, other gdextension.FunctionID) bool {
			return callables.Get(word(fn)).Compare(callables.Get(word(other))) < 0
		},
		Stringify: func(fn gdextension.FunctionID, err gdextension.Returns[gdextension.CallError]) gdextension.String {
			return xString(callables.Get(word(fn)).UnsafeString().raw)
		},
		ArgumentCount: func(fn gdextension.FunctionID, err gdextension.Returns[gdextension.CallError]) int {
			return callables.Get(word(fn)).ArgumentCount()
		},
	}
}

func gd_callable_new(id word, object_id uint64, result *Callable) {
	gdextension.Host.Callables.Create(gdextension.FunctionID(id), gdextension.ObjectID(object_id), gdextension.CallReturns[gdextension.Callable](unsafe.Pointer(result)))
}
func gd_callable_get_id(callable [2]uint64) word {
	return word(gdextension.Host.Callables.Lookup(gdextension.Callable(callable)))
}

// Extension classes. The table's lists and registrations are this package's
// own, and its callbacks are answered by the [Extension].

func gd_property_list_new(capacity int64) word {
	return word(gdextension.Host.ClassDB.PropertyList.Make(int(capacity)))
}
func gd_property_list_push(list word, vtype uint32, name, class_name word, hint uint32, hint_string word, usage, meta uint32) {
	gdextension.Host.ClassDB.PropertyList.Push(gdextension.PropertyList(list), xType(vtype), xName(name), xName(class_name), hint, xString(hint_string), usage, gdextension.ArgumentMetadata(meta))
}
func gd_property_list_free(list word) {
	gdextension.Host.ClassDB.PropertyList.Free(gdextension.PropertyList(list))
}
func gd_property_info_type(info word) uint32 {
	return uint32(gdextension.Host.ClassDB.PropertyList.Info.Type(gdextension.PropertyList(info)))
}

// The table answers with where a name is kept, not with the name.
func gd_property_info_name(info word) word {
	return PointerTo[StringName](gdextension.Host.ClassDB.PropertyList.Info.Name(gdextension.PropertyList(info))[0]).Get().raw
}
func gd_property_info_class_name(info word) word {
	return PointerTo[StringName](gdextension.Host.ClassDB.PropertyList.Info.ClassName(gdextension.PropertyList(info))[0]).Get().raw
}
func gd_property_info_hint(info word) uint32 {
	return gdextension.Host.ClassDB.PropertyList.Info.Hint(gdextension.PropertyList(info))
}
func gd_property_info_hint_string(info word) word {
	return PointerTo[StringName](gdextension.Host.ClassDB.PropertyList.Info.HinString(gdextension.PropertyList(info))[0]).Get().raw
}
func gd_property_info_usage(info word) uint32 {
	return gdextension.Host.ClassDB.PropertyList.Info.Usage(gdextension.PropertyList(info))
}
func gd_property_info_set(info word, vtype uint32, name, class_name word, hint uint32, hint_string word, usage uint32) {
	missing("changing a property as it is validated")
}
func gd_method_list_new(capacity int64) word {
	return word(gdextension.Host.ClassDB.MethodList.Make(int(capacity)))
}
func gd_method_list_push(list, name, function word, flags uint32, result, arguments word, default_count int64, defaults Pointer) {
	// the table takes the default arguments from this program's memory.
	values := make([]Variant, default_count)
	if default_count > 0 {
		defaults.Read(unsafe.Pointer(unsafe.SliceData(values)), unsafe.Sizeof(Variant{})*uintptr(default_count))
	}
	gdextension.Host.ClassDB.MethodList.Push(gdextension.MethodList(list), xName(name), gdextension.FunctionID(function), gdextension.MethodFlags(flags),
		gdextension.PropertyList(result), gdextension.PropertyList(arguments), int(default_count), xVariants(values))
}
func gd_method_list_free(list word) {
	gdextension.Host.ClassDB.MethodList.Free(gdextension.MethodList(list))
}
func gd_class_register(name, parent, id word, is_virtual, is_abstract, is_exposed, is_runtime bool, icon_path word) {
	gdextension.Host.ClassDB.Register.Class(xName(name), xName(parent), gdextension.ExtensionClassID(id), is_virtual, is_abstract, is_exposed, is_runtime, xString(icon_path))
}
func gd_class_unregister(name word) { gdextension.Host.ClassDB.Register.Removal(xName(name)) }
func gd_class_register_methods(class_name, methods word) {
	gdextension.Host.ClassDB.Register.Methods(xName(class_name), gdextension.MethodList(methods))
}
func gd_class_register_virtual(class_name, method word, flags uint32, result, arguments word) {
	missing("Class.RegisterVirtual")
}
func gd_class_register_constant(class_name, enum_name, constant word, value int64, bitfield bool) {
	gdextension.Host.ClassDB.Register.Constant(xName(class_name), xName(enum_name), xName(constant), value, bitfield)
}
func gd_class_register_property(class_name, property, setter, getter word) {
	gdextension.Host.ClassDB.Register.Property(xName(class_name), gdextension.PropertyList(property), xName(setter), xName(getter))
}
func gd_class_register_property_indexed(class_name, property, setter, getter word, index int64) {
	gdextension.Host.ClassDB.Register.PropertyIndexed(xName(class_name), gdextension.PropertyList(property), xName(setter), xName(getter), int(index))
}
func gd_class_register_property_group(class_name, group, prefix word) {
	gdextension.Host.ClassDB.Register.PropertyGroup(xName(class_name), xString(group), xString(prefix))
}
func gd_class_register_property_subgroup(class_name, subgroup, prefix word) {
	gdextension.Host.ClassDB.Register.PropertySubgroup(xName(class_name), xString(subgroup), xString(prefix))
}
func gd_class_register_signal(class_name, signal, arguments word) {
	gdextension.Host.ClassDB.Register.Signal(xName(class_name), xName(signal), gdextension.PropertyList(arguments))
}
func gd_object_set_instance(object, class_name, instance word) { missing("Object.SetInstance") }
func gd_object_set_instance_id(object, class_name, instance word) {
	gdextension.Host.Objects.Extension.Setup(xObject(object), xName(class_name), gdextension.ExtensionInstanceID(instance))
}
func gd_object_associate(object, association word) { missing("Object.Associate") }
func gd_object_association(object word, create bool) word {
	return word(gdextension.Host.Objects.Extension.Fetch(xObject(object)))
}
func gd_object_dissociate(object word) { gdextension.Host.Objects.Extension.Close(xObject(object)) }

func init() {
	gdextension.On.Extension = gdextension.CallbacksForExtension{
		Binding: gdextension.CallbacksForExtensionBinding{
			Created: func(instance gdextension.ExtensionInstanceID) gdextension.ExtensionBindingID { return 0 },
			Removed: func(instance gdextension.ExtensionInstanceID, binding gdextension.ExtensionBindingID) {},
			Reference: func(instance gdextension.ExtensionInstanceID, increment bool) bool {
				return false
			},
		},
		Instance: gdextension.CallbacksForExtensionInstance{
			Set: func(instance gdextension.ExtensionInstanceID, field gdextension.StringName, value gdextension.Variant) bool {
				return ids.InstanceSet(uintptr(instance), StringName{raw: word(field[0])}, Variant(value))
			},
			Get: func(instance gdextension.ExtensionInstanceID, field gdextension.StringName, result gdextension.Returns[gdextension.Variant]) bool {
				v, ok := ids.InstanceGet(uintptr(instance), StringName{raw: word(field[0])})
				if ok {
					MutablePointerTo[Variant](result).Set(v)
				}
				return ok
			},
			PropertyList: func(instance gdextension.ExtensionInstanceID) gdextension.PropertyList {
				return gdextension.PropertyList(ids.InstancePropertyList(uintptr(instance)).raw)
			},
			PropertyHasDefault: func(instance gdextension.ExtensionInstanceID, field gdextension.StringName) bool {
				return ids.InstanceHasDefault(uintptr(instance), StringName{raw: word(field[0])})
			},
			PropertyGetDefault: func(instance gdextension.ExtensionInstanceID, field gdextension.StringName, result gdextension.Returns[gdextension.Variant]) bool {
				v, ok := ids.InstanceGetDefault(uintptr(instance), StringName{raw: word(field[0])})
				if ok {
					MutablePointerTo[Variant](result).Set(v)
				}
				return ok
			},
			PropertyValidation: func(instance gdextension.ExtensionInstanceID, list gdextension.PropertyList) bool {
				property := propertyInfo(word(list))
				return ids.InstanceValidateProperty(uintptr(instance), &property)
			},
			Notification: func(instance gdextension.ExtensionInstanceID, what int32, reverse bool) {
				ids.InstanceNotification(uintptr(instance), what, reverse)
			},
			Stringify: func(instance gdextension.ExtensionInstanceID) gdextension.String {
				return xString(ids.InstanceString(uintptr(instance)).raw)
			},
			Reference: func(instance gdextension.ExtensionInstanceID, increment bool) bool {
				ids.InstanceReference(uintptr(instance), increment)
				return true
			},
			RID: func(instance gdextension.ExtensionInstanceID, rid gdextension.Returns[uint64]) {
				MutablePointerTo[uint64](rid).Set(0)
			},
			CheckedCall: func(instance gdextension.ExtensionInstanceID, fn gdextension.FunctionID, result gdextension.Returns[any], args gdextension.Accepts[any]) {
				ids.PointerCall(uintptr(instance), uintptr(fn), PointerTo[Pointer](args), MutablePointer(result))
			},
			Called: func(instance gdextension.ExtensionInstanceID, callData gdextension.Pointer, result gdextension.Returns[any], args gdextension.Accepts[any]) {
				ids.VirtualCall(uintptr(instance), uintptr(callData), PointerTo[Pointer](args), MutablePointer(result))
			},
			DynamicCall: func(instance gdextension.ExtensionInstanceID, fn gdextension.FunctionID, result gdextension.Returns[gdextension.Variant], arg_count int, args gdextension.Accepts[gdextension.Variant], call_err gdextension.Returns[gdextension.CallError]) {
				v, err := ids.DynamicCall(uintptr(instance), uintptr(fn), Variants{first: PointerTo[PointerTo[Variant]](args), count: arg_count})
				MutablePointerTo[Variant](result).Set(v)
				MutablePointerTo[Error](call_err).Set(err)
			},
			Free: func(instance gdextension.ExtensionInstanceID) { ids.InstanceFree(uintptr(instance)) },
		},
		Class: gdextension.CallbacksForExtensionClass{
			Create: func(class gdextension.ExtensionClassID, notify_postinitialize bool) gdextension.Object {
				return xObject(ids.ClassCreate(uintptr(class), notify_postinitialize).raw)
			},
			Method: func(class gdextension.ExtensionClassID, method gdextension.StringName, hash uint32) gdextension.FunctionID {
				return 0
			},
			Caller: func(class gdextension.ExtensionClassID, method gdextension.StringName, hash uint32) uintptr {
				return uintptr(ids.ClassVirtual(uintptr(class), StringName{raw: word(method[0])}, hash))
			},
		},
	}
}

func gd_script_instance_new(instance word) word { missing("NewScriptInstance"); return 0 }
func gd_script_placeholder_new(language, script, owner word) word {
	missing("NewPlaceholder")
	return 0
}
func gd_script_placeholder_update(placeholder, properties, values word) {
	missing("ScriptInstance.UpdatePlaceholder")
}
func gd_object_set_script_instance(object, instance word) { missing("Object.SetScriptInstance") }
func gd_object_get_script_instance(object, language word) word {
	missing("Object.ScriptInstance")
	return 0
}
func gd_object_has_script_method(object, method word) bool {
	return gdextension.Host.Objects.Script.DefinesMethod(xObject(object), xName(method))
}
func gd_object_call_script_method(object, method word, args []Variant, result *Variant, err *Error) {
	gdextension.Host.Objects.Script.Call(xObject(object), xName(method), gdextension.CallReturns[gdextension.Variant](unsafe.Pointer(result)), len(args), xVariants(args), xError(err))
}
func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	gdextension.Host.Objects.Script.AddPropertyState(gdextension.FunctionID(add), gdextension.Pointer(userdata), xName(name), xVariant(value))
}

// The editor and a few classes.

func gd_editor_add_documentation(xml string) { gdextension.Host.Editor.AddDocumentation(xml) }
func gd_editor_add_plugin(class_name word)   { gdextension.Host.Editor.AddPlugin(xName(class_name)) }
func gd_editor_remove_plugin(class_name word) {
	gdextension.Host.Editor.EndPlugin(xName(class_name))
}
func gd_file_access_write(file word, buf []byte) {
	gdextension.Host.ClassDB.FileAccess.Write(xObject(file), buf)
}
func gd_file_access_read(file word, buf []byte) int64 {
	return int64(gdextension.Host.ClassDB.FileAccess.Read(xObject(file), buf))
}
func gd_image_data(image word) Pointer {
	return Pointer(gdextension.Host.ClassDB.Image.Unsafe(xObject(image)))
}
func gd_image_byte(image word, offset int64) byte {
	return gdextension.Host.ClassDB.Image.Access(xObject(image), int(offset))
}
func gd_image_edit(image word) MutablePointer {
	return MutablePointer(gdextension.Host.ClassDB.Image.Unsafe(xObject(image)))
}
func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64 {
	return int64(gdextension.Host.ClassDB.XMLParser.Load(xObject(parser), unsafe.Slice((*byte)(buf), size)))
}
func gd_worker_thread_pool_add_task(pool, task word, high_priority bool, description word) {
	missing("AddTask")
}
func gd_worker_thread_pool_add_group_task(pool, task word, elements, tasks int32, high_priority bool, description word) {
	missing("AddGroupTask")
}

// CallCallable calls the method on a [Callable] with one [Array] for its
// arguments, which is the shape of Callable.callv, and returns the result.
// The callable, the arguments and the result are on the heap for the call:
// what is called can be Go code that moves the caller's stack.
func (fn DynamicMethod) CallCallable(self Callable, args Array) Variant {
	frame := new(struct {
		self   Callable
		result Variant
		args   struct{ Array }
	})
	frame.self = self
	frame.args.Array = args
	gd_builtin_call(fn.raw, unsafe.Pointer(&frame.self), ShapeVariant|ShapeCallable<<4|ShapeArray<<8, unsafe.Pointer(&frame.args), unsafe.Pointer(&frame.result))
	return frame.result
}
