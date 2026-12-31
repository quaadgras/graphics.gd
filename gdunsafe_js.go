//go:build js

package gdunsafe

// On the web the engine is a WebAssembly module of its own, built with
// graphics.gd's gd.c (see the web template's gdunsafe_web.cpp), and every
// function of gd.h is one of its exports, which engine.js gives this
// program to import by the same name. The two modules do not share memory:
// an address the engine is given has to be in its memory, so whatever this
// program passes by address is first copied into a scratch area of the
// engine's memory (see stage), and what the engine writes there is copied
// back. Handles and addresses in the engine are 32 bits, as are its bools;
// what gd.h passes by value in more than one word is passed as its words,
// as the C ABI has it.

import (
	"unsafe"

	"graphics.gd/internal/ring"
)

func missing(name string) { panic("gdunsafe: " + name + " is not available on the web") }

// Init sets what the engine calls (there is one for the program). Here the
// engine was set up before the program started, so there is nothing more
// to do: the engine's pointers are not needed, and may be nil.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return true
}

func webBool(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// Copies between this program's memory and the engine's (engine.js). They are
// done with the address when they return.

//go:wasmimport gd bulk_copy
//go:noescape
func web_copy_in(dst uint32, src unsafe.Pointer, size uint32)

//go:wasmimport gd bulk_copy_from
//go:noescape
func web_copy_out(dst unsafe.Pointer, src uint32, size uint32)

//go:wasmimport gd gd_memory_load_u8
func web_memory_load_u8(addr uint32) uint32

//go:wasmimport gd gd_memory_load_u32
func web_memory_load_u32(addr uint32) uint32

//go:wasmimport gd gd_memory_load_u64
func web_memory_load_u64(addr uint32) uint64

//go:wasmimport gd gd_memory_store_u8
func web_memory_store_u8(addr uint32, value uint32)

//go:wasmimport gd gd_memory_store_u32
func web_memory_store_u32(addr uint32, value uint32)

//go:wasmimport gd gd_memory_store_u64
func web_memory_store_u64(addr uint32, value uint64)

// A few bytes are copied a word at a time by the engine's own loads and
// stores, which this program calls directly: a copy through engine.js costs
// more than several of those. Anything larger is copied through engine.js.
const smallCopy = 64

// copyIn copies size bytes from src to dst, in the engine's memory.
func copyIn(dst uint32, src unsafe.Pointer, size uintptr) {
	if size > smallCopy {
		web_copy_in(dst, src, uint32(size))
		return
	}
	done := uintptr(0)
	for ; size-done >= 8; done += 8 {
		web_memory_store_u64(dst+uint32(done), *(*uint64)(unsafe.Add(src, done)))
	}
	if size-done >= 4 {
		web_memory_store_u32(dst+uint32(done), *(*uint32)(unsafe.Add(src, done)))
		done += 4
	}
	for ; done < size; done++ {
		web_memory_store_u8(dst+uint32(done), uint32(*(*uint8)(unsafe.Add(src, done))))
	}
}

// copyOut copies size bytes from src, in the engine's memory, to dst.
func copyOut(dst unsafe.Pointer, src uint32, size uintptr) {
	if size > smallCopy {
		web_copy_out(dst, src, uint32(size))
		return
	}
	done := uintptr(0)
	for ; size-done >= 8; done += 8 {
		*(*uint64)(unsafe.Add(dst, done)) = web_memory_load_u64(src + uint32(done))
	}
	if size-done >= 4 {
		*(*uint32)(unsafe.Add(dst, done)) = web_memory_load_u32(src + uint32(done))
		done += 4
	}
	for ; done < size; done++ {
		*(*uint8)(unsafe.Add(dst, done)) = uint8(web_memory_load_u8(src + uint32(done)))
	}
}

// read copies size bytes from the engine's memory to dst.
func (ptr Pointer) read(dst unsafe.Pointer, size uintptr) { copyOut(dst, uint32(ptr), size) }

// write copies size bytes from src to the engine's memory.
func (ptr MutablePointer) write(src unsafe.Pointer, size uintptr) { copyIn(uint32(ptr), src, size) }

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() (v T) {
	Pointer(ptr).read(unsafe.Pointer(&v), unsafe.Sizeof(v))
	return v
}

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) {
	MutablePointer(ptr).write(unsafe.Pointer(&v), unsafe.Sizeof(v))
}

// The scratch area: a stack in the engine's memory that each call stages
// what it passes on, and gives back when it returns. The engine can call
// back into this program before a call returns, and what the callback
// stages goes on top. What does not fit is allocated on its own, and freed
// as the stack falls below it.
var scratch struct {
	base, top, end uint32
	large          []struct{ at, mark uint32 }
}

const scratchSize = 1 << 20

// mark returns where the stack is, for release.
func mark() uint32 {
	if scratch.base == 0 {
		scratch.base = web_memory_alloc(scratchSize, 0)
		scratch.top, scratch.end = scratch.base, scratch.base+scratchSize
	}
	return scratch.top
}

// release gives back what was staged since mark returned m.
func release(m uint32) {
	scratch.top = m
	for len(scratch.large) > 0 && scratch.large[len(scratch.large)-1].mark >= m {
		web_memory_free(scratch.large[len(scratch.large)-1].at, 0)
		scratch.large = scratch.large[:len(scratch.large)-1]
	}
}

// stage reserves size bytes of the engine's memory, 16-byte aligned.
func stage(size uintptr) uint32 {
	at := (scratch.top + 15) &^ 15
	if uintptr(at)+size > uintptr(scratch.end) {
		at = web_memory_alloc(int64(size), 0)
		scratch.large = append(scratch.large, struct{ at, mark uint32 }{at, scratch.top})
		return at
	}
	scratch.top = at + uint32(size)
	return at
}

// in stages a copy of the size bytes at src, 0 for none.
func in(src unsafe.Pointer, size uintptr) uint32 {
	if src == nil {
		return 0
	}
	at := stage(size)
	copyIn(at, src, size)
	return at
}

// out stages room for size bytes that the engine writes, 0 when there is
// nowhere for them to go. The room starts as a copy of dst, as it is where
// the engine writes in place: what the engine leaves alone (the padding of
// a variant, say) is then as it was.
func out(dst unsafe.Pointer, size uintptr) uint32 {
	return in(dst, size)
}

// back copies size bytes that the engine wrote at src to dst.
func back(dst unsafe.Pointer, src uint32, size uintptr) {
	if dst != nil && src != 0 {
		copyOut(dst, src, size)
	}
}

