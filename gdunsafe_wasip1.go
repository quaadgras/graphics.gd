//go:build wasip1

package gdunsafe

// A WebAssembly guest of the reloading host (see graphics.gd/startup) reaches
// the engine through gd.h itself: each of its functions is imported from the
// host, which has the engine. The engine's memory is not this program's, so
// an address in it is only ever a number here (see [Pointer.Read] and
// [MutablePointer.Write]), and the host is handed addresses in this
// program's memory, which it can reach.
//
// None of the imports is marked as keeping its pointers to itself, on
// purpose: what a pointer passed to the host points to is then on the heap,
// where it stays put. The engine can call back into this program before it
// writes a result, and a callback can move the stack it was called from.
//
// Everything is passed as WebAssembly has it: a handle or an address in the
// engine as an i64, what gd.h passes by value in more than one word (a
// variant, a callable, a packed array) by its address here, and a slice or a
// string as its address and its length.

import (
	"unsafe"

	"graphics.gd/internal/ring"
)

func wireBool(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// Init sets what the engine calls (there is one for the program). Here the
// engine was set up before the program started, so there is nothing more
// to do: the engine's pointers are not needed, and may be nil.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return true
}

//go:wasmimport gd gd_memory_load_u8
func wire_memory_load_u8(addr uint64) uint32

//go:wasmimport gd gd_memory_load_u64
func wire_memory_load_u64(addr uint64) uint64

//go:wasmimport gd gd_memory_load_u64_at
func wire_memory_load_u64_at(frame uint64, index uint64) uint64

// LoadAt returns the eight bytes that the index'th pointer of the list at
// ptr points to (an argument of a virtual call), which the host reads in
// one call of its own instead of two.
func (ptr Pointer) LoadAt(index int) uint64 {
	return wire_memory_load_u64_at(uint64(ptr), uint64(index))
}

//go:wasmimport gd gd_memory_store_u8
func wire_memory_store_u8(addr uint64, value uint32)

//go:wasmimport gd gd_memory_store_u64
func wire_memory_store_u64(addr uint64, value uint64)

// read copies size bytes from the engine's memory to dst.
func (ptr Pointer) read(dst unsafe.Pointer, size uintptr) {
	at, done := uint64(ptr), uintptr(0)
	for ; size-done >= 8; done += 8 {
		*(*uint64)(unsafe.Add(dst, done)) = wire_memory_load_u64(at + uint64(done))
	}
	for ; done < size; done++ {
		*(*uint8)(unsafe.Add(dst, done)) = uint8(wire_memory_load_u8(at + uint64(done)))
	}
}

// write copies size bytes from src to the engine's memory.
func (ptr MutablePointer) write(src unsafe.Pointer, size uintptr) {
	at, done := uint64(ptr), uintptr(0)
	for ; size-done >= 8; done += 8 {
		wire_memory_store_u64(at+uint64(done), *(*uint64)(unsafe.Add(src, done)))
	}
	for ; done < size; done++ {
		wire_memory_store_u8(at+uint64(done), uint32(*(*uint8)(unsafe.Add(src, done))))
	}
}

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() (v T) {
	Pointer(ptr).read(unsafe.Pointer(&v), unsafe.Sizeof(v))
	return v
}

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) {
	MutablePointer(ptr).write(unsafe.Pointer(&v), unsafe.Sizeof(v))
}

// The calls of methods that return nothing are held back and made together
// (see graphics.gd/internal/ring), in the order they were made in.

func init() {
	ring.Call = func(object, method uintptr, result unsafe.Pointer, shape uint64, args unsafe.Pointer) {
		wire_method_call_now(uint64(method), uint64(object), shape, args, result)
	}
}

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: see the
// one that cgo builds have.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	args = noescape(args) // copied before anything can move it
	if unsafe.Sizeof(result) == 0 {
		gd_method_send(method.raw, obj.raw, shape, args)
		return result
	}
	gd_method_call(method.raw, obj.raw, shape, args, unsafe.Pointer(&result))
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use, which a goroutine of the program's
// own calls on its own thread, at once, instead of having the main thread
// make the call. On the main thread it is [Object.CallShaped].
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	return obj.CallShaped[T](method, shape, args) // there is one thread
}

// gd.h, as the host has it.

//go:wasmimport gd gd_version_major
func wire_version_major() uint32

func gd_version_major() uint32 { return wire_version_major() }

//go:wasmimport gd gd_version_minor
func wire_version_minor() uint32

func gd_version_minor() uint32 { return wire_version_minor() }

//go:wasmimport gd gd_version_patch
func wire_version_patch() uint32

func gd_version_patch() uint32 { return wire_version_patch() }

//go:wasmimport gd gd_version_hex
func wire_version_hex() uint32

func gd_version_hex() uint32 { return wire_version_hex() }

//go:wasmimport gd gd_version_timestamp
func wire_version_timestamp() uint64

func gd_version_timestamp() uint64 { return wire_version_timestamp() }

//go:wasmimport gd gd_version_string
func wire_version_string() uint64

func gd_version_string() word { return word(wire_version_string()) }

//go:wasmimport gd gd_version_status
func wire_version_status() uint64

func gd_version_status() word { return word(wire_version_status()) }

//go:wasmimport gd gd_version_build
func wire_version_build() uint64

func gd_version_build() word { return word(wire_version_build()) }

//go:wasmimport gd gd_version_hash
func wire_version_hash() uint64

func gd_version_hash() word { return word(wire_version_hash()) }

//go:wasmimport gd gd_library_location
func wire_library_location() uint64

