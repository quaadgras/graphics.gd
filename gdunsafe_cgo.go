//go:build cgo && !wasm && !cpp

package gdunsafe

// The engine's side of gd.h is compiled into this file, with every function
// static: nothing here is visible to the linker, so this package can be
// linked into a program that also holds another implementation of gd.h.
// For the same reason the callbacks are exported from Go with a go_ prefix.
// Every call into C in this package has to be made from this file.

/*
#cgo CFLAGS: -DGD_CGO
#define GD_CGO_UNIT
#define GD_API static
#define GD_CALLBACK(result, name, params) extern result go_##name params
#define GD_ON(name) go_gd_on_##name
#include "gd.h"

// The two callbacks that take a variant by value reach Go with the variant
// as a struct (see gdunsafe_cgo.h for why).
extern bool go_gd_on_instance_set_v(gd_instance_id instance, gd_string_name property, gd_variant value);
extern bool go_gd_on_script_set_fallback_v(gd_instance_id instance, gd_string_name property, gd_variant value);
static bool gdc_on_instance_set(gd_instance_id instance, gd_string_name property, GD_VARIANT(v)) {
    gd_variant value = GD_TAKE_VARIANT(v);
    return go_gd_on_instance_set_v(instance, property, value);
}
static bool gdc_on_script_set_fallback(gd_instance_id instance, gd_string_name property, GD_VARIANT(v)) {
    gd_variant value = GD_TAKE_VARIANT(v);
    return go_gd_on_script_set_fallback_v(instance, property, value);
}
#define go_gd_on_instance_set gdc_on_instance_set
#define go_gd_on_script_set_fallback gdc_on_script_set_fallback

// What the Go runtime adds around the callbacks made most often (see the
// top of gd.c, and gdunsafe_cgo.h for what these are).
void gdu_ring_drain(void);
static void *gdu_virtual_entry;
static bool gdu_frame_notifications;
#define GD_AFTER_CALLBACK() gdu_ring_drain()
#define GD_SKIP_NOTIFICATION(what) (!gdu_frame_notifications && ((what) == 16 || (what) == 17 || (what) == 25 || (what) == 26))
#define GD_VIRTUAL_CALL(instance, name, function, args, result) do { \
    if (gdu_virtual_entry) ((void (*)(GDExtensionClassInstancePtr, GDExtensionConstStringNamePtr, void *, const GDExtensionConstTypePtr *, GDExtensionTypePtr))gdu_virtual_entry)(instance, name, function, args, result); \
    else gd_stock_instance_virtual_call(instance, name, function, args, result); \
} while (0)

#include "gd.c"
#include "gdunsafe_cgo.h"
*/
import "C"

import (
	"structs"
	"unsafe"

	"graphics.gd/internal/callerpc"
	"graphics.gd/internal/fastcb"
	"graphics.gd/internal/notifyfilter"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

func init() {
	threadcheck.IsMain = gd_thread_is_main
	// The notifications sent every frame are dropped before they reach Go
	// until classdb registers a class that listens for notifications, which
	// can happen before this runs.
	notifyfilter.Disable = func() { setFrameNotifications(true) }
	if notifyfilter.Wanted() {
		notifyfilter.Disable()
	}
}

// Init is the GDExtension entry point: an extension's entry symbol passes
// on its three arguments, with what the engine is to call (there is one
// for the program), and returns what Init reports.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return C.gdu_extension_init(getProcAddress, library, initialization) != 0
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

func cVariant(v Variant) C.gd_variant      { return *(*C.gd_variant)(unsafe.Pointer(&v)) }
func cVariantPtr(v *Variant) *C.gd_variant { return (*C.gd_variant)(unsafe.Pointer(v)) }
func cVariants(v []Variant) *C.gd_variant {
	return (*C.gd_variant)(unsafe.Pointer(unsafe.SliceData(v)))
}
func cError(e *Error) *C.gd_call_error        { return (*C.gd_call_error)(unsafe.Pointer(e)) }
func cString(raw uintptr) C.gd_string         { return C.gd_string{opaque: C.uintptr_t(raw)} }
func cName(raw uintptr) C.gd_string_name      { return C.gd_string_name{opaque: C.uintptr_t(raw)} }
func cArray(raw uintptr) C.gd_array           { return C.gd_array{opaque: C.uintptr_t(raw)} }
func cDictionary(raw uintptr) C.gd_dictionary { return C.gd_dictionary{opaque: C.uintptr_t(raw)} }
func cObject(raw uintptr) C.gd_object         { return C.gd_object{opaque: C.uintptr_t(raw)} }
func cProperties(raw uintptr) C.gd_property_list {
	return C.gd_property_list{opaque: C.uintptr_t(raw)}
}
func cChars(p unsafe.Pointer) *C.char { return (*C.char)(p) }

// Engine.

func gd_version_major() uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_version_major())
}
func gd_version_minor() uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_version_minor())
}
func gd_version_patch() uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_version_patch())
}
func gd_version_hex() uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_version_hex())
}
func gd_version_timestamp() uint64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint64(C.gd_version_timestamp())
}
func gd_version_string() uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_version_string().opaque)
}
func gd_version_status() uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_version_status().opaque)
}
func gd_version_build() uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_version_build().opaque)
}
func gd_version_hash() uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_version_hash().opaque)
}
func gd_library_location() uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_library_location().opaque)
}
func gd_thread_is_main() bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gd_thread_is_main())
}