func inString(s string) (uint32, int64) {
	if len(s) == 0 {
		return 0, 0
	}
	return in(unsafe.Pointer(unsafe.StringData(s)), uintptr(len(s))), int64(len(s))
}

func inVariants(args []Variant) (uint32, int64) {
	if len(args) == 0 {
		return 0, 0
	}
	return in(unsafe.Pointer(unsafe.SliceData(args)), uintptr(len(args))*unsafe.Sizeof(Variant{})), int64(len(args))
}

// sizeAfter returns the size of the packed arguments of shape after its
// first skip codes (the result, and self when there is one).
func sizeAfter(shape Shape, skip int) uintptr {
	return uintptr((shape >> (4 * (skip - 1))).SizeArguments())
}

// valueSize returns the size of a value of a variant type.
func valueSize(vtype uint32) uintptr {
	if int(vtype) >= len(shapes) {
		return 0
	}
	return uintptr(shapes[vtype].Size())
}

const (
	sizeVariant = unsafe.Sizeof(Variant{})
	sizeError   = unsafe.Sizeof(Error{})
	sizeWord    = unsafe.Sizeof(word(0))
)

// The calls of methods that return nothing are held back in a ring (see
// graphics.gd/internal/ring) and made together, in the order they were made
// in: before the next call with a result, and when a callback returns to
// the engine (see gdunsafe_js_callbacks.go).

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: see the
// one that cgo builds have.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	// Copied before anything can move it. As a variable of its own, or the
	// compiler has args escape with it, and each call allocate them.
	packed := noescape(args)
	if unsafe.Sizeof(result) == 0 {
		gd_method_send(method.raw, obj.raw, shape, packed)
		return result
	}
	gd_method_call(method.raw, obj.raw, shape, packed, unsafe.Pointer(&result))
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use, which a goroutine of the program's
// own calls on its own thread, at once, instead of having the main thread
// make the call. On the main thread it is [Object.CallShaped].
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	return obj.CallShaped[T](method, shape, args) // there is one thread
}

// Engine.

//go:wasmimport gd gd_version_major
func web_version_major() uint32

func gd_version_major() uint32 { return web_version_major() }

//go:wasmimport gd gd_version_minor
func web_version_minor() uint32

func gd_version_minor() uint32 { return web_version_minor() }

//go:wasmimport gd gd_version_patch
func web_version_patch() uint32

func gd_version_patch() uint32 { return web_version_patch() }

//go:wasmimport gd gd_version_hex
func web_version_hex() uint32

func gd_version_hex() uint32 { return web_version_hex() }

//go:wasmimport gd gd_version_timestamp
func web_version_timestamp() uint64

func gd_version_timestamp() uint64 { return web_version_timestamp() }

//go:wasmimport gd gd_version_string
func web_version_string() uint32

func gd_version_string() word { return web_version_string() }

//go:wasmimport gd gd_version_status
func web_version_status() uint32

func gd_version_status() word { return web_version_status() }

//go:wasmimport gd gd_version_build
func web_version_build() uint32

func gd_version_build() word { return web_version_build() }

//go:wasmimport gd gd_version_hash
func web_version_hash() uint32

func gd_version_hash() word { return web_version_hash() }

//go:wasmimport gd gd_library_location
func web_library_location() uint32

func gd_library_location() word { return web_library_location() }

//go:wasmimport gd gd_thread_is_main
func web_thread_is_main() uint32

func gd_thread_is_main() bool { return web_thread_is_main() != 0 }

//go:wasmimport gd gd_log
func web_log(level uint32, text uint32, text_len int64, code uint32, code_len int64, fn uint32, fn_len int64, file uint32, file_len int64, line int32, notify_editor uint32)

func gd_log(level uint32, text string, code string, fn string, file string, line int32, notify_editor bool) {
	m := mark()
	t, tl := inString(text)
	c, cl := inString(code)
	f, fl := inString(fn)
	p, pl := inString(file)
	web_log(level, t, tl, c, cl, f, fl, p, pl, line, webBool(notify_editor))
	release(m)
}

// Engine memory.

//go:wasmimport gd gd_memory_alloc
func web_memory_alloc(size int64, padded uint32) uint32

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	return MutablePointer(web_memory_alloc(size, webBool(padded)))
}

//go:wasmimport gd gd_memory_resize
func web_memory_resize(addr uint32, size int64, padded uint32) uint32

func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	return MutablePointer(web_memory_resize(uint32(ptr), size, webBool(padded)))
}

//go:wasmimport gd gd_memory_free
func web_memory_free(addr uint32, padded uint32)

func gd_memory_free(ptr MutablePointer, padded bool) { web_memory_free(uint32(ptr), webBool(padded)) }

//go:wasmimport gd gd_memory_clear
func web_memory_clear(addr uint32, size int64)

func gd_memory_clear(ptr MutablePointer, size int64) { web_memory_clear(uint32(ptr), size) }

//go:wasmimport gd gd_memory_sizeof
func web_memory_sizeof(native_struct uint32) int64

func gd_memory_sizeof(native_struct word) int64 { return web_memory_sizeof(native_struct) }

// Strings.

//go:wasmimport gd gd_string_decode
func web_string_decode(encoding uint32, text uint32, size int64) uint32

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) word {
	m := mark()
	s := web_string_decode(encoding, in(text, uintptr(size)), int64(size))
	release(m)
	return s
}

//go:wasmimport gd gd_string_encode
func web_string_encode(encoding uint32, s uint32, buf uint32, size int64) int64

func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) int64 {
	m := mark()
	at := out(buf, uintptr(size))
	n := web_string_encode(encoding, s, at, int64(size))
	if written := min(n, int64(size)); written > 0 {
		back(buf, at, uintptr(written))
	}
	release(m)
	return n
}

//go:wasmimport gd gd_string_intern
func web_string_intern(encoding uint32, text uint32, size int64) uint32

func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) word {
	m := mark()
	s := web_string_intern(encoding, in(text, uintptr(size)), int64(size))
	release(m)
	return s
}

//go:wasmimport gd gd_string_at
func web_string_at(s uint32, index int64) int32

func gd_string_at(s word, index int64) int32 { return web_string_at(s, index) }

//go:wasmimport gd gd_string_data
func web_string_data(s uint32) uint32

func gd_string_data(s word) Pointer { return Pointer(web_string_data(s)) }

//go:wasmimport gd gd_string_edit
func web_string_edit(s uint32, index int64) uint32