func gd_library_location() word { return word(wire_library_location()) }

//go:wasmimport gd gd_thread_is_main
func wire_thread_is_main() uint32

func gd_thread_is_main() bool { return wire_thread_is_main() != 0 }

//go:wasmimport gd gd_log
func wire_log(level uint32, text unsafe.Pointer, text_len int64, code unsafe.Pointer, code_len int64, fn unsafe.Pointer, fn_len int64, file unsafe.Pointer, file_len int64, line int32, notify_editor uint32)

func gd_log(level uint32, text string, code string, fn string, file string, line int32, notify_editor bool) {
	wire_log(uint32(level), unsafe.Pointer(unsafe.StringData(text)), int64(len(text)), unsafe.Pointer(unsafe.StringData(code)), int64(len(code)), unsafe.Pointer(unsafe.StringData(fn)), int64(len(fn)), unsafe.Pointer(unsafe.StringData(file)), int64(len(file)), int32(line), wireBool(notify_editor))
}

//go:wasmimport gd gd_memory_alloc
func wire_memory_alloc(size int64, padded uint32) uint64

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	return MutablePointer(wire_memory_alloc(int64(size), wireBool(padded)))
}

//go:wasmimport gd gd_memory_resize
func wire_memory_resize(ptr uint64, size int64, padded uint32) uint64

func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	return MutablePointer(wire_memory_resize(uint64(ptr), int64(size), wireBool(padded)))
}

//go:wasmimport gd gd_memory_free
func wire_memory_free(ptr uint64, padded uint32)

func gd_memory_free(ptr MutablePointer, padded bool) { wire_memory_free(uint64(ptr), wireBool(padded)) }

//go:wasmimport gd gd_memory_clear
func wire_memory_clear(ptr uint64, size int64)

func gd_memory_clear(ptr MutablePointer, size int64) { wire_memory_clear(uint64(ptr), int64(size)) }

//go:wasmimport gd gd_memory_sizeof
func wire_memory_sizeof(native_struct uint64) int64

func gd_memory_sizeof(native_struct word) int64 { return wire_memory_sizeof(uint64(native_struct)) }

//go:wasmimport gd gd_string_decode
func wire_string_decode(encoding uint32, text unsafe.Pointer, size int64) uint64

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) word {
	return word(wire_string_decode(uint32(encoding), text, int64(size)))
}

//go:wasmimport gd gd_string_encode
func wire_string_encode(encoding uint32, s uint64, buf unsafe.Pointer, size int64) int64

func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) int64 {
	return wire_string_encode(uint32(encoding), uint64(s), buf, int64(size))
}

//go:wasmimport gd gd_string_intern
func wire_string_intern(encoding uint32, text unsafe.Pointer, size int64) uint64

func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) word {
	return word(wire_string_intern(uint32(encoding), text, int64(size)))
}

//go:wasmimport gd gd_string_at
func wire_string_at(s uint64, index int64) int32

func gd_string_at(s word, index int64) int32 { return wire_string_at(uint64(s), int64(index)) }

//go:wasmimport gd gd_string_data
func wire_string_data(s uint64) uint64

func gd_string_data(s word) Pointer { return Pointer(wire_string_data(uint64(s))) }

//go:wasmimport gd gd_string_edit
func wire_string_edit(s unsafe.Pointer, index int64) uint64

func gd_string_edit(s *word, index int64) MutablePointer {
	return MutablePointer(wire_string_edit(unsafe.Pointer(s), int64(index)))
}

//go:wasmimport gd gd_string_resize
func wire_string_resize(s uint64, size int64) uint64

func gd_string_resize(s word, size int64) word {
	return word(wire_string_resize(uint64(s), int64(size)))
}

//go:wasmimport gd gd_string_append
func wire_string_append(s uint64, other uint64) uint64

func gd_string_append(s word, other word) word {
	return word(wire_string_append(uint64(s), uint64(other)))
}

//go:wasmimport gd gd_string_append_rune
func wire_string_append_rune(s uint64, r int32) uint64

func gd_string_append_rune(s word, r rune) word {
	return word(wire_string_append_rune(uint64(s), int32(r)))
}

//go:wasmimport gd gd_variant_nil
func wire_variant_nil(result unsafe.Pointer)

func gd_variant_nil(result *Variant) { wire_variant_nil(unsafe.Pointer(result)) }

//go:wasmimport gd gd_variant_type
func wire_variant_type(v unsafe.Pointer) uint32

func gd_variant_type(v Variant) uint32 { return wire_variant_type(unsafe.Pointer(&v)) }

//go:wasmimport gd gd_variant_copy
func wire_variant_copy(v unsafe.Pointer, deep uint32, result unsafe.Pointer)

func gd_variant_copy(v Variant, deep bool, result *Variant) {
	wire_variant_copy(unsafe.Pointer(&v), wireBool(deep), unsafe.Pointer(result))
}

//go:wasmimport gd gd_variant_free
func wire_variant_free(v unsafe.Pointer)

func gd_variant_free(v Variant) { wire_variant_free(unsafe.Pointer(&v)) }

//go:wasmimport gd gd_variant_from
func wire_variant_from(vtype uint32, value unsafe.Pointer, result unsafe.Pointer)

func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	wire_variant_from(uint32(vtype), value, unsafe.Pointer(result))
}

//go:wasmimport gd gd_variant_into
func wire_variant_into(vtype uint32, v unsafe.Pointer, result unsafe.Pointer)

func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	wire_variant_into(uint32(vtype), unsafe.Pointer(&v), result)
}