func gd_log(level uint32, text, code, fn, file string, line int32, notify_editor bool) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_log(C.gd_log_level(level),
		cChars(unsafe.Pointer(unsafe.StringData(text))), C.int64_t(len(text)),
		cChars(unsafe.Pointer(unsafe.StringData(code))), C.int64_t(len(code)),
		cChars(unsafe.Pointer(unsafe.StringData(fn))), C.int64_t(len(fn)),
		cChars(unsafe.Pointer(unsafe.StringData(file))), C.int64_t(len(file)),
		C.int32_t(line), C.bool(notify_editor))
}

// Engine memory.

func gd_memory_alloc(size int64, padded bool) MutablePointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return MutablePointer(C.gd_memory_alloc(C.int64_t(size), C.bool(padded)))
}
func gd_memory_resize(ptr MutablePointer, size int64, padded bool) MutablePointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return MutablePointer(C.gd_memory_resize(C.gd_addr(ptr), C.int64_t(size), C.bool(padded)))
}
func gd_memory_free(ptr MutablePointer, padded bool) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_memory_free(C.gd_addr(ptr), C.bool(padded))
}
func gd_memory_clear(ptr MutablePointer, size int64) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_memory_clear(C.gd_addr(ptr), C.int64_t(size))
}
func gd_memory_sizeof(native_struct uintptr) int64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int64(C.gd_memory_sizeof(cName(native_struct)))
}

// Strings.

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_string_decode(C.gd_encoding(encoding), cChars(text), C.int64_t(size)).opaque)
}
func gd_string_encode(encoding uint32, s uintptr, buf unsafe.Pointer, size int) int64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int64(C.gd_string_encode(C.gd_encoding(encoding), cString(s), cChars(buf), C.int64_t(size)))
}
func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_string_intern(C.gd_encoding(encoding), cChars(text), C.int64_t(size)).opaque)
}
func gd_string_at(s uintptr, index int64) int32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int32(C.gd_string_at(cString(s), C.int64_t(index)))
}
func gd_string_data(s uintptr) Pointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return Pointer(C.gd_string_data(cString(s)))
}
func gd_string_edit(s *uintptr, index int64) MutablePointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return MutablePointer(C.gd_string_edit((*C.gd_string)(unsafe.Pointer(s)), C.int64_t(index)))
}
func gd_string_resize(s uintptr, size int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_string_resize(cString(s), C.int64_t(size)).opaque)
}
func gd_string_append(s, other uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_string_append(cString(s), cString(other)).opaque)
}
func gd_string_append_rune(s uintptr, r rune) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_string_append_rune(cString(s), C.int32_t(r)).opaque)
}

// Variants.

func gd_variant_nil(result *Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_variant_nil(cVariantPtr(result))
}
func gd_variant_type(v Variant) uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gdv_variant_type(cVariant(v)))
}
func gd_variant_copy(v Variant, deep bool, result *Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_variant_copy(cVariant(v), C.bool(deep), cVariantPtr(result))
}
func gd_variant_free(v Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_variant_free(cVariant(v))
}

//go:noescape
func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant)

//go:linkname gd_variant_from_escapes graphics%2egd.gd_variant_from
func gd_variant_from_escapes(vtype uint32, value unsafe.Pointer, result *Variant) {
	threadcheck.EnterCall()
	C.gd_variant_from(C.gd_type(vtype), value, cVariantPtr(result))
	threadcheck.LeaveCall()
}

//go:noescape
func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer)

//go:linkname gd_variant_into_escapes graphics%2egd.gd_variant_into
func gd_variant_into_escapes(vtype uint32, v Variant, result unsafe.Pointer) {
	threadcheck.EnterCall()
	C.gdv_variant_into(C.gd_type(vtype), cVariant(v), result)
	threadcheck.LeaveCall()
}