func gd_string_edit(s *word, index int64) MutablePointer {
	m := mark()
	at := in(unsafe.Pointer(s), sizeWord)
	ptr := web_string_edit(at, index)
	back(unsafe.Pointer(s), at, sizeWord)
	release(m)
	return MutablePointer(ptr)
}

//go:wasmimport gd gd_string_resize
func web_string_resize(s uint32, size int64) uint32

func gd_string_resize(s word, size int64) word { return web_string_resize(s, size) }

//go:wasmimport gd gd_string_append
func web_string_append(s uint32, other uint32) uint32

func gd_string_append(s word, other word) word { return web_string_append(s, other) }

//go:wasmimport gd gd_string_append_rune
func web_string_append_rune(s uint32, r int32) uint32

func gd_string_append_rune(s word, r rune) word { return web_string_append_rune(s, int32(r)) }

// Variants.

//go:wasmimport gd gd_variant_nil
func web_variant_nil(result uint32)

func gd_variant_nil(result *Variant) {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	web_variant_nil(r)
	back(unsafe.Pointer(result), r, sizeVariant)
	release(m)
}

//go:wasmimport gd gd_variant_type
func web_variant_type(v0, v1, v2 uint64) uint32

func gd_variant_type(v Variant) uint32 { return web_variant_type(v.raw[0], v.raw[1], v.raw[2]) }

//go:wasmimport gd gd_variant_copy
func web_variant_copy(v0, v1, v2 uint64, deep uint32, result uint32)

func gd_variant_copy(v Variant, deep bool, result *Variant) {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	web_variant_copy(v.raw[0], v.raw[1], v.raw[2], webBool(deep), r)
	back(unsafe.Pointer(result), r, sizeVariant)
	release(m)
}

//go:wasmimport gd gd_variant_free
func web_variant_free(v0, v1, v2 uint64)

func gd_variant_free(v Variant) { web_variant_free(v.raw[0], v.raw[1], v.raw[2]) }

//go:wasmimport gd gd_variant_from
func web_variant_from(vtype uint32, value uint32, result uint32)

func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	web_variant_from(vtype, in(value, valueSize(vtype)), r)
	back(unsafe.Pointer(result), r, sizeVariant)
	release(m)
}

//go:wasmimport gd gd_variant_into
func web_variant_into(vtype uint32, v0, v1, v2 uint64, result uint32)

func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	m := mark()
	size := valueSize(vtype)
	r := out(result, size)
	web_variant_into(vtype, v.raw[0], v.raw[1], v.raw[2], r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_variant_data
func web_variant_data(vtype uint32, v0, v1, v2 uint64) uint32

func gd_variant_data(vtype uint32, v Variant) Pointer {
	return Pointer(web_variant_data(vtype, v.raw[0], v.raw[1], v.raw[2]))
}

//go:wasmimport gd gd_variant_object_id
func web_variant_object_id(v0, v1, v2 uint64) uint64

func gd_variant_object_id(v Variant) uint64 { return web_variant_object_id(v.raw[0], v.raw[1], v.raw[2]) }

//go:wasmimport gd gd_variant_bool
func web_variant_bool(v0, v1, v2 uint64) uint32

func gd_variant_bool(v Variant) bool { return web_variant_bool(v.raw[0], v.raw[1], v.raw[2]) != 0 }

//go:wasmimport gd gd_variant_text
func web_variant_text(v0, v1, v2 uint64) uint32

func gd_variant_text(v Variant) word { return web_variant_text(v.raw[0], v.raw[1], v.raw[2]) }

//go:wasmimport gd gd_variant_hash
func web_variant_hash(v0, v1, v2 uint64, recursion_count int64) int64

func gd_variant_hash(v Variant, recursion_count int64) int64 {
	return web_variant_hash(v.raw[0], v.raw[1], v.raw[2], recursion_count)
}

//go:wasmimport gd gd_variant_call
func web_variant_call(v0, v1, v2 uint64, method uint32, arg_count int64, args uint32, result uint32, err uint32)

func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	if ring.Main.Pending() {
		ring.Main.Flush() // what is called can see what the buffered calls do
	}
	m := mark()
	a, n := inVariants(args)
	r := out(unsafe.Pointer(result), sizeVariant)
	e := out(unsafe.Pointer(err), sizeError)
	web_variant_call(v.raw[0], v.raw[1], v.raw[2], method, n, a, r, e)
	back(unsafe.Pointer(result), r, sizeVariant)
	back(unsafe.Pointer(err), e, sizeError)
	release(m)
}

//go:wasmimport gd gd_variant_evaluate
func web_variant_evaluate(op uint32, a0, a1, a2 uint64, b0, b1, b2 uint64, result uint32) uint32

func gd_variant_evaluate(op uint32, a Variant, b Variant, result *Variant) bool {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	ok := web_variant_evaluate(op, a.raw[0], a.raw[1], a.raw[2], b.raw[0], b.raw[1], b.raw[2], r) != 0
	back(unsafe.Pointer(result), r, sizeVariant)
	release(m)
	return ok
}

//go:wasmimport gd gd_variant_has_method
func web_variant_has_method(v0, v1, v2 uint64, method uint32) uint32

func gd_variant_has_method(v Variant, method word) bool {
	return web_variant_has_method(v.raw[0], v.raw[1], v.raw[2], method) != 0
}

//go:wasmimport gd gd_variant_hash_compare
func web_variant_hash_compare(a0, a1, a2 uint64, b0, b1, b2 uint64) uint32

func gd_variant_hash_compare(a Variant, b Variant) bool {
	return web_variant_hash_compare(a.raw[0], a.raw[1], a.raw[2], b.raw[0], b.raw[1], b.raw[2]) != 0
}

// variantResult makes a call that writes a variant result and reports
// whether it could.
func variantResult(result *Variant, call func(r uint32) uint32) bool {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	ok := call(r) != 0
	back(unsafe.Pointer(result), r, sizeVariant)
	release(m)
	return ok
}

// variantInPlace makes a call that changes the variant at v.
func variantInPlace(v *Variant, call func(at uint32) uint32) bool {
	m := mark()
	at := in(unsafe.Pointer(v), sizeVariant)
	ok := call(at) != 0
	back(unsafe.Pointer(v), at, sizeVariant)
	release(m)
	return ok
}

//go:wasmimport gd gd_variant_get
func web_variant_get(v0, v1, v2 uint64, k0, k1, k2 uint64, result uint32) uint32

func gd_variant_get(v Variant, key Variant, result *Variant) bool {
	return variantResult(result, func(r uint32) uint32 { return web_variant_get(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], r) })
}