//go:wasmimport gd gd_variant_data
func wire_variant_data(vtype uint32, v unsafe.Pointer) uint64

func gd_variant_data(vtype uint32, v Variant) Pointer {
	return Pointer(wire_variant_data(uint32(vtype), unsafe.Pointer(&v)))
}

//go:wasmimport gd gd_variant_object_id
func wire_variant_object_id(v unsafe.Pointer) uint64

func gd_variant_object_id(v Variant) uint64 { return wire_variant_object_id(unsafe.Pointer(&v)) }

//go:wasmimport gd gd_variant_bool
func wire_variant_bool(v unsafe.Pointer) uint32

func gd_variant_bool(v Variant) bool { return wire_variant_bool(unsafe.Pointer(&v)) != 0 }

//go:wasmimport gd gd_variant_text
func wire_variant_text(v unsafe.Pointer) uint64

func gd_variant_text(v Variant) word { return word(wire_variant_text(unsafe.Pointer(&v))) }

//go:wasmimport gd gd_variant_hash
func wire_variant_hash(v unsafe.Pointer, recursion_count int64) int64

func gd_variant_hash(v Variant, recursion_count int64) int64 {
	return wire_variant_hash(unsafe.Pointer(&v), int64(recursion_count))
}

//go:wasmimport gd gd_variant_call
func wire_variant_call(v unsafe.Pointer, method uint64, args unsafe.Pointer, args_len int64, result unsafe.Pointer, err unsafe.Pointer)

func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	wire_variant_call(unsafe.Pointer(&v), uint64(method), unsafe.Pointer(unsafe.SliceData(args)), int64(len(args)), unsafe.Pointer(result), unsafe.Pointer(err))
}

//go:wasmimport gd gd_variant_evaluate
func wire_variant_evaluate(op uint32, a unsafe.Pointer, b unsafe.Pointer, result unsafe.Pointer) uint32

