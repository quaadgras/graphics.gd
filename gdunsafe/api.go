package gdunsafe

import (
	"reflect"
	"sync/atomic"
	"unsafe"

	"graphics.gd/internal/threadsafe"
	"graphics.gd/variant"
)

// Engine.

// VersionMajor returns the engine's major version, the 4 of 4.7.1.
func VersionMajor() uint32 { return gd_version_major() }

// VersionMinor returns the engine's minor version, the 7 of 4.7.1.
func VersionMinor() uint32 { return gd_version_minor() }

// VersionPatch returns the engine's patch version, the 1 of 4.7.1.
func VersionPatch() uint32 { return gd_version_patch() }

// VersionHex returns the version as 0xMMmmpp.
func VersionHex() uint32 { return gd_version_hex() }

// VersionTimestamp returns when the engine was built, in Unix seconds.
func VersionTimestamp() uint64 { return gd_version_timestamp() }

// Version returns the full version, such as "Godot Engine v4.7.1.stable.official".
func Version() String { return String{raw: gd_version_string()} }

// VersionStatus returns the release status, such as "stable" or "beta1".
func VersionStatus() String { return String{raw: gd_version_status()} }

// VersionBuild returns the build name, such as "official".
func VersionBuild() String { return String{raw: gd_version_build()} }

// VersionHash returns the hash of the commit the engine was built from.
func VersionHash() String { return String{raw: gd_version_hash()} }

// LibraryLocation returns the path of the extension's library.
func LibraryLocation() String { return String{raw: gd_library_location()} }

// IsMainThread reports whether the caller is on the engine's main thread.
func IsMainThread() bool { return gd_thread_is_main() }

// LogLevel is how serious a logged message is.
type LogLevel uint32

const (
	LogError       LogLevel = 0 // an error
	LogWarning     LogLevel = 1 // a warning
	LogScriptError LogLevel = 2 // an error in a script
)

// Log reports a message the way the engine reports its own. text is the
// message and code the condition that failed; fn, file and line say where.
func Log(level LogLevel, text, code, fn, file string, line int, notifyEditor bool) {
	gd_log(uint32(level), text, code, fn, file, int32(line), notifyEditor)
}

// Engine memory.

// Alloc allocates size bytes with the engine's allocator. With padded, the
// engine keeps its own bookkeeping before the address, as it does for
// memory it will later resize or free itself.
func Alloc(size uintptr, padded bool) MutablePointer { return gd_memory_alloc(int64(size), padded) }

// Resize resizes an allocation, keeping its contents. It may move.
func (ptr MutablePointer) Resize(size uintptr, padded bool) MutablePointer {
	return gd_memory_resize(ptr, int64(size), padded)
}

// Free releases an allocation.
func (ptr MutablePointer) Free(padded bool) { gd_memory_free(ptr, padded) }

// Clear zeroes size bytes.
func (ptr MutablePointer) Clear(size uintptr) { gd_memory_clear(ptr, int64(size)) }

// Sizeof returns the size of one of the engine's native structs, 0 if there
// is none of that name.
func Sizeof(nativeStruct StringName) int { return int(gd_memory_sizeof(nativeStruct.raw)) }

// Add returns the pointer offset bytes further on.
func (ptr PointerTo[T]) Add(offset uintptr) PointerTo[T] { return ptr + PointerTo[T](offset) }

// Add returns the pointer offset bytes further on.
func (ptr MutablePointerTo[T]) Add(offset uintptr) MutablePointerTo[T] {
	return ptr + MutablePointerTo[T](offset)
}

// Strings.

// Encoding is a text encoding: [Latin1], [UTF8], [UTF16], [UTF32] or [Wide].
type Encoding uint32

const (
	Latin1  Encoding = 0
	UTF8    Encoding = 1
	UTF16   Encoding = 2 // in the platform's byte order
	UTF16LE Encoding = 3 // little-endian, when decoding text with no byte order mark
	UTF16BE Encoding = 4 // big-endian, when decoding text with no byte order mark
	UTF32   Encoding = 5
	Wide    Encoding = 6 // wchar_t
)

// String returns a new [String] with the text of s, which is in the
// encoding.
func (enc Encoding) String(s string) String {
	return String{raw: gd_string_decode(uint32(enc), unsafe.Pointer(unsafe.StringData(s)), len(s))}
}

// Intern returns the [StringName] for the text of s. The encoding has to
// be [Latin1] or [UTF8].
func (enc Encoding) Intern(s string) StringName {
	return StringName{raw: gd_string_intern(uint32(enc), unsafe.Pointer(unsafe.StringData(s)), len(s))}
}