//go:wasmimport gd gd_variant_set
func web_variant_set(v uint32, k0, k1, k2 uint64, x0, x1, x2 uint64) uint32

func gd_variant_set(v *Variant, key Variant, value Variant) bool {
	return variantInPlace(v, func(at uint32) uint32 {
		return web_variant_set(at, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
	})
}

//go:wasmimport gd gd_variant_get_named
func web_variant_get_named(v0, v1, v2 uint64, name uint32, result uint32) uint32

func gd_variant_get_named(v Variant, name word, result *Variant) bool {
	return variantResult(result, func(r uint32) uint32 { return web_variant_get_named(v.raw[0], v.raw[1], v.raw[2], name, r) })
}

//go:wasmimport gd gd_variant_set_named
func web_variant_set_named(v uint32, name uint32, x0, x1, x2 uint64) uint32

func gd_variant_set_named(v *Variant, name word, value Variant) bool {
	return variantInPlace(v, func(at uint32) uint32 { return web_variant_set_named(at, name, value.raw[0], value.raw[1], value.raw[2]) })
}

//go:wasmimport gd gd_variant_get_keyed
func web_variant_get_keyed(v0, v1, v2 uint64, k0, k1, k2 uint64, result uint32) uint32

func gd_variant_get_keyed(v Variant, key Variant, result *Variant) bool {
	return variantResult(result, func(r uint32) uint32 {
		return web_variant_get_keyed(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], r)
	})
}

//go:wasmimport gd gd_variant_set_keyed
func web_variant_set_keyed(v uint32, k0, k1, k2 uint64, x0, x1, x2 uint64) uint32

func gd_variant_set_keyed(v *Variant, key Variant, value Variant) bool {
	return variantInPlace(v, func(at uint32) uint32 {
		return web_variant_set_keyed(at, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
	})
}

//go:wasmimport gd gd_variant_has_key
func web_variant_has_key(v0, v1, v2 uint64, k0, k1, k2 uint64, valid uint32) uint32

func gd_variant_has_key(v Variant, key Variant, valid *bool) bool {
	m := mark()
	at := out(unsafe.Pointer(valid), 1)
	ok := web_variant_has_key(v.raw[0], v.raw[1], v.raw[2], key.raw[0], key.raw[1], key.raw[2], at) != 0
	back(unsafe.Pointer(valid), at, 1)
	release(m)
	return ok
}

//go:wasmimport gd gd_variant_get_indexed
func web_variant_get_indexed(v0, v1, v2 uint64, index int64, result uint32, out_of_bounds uint32) uint32

func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	m := mark()
	r := out(unsafe.Pointer(result), sizeVariant)
	o := out(unsafe.Pointer(out_of_bounds), 1)
	ok := web_variant_get_indexed(v.raw[0], v.raw[1], v.raw[2], index, r, o) != 0
	back(unsafe.Pointer(result), r, sizeVariant)
	back(unsafe.Pointer(out_of_bounds), o, 1)
	release(m)
	return ok
}

//go:wasmimport gd gd_variant_set_indexed
func web_variant_set_indexed(v uint32, index int64, x0, x1, x2 uint64, out_of_bounds uint32) uint32

func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	m := mark()
	at := in(unsafe.Pointer(v), sizeVariant)
	o := out(unsafe.Pointer(out_of_bounds), 1)
	ok := web_variant_set_indexed(at, index, value.raw[0], value.raw[1], value.raw[2], o) != 0
	back(unsafe.Pointer(v), at, sizeVariant)
	back(unsafe.Pointer(out_of_bounds), o, 1)
	release(m)
	return ok
}

//go:wasmimport gd gd_variant_iter_init
func web_variant_iter_init(v0, v1, v2 uint64, iter uint32) uint32

func gd_variant_iter_init(v Variant, iter *Variant) bool {
	return variantInPlace(iter, func(at uint32) uint32 { return web_variant_iter_init(v.raw[0], v.raw[1], v.raw[2], at) })
}

//go:wasmimport gd gd_variant_iter_next
func web_variant_iter_next(v0, v1, v2 uint64, iter uint32) uint32

func gd_variant_iter_next(v Variant, iter *Variant) bool {
	return variantInPlace(iter, func(at uint32) uint32 { return web_variant_iter_next(v.raw[0], v.raw[1], v.raw[2], at) })
}

//go:wasmimport gd gd_variant_iter_get
func web_variant_iter_get(v0, v1, v2 uint64, i0, i1, i2 uint64, result uint32) uint32

func gd_variant_iter_get(v Variant, iter Variant, result *Variant) bool {
	return variantResult(result, func(r uint32) uint32 {
		return web_variant_iter_get(v.raw[0], v.raw[1], v.raw[2], iter.raw[0], iter.raw[1], iter.raw[2], r)
	})
}

// Variant types.

//go:wasmimport gd gd_type_name
func web_type_name(vtype uint32) uint32

func gd_type_name(vtype uint32) word { return web_type_name(vtype) }

//go:wasmimport gd gd_type_find
func web_type_find(name uint32) uint32

func gd_type_find(name word) uint32 { return web_type_find(name) }

//go:wasmimport gd gd_type_convertible
func web_type_convertible(from, to uint32, strict uint32) uint32

func gd_type_convertible(from uint32, to uint32, strict bool) bool {
	return web_type_convertible(from, to, webBool(strict)) != 0
}

//go:wasmimport gd gd_type_has_member
func web_type_has_member(vtype uint32, member uint32) uint32

func gd_type_has_member(vtype uint32, member word) bool {
	return web_type_has_member(vtype, member) != 0
}

//go:wasmimport gd gd_type_constant
func web_type_constant(vtype uint32, constant uint32, result uint32)

func gd_type_constant(vtype uint32, constant word, result *Variant) {
	variantResult(result, func(r uint32) uint32 { web_type_constant(vtype, constant, r); return 1 })
}

// variantsCall makes a call that takes variant arguments and writes a
// variant result and an error.
func variantsCall(args []Variant, result *Variant, err *Error, call func(n int64, a, r, e uint32)) {
	if ring.Main.Pending() {
		ring.Main.Flush() // what is called can see what the buffered calls do
	}
	m := mark()
	a, n := inVariants(args)
	r := out(unsafe.Pointer(result), sizeVariant)
	e := out(unsafe.Pointer(err), sizeError)
	call(n, a, r, e)
	back(unsafe.Pointer(result), r, sizeVariant)
	back(unsafe.Pointer(err), e, sizeError)
	release(m)
}