func gd_variant_evaluate(op uint32, a Variant, b Variant, result *Variant) bool {
	return wire_variant_evaluate(uint32(op), unsafe.Pointer(&a), unsafe.Pointer(&b), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_variant_has_method
func wire_variant_has_method(v unsafe.Pointer, method uint64) uint32

func gd_variant_has_method(v Variant, method word) bool {
	return wire_variant_has_method(unsafe.Pointer(&v), uint64(method)) != 0
}

//go:wasmimport gd gd_variant_hash_compare
func wire_variant_hash_compare(a unsafe.Pointer, b unsafe.Pointer) uint32

func gd_variant_hash_compare(a Variant, b Variant) bool {
	return wire_variant_hash_compare(unsafe.Pointer(&a), unsafe.Pointer(&b)) != 0
}

//go:wasmimport gd gd_variant_get
func wire_variant_get(v unsafe.Pointer, key unsafe.Pointer, result unsafe.Pointer) uint32

func gd_variant_get(v Variant, key Variant, result *Variant) bool {
	return wire_variant_get(unsafe.Pointer(&v), unsafe.Pointer(&key), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_variant_set
func wire_variant_set(v unsafe.Pointer, key unsafe.Pointer, value unsafe.Pointer) uint32

func gd_variant_set(v *Variant, key Variant, value Variant) bool {
	return wire_variant_set(unsafe.Pointer(v), unsafe.Pointer(&key), unsafe.Pointer(&value)) != 0
}

//go:wasmimport gd gd_variant_get_named
func wire_variant_get_named(v unsafe.Pointer, name uint64, result unsafe.Pointer) uint32

func gd_variant_get_named(v Variant, name word, result *Variant) bool {
	return wire_variant_get_named(unsafe.Pointer(&v), uint64(name), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_variant_set_named
func wire_variant_set_named(v unsafe.Pointer, name uint64, value unsafe.Pointer) uint32

func gd_variant_set_named(v *Variant, name word, value Variant) bool {
	return wire_variant_set_named(unsafe.Pointer(v), uint64(name), unsafe.Pointer(&value)) != 0
}

//go:wasmimport gd gd_variant_get_keyed
func wire_variant_get_keyed(v unsafe.Pointer, key unsafe.Pointer, result unsafe.Pointer) uint32

func gd_variant_get_keyed(v Variant, key Variant, result *Variant) bool {
	return wire_variant_get_keyed(unsafe.Pointer(&v), unsafe.Pointer(&key), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_variant_set_keyed
func wire_variant_set_keyed(v unsafe.Pointer, key unsafe.Pointer, value unsafe.Pointer) uint32

func gd_variant_set_keyed(v *Variant, key Variant, value Variant) bool {
	return wire_variant_set_keyed(unsafe.Pointer(v), unsafe.Pointer(&key), unsafe.Pointer(&value)) != 0
}

//go:wasmimport gd gd_variant_has_key
func wire_variant_has_key(v unsafe.Pointer, key unsafe.Pointer, valid unsafe.Pointer) uint32

func gd_variant_has_key(v Variant, key Variant, valid *bool) bool {
	return wire_variant_has_key(unsafe.Pointer(&v), unsafe.Pointer(&key), unsafe.Pointer(valid)) != 0
}

//go:wasmimport gd gd_variant_get_indexed
func wire_variant_get_indexed(v unsafe.Pointer, index int64, result unsafe.Pointer, out_of_bounds unsafe.Pointer) uint32

func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	return wire_variant_get_indexed(unsafe.Pointer(&v), int64(index), unsafe.Pointer(result), unsafe.Pointer(out_of_bounds)) != 0
}

//go:wasmimport gd gd_variant_set_indexed
func wire_variant_set_indexed(v unsafe.Pointer, index int64, value unsafe.Pointer, out_of_bounds unsafe.Pointer) uint32

func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	return wire_variant_set_indexed(unsafe.Pointer(v), int64(index), unsafe.Pointer(&value), unsafe.Pointer(out_of_bounds)) != 0
}

//go:wasmimport gd gd_variant_iter_init
func wire_variant_iter_init(v unsafe.Pointer, iter unsafe.Pointer) uint32

func gd_variant_iter_init(v Variant, iter *Variant) bool {
	return wire_variant_iter_init(unsafe.Pointer(&v), unsafe.Pointer(iter)) != 0
}

//go:wasmimport gd gd_variant_iter_next
func wire_variant_iter_next(v unsafe.Pointer, iter unsafe.Pointer) uint32

func gd_variant_iter_next(v Variant, iter *Variant) bool {
	return wire_variant_iter_next(unsafe.Pointer(&v), unsafe.Pointer(iter)) != 0
}

//go:wasmimport gd gd_variant_iter_get
func wire_variant_iter_get(v unsafe.Pointer, iter unsafe.Pointer, result unsafe.Pointer) uint32

func gd_variant_iter_get(v Variant, iter Variant, result *Variant) bool {
	return wire_variant_iter_get(unsafe.Pointer(&v), unsafe.Pointer(&iter), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_type_name
func wire_type_name(vtype uint32) uint64

func gd_type_name(vtype uint32) word { return word(wire_type_name(uint32(vtype))) }

//go:wasmimport gd gd_type_find
func wire_type_find(name uint64) uint32

func gd_type_find(name word) uint32 { return wire_type_find(uint64(name)) }

//go:wasmimport gd gd_type_convertible
func wire_type_convertible(from uint32, to uint32, strict uint32) uint32

func gd_type_convertible(from uint32, to uint32, strict bool) bool {
	return wire_type_convertible(uint32(from), uint32(to), wireBool(strict)) != 0
}

//go:wasmimport gd gd_type_has_member
func wire_type_has_member(vtype uint32, member uint64) uint32

func gd_type_has_member(vtype uint32, member word) bool {
	return wire_type_has_member(uint32(vtype), uint64(member)) != 0
}

//go:wasmimport gd gd_type_constant
func wire_type_constant(vtype uint32, constant uint64, result unsafe.Pointer)

func gd_type_constant(vtype uint32, constant word, result *Variant) {
	wire_type_constant(uint32(vtype), uint64(constant), unsafe.Pointer(result))
}

//go:wasmimport gd gd_type_construct
func wire_type_construct(vtype uint32, args unsafe.Pointer, args_len int64, result unsafe.Pointer, err unsafe.Pointer)

func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	wire_type_construct(uint32(vtype), unsafe.Pointer(unsafe.SliceData(args)), int64(len(args)), unsafe.Pointer(result), unsafe.Pointer(err))
}

//go:wasmimport gd gd_type_call
func wire_type_call(vtype uint32, method uint64, args unsafe.Pointer, args_len int64, result unsafe.Pointer, err unsafe.Pointer)

func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	wire_type_call(uint32(vtype), uint64(method), unsafe.Pointer(unsafe.SliceData(args)), int64(len(args)), unsafe.Pointer(result), unsafe.Pointer(err))
}

//go:wasmimport gd gd_builtin_constructor_find
func wire_builtin_constructor_find(vtype uint32, n int64) uint64

func gd_builtin_constructor_find(vtype uint32, n int64) word {
	return word(wire_builtin_constructor_find(uint32(vtype), int64(n)))
}

//go:wasmimport gd gd_builtin_method_find
func wire_builtin_method_find(vtype uint32, method uint64, hash int64) uint64

func gd_builtin_method_find(vtype uint32, method word, hash int64) word {
	return word(wire_builtin_method_find(uint32(vtype), uint64(method), int64(hash)))
}

//go:wasmimport gd gd_builtin_operator_find
func wire_builtin_operator_find(op uint32, a uint32, b uint32) uint64

func gd_builtin_operator_find(op uint32, a uint32, b uint32) word {
	return word(wire_builtin_operator_find(uint32(op), uint32(a), uint32(b)))
}

//go:wasmimport gd gd_builtin_getter_find
func wire_builtin_getter_find(vtype uint32, member uint64) uint64

func gd_builtin_getter_find(vtype uint32, member word) word {
	return word(wire_builtin_getter_find(uint32(vtype), uint64(member)))
}

//go:wasmimport gd gd_builtin_setter_find
func wire_builtin_setter_find(vtype uint32, member uint64) uint64

func gd_builtin_setter_find(vtype uint32, member word) word {
	return word(wire_builtin_setter_find(uint32(vtype), uint64(member)))
}

//go:wasmimport gd gd_utility_find
func wire_utility_find(name uint64, hash int64) uint64

func gd_utility_find(name word, hash int64) word {
	return word(wire_utility_find(uint64(name), int64(hash)))
}

//go:wasmimport gd gd_builtin_construct
func wire_builtin_construct(fn uint64, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_builtin_construct(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_builtin_construct(uint64(fn), uint64(shape), args, result)
}

//go:wasmimport gd gd_builtin_call
func wire_builtin_call(fn uint64, self unsafe.Pointer, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_builtin_call(uint64(fn), self, uint64(shape), args, result)
}

//go:wasmimport gd gd_builtin_operate
func wire_builtin_operate(fn uint64, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_builtin_operate(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_builtin_operate(uint64(fn), uint64(shape), args, result)
}

//go:wasmimport gd gd_builtin_get
func wire_builtin_get(fn uint64, self unsafe.Pointer, shape uint64, result unsafe.Pointer)

func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	wire_builtin_get(uint64(fn), self, uint64(shape), result)
}

//go:wasmimport gd gd_builtin_set
func wire_builtin_set(fn uint64, self unsafe.Pointer, shape uint64, args unsafe.Pointer)

func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	wire_builtin_set(uint64(fn), self, uint64(shape), args)
}

//go:wasmimport gd gd_builtin_get_indexed
func wire_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape uint64, result unsafe.Pointer)

func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	wire_builtin_get_indexed(uint32(vtype), self, int64(index), uint64(shape), result)
}

//go:wasmimport gd gd_builtin_set_indexed
func wire_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape uint64, args unsafe.Pointer)

func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	wire_builtin_set_indexed(uint32(vtype), self, int64(index), uint64(shape), args)
}

//go:wasmimport gd gd_builtin_get_keyed
func wire_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_builtin_get_keyed(uint32(vtype), self, uint64(shape), args, result)
}

//go:wasmimport gd gd_builtin_set_keyed
func wire_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape uint64, args unsafe.Pointer)