// Encode writes s to buf in the encoding, as much of it as fits, and
// returns the number of bytes the whole string needs.
func (enc Encoding) Encode(s String, buf []byte) int {
	return int(gd_string_encode(uint32(enc), s.raw, unsafe.Pointer(unsafe.SliceData(buf)), len(buf)))
}

// Text returns s as a Go string, of bytes in the encoding.
func (enc Encoding) Text(s String) string {
	buf := make([]byte, enc.Encode(s, nil))
	enc.Encode(s, buf)
	return unsafe.String(unsafe.SliceData(buf), len(buf))
}

// Index returns the code point at index, which must be in range.
func (s String) Index(index int) rune { return gd_string_at(s.raw, int64(index)) }

// Pointer returns the address of the string's code points, which are
// read-only and stay where they are until the string is modified or freed.
func (s String) Pointer() PointerTo[int32] { return PointerTo[int32](gd_string_data(s.raw)) }

// Edit returns the address of the code point at index, for writing. The
// string is first made the only owner of its buffer.
func (s *String) Edit(index int) MutablePointerTo[int32] {
	return MutablePointerTo[int32](gd_string_edit(&s.raw, int64(index)))
}

// Resize sets the string's length in code points, terminator included.
func (s *String) Resize(size int) { s.raw = gd_string_resize(s.raw, int64(size)) }

// Append appends other to the string.
func (s *String) Append(other String) { s.raw = gd_string_append(s.raw, other.raw) }

// AppendRune appends one code point to the string.
func (s *String) AppendRune(r rune) { s.raw = gd_string_append_rune(s.raw, r) }

// Variants.

// Free releases a value of type T that the caller owns.
func Free[T Any](value T) {
	gd_builtin_free(uint32(TypeOf[T]()), unsafe.Pointer(&value))
}

// FreeUnsafe releases the value of the given type that value points to,
// for a caller that only knows the type at run time.
func FreeUnsafe(vtype variant.Type, value unsafe.Pointer) { gd_builtin_free(uint32(vtype), value) }

// VariantFromUnsafe returns a variant holding the value of the given type
// that value points to, with its own reference to it.
func VariantFromUnsafe(vtype variant.Type, value unsafe.Pointer) (v Variant) {
	gd_variant_from(uint32(vtype), value, &v)
	return v
}

// IntoUnsafe converts the variant to the given type and stores the value,
// which the caller then owns, where result points.
func (v Variant) IntoUnsafe(vtype variant.Type, result unsafe.Pointer) {
	gd_variant_into(uint32(vtype), v, result)
}

// Nil returns the nil variant, which needs no freeing.
func Nil() (v Variant) {
	gd_variant_nil(&v)
	return v
}

// VariantFrom returns a variant holding value, with its own reference to
// it: the caller still owns value.
func VariantFrom[T Any](value T) (v Variant) {
	gd_variant_from(uint32(TypeOf[T]()), unsafe.Pointer(&value), &v)
	return v
}

// VariantInto converts the variant to T. The caller owns the result.
func VariantInto[T Any](v Variant) (value T) {
	gd_variant_into(uint32(TypeOf[T]()), v, unsafe.Pointer(&value))
	return value
}

// VariantData returns the address of the T inside a variant, for the types
// whose value a variant keeps outside itself (see gd_variant_data in gd.h).
func VariantData[T Any](v Variant) PointerTo[T] {
	return PointerTo[T](gd_variant_data(uint32(TypeOf[T]()), v))
}

// Type returns the type of the value the variant holds.
func (v Variant) Type() variant.Type { return variant.Type(gd_variant_type(v)) }

// Copy returns a new reference to the variant's value. With deep, arrays
// and dictionaries are duplicated all the way down.
func (v Variant) Copy(deep bool) (result Variant) {
	gd_variant_copy(v, deep, &result)
	return result
}

// Free releases the variant's reference to its value.
func (v Variant) Free() { gd_variant_free(v) }

// ObjectID returns the instance ID of the object the variant refers to, 0
// if it holds none.
func (v Variant) ObjectID() ObjectID { return ObjectID(gd_variant_object_id(v)) }

// Bool reports whether the value counts as true.
func (v Variant) Bool() bool { return gd_variant_bool(v) }

// UnsafeString returns the value as text, which the caller owns.
func (v Variant) UnsafeString() String { return String{raw: gd_variant_text(v)} }

// Hash returns a hash of the value, with recursion the depth already
// reached in arrays and dictionaries (0).
func (v Variant) Hash(recursion int) int64 { return gd_variant_hash(v, int64(recursion)) }

// HashCompare reports whether two values are equal the way dictionary keys
// are.
func (v Variant) HashCompare(other Variant) bool { return gd_variant_hash_compare(v, other) }