//go:wasmimport gd gd_type_construct
func web_type_construct(vtype uint32, arg_count int64, args uint32, result uint32, err uint32)

func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	variantsCall(args, result, err, func(n int64, a, r, e uint32) { web_type_construct(vtype, n, a, r, e) })
}

//go:wasmimport gd gd_type_call
func web_type_call(vtype uint32, method uint32, arg_count int64, args uint32, result uint32, err uint32)

func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	variantsCall(args, result, err, func(n int64, a, r, e uint32) { web_type_call(vtype, method, n, a, r, e) })
}

// Builtin functions.

//go:wasmimport gd gd_builtin_constructor_find
func web_builtin_constructor_find(vtype uint32, n int64) uint32

func gd_builtin_constructor_find(vtype uint32, n int64) word {
	return web_builtin_constructor_find(vtype, n)
}

//go:wasmimport gd gd_builtin_method_find
func web_builtin_method_find(vtype uint32, method uint32, hash int64) uint32

func gd_builtin_method_find(vtype uint32, method word, hash int64) word {
	return web_builtin_method_find(vtype, method, hash)
}

//go:wasmimport gd gd_builtin_operator_find
func web_builtin_operator_find(op uint32, a uint32, b uint32) uint32

func gd_builtin_operator_find(op uint32, a uint32, b uint32) word {
	return web_builtin_operator_find(op, a, b)
}

//go:wasmimport gd gd_builtin_getter_find
func web_builtin_getter_find(vtype uint32, member uint32) uint32

func gd_builtin_getter_find(vtype uint32, member word) word {
	return web_builtin_getter_find(vtype, member)
}

//go:wasmimport gd gd_builtin_setter_find
func web_builtin_setter_find(vtype uint32, member uint32) uint32

func gd_builtin_setter_find(vtype uint32, member word) word {
	return web_builtin_setter_find(vtype, member)
}

//go:wasmimport gd gd_utility_find
func web_utility_find(name uint32, hash int64) uint32

func gd_utility_find(name word, hash int64) word { return web_utility_find(name, hash) }

//go:wasmimport gd gd_builtin_construct
func web_builtin_construct(fn uint32, shape uint64, args uint32, result uint32)

func gd_builtin_construct(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	m := mark()
	a := in(args, sizeAfter(shape, 1))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_construct(fn, uint64(shape), a, r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_call
func web_builtin_call(fn uint32, self uint32, shape uint64, args uint32, result uint32)

func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	m := mark()
	selfSize := uintptr((shape >> 4).Size())
	s := in(self, selfSize)
	a := in(args, sizeAfter(shape, 2))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_call(fn, s, uint64(shape), a, r)
	back(self, s, selfSize)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_operate
func web_builtin_operate(fn uint32, shape uint64, args uint32, result uint32)

func gd_builtin_operate(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	m := mark()
	a := in(args, sizeAfter(shape, 1))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_operate(fn, uint64(shape), a, r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_get
func web_builtin_get(fn uint32, self uint32, shape uint64, result uint32)

func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	m := mark()
	s := in(self, uintptr((shape >> 4).Size()))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_get(fn, s, uint64(shape), r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_set
func web_builtin_set(fn uint32, self uint32, shape uint64, args uint32)

func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	m := mark()
	selfSize := uintptr((shape >> 4).Size())
	s := in(self, selfSize)
	a := in(args, sizeAfter(shape, 2))
	web_builtin_set(fn, s, uint64(shape), a)
	back(self, s, selfSize)
	release(m)
}

//go:wasmimport gd gd_builtin_get_indexed
func web_builtin_get_indexed(vtype uint32, self uint32, index int64, shape uint64, result uint32)

func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	m := mark()
	s := in(self, uintptr((shape >> 4).Size()))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_get_indexed(vtype, s, index, uint64(shape), r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_set_indexed
func web_builtin_set_indexed(vtype uint32, self uint32, index int64, shape uint64, args uint32)

func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	m := mark()
	selfSize := uintptr((shape >> 4).Size())
	s := in(self, selfSize)
	a := in(args, sizeAfter(shape, 2))
	web_builtin_set_indexed(vtype, s, index, uint64(shape), a)
	back(self, s, selfSize)
	release(m)
}

//go:wasmimport gd gd_builtin_get_keyed
func web_builtin_get_keyed(vtype uint32, self uint32, shape uint64, args uint32, result uint32)

func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	m := mark()
	s := in(self, uintptr((shape >> 4).Size()))
	a := in(args, sizeAfter(shape, 2))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_builtin_get_keyed(vtype, s, uint64(shape), a, r)
	back(result, r, size)
	release(m)
}

//go:wasmimport gd gd_builtin_set_keyed
func web_builtin_set_keyed(vtype uint32, self uint32, shape uint64, args uint32)

func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	m := mark()
	selfSize := uintptr((shape >> 4).Size())
	s := in(self, selfSize)
	a := in(args, sizeAfter(shape, 2))
	web_builtin_set_keyed(vtype, s, uint64(shape), a)
	back(self, s, selfSize)
	release(m)
}

//go:wasmimport gd gd_builtin_has_key
func web_builtin_has_key(vtype uint32, self uint32, shape uint64, args uint32) uint32

func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	m := mark()
	s := in(self, uintptr((shape >> 4).Size()))
	a := in(args, sizeAfter(shape, 2))
	ok := web_builtin_has_key(vtype, s, uint64(shape), a) != 0
	release(m)
	return ok
}

//go:wasmimport gd gd_builtin_free
func web_builtin_free(vtype uint32, value uint32)

func gd_builtin_free(vtype uint32, value unsafe.Pointer) {
	m := mark()
	web_builtin_free(vtype, in(value, valueSize(vtype)))
	release(m)
}

//go:wasmimport gd gd_utility_call
func web_utility_call(fn uint32, shape uint64, args uint32, result uint32)

func gd_utility_call(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	m := mark()
	a := in(args, sizeAfter(shape, 1))
	size := uintptr(shape.Size())
	r := out(result, size)
	web_utility_call(fn, uint64(shape), a, r)
	back(result, r, size)
	release(m)
}

// Arrays and dictionaries.

//go:wasmimport gd gd_array_get
func web_array_get(array uint32, index int64, result uint32)

func gd_array_get(array word, index int64, result *Variant) {
	variantResult(result, func(r uint32) uint32 { web_array_get(array, index, r); return 1 })
}

//go:wasmimport gd gd_array_set
func web_array_set(array uint32, index int64, v0, v1, v2 uint64)

func gd_array_set(array word, index int64, value Variant) {
	web_array_set(array, index, value.raw[0], value.raw[1], value.raw[2])
}

//go:wasmimport gd gd_array_ref
func web_array_ref(array uint32, from uint32)

func gd_array_ref(array *word, from word) {
	m := mark()
	at := in(unsafe.Pointer(array), sizeWord)
	web_array_ref(at, from)
	back(unsafe.Pointer(array), at, sizeWord)
	release(m)
}

//go:wasmimport gd gd_array_set_typed
func web_array_set_typed(array uint32, vtype uint32, class_name uint32, s0, s1, s2 uint64)

func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	web_array_set_typed(array, vtype, class_name, script.raw[0], script.raw[1], script.raw[2])
}