func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	wire_builtin_set_keyed(uint32(vtype), self, uint64(shape), args)
}

//go:wasmimport gd gd_builtin_has_key
func wire_builtin_has_key(vtype uint32, self unsafe.Pointer, shape uint64, args unsafe.Pointer) uint32

func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	return wire_builtin_has_key(uint32(vtype), self, uint64(shape), args) != 0
}

//go:wasmimport gd gd_builtin_free
func wire_builtin_free(vtype uint32, value unsafe.Pointer)

func gd_builtin_free(vtype uint32, value unsafe.Pointer) { wire_builtin_free(uint32(vtype), value) }

//go:wasmimport gd gd_utility_call
func wire_utility_call(fn uint64, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_utility_call(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_utility_call(uint64(fn), uint64(shape), args, result)
}

//go:wasmimport gd gd_array_get
func wire_array_get(array uint64, index int64, result unsafe.Pointer)

func gd_array_get(array word, index int64, result *Variant) {
	wire_array_get(uint64(array), int64(index), unsafe.Pointer(result))
}

//go:wasmimport gd gd_array_set
func wire_array_set(array uint64, index int64, value unsafe.Pointer)

func gd_array_set(array word, index int64, value Variant) {
	wire_array_set(uint64(array), int64(index), unsafe.Pointer(&value))
}

//go:wasmimport gd gd_array_ref
func wire_array_ref(array unsafe.Pointer, from uint64)

func gd_array_ref(array *word, from word) { wire_array_ref(unsafe.Pointer(array), uint64(from)) }

//go:wasmimport gd gd_array_set_typed
func wire_array_set_typed(array uint64, vtype uint32, class_name uint64, script unsafe.Pointer)

func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	wire_array_set_typed(uint64(array), uint32(vtype), uint64(class_name), unsafe.Pointer(&script))
}

//go:wasmimport gd gd_dictionary_get
func wire_dictionary_get(dictionary uint64, key unsafe.Pointer, result unsafe.Pointer) uint32

func gd_dictionary_get(dictionary word, key Variant, result *Variant) bool {
	return wire_dictionary_get(uint64(dictionary), unsafe.Pointer(&key), unsafe.Pointer(result)) != 0
}

//go:wasmimport gd gd_dictionary_set
func wire_dictionary_set(dictionary uint64, key unsafe.Pointer, value unsafe.Pointer)

func gd_dictionary_set(dictionary word, key Variant, value Variant) {
	wire_dictionary_set(uint64(dictionary), unsafe.Pointer(&key), unsafe.Pointer(&value))
}

//go:wasmimport gd gd_dictionary_set_typed
func wire_dictionary_set_typed(dictionary uint64, key_type uint32, key_class uint64, key_script unsafe.Pointer, value_type uint32, value_class uint64, value_script unsafe.Pointer)

func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	wire_dictionary_set_typed(uint64(dictionary), uint32(key_type), uint64(key_class), unsafe.Pointer(&key_script), uint32(value_type), uint64(value_class), unsafe.Pointer(&value_script))
}

//go:wasmimport gd gd_packed_array_data
func wire_packed_array_data(vtype uint32, array unsafe.Pointer, index int64) uint64

func gd_packed_array_data(vtype uint32, array packed, index int64) Pointer {
	return Pointer(wire_packed_array_data(uint32(vtype), unsafe.Pointer(&array), int64(index)))
}

//go:wasmimport gd gd_packed_array_edit
func wire_packed_array_edit(vtype uint32, array unsafe.Pointer, index int64) uint64

func gd_packed_array_edit(vtype uint32, array *packed, index int64) MutablePointer {
	return MutablePointer(wire_packed_array_edit(uint32(vtype), unsafe.Pointer(array), int64(index)))
}

//go:wasmimport gd gd_class_find
func wire_class_find(name uint64) uint64

func gd_class_find(name word) word { return word(wire_class_find(uint64(name))) }

//go:wasmimport gd gd_method_find
func wire_method_find(class_name uint64, method uint64, hash int64) uint64

func gd_method_find(class_name word, method word, hash int64) word {
	return word(wire_method_find(uint64(class_name), uint64(method), int64(hash)))
}

//go:wasmimport gd gd_object_new
func wire_object_new(class_name uint64) uint64

func gd_object_new(class_name word) word { return word(wire_object_new(uint64(class_name))) }