// Call calls a method of the value by name.
func (v Variant) Call(method StringName, args ...Variant) (result Variant, err Error) {
	gd_variant_call(v, method.raw, args, &result, &err)
	return result, err
}

// HasMethod reports whether the value has a method of that name.
func (v Variant) HasMethod(method StringName) bool { return gd_variant_has_method(v, method.raw) }

// Evaluate applies an operator to a and b (b is ignored by the unary
// operators). It reports whether the operator applies to them.
func Evaluate(op variant.Operator, a, b Variant) (result Variant, ok bool) {
	ok = gd_variant_evaluate(uint32(op), a, b, &result)
	return result, ok
}

// Get gets what v[key] does in a script.
func (v Variant) Get(key Variant) (result Variant, ok bool) {
	ok = gd_variant_get(v, key, &result)
	return result, ok
}

// Set sets what v[key] = value does in a script.
func (v Variant) Set(key, value Variant) bool { return gd_variant_set(v, key, value) }

// Field gets a property or member by name.
func (v Variant) Field(name StringName) (result Variant, ok bool) {
	ok = gd_variant_get_named(v, name.raw, &result)
	return result, ok
}

// SetField sets a property or member by name.
func (v Variant) SetField(name StringName, value Variant) bool {
	return gd_variant_set_named(v, name.raw, value)
}

// Lookup gets the value under a key.
func (v Variant) Lookup(key Variant) (result Variant, ok bool) {
	ok = gd_variant_get_keyed(v, key, &result)
	return result, ok
}

// Insert sets the value under a key.
func (v Variant) Insert(key, value Variant) bool { return gd_variant_set_keyed(v, key, value) }

// Has reports whether the variant has a value under the key, and whether
// it can be keyed that way at all.
func (v Variant) Has(key Variant) (has, valid bool) {
	has = gd_variant_has_key(v, key, &valid)
	return has, valid
}

// Index gets the value at an integer index. ok reports whether the variant
// can be indexed, and outOfBounds whether the index is past its end.
func (v Variant) Index(index int) (result Variant, ok, outOfBounds bool) {
	ok = gd_variant_get_indexed(v, int64(index), &result, &outOfBounds)
	return result, ok, outOfBounds
}

// SetIndex sets the value at an integer index.
func (v Variant) SetIndex(index int, value Variant) (ok, outOfBounds bool) {
	ok = gd_variant_set_indexed(v, int64(index), value, &outOfBounds)
	return ok, outOfBounds
}

// Iterator is the state of an iteration over a variant, which the caller
// owns as it would a variant.
type Iterator Variant

// Iterator starts iterating the variant, as `for x in v` does. It reports
// whether there is a first element.
func (v Variant) Iterator() (iter Iterator, ok bool) {
	ok = gd_variant_iter_init(v, (*Variant)(&iter))
	return iter, ok
}

// Next advances the iterator and reports whether there is another element.
func (iter *Iterator) Next(v Variant) bool { return gd_variant_iter_next(v, (*Variant)(iter)) }

// Value gets the element the iterator is at.
func (iter Iterator) Value(v Variant) (result Variant, ok bool) {
	ok = gd_variant_iter_get(v, Variant(iter), &result)
	return result, ok
}

// Free releases the iterator's state.
func (iter Iterator) Free() { gd_variant_free(Variant(iter)) }

// Variant types.

// TypeName returns the name of a variant type, such as "Vector2".
func TypeName(vtype variant.Type) String { return String{raw: gd_type_name(uint32(vtype))} }

// TypeFind returns the variant type of that name, nil's if there is none.
func TypeFind(name String) variant.Type { return variant.Type(gd_type_find(name.raw)) }

// Convertible reports whether a value of one type converts to another.
// With strict, only conversions that lose nothing count.
func Convertible(from, to variant.Type, strict bool) bool {
	return gd_type_convertible(uint32(from), uint32(to), strict)
}

// HasMember reports whether the type has a member of that name.
func HasMember(vtype variant.Type, member StringName) bool {
	return gd_type_has_member(uint32(vtype), member.raw)
}

// Constant returns a constant of the type, such as Vector2.ZERO.
func Constant(vtype variant.Type, name StringName) (result Variant) {
	gd_type_constant(uint32(vtype), name.raw, &result)
	return result
}

// Construct constructs a value of the type from variant arguments.
func Construct(vtype variant.Type, args ...Variant) (result Variant, err Error) {
	gd_type_construct(uint32(vtype), args, &result, &err)
	return result, err
}

// CallStatic calls a static method of the type by name.
func CallStatic(vtype variant.Type, method StringName, args ...Variant) (result Variant, err Error) {
	gd_type_call(uint32(vtype), method.raw, args, &result, &err)
	return result, err
}

// Builtin functions.