func gd_variant_data(vtype uint32, v Variant) Pointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return Pointer(C.gdv_variant_data(C.gd_type(vtype), cVariant(v)))
}
func gd_variant_object_id(v Variant) uint64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint64(C.gdv_variant_object_id(cVariant(v)))
}
func gd_variant_bool(v Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_bool(cVariant(v)))
}
func gd_variant_text(v Variant) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gdv_variant_text(cVariant(v)).opaque)
}
func gd_variant_hash(v Variant, recursion_count int64) int64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int64(C.gdv_variant_hash(cVariant(v), C.int64_t(recursion_count)))
}
func gd_variant_call(v Variant, method uintptr, args []Variant, result *Variant, err *Error) {
	flushPending()
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_variant_call(cVariant(v), cName(method), C.int64_t(len(args)), cVariants(args), cVariantPtr(result), cError(err))
}
func gd_variant_evaluate(op uint32, a, b Variant, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_evaluate(C.gd_operator(op), cVariant(a), cVariant(b), cVariantPtr(result)))
}
func gd_variant_has_method(v Variant, method uintptr) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_has_method(cVariant(v), cName(method)))
}
func gd_variant_hash_compare(a, b Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_hash_compare(cVariant(a), cVariant(b)))
}
func gd_variant_get(v, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_get(cVariant(v), cVariant(key), cVariantPtr(result)))
}
func gd_variant_set(v *Variant, key, value Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_set(cVariantPtr(v), cVariant(key), cVariant(value)))
}
func gd_variant_get_named(v Variant, name uintptr, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_get_named(cVariant(v), cName(name), cVariantPtr(result)))
}
func gd_variant_set_named(v *Variant, name uintptr, value Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_set_named(cVariantPtr(v), cName(name), cVariant(value)))
}
func gd_variant_get_keyed(v, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_get_keyed(cVariant(v), cVariant(key), cVariantPtr(result)))
}
func gd_variant_set_keyed(v *Variant, key, value Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_set_keyed(cVariantPtr(v), cVariant(key), cVariant(value)))
}
func gd_variant_has_key(v, key Variant, valid *bool) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_has_key(cVariant(v), cVariant(key), (*C.bool)(valid)))
}
func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_get_indexed(cVariant(v), C.int64_t(index), cVariantPtr(result), (*C.bool)(out_of_bounds)))
}
func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_set_indexed(cVariantPtr(v), C.int64_t(index), cVariant(value), (*C.bool)(out_of_bounds)))
}
func gd_variant_iter_init(v Variant, iter *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_iter_init(cVariant(v), cVariantPtr(iter)))
}
func gd_variant_iter_next(v Variant, iter *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_iter_next(cVariant(v), cVariantPtr(iter)))
}
func gd_variant_iter_get(v, iter Variant, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_variant_iter_get(cVariant(v), cVariant(iter), cVariantPtr(result)))
}

// Variant types.

func gd_type_name(vtype uint32) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_type_name(C.gd_type(vtype)).opaque)
}
func gd_type_find(name uintptr) uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_type_find(cString(name)))
}
func gd_type_convertible(from, to uint32, strict bool) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gd_type_convertible(C.gd_type(from), C.gd_type(to), C.bool(strict)))
}
func gd_type_has_member(vtype uint32, member uintptr) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gd_type_has_member(C.gd_type(vtype), cName(member)))
}
func gd_type_constant(vtype uint32, constant uintptr, result *Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_type_constant(C.gd_type(vtype), cName(constant), cVariantPtr(result))
}
func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_type_construct(C.gd_type(vtype), C.int64_t(len(args)), cVariants(args), cVariantPtr(result), cError(err))
}
func gd_type_call(vtype uint32, method uintptr, args []Variant, result *Variant, err *Error) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_type_call(C.gd_type(vtype), cName(method), C.int64_t(len(args)), cVariants(args), cVariantPtr(result), cError(err))
}

// Builtin functions.

func gd_builtin_constructor_find(vtype uint32, n int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_builtin_constructor_find(C.gd_type(vtype), C.int64_t(n)).opaque)
}
func gd_builtin_method_find(vtype uint32, method uintptr, hash int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_builtin_method_find(C.gd_type(vtype), cName(method), C.int64_t(hash)).opaque)
}
func gd_builtin_operator_find(op, a, b uint32) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_builtin_operator_find(C.gd_operator(op), C.gd_type(a), C.gd_type(b)).opaque)
}
func gd_builtin_getter_find(vtype uint32, member uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_builtin_getter_find(C.gd_type(vtype), cName(member)).opaque)
}
func gd_builtin_setter_find(vtype uint32, member uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_builtin_setter_find(C.gd_type(vtype), cName(member)).opaque)
}
func gd_utility_find(name uintptr, hash int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_utility_find(cName(name), C.int64_t(hash)).opaque)
}

//go:noescape
func gd_builtin_construct(fn uintptr, shape Shape, args, result unsafe.Pointer)

//go:linkname gd_builtin_construct_escapes graphics%2egd.gd_builtin_construct
func gd_builtin_construct_escapes(fn uintptr, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	C.gd_builtin_construct(C.gd_builtin_constructor{opaque: C.uintptr_t(fn)}, C.gd_shape(shape), args, result)
	threadcheck.LeaveCall()
}

//go:noescape
func gd_builtin_call(fn uintptr, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer)

//go:linkname gd_builtin_call_escapes graphics%2egd.gd_builtin_call
func gd_builtin_call_escapes(fn uintptr, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	C.gd_builtin_call(C.gd_builtin_method{opaque: C.uintptr_t(fn)}, self, C.gd_shape(shape), args, result)
	threadcheck.LeaveCall()
}