//go:wasmimport gd gd_object_free
func wire_object_free(object uint64)

func gd_object_free(object word) { wire_object_free(uint64(object)) }

//go:wasmimport gd gd_object_class
func wire_object_class(object uint64) uint64

func gd_object_class(object word) word { return word(wire_object_class(uint64(object))) }

//go:wasmimport gd gd_object_cast
func wire_object_cast(object uint64, to uint64) uint64

func gd_object_cast(object word, to word) word {
	return word(wire_object_cast(uint64(object), uint64(to)))
}

//go:wasmimport gd gd_object_id
func wire_object_id(object uint64) uint64

func gd_object_id(object word) uint64 { return wire_object_id(uint64(object)) }

//go:wasmimport gd gd_object_from_id
func wire_object_from_id(id uint64) uint64

func gd_object_from_id(id uint64) word { return word(wire_object_from_id(uint64(id))) }

//go:wasmimport gd gd_object_singleton
func wire_object_singleton(name uint64) uint64

func gd_object_singleton(name word) word { return word(wire_object_singleton(uint64(name))) }

//go:wasmimport gd gd_method_send
func wire_method_send(method uint64, object uint64, shape uint64, args unsafe.Pointer)

// The host buffers it, where there is something to save by that: a call
// buffered here would still be a call of the host's each when flushed.
func gd_method_send(method word, object word, shape Shape, args unsafe.Pointer) {
	wire_method_send(uint64(method), uint64(object), uint64(shape), args)
}

//go:wasmimport gd gd_method_call
func wire_method_call(method uint64, object uint64, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_method_call(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	if ring.Main.Pending() {
		ring.Main.Flush()
	}
	wire_method_call(uint64(method), uint64(object), uint64(shape), args, result)
}

//go:wasmimport gd gd_method_call_now
func wire_method_call_now(method uint64, object uint64, shape uint64, args unsafe.Pointer, result unsafe.Pointer)

func gd_method_call_now(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	wire_method_call_now(uint64(method), uint64(object), uint64(shape), args, result)
}

//go:wasmimport gd gd_object_call
func wire_object_call(method uint64, object uint64, args unsafe.Pointer, args_len int64, result unsafe.Pointer, err unsafe.Pointer)

func gd_object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	wire_object_call(uint64(method), uint64(object), unsafe.Pointer(unsafe.SliceData(args)), int64(len(args)), unsafe.Pointer(result), unsafe.Pointer(err))
}

//go:wasmimport gd gd_ref_get
func wire_ref_get(ref uint64) uint64

func gd_ref_get(ref Pointer) word { return word(wire_ref_get(uint64(ref))) }

//go:wasmimport gd gd_ref_set
func wire_ref_set(ref uint64, object uint64)

func gd_ref_set(ref MutablePointer, object word) { wire_ref_set(uint64(ref), uint64(object)) }

//go:wasmimport gd gd_callable_new
func wire_callable_new(id uint64, object_id uint64, result unsafe.Pointer)

func gd_callable_new(id word, object_id uint64, result *Callable) {
	wire_callable_new(uint64(id), uint64(object_id), unsafe.Pointer(result))
}

//go:wasmimport gd gd_callable_get_id
func wire_callable_get_id(callable unsafe.Pointer) uint64

func gd_callable_get_id(callable [2]uint64) word {
	return word(wire_callable_get_id(unsafe.Pointer(&callable)))
}

//go:wasmimport gd gd_property_list_new
func wire_property_list_new(capacity int64) uint64

func gd_property_list_new(capacity int64) word { return word(wire_property_list_new(int64(capacity))) }

//go:wasmimport gd gd_property_list_push
func wire_property_list_push(list uint64, vtype uint32, name uint64, class_name uint64, hint uint32, hint_string uint64, usage uint32, meta uint32)

func gd_property_list_push(list word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32, meta uint32) {
	wire_property_list_push(uint64(list), uint32(vtype), uint64(name), uint64(class_name), uint32(hint), uint64(hint_string), uint32(usage), uint32(meta))
}

//go:wasmimport gd gd_property_list_free
func wire_property_list_free(list uint64)

func gd_property_list_free(list word) { wire_property_list_free(uint64(list)) }

//go:wasmimport gd gd_property_info_type
func wire_property_info_type(info uint64) uint32

func gd_property_info_type(info word) uint32 { return wire_property_info_type(uint64(info)) }

//go:wasmimport gd gd_property_info_name
func wire_property_info_name(info uint64) uint64

func gd_property_info_name(info word) word { return word(wire_property_info_name(uint64(info))) }

//go:wasmimport gd gd_property_info_class_name
func wire_property_info_class_name(info uint64) uint64

func gd_property_info_class_name(info word) word {
	return word(wire_property_info_class_name(uint64(info)))
}

//go:wasmimport gd gd_property_info_hint
func wire_property_info_hint(info uint64) uint32

func gd_property_info_hint(info word) uint32 { return wire_property_info_hint(uint64(info)) }

//go:wasmimport gd gd_property_info_hint_string
func wire_property_info_hint_string(info uint64) uint64

func gd_property_info_hint_string(info word) word {
	return word(wire_property_info_hint_string(uint64(info)))
}

//go:wasmimport gd gd_property_info_usage
func wire_property_info_usage(info uint64) uint32

func gd_property_info_usage(info word) uint32 { return wire_property_info_usage(uint64(info)) }

//go:wasmimport gd gd_property_info_set
func wire_property_info_set(info uint64, vtype uint32, name uint64, class_name uint64, hint uint32, hint_string uint64, usage uint32)