// Constructor constructs a T from packed arguments.
type Constructor[T Any] struct {
	_   [0]*T
	raw word
}

// ConstructorOf returns the nth constructor of T, in the order of the
// engine's API description.
func ConstructorOf[T Any](n int) Constructor[T] {
	return Constructor[T]{raw: gd_builtin_constructor_find(uint32(TypeOf[T]()), int64(n))}
}

// Call constructs a T from the arguments at args, packed as shape says.
func (fn Constructor[T]) Call(shape Shape, args unsafe.Pointer) (result T) {
	gd_builtin_construct(fn.raw, shape, args, unsafe.Pointer(&result))
	return result
}

// CallUnsafe constructs a value from the arguments at args, packed as
// shape says, where result points.
func (fn Constructor[T]) CallUnsafe(shape Shape, args, result unsafe.Pointer) {
	gd_builtin_construct(fn.raw, shape, args, result)
}

// BuiltinMethod is a method of the variant type T.
type BuiltinMethod[T Any] struct {
	_   [0]*T
	raw word
}

// BuiltinMethodOf returns a method of T. The hash is the one the engine's
// API description gives for it.
func BuiltinMethodOf[T Any](method StringName, hash int64) BuiltinMethod[T] {
	return BuiltinMethod[T]{raw: gd_builtin_method_find(uint32(TypeOf[T]()), method.raw, hash)}
}

// Call calls the method on self, which it may modify in place, with the
// arguments at args packed as shape says (whose first argument is self's
// own shape). The result is written to result.
func (fn BuiltinMethod[T]) Call(self *T, shape Shape, args, result unsafe.Pointer) {
	gd_builtin_call(fn.raw, unsafe.Pointer(self), shape, args, result)
}

// Operand is a type an [Operator] applies to: struct{} stands for the
// missing operand of a unary operator.
type Operand interface{ Any | struct{} }

// Operator applies an operator to an A and a B, giving an R.
type Operator[A Any, B Operand, R Any] struct {
	_     [0]*A
	_     [0]*B
	_     [0]*R
	raw   word
	shape Shape
}

// OperatorOf returns the operator for an A and a B, which gives an R.
func OperatorOf[A Any, B Operand, R Any](op variant.Operator) Operator[A, B, R] {
	return Operator[A, B, R]{
		raw:   gd_builtin_operator_find(uint32(op), uint32(typeOf(reflect.TypeFor[A]())), uint32(typeOf(reflect.TypeFor[B]()))),
		shape: ShapeOf[R]().With(ShapeOf[A]()).With(shapeOf(reflect.TypeFor[B]())),
	}
}

// Call applies the operator.
func (fn Operator[A, B, R]) Call(a A, b B) (result R) {
	args := struct {
		a A
		b B
	}{a, b}
	gd_builtin_operate(fn.raw, fn.shape, unsafe.Pointer(&args), unsafe.Pointer(&result))
	return result
}

// Getter gets a member of type E from a T.
type Getter[T, E Any] struct {
	_   [0]*T
	_   [0]*E
	raw word
}

// GetterOf returns the getter of a member of T.
func GetterOf[T, E Any](member StringName) Getter[T, E] {
	return Getter[T, E]{raw: gd_builtin_getter_find(uint32(TypeOf[T]()), member.raw)}
}

// Call gets the member.
func (fn Getter[T, E]) Call(self T) (result E) {
	gd_builtin_get(fn.raw, unsafe.Pointer(&self), ShapeOf[E]().With(ShapeOf[T]()), unsafe.Pointer(&result))
	return result
}

// Setter sets a member of type E of a T.
type Setter[T, E Any] struct {
	_   [0]*T
	_   [0]*E
	raw word
}

// SetterOf returns the setter of a member of T.
func SetterOf[T, E Any](member StringName) Setter[T, E] {
	return Setter[T, E]{raw: gd_builtin_setter_find(uint32(TypeOf[T]()), member.raw)}
}

// Call sets the member of self, in place.
func (fn Setter[T, E]) Call(self *T, value E) {
	gd_builtin_set(fn.raw, unsafe.Pointer(self), empty.With(ShapeOf[T]()).With(ShapeOf[E]()), unsafe.Pointer(&value))
}

// Index gets the element at index of self, which must be of an indexable
// type and long enough.
func Index[T, E Any](self T, index int) (result E) {
	gd_builtin_get_indexed(uint32(TypeOf[T]()), unsafe.Pointer(&self), int64(index), ShapeOf[E]().With(ShapeOf[T]()), unsafe.Pointer(&result))
	return result
}