func gd_builtin_operate(fn uintptr, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_operate(C.gd_builtin_operator{opaque: C.uintptr_t(fn)}, C.gd_shape(shape), args, result)
}
func gd_builtin_get(fn uintptr, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_get(C.gd_builtin_getter{opaque: C.uintptr_t(fn)}, self, C.gd_shape(shape), result)
}
func gd_builtin_set(fn uintptr, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_set(C.gd_builtin_setter{opaque: C.uintptr_t(fn)}, self, C.gd_shape(shape), args)
}
func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_get_indexed(C.gd_type(vtype), self, C.int64_t(index), C.gd_shape(shape), result)
}
func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_set_indexed(C.gd_type(vtype), self, C.int64_t(index), C.gd_shape(shape), args)
}
func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_get_keyed(C.gd_type(vtype), self, C.gd_shape(shape), args, result)
}
func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_builtin_set_keyed(C.gd_type(vtype), self, C.gd_shape(shape), args)
}
func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gd_builtin_has_key(C.gd_type(vtype), self, C.gd_shape(shape), args))
}

//go:noescape
func gd_builtin_free(vtype uint32, value unsafe.Pointer)

//go:linkname gd_builtin_free_escapes graphics%2egd.gd_builtin_free
func gd_builtin_free_escapes(vtype uint32, value unsafe.Pointer) {
	threadcheck.EnterCall()
	C.gd_builtin_free(C.gd_type(vtype), value)
	threadcheck.LeaveCall()
}

func gd_utility_call(fn uintptr, shape Shape, args, result unsafe.Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_utility_call(C.gd_utility{opaque: C.uintptr_t(fn)}, C.gd_shape(shape), args, result)
}

// Arrays, dictionaries and packed arrays.

func gd_array_get(array uintptr, index int64, result *Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_array_get(cArray(array), C.int64_t(index), cVariantPtr(result))
}
func gd_array_set(array uintptr, index int64, value Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_array_set(cArray(array), C.int64_t(index), cVariant(value))
}
func gd_array_ref(array *uintptr, from uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_array_ref((*C.gd_array)(unsafe.Pointer(array)), cArray(from))
}
func gd_array_set_typed(array uintptr, vtype uint32, class_name uintptr, script Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_array_set_typed(cArray(array), C.gd_type(vtype), cName(class_name), cVariant(script))
}
func gd_dictionary_get(dictionary uintptr, key Variant, result *Variant) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gdv_dictionary_get(cDictionary(dictionary), cVariant(key), cVariantPtr(result)))
}
func gd_dictionary_set(dictionary uintptr, key, value Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_dictionary_set(cDictionary(dictionary), cVariant(key), cVariant(value))
}
func gd_dictionary_set_typed(dictionary uintptr, key_type uint32, key_class uintptr, key_script Variant, value_type uint32, value_class uintptr, value_script Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_dictionary_set_typed(cDictionary(dictionary),
		C.gd_type(key_type), cName(key_class), cVariant(key_script),
		C.gd_type(value_type), cName(value_class), cVariant(value_script))
}
func gd_packed_array_data(vtype uint32, array [2]uintptr, index int64) Pointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return Pointer(C.gdv_packed_array_data(C.gd_type(vtype), *(*C.gd_packed_array)(unsafe.Pointer(&array)), C.int64_t(index)))
}
func gd_packed_array_edit(vtype uint32, array *[2]uintptr, index int64) MutablePointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return MutablePointer(C.gd_packed_array_edit(C.gd_type(vtype), (*C.gd_packed_array)(unsafe.Pointer(array)), C.int64_t(index)))
}

// Objects.

func gd_class_find(name uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_class_find(cName(name)).opaque)
}
func gd_method_find(class_name, method uintptr, hash int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_method_find(cName(class_name), cName(method), C.int64_t(hash)).opaque)
}
func gd_object_new(class_name uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_new(cName(class_name)).opaque)
}
func gd_object_free(object uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_free(cObject(object))
}
func gd_object_class(object uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_class(cObject(object)).opaque)
}
func gd_object_cast(object, to uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_cast(cObject(object), C.gd_class{opaque: C.uintptr_t(to)}).opaque)
}
func gd_object_id(object uintptr) uint64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint64(C.gd_object_id(cObject(object)))
}
func gd_object_from_id(id uint64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_from_id(C.uint64_t(id)).opaque)
}
func gd_object_singleton(name uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_singleton(cName(name)).opaque)
}

// callPack mirrors gdu_call_pack in gdunsafe_cgo.h: a call staged in memory that
// does not move, for the resident crossing.
type callPack struct {
	_      structs.HostLayout
	object uintptr
	method uintptr
	shape  uint64
	args   [256]byte
	result [maxResult]byte
}

// variantPack mirrors gdu_variant_pack in gdunsafe_cgo.h.
type variantPack struct {
	_      structs.HostLayout
	object uintptr
	method uintptr
	count  int64
	args   [10]Variant
	result Variant
	err    Error
}

