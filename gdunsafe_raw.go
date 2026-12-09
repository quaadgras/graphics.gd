//go:build godot && !precision_double

package gdunsafe

// gd.h, for a program that the engine is the operating system of
// (GOOS=godot): the engine's functions are called as they are, by their
// names in the header (the compiler's //gd:unsafe directive), with nothing
// between the program and the engine. They share an address space.
//
// A function is declared as the header has it, word for word: a variant
// that is passed by value is its three words, a packed array or a callable
// its two, and a bool that is passed is a word that is 0 or 1 (Go leaves
// the rest of a bool's register as it was, and C may read it).
//
// Nothing is done for such a call, so what a call needs is done here:
//
//   - A function that only reads or writes what it is given is called as
//     it is, and may be given pointers into the goroutine's stack.
//   - Every other function may run Go before it returns (the engine calls
//     the program for a class's virtual methods, for the count of
//     references of an object that Go keeps alive, for a callable...) or
//     may wait. The runtime has the goroutine leave Go's scheduler for
//     that, as it does for a call of C's with cgo, but only once the
//     engine calls the program or something waits for the goroutine (see
//     godotClaim of the runtime). The thread is marked as one that Go
//     called the engine on.
//     The goroutine's stack can move in the meantime: what the engine
//     writes after it has run a method is in memory that does not move
//     (see stage), and the pointers that such a function is given are to
//     the heap (it is declared without go:noescape), but for the few that
//     the adapter for cgo also lets point into the stack.
//
// The engine calls the program through the callbacks of the header, which
// are in gdunsafe_raw_callbacks.go.

import (
	"structs"
	"sync"
	"unsafe"

	"graphics.gd/internal/callerpc"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

func init() {
	threadcheck.IsMain = gd_thread_is_main
	// The calls that goroutines of the program's own leave for the main
	// thread are made one by one (see graphics.gd/internal/ring).
	ring.Call = func(object, method uintptr, result unsafe.Pointer, shape uint64, args unsafe.Pointer) {
		gd_method_call_now(method, object, Shape(shape), args, result)
	}
}

// Init is the GDExtension entry point of other systems. Here the engine
// has loaded the program and has gd.h itself: it is told what to call for
// each of the header's callbacks, and the three arguments are not used.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	registerCallbacks()
	return true
}

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() T { return *(*T)(addr(Pointer(ptr))) }

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) { *(*T)(addr(Pointer(ptr))) = v }

// read copies size bytes from the engine's memory to dst.
func (ptr Pointer) read(dst unsafe.Pointer, size uintptr) {
	copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(addr(ptr)), size))
}

// write copies size bytes from src to the engine's memory.
func (ptr MutablePointer) write(src unsafe.Pointer, size uintptr) {
	copy(unsafe.Slice((*byte)(addr(Pointer(ptr))), size), unsafe.Slice((*byte)(src), size))
}

// addr turns an engine address into a Go pointer, which it can be here
// because the engine shares the program's address space.
func addr(ptr Pointer) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&ptr)) }

// flag is a bool as C is passed it.
func flag(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// Engine.

//gd:unsafe gd_version_major
func gd_version_major() uint32

//gd:unsafe gd_version_minor
func gd_version_minor() uint32

//gd:unsafe gd_version_patch
func gd_version_patch() uint32

//gd:unsafe gd_version_hex
func gd_version_hex() uint32

//gd:unsafe gd_version_timestamp
func gd_version_timestamp() uint64

//gd:unsafe gd_version_string
func gd_version_string() word

//gd:unsafe gd_version_status
func gd_version_status() word

//gd:unsafe gd_version_build
func gd_version_build() word

//gd:unsafe gd_version_hash
func gd_version_hash() word

//gd:unsafe gd_library_location
func gd_library_location() word

//gd:unsafe gd_thread_is_main
func gd_thread_is_main() bool

// C has the ninth word of arguments and those after it on its stack, a
// word each, but Apple's convention packs the last two (the line at 8, the
// flag at 12): the flag is in both places.
//
//gd:unsafe gd_log
func raw_log(level uint32, text unsafe.Pointer, text_len int64, code unsafe.Pointer, code_len int64, fn unsafe.Pointer, fn_len int64, file unsafe.Pointer, file_len int64, line uint64, notify_editor uintptr)

func gd_log(level uint32, text, code, fn, file string, line int32, notify_editor bool) {
	notify := flag(notify_editor)
	threadcheck.EnterCall()
	raw_log(level,
		unsafe.Pointer(unsafe.StringData(text)), int64(len(text)),
		unsafe.Pointer(unsafe.StringData(code)), int64(len(code)),
		unsafe.Pointer(unsafe.StringData(fn)), int64(len(fn)),
		unsafe.Pointer(unsafe.StringData(file)), int64(len(file)),
		uint64(uint32(line))|uint64(notify)<<32, notify)
	threadcheck.LeaveCall()
}

// Engine memory.

//gd:unsafe gd_memory_alloc
func raw_memory_alloc(size int64, padded uintptr) MutablePointer

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	return raw_memory_alloc(size, flag(padded))
}