// SetIndex sets the element at index of self, in place.
func SetIndex[T, E Any](self *T, index int, value E) {
	gd_builtin_set_indexed(uint32(TypeOf[T]()), unsafe.Pointer(self), int64(index), empty.With(ShapeOf[T]()).With(ShapeOf[E]()), unsafe.Pointer(&value))
}

// Lookup gets the element under a key of self.
func Lookup[T Any](self T, key Variant) (result Variant) {
	gd_builtin_get_keyed(uint32(TypeOf[T]()), unsafe.Pointer(&self), ShapeVariant.With(ShapeOf[T]()).With(ShapeVariant), unsafe.Pointer(&key), unsafe.Pointer(&result))
	return result
}

// Insert sets the element under a key of self, in place.
func Insert[T Any](self *T, key, value Variant) {
	args := [2]Variant{key, value}
	gd_builtin_set_keyed(uint32(TypeOf[T]()), unsafe.Pointer(self), empty.With(ShapeOf[T]()).With(ShapeVariant).With(ShapeVariant), unsafe.Pointer(&args))
}

// HasKey reports whether self has an element under a key.
func HasKey[T Any](self T, key Variant) bool {
	return gd_builtin_has_key(uint32(TypeOf[T]()), unsafe.Pointer(&self), ShapeBool.With(ShapeOf[T]()).With(ShapeVariant), unsafe.Pointer(&key))
}

// Utility is one of the engine's global functions, such as lerp or print.
type Utility struct {
	_   [0]*Utility
	raw word
}

// UtilityOf returns a utility function. The hash is the one the engine's
// API description gives for it.
func UtilityOf(name StringName, hash int64) Utility {
	return Utility{raw: gd_utility_find(name.raw, hash)}
}

// Call calls the function with the arguments at args, packed as shape
// says, and writes its result to result.
func (fn Utility) Call(shape Shape, args, result unsafe.Pointer) {
	gd_utility_call(fn.raw, shape, args, result)
}

// Arrays, dictionaries and packed arrays.

// Index returns a new reference to the element at index, which must be in
// range.
func (array Array) Index(index int) (result Variant) {
	gd_array_get(array.raw, int64(index), &result)
	return result
}

// SetIndex replaces the element at index, which must be in range. The
// array takes its own reference to the value.
func (array Array) SetIndex(index int, value Variant) { gd_array_set(array.raw, int64(index), value) }

// Ref makes the array refer to the same elements as from, dropping the
// reference it held.
func (array *Array) Ref(from Array) { gd_array_ref(&array.raw, from.raw) }

// SetTyped restricts an empty array to elements of one type. For objects,
// class and script (nil for none) narrow it further.
func (array Array) SetTyped(vtype variant.Type, class StringName, script Variant) {
	gd_array_set_typed(array.raw, uint32(vtype), class.raw, script)
}

// Lookup returns a new reference to the value under key.
func (dict Dictionary) Lookup(key Variant) (result Variant, ok bool) {
	ok = gd_dictionary_get(dict.raw, key, &result)
	return result, ok
}

// Insert sets the value under key. The dictionary takes its own references
// to both.
func (dict Dictionary) Insert(key, value Variant) { gd_dictionary_set(dict.raw, key, value) }

// SetTyped restricts an empty dictionary to keys and values of one type
// each, as [Array.SetTyped] does for an array's elements.
func (dict Dictionary) SetTyped(keyType variant.Type, keyClass StringName, keyScript Variant, valueType variant.Type, valueClass StringName, valueScript Variant) {
	gd_dictionary_set_typed(dict.raw, uint32(keyType), keyClass.raw, keyScript, uint32(valueType), valueClass.raw, valueScript)
}

// Pointer returns the address of the element at index: the elements from
// there on follow it. They are read-only, and stay where they are until
// the array is modified or freed.
func (p PackedArray[T]) Pointer(index int) PointerTo[T] {
	return PointerTo[T](gd_packed_array_data(uint32(packedType[T]()), p.raw, int64(index)))
}

// Index returns the element at index, which still belongs to the array.
func (p PackedArray[T]) Index(index int) T { return p.Pointer(index).Get() }

// Edit returns the address of the element at index, for writing. The array
// is first made the only owner of its elements.
func (p *PackedArray[T]) Edit(index int) MutablePointerTo[T] {
	return MutablePointerTo[T](gd_packed_array_edit(uint32(packedType[T]()), &p.raw, int64(index)))
}

// Objects.

// Tag returns the [ClassTag] of the class, the zero ClassTag if the engine
// has no such class. It is kept for good: there is nothing to free.
func (class Class) Tag() ClassTag { return ClassTag{raw: gd_class_find(StringName(class).raw)} }

// Method returns a method of the class, the zero Method if the engine has
// none of that name. The hash is the one the engine's API description
// gives for it.
func (class Class) Method(method StringName, hash int64) Method {
	return Method{raw: gd_method_find(StringName(class).raw, method.raw, hash)}
}