// One pack for each depth of nesting: a call can run Go code that makes
// another. They are only used on the main thread.
var (
	callPacks    [8]callPack
	callDepth    int
	variantPacks [4]variantPack
	variantDepth int

	residentCallAddr        = C.gdu_resident_call_addr()
	residentVariantCallAddr = C.gdu_resident_variant_call_addr()
	residentScriptCallAddr  = C.gdu_resident_script_call_addr()
)

// A method call is made the cheapest way open to it.

// gd_method_send makes a call that has no result, which is buffered: on the
// main thread in the ring that is flushed in a single crossing, on a
// goroutine of the program's own in the ring that the main thread drains.
// The call is recorded against whoever called the function this one was
// inlined into.
func gd_method_send(method, object uintptr, shape Shape, args unsafe.Pointer) {
	if threadcheck.Main() {
		ring.Main.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	if !threadcheck.Engine() {
		ring.Threads.Buffer(object, method, uint64(shape), args, callerpc.Callerpc())
		return
	}
	method_call_8(method, object, shape, args)
}

// flushPending lets the buffered calls go ahead of one that isn't: what is called
// can see what they do.
func flushPending() {
	if threadcheck.Main() && ring.Main.Pending() {
		ring.Main.Flush()
	}
}

// gd_method_call makes a call that has a result. It first lets the buffered
// calls go ahead of it, then crosses: without leaving Go's scheduler if the
// main thread is resident, through cgo otherwise, and by way of the main
// thread from a goroutine of the program's own.
func gd_method_call(method, object uintptr, shape Shape, args, result unsafe.Pointer) {
	size := uintptr(shapeSizes[shape&0xF])
	if threadcheck.Main() {
		if ring.Main.Pending() {
			ring.Main.Flush()
		}
		if fastcb.Resident() && callDepth < len(callPacks) {
			if n := shape.SizeArguments(); n <= len(callPacks[0].args) {
				p := &callPacks[callDepth]
				callDepth++
				p.object = object
				p.method = method
				p.shape = uint64(shape)
				if n > 0 && args != nil {
					copy(p.args[:n], unsafe.Slice((*byte)(args), n))
				}
				fastcb.CallC(residentCallAddr, unsafe.Pointer(p))
				callDepth--
				store(result, unsafe.Pointer(&p.result), size)
				return
			}
		}
	} else if !threadcheck.Engine() {
		ring.Threads.Call(object, method, uint64(shape), args, callerpc.Callerpc(), result, size)
		return
	}
	if size <= 8 {
		r := method_call_8(method, object, shape, args)
		store(result, unsafe.Pointer(&r), size)
		return
	}
	r := method_call_any(method, object, shape, args)
	store(result, unsafe.Pointer(&r), size)
}

// gd_method_call_now makes a method call on the calling thread, at once.
func gd_method_call_now(method, object uintptr, shape Shape, args, result unsafe.Pointer) {
	size := uintptr(shapeSizes[shape&0xF])
	if size <= 8 {
		r := method_call_8(method, object, shape, args)
		store(result, unsafe.Pointer(&r), size)
		return
	}
	r := method_call_any(method, object, shape, args)
	store(result, unsafe.Pointer(&r), size)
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

//go:noescape
func method_call_8(method, object uintptr, shape Shape, args unsafe.Pointer) uint64

//go:linkname method_call_8_escapes graphics%2egd.method_call_8
//go:nosplit
func method_call_8_escapes(method, object uintptr, shape Shape, args unsafe.Pointer) uint64 {
	return uint64(C.gdu_method_call_8(C.gd_method{opaque: C.uintptr_t(method)}, cObject(object), C.gd_shape(shape), args))
}

//go:noescape
func method_call_any(method, object uintptr, shape Shape, args unsafe.Pointer) [maxResult / 8]uint64

//go:linkname method_call_any_escapes graphics%2egd.method_call_any
//go:nosplit
func method_call_any_escapes(method, object uintptr, shape Shape, args unsafe.Pointer) [maxResult / 8]uint64 {
	r := C.gdu_method_call_any(C.gd_method{opaque: C.uintptr_t(method)}, cObject(object), C.gd_shape(shape), args)
	return *(*[maxResult / 8]uint64)(unsafe.Pointer(&r))
}

// gd_object_call makes a call with variants, on the main thread or one of
// the engine's. The result and the error come back by value either way:
// the engine writes them after the method has run, which can be Go code.
func gd_object_call(method, object uintptr, args []Variant, result *Variant, err *Error) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		// a goroutine of the program's own: variadic calls cannot be put in
		// the ring, so the main thread makes the call, in the ring's order.
		ring.Threads.Run(func() { gd_object_call(method, object, args, result, err) })
		return
	}
	flushPending()
	if threadcheck.Main() && fastcb.Resident() && variantDepth < len(variantPacks) && len(args) <= len(variantPacks[0].args) {
		p := &variantPacks[variantDepth]
		variantDepth++
		p.object = object
		p.method = method
		p.count = int64(len(args))
		copy(p.args[:], args)
		fastcb.CallC(residentVariantCallAddr, unsafe.Pointer(p))
		variantDepth--
		*result, *err = p.result, p.err
		return
	}
	r := object_call(method, object, args)
	*result, *err = r.result, r.err
}