//go:wasmimport gd gd_dictionary_get
func web_dictionary_get(dictionary uint32, k0, k1, k2 uint64, result uint32) uint32

func gd_dictionary_get(dictionary word, key Variant, result *Variant) bool {
	return variantResult(result, func(r uint32) uint32 { return web_dictionary_get(dictionary, key.raw[0], key.raw[1], key.raw[2], r) })
}

//go:wasmimport gd gd_dictionary_set
func web_dictionary_set(dictionary uint32, k0, k1, k2 uint64, v0, v1, v2 uint64)

func gd_dictionary_set(dictionary word, key Variant, value Variant) {
	web_dictionary_set(dictionary, key.raw[0], key.raw[1], key.raw[2], value.raw[0], value.raw[1], value.raw[2])
}

//go:wasmimport gd gd_dictionary_set_typed
func web_dictionary_set_typed(dictionary uint32, key_type uint32, key_class uint32, k0, k1, k2 uint64, value_type uint32, value_class uint32, v0, v1, v2 uint64)

func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	web_dictionary_set_typed(dictionary, key_type, key_class, key_script.raw[0], key_script.raw[1], key_script.raw[2],
		value_type, value_class, value_script.raw[0], value_script.raw[1], value_script.raw[2])
}

//go:wasmimport gd gd_packed_array_data
func web_packed_array_data(vtype uint32, array0, array1 uint32, index int64) uint32

func gd_packed_array_data(vtype uint32, array packed, index int64) Pointer {
	return Pointer(web_packed_array_data(vtype, uint32(array[0]), uint32(array[0]>>32), index))
}

//go:wasmimport gd gd_packed_array_edit
func web_packed_array_edit(vtype uint32, array uint32, index int64) uint32

func gd_packed_array_edit(vtype uint32, array *packed, index int64) MutablePointer {
	m := mark()
	size := unsafe.Sizeof(packed{})
	at := in(unsafe.Pointer(array), size)
	ptr := web_packed_array_edit(vtype, at, index)
	back(unsafe.Pointer(array), at, size)
	release(m)
	return MutablePointer(ptr)
}

// Classes and objects.

//go:wasmimport gd gd_class_find
func web_class_find(name uint32) uint32

func gd_class_find(name word) word { return web_class_find(name) }

//go:wasmimport gd gd_method_find
func web_method_find(class_name uint32, method uint32, hash int64) uint32

func gd_method_find(class_name word, method word, hash int64) word {
	return web_method_find(class_name, method, hash)
}

//go:wasmimport gd gd_object_new
func web_object_new(class_name uint32) uint32

func gd_object_new(class_name word) word { return web_object_new(class_name) }

//go:wasmimport gd gd_object_free
func web_object_free(object uint32)

func gd_object_free(object word) { web_object_free(object) }

//go:wasmimport gd gd_object_class
func web_object_class(object uint32) uint32

func gd_object_class(object word) word { return web_object_class(object) }

//go:wasmimport gd gd_object_cast
func web_object_cast(object uint32, to uint32) uint32

func gd_object_cast(object word, to word) word { return web_object_cast(object, to) }

//go:wasmimport gd gd_object_id
func web_object_id(object uint32) uint64

func gd_object_id(object word) uint64 { return web_object_id(object) }

//go:wasmimport gd gd_object_from_id
func web_object_from_id(id uint64) uint32

func gd_object_from_id(id uint64) word { return web_object_from_id(id) }

//go:wasmimport gd gd_object_singleton
func web_object_singleton(name uint32) uint32

func gd_object_singleton(name word) word { return web_object_singleton(name) }

//go:wasmimport gd gd_method_call
func web_method_call(method uint32, object uint32, shape uint64, args uint32, result uint32)

//go:wasmimport gd gdu_method_call_words
func web_method_call_words(method uint32, object uint32, shape uint64, a0, a1, a2, a3, a4, a5, a6, a7 uint64) uint64

//go:wasmimport gd gdu_method_call_words_into
func web_method_call_words_into(method uint32, object uint32, shape uint64, result uint32, a0, a1, a2, a3, a4, a5, a6, a7 uint64)

// gd_method_call makes a call that has a result, after the buffered calls.
func gd_method_call(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	if ring.Main.Pending() {
		ring.Main.Flush()
	}
	gd_method_call_now(method, object, shape, args, result)
}

// gd_method_call_now makes a call at once, whatever calls are buffered.
//
// Nearly every call's packed arguments fit in eight words, and are passed as
// them (see the web template's gdu_method_call_words), so that only a result
// of more than a word is staged in the engine's memory, and nothing at all
// is for the rest. A variant result starts as a copy of the Go program's,
// as the engine leaves some of it as it finds it.
func gd_method_call_now(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	n, size := sizeAfter(shape, 1), uintptr(shape.Size())
	if n > 64 {
		m := mark()
		a := in(args, n)
		r := out(result, size)
		web_method_call(method, object, uint64(shape), a, r)
		back(result, r, size)
		release(m)
		return
	}
	var w [8]uint64
	if n > 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&w)), n), unsafe.Slice((*byte)(args), n))
	}
	if size <= 8 {
		r := web_method_call_words(method, object, uint64(shape), w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7])
		if result != nil && size > 0 {
			copy(unsafe.Slice((*byte)(result), size), unsafe.Slice((*byte)(unsafe.Pointer(&r)), size))
		}
		return
	}
	m := mark()
	var r uint32
	if shape&0xF == ShapeVariant {
		r = in(result, size)
	} else {
		r = stage(size)
	}
	web_method_call_words_into(method, object, uint64(shape), r, w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7])
	back(result, r, size)
	release(m)
}

// gd_method_send makes a call that has no result, which is buffered in the
// ring. The call's Go caller is not recorded here (it is natively, for a
// report of a crash in the call), as finding it on WebAssembly walks the
// stack, which costs more than the call.
func gd_method_send(method word, object word, shape Shape, args unsafe.Pointer) {
	ring.Main.Buffer(uintptr(object), uintptr(method), uint64(shape), args, 0)
}