// New returns a new instance of the class, null if it cannot be
// instantiated.
func New(class Class) Object { return Object{raw: gd_object_new(StringName(class).raw)} }

// Singleton returns the named singleton, null if there is none.
func Singleton(name StringName) Object { return Object{raw: gd_object_singleton(name.raw)} }

// Free destroys the object.
func (obj Object) Free() { gd_object_free(obj.raw) }

// Class returns the name of the object's class, which the caller owns.
func (obj Object) Class() Class { return Class(StringName{raw: gd_object_class(obj.raw)}) }

// Cast returns the object if it is an instance of the class, or of one
// that inherits it, and null otherwise.
func (obj Object) Cast(to ClassTag) Object { return Object{raw: gd_object_cast(obj.raw, to.raw)} }

// ID returns the object's instance ID.
func (obj Object) ID() ObjectID { return ObjectID(gd_object_id(obj.raw)) }

// Object returns the object with this instance ID, null if it no longer
// exists.
func (id ObjectID) Object() Object { return Object{raw: gd_object_from_id(uint64(id))} }

// ShapedCall calls a method with the arguments at args, packed as shape
// says, and writes its result to result.
//
// A call with no result may be held back and delivered later, in order,
// with others like it: before the next call that is not, when the engine
// next returns from a callback, or at the end of the frame. From a
// goroutine that is on neither the main thread nor one of the engine's, the
// call is handed to the main thread, and one with a result waits for it.
func (obj Object) ShapedCall(method Method, shape Shape, args, result unsafe.Pointer) {
	if shape&0xF == 0 {
		gd_method_send(method.raw, obj.raw, shape, args)
		return
	}
	gd_method_call(method.raw, obj.raw, shape, args, result)
}

// ShapedCallNow is ShapedCall on the calling thread and at once, whatever
// thread that is and whatever calls are being held back: for the methods
// the engine itself guards against concurrent use.
func (obj Object) ShapedCallNow(method Method, shape Shape, args, result unsafe.Pointer) {
	gd_method_call_now(method.raw, obj.raw, shape, args, result)
}

// Call calls a method with variant arguments, which the engine checks and
// converts.
func (obj Object) Call(method Method, args ...Variant) (result Variant, err Error) {
	gd_object_call(method.raw, obj.raw, args, &result, &err)
	return result, err
}

// RefGet returns the object that the Ref at ref refers to.
func RefGet(ref Pointer) Object { return Object{raw: gd_ref_get(ref)} }

// RefSet makes the Ref at ref refer to obj, taking a reference to it and
// dropping the one it held.
func RefSet(ref MutablePointer, obj Object) { gd_ref_set(ref, obj.raw) }

// Callables.

// NewCallable returns a callable backed by impl. If owner is not 0 the
// callable is bound to that object, and is invalid once the object is gone.
func NewCallable(impl ExtensionCallable, owner ObjectID) (result Callable) {
	gd_callable_new(callables.New(impl), uint64(owner), &result)
	return result
}

// Extension returns the implementation of a callable made by
// [NewCallable], nil for any other callable.
func (c Callable) Extension() ExtensionCallable { return callables.Get(gd_callable_get_id(c.raw)) }

// Extension classes.

// NewPropertyList returns an empty list with room for capacity entries.
func NewPropertyList(capacity int) PropertyList {
	return PropertyList{raw: gd_property_list_new(int64(capacity))}
}

// Push adds a property to the list. The list keeps the property's names
// and hint string without taking references: they must stay valid for as
// long as the list is in use.
func (list PropertyList) Push(p Property) {
	gd_property_list_push(list.raw, uint32(p.Type), p.Name.raw, p.ClassName.raw, p.Hint, p.HintString.raw, p.Usage, p.Meta)
}

// Free frees a list the caller still owns.
func (list PropertyList) Free() { gd_property_list_free(list.raw) }

// propertyInfo reads the last entry of a list.
func propertyInfo(info word) Property {
	return Property{
		Type:       variant.Type(gd_property_info_type(info)),
		Name:       StringName{raw: gd_property_info_name(info)},
		ClassName:  StringName{raw: gd_property_info_class_name(info)},
		Hint:       gd_property_info_hint(info),
		HintString: String{raw: gd_property_info_hint_string(info)},
		Usage:      gd_property_info_usage(info),
	}
}

// defaults holds the memory that each method list keeps its default
// arguments in, until the list is freed.
var defaults threadsafe.Map[word, []MutablePointer]

// NewMethodList returns an empty list with room for capacity entries.
func NewMethodList(capacity int) MethodList {
	return MethodList{raw: gd_method_list_new(int64(capacity))}
}