//gd:unsafe gd_memory_resize
func raw_memory_resize(ptr MutablePointer, size int64, padded uintptr) MutablePointer

func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	return raw_memory_resize(ptr, size, flag(padded))
}

//gd:unsafe gd_memory_free
func raw_memory_free(ptr MutablePointer, padded uintptr)

func gd_memory_free(ptr MutablePointer, padded bool) { raw_memory_free(ptr, flag(padded)) }

//gd:unsafe gd_memory_clear
func gd_memory_clear(ptr MutablePointer, size int64)

//gd:unsafe gd_memory_sizeof
func gd_memory_sizeof(native_struct word) int64

// Strings.

//gd:unsafe gd_string_decode
//go:noescape
func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) word

//gd:unsafe gd_string_encode
//go:noescape
func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) int64

//gd:unsafe gd_string_intern
//go:noescape
func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) word

//gd:unsafe gd_string_at
func gd_string_at(s word, index int64) int32

//gd:unsafe gd_string_data
func gd_string_data(s word) Pointer

//gd:unsafe gd_string_edit
//go:noescape
func gd_string_edit(s *word, index int64) MutablePointer

//gd:unsafe gd_string_resize
func gd_string_resize(s word, size int64) word

//gd:unsafe gd_string_append
func gd_string_append(s, other word) word

//gd:unsafe gd_string_append_rune
func gd_string_append_rune(s word, r rune) word

// Variants.

//gd:unsafe gd_variant_nil
//go:noescape
func gd_variant_nil(result *Variant)

//gd:unsafe gd_variant_type
func raw_variant_type(v0, v1, v2 uint64) uint32

func gd_variant_type(v Variant) uint32 { return raw_variant_type(v.raw[0], v.raw[1], v.raw[2]) }

//gd:unsafe gd_variant_copy
func raw_variant_copy(v0, v1, v2 uint64, deep uintptr, result *Variant)