//go:wasmimport gd gd_object_call
func web_object_call(method uint32, object uint32, arg_count int64, args uint32, result uint32, err uint32)

func gd_object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	variantsCall(args, result, err, func(n int64, a, r, e uint32) { web_object_call(method, object, n, a, r, e) })
}

//go:wasmimport gd gd_ref_get
func web_ref_get(ref uint32) uint32

func gd_ref_get(ref Pointer) word { return web_ref_get(uint32(ref)) }

//go:wasmimport gd gd_ref_set
func web_ref_set(ref uint32, object uint32)

func gd_ref_set(ref MutablePointer, object word) { web_ref_set(uint32(ref), object) }

// Callables.

//go:wasmimport gd gd_callable_new
func web_callable_new(id uint32, object_id uint64, result uint32)

func gd_callable_new(id word, object_id uint64, result *Callable) {
	m := mark()
	size := unsafe.Sizeof(Callable{})
	r := out(unsafe.Pointer(result), size)
	web_callable_new(id, object_id, r)
	back(unsafe.Pointer(result), r, size)
	release(m)
}

//go:wasmimport gd gd_callable_get_id
func web_callable_get_id(c0, c1 uint64) uint32

func gd_callable_get_id(callable [2]uint64) word {
	return web_callable_get_id(callable[0], callable[1])
}

// Property and method lists.

//go:wasmimport gd gd_property_list_new
func web_property_list_new(capacity int64) uint32

func gd_property_list_new(capacity int64) word { return web_property_list_new(capacity) }

//go:wasmimport gd gd_property_list_push
func web_property_list_push(list uint32, vtype uint32, name uint32, class_name uint32, hint uint32, hint_string uint32, usage uint32, meta uint32)

func gd_property_list_push(list word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32, meta uint32) {
	web_property_list_push(list, vtype, name, class_name, hint, hint_string, usage, meta)
}

//go:wasmimport gd gd_property_list_free
func web_property_list_free(list uint32)

func gd_property_list_free(list word) { web_property_list_free(list) }

//go:wasmimport gd gd_property_info_type
func web_property_info_type(info uint32) uint32

func gd_property_info_type(info word) uint32 { return web_property_info_type(info) }

//go:wasmimport gd gd_property_info_name
func web_property_info_name(info uint32) uint32

func gd_property_info_name(info word) word { return web_property_info_name(info) }

//go:wasmimport gd gd_property_info_class_name
func web_property_info_class_name(info uint32) uint32

func gd_property_info_class_name(info word) word { return web_property_info_class_name(info) }

//go:wasmimport gd gd_property_info_hint
func web_property_info_hint(info uint32) uint32

func gd_property_info_hint(info word) uint32 { return web_property_info_hint(info) }

//go:wasmimport gd gd_property_info_hint_string
func web_property_info_hint_string(info uint32) uint32

func gd_property_info_hint_string(info word) word { return web_property_info_hint_string(info) }

//go:wasmimport gd gd_property_info_usage
func web_property_info_usage(info uint32) uint32

func gd_property_info_usage(info word) uint32 { return web_property_info_usage(info) }

//go:wasmimport gd gd_property_info_set
func web_property_info_set(info uint32, vtype uint32, name uint32, class_name uint32, hint uint32, hint_string uint32, usage uint32)

func gd_property_info_set(info word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32) {
	web_property_info_set(info, vtype, name, class_name, hint, hint_string, usage)
}

//go:wasmimport gd gd_method_list_new
func web_method_list_new(capacity int64) uint32

func gd_method_list_new(capacity int64) word { return web_method_list_new(capacity) }

//go:wasmimport gd gd_method_list_push
func web_method_list_push(list uint32, name uint32, function uint32, flags uint32, result uint32, arguments uint32, default_count int64, defaults uint32)

func gd_method_list_push(list word, name word, function word, flags uint32, result word, arguments word, default_count int64, defaults Pointer) {
	web_method_list_push(list, name, function, flags, result, arguments, default_count, uint32(defaults))
}

//go:wasmimport gd gd_method_list_free
func web_method_list_free(list uint32)

func gd_method_list_free(list word) { web_method_list_free(list) }

// Extension classes.

//go:wasmimport gd gd_class_register
func web_class_register(name uint32, parent uint32, id uint32, is_virtual, is_abstract, is_exposed, is_runtime uint32, icon_path uint32)

func gd_class_register(name word, parent word, id word, is_virtual bool, is_abstract bool, is_exposed bool, is_runtime bool, icon_path word) {
	web_class_register(name, parent, id, webBool(is_virtual), webBool(is_abstract), webBool(is_exposed), webBool(is_runtime), icon_path)
}

//go:wasmimport gd gd_class_unregister
func web_class_unregister(name uint32)

func gd_class_unregister(name word) { web_class_unregister(name) }

//go:wasmimport gd gd_class_register_methods
func web_class_register_methods(class_name uint32, methods uint32)

func gd_class_register_methods(class_name word, methods word) {
	web_class_register_methods(class_name, methods)
}

//go:wasmimport gd gd_class_register_virtual
func web_class_register_virtual(class_name uint32, method uint32, flags uint32, result uint32, arguments uint32)

func gd_class_register_virtual(class_name word, method word, flags uint32, result word, arguments word) {
	web_class_register_virtual(class_name, method, flags, result, arguments)
}

//go:wasmimport gd gd_class_register_constant
func web_class_register_constant(class_name uint32, enum_name uint32, constant uint32, value int64, bitfield uint32)

func gd_class_register_constant(class_name word, enum_name word, constant word, value int64, bitfield bool) {
	web_class_register_constant(class_name, enum_name, constant, value, webBool(bitfield))
}

//go:wasmimport gd gd_class_register_property
func web_class_register_property(class_name uint32, property uint32, setter uint32, getter uint32)

func gd_class_register_property(class_name word, property word, setter word, getter word) {
	web_class_register_property(class_name, property, setter, getter)
}

//go:wasmimport gd gd_class_register_property_indexed
func web_class_register_property_indexed(class_name uint32, property uint32, setter uint32, getter uint32, index int64)

func gd_class_register_property_indexed(class_name word, property word, setter word, getter word, index int64) {
	web_class_register_property_indexed(class_name, property, setter, getter, index)
}

//go:wasmimport gd gd_class_register_property_group
func web_class_register_property_group(class_name uint32, group uint32, prefix uint32)