type variantResult struct {
	_      structs.HostLayout
	result Variant
	err    Error
}

//go:noescape
func object_call(method, object uintptr, args []Variant) variantResult

//go:linkname object_call_escapes graphics%2egd.object_call
//go:nosplit
func object_call_escapes(method, object uintptr, args []Variant) variantResult {
	r := C.gdu_object_call(C.gd_method{opaque: C.uintptr_t(method)}, cObject(object), C.int64_t(len(args)), cVariants(args))
	return *(*variantResult)(unsafe.Pointer(&r))
}

func gd_ref_get(ref Pointer) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_ref_get(C.gd_addr(ref)).opaque)
}
func gd_ref_set(ref MutablePointer, object uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_ref_set(C.gd_addr(ref), cObject(object))
}

// Callables.

func gd_callable_new(id uintptr, object_id uint64, result *Callable) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_callable_new(C.gd_callable_id(id), C.uint64_t(object_id), (*C.gd_callable)(unsafe.Pointer(&result.raw)))
}
func gd_callable_get_id(callable [2]uint64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gdv_callable_get_id(*(*C.gd_callable)(unsafe.Pointer(&callable))))
}

// Extension classes.

func gd_property_list_new(capacity int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_property_list_new(C.int64_t(capacity)).opaque)
}
func gd_property_list_push(list uintptr, vtype uint32, name, class_name uintptr, hint uint32, hint_string uintptr, usage, meta uint32) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_property_list_push(cProperties(list), C.gd_type(vtype), cName(name), cName(class_name), C.uint32_t(hint), cString(hint_string), C.uint32_t(usage), C.uint32_t(meta))
}
func gd_property_list_free(list uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_property_list_free(cProperties(list))
}
func gd_property_info_type(info uintptr) uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_property_info_type(cProperties(info)))
}
func gd_property_info_name(info uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_property_info_name(cProperties(info)).opaque)
}
func gd_property_info_class_name(info uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_property_info_class_name(cProperties(info)).opaque)
}
func gd_property_info_hint(info uintptr) uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_property_info_hint(cProperties(info)))
}
func gd_property_info_hint_string(info uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_property_info_hint_string(cProperties(info)).opaque)
}
func gd_property_info_usage(info uintptr) uint32 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uint32(C.gd_property_info_usage(cProperties(info)))
}
func gd_property_info_set(info uintptr, vtype uint32, name, class_name uintptr, hint uint32, hint_string uintptr, usage uint32) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_property_info_set(cProperties(info), C.gd_type(vtype), cName(name), cName(class_name), C.uint32_t(hint), cString(hint_string), C.uint32_t(usage))
}

func gd_method_list_new(capacity int64) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_method_list_new(C.int64_t(capacity)).opaque)
}
func gd_method_list_push(list, name, function uintptr, flags uint32, result, arguments uintptr, default_count int64, defaults Pointer) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_method_list_push(C.gd_method_list{opaque: C.uintptr_t(list)}, cName(name), C.gd_function_id(function), C.uint32_t(flags),
		cProperties(result), cProperties(arguments), C.int64_t(default_count), (*C.gd_variant)(addr(defaults)))
}
func gd_method_list_free(list uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_method_list_free(C.gd_method_list{opaque: C.uintptr_t(list)})
}

func gd_class_register(name, parent, id uintptr, is_virtual, is_abstract, is_exposed, is_runtime bool, icon_path uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register(cName(name), cName(parent), C.gd_class_id(id), C.bool(is_virtual), C.bool(is_abstract), C.bool(is_exposed), C.bool(is_runtime), cString(icon_path))
}
func gd_class_unregister(name uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_unregister(cName(name))
}
func gd_class_register_methods(class_name, methods uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_methods(cName(class_name), C.gd_method_list{opaque: C.uintptr_t(methods)})
}
func gd_class_register_virtual(class_name, method uintptr, flags uint32, result, arguments uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_virtual(cName(class_name), cName(method), C.uint32_t(flags), cProperties(result), cProperties(arguments))
}
func gd_class_register_constant(class_name, enum_name, constant uintptr, value int64, bitfield bool) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_constant(cName(class_name), cName(enum_name), cName(constant), C.int64_t(value), C.bool(bitfield))
}
func gd_class_register_property(class_name, property, setter, getter uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_property(cName(class_name), cProperties(property), cName(setter), cName(getter))
}
func gd_class_register_property_indexed(class_name, property, setter, getter uintptr, index int64) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_property_indexed(cName(class_name), cProperties(property), cName(setter), cName(getter), C.int64_t(index))
}
func gd_class_register_property_group(class_name, group, prefix uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_property_group(cName(class_name), cString(group), cString(prefix))
}
func gd_class_register_property_subgroup(class_name, subgroup, prefix uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_property_subgroup(cName(class_name), cString(subgroup), cString(prefix))
}
func gd_class_register_signal(class_name, signal, arguments uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_class_register_signal(cName(class_name), cName(signal), cProperties(arguments))
}