func gd_variant_copy(v Variant, deep bool, result *Variant) {
	threadcheck.EnterCall()
	raw_variant_copy(v.raw[0], v.raw[1], v.raw[2], flag(deep), result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_variant_free
func raw_variant_free(v0, v1, v2 uint64)

func gd_variant_free(v Variant) {
	threadcheck.EnterCall()
	raw_variant_free(v.raw[0], v.raw[1], v.raw[2])
	threadcheck.LeaveCall()
}

//gd:unsafe gd_variant_from
//go:noescape
func raw_variant_from(vtype uint32, value unsafe.Pointer, result *Variant)

func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	threadcheck.EnterCall()
	raw_variant_from(vtype, value, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_variant_into
//go:noescape
func raw_variant_into(vtype uint32, v0, v1, v2 uint64, result unsafe.Pointer)

func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_variant_into(vtype, v.raw[0], v.raw[1], v.raw[2], result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_variant_data
func raw_variant_data(vtype uint32, v0, v1, v2 uint64) Pointer

func gd_variant_data(vtype uint32, v Variant) Pointer {
	return raw_variant_data(vtype, v.raw[0], v.raw[1], v.raw[2])
}

//gd:unsafe gd_variant_object_id
func raw_variant_object_id(v0, v1, v2 uint64) uint64

func gd_variant_object_id(v Variant) uint64 {
	return raw_variant_object_id(v.raw[0], v.raw[1], v.raw[2])
}

//gd:unsafe gd_variant_bool
func raw_variant_bool(v0, v1, v2 uint64) bool

func gd_variant_bool(v Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_bool(v.raw[0], v.raw[1], v.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_text
func raw_variant_text(v0, v1, v2 uint64) word

func gd_variant_text(v Variant) word {
	threadcheck.EnterCall()
	r := raw_variant_text(v.raw[0], v.raw[1], v.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_hash
func raw_variant_hash(v0, v1, v2 uint64, recursion_count int64) int64

func gd_variant_hash(v Variant, recursion_count int64) int64 {
	threadcheck.EnterCall()
	r := raw_variant_hash(v.raw[0], v.raw[1], v.raw[2], recursion_count)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_call
func raw_variant_call(v0, v1, v2 uint64, method word, count int64, args, result *Variant, err *Error)

func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	threadcheck.EnterCall()
	raw_variant_call(v.raw[0], v.raw[1], v.raw[2], method, int64(len(args)), unsafe.SliceData(args), result, err)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_variant_evaluate
func raw_variant_evaluate(op uint32, a0, a1, a2 uint64, b0, b1, b2 uint64, result *Variant) bool

func gd_variant_evaluate(op uint32, a, b Variant, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_evaluate(op, a.raw[0], a.raw[1], a.raw[2], b.raw[0], b.raw[1], b.raw[2], result)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_has_method
func raw_variant_has_method(v0, v1, v2 uint64, method word) bool

func gd_variant_has_method(v Variant, method word) bool {
	threadcheck.EnterCall()
	r := raw_variant_has_method(v.raw[0], v.raw[1], v.raw[2], method)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_hash_compare
func raw_variant_hash_compare(a0, a1, a2 uint64, b0, b1, b2 uint64) bool

func gd_variant_hash_compare(a, b Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_hash_compare(a.raw[0], a.raw[1], a.raw[2], b.raw[0], b.raw[1], b.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_get
func raw_variant_get(v0, v1, v2 uint64, k0, k1, k2 uint64, result *Variant) bool

func gd_variant_get(v, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_get(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], result)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_set
func raw_variant_set(v *Variant, k0, k1, k2 uint64, x0, x1, x2 uint64) bool

func gd_variant_set(v *Variant, key, value Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_set(v, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_get_named
func raw_variant_get_named(v0, v1, v2 uint64, name word, result *Variant) bool

func gd_variant_get_named(v Variant, name word, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_get_named(v.raw[0], v.raw[1], v.raw[2], name, result)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_set_named
func raw_variant_set_named(v *Variant, name word, x0, x1, x2 uint64) bool

func gd_variant_set_named(v *Variant, name word, value Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_set_named(v, name, value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_get_keyed
func raw_variant_get_keyed(v0, v1, v2 uint64, k0, k1, k2 uint64, result *Variant) bool

func gd_variant_get_keyed(v, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_get_keyed(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], result)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_set_keyed
func raw_variant_set_keyed(v *Variant, k0, k1, k2 uint64, x0, x1, x2 uint64) bool

func gd_variant_set_keyed(v *Variant, key, value Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_set_keyed(v, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_has_key
func raw_variant_has_key(v0, v1, v2 uint64, k0, k1, k2 uint64, valid *bool) bool

func gd_variant_has_key(v, key Variant, valid *bool) bool {
	threadcheck.EnterCall()
	r := raw_variant_has_key(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], valid)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_get_indexed
func raw_variant_get_indexed(v0, v1, v2 uint64, index int64, result *Variant, out_of_bounds *bool) bool

func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	threadcheck.EnterCall()
	r := raw_variant_get_indexed(v.raw[0], v.raw[1], v.raw[2], index, result, out_of_bounds)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_set_indexed
func raw_variant_set_indexed(v *Variant, index int64, x0, x1, x2 uint64, out_of_bounds *bool) bool

func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	threadcheck.EnterCall()
	r := raw_variant_set_indexed(v, index, value.raw[0], value.raw[1], value.raw[2], out_of_bounds)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_iter_init
func raw_variant_iter_init(v0, v1, v2 uint64, iter *Variant) bool

func gd_variant_iter_init(v Variant, iter *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_iter_init(v.raw[0], v.raw[1], v.raw[2], iter)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_iter_next
func raw_variant_iter_next(v0, v1, v2 uint64, iter *Variant) bool

func gd_variant_iter_next(v Variant, iter *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_iter_next(v.raw[0], v.raw[1], v.raw[2], iter)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_variant_iter_get
func raw_variant_iter_get(v0, v1, v2 uint64, i0, i1, i2 uint64, result *Variant) bool

func gd_variant_iter_get(v, iter Variant, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_variant_iter_get(v.raw[0], v.raw[1], v.raw[2], iter.raw[0], iter.raw[1], iter.raw[2], result)
	threadcheck.LeaveCall()
	return r
}

// Variant types.

//gd:unsafe gd_type_name
func gd_type_name(vtype uint32) word

//gd:unsafe gd_type_find
func gd_type_find(name word) uint32

//gd:unsafe gd_type_convertible
func raw_type_convertible(from, to uint32, strict uintptr) bool

func gd_type_convertible(from, to uint32, strict bool) bool {
	return raw_type_convertible(from, to, flag(strict))
}

//gd:unsafe gd_type_has_member
func gd_type_has_member(vtype uint32, member word) bool

//gd:unsafe gd_type_constant
func raw_type_constant(vtype uint32, constant word, result *Variant)

func gd_type_constant(vtype uint32, constant word, result *Variant) {
	threadcheck.EnterCall()
	raw_type_constant(vtype, constant, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_type_construct
func raw_type_construct(vtype uint32, count int64, args, result *Variant, err *Error)

func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	threadcheck.EnterCall()
	raw_type_construct(vtype, int64(len(args)), unsafe.SliceData(args), result, err)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_type_call
func raw_type_call(vtype uint32, method word, count int64, args, result *Variant, err *Error)

func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	threadcheck.EnterCall()
	raw_type_call(vtype, method, int64(len(args)), unsafe.SliceData(args), result, err)
	threadcheck.LeaveCall()
}

// Builtin functions.

//gd:unsafe gd_builtin_constructor_find
func gd_builtin_constructor_find(vtype uint32, n int64) word

//gd:unsafe gd_builtin_method_find
func gd_builtin_method_find(vtype uint32, method word, hash int64) word

//gd:unsafe gd_builtin_operator_find
func gd_builtin_operator_find(op, a, b uint32) word

//gd:unsafe gd_builtin_getter_find
func gd_builtin_getter_find(vtype uint32, member word) word

//gd:unsafe gd_builtin_setter_find
func gd_builtin_setter_find(vtype uint32, member word) word

//gd:unsafe gd_utility_find
func gd_utility_find(name word, hash int64) word

//gd:unsafe gd_builtin_construct
//go:noescape
func raw_builtin_construct(fn word, shape Shape, args, result unsafe.Pointer)

func gd_builtin_construct(fn word, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_construct(fn, shape, args, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_call
//go:noescape
func raw_builtin_call(fn word, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer)

func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_call(fn, self, shape, args, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_operate
func raw_builtin_operate(fn word, shape Shape, args, result unsafe.Pointer)

func gd_builtin_operate(fn word, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_operate(fn, shape, args, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_get
func raw_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer)

func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_get(fn, self, shape, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_set
func raw_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer)

func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_set(fn, self, shape, args)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_get_indexed
func raw_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer)

func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_get_indexed(vtype, self, index, shape, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_set_indexed
func raw_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer)

func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_set_indexed(vtype, self, index, shape, args)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_get_keyed
func raw_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer)

func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_get_keyed(vtype, self, shape, args, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_set_keyed
func raw_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer)

func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_set_keyed(vtype, self, shape, args)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_builtin_has_key
func raw_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool

func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	threadcheck.EnterCall()
	r := raw_builtin_has_key(vtype, self, shape, args)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_builtin_free
//go:noescape
func raw_builtin_free(vtype uint32, value unsafe.Pointer)

func gd_builtin_free(vtype uint32, value unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_builtin_free(vtype, value)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_utility_call
func raw_utility_call(fn word, shape Shape, args, result unsafe.Pointer)

func gd_utility_call(fn word, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	raw_utility_call(fn, shape, args, result)
	threadcheck.LeaveCall()
}

// Arrays, dictionaries and packed arrays.

//gd:unsafe gd_array_get
func raw_array_get(array word, index int64, result *Variant)

func gd_array_get(array word, index int64, result *Variant) {
	threadcheck.EnterCall()
	raw_array_get(array, index, result)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_array_set
func raw_array_set(array word, index int64, x0, x1, x2 uint64)

func gd_array_set(array word, index int64, value Variant) {
	threadcheck.EnterCall()
	raw_array_set(array, index, value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
}

//gd:unsafe gd_array_ref
func raw_array_ref(array *word, from word)

func gd_array_ref(array *word, from word) {
	threadcheck.EnterCall()
	raw_array_ref(array, from)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_array_set_typed
func raw_array_set_typed(array word, vtype uint32, class_name word, s0, s1, s2 uint64)

func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	threadcheck.EnterCall()
	raw_array_set_typed(array, vtype, class_name, script.raw[0], script.raw[1], script.raw[2])
	threadcheck.LeaveCall()
}

//gd:unsafe gd_dictionary_get
func raw_dictionary_get(dictionary word, k0, k1, k2 uint64, result *Variant) bool

func gd_dictionary_get(dictionary word, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	r := raw_dictionary_get(dictionary, key.raw[0], key.raw[1], key.raw[2], result)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_dictionary_set
func raw_dictionary_set(dictionary word, k0, k1, k2 uint64, x0, x1, x2 uint64)

func gd_dictionary_set(dictionary word, key, value Variant) {
	threadcheck.EnterCall()
	raw_dictionary_set(dictionary, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
}

//gd:unsafe gd_dictionary_set_typed
func raw_dictionary_set_typed(dictionary word, key_type uint32, key_class word, k0, k1, k2 uint64, value_type uint32, value_class word, x0, x1, x2 uint64)

func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	threadcheck.EnterCall()
	raw_dictionary_set_typed(dictionary, key_type, key_class, key_script.raw[0], key_script.raw[1], key_script.raw[2], value_type, value_class, value_script.raw[0], value_script.raw[1], value_script.raw[2])
	threadcheck.LeaveCall()
}

//gd:unsafe gd_packed_array_data
func raw_packed_array_data(vtype uint32, array0, array1 uintptr, index int64) Pointer

func gd_packed_array_data(vtype uint32, array packed, index int64) Pointer {
	return raw_packed_array_data(vtype, array[0], array[1], index)
}

//gd:unsafe gd_packed_array_edit
//go:noescape
func gd_packed_array_edit(vtype uint32, array *packed, index int64) MutablePointer

// Objects.

//gd:unsafe gd_class_find
func gd_class_find(name word) word

//gd:unsafe gd_method_find
func gd_method_find(class_name, method word, hash int64) word

//gd:unsafe gd_object_new
func raw_object_new(class_name word) word

func gd_object_new(class_name word) word {
	threadcheck.EnterCall()
	r := raw_object_new(class_name)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_object_free
func raw_object_free(object word)

func gd_object_free(object word) {
	threadcheck.EnterCall()
	raw_object_free(object)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_class
func gd_object_class(object word) word

//gd:unsafe gd_object_cast
func gd_object_cast(object, to word) word

//gd:unsafe gd_object_id
func gd_object_id(object word) uint64

//gd:unsafe gd_object_from_id
func gd_object_from_id(id uint64) word

//gd:unsafe gd_object_singleton
func raw_object_singleton(name word) word

func gd_object_singleton(name word) word {
	threadcheck.EnterCall()
	r := raw_object_singleton(name)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_ref_get
func gd_ref_get(ref Pointer) word

//gd:unsafe gd_ref_set
func raw_ref_set(ref MutablePointer, object word)

func gd_ref_set(ref MutablePointer, object word) {
	threadcheck.EnterCall()
	raw_ref_set(ref, object)
	threadcheck.LeaveCall()
}

// Callables.

//gd:unsafe gd_callable_new
//go:noescape
func raw_callable_new(id word, object_id uint64, result *[2]uint64)

func gd_callable_new(id word, object_id uint64, result *Callable) {
	raw_callable_new(id, object_id, &result.raw)
}

//gd:unsafe gd_callable_get_id
func raw_callable_get_id(callable0, callable1 uint64) word

func gd_callable_get_id(callable [2]uint64) word {
	return raw_callable_get_id(callable[0], callable[1])
}

// Extension classes.

//gd:unsafe gd_property_list_new
func gd_property_list_new(capacity int64) word

//gd:unsafe gd_property_list_push
func gd_property_list_push(list word, vtype uint32, name, class_name word, hint uint32, hint_string word, usage, meta uint32)

//gd:unsafe gd_property_list_free
func gd_property_list_free(list word)

//gd:unsafe gd_property_info_type
func gd_property_info_type(info word) uint32

//gd:unsafe gd_property_info_name
func gd_property_info_name(info word) word

//gd:unsafe gd_property_info_class_name
func gd_property_info_class_name(info word) word

//gd:unsafe gd_property_info_hint
func gd_property_info_hint(info word) uint32

//gd:unsafe gd_property_info_hint_string
func gd_property_info_hint_string(info word) word

//gd:unsafe gd_property_info_usage
func gd_property_info_usage(info word) uint32

//gd:unsafe gd_property_info_set
func gd_property_info_set(info word, vtype uint32, name, class_name word, hint uint32, hint_string word, usage uint32)

//gd:unsafe gd_method_list_new
func gd_method_list_new(capacity int64) word

//gd:unsafe gd_method_list_push
func raw_method_list_push(list, name, function word, flags uint32, result, arguments word, default_count int64, defaults Pointer)

func gd_method_list_push(list, name, function word, flags uint32, result, arguments word, default_count int64, defaults Pointer) {
	threadcheck.EnterCall()
	raw_method_list_push(list, name, function, flags, result, arguments, default_count, defaults)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_method_list_free
func raw_method_list_free(list word)

func gd_method_list_free(list word) {
	threadcheck.EnterCall()
	raw_method_list_free(list)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register
func raw_class_register(name, parent, id word, is_virtual, is_abstract, is_exposed, is_runtime uintptr, icon_path word)

func gd_class_register(name, parent, id word, is_virtual, is_abstract, is_exposed, is_runtime bool, icon_path word) {
	threadcheck.EnterCall()
	raw_class_register(name, parent, id, flag(is_virtual), flag(is_abstract), flag(is_exposed), flag(is_runtime), icon_path)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_unregister
func raw_class_unregister(name word)

func gd_class_unregister(name word) {
	threadcheck.EnterCall()
	raw_class_unregister(name)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_methods
func raw_class_register_methods(class_name, methods word)

func gd_class_register_methods(class_name, methods word) {
	threadcheck.EnterCall()
	raw_class_register_methods(class_name, methods)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_virtual
func raw_class_register_virtual(class_name, method word, flags uint32, result, arguments word)

func gd_class_register_virtual(class_name, method word, flags uint32, result, arguments word) {
	threadcheck.EnterCall()
	raw_class_register_virtual(class_name, method, flags, result, arguments)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_constant
func raw_class_register_constant(class_name, enum_name, constant word, value int64, bitfield uintptr)

func gd_class_register_constant(class_name, enum_name, constant word, value int64, bitfield bool) {
	threadcheck.EnterCall()
	raw_class_register_constant(class_name, enum_name, constant, value, flag(bitfield))
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_property
func raw_class_register_property(class_name, property, setter, getter word)

func gd_class_register_property(class_name, property, setter, getter word) {
	threadcheck.EnterCall()
	raw_class_register_property(class_name, property, setter, getter)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_property_indexed
func raw_class_register_property_indexed(class_name, property, setter, getter word, index int64)

func gd_class_register_property_indexed(class_name, property, setter, getter word, index int64) {
	threadcheck.EnterCall()
	raw_class_register_property_indexed(class_name, property, setter, getter, index)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_property_group
func raw_class_register_property_group(class_name, group, prefix word)

func gd_class_register_property_group(class_name, group, prefix word) {
	threadcheck.EnterCall()
	raw_class_register_property_group(class_name, group, prefix)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_property_subgroup
func raw_class_register_property_subgroup(class_name, subgroup, prefix word)

func gd_class_register_property_subgroup(class_name, subgroup, prefix word) {
	threadcheck.EnterCall()
	raw_class_register_property_subgroup(class_name, subgroup, prefix)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_class_register_signal
func raw_class_register_signal(class_name, signal, arguments word)

func gd_class_register_signal(class_name, signal, arguments word) {
	threadcheck.EnterCall()
	raw_class_register_signal(class_name, signal, arguments)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_set_instance
func raw_object_set_instance(object, class_name, instance word)

func gd_object_set_instance(object, class_name, instance word) {
	threadcheck.EnterCall()
	raw_object_set_instance(object, class_name, instance)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_associate
func raw_object_associate(object, association word)

func gd_object_associate(object, association word) {
	threadcheck.EnterCall()
	raw_object_associate(object, association)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_association
func raw_object_association(object word, create uintptr) word

func gd_object_association(object word, create bool) word {
	threadcheck.EnterCall()
	r := raw_object_association(object, flag(create))
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_object_dissociate
func raw_object_dissociate(object word)

func gd_object_dissociate(object word) {
	threadcheck.EnterCall()
	raw_object_dissociate(object)
	threadcheck.LeaveCall()
}

// Extension scripts.

//gd:unsafe gd_script_instance_new
func raw_script_instance_new(instance word) word

func gd_script_instance_new(instance word) word {
	threadcheck.EnterCall()
	r := raw_script_instance_new(instance)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_script_placeholder_new
func raw_script_placeholder_new(language, script, owner word) word

func gd_script_placeholder_new(language, script, owner word) word {
	threadcheck.EnterCall()
	r := raw_script_placeholder_new(language, script, owner)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_script_placeholder_update
func raw_script_placeholder_update(placeholder, properties, values word)

func gd_script_placeholder_update(placeholder, properties, values word) {
	threadcheck.EnterCall()
	raw_script_placeholder_update(placeholder, properties, values)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_set_script_instance
func raw_object_set_script_instance(object, instance word)

func gd_object_set_script_instance(object, instance word) {
	threadcheck.EnterCall()
	raw_object_set_script_instance(object, instance)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_object_get_script_instance
func raw_object_get_script_instance(object, language word) word

func gd_object_get_script_instance(object, language word) word {
	threadcheck.EnterCall()
	r := raw_object_get_script_instance(object, language)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_object_has_script_method
func raw_object_has_script_method(object, method word) bool

func gd_object_has_script_method(object, method word) bool {
	threadcheck.EnterCall()
	r := raw_object_has_script_method(object, method)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_script_property_add
func raw_script_property_add(add word, userdata Pointer, name word, x0, x1, x2 uint64)

func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	threadcheck.EnterCall()
	raw_script_property_add(add, userdata, name, value.raw[0], value.raw[1], value.raw[2])
	threadcheck.LeaveCall()
}

// Editor.

//gd:unsafe gd_editor_add_documentation
func raw_editor_add_documentation(xml unsafe.Pointer, size int64)

func gd_editor_add_documentation(xml string) {
	threadcheck.EnterCall()
	raw_editor_add_documentation(unsafe.Pointer(unsafe.StringData(xml)), int64(len(xml)))
	threadcheck.LeaveCall()
}

//gd:unsafe gd_editor_add_plugin
func raw_editor_add_plugin(class_name word)

func gd_editor_add_plugin(class_name word) {
	threadcheck.EnterCall()
	raw_editor_add_plugin(class_name)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_editor_remove_plugin
func raw_editor_remove_plugin(class_name word)

func gd_editor_remove_plugin(class_name word) {
	threadcheck.EnterCall()
	raw_editor_remove_plugin(class_name)
	threadcheck.LeaveCall()
}

// Shortcuts.

//gd:unsafe gd_file_access_write
func raw_file_access_write(file word, buf unsafe.Pointer, size int64)

func gd_file_access_write(file word, buf []byte) {
	threadcheck.EnterCall()
	raw_file_access_write(file, unsafe.Pointer(unsafe.SliceData(buf)), int64(len(buf)))
	threadcheck.LeaveCall()
}

//gd:unsafe gd_file_access_read
func raw_file_access_read(file word, buf unsafe.Pointer, size int64) int64

func gd_file_access_read(file word, buf []byte) int64 {
	threadcheck.EnterCall()
	r := raw_file_access_read(file, unsafe.Pointer(unsafe.SliceData(buf)), int64(len(buf)))
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_image_data
func gd_image_data(image word) Pointer

//gd:unsafe gd_image_edit
func gd_image_edit(image word) MutablePointer

//gd:unsafe gd_image_byte
func gd_image_byte(image word, offset int64) byte

//gd:unsafe gd_xml_parser_load
func raw_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64

func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64 {
	threadcheck.EnterCall()
	r := raw_xml_parser_load(parser, buf, size)
	threadcheck.LeaveCall()
	return r
}

//gd:unsafe gd_worker_thread_pool_add_task
func raw_worker_thread_pool_add_task(pool, task word, high_priority uintptr, description word)

func gd_worker_thread_pool_add_task(pool, task word, high_priority bool, description word) {
	threadcheck.EnterCall()
	raw_worker_thread_pool_add_task(pool, task, flag(high_priority), description)
	threadcheck.LeaveCall()
}

//gd:unsafe gd_worker_thread_pool_add_group_task
func raw_worker_thread_pool_add_group_task(pool, task word, elements, tasks int32, high_priority uintptr, description word)

func gd_worker_thread_pool_add_group_task(pool, task word, elements, tasks int32, high_priority bool, description word) {
	threadcheck.EnterCall()
	raw_worker_thread_pool_add_group_task(pool, task, elements, tasks, flag(high_priority), description)
	threadcheck.LeaveCall()
}

// gd_object_set_instance_id is gd_object_set_instance for an extension
// that keeps its own instance ids: the id is also the object's association.
// It is the one function here that the header does not have: the engine
// has it for the programs it loads, as it does for a WebAssembly guest.
//
//gd:unsafe gd_object_set_instance_id
func raw_object_set_instance_id(object, class_name, instance word)

func gd_object_set_instance_id(object, class_name, instance word) {
	threadcheck.EnterCall()
	raw_object_set_instance_id(object, class_name, instance)
	threadcheck.LeaveCall()
}

// Method calls.

// stage is what the engine is given for a call of a method, where it has to
// be in memory that does not move: the engine writes the result after the
// method has run, which can be Go code that grows this goroutine's stack,
// and it reads variant arguments where they are.
type stage struct {
	_       structs.HostLayout
	result  [maxResult / 8]uint64
	args    [10]Variant
	variant Variant
	err     Error
	more    []Variant // the arguments, when there are more than args holds
	pooled  bool
}

// One stage for each depth of nesting on the main thread: a call can run Go
// code that makes another. A call from another thread, or one that is
// nested deeper, has one from the heap, which is kept for the next.
var (
	stages     [8]stage
	stageDepth int
	stageSpare sync.Pool
)

func stageNew() *stage {
	if threadcheck.Main() && stageDepth < len(stages) {
		s := &stages[stageDepth]
		stageDepth++
		s.pooled = true
		return s
	}
	if s, ok := stageSpare.Get().(*stage); ok {
		return s
	}
	return new(stage)
}

func (s *stage) done() {
	s.more = nil
	if s.pooled {
		stageDepth--
		return
	}
	stageSpare.Put(s)
}

// variants copies the arguments of a call into the stage.
func (s *stage) variants(args []Variant) *Variant {
	if len(args) <= len(s.args) {
		copy(s.args[:], args)
		return &s.args[0]
	}
	s.more = append([]Variant(nil), args...)
	return unsafe.SliceData(s.more)
}

// The engine copies the packed arguments before it calls the method, so
// they can be on the goroutine's stack; the result is in a stage.
//
//gd:unsafe gd_method_call
//go:noescape
func raw_method_call(method, object word, shape Shape, args, result unsafe.Pointer)

//gd:unsafe gd_object_call
//go:noescape
func raw_object_call(method, object word, count int64, args, result *Variant, err *Error)

//gd:unsafe gd_object_call_script_method
//go:noescape
func raw_object_call_script_method(object, method word, count int64, args, result *Variant, err *Error)

// gd_method_send makes a call that has no result: at once on the main
// thread and on the engine's threads (a call costs little here, there is
// nothing to save by holding it back), and from a goroutine of the
// program's own in the ring that the main thread drains.
func gd_method_send(method, object word, shape Shape, args unsafe.Pointer) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		ring.Threads.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	gd_method_call_now(method, object, shape, args, nil)
}

// gd_method_call makes a call that has a result, by way of the main thread
// from a goroutine of the program's own.
func gd_method_call(method, object word, shape Shape, args, result unsafe.Pointer) {
	if threadcheck.Main() {
		if ring.Main.Pending() {
			ring.Main.Flush()
		}
	} else if !threadcheck.Engine() {
		ring.Threads.Call(object, method, uint64(shape), args, callerpc.Callerpc(), result, uintptr(shapeSizes[shape&0xF]))
		return
	}
	gd_method_call_now(method, object, shape, args, result)
}

// gd_method_call_now makes a method call on the calling thread, at once.
func gd_method_call_now(method, object word, shape Shape, args, result unsafe.Pointer) {
	s := stageNew()
	threadcheck.EnterCall()
	raw_method_call(method, object, shape, args, unsafe.Pointer(&s.result))
	threadcheck.LeaveCall()
	store(result, unsafe.Pointer(&s.result), uintptr(shapeSizes[shape&0xF]))
	s.done()
}

// store copies a result of the given size, with a plain move for the sizes
// nearly every result has.
func store(dst, src unsafe.Pointer, size uintptr) {
	switch size {
	case 0:
	case 1:
		*(*[1]byte)(dst) = *(*[1]byte)(src)
	case 4:
		*(*[4]byte)(dst) = *(*[4]byte)(src)
	case 8:
		*(*[8]byte)(dst) = *(*[8]byte)(src)
	case 12:
		*(*[12]byte)(dst) = *(*[12]byte)(src)
	case 16:
		*(*[16]byte)(dst) = *(*[16]byte)(src)
	case 24:
		*(*[24]byte)(dst) = *(*[24]byte)(src)
	default:
		copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(src), size))
	}
}

// gd_object_call makes a call with variants, on the main thread or one of
// the engine's.
func gd_object_call(method, object word, args []Variant, result *Variant, err *Error) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		// a goroutine of the program's own: variadic calls cannot be put in
		// the ring, so the main thread makes the call, in the ring's order.
		ring.Threads.Run(func() { gd_object_call(method, object, args, result, err) })
		return
	}
	s := stageNew()
	first := s.variants(args)
	threadcheck.EnterCall()
	raw_object_call(method, object, int64(len(args)), first, &s.variant, &s.err)
	threadcheck.LeaveCall()
	*result, *err = s.variant, s.err
	s.done()
}

func gd_object_call_script_method(object, method word, args []Variant, result *Variant, err *Error) {
	s := stageNew()
	first := s.variants(args)
	threadcheck.EnterCall()
	raw_object_call_script_method(object, method, int64(len(args)), first, &s.variant, &s.err)
	threadcheck.LeaveCall()
	*result, *err = s.variant, s.err
	s.done()
}

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: use
// struct{} for a method with no result. From a goroutine that is on
// neither the main thread nor one of the engine's, the call is handed to
// the main thread, and one with a result waits for it.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	args = noescape(args) // copied before anything can move it
	if unsafe.Sizeof(result) == 0 {
		gd_method_send(method.raw, obj.raw, shape, args)
		return result
	}
	if unsafe.Sizeof(result) > maxResult {
		panic("gdunsafe: result too large")
	}
	gd_method_call(method.raw, obj.raw, shape, args, unsafe.Pointer(&result))
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use, which a goroutine of the program's
// own calls on its own thread, at once, instead of having the main thread
// make the call. On the main thread it is [Object.CallShaped].
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	if threadcheck.Main() {
		return obj.CallShaped[T](method, shape, args) // in order, on the main thread
	}
	if unsafe.Sizeof(result) > maxResult {
		panic("gdunsafe: result too large")
	}
	gd_method_call_now(method.raw, obj.raw, shape, noescape(args), unsafe.Pointer(&result))
	return result
}

// Direct calls of methods.
//
// The engine has a function that takes a method's arguments as they are,
// in registers, in place of the call that finds them in memory by a shape
// (gd_method_call). The compiler replaces a call of [Object.CallShaped]
// whose arguments and result fit (see inline.gdDirectCall in cmd/compile)
// by a call of that function, when methodDirect has its address.

// gd_method_direct returns the address of the function, or 0: the engine
// has it for the programs it loads, the header does not. The function has
// the method, the object, the shape and the signature that the compiler
// has of the call in the first four registers of integers, then the
// arguments, each number in a register of its kind (those of integers go
// on from the eighth as Go has them, where C has none), and returns the
// result so.
//
//gd:unsafe gd_method_direct
func gd_method_direct() uintptr

var directFunction = gd_method_direct()

// methodDirect returns the address of the function to call for a method in
// place of [Object.CallShaped], or 0 where CallShaped is to be called: when
// the engine has none, and off the main thread, where a call is either the
// main thread's to make or is marked as one of Go's on the thread
// ([threadcheck.EnterCall], which the main thread has no use for).
func methodDirect(method Method) uintptr {
	if method.raw == 0 || !threadcheck.Main() {
		return 0
	}
	return directFunction
}

// The compiler calls directN with the method, the object, the shape, the
// signature, the arguments and the function's address in registers,
// whatever their types are: N is the number of words of integers and
// pointers, the address included, which is the last one.

//gd:unsafe *
func direct5(method, object, shape, signature, fn uintptr)

//gd:unsafe *
func direct6(method, object, shape, signature, a1, fn uintptr)

//gd:unsafe *
func direct7(method, object, shape, signature, a1, a2, fn uintptr)

//gd:unsafe *
func direct8(method, object, shape, signature, a1, a2, a3, fn uintptr)

//gd:unsafe *
func direct9(method, object, shape, signature, a1, a2, a3, a4, fn uintptr)

//gd:unsafe *
func direct10(method, object, shape, signature, a1, a2, a3, a4, a5, fn uintptr)

//gd:unsafe *
func direct11(method, object, shape, signature, a1, a2, a3, a4, a5, a6, fn uintptr)

//gd:unsafe *
func direct12(method, object, shape, signature, a1, a2, a3, a4, a5, a6, a7, fn uintptr)

//gd:unsafe *
func direct13(method, object, shape, signature, a1, a2, a3, a4, a5, a6, a7, a8, fn uintptr)

//gd:unsafe *
func direct14(method, object, shape, signature, a1, a2, a3, a4, a5, a6, a7, a8, a9, fn uintptr)

//gd:unsafe *
func direct15(method, object, shape, signature, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, fn uintptr)

//gd:unsafe *
func direct16(method, object, shape, signature, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, fn uintptr)