// Push adds a method to the list. result describes what it returns (the
// zero PropertyList for nothing) and args its arguments, the last of which
// default to the values given. The list keeps name, result and args
// without copying them: they must stay valid until the list is freed.
func (list MethodList) Push(name StringName, fn ExtensionFunction, flags uint32, result, args PropertyList, values ...Variant) {
	var memory MutablePointer
	if len(values) > 0 {
		size := unsafe.Sizeof(Variant{}) * uintptr(len(values))
		memory = Alloc(size, false)
		memory.Write(unsafe.Pointer(unsafe.SliceData(values)), size)
		kept, _ := defaults.Lookup(list.raw)
		defaults.Insert(list.raw, append(kept, memory))
	}
	var handle word
	if fn != nil {
		handle = functions.New(fn)
	}
	gd_method_list_push(list.raw, name.raw, handle, flags, result.raw, args.raw, int64(len(values)), Pointer(memory))
}

// Free frees the list.
func (list MethodList) Free() {
	gd_method_list_free(list.raw)
	if kept, ok := defaults.Lookup(list.raw); ok {
		for _, memory := range kept {
			memory.Free(false)
		}
		defaults.Remove(list.raw)
	}
}

// RegisterClass registers an extension class under a name.
func RegisterClass(name Class, class ExtensionClass) {
	gd_class_register(StringName(name).raw, StringName(class.Parent()).raw, classes.New(class),
		class.IsVirtual(), class.IsAbstract(), class.IsExposed(), class.IsRuntime(), class.Icon().raw)
}

// Unregister removes an extension class. Classes that inherit it must be
// removed first.
func (class Class) Unregister() { gd_class_unregister(StringName(class).raw) }

// RegisterMethods registers every method in the list.
func (class Class) RegisterMethods(methods MethodList) {
	gd_class_register_methods(StringName(class).raw, methods.raw)
}

// RegisterVirtual declares a virtual method that scripts and classes
// inheriting this one may override.
func (class Class) RegisterVirtual(method StringName, flags uint32, result, args PropertyList) {
	gd_class_register_virtual(StringName(class).raw, method.raw, flags, result.raw, args.raw)
}

// RegisterConstant registers an integer constant, which belongs to the
// named enum unless enum is empty. bitfield marks the enum as a set of
// flags.
func (class Class) RegisterConstant(enum, name StringName, value int64, bitfield bool) {
	gd_class_register_constant(StringName(class).raw, enum.raw, name.raw, value, bitfield)
}

// RegisterProperty registers a property. setter and getter name
// registered methods (empty for none).
func (class Class) RegisterProperty(property Property, setter, getter StringName) {
	list := NewPropertyList(1)
	list.Push(property)
	gd_class_register_property(StringName(class).raw, list.raw, setter.raw, getter.raw)
	list.Free()
}

// RegisterPropertyIndexed is RegisterProperty for a setter and getter
// shared by several properties, which take index as their first argument.
func (class Class) RegisterPropertyIndexed(property Property, setter, getter StringName, index int) {
	list := NewPropertyList(1)
	list.Push(property)
	gd_class_register_property_indexed(StringName(class).raw, list.raw, setter.raw, getter.raw, int64(index))
	list.Free()
}

// RegisterPropertyGroup starts a group in the inspector. The properties
// registered after it whose names begin with prefix are in it.
func (class Class) RegisterPropertyGroup(group, prefix String) {
	gd_class_register_property_group(StringName(class).raw, group.raw, prefix.raw)
}

// RegisterPropertySubgroup starts a subgroup of the current group.
func (class Class) RegisterPropertySubgroup(subgroup, prefix String) {
	gd_class_register_property_subgroup(StringName(class).raw, subgroup.raw, prefix.raw)
}

// RegisterSignal registers a signal with one argument per entry of args.
func (class Class) RegisterSignal(signal StringName, args PropertyList) {
	gd_class_register_signal(StringName(class).raw, signal.raw, args.raw)
}

// SetInstance makes the object an instance of an extension class: the
// engine then reports on it through the instance.
func (obj Object) SetInstance(class Class, instance ExtensionInstance) {
	gd_object_set_instance(obj.raw, StringName(class).raw, instances.New(instance))
}

// SetBinding attaches a binding to the object.
func (obj Object) SetBinding(binding ExtensionBinding) {
	gd_object_set_binding(obj.raw, bindings.New(binding))
}

// Binding returns the object's binding, nil if it has none. With create,
// an object without one is given the binding that the function set by
// [OnBindingCreated] returns for it.
func (obj Object) Binding(create bool) ExtensionBinding {
	return bindings.Get(gd_object_get_binding(obj.raw, create))
}