func gd_object_set_instance(object, class_name, instance uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_set_instance(cObject(object), cName(class_name), C.gd_instance_id(instance))
}
func gd_object_associate(object, association uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_associate(cObject(object), C.gd_association_id(association))
}
func gd_object_association(object uintptr, create bool) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_association(cObject(object), C.bool(create)))
}
func gd_object_dissociate(object uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_dissociate(cObject(object))
}

// Extension scripts.

func gd_script_instance_new(instance uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_script_instance_new(C.gd_instance_id(instance)).opaque)
}
func gd_script_placeholder_new(language, script, owner uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_script_placeholder_new(cObject(language), cObject(script), cObject(owner)).opaque)
}
func gd_script_placeholder_update(placeholder, properties, values uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_script_placeholder_update(C.gd_script_instance{opaque: C.uintptr_t(placeholder)}, cArray(properties), cDictionary(values))
}
func gd_object_set_script_instance(object, instance uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_set_script_instance(cObject(object), C.gd_script_instance{opaque: C.uintptr_t(instance)})
}
func gd_object_get_script_instance(object, language uintptr) uintptr {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return uintptr(C.gd_object_get_script_instance(cObject(object), cObject(language)))
}
func gd_object_has_script_method(object, method uintptr) bool {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return bool(C.gd_object_has_script_method(cObject(object), cName(method)))
}
func gd_object_call_script_method(object, method uintptr, args []Variant, result *Variant, err *Error) {
	flushPending()
	// A script is what most often calls back into Go: while the main thread
	// is resident the call is made so that those callbacks are cheap, and
	// from a pack, as the engine writes the result and the error after Go
	// code that can move this goroutine's stack has run.
	if threadcheck.Main() && fastcb.Resident() && variantDepth < len(variantPacks) && len(args) <= len(variantPacks[0].args) {
		p := &variantPacks[variantDepth]
		variantDepth++
		p.object = object
		p.method = method
		p.count = int64(len(args))
		copy(p.args[:], args)
		fastcb.CallC(residentScriptCallAddr, unsafe.Pointer(p))
		variantDepth--
		*result, *err = p.result, p.err
		return
	}
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_object_call_script_method(cObject(object), cName(method), C.int64_t(len(args)), cVariants(args), cVariantPtr(result), cError(err))
}
func gd_script_property_add(add uintptr, userdata Pointer, name uintptr, value Variant) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdv_script_property_add(C.gd_script_property_adder{opaque: C.uintptr_t(add)}, C.gd_addr(userdata), cName(name), cVariant(value))
}

// Editor.

func gd_editor_add_documentation(xml string) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_editor_add_documentation(cChars(unsafe.Pointer(unsafe.StringData(xml))), C.int64_t(len(xml)))
}
func gd_editor_add_plugin(class_name uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_editor_add_plugin(cName(class_name))
}
func gd_editor_remove_plugin(class_name uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_editor_remove_plugin(cName(class_name))
}

// Shortcuts.

func gd_file_access_write(file uintptr, buf []byte) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_file_access_write(cObject(file), cChars(unsafe.Pointer(unsafe.SliceData(buf))), C.int64_t(len(buf)))
}
func gd_file_access_read(file uintptr, buf []byte) int64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int64(C.gd_file_access_read(cObject(file), cChars(unsafe.Pointer(unsafe.SliceData(buf))), C.int64_t(len(buf))))
}
func gd_image_data(image uintptr) Pointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return Pointer(C.gd_image_data(cObject(image)))
}
func gd_image_byte(image uintptr, offset int64) byte {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return byte(C.gd_image_byte(cObject(image), C.int64_t(offset)))
}
func gd_image_edit(image uintptr) MutablePointer {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return MutablePointer(C.gd_image_edit(cObject(image)))
}
func gd_xml_parser_load(parser uintptr, buf unsafe.Pointer, size int) int64 {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	return int64(C.gd_xml_parser_load(cObject(parser), cChars(buf), C.int64_t(size)))
}
func gd_worker_thread_pool_add_task(pool, task uintptr, high_priority bool, description uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_worker_thread_pool_add_task(cObject(pool), C.gd_task_id(task), C.bool(high_priority), cString(description))
}
func gd_worker_thread_pool_add_group_task(pool, task uintptr, elements, tasks int32, high_priority bool, description uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gd_worker_thread_pool_add_group_task(cObject(pool), C.gd_task_id(task), C.int32_t(elements), C.int32_t(tasks), C.bool(high_priority), cString(description))
}

func gd_object_set_instance_id(object, class_name, instance uintptr) {
	threadcheck.EnterCall()
	defer threadcheck.LeaveCall()
	C.gdu_object_set_instance_id(cObject(object), cName(class_name), C.gd_instance_id(instance))
}

// The following are for this module's own way into Go for a virtual call,
// which graphics.gd/internal links to.

// stockVirtualEntry returns the address of the C function that delivers a
// virtual call to the extension the stock way: what a faster entry (see
// setVirtualEntry) calls when it cannot be used.
func stockVirtualEntry() unsafe.Pointer { return C.gdu_stock_virtual_entry() }