func gd_class_register_property_group(class_name word, group word, prefix word) {
	web_class_register_property_group(class_name, group, prefix)
}

//go:wasmimport gd gd_class_register_property_subgroup
func web_class_register_property_subgroup(class_name uint32, subgroup uint32, prefix uint32)

func gd_class_register_property_subgroup(class_name word, subgroup word, prefix word) {
	web_class_register_property_subgroup(class_name, subgroup, prefix)
}

//go:wasmimport gd gd_class_register_signal
func web_class_register_signal(class_name uint32, signal uint32, arguments uint32)

func gd_class_register_signal(class_name word, signal word, arguments word) {
	web_class_register_signal(class_name, signal, arguments)
}

//go:wasmimport gd gd_object_set_instance
func web_object_set_instance(object uint32, class_name uint32, instance uint32)

func gd_object_set_instance(object word, class_name word, instance word) {
	web_object_set_instance(object, class_name, instance)
}

//go:wasmimport gd gdu_object_set_instance_id
func web_object_set_instance_id(object uint32, class_name uint32, instance uint32)

func gd_object_set_instance_id(object word, class_name word, instance word) {
	web_object_set_instance_id(object, class_name, instance)
}

//go:wasmimport gd gd_object_associate
func web_object_associate(object uint32, association uint32)

func gd_object_associate(object word, association word) { web_object_associate(object, association) }

//go:wasmimport gd gd_object_association
func web_object_association(object uint32, create uint32) uint32

func gd_object_association(object word, create bool) word {
	return web_object_association(object, webBool(create))
}

//go:wasmimport gd gd_object_dissociate
func web_object_dissociate(object uint32)

func gd_object_dissociate(object word) { web_object_dissociate(object) }

// Extension scripts.

//go:wasmimport gd gd_script_instance_new
func web_script_instance_new(instance uint32) uint32

func gd_script_instance_new(instance word) word { return web_script_instance_new(instance) }

//go:wasmimport gd gd_script_placeholder_new
func web_script_placeholder_new(language uint32, script uint32, owner uint32) uint32

func gd_script_placeholder_new(language word, script word, owner word) word {
	return web_script_placeholder_new(language, script, owner)
}

//go:wasmimport gd gd_script_placeholder_update
func web_script_placeholder_update(placeholder uint32, properties uint32, values uint32)

func gd_script_placeholder_update(placeholder word, properties word, values word) {
	web_script_placeholder_update(placeholder, properties, values)
}

//go:wasmimport gd gd_object_set_script_instance
func web_object_set_script_instance(object uint32, instance uint32)

func gd_object_set_script_instance(object word, instance word) {
	web_object_set_script_instance(object, instance)
}

//go:wasmimport gd gd_object_get_script_instance
func web_object_get_script_instance(object uint32, language uint32) uint32

func gd_object_get_script_instance(object word, language word) word {
	return web_object_get_script_instance(object, language)
}

//go:wasmimport gd gd_object_has_script_method
func web_object_has_script_method(object uint32, method uint32) uint32

func gd_object_has_script_method(object word, method word) bool {
	return web_object_has_script_method(object, method) != 0
}

//go:wasmimport gd gd_object_call_script_method
func web_object_call_script_method(object uint32, method uint32, arg_count int64, args uint32, result uint32, err uint32)

func gd_object_call_script_method(object word, method word, args []Variant, result *Variant, err *Error) {
	variantsCall(args, result, err, func(n int64, a, r, e uint32) { web_object_call_script_method(object, method, n, a, r, e) })
}

//go:wasmimport gd gd_script_property_add
func web_script_property_add(add uint32, userdata uint32, name uint32, v0, v1, v2 uint64)

func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	web_script_property_add(add, uint32(userdata), name, value.raw[0], value.raw[1], value.raw[2])
}

// Editor.

//go:wasmimport gd gd_editor_add_documentation
func web_editor_add_documentation(xml uint32, size int64)

func gd_editor_add_documentation(xml string) {
	m := mark()
	web_editor_add_documentation(inString(xml))
	release(m)
}

//go:wasmimport gd gd_editor_add_plugin
func web_editor_add_plugin(class_name uint32)

func gd_editor_add_plugin(class_name word) { web_editor_add_plugin(class_name) }

//go:wasmimport gd gd_editor_remove_plugin
func web_editor_remove_plugin(class_name uint32)

func gd_editor_remove_plugin(class_name word) { web_editor_remove_plugin(class_name) }

// Class-specific functions.

//go:wasmimport gd gd_file_access_write
func web_file_access_write(file uint32, buf uint32, size int64)

func gd_file_access_write(file word, buf []byte) {
	m := mark()
	web_file_access_write(file, in(unsafe.Pointer(unsafe.SliceData(buf)), uintptr(len(buf))), int64(len(buf)))
	release(m)
}

//go:wasmimport gd gd_file_access_read
func web_file_access_read(file uint32, buf uint32, size int64) int64

func gd_file_access_read(file word, buf []byte) int64 {
	m := mark()
	at := out(unsafe.Pointer(unsafe.SliceData(buf)), uintptr(len(buf)))
	n := web_file_access_read(file, at, int64(len(buf)))
	if n > 0 {
		back(unsafe.Pointer(unsafe.SliceData(buf)), at, uintptr(n))
	}
	release(m)
	return n
}

//go:wasmimport gd gd_image_data
func web_image_data(image uint32) uint32

func gd_image_data(image word) Pointer { return Pointer(web_image_data(image)) }

//go:wasmimport gd gd_image_edit
func web_image_edit(image uint32) uint32

func gd_image_edit(image word) MutablePointer { return MutablePointer(web_image_edit(image)) }

//go:wasmimport gd gd_image_byte
func web_image_byte(image uint32, offset int64) uint32

func gd_image_byte(image word, offset int64) byte { return byte(web_image_byte(image, offset)) }

// gd_xml_parser_load is not used on the web, where the parser would keep
// reading the bytes after the call (see XMLParser.OpenUnsafe, which copies).
func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64 {
	missing("XMLParser.OpenUnsafe without a copy")
	return 0
}

// The engine's worker threads cannot call into this program.
func gd_worker_thread_pool_add_task(pool word, task word, high_priority bool, description word) {
	missing("WorkerThreadPool.AddNativeTask")
}

func gd_worker_thread_pool_add_group_task(pool word, task word, elements int32, tasks int32, high_priority bool, description word) {
	missing("WorkerThreadPool.AddNativeGroupTask")
}