// FreeBinding detaches the object's binding, after its Removed is called.
func (obj Object) FreeBinding() { gd_object_free_binding(obj.raw) }

// Extension scripts.

// NewScriptInstance returns a script instance backed by impl, to be
// attached with [Object.SetScriptInstance].
func NewScriptInstance(impl ExtensionScript) ScriptInstance {
	return ScriptInstance{raw: gd_script_instance_new(instances.New(impl))}
}

// NewPlaceholder returns one of the engine's own placeholder instances for
// a script, which only stores property values.
func NewPlaceholder(language, script, owner Object) ScriptInstance {
	return ScriptInstance{raw: gd_script_placeholder_new(language.raw, script.raw, owner.raw)}
}

// UpdatePlaceholder tells a placeholder what properties the script has (an
// array of property dictionaries) and their default values.
func (instance ScriptInstance) UpdatePlaceholder(properties Array, values Dictionary) {
	gd_script_placeholder_update(instance.raw, properties.raw, values.raw)
}

// SetScriptInstance attaches a script instance to the object, replacing
// the one it had.
func (obj Object) SetScriptInstance(instance ScriptInstance) {
	gd_object_set_script_instance(obj.raw, instance.raw)
}

// ScriptInstance returns the instance that a script of the given language
// attached to the object, nil if there is none.
func (obj Object) ScriptInstance(language Object) ExtensionScript {
	script, _ := instances.Get(gd_object_get_script_instance(obj.raw, language.raw)).(ExtensionScript)
	return script
}

// HasScriptMethod reports whether the object's script defines the method.
func (obj Object) HasScriptMethod(method StringName) bool {
	return gd_object_has_script_method(obj.raw, method.raw)
}

// CallScriptMethod calls a method that the object's script defines.
func (obj Object) CallScriptMethod(method StringName, args ...Variant) (result Variant, err Error) {
	gd_object_call_script_method(obj.raw, method.raw, args, &result, &err)
	return result, err
}

// Editor.

// EditorAddDocumentation loads class documentation: the XML that the
// engine's --doctool writes, in UTF-8.
func EditorAddDocumentation(xml string) { gd_editor_add_documentation(xml) }

// EditorAddPlugin adds the named EditorPlugin class to the editor.
func EditorAddPlugin(class Class) { gd_editor_add_plugin(StringName(class).raw) }

// EditorRemovePlugin removes it again.
func EditorRemovePlugin(class Class) { gd_editor_remove_plugin(StringName(class).raw) }

// Shortcuts.

// FileWrite writes buf to a FileAccess.
func FileWrite(file Object, buf []byte) { gd_file_access_write(file.raw, buf) }

// FileRead reads up to len(buf) bytes from a FileAccess and returns how
// many it read.
func FileRead(file Object, buf []byte) int { return int(gd_file_access_read(file.raw, buf)) }

// ImageByte returns the byte at offset of an Image's pixels.
func ImageByte(image Object, offset int) byte { return gd_image_byte(image.raw, int64(offset)) }

// ImagePointer returns the address of an Image's pixels, for reading.
func ImagePointer(image Object) PointerTo[byte] { return PointerTo[byte](gd_image_data(image.raw)) }

// ImageEdit returns the address of an Image's pixels, for writing.
func ImageEdit(image Object) MutablePointerTo[byte] {
	return MutablePointerTo[byte](gd_image_edit(image.raw))
}

// XMLParserLoad opens size bytes of XML in an XMLParser and returns the
// engine's Error code. The parser reads from buf as it goes: the memory
// must stay valid, and where it is, for as long as the parser is in use.
func XMLParserLoad(parser Object, buf unsafe.Pointer, size int) int {
	return int(gd_xml_parser_load(parser.raw, buf, size))
}

// task is a function queued on a worker thread pool, and how many more
// times it is still to run.
type task struct {
	single func()
	group  func(index int)
	left   atomic.Int32
}

// AddTask queues fn to run on one of a WorkerThreadPool's threads.
func AddTask(pool Object, fn func(), highPriority bool, description String) {
	t := &task{single: fn}
	t.left.Store(1)
	gd_worker_thread_pool_add_task(pool.raw, tasks.New(t), highPriority, description.raw)
}

// AddGroupTask queues fn to run once for each index below elements, spread
// over at most threads of a WorkerThreadPool's threads (-1 for as many as
// it has).
func AddGroupTask(pool Object, fn func(index int), elements, threads int, highPriority bool, description String) {
	if elements <= 0 {
		return
	}
	t := &task{group: fn}
	t.left.Store(int32(elements))
	gd_worker_thread_pool_add_group_task(pool.raw, tasks.New(t), int32(elements), int32(threads), highPriority, description.raw)
}