func gd_property_info_set(info word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32) {
	wire_property_info_set(uint64(info), uint32(vtype), uint64(name), uint64(class_name), uint32(hint), uint64(hint_string), uint32(usage))
}

//go:wasmimport gd gd_method_list_new
func wire_method_list_new(capacity int64) uint64

func gd_method_list_new(capacity int64) word { return word(wire_method_list_new(int64(capacity))) }

//go:wasmimport gd gd_method_list_push
func wire_method_list_push(list uint64, name uint64, function uint64, flags uint32, result uint64, arguments uint64, default_count int64, defaults uint64)

func gd_method_list_push(list word, name word, function word, flags uint32, result word, arguments word, default_count int64, defaults Pointer) {
	wire_method_list_push(uint64(list), uint64(name), uint64(function), uint32(flags), uint64(result), uint64(arguments), int64(default_count), uint64(defaults))
}

//go:wasmimport gd gd_method_list_free
func wire_method_list_free(list uint64)

func gd_method_list_free(list word) { wire_method_list_free(uint64(list)) }

//go:wasmimport gd gd_class_register
func wire_class_register(name uint64, parent uint64, id uint64, is_virtual uint32, is_abstract uint32, is_exposed uint32, is_runtime uint32, icon_path uint64)

func gd_class_register(name word, parent word, id word, is_virtual bool, is_abstract bool, is_exposed bool, is_runtime bool, icon_path word) {
	wire_class_register(uint64(name), uint64(parent), uint64(id), wireBool(is_virtual), wireBool(is_abstract), wireBool(is_exposed), wireBool(is_runtime), uint64(icon_path))
}

//go:wasmimport gd gd_class_unregister
func wire_class_unregister(name uint64)

func gd_class_unregister(name word) { wire_class_unregister(uint64(name)) }

//go:wasmimport gd gd_class_register_methods
func wire_class_register_methods(class_name uint64, methods uint64)

func gd_class_register_methods(class_name word, methods word) {
	wire_class_register_methods(uint64(class_name), uint64(methods))
}

//go:wasmimport gd gd_class_register_virtual
func wire_class_register_virtual(class_name uint64, method uint64, flags uint32, result uint64, arguments uint64)

func gd_class_register_virtual(class_name word, method word, flags uint32, result word, arguments word) {
	wire_class_register_virtual(uint64(class_name), uint64(method), uint32(flags), uint64(result), uint64(arguments))
}

//go:wasmimport gd gd_class_register_constant
func wire_class_register_constant(class_name uint64, enum_name uint64, constant uint64, value int64, bitfield uint32)

func gd_class_register_constant(class_name word, enum_name word, constant word, value int64, bitfield bool) {
	wire_class_register_constant(uint64(class_name), uint64(enum_name), uint64(constant), int64(value), wireBool(bitfield))
}

//go:wasmimport gd gd_class_register_property
func wire_class_register_property(class_name uint64, property uint64, setter uint64, getter uint64)

func gd_class_register_property(class_name word, property word, setter word, getter word) {
	wire_class_register_property(uint64(class_name), uint64(property), uint64(setter), uint64(getter))
}

//go:wasmimport gd gd_class_register_property_indexed
func wire_class_register_property_indexed(class_name uint64, property uint64, setter uint64, getter uint64, index int64)

func gd_class_register_property_indexed(class_name word, property word, setter word, getter word, index int64) {
	wire_class_register_property_indexed(uint64(class_name), uint64(property), uint64(setter), uint64(getter), int64(index))
}

//go:wasmimport gd gd_class_register_property_group
func wire_class_register_property_group(class_name uint64, group uint64, prefix uint64)

func gd_class_register_property_group(class_name word, group word, prefix word) {
	wire_class_register_property_group(uint64(class_name), uint64(group), uint64(prefix))
}

//go:wasmimport gd gd_class_register_property_subgroup
func wire_class_register_property_subgroup(class_name uint64, subgroup uint64, prefix uint64)

func gd_class_register_property_subgroup(class_name word, subgroup word, prefix word) {
	wire_class_register_property_subgroup(uint64(class_name), uint64(subgroup), uint64(prefix))
}

//go:wasmimport gd gd_class_register_signal
func wire_class_register_signal(class_name uint64, signal uint64, arguments uint64)

func gd_class_register_signal(class_name word, signal word, arguments word) {
	wire_class_register_signal(uint64(class_name), uint64(signal), uint64(arguments))
}

//go:wasmimport gd gd_object_set_instance
func wire_object_set_instance(object uint64, class_name uint64, instance uint64)

func gd_object_set_instance(object word, class_name word, instance word) {
	wire_object_set_instance(uint64(object), uint64(class_name), uint64(instance))
}

//go:wasmimport gd gd_object_set_instance_id
func wire_object_set_instance_id(object uint64, class_name uint64, instance uint64)

func gd_object_set_instance_id(object word, class_name word, instance word) {
	wire_object_set_instance_id(uint64(object), uint64(class_name), uint64(instance))
}

//go:wasmimport gd gd_object_associate
func wire_object_associate(object uint64, association uint64)

func gd_object_associate(object word, association word) {
	wire_object_associate(uint64(object), uint64(association))
}

//go:wasmimport gd gd_object_association
func wire_object_association(object uint64, create uint32) uint64

func gd_object_association(object word, create bool) word {
	return word(wire_object_association(uint64(object), wireBool(create)))
}

//go:wasmimport gd gd_object_dissociate
func wire_object_dissociate(object uint64)