// setVirtualEntry has the engine's virtual calls made through the C
// function at entry, which has the signature of the GDExtension interface's
// call_virtual_with_data: a way into Go that costs less than a callback
// through cgo. nil restores the stock way.
func setVirtualEntry(entry unsafe.Pointer) { C.gdu_set_virtual_entry(entry) }

// setFrameNotifications has the engine deliver the notifications it sends
// every processing node on every frame (the process and physics-process
// ticks), which are otherwise dropped before they reach Go: nearly all of
// them would find nothing listening.
func setFrameNotifications(wanted bool) { C.gdu_set_frame_notifications(C.bool(wanted)) }

// virtualEntry returns what setVirtualEntry was last given.
func virtualEntry() unsafe.Pointer { return C.gdu_get_virtual_entry() }

// CallShaped calls a method with the arguments at args, packed as shape
// says, and returns its result, which the caller knows to be a T: use
// struct{} for a method with no result.
//
// A call with no result may be held back and delivered later, in order,
// with others like it: before the next call that is not, when the engine
// next returns from a callback, or at the end of the frame. From a
// goroutine that is on neither the main thread nor one of the engine's, the
// call is handed to the main thread, and one with a result waits for it.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) T {
	args = noescape(args) // copied before anything can move it
	var result T
	if unsafe.Sizeof(result) == 0 {
		if threadcheck.Main() {
			ring.Main.Buffer(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc())
			return result
		}
		if !threadcheck.Engine() {
			ring.Threads.Buffer(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc())
			return result
		}
		method_call_8(method.raw, obj.raw, shape, args)
		return result
	}
	if threadcheck.Main() {
		if ring.Main.Pending() {
			ring.Main.Flush()
		}
		if fastcb.Resident() && callDepth < len(callPacks) {
			if n := shape.SizeArguments(); n <= len(callPacks[0].args) && unsafe.Sizeof(result) <= maxResult {
				// residentCall, written out: this is the way nearly every
				// call with a result goes, and it is too large to be
				// inlined.
				p := &callPacks[callDepth]
				callDepth++
				p.object = obj.raw
				p.method = method.raw
				p.shape = uint64(shape)
				if n > 0 && args != nil {
					copy(p.args[:n], unsafe.Slice((*byte)(args), n))
				}
				fastcb.CallC(residentCallAddr, unsafe.Pointer(p))
				callDepth--
				return *(*T)(unsafe.Pointer(&p.result))
			}
		}
	} else if !threadcheck.Engine() {
		ring.Threads.Call(obj.raw, method.raw, uint64(shape), args, callerpc.Callerpc(), unsafe.Pointer(&result), unsafe.Sizeof(result))
		return result
	}
	return crossingCall[T](obj.raw, method.raw, shape, args)
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use, which a goroutine of the program's
// own calls on its own thread, at once, instead of having the main thread
// make the call. On the main thread it is [Object.CallShaped].
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) T {
	if threadcheck.Main() {
		return obj.CallShaped[T](method, shape, args) // in order, on the main thread
	}
	if !threadcheck.Engine() {
		// The engine may call Go before it returns, which doesn't make the
		// thread one of its own: a loader of resources that is in Go, say.
		threadcheck.EnterCall()
		defer threadcheck.LeaveCall()
	}
	return crossingCall[T](obj.raw, method.raw, shape, noescape(args)) // copied before anything can move it
}

// residentCall crosses without leaving Go's scheduler, which the main
// thread can while it is resident. The call is staged in a pack: the engine
// holds pointers to the arguments and the result while Go code the method
// runs can move this goroutine's stack.
func residentCall[T any](object, method uintptr, shape Shape, n int, args unsafe.Pointer) T {
	p := &callPacks[callDepth]
	callDepth++
	p.object = object
	p.method = method
	p.shape = uint64(shape)
	if n > 0 && args != nil {
		copy(p.args[:n], unsafe.Slice((*byte)(args), n))
	}
	fastcb.CallC(residentCallAddr, unsafe.Pointer(p))
	callDepth--
	var result T
	if unsafe.Sizeof(result) > maxResult {
		panic("gdunsafe: result too large")
	}
	if unsafe.Sizeof(result) > 0 {
		result = *(*T)(unsafe.Pointer(&p.result))
	}
	return result
}

// crossingCall crosses through cgo, with the result coming back by value.
func crossingCall[T any](object, method uintptr, shape Shape, args unsafe.Pointer) T {
	var result T
	switch {
	case unsafe.Sizeof(result) <= 8:
		r := method_call_8(method, object, shape, args)
		if unsafe.Sizeof(result) > 0 {
			result = *(*T)(unsafe.Pointer(&r))
		}
	case unsafe.Sizeof(result) <= maxResult:
		r := method_call_any(method, object, shape, args)
		result = *(*T)(unsafe.Pointer(&r))
	default:
		panic("gdunsafe: result too large")
	}
	return result
}