func gd_object_dissociate(object word) { wire_object_dissociate(uint64(object)) }

//go:wasmimport gd gd_script_instance_new
func wire_script_instance_new(instance uint64) uint64

func gd_script_instance_new(instance word) word {
	return word(wire_script_instance_new(uint64(instance)))
}

//go:wasmimport gd gd_script_placeholder_new
func wire_script_placeholder_new(language uint64, script uint64, owner uint64) uint64

func gd_script_placeholder_new(language word, script word, owner word) word {
	return word(wire_script_placeholder_new(uint64(language), uint64(script), uint64(owner)))
}

//go:wasmimport gd gd_script_placeholder_update
func wire_script_placeholder_update(placeholder uint64, properties uint64, values uint64)

func gd_script_placeholder_update(placeholder word, properties word, values word) {
	wire_script_placeholder_update(uint64(placeholder), uint64(properties), uint64(values))
}

//go:wasmimport gd gd_object_set_script_instance
func wire_object_set_script_instance(object uint64, instance uint64)

func gd_object_set_script_instance(object word, instance word) {
	wire_object_set_script_instance(uint64(object), uint64(instance))
}

//go:wasmimport gd gd_object_get_script_instance
func wire_object_get_script_instance(object uint64, language uint64) uint64

func gd_object_get_script_instance(object word, language word) word {
	return word(wire_object_get_script_instance(uint64(object), uint64(language)))
}

//go:wasmimport gd gd_object_has_script_method
func wire_object_has_script_method(object uint64, method uint64) uint32

func gd_object_has_script_method(object word, method word) bool {
	return wire_object_has_script_method(uint64(object), uint64(method)) != 0
}

//go:wasmimport gd gd_object_call_script_method
func wire_object_call_script_method(object uint64, method uint64, args unsafe.Pointer, args_len int64, result unsafe.Pointer, err unsafe.Pointer)

func gd_object_call_script_method(object word, method word, args []Variant, result *Variant, err *Error) {
	wire_object_call_script_method(uint64(object), uint64(method), unsafe.Pointer(unsafe.SliceData(args)), int64(len(args)), unsafe.Pointer(result), unsafe.Pointer(err))
}

//go:wasmimport gd gd_script_property_add
func wire_script_property_add(add uint64, userdata uint64, name uint64, value unsafe.Pointer)

func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	wire_script_property_add(uint64(add), uint64(userdata), uint64(name), unsafe.Pointer(&value))
}

//go:wasmimport gd gd_editor_add_documentation
func wire_editor_add_documentation(xml unsafe.Pointer, xml_len int64)

func gd_editor_add_documentation(xml string) {
	wire_editor_add_documentation(unsafe.Pointer(unsafe.StringData(xml)), int64(len(xml)))
}

//go:wasmimport gd gd_editor_add_plugin
func wire_editor_add_plugin(class_name uint64)

func gd_editor_add_plugin(class_name word) { wire_editor_add_plugin(uint64(class_name)) }

//go:wasmimport gd gd_editor_remove_plugin
func wire_editor_remove_plugin(class_name uint64)

func gd_editor_remove_plugin(class_name word) { wire_editor_remove_plugin(uint64(class_name)) }

//go:wasmimport gd gd_file_access_write
func wire_file_access_write(file uint64, buf unsafe.Pointer, buf_len int64)

func gd_file_access_write(file word, buf []byte) {
	wire_file_access_write(uint64(file), unsafe.Pointer(unsafe.SliceData(buf)), int64(len(buf)))
}

//go:wasmimport gd gd_file_access_read
func wire_file_access_read(file uint64, buf unsafe.Pointer, buf_len int64) int64

func gd_file_access_read(file word, buf []byte) int64 {
	return wire_file_access_read(uint64(file), unsafe.Pointer(unsafe.SliceData(buf)), int64(len(buf)))
}

//go:wasmimport gd gd_image_data
func wire_image_data(image uint64) uint64

func gd_image_data(image word) Pointer { return Pointer(wire_image_data(uint64(image))) }

//go:wasmimport gd gd_image_byte
func wire_image_byte(image uint64, offset int64) uint32

func gd_image_byte(image word, offset int64) byte {
	return byte(wire_image_byte(uint64(image), int64(offset)))
}

//go:wasmimport gd gd_image_edit
func wire_image_edit(image uint64) uint64

func gd_image_edit(image word) MutablePointer { return MutablePointer(wire_image_edit(uint64(image))) }

//go:wasmimport gd gd_xml_parser_load
func wire_xml_parser_load(parser uint64, buf unsafe.Pointer, size int64) int64

func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64 {
	return wire_xml_parser_load(uint64(parser), buf, int64(size))
}

//go:wasmimport gd gd_worker_thread_pool_add_task
func wire_worker_thread_pool_add_task(pool uint64, task uint64, high_priority uint32, description uint64)

func gd_worker_thread_pool_add_task(pool word, task word, high_priority bool, description word) {
	wire_worker_thread_pool_add_task(uint64(pool), uint64(task), wireBool(high_priority), uint64(description))
}

//go:wasmimport gd gd_worker_thread_pool_add_group_task
func wire_worker_thread_pool_add_group_task(pool uint64, task uint64, elements int32, tasks int32, high_priority uint32, description uint64)

func gd_worker_thread_pool_add_group_task(pool word, task word, elements int32, tasks int32, high_priority bool, description word) {
	wire_worker_thread_pool_add_group_task(uint64(pool), uint64(task), int32(elements), int32(tasks), wireBool(high_priority), uint64(description))
}
