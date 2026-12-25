//go:build !cpp

// gd.c implements gd.h on top of GDExtension: the engine's side of the
// interface. It compiles on its own, or it is included by the translation
// unit that owns the implementation (which sets GD_API to choose the linkage
// of the gd_* functions, and GD_ON to choose how the gd_on_* callbacks are
// named). Everything else here is static.
//
// Go's cgo build is of the second kind (see gdunsafe_cgo.go, which includes
// this file with everything static), so when cgo compiles this file on its
// own, as it does every C file of a package, there is nothing in it.
//
// It is plain C11 that also compiles as C++.

#if !defined(GD_CGO) || defined(GD_CGO_UNIT)

#include "gd.h"

#include "gdextension_interface.h"

// GD_ON names a callback: GD_ON(instance_set) is gd_on_instance_set unless
// the including translation unit says otherwise.
#ifndef GD_ON
#define GD_ON(name) gd_on_##name
#endif

#if defined(__cplusplus)
extern "C" {
#endif

#define gd_memcpy(dst, src, n) __builtin_memcpy((dst), (src), (size_t)(n))
#define gd_memset(dst, c, n) __builtin_memset((dst), (c), (size_t)(n))

GD_STATIC_ASSERT(sizeof(gd_call_error) == sizeof(GDExtensionCallError), "gd_call_error");
GD_STATIC_ASSERT(sizeof(gd_string) == sizeof(void *) && sizeof(gd_object) == sizeof(void *), "handles");

//
// The GDExtension functions this implementation calls. Each is looked up by
// name once (gd_load) and is NULL if the engine does not have it.
//

#define GD_PROCS(X) \
    X(get_godot_version2, GDExtensionInterfaceGetGodotVersion2) \
    X(mem_alloc, GDExtensionInterfaceMemAlloc) \
    X(mem_realloc, GDExtensionInterfaceMemRealloc) \
    X(mem_free, GDExtensionInterfaceMemFree) \
    X(mem_alloc2, GDExtensionInterfaceMemAlloc2) \
    X(mem_realloc2, GDExtensionInterfaceMemRealloc2) \
    X(mem_free2, GDExtensionInterfaceMemFree2) \
    X(print_error, GDExtensionInterfacePrintError) \
    X(print_error_with_message, GDExtensionInterfacePrintErrorWithMessage) \
    X(print_warning, GDExtensionInterfacePrintWarning) \
    X(print_warning_with_message, GDExtensionInterfacePrintWarningWithMessage) \
    X(print_script_error, GDExtensionInterfacePrintScriptError) \
    X(print_script_error_with_message, GDExtensionInterfacePrintScriptErrorWithMessage) \
    X(get_native_struct_size, GDExtensionInterfaceGetNativeStructSize) \
    X(variant_new_copy, GDExtensionInterfaceVariantNewCopy) \
    X(variant_new_nil, GDExtensionInterfaceVariantNewNil) \
    X(variant_destroy, GDExtensionInterfaceVariantDestroy) \
    X(variant_call, GDExtensionInterfaceVariantCall) \
    X(variant_call_static, GDExtensionInterfaceVariantCallStatic) \
    X(variant_evaluate, GDExtensionInterfaceVariantEvaluate) \
    X(variant_set, GDExtensionInterfaceVariantSet) \
    X(variant_set_named, GDExtensionInterfaceVariantSetNamed) \
    X(variant_set_keyed, GDExtensionInterfaceVariantSetKeyed) \
    X(variant_set_indexed, GDExtensionInterfaceVariantSetIndexed) \
    X(variant_get, GDExtensionInterfaceVariantGet) \
    X(variant_get_named, GDExtensionInterfaceVariantGetNamed) \
    X(variant_get_keyed, GDExtensionInterfaceVariantGetKeyed) \
    X(variant_get_indexed, GDExtensionInterfaceVariantGetIndexed) \
    X(variant_iter_init, GDExtensionInterfaceVariantIterInit) \
    X(variant_iter_next, GDExtensionInterfaceVariantIterNext) \
    X(variant_iter_get, GDExtensionInterfaceVariantIterGet) \
    X(variant_recursive_hash, GDExtensionInterfaceVariantRecursiveHash) \
    X(variant_hash_compare, GDExtensionInterfaceVariantHashCompare) \
    X(variant_booleanize, GDExtensionInterfaceVariantBooleanize) \
    X(variant_duplicate, GDExtensionInterfaceVariantDuplicate) \
    X(variant_stringify, GDExtensionInterfaceVariantStringify) \
    X(variant_get_type, GDExtensionInterfaceVariantGetType) \
    X(variant_has_method, GDExtensionInterfaceVariantHasMethod) \
    X(variant_has_member, GDExtensionInterfaceVariantHasMember) \
    X(variant_has_key, GDExtensionInterfaceVariantHasKey) \
    X(variant_get_object_instance_id, GDExtensionInterfaceVariantGetObjectInstanceId) \
    X(variant_get_type_name, GDExtensionInterfaceVariantGetTypeName) \
    X(variant_get_type_by_name, GDExtensionInterfaceVariantGetTypeByName) \
    X(variant_can_convert, GDExtensionInterfaceVariantCanConvert) \
    X(variant_can_convert_strict, GDExtensionInterfaceVariantCanConvertStrict) \
    X(get_variant_from_type_constructor, GDExtensionInterfaceGetVariantFromTypeConstructor) \
    X(get_variant_to_type_constructor, GDExtensionInterfaceGetVariantToTypeConstructor) \
    X(variant_get_ptr_internal_getter, GDExtensionInterfaceGetVariantGetInternalPtrFunc) \
    X(variant_get_ptr_operator_evaluator, GDExtensionInterfaceVariantGetPtrOperatorEvaluator) \
    X(variant_get_ptr_builtin_method, GDExtensionInterfaceVariantGetPtrBuiltinMethod) \
    X(variant_get_ptr_constructor, GDExtensionInterfaceVariantGetPtrConstructor) \
    X(variant_get_ptr_destructor, GDExtensionInterfaceVariantGetPtrDestructor) \
    X(variant_construct, GDExtensionInterfaceVariantConstruct) \
    X(variant_get_ptr_setter, GDExtensionInterfaceVariantGetPtrSetter) \
    X(variant_get_ptr_getter, GDExtensionInterfaceVariantGetPtrGetter) \
    X(variant_get_ptr_indexed_setter, GDExtensionInterfaceVariantGetPtrIndexedSetter) \
    X(variant_get_ptr_indexed_getter, GDExtensionInterfaceVariantGetPtrIndexedGetter) \
    X(variant_get_ptr_keyed_setter, GDExtensionInterfaceVariantGetPtrKeyedSetter) \
    X(variant_get_ptr_keyed_getter, GDExtensionInterfaceVariantGetPtrKeyedGetter) \
    X(variant_get_ptr_keyed_checker, GDExtensionInterfaceVariantGetPtrKeyedChecker) \
    X(variant_get_constant_value, GDExtensionInterfaceVariantGetConstantValue) \
    X(variant_get_ptr_utility_function, GDExtensionInterfaceVariantGetPtrUtilityFunction) \
    X(string_new_with_latin1_chars, GDExtensionInterfaceStringNewWithLatin1Chars) \
    X(string_new_with_latin1_chars_and_len, GDExtensionInterfaceStringNewWithLatin1CharsAndLen) \
    X(string_new_with_utf8_chars_and_len2, GDExtensionInterfaceStringNewWithUtf8CharsAndLen2) \
    X(string_new_with_utf16_chars_and_len2, GDExtensionInterfaceStringNewWithUtf16CharsAndLen2) \
    X(string_new_with_utf32_chars_and_len, GDExtensionInterfaceStringNewWithUtf32CharsAndLen) \
    X(string_new_with_wide_chars_and_len, GDExtensionInterfaceStringNewWithWideCharsAndLen) \
    X(string_to_latin1_chars, GDExtensionInterfaceStringToLatin1Chars) \
    X(string_to_utf8_chars, GDExtensionInterfaceStringToUtf8Chars) \
    X(string_to_utf16_chars, GDExtensionInterfaceStringToUtf16Chars) \
    X(string_to_utf32_chars, GDExtensionInterfaceStringToUtf32Chars) \
    X(string_to_wide_chars, GDExtensionInterfaceStringToWideChars) \
    X(string_operator_index, GDExtensionInterfaceStringOperatorIndex) \
    X(string_operator_index_const, GDExtensionInterfaceStringOperatorIndexConst) \
    X(string_operator_plus_eq_string, GDExtensionInterfaceStringOperatorPlusEqString) \
    X(string_operator_plus_eq_char, GDExtensionInterfaceStringOperatorPlusEqChar) \
    X(string_resize, GDExtensionInterfaceStringResize) \
    X(string_name_new_with_latin1_chars, GDExtensionInterfaceStringNameNewWithLatin1Chars) \
    X(string_name_new_with_utf8_chars_and_len, GDExtensionInterfaceStringNameNewWithUtf8CharsAndLen) \
    X(xml_parser_open_buffer, GDExtensionInterfaceXmlParserOpenBuffer) \
    X(file_access_store_buffer, GDExtensionInterfaceFileAccessStoreBuffer) \
    X(file_access_get_buffer, GDExtensionInterfaceFileAccessGetBuffer) \
    X(image_ptrw, GDExtensionInterfaceImagePtrw) \
    X(image_ptr, GDExtensionInterfaceImagePtr) \
    X(worker_thread_pool_add_native_group_task, GDExtensionInterfaceWorkerThreadPoolAddNativeGroupTask) \
    X(worker_thread_pool_add_native_task, GDExtensionInterfaceWorkerThreadPoolAddNativeTask) \
    X(packed_byte_array_operator_index, GDExtensionInterfacePackedByteArrayOperatorIndex) \
    X(packed_byte_array_operator_index_const, GDExtensionInterfacePackedByteArrayOperatorIndexConst) \
    X(packed_int32_array_operator_index, GDExtensionInterfacePackedInt32ArrayOperatorIndex) \
    X(packed_int32_array_operator_index_const, GDExtensionInterfacePackedInt32ArrayOperatorIndexConst) \
    X(packed_int64_array_operator_index, GDExtensionInterfacePackedInt64ArrayOperatorIndex) \
    X(packed_int64_array_operator_index_const, GDExtensionInterfacePackedInt64ArrayOperatorIndexConst) \
    X(packed_float32_array_operator_index, GDExtensionInterfacePackedFloat32ArrayOperatorIndex) \
    X(packed_float32_array_operator_index_const, GDExtensionInterfacePackedFloat32ArrayOperatorIndexConst) \
    X(packed_float64_array_operator_index, GDExtensionInterfacePackedFloat64ArrayOperatorIndex) \
    X(packed_float64_array_operator_index_const, GDExtensionInterfacePackedFloat64ArrayOperatorIndexConst) \
    X(packed_string_array_operator_index, GDExtensionInterfacePackedStringArrayOperatorIndex) \
    X(packed_string_array_operator_index_const, GDExtensionInterfacePackedStringArrayOperatorIndexConst) \
    X(packed_vector2_array_operator_index, GDExtensionInterfacePackedVector2ArrayOperatorIndex) \
    X(packed_vector2_array_operator_index_const, GDExtensionInterfacePackedVector2ArrayOperatorIndexConst) \
    X(packed_vector3_array_operator_index, GDExtensionInterfacePackedVector3ArrayOperatorIndex) \
    X(packed_vector3_array_operator_index_const, GDExtensionInterfacePackedVector3ArrayOperatorIndexConst) \
    X(packed_color_array_operator_index, GDExtensionInterfacePackedColorArrayOperatorIndex) \
    X(packed_color_array_operator_index_const, GDExtensionInterfacePackedColorArrayOperatorIndexConst) \
    X(packed_vector4_array_operator_index, GDExtensionInterfacePackedVector4ArrayOperatorIndex) \
    X(packed_vector4_array_operator_index_const, GDExtensionInterfacePackedVector4ArrayOperatorIndexConst) \
    X(array_operator_index, GDExtensionInterfaceArrayOperatorIndex) \
    X(array_operator_index_const, GDExtensionInterfaceArrayOperatorIndexConst) \
    X(array_set_typed, GDExtensionInterfaceArraySetTyped) \
    X(dictionary_operator_index, GDExtensionInterfaceDictionaryOperatorIndex) \
    X(dictionary_operator_index_const, GDExtensionInterfaceDictionaryOperatorIndexConst) \
    X(dictionary_set_typed, GDExtensionInterfaceDictionarySetTyped) \
    X(object_method_bind_call, GDExtensionInterfaceObjectMethodBindCall) \
    X(object_method_bind_ptrcall, GDExtensionInterfaceObjectMethodBindPtrcall) \
    X(object_destroy, GDExtensionInterfaceObjectDestroy) \
    X(global_get_singleton, GDExtensionInterfaceGlobalGetSingleton) \
    X(object_get_instance_binding, GDExtensionInterfaceObjectGetInstanceBinding) \
    X(object_set_instance_binding, GDExtensionInterfaceObjectSetInstanceBinding) \
    X(object_free_instance_binding, GDExtensionInterfaceObjectFreeInstanceBinding) \
    X(object_set_instance, GDExtensionInterfaceObjectSetInstance) \
    X(object_get_class_name, GDExtensionInterfaceObjectGetClassName) \
    X(object_get_instance_from_id, GDExtensionInterfaceObjectGetInstanceFromId) \
    X(object_get_instance_id, GDExtensionInterfaceObjectGetInstanceId) \
    X(object_has_script_method, GDExtensionInterfaceObjectHasScriptMethod) \
    X(object_call_script_method, GDExtensionInterfaceObjectCallScriptMethod) \
    X(ref_get_object, GDExtensionInterfaceRefGetObject) \
    X(ref_set_object, GDExtensionInterfaceRefSetObject) \
    X(script_instance_create3, GDExtensionInterfaceScriptInstanceCreate3) \
    X(placeholder_script_instance_create, GDExtensionInterfacePlaceHolderScriptInstanceCreate) \
    X(placeholder_script_instance_update, GDExtensionInterfacePlaceHolderScriptInstanceUpdate) \
    X(object_get_script_instance, GDExtensionInterfaceObjectGetScriptInstance) \
    X(object_set_script_instance, GDExtensionInterfaceObjectSetScriptInstance) \
    X(callable_custom_create2, GDExtensionInterfaceCallableCustomCreate2) \
    X(callable_custom_get_userdata, GDExtensionInterfaceCallableCustomGetUserData) \
    X(classdb_construct_object3, GDExtensionInterfaceClassdbConstructObject3) \
    X(classdb_get_method_bind, GDExtensionInterfaceClassdbGetMethodBind) \
    X(classdb_register_extension_class6, GDExtensionInterfaceClassdbRegisterExtensionClass6) \
    X(classdb_register_extension_class_method, GDExtensionInterfaceClassdbRegisterExtensionClassMethod) \
    X(classdb_register_extension_class_virtual_method, GDExtensionInterfaceClassdbRegisterExtensionClassVirtualMethod) \
    X(classdb_register_extension_class_integer_constant, GDExtensionInterfaceClassdbRegisterExtensionClassIntegerConstant) \
    X(classdb_register_extension_class_property, GDExtensionInterfaceClassdbRegisterExtensionClassProperty) \
    X(classdb_register_extension_class_property_indexed, GDExtensionInterfaceClassdbRegisterExtensionClassPropertyIndexed) \
    X(classdb_register_extension_class_property_group, GDExtensionInterfaceClassdbRegisterExtensionClassPropertyGroup) \
    X(classdb_register_extension_class_property_subgroup, GDExtensionInterfaceClassdbRegisterExtensionClassPropertySubgroup) \
    X(classdb_register_extension_class_signal, GDExtensionInterfaceClassdbRegisterExtensionClassSignal) \
    X(classdb_unregister_extension_class, GDExtensionInterfaceClassdbUnregisterExtensionClass) \
    X(get_library_path, GDExtensionInterfaceGetLibraryPath) \
    X(editor_add_plugin, GDExtensionInterfaceEditorAddPlugin) \
    X(editor_remove_plugin, GDExtensionInterfaceEditorRemovePlugin) \
    X(editor_help_load_xml_from_utf8_chars_and_len, GDExtensionsInterfaceEditorHelpLoadXmlFromUtf8CharsAndLen) \
    X(editor_register_get_classes_used_callback, GDExtensionInterfaceEditorRegisterGetClassesUsedCallback) \
    X(register_main_loop_callbacks, GDExtensionInterfaceRegisterMainLoopCallbacks)

#define GD_PROC_DECLARE(name, type) static type gde_##name = NULL;
GD_PROCS(GD_PROC_DECLARE)
#undef GD_PROC_DECLARE

#define GD_TYPE_COUNT 39 // one more than GD_TYPE_PACKED_VECTOR4_ARRAY

static GDExtensionClassLibraryPtr gd_library = NULL;
static GDExtensionGodotVersion2 gd_godot_version;
static GDExtensionVariantFromTypeConstructorFunc gd_variant_from_type[GD_TYPE_COUNT];
static GDExtensionTypeFromVariantConstructorFunc gd_type_from_variant[GD_TYPE_COUNT];
static GDExtensionPtrDestructor gd_destructors[GD_TYPE_COUNT];
static GDExtensionVariantGetInternalPtrFunc gd_internal_getters[GD_TYPE_COUNT];
static GDExtensionPtrIndexedSetter gd_indexed_setters[GD_TYPE_COUNT];
static GDExtensionPtrIndexedGetter gd_indexed_getters[GD_TYPE_COUNT];
static GDExtensionPtrKeyedSetter gd_keyed_setters[GD_TYPE_COUNT];
static GDExtensionPtrKeyedGetter gd_keyed_getters[GD_TYPE_COUNT];
static GDExtensionPtrKeyedChecker gd_keyed_checkers[GD_TYPE_COUNT];
static GDExtensionPtrConstructor gd_string_name_copy = NULL; // StringName(StringName)
static GDExtensionPtrConstructor gd_string_copy = NULL;      // String(String)
static GDExtensionPtrConstructor gd_array_copy = NULL;       // Array(Array)

// An empty String and an empty StringName, for the descriptions that must
// point to one.
static uintptr_t gd_empty_string = 0;
static uintptr_t gd_empty_string_name = 0;

//
// Helpers
//

static void *gd_alloc(size_t size) {
    if (gde_mem_alloc2) return gde_mem_alloc2(size, false);
    return gde_mem_alloc(size);
}
static void gd_release(void *ptr) {
    if (!ptr) return;
    if (gde_mem_free2) gde_mem_free2(ptr, false);
    else gde_mem_free(ptr);
}

// gd_cstr is a copy of a string with a terminator, on the stack if it fits.
typedef struct { char small[256]; char *heap; } gd_cstr;
static const char *gd_cstr_make(gd_cstr *c, const char *text, int64_t len) {
    c->heap = NULL;
    if (!text || len <= 0) return "";
    char *buf = c->small;
    if ((uint64_t)len >= sizeof c->small) {
        c->heap = (char *)gd_alloc((size_t)len + 1);
        buf = c->heap;
    }
    gd_memcpy(buf, text, len);
    buf[len] = 0;
    return buf;
}
static void gd_cstr_done(gd_cstr *c) { gd_release(c->heap); }

static gd_string gd_string_from_cstr(const char *text) {
    gd_string s = { 0 };
    gde_string_new_with_latin1_chars((GDExtensionUninitializedStringPtr)&s, text ? text : "");
    return s;
}
static gd_string_name gd_string_name_static(const char *text) {
    gd_string_name s = { 0 };
    gde_string_name_new_with_latin1_chars((GDExtensionUninitializedStringNamePtr)&s, text, true);
    return s;
}

// The size and alignment of what each shape code stands for (see gd_shape).
#if defined(GD_PRECISION_DOUBLE)
static const uint8_t gd_shape_sizes[16] = { 0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 32, 40, 48, 72, 96, 128 };
static const uint8_t gd_shape_aligns[16] = { 1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 8, 8, 8, 8, 8, 8 };
#define GD_STAGE_SIZE 2048 // 15 arguments of at most 128 bytes each always fit
#else
static const uint8_t gd_shape_sizes[16] = { 0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 24, 36, 48, 64, 0, 0 };
static const uint8_t gd_shape_aligns[16] = { 1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 4, 1, 1 };
#define GD_STAGE_SIZE 1024 // 15 arguments of at most 64 bytes each always fit
#endif

// The most that a packed argument is aligned to: 4 bytes on a 32-bit machine
// (where that is what Go, which packs them, aligns an int64_t to, as most C
// does there), 8 elsewhere and on the web.
#if (defined(__i386__) || defined(_M_IX86) || defined(__arm__) || defined(_M_ARM)) && !defined(__EMSCRIPTEN__)
#define GD_ALIGN_LIMIT 4
#else
#define GD_ALIGN_LIMIT 8
#endif

// What a build can add around the callbacks that are made most often. Each
// is defined before this file is included, or is nothing.
//
// GD_AFTER_CALLBACK() runs when a callback returns that can have run code of
// the program's own, before what called it goes on: a build that holds calls
// back makes them there, as the caller can look at the objects that they are
// of, and can free them.
// GD_SKIP_NOTIFICATION(what) is true for a notification not worth delivering.
// GD_VIRTUAL_CALL(instance, name, function, args, result) makes a virtual
// call, in place of gd_stock_instance_virtual_call with the same arguments.
#ifndef GD_AFTER_CALLBACK
#define GD_AFTER_CALLBACK() ((void)0)
#endif
#ifndef GD_SKIP_NOTIFICATION
#define GD_SKIP_NOTIFICATION(what) 0
#endif
#ifndef GD_VIRTUAL_CALL
#define GD_VIRTUAL_CALL(instance, name, function, args, result) gd_stock_instance_virtual_call(instance, name, function, args, result)
#endif

// Staged call frames. The arguments of a call arrive packed in the caller's
// memory, and the engine binds its const-reference parameters straight to
// wherever they are. For a caller whose stack can move while the engine
// runs (a goroutine, when the call comes back into Go and grows the stack)
// that memory can be abandoned mid-call. So arguments that are pure inputs
// are first copied onto the C stack, which never moves. What a function
// writes through (a result, the self of a builtin method or setter) stays
// in the caller's memory. On the web the arguments are already in the
// engine's memory and are used where they are.
#if defined(__EMSCRIPTEN__)
#define GD_STAGE(name) uint8_t *name = NULL
#else
#define GD_STAGE(name) uint8_t name[GD_STAGE_SIZE]
#endif

// gd_frame fills frame with a pointer to each packed argument, skipping the
// first skip codes of the shape (the result, and self if there is one), and
// returns how many there are. With staged, the arguments are copied there
// first and the pointers are into the copy. frame has room for 16.
static inline int32_t gd_frame(int skip, const void **frame, gd_shape shape, const void *args, uint8_t *staged) {
    const uint8_t *base = staged ? staged : (const uint8_t *)args;
    size_t offset = 0;
    int32_t count = 0;
    for (gd_shape rest = shape >> (skip * 4); rest && count < 16; rest >>= 4) {
        unsigned code = (unsigned)(rest & 0xF);
        if (code == GD_BYTES_0) break;
        size_t align = gd_shape_aligns[code];
        if (align > GD_ALIGN_LIMIT) align = GD_ALIGN_LIMIT;
        offset = (offset + (align - 1)) & ~(align - 1);
        frame[count++] = base + offset;
        offset += gd_shape_sizes[code];
    }
    // An operator with one operand is given a second that is NULL.
    if (count < 16) frame[count] = NULL;
    if (staged && args && offset) gd_memcpy(staged, args, offset);
    return count;
}

// gd_clear_result zeroes the memory a result is about to be written to. The
// engine assigns results (T::operator=), which releases whatever the
// destination appears to hold: it has to look like an empty value.
static inline void gd_clear_result(gd_shape shape, void *result) {
    unsigned code = (unsigned)(shape & 0xF);
    if (code != GD_BYTES_0 && result) gd_memset(result, 0, gd_shape_sizes[code]);
}

// gd_variants is the array of pointers that the engine takes variant
// arguments as, and (see the staged call frames) a copy of the variants
// themselves off the caller's stack.
#define GD_VARIANTS_INLINE 16
typedef struct {
    const void **points;
    void *heap;
    const void *inline_points[GD_VARIANTS_INLINE];
#if !defined(__EMSCRIPTEN__)
    gd_variant inline_values[GD_VARIANTS_INLINE];
#endif
} gd_variants;
static void gd_variants_make(gd_variants *f, int64_t count, const gd_variant *args) {
    f->heap = NULL;
    f->points = f->inline_points;
    if (count < 0) count = 0;
#if defined(__EMSCRIPTEN__)
    if (count > GD_VARIANTS_INLINE) {
        f->heap = gd_alloc((size_t)count * sizeof(void *));
        f->points = (const void **)f->heap;
    }
    const gd_variant *values = args;
#else
    gd_variant *copy = f->inline_values;
    if (count > GD_VARIANTS_INLINE) {
        f->heap = gd_alloc((size_t)count * (sizeof(void *) + sizeof(gd_variant)));
        f->points = (const void **)f->heap;
        copy = (gd_variant *)((uint8_t *)f->heap + (size_t)count * sizeof(void *));
    }
    if (count && args) gd_memcpy(copy, args, (size_t)count * sizeof(gd_variant));
    const gd_variant *values = copy;
#endif
    for (int64_t i = 0; i < count; i++) f->points[i] = &values[i];
}
static void gd_variants_done(gd_variants *f) { gd_release(f->heap); }

static inline bool gd_type_ok(gd_type type) { return type < GD_TYPE_COUNT; }

//
// Engine
//

static GDExtensionObjectPtr gd_os = NULL;
static GDExtensionMethodBindPtr gd_os_get_thread_caller_id = NULL;
static uint64_t gd_main_thread_id = 0;

// gd_thread_link finds the OS methods that gd_thread_is_main needs, once the
// engine has its singletons.
static void gd_thread_link(void) {
    if (gd_os_get_thread_caller_id) return;
    gd_string_name os = gd_string_name_static("OS");
    GDExtensionObjectPtr singleton = gde_global_get_singleton((GDExtensionConstStringNamePtr)&os);
    if (!singleton) return;
    gd_string_name caller = gd_string_name_static("get_thread_caller_id");
    gd_string_name main_id = gd_string_name_static("get_main_thread_id");
    GDExtensionMethodBindPtr get_main = gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&os, (GDExtensionConstStringNamePtr)&main_id, 3905245786);
    GDExtensionMethodBindPtr get_caller = gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&os, (GDExtensionConstStringNamePtr)&caller, 3905245786);
    if (!get_main || !get_caller) return;
    gde_object_method_bind_ptrcall(get_main, singleton, NULL, &gd_main_thread_id);
    gd_os = singleton;
    gd_os_get_thread_caller_id = get_caller;
}

static void gd_trampoline_classes_used(GDExtensionTypePtr p_packed_string_array) {
    GD_ON(editor_classes_used)((gd_packed_array *)p_packed_string_array);
}
static void gd_trampoline_engine_init(void *p_userdata, GDExtensionInitializationLevel p_level) {
    (void)p_userdata;
    if (p_level == GDEXTENSION_INITIALIZATION_CORE) gd_thread_link();
    if (p_level == GDEXTENSION_INITIALIZATION_EDITOR && gde_editor_register_get_classes_used_callback) {
        gde_editor_register_get_classes_used_callback(gd_library, gd_trampoline_classes_used);
    }
    GD_ON(engine_init)((gd_init_level)p_level);
}
static void gd_trampoline_engine_exit(void *p_userdata, GDExtensionInitializationLevel p_level) {
    (void)p_userdata;
    GD_ON(engine_exit)((gd_init_level)p_level);
}
static void gd_trampoline_first_frame(void) { GD_ON(first_frame)(); }
static void gd_trampoline_every_frame(void) { GD_ON(every_frame)(); }
static void gd_trampoline_final_frame(void) { GD_ON(final_frame)(); }

// gd_load looks up the engine's functions and builds the per-type tables.
static void gd_load(GDExtensionInterfaceGetProcAddress get_proc_address, GDExtensionClassLibraryPtr library) {
#define GD_PROC_LOAD(name, type) gde_##name = (type)(void (*)(void))get_proc_address(#name);
    GD_PROCS(GD_PROC_LOAD)
#undef GD_PROC_LOAD
    gd_library = library;
    gd_memset(&gd_godot_version, 0, sizeof gd_godot_version);
    if (gde_get_godot_version2) gde_get_godot_version2(&gd_godot_version);
    for (int i = 1; i < GD_TYPE_COUNT; i++) {
        GDExtensionVariantType t = (GDExtensionVariantType)i;
        gd_variant_from_type[i] = gde_get_variant_from_type_constructor(t);
        gd_type_from_variant[i] = gde_get_variant_to_type_constructor(t);
        gd_destructors[i] = gde_variant_get_ptr_destructor(t);
        gd_internal_getters[i] = gde_variant_get_ptr_internal_getter(t);
        gd_indexed_setters[i] = gde_variant_get_ptr_indexed_setter(t);
        gd_indexed_getters[i] = gde_variant_get_ptr_indexed_getter(t);
        gd_keyed_setters[i] = gde_variant_get_ptr_keyed_setter(t);
        gd_keyed_getters[i] = gde_variant_get_ptr_keyed_getter(t);
        gd_keyed_checkers[i] = gde_variant_get_ptr_keyed_checker(t);
    }
    gd_string_name_copy = gde_variant_get_ptr_constructor(GDEXTENSION_VARIANT_TYPE_STRING_NAME, 1);
    gd_string_copy = gde_variant_get_ptr_constructor(GDEXTENSION_VARIANT_TYPE_STRING, 1);
    gd_array_copy = gde_variant_get_ptr_constructor(GDEXTENSION_VARIANT_TYPE_ARRAY, 1);
}

GD_API uint8_t gd_extension_init(void *get_proc_address, void *library, void *initialization) {
    gd_load((GDExtensionInterfaceGetProcAddress)get_proc_address, (GDExtensionClassLibraryPtr)library);
    GDExtensionInitialization *init = (GDExtensionInitialization *)initialization;
    init->userdata = NULL;
    init->minimum_initialization_level = GDEXTENSION_INITIALIZATION_CORE;
    init->initialize = gd_trampoline_engine_init;
    init->deinitialize = gd_trampoline_engine_exit;
    if (gde_register_main_loop_callbacks) {
        static GDExtensionMainLoopCallbacks callbacks;
        callbacks.startup_func = gd_trampoline_first_frame;
        callbacks.shutdown_func = gd_trampoline_final_frame;
        callbacks.frame_func = gd_trampoline_every_frame;
        gde_register_main_loop_callbacks(gd_library, &callbacks);
    }
    return 1;
}

GD_API GD_PURE uint32_t gd_version_major(void) { return gd_godot_version.major; }
GD_API GD_PURE uint32_t gd_version_minor(void) { return gd_godot_version.minor; }
GD_API GD_PURE uint32_t gd_version_patch(void) { return gd_godot_version.patch; }
GD_API GD_PURE uint32_t gd_version_hex(void) { return gd_godot_version.hex; }
GD_API GD_PURE uint64_t gd_version_timestamp(void) { return gd_godot_version.timestamp; }
GD_API GD_PURE GD_OWNED gd_string gd_version_string(void) { return gd_string_from_cstr(gd_godot_version.string); }
GD_API GD_PURE GD_OWNED gd_string gd_version_status(void) { return gd_string_from_cstr(gd_godot_version.status); }
GD_API GD_PURE GD_OWNED gd_string gd_version_build(void) { return gd_string_from_cstr(gd_godot_version.build); }
GD_API GD_PURE GD_OWNED gd_string gd_version_hash(void) { return gd_string_from_cstr(gd_godot_version.hash); }

GD_API GD_PURE GD_OWNED gd_string gd_library_location(void) {
    gd_string s = { 0 };
    gde_get_library_path(gd_library, (GDExtensionUninitializedStringPtr)&s);
    return s;
}

GD_API GD_PURE bool gd_thread_is_main(void) {
    if (!gd_os_get_thread_caller_id) {
        gd_thread_link();
        if (!gd_os_get_thread_caller_id) return true; // before the engine has threads to tell apart
    }
    uint64_t id = 0;
    gde_object_method_bind_ptrcall(gd_os_get_thread_caller_id, gd_os, NULL, &id);
    return id == gd_main_thread_id;
}

//
// Logging
//

GD_API void gd_log(gd_log_level level,
    const char *text, int64_t text_len,
    const char *code, int64_t code_len,
    const char *func, int64_t func_len,
    const char *file, int64_t file_len,
    int32_t line, bool notify_editor) {
    gd_cstr text_c, code_c, func_c, file_c;
    const char *text_s = gd_cstr_make(&text_c, text, text_len);
    const char *code_s = gd_cstr_make(&code_c, code, code_len);
    const char *func_s = gd_cstr_make(&func_c, func, func_len);
    const char *file_s = gd_cstr_make(&file_c, file, file_len);
    bool message = text_s[0] != 0;
    if (!code_s[0] && message) { // the engine wants a description: the text is all there is
        code_s = text_s;
        message = false;
    }
    switch (level) {
    case GD_LOG_WARNING:
        if (message) gde_print_warning_with_message(code_s, text_s, func_s, file_s, line, notify_editor);
        else gde_print_warning(code_s, func_s, file_s, line, notify_editor);
        break;
    case GD_LOG_SCRIPT_ERROR:
        if (message) gde_print_script_error_with_message(code_s, text_s, func_s, file_s, line, notify_editor);
        else gde_print_script_error(code_s, func_s, file_s, line, notify_editor);
        break;
    default:
        if (message) gde_print_error_with_message(code_s, text_s, func_s, file_s, line, notify_editor);
        else gde_print_error(code_s, func_s, file_s, line, notify_editor);
        break;
    }
    gd_cstr_done(&text_c);
    gd_cstr_done(&code_c);
    gd_cstr_done(&func_c);
    gd_cstr_done(&file_c);
}

//
// Engine memory
//

GD_API GD_PURE gd_addr gd_memory_alloc(int64_t size, bool padded) {
    if (gde_mem_alloc2) return (gd_addr)gde_mem_alloc2((size_t)size, padded);
    return (gd_addr)gde_mem_alloc((size_t)size);
}
GD_API GD_PURE gd_addr gd_memory_resize(gd_addr addr, int64_t size, bool padded) {
    if (gde_mem_realloc2) return (gd_addr)gde_mem_realloc2((void *)addr, (size_t)size, padded);
    return (gd_addr)gde_mem_realloc((void *)addr, (size_t)size);
}
GD_API GD_PURE void gd_memory_free(gd_addr addr, bool padded) {
    if (gde_mem_free2) gde_mem_free2((void *)addr, padded);
    else gde_mem_free((void *)addr);
}
GD_API GD_PURE void gd_memory_clear(gd_addr addr, int64_t size) {
    if (size > 0) gd_memset((void *)addr, 0, size);
}
GD_API GD_PURE int64_t gd_memory_sizeof(gd_string_name native_struct) {
    return (int64_t)gde_get_native_struct_size((GDExtensionConstStringNamePtr)&native_struct);
}

GD_API GD_PURE uint8_t gd_memory_load_u8(gd_addr addr) { return *(const uint8_t *)addr; }
GD_API GD_PURE uint16_t gd_memory_load_u16(gd_addr addr) { uint16_t v; gd_memcpy(&v, (const void *)addr, sizeof v); return v; }
GD_API GD_PURE uint32_t gd_memory_load_u32(gd_addr addr) { uint32_t v; gd_memcpy(&v, (const void *)addr, sizeof v); return v; }
GD_API GD_PURE uint64_t gd_memory_load_u64(gd_addr addr) { uint64_t v; gd_memcpy(&v, (const void *)addr, sizeof v); return v; }

GD_API GD_PURE void gd_memory_store_u8(gd_addr addr, uint8_t value) { *(uint8_t *)addr = value; }
GD_API GD_PURE void gd_memory_store_u16(gd_addr addr, uint16_t value) { gd_memcpy((void *)addr, &value, sizeof value); }
GD_API GD_PURE void gd_memory_store_u32(gd_addr addr, uint32_t value) { gd_memcpy((void *)addr, &value, sizeof value); }
GD_API GD_PURE void gd_memory_store_u64(gd_addr addr, uint64_t value) { gd_memcpy((void *)addr, &value, sizeof value); }
GD_API GD_PURE void gd_memory_store_128(gd_addr addr, uint64_t a, uint64_t b) {
    uint64_t v[2] = { a, b };
    gd_memcpy((void *)addr, v, sizeof v);
}
GD_API GD_PURE void gd_memory_store_256(gd_addr addr, uint64_t a, uint64_t b, uint64_t c, uint64_t d) {
    uint64_t v[4] = { a, b, c, d };
    gd_memcpy((void *)addr, v, sizeof v);
}
GD_API GD_PURE void gd_memory_store_512(gd_addr addr, uint64_t a, uint64_t b, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h) {
    uint64_t v[8] = { a, b, c, d, e, f, g, h };
    gd_memcpy((void *)addr, v, sizeof v);
}

//
// Strings
//

static inline bool gd_little_endian(void) {
    const uint16_t one = 1;
    return *(const uint8_t *)&one == 1;
}

GD_API GD_PURE GD_OWNED gd_string gd_string_decode(gd_encoding encoding, const char *text, int64_t len) {
    gd_string s = { 0 };
    GDExtensionUninitializedStringPtr dest = (GDExtensionUninitializedStringPtr)&s;
    if (!text || len <= 0) return gd_string_from_cstr("");
    switch (encoding) {
    case GD_LATIN1: gde_string_new_with_latin1_chars_and_len(dest, text, len); break;
    case GD_UTF8: gde_string_new_with_utf8_chars_and_len2(dest, text, len); break;
    case GD_UTF16: gde_string_new_with_utf16_chars_and_len2(dest, (const char16_t *)(const void *)text, len / 2, gd_little_endian()); break;
    case GD_UTF16_LE: gde_string_new_with_utf16_chars_and_len2(dest, (const char16_t *)(const void *)text, len / 2, true); break;
    case GD_UTF16_BE: gde_string_new_with_utf16_chars_and_len2(dest, (const char16_t *)(const void *)text, len / 2, false); break;
    case GD_UTF32: gde_string_new_with_utf32_chars_and_len(dest, (const char32_t *)(const void *)text, len / 4); break;
    case GD_WIDE: gde_string_new_with_wide_chars_and_len(dest, (const wchar_t *)(const void *)text, len / (int64_t)sizeof(wchar_t)); break;
    default: return gd_string_from_cstr("");
    }
    return s;
}
GD_API GD_PURE int64_t gd_string_encode(gd_encoding encoding, gd_string s, char *buf, int64_t cap) {
    GDExtensionConstStringPtr self = (GDExtensionConstStringPtr)&s;
    if (cap < 0) cap = 0;
    switch (encoding) {
    case GD_LATIN1: return gde_string_to_latin1_chars(self, buf, cap);
    case GD_UTF8: return gde_string_to_utf8_chars(self, buf, cap);
    case GD_UTF16:
    case GD_UTF16_LE:
    case GD_UTF16_BE: return 2 * gde_string_to_utf16_chars(self, (char16_t *)(void *)buf, cap / 2);
    case GD_UTF32: return 4 * gde_string_to_utf32_chars(self, (char32_t *)(void *)buf, cap / 4);
    case GD_WIDE: return (int64_t)sizeof(wchar_t) * gde_string_to_wide_chars(self, (wchar_t *)(void *)buf, cap / (int64_t)sizeof(wchar_t));
    default: return 0;
    }
}
GD_API GD_PURE GD_OWNED gd_string_name gd_string_intern(gd_encoding encoding, const char *text, int64_t len) {
    gd_string_name s = { 0 };
    if (!text || len < 0) len = 0;
    if (encoding == GD_LATIN1) {
        gd_cstr c;
        gde_string_name_new_with_latin1_chars((GDExtensionUninitializedStringNamePtr)&s, gd_cstr_make(&c, text, len), false);
        gd_cstr_done(&c);
    } else if (encoding == GD_UTF8) {
        gde_string_name_new_with_utf8_chars_and_len((GDExtensionUninitializedStringNamePtr)&s, text ? text : "", len);
    }
    return s;
}

GD_API GD_PURE int32_t gd_string_at(gd_string s, int64_t index) {
    const char32_t *at = gde_string_operator_index_const((GDExtensionConstStringPtr)&s, index);
    return at ? (int32_t)*at : 0;
}
GD_API GD_PURE gd_addr gd_string_data(gd_string s) {
    if (!s.opaque) return 0;
    return (gd_addr)gde_string_operator_index_const((GDExtensionConstStringPtr)&s, 0);
}
GD_API gd_addr gd_string_edit(gd_string *s, int64_t index) {
    return (gd_addr)gde_string_operator_index((GDExtensionStringPtr)s, index);
}
GD_API GD_OWNED gd_string gd_string_resize(gd_string s, int64_t size) {
    gde_string_resize((GDExtensionStringPtr)&s, size);
    return s;
}
GD_API GD_OWNED gd_string gd_string_append(gd_string s, gd_string other) {
    gde_string_operator_plus_eq_string((GDExtensionStringPtr)&s, (GDExtensionConstStringPtr)&other);
    return s;
}
GD_API GD_OWNED gd_string gd_string_append_rune(gd_string s, int32_t rune) {
    gde_string_operator_plus_eq_char((GDExtensionStringPtr)&s, (char32_t)rune);
    return s;
}

//
// Variants
//

GD_API GD_PURE void gd_variant_nil(gd_variant *result) {
    gde_variant_new_nil((GDExtensionUninitializedVariantPtr)result);
}
GD_API GD_PURE gd_type gd_variant_type(GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    return (gd_type)gde_variant_get_type((GDExtensionConstVariantPtr)&self);
}
GD_API void gd_variant_copy(GD_VARIANT(v), bool deep, GD_OWNED gd_variant *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    if (deep) {
        gde_variant_duplicate((GDExtensionConstVariantPtr)&self, (GDExtensionVariantPtr)result, true);
    } else {
        gde_variant_new_copy((GDExtensionUninitializedVariantPtr)result, (GDExtensionConstVariantPtr)&self);
    }
}
GD_API void gd_variant_free(GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gde_variant_destroy((GDExtensionVariantPtr)&self);
}

GD_API void gd_variant_from(gd_type type, const void *value, GD_OWNED gd_variant *result) {
    if (!gd_type_ok(type) || !gd_variant_from_type[type]) {
        gde_variant_new_nil((GDExtensionUninitializedVariantPtr)result);
        return;
    }
    gd_variant_from_type[type]((GDExtensionUninitializedVariantPtr)result, (GDExtensionTypePtr)value);
}
GD_API void gd_variant_into(gd_type type, GD_VARIANT(v), GD_OWNED void *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    if (!gd_type_ok(type) || !gd_type_from_variant[type]) return;
    gd_type_from_variant[type]((GDExtensionUninitializedTypePtr)result, (GDExtensionVariantPtr)&self);
}
GD_API gd_addr gd_variant_data(gd_type type, GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    if (!gd_type_ok(type) || !gd_internal_getters[type]) return 0;
    return (gd_addr)gd_internal_getters[type]((GDExtensionVariantPtr)&self);
}
GD_API GD_PURE uint64_t gd_variant_object_id(GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    return (uint64_t)gde_variant_get_object_instance_id((GDExtensionConstVariantPtr)&self);
}

GD_API bool gd_variant_bool(GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    return gde_variant_booleanize((GDExtensionConstVariantPtr)&self);
}
GD_API GD_OWNED gd_string gd_variant_text(GD_VARIANT(v)) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_string text = { 0 };
    gde_variant_stringify((GDExtensionConstVariantPtr)&self, (GDExtensionStringPtr)&text);
    return text;
}
GD_API int64_t gd_variant_hash(GD_VARIANT(v), int64_t recursion_count) {
    gd_variant self = GD_TAKE_VARIANT(v);
    return gde_variant_recursive_hash((GDExtensionConstVariantPtr)&self, recursion_count);
}

GD_API void gd_variant_call(GD_VARIANT(v), gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_call_error ignored;
    gd_variants frame;
    gd_variants_make(&frame, arg_count, args);
    gde_variant_call((GDExtensionVariantPtr)&self, (GDExtensionConstStringNamePtr)&method, (const GDExtensionConstVariantPtr *)frame.points, arg_count,
        (GDExtensionUninitializedVariantPtr)result, (GDExtensionCallError *)(err ? err : &ignored));
    gd_variants_done(&frame);
}
GD_API bool gd_variant_evaluate(gd_operator op, GD_VARIANT(a), GD_VARIANT(b), GD_OWNED gd_variant *result) {
    gd_variant left = GD_TAKE_VARIANT(a);
    gd_variant right = GD_TAKE_VARIANT(b);
    GDExtensionBool valid = false;
    gde_variant_evaluate((GDExtensionVariantOperator)op, (GDExtensionConstVariantPtr)&left, (GDExtensionConstVariantPtr)&right, (GDExtensionUninitializedVariantPtr)result, &valid);
    return valid;
}
GD_API bool gd_variant_has_method(GD_VARIANT(v), gd_string_name method) {
    gd_variant self = GD_TAKE_VARIANT(v);
    return gde_variant_has_method((GDExtensionConstVariantPtr)&self, (GDExtensionConstStringNamePtr)&method);
}
GD_API bool gd_variant_hash_compare(GD_VARIANT(a), GD_VARIANT(b)) {
    gd_variant left = GD_TAKE_VARIANT(a);
    gd_variant right = GD_TAKE_VARIANT(b);
    return gde_variant_hash_compare((GDExtensionConstVariantPtr)&left, (GDExtensionConstVariantPtr)&right);
}

GD_API bool gd_variant_get(GD_VARIANT(v), GD_VARIANT(key), GD_OWNED gd_variant *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_variant k = GD_TAKE_VARIANT(key);
    GDExtensionBool valid = false;
    gde_variant_get((GDExtensionConstVariantPtr)&self, (GDExtensionConstVariantPtr)&k, (GDExtensionUninitializedVariantPtr)result, &valid);
    return valid;
}
GD_API bool gd_variant_set(gd_variant *v, GD_VARIANT(key), GD_VARIANT(value)) {
    gd_variant k = GD_TAKE_VARIANT(key);
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionBool valid = false;
    gde_variant_set((GDExtensionVariantPtr)v, (GDExtensionConstVariantPtr)&k, (GDExtensionConstVariantPtr)&val, &valid);
    return valid;
}
GD_API bool gd_variant_get_named(GD_VARIANT(v), gd_string_name name, GD_OWNED gd_variant *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    GDExtensionBool valid = false;
    gde_variant_get_named((GDExtensionConstVariantPtr)&self, (GDExtensionConstStringNamePtr)&name, (GDExtensionUninitializedVariantPtr)result, &valid);
    return valid;
}
GD_API bool gd_variant_set_named(gd_variant *v, gd_string_name name, GD_VARIANT(value)) {
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionBool valid = false;
    gde_variant_set_named((GDExtensionVariantPtr)v, (GDExtensionConstStringNamePtr)&name, (GDExtensionConstVariantPtr)&val, &valid);
    return valid;
}
GD_API bool gd_variant_get_keyed(GD_VARIANT(v), GD_VARIANT(key), GD_OWNED gd_variant *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_variant k = GD_TAKE_VARIANT(key);
    GDExtensionBool valid = false;
    gde_variant_get_keyed((GDExtensionConstVariantPtr)&self, (GDExtensionConstVariantPtr)&k, (GDExtensionUninitializedVariantPtr)result, &valid);
    return valid;
}
GD_API bool gd_variant_set_keyed(gd_variant *v, GD_VARIANT(key), GD_VARIANT(value)) {
    gd_variant k = GD_TAKE_VARIANT(key);
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionBool valid = false;
    gde_variant_set_keyed((GDExtensionVariantPtr)v, (GDExtensionConstVariantPtr)&k, (GDExtensionConstVariantPtr)&val, &valid);
    return valid;
}
GD_API bool gd_variant_has_key(GD_VARIANT(v), GD_VARIANT(key), bool *valid) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_variant k = GD_TAKE_VARIANT(key);
    GDExtensionBool ok = false;
    bool has = gde_variant_has_key((GDExtensionConstVariantPtr)&self, (GDExtensionConstVariantPtr)&k, &ok);
    if (valid) *valid = ok;
    return has;
}
GD_API bool gd_variant_get_indexed(GD_VARIANT(v), int64_t index, GD_OWNED gd_variant *result, bool *out_of_bounds) {
    gd_variant self = GD_TAKE_VARIANT(v);
    GDExtensionBool valid = false, oob = false;
    gde_variant_get_indexed((GDExtensionConstVariantPtr)&self, index, (GDExtensionUninitializedVariantPtr)result, &valid, &oob);
    if (out_of_bounds) *out_of_bounds = oob;
    return valid && !oob;
}
GD_API bool gd_variant_set_indexed(gd_variant *v, int64_t index, GD_VARIANT(value), bool *out_of_bounds) {
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionBool valid = false, oob = false;
    gde_variant_set_indexed((GDExtensionVariantPtr)v, index, (GDExtensionConstVariantPtr)&val, &valid, &oob);
    if (out_of_bounds) *out_of_bounds = oob;
    return valid && !oob;
}

GD_API bool gd_variant_iter_init(GD_VARIANT(v), GD_OWNED gd_variant *iter) {
    gd_variant self = GD_TAKE_VARIANT(v);
    GDExtensionBool valid = false;
    bool more = gde_variant_iter_init((GDExtensionConstVariantPtr)&self, (GDExtensionUninitializedVariantPtr)iter, &valid);
    return more && valid;
}
GD_API bool gd_variant_iter_next(GD_VARIANT(v), gd_variant *iter) {
    gd_variant self = GD_TAKE_VARIANT(v);
    GDExtensionBool valid = false;
    bool more = gde_variant_iter_next((GDExtensionConstVariantPtr)&self, (GDExtensionVariantPtr)iter, &valid);
    return more && valid;
}
GD_API bool gd_variant_iter_get(GD_VARIANT(v), GD_VARIANT(iter), GD_OWNED gd_variant *result) {
    gd_variant self = GD_TAKE_VARIANT(v);
    gd_variant it = GD_TAKE_VARIANT(iter);
    GDExtensionBool valid = false;
    gde_variant_iter_get((GDExtensionConstVariantPtr)&self, (GDExtensionVariantPtr)&it, (GDExtensionUninitializedVariantPtr)result, &valid);
    return valid;
}

//
// Variant types
//

GD_API GD_PURE GD_OWNED gd_string gd_type_name(gd_type type) {
    gd_string name = { 0 };
    gde_variant_get_type_name((GDExtensionVariantType)type, (GDExtensionUninitializedStringPtr)&name);
    return name;
}
GD_API GD_PURE gd_type gd_type_find(gd_string name) {
    // The engine answers VARIANT_MAX for a name that is no type's.
    GDExtensionVariantType type = gde_variant_get_type_by_name((GDExtensionConstStringPtr)&name);
    return type >= GDEXTENSION_VARIANT_TYPE_VARIANT_MAX ? GD_TYPE_NIL : (gd_type)type;
}
GD_API GD_PURE bool gd_type_convertible(gd_type from, gd_type to, bool strict) {
    if (strict) return gde_variant_can_convert_strict((GDExtensionVariantType)from, (GDExtensionVariantType)to);
    return gde_variant_can_convert((GDExtensionVariantType)from, (GDExtensionVariantType)to);
}
GD_API GD_PURE bool gd_type_has_member(gd_type type, gd_string_name member) {
    return gde_variant_has_member((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&member);
}
GD_API GD_PURE void gd_type_constant(gd_type type, gd_string_name constant, GD_OWNED gd_variant *result) {
    gde_variant_get_constant_value((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&constant, (GDExtensionUninitializedVariantPtr)result);
}
GD_API void gd_type_construct(gd_type type, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err) {
    gd_call_error ignored;
    gd_variants frame;
    gd_variants_make(&frame, arg_count, args);
    gde_variant_construct((GDExtensionVariantType)type, (GDExtensionUninitializedVariantPtr)result, (const GDExtensionConstVariantPtr *)frame.points, (int32_t)arg_count,
        (GDExtensionCallError *)(err ? err : &ignored));
    gd_variants_done(&frame);
}
GD_API void gd_type_call(gd_type type, gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err) {
    gd_call_error ignored;
    gd_variants frame;
    gd_variants_make(&frame, arg_count, args);
    gde_variant_call_static((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&method, (const GDExtensionConstVariantPtr *)frame.points, arg_count,
        (GDExtensionUninitializedVariantPtr)result, (GDExtensionCallError *)(err ? err : &ignored));
    gd_variants_done(&frame);
}

//
// Builtin functions
//

GD_API GD_PURE gd_builtin_constructor gd_builtin_constructor_find(gd_type type, int64_t n) {
    gd_builtin_constructor fn = { (uintptr_t)gde_variant_get_ptr_constructor((GDExtensionVariantType)type, (int32_t)n) };
    return fn;
}
GD_API GD_PURE gd_builtin_method gd_builtin_method_find(gd_type type, gd_string_name method, int64_t hash) {
    gd_builtin_method fn = { (uintptr_t)gde_variant_get_ptr_builtin_method((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&method, hash) };
    return fn;
}
GD_API GD_PURE gd_builtin_operator gd_builtin_operator_find(gd_operator op, gd_type a, gd_type b) {
    gd_builtin_operator fn = { (uintptr_t)gde_variant_get_ptr_operator_evaluator((GDExtensionVariantOperator)op, (GDExtensionVariantType)a, (GDExtensionVariantType)b) };
    return fn;
}
GD_API GD_PURE gd_builtin_getter gd_builtin_getter_find(gd_type type, gd_string_name member) {
    gd_builtin_getter fn = { (uintptr_t)gde_variant_get_ptr_getter((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&member) };
    return fn;
}
GD_API GD_PURE gd_builtin_setter gd_builtin_setter_find(gd_type type, gd_string_name member) {
    gd_builtin_setter fn = { (uintptr_t)gde_variant_get_ptr_setter((GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&member) };
    return fn;
}
GD_API GD_PURE gd_utility gd_utility_find(gd_string_name name, int64_t hash) {
    gd_utility fn = { (uintptr_t)gde_variant_get_ptr_utility_function((GDExtensionConstStringNamePtr)&name, hash) };
    return fn;
}

GD_API void gd_builtin_construct(gd_builtin_constructor fn, gd_shape shape, const void *args, GD_OWNED void *result) {
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(1, points, shape, args, staged);
    ((GDExtensionPtrConstructor)fn.opaque)((GDExtensionUninitializedTypePtr)result, (const GDExtensionConstTypePtr *)points);
}
GD_API void gd_builtin_call(gd_builtin_method fn, void *self, gd_shape shape, const void *args, GD_OWNED void *result) {
    const void *points[16];
    GD_STAGE(staged);
    int32_t count = gd_frame(2, points, shape, args, staged);
    gd_clear_result(shape, result);
    ((GDExtensionPtrBuiltInMethod)fn.opaque)((GDExtensionTypePtr)self, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)result, count);
}
GD_API void gd_builtin_operate(gd_builtin_operator fn, gd_shape shape, const void *args, GD_OWNED void *result) {
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(1, points, shape, args, staged);
    gd_clear_result(shape, result);
    ((GDExtensionPtrOperatorEvaluator)fn.opaque)((GDExtensionConstTypePtr)points[0], (GDExtensionConstTypePtr)points[1], (GDExtensionTypePtr)result);
}
GD_API void gd_builtin_get(gd_builtin_getter fn, const void *self, gd_shape shape, GD_OWNED void *result) {
    gd_clear_result(shape, result);
    ((GDExtensionPtrGetter)fn.opaque)((GDExtensionConstTypePtr)self, (GDExtensionTypePtr)result);
}
GD_API void gd_builtin_set(gd_builtin_setter fn, void *self, gd_shape shape, const void *args) {
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(2, points, shape, args, staged);
    ((GDExtensionPtrSetter)fn.opaque)((GDExtensionTypePtr)self, (GDExtensionConstTypePtr)points[0]);
}
GD_API void gd_builtin_get_indexed(gd_type type, const void *self, int64_t index, gd_shape shape, GD_OWNED void *result) {
    if (!gd_type_ok(type) || !gd_indexed_getters[type]) return;
    gd_clear_result(shape, result);
    gd_indexed_getters[type]((GDExtensionConstTypePtr)self, index, (GDExtensionTypePtr)result);
}
GD_API void gd_builtin_set_indexed(gd_type type, void *self, int64_t index, gd_shape shape, const void *args) {
    if (!gd_type_ok(type) || !gd_indexed_setters[type]) return;
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(2, points, shape, args, staged);
    gd_indexed_setters[type]((GDExtensionTypePtr)self, index, (GDExtensionConstTypePtr)points[0]);
}
GD_API void gd_builtin_get_keyed(gd_type type, const void *self, gd_shape shape, const void *args, GD_OWNED void *result) {
    if (!gd_type_ok(type) || !gd_keyed_getters[type]) return;
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(2, points, shape, args, staged);
    gd_clear_result(shape, result);
    gd_keyed_getters[type]((GDExtensionConstTypePtr)self, (GDExtensionConstTypePtr)points[0], (GDExtensionTypePtr)result);
}
GD_API void gd_builtin_set_keyed(gd_type type, void *self, gd_shape shape, const void *args) {
    if (!gd_type_ok(type) || !gd_keyed_setters[type]) return;
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(2, points, shape, args, staged);
    gd_keyed_setters[type]((GDExtensionTypePtr)self, (GDExtensionConstTypePtr)points[0], (GDExtensionConstTypePtr)points[1]);
}
GD_API bool gd_builtin_has_key(gd_type type, const void *self, gd_shape shape, const void *args) {
    if (!gd_type_ok(type) || !gd_keyed_checkers[type]) return false;
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(2, points, shape, args, staged);
    return gd_keyed_checkers[type]((GDExtensionConstVariantPtr)self, (GDExtensionConstVariantPtr)points[0]) != 0;
}
GD_API void gd_builtin_free(gd_type type, void *value) {
    if (!gd_type_ok(type) || !gd_destructors[type]) return;
    gd_destructors[type]((GDExtensionTypePtr)value);
}

GD_API void gd_utility_call(gd_utility fn, gd_shape shape, const void *args, GD_OWNED void *result) {
    const void *points[16];
    GD_STAGE(staged);
    int32_t count = gd_frame(1, points, shape, args, staged);
    gd_clear_result(shape, result);
    ((GDExtensionPtrUtilityFunction)fn.opaque)((GDExtensionTypePtr)result, (const GDExtensionConstTypePtr *)points, count);
}

//
// Arrays, dictionaries and packed arrays
//

// gd_slot_assign replaces the variant in one of a container's slots with a
// copy of value, which may be the very variant it replaces.
static void gd_slot_assign(GDExtensionVariantPtr slot, const gd_variant *value) {
    gd_variant copy;
    gde_variant_new_copy((GDExtensionUninitializedVariantPtr)&copy, (GDExtensionConstVariantPtr)value);
    gde_variant_destroy(slot);
    gd_memcpy(slot, &copy, sizeof copy);
}

GD_API void gd_array_get(gd_array array, int64_t index, GD_OWNED gd_variant *result) {
    GDExtensionVariantPtr slot = gde_array_operator_index_const((GDExtensionConstTypePtr)&array, index);
    if (!slot) {
        gde_variant_new_nil((GDExtensionUninitializedVariantPtr)result);
        return;
    }
    gde_variant_new_copy((GDExtensionUninitializedVariantPtr)result, (GDExtensionConstVariantPtr)slot);
}
GD_API void gd_array_set(gd_array array, int64_t index, GD_VARIANT(value)) {
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionVariantPtr slot = gde_array_operator_index((GDExtensionTypePtr)&array, index);
    if (slot) gd_slot_assign(slot, &val);
}
GD_API void gd_array_ref(gd_array *array, gd_array from) {
    // array_ref has left the interface: the copy constructor does the same.
    gd_array copy = { 0 };
    const GDExtensionConstTypePtr args[1] = { (GDExtensionConstTypePtr)&from };
    gd_array_copy((GDExtensionUninitializedTypePtr)&copy, args);
    if (gd_destructors[GD_TYPE_ARRAY]) gd_destructors[GD_TYPE_ARRAY]((GDExtensionTypePtr)array);
    *array = copy;
}
GD_API void gd_array_set_typed(gd_array array, gd_type type, gd_string_name class_name, GD_VARIANT(script)) {
    gd_variant s = GD_TAKE_VARIANT(script);
    gde_array_set_typed((GDExtensionTypePtr)&array, (GDExtensionVariantType)type, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstVariantPtr)&s);
}

GD_API bool gd_dictionary_get(gd_dictionary dictionary, GD_VARIANT(key), GD_OWNED gd_variant *result) {
    gd_variant k = GD_TAKE_VARIANT(key);
    // The engine's const index reports a missing key as an error: ask first.
    GDExtensionPtrKeyedChecker has = gd_keyed_checkers[GD_TYPE_DICTIONARY];
    GDExtensionVariantPtr slot = NULL;
    if (!has || has((GDExtensionConstVariantPtr)&dictionary, (GDExtensionConstVariantPtr)&k)) {
        slot = gde_dictionary_operator_index_const((GDExtensionConstTypePtr)&dictionary, (GDExtensionConstVariantPtr)&k);
    }
    if (!slot) {
        gde_variant_new_nil((GDExtensionUninitializedVariantPtr)result);
        return false;
    }
    gde_variant_new_copy((GDExtensionUninitializedVariantPtr)result, (GDExtensionConstVariantPtr)slot);
    return true;
}
GD_API void gd_dictionary_set(gd_dictionary dictionary, GD_VARIANT(key), GD_VARIANT(value)) {
    gd_variant k = GD_TAKE_VARIANT(key);
    gd_variant val = GD_TAKE_VARIANT(value);
    GDExtensionVariantPtr slot = gde_dictionary_operator_index((GDExtensionTypePtr)&dictionary, (GDExtensionConstVariantPtr)&k);
    if (slot) gd_slot_assign(slot, &val);
}
GD_API void gd_dictionary_set_typed(gd_dictionary dictionary,
    gd_type key_type, gd_string_name key_class_name, GD_VARIANT(key_script),
    gd_type value_type, gd_string_name value_class_name, GD_VARIANT(value_script)) {
    gd_variant ks = GD_TAKE_VARIANT(key_script);
    gd_variant vs = GD_TAKE_VARIANT(value_script);
    gde_dictionary_set_typed((GDExtensionTypePtr)&dictionary,
        (GDExtensionVariantType)key_type, (GDExtensionConstStringNamePtr)&key_class_name, (GDExtensionConstVariantPtr)&ks,
        (GDExtensionVariantType)value_type, (GDExtensionConstStringNamePtr)&value_class_name, (GDExtensionConstVariantPtr)&vs);
}

GD_API gd_addr gd_packed_array_data(gd_type type, GD_PACKED(array), int64_t index) {
    gd_packed_array self = GD_TAKE_PACKED(array);
    GDExtensionConstTypePtr p = (GDExtensionConstTypePtr)&self;
    switch (type) {
    case GD_TYPE_PACKED_BYTE_ARRAY: return (gd_addr)gde_packed_byte_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_INT32_ARRAY: return (gd_addr)gde_packed_int32_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_INT64_ARRAY: return (gd_addr)gde_packed_int64_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_FLOAT32_ARRAY: return (gd_addr)gde_packed_float32_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_FLOAT64_ARRAY: return (gd_addr)gde_packed_float64_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_STRING_ARRAY: return (gd_addr)gde_packed_string_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_VECTOR2_ARRAY: return (gd_addr)gde_packed_vector2_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_VECTOR3_ARRAY: return (gd_addr)gde_packed_vector3_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_COLOR_ARRAY: return (gd_addr)gde_packed_color_array_operator_index_const(p, index);
    case GD_TYPE_PACKED_VECTOR4_ARRAY: return (gd_addr)gde_packed_vector4_array_operator_index_const(p, index);
    default: return 0;
    }
}
GD_API gd_addr gd_packed_array_edit(gd_type type, gd_packed_array *array, int64_t index) {
    GDExtensionTypePtr p = (GDExtensionTypePtr)array;
    switch (type) {
    case GD_TYPE_PACKED_BYTE_ARRAY: return (gd_addr)gde_packed_byte_array_operator_index(p, index);
    case GD_TYPE_PACKED_INT32_ARRAY: return (gd_addr)gde_packed_int32_array_operator_index(p, index);
    case GD_TYPE_PACKED_INT64_ARRAY: return (gd_addr)gde_packed_int64_array_operator_index(p, index);
    case GD_TYPE_PACKED_FLOAT32_ARRAY: return (gd_addr)gde_packed_float32_array_operator_index(p, index);
    case GD_TYPE_PACKED_FLOAT64_ARRAY: return (gd_addr)gde_packed_float64_array_operator_index(p, index);
    case GD_TYPE_PACKED_STRING_ARRAY: return (gd_addr)gde_packed_string_array_operator_index(p, index);
    case GD_TYPE_PACKED_VECTOR2_ARRAY: return (gd_addr)gde_packed_vector2_array_operator_index(p, index);
    case GD_TYPE_PACKED_VECTOR3_ARRAY: return (gd_addr)gde_packed_vector3_array_operator_index(p, index);
    case GD_TYPE_PACKED_COLOR_ARRAY: return (gd_addr)gde_packed_color_array_operator_index(p, index);
    case GD_TYPE_PACKED_VECTOR4_ARRAY: return (gd_addr)gde_packed_vector4_array_operator_index(p, index);
    default: return 0;
    }
}

//
// Objects
//

// A class is the StringName of its name, kept for good (classes are few, and
// each is looked up once). object_cast_to and classdb_get_class_tag, which a
// class used to be the tag of, are deprecated (and missing from an engine
// built with deprecated=no): Object.is_class does the same.
static GDExtensionMethodBindPtr gd_object_is_class = NULL;    // Object.is_class(StringName) bool
static GDExtensionMethodBindPtr gd_classdb_exists = NULL;     // ClassDB.class_exists(StringName) bool
static GDExtensionMethodBindPtr gd_classdb_has_method = NULL; // ClassDB.class_has_method(StringName, StringName, bool) bool
static GDExtensionObjectPtr gd_classdb = NULL;

// gd_classdb_link finds the methods of ClassDB and Object that are needed
// here, which can only be once the engine has registered its classes.
static void gd_classdb_link(void) {
    if (gd_object_is_class) return;
    gd_string_name classdb = gd_string_name_static("ClassDB");
    gd_string_name object = gd_string_name_static("Object");
    gd_string_name class_exists = gd_string_name_static("class_exists");
    gd_string_name class_has_method = gd_string_name_static("class_has_method");
    gd_string_name is_class = gd_string_name_static("is_class");
    gd_classdb = gde_global_get_singleton((GDExtensionConstStringNamePtr)&classdb);
    gd_classdb_exists = gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&classdb, (GDExtensionConstStringNamePtr)&class_exists, 2619796661);
    gd_classdb_has_method = gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&classdb, (GDExtensionConstStringNamePtr)&class_has_method, 3860701026);
    gd_object_is_class = gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&object, (GDExtensionConstStringNamePtr)&is_class, 2619796661);
}

GD_API gd_class gd_class_find(gd_string_name name) {
    gd_class none = { 0 };
    gd_classdb_link();
    if (!gd_classdb || !gd_classdb_exists) return none;
    GDExtensionBool exists = false;
    const GDExtensionConstTypePtr args[1] = { (GDExtensionConstTypePtr)&name };
    gde_object_method_bind_ptrcall(gd_classdb_exists, gd_classdb, args, &exists);
    if (!exists) return none;
    uintptr_t *kept = (uintptr_t *)gd_alloc(sizeof(uintptr_t));
    *kept = 0;
    gd_string_name_copy((GDExtensionUninitializedTypePtr)kept, args);
    gd_class found = { (uintptr_t)kept };
    return found;
}
GD_API gd_method gd_method_find(gd_string_name class_name, gd_string_name method, int64_t hash) {
    // An engine built without some of its classes or features (a build
    // profile, disable_3d...) is without their methods, which is no error.
    gd_method none = { 0 };
    gd_classdb_link();
    if (!gd_classdb || !gd_classdb_has_method) return none;
    GDExtensionBool has = false, no_inheritance = false;
    const GDExtensionConstTypePtr args[3] = { (GDExtensionConstTypePtr)&class_name, (GDExtensionConstTypePtr)&method, (GDExtensionConstTypePtr)&no_inheritance };
    gde_object_method_bind_ptrcall(gd_classdb_has_method, gd_classdb, args, &has);
    if (!has) return none;
    gd_method found = { (uintptr_t)gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstStringNamePtr)&method, hash) };
    return found;
}

GD_API gd_object gd_object_new(gd_string_name class_name) {
    gd_object object = { (uintptr_t)gde_classdb_construct_object3((GDExtensionConstStringNamePtr)&class_name) };
    return object;
}
GD_API void gd_object_free(gd_object object) {
    gde_object_destroy((GDExtensionObjectPtr)object.opaque);
}
GD_API GD_OWNED gd_string_name gd_object_class(gd_object object) {
    gd_string_name name = { 0 };
    gde_object_get_class_name((GDExtensionConstObjectPtr)object.opaque, gd_library, (GDExtensionUninitializedStringNamePtr)&name);
    return name;
}
GD_API gd_object gd_object_cast(gd_object object, gd_class to) {
    gd_object none = { 0 };
    if (!object.opaque || !to.opaque) return none;
    gd_classdb_link();
    GDExtensionBool is = false;
    const GDExtensionConstTypePtr args[1] = { (GDExtensionConstTypePtr)to.opaque };
    gde_object_method_bind_ptrcall(gd_object_is_class, (GDExtensionObjectPtr)object.opaque, args, &is);
    return is ? object : none;
}
GD_API uint64_t gd_object_id(gd_object object) {
    return (uint64_t)gde_object_get_instance_id((GDExtensionConstObjectPtr)object.opaque);
}
GD_API gd_object gd_object_from_id(uint64_t id) {
    gd_object object = { (uintptr_t)gde_object_get_instance_from_id((GDObjectInstanceID)id) };
    return object;
}
GD_API gd_object gd_object_singleton(gd_string_name name) {
    gd_object object = { (uintptr_t)gde_global_get_singleton((GDExtensionConstStringNamePtr)&name) };
    return object;
}

GD_API GD_BUFFERED void gd_method_call(gd_method method, gd_object object, gd_shape shape, const void *args, GD_OWNED void *result) {
    const void *points[16];
    GD_STAGE(staged);
    gd_frame(1, points, shape, args, staged);
    gd_clear_result(shape, result);
    gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)method.opaque, (GDExtensionObjectPtr)object.opaque, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)result);
}
GD_API void gd_object_call(gd_method method, gd_object object, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err) {
    gd_call_error ignored;
    gd_variants frame;
    gd_variants_make(&frame, arg_count, args);
    gde_object_method_bind_call((GDExtensionMethodBindPtr)method.opaque, (GDExtensionObjectPtr)object.opaque, (const GDExtensionConstVariantPtr *)frame.points, arg_count,
        (GDExtensionUninitializedVariantPtr)result, (GDExtensionCallError *)(err ? err : &ignored));
    gd_variants_done(&frame);
}

GD_API gd_object gd_ref_get(gd_addr ref) {
    gd_object object = { (uintptr_t)gde_ref_get_object((GDExtensionConstRefPtr)ref) };
    return object;
}
GD_API void gd_ref_set(gd_addr ref, gd_object object) {
    gde_ref_set_object((GDExtensionRefPtr)ref, (GDExtensionObjectPtr)object.opaque);
}

//
// Callables
//

static void gd_trampoline_callable_call(void *p_userdata, const GDExtensionConstVariantPtr *p_args, GDExtensionInt p_argument_count, GDExtensionVariantPtr r_return, GDExtensionCallError *r_error) {
    GD_ON(callable_call)((gd_callable_id)p_userdata, p_argument_count, (const gd_variant *const *)p_args, (gd_variant *)r_return, (gd_call_error *)r_error);
    GD_AFTER_CALLBACK();
}
static GDExtensionBool gd_trampoline_callable_is_valid(void *p_userdata) {
    return GD_ON(callable_is_valid)((gd_callable_id)p_userdata);
}
static void gd_trampoline_callable_free(void *p_userdata) {
    GD_ON(callable_free)((gd_callable_id)p_userdata);
}
static uint32_t gd_trampoline_callable_hash(void *p_userdata) {
    return GD_ON(callable_hash)((gd_callable_id)p_userdata);
}
static GDExtensionBool gd_trampoline_callable_equal(void *p_a, void *p_b) {
    return GD_ON(callable_equal)((gd_callable_id)p_a, (gd_callable_id)p_b);
}
static GDExtensionBool gd_trampoline_callable_less_than(void *p_a, void *p_b) {
    return GD_ON(callable_less_than)((gd_callable_id)p_a, (gd_callable_id)p_b);
}
static void gd_trampoline_callable_to_string(void *p_userdata, GDExtensionBool *r_is_valid, GDExtensionStringPtr r_out) {
    gd_string s = GD_ON(callable_to_string)((gd_callable_id)p_userdata);
    GD_AFTER_CALLBACK();
    *r_is_valid = s.opaque != 0;
    if (s.opaque) *(gd_string *)r_out = s; // r_out is an empty string: nothing to release
}
static GDExtensionInt gd_trampoline_callable_argument_count(void *p_userdata, GDExtensionBool *r_is_valid) {
    int64_t count = GD_ON(callable_argument_count)((gd_callable_id)p_userdata);
    *r_is_valid = count >= 0;
    return count >= 0 ? count : 0;
}

GD_API void gd_callable_new(gd_callable_id id, uint64_t object_id, GD_OWNED gd_callable *result) {
    GDExtensionCallableCustomInfo2 info;
    gd_memset(&info, 0, sizeof info);
    info.callable_userdata = (void *)id;
    info.token = gd_library;
    info.object_id = (GDObjectInstanceID)object_id;
    info.call_func = gd_trampoline_callable_call;
    info.is_valid_func = gd_trampoline_callable_is_valid;
    info.free_func = gd_trampoline_callable_free;
    info.hash_func = gd_trampoline_callable_hash;
    info.equal_func = gd_trampoline_callable_equal;
    info.less_than_func = gd_trampoline_callable_less_than;
    info.to_string_func = gd_trampoline_callable_to_string;
    info.get_argument_count_func = gd_trampoline_callable_argument_count;
    gde_callable_custom_create2((GDExtensionUninitializedTypePtr)result, &info);
}
GD_API gd_callable_id gd_callable_get_id(GD_CALLABLE(callable)) {
    gd_callable self = GD_TAKE_CALLABLE(callable);
    return (gd_callable_id)gde_callable_custom_get_userdata((GDExtensionConstTypePtr)&self, gd_library);
}

//
// Property lists and method lists
//
// A list is one allocation: a header, then the engine's descriptions, then
// what they point to. A description refers to its names by pointer, so each
// name the list is given is kept in a box of the list's own. The engine is
// handed the descriptions, and hands them back to be freed: the header is
// found again just before them.

typedef struct {
    int32_t push;
    int32_t size;
    GDExtensionPropertyInfo *info;
    GDExtensionClassMethodArgumentMetadata *meta;
    uintptr_t *boxes; // three to a property: name, class name, hint string
} gd_plist;
#define GD_PLIST_HEADER ((sizeof(gd_plist) + 15) & ~(size_t)15)

static inline gd_plist *gd_plist_of(gd_property_list list) { return (gd_plist *)list.opaque; }

GD_API GD_PURE GD_OWNED gd_property_list gd_property_list_new(int64_t capacity) {
    if (capacity < 0) capacity = 0;
    size_t n = (size_t)capacity;
    size_t total = GD_PLIST_HEADER + n * (sizeof(GDExtensionPropertyInfo) + 3 * sizeof(uintptr_t) + sizeof(GDExtensionClassMethodArgumentMetadata));
    uint8_t *block = (uint8_t *)gd_alloc(total);
    gd_memset(block, 0, total);
    gd_plist *l = (gd_plist *)block;
    l->push = 0;
    l->size = (int32_t)capacity;
    l->info = (GDExtensionPropertyInfo *)(block + GD_PLIST_HEADER);
    l->boxes = (uintptr_t *)(block + GD_PLIST_HEADER + n * sizeof(GDExtensionPropertyInfo));
    l->meta = (GDExtensionClassMethodArgumentMetadata *)(block + GD_PLIST_HEADER + n * (sizeof(GDExtensionPropertyInfo) + 3 * sizeof(uintptr_t)));
    gd_property_list list = { (uintptr_t)l };
    return list;
}
GD_API GD_PURE void gd_property_list_push(gd_property_list list, gd_type type, gd_string_name name, gd_string_name class_name, uint32_t hint, gd_string hint_string, uint32_t usage, uint32_t meta) {
    gd_plist *l = gd_plist_of(list);
    if (!l || l->push >= l->size) return;
    int32_t i = l->push++;
    uintptr_t *box = &l->boxes[3 * i];
    box[0] = name.opaque;
    box[1] = class_name.opaque;
    box[2] = hint_string.opaque;
    GDExtensionPropertyInfo *info = &l->info[i];
    info->type = (GDExtensionVariantType)type;
    info->name = (GDExtensionStringNamePtr)&box[0];
    info->class_name = (GDExtensionStringNamePtr)&box[1];
    info->hint = hint;
    info->hint_string = (GDExtensionStringPtr)&box[2];
    info->usage = usage;
    l->meta[i] = (GDExtensionClassMethodArgumentMetadata)meta;
}
GD_API GD_PURE void gd_property_list_free(gd_property_list list) {
    gd_release(gd_plist_of(list));
}

static inline const GDExtensionPropertyInfo *gd_plist_last(gd_property_list list) {
    gd_plist *l = gd_plist_of(list);
    if (!l || l->push <= 0 || !l->info) return NULL;
    return &l->info[l->push - 1];
}
GD_API GD_PURE gd_type gd_property_info_type(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    return p ? (gd_type)p->type : GD_TYPE_NIL;
}
GD_API GD_PURE gd_string_name gd_property_info_name(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    gd_string_name name = { (p && p->name) ? *(const uintptr_t *)p->name : 0 };
    return name;
}
GD_API GD_PURE gd_string_name gd_property_info_class_name(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    gd_string_name name = { (p && p->class_name) ? *(const uintptr_t *)p->class_name : 0 };
    return name;
}
GD_API GD_PURE uint32_t gd_property_info_hint(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    return p ? p->hint : 0;
}
GD_API GD_PURE gd_string gd_property_info_hint_string(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    gd_string s = { (p && p->hint_string) ? *(const uintptr_t *)p->hint_string : 0 };
    return s;
}
GD_API GD_PURE uint32_t gd_property_info_usage(gd_property_list info) {
    const GDExtensionPropertyInfo *p = gd_plist_last(info);
    return p ? p->usage : 0;
}
// gd_plist_assign replaces the value at slot (a String or a StringName,
// which are both one word) with a new reference to another.
static void gd_plist_assign(gd_type type, GDExtensionPtrConstructor copy, void *slot, uintptr_t value) {
    if (!slot || *(uintptr_t *)slot == value) return;
    if (gd_destructors[type]) gd_destructors[type]((GDExtensionTypePtr)slot);
    *(uintptr_t *)slot = 0;
    GDExtensionConstTypePtr from[1] = { &value };
    copy((GDExtensionUninitializedTypePtr)slot, from);
}
GD_API GD_PURE void gd_property_info_set(gd_property_list info, gd_type type, gd_string_name name, gd_string_name class_name, uint32_t hint, gd_string hint_string, uint32_t usage) {
    gd_plist *l = gd_plist_of(info);
    if (!l || l->push <= 0 || !l->info) return;
    GDExtensionPropertyInfo *p = &l->info[l->push - 1];
    p->type = (GDExtensionVariantType)type;
    p->hint = hint;
    p->usage = usage;
    if (l->boxes) {
        // a list of the extension's own, which borrows what it is given.
        uintptr_t *box = &l->boxes[3 * (l->push - 1)];
        box[0] = name.opaque;
        box[1] = class_name.opaque;
        box[2] = hint_string.opaque;
        return;
    }
    // a property of the engine's: its strings are assigned in place.
    gd_plist_assign(GD_TYPE_STRING_NAME, gd_string_name_copy, p->name, name.opaque);
    gd_plist_assign(GD_TYPE_STRING_NAME, gd_string_name_copy, p->class_name, class_name.opaque);
    gd_plist_assign(GD_TYPE_STRING, gd_string_copy, p->hint_string, hint_string.opaque);
}

// gd_plist_wrap presents one of the engine's own descriptions as a list of
// one, for the callbacks that are handed a property to inspect.
static gd_property_list gd_plist_wrap(gd_plist *l, GDExtensionPropertyInfo *info) {
    gd_memset(l, 0, sizeof *l);
    l->push = 1;
    l->size = 1;
    l->info = info;
    gd_property_list list = { (uintptr_t)l };
    return list;
}
// gd_plist_release hands a list's descriptions to the engine.
static const GDExtensionPropertyInfo *gd_plist_release(gd_property_list list, uint32_t *r_count) {
    gd_plist *l = gd_plist_of(list);
    if (!l) {
        *r_count = 0;
        return NULL;
    }
    *r_count = (uint32_t)l->push;
    return l->info;
}
// gd_plist_reclaim frees a list from the descriptions the engine was handed.
static void gd_plist_reclaim(const GDExtensionPropertyInfo *info) {
    if (info) gd_release((uint8_t *)info - GD_PLIST_HEADER);
}

// gd_nil_property describes the absence of a value: what a method without a
// result returns.
static GDExtensionPropertyInfo gd_nil_property(void) {
    GDExtensionPropertyInfo info;
    gd_memset(&info, 0, sizeof info);
    info.type = GDEXTENSION_VARIANT_TYPE_NIL;
    info.name = (GDExtensionStringNamePtr)&gd_empty_string_name;
    info.class_name = (GDExtensionStringNamePtr)&gd_empty_string_name;
    info.hint_string = (GDExtensionStringPtr)&gd_empty_string;
    info.usage = 6; // PROPERTY_USAGE_DEFAULT
    return info;
}

typedef struct {
    int32_t push;
    int32_t size;
    GDExtensionClassMethodInfo *info;
    uintptr_t *names;
} gd_mlist;
#define GD_MLIST_HEADER ((sizeof(gd_mlist) + 15) & ~(size_t)15)

static inline gd_mlist *gd_mlist_of(gd_method_list list) { return (gd_mlist *)list.opaque; }

static void gd_trampoline_instance_dynamic_call(void *p_method_userdata, GDExtensionClassInstancePtr p_instance, const GDExtensionConstVariantPtr *p_args, GDExtensionInt p_argument_count, GDExtensionVariantPtr r_return, GDExtensionCallError *r_error) {
    GD_ON(instance_dynamic_call)((gd_instance_id)p_instance, (gd_function_id)p_method_userdata, p_argument_count, (const gd_variant *const *)p_args, (gd_variant *)r_return, (gd_call_error *)r_error);
    GD_AFTER_CALLBACK();
}
static void gd_trampoline_instance_checked_call(void *p_method_userdata, GDExtensionClassInstancePtr p_instance, const GDExtensionConstTypePtr *p_args, GDExtensionTypePtr r_ret) {
    GD_ON(instance_checked_call)((gd_instance_id)p_instance, (gd_function_id)p_method_userdata, (const void *const *)p_args, r_ret);
    GD_AFTER_CALLBACK();
}

GD_API GD_PURE GD_OWNED gd_method_list gd_method_list_new(int64_t capacity) {
    if (capacity < 0) capacity = 0;
    size_t n = (size_t)capacity;
    size_t total = GD_MLIST_HEADER + n * (sizeof(GDExtensionClassMethodInfo) + sizeof(uintptr_t));
    uint8_t *block = (uint8_t *)gd_alloc(total);
    gd_memset(block, 0, total);
    gd_mlist *l = (gd_mlist *)block;
    l->push = 0;
    l->size = (int32_t)capacity;
    l->info = (GDExtensionClassMethodInfo *)(block + GD_MLIST_HEADER);
    l->names = (uintptr_t *)(block + GD_MLIST_HEADER + n * sizeof(GDExtensionClassMethodInfo));
    gd_method_list list = { (uintptr_t)l };
    return list;
}
GD_API GD_PURE void gd_method_list_push(gd_method_list list, gd_string_name name, gd_function_id function, uint32_t flags, gd_property_list result, gd_property_list arguments, int64_t default_count, const gd_variant *defaults) {
    gd_mlist *l = gd_mlist_of(list);
    if (!l || l->push >= l->size) return;
    int32_t i = l->push++;
    l->names[i] = name.opaque;
    GDExtensionClassMethodInfo *info = &l->info[i];
    gd_plist *ret = gd_plist_of(result);
    gd_plist *args = gd_plist_of(arguments);
    info->name = (GDExtensionStringNamePtr)&l->names[i];
    info->method_userdata = (void *)function;
    info->call_func = gd_trampoline_instance_dynamic_call;
    info->ptrcall_func = gd_trampoline_instance_checked_call;
    info->method_flags = flags;
    if (ret && ret->push > 0) {
        info->has_return_value = true;
        info->return_value_info = ret->info;
        info->return_value_metadata = ret->meta ? ret->meta[0] : (GDExtensionClassMethodArgumentMetadata)0;
    }
    if (args && args->push > 0) {
        info->argument_count = (uint32_t)args->push;
        info->arguments_info = args->info;
        info->arguments_metadata = args->meta;
    }
    if (default_count > 0 && defaults) {
        GDExtensionVariantPtr *points = (GDExtensionVariantPtr *)gd_alloc((size_t)default_count * sizeof(GDExtensionVariantPtr));
        for (int64_t d = 0; d < default_count; d++) points[d] = (GDExtensionVariantPtr)&defaults[d];
        info->default_argument_count = (uint32_t)default_count;
        info->default_arguments = points;
    }
}
GD_API GD_PURE void gd_method_list_free(gd_method_list list) {
    gd_mlist *l = gd_mlist_of(list);
    if (!l) return;
    for (int32_t i = 0; i < l->push; i++) gd_release(l->info[i].default_arguments);
    gd_release(l);
}

//
// Extension classes
//

static GDExtensionBool gd_trampoline_instance_set(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionConstVariantPtr p_value) {
    const gd_variant *value = (const gd_variant *)p_value;
    GDExtensionBool ok = GD_ON(instance_set)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, GD_PASS_VARIANT(*value));
    GD_AFTER_CALLBACK();
    return ok;
}
static GDExtensionBool gd_trampoline_instance_get(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionVariantPtr r_ret) {
    GDExtensionBool ok = GD_ON(instance_get)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, (gd_variant *)r_ret);
    GD_AFTER_CALLBACK();
    return ok;
}
static const GDExtensionPropertyInfo *gd_trampoline_instance_property_list(GDExtensionClassInstancePtr p_instance, uint32_t *r_count) {
    gd_property_list list = GD_ON(instance_property_list)((gd_instance_id)p_instance);
    GD_AFTER_CALLBACK();
    return gd_plist_release(list, r_count);
}
static void gd_trampoline_instance_free_property_list(GDExtensionClassInstancePtr p_instance, const GDExtensionPropertyInfo *p_list, uint32_t p_count) {
    (void)p_instance;
    (void)p_count;
    gd_plist_reclaim(p_list);
}
static GDExtensionBool gd_trampoline_instance_property_has_default(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name) {
    GDExtensionBool ok = GD_ON(instance_property_has_default)((gd_instance_id)p_instance, *(const gd_string_name *)p_name);
    GD_AFTER_CALLBACK();
    return ok;
}
static GDExtensionBool gd_trampoline_instance_property_get_default(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionVariantPtr r_ret) {
    GDExtensionBool ok = GD_ON(instance_property_get_default)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, (gd_variant *)r_ret);
    GD_AFTER_CALLBACK();
    return ok;
}
static GDExtensionBool gd_trampoline_instance_property_validation(GDExtensionClassInstancePtr p_instance, GDExtensionPropertyInfo *p_property) {
    gd_plist one;
    GDExtensionBool ok = GD_ON(instance_property_validation)((gd_instance_id)p_instance, gd_plist_wrap(&one, p_property));
    GD_AFTER_CALLBACK();
    return ok;
}
static void gd_trampoline_instance_notification(GDExtensionClassInstancePtr p_instance, int32_t p_what, GDExtensionBool p_reversed) {
    if (GD_SKIP_NOTIFICATION(p_what)) return;
    GD_ON(instance_notification)((gd_instance_id)p_instance, p_what, p_reversed);
    GD_AFTER_CALLBACK();
}
static void gd_trampoline_instance_to_string(GDExtensionClassInstancePtr p_instance, GDExtensionBool *r_is_valid, GDExtensionStringPtr r_out) {
    gd_string s = GD_ON(instance_to_string)((gd_instance_id)p_instance);
    GD_AFTER_CALLBACK();
    *r_is_valid = s.opaque != 0;
    if (s.opaque) *(gd_string *)r_out = s; // r_out is an empty string: nothing to release
}
static void gd_trampoline_instance_reference(GDExtensionClassInstancePtr p_instance) {
    GD_ON(instance_reference)((gd_instance_id)p_instance, true);
}
static void gd_trampoline_instance_unreference(GDExtensionClassInstancePtr p_instance) {
    GD_ON(instance_reference)((gd_instance_id)p_instance, false);
}
static GDExtensionObjectPtr gd_trampoline_class_create(void *p_class_userdata, GDExtensionBool p_notify_postinitialize) {
    gd_object object = GD_ON(class_create)((gd_class_id)p_class_userdata, p_notify_postinitialize);
    GD_AFTER_CALLBACK();
    return (GDExtensionObjectPtr)object.opaque;
}
static void gd_trampoline_instance_free(void *p_class_userdata, GDExtensionClassInstancePtr p_instance) {
    (void)p_class_userdata;
    GD_ON(instance_free)((gd_instance_id)p_instance);
}
static GDExtensionClassInstancePtr gd_trampoline_class_recreate(void *p_class_userdata, GDExtensionObjectPtr p_object) {
    gd_object object = { (uintptr_t)p_object };
    return (GDExtensionClassInstancePtr)GD_ON(class_recreate)((gd_class_id)p_class_userdata, object);
}
static void *gd_trampoline_class_virtual(void *p_class_userdata, GDExtensionConstStringNamePtr p_name, uint32_t p_hash) {
    return (void *)GD_ON(class_virtual)((gd_class_id)p_class_userdata, *(const gd_string_name *)p_name, p_hash);
}
// The stock way a virtual call reaches the extension.
static void gd_stock_instance_virtual_call(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name, void *p_virtual_call_userdata, const GDExtensionConstTypePtr *p_args, GDExtensionTypePtr r_ret) {
    GD_ON(instance_virtual_call)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, (gd_function_id)p_virtual_call_userdata, (const void *const *)p_args, r_ret);
}
static void gd_trampoline_instance_virtual_call(GDExtensionClassInstancePtr p_instance, GDExtensionConstStringNamePtr p_name, void *p_virtual_call_userdata, const GDExtensionConstTypePtr *p_args, GDExtensionTypePtr r_ret) {
    GD_VIRTUAL_CALL(p_instance, p_name, p_virtual_call_userdata, p_args, r_ret);
    GD_AFTER_CALLBACK();
}

GD_API void gd_class_register(gd_string_name name, gd_string_name parent, gd_class_id id, bool is_virtual, bool is_abstract, bool is_exposed, bool is_runtime, gd_string icon_path) {
    GDExtensionClassCreationInfo6 info;
    gd_memset(&info, 0, sizeof info);
    info.is_virtual = is_virtual;
    info.is_abstract = is_abstract;
    info.is_exposed = is_exposed;
    info.is_runtime = is_runtime;
    info.icon_path = (GDExtensionConstStringPtr)&icon_path;
    info.set_func = gd_trampoline_instance_set;
    info.get_func = gd_trampoline_instance_get;
    info.get_property_list_func = gd_trampoline_instance_property_list;
    info.free_property_list_func = gd_trampoline_instance_free_property_list;
    info.property_can_revert_func = gd_trampoline_instance_property_has_default;
    info.property_get_revert_func = gd_trampoline_instance_property_get_default;
    info.validate_property_func = gd_trampoline_instance_property_validation;
    info.notification_func = gd_trampoline_instance_notification;
    info.to_string_func = gd_trampoline_instance_to_string;
    info.reference_func = gd_trampoline_instance_reference;
    info.unreference_func = gd_trampoline_instance_unreference;
    info.create_instance_func = gd_trampoline_class_create;
    info.free_instance_func = gd_trampoline_instance_free;
    info.recreate_instance_func = gd_trampoline_class_recreate;
    info.get_virtual_call_data_func = gd_trampoline_class_virtual;
    info.call_virtual_with_data_func = gd_trampoline_instance_virtual_call;
    info.class_userdata = (void *)id;
    gde_classdb_register_extension_class6(gd_library, (GDExtensionConstStringNamePtr)&name, (GDExtensionConstStringNamePtr)&parent, &info);
}
GD_API void gd_class_unregister(gd_string_name name) {
    gde_classdb_unregister_extension_class(gd_library, (GDExtensionConstStringNamePtr)&name);
}
GD_API void gd_class_register_methods(gd_string_name class_name, gd_method_list methods) {
    gd_mlist *l = gd_mlist_of(methods);
    if (!l) return;
    for (int32_t i = 0; i < l->push; i++) {
        gde_classdb_register_extension_class_method(gd_library, (GDExtensionConstStringNamePtr)&class_name, &l->info[i]);
    }
}
GD_API void gd_class_register_virtual(gd_string_name class_name, gd_string_name method, uint32_t flags, gd_property_list result, gd_property_list arguments) {
    gd_plist *ret = gd_plist_of(result);
    gd_plist *args = gd_plist_of(arguments);
    GDExtensionClassVirtualMethodInfo info;
    gd_memset(&info, 0, sizeof info);
    info.name = (GDExtensionStringNamePtr)&method;
    info.method_flags = flags;
    info.return_value = gd_nil_property();
    if (ret && ret->push > 0) {
        info.return_value = ret->info[0];
        info.return_value_metadata = ret->meta ? ret->meta[0] : (GDExtensionClassMethodArgumentMetadata)0;
    }
    if (args && args->push > 0) {
        info.argument_count = (uint32_t)args->push;
        info.arguments = args->info;
        info.arguments_metadata = args->meta;
    }
    gde_classdb_register_extension_class_virtual_method(gd_library, (GDExtensionConstStringNamePtr)&class_name, &info);
}
GD_API void gd_class_register_constant(gd_string_name class_name, gd_string_name enum_name, gd_string_name constant, int64_t value, bool bitfield) {
    gde_classdb_register_extension_class_integer_constant(gd_library, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstStringNamePtr)&enum_name, (GDExtensionConstStringNamePtr)&constant, value, bitfield);
}
GD_API void gd_class_register_property(gd_string_name class_name, gd_property_list property, gd_string_name setter, gd_string_name getter) {
    gd_plist *l = gd_plist_of(property);
    if (!l || l->push <= 0) return;
    gde_classdb_register_extension_class_property(gd_library, (GDExtensionConstStringNamePtr)&class_name, l->info, (GDExtensionConstStringNamePtr)&setter, (GDExtensionConstStringNamePtr)&getter);
}
GD_API void gd_class_register_property_indexed(gd_string_name class_name, gd_property_list property, gd_string_name setter, gd_string_name getter, int64_t index) {
    gd_plist *l = gd_plist_of(property);
    if (!l || l->push <= 0) return;
    gde_classdb_register_extension_class_property_indexed(gd_library, (GDExtensionConstStringNamePtr)&class_name, l->info, (GDExtensionConstStringNamePtr)&setter, (GDExtensionConstStringNamePtr)&getter, index);
}
GD_API void gd_class_register_property_group(gd_string_name class_name, gd_string group, gd_string prefix) {
    gde_classdb_register_extension_class_property_group(gd_library, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstStringPtr)&group, (GDExtensionConstStringPtr)&prefix);
}
GD_API void gd_class_register_property_subgroup(gd_string_name class_name, gd_string subgroup, gd_string prefix) {
    gde_classdb_register_extension_class_property_subgroup(gd_library, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstStringPtr)&subgroup, (GDExtensionConstStringPtr)&prefix);
}
GD_API void gd_class_register_signal(gd_string_name class_name, gd_string_name signal, gd_property_list arguments) {
    gd_plist *l = gd_plist_of(arguments);
    gde_classdb_register_extension_class_signal(gd_library, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionConstStringNamePtr)&signal, l ? l->info : NULL, l ? l->push : 0);
}

GD_API void gd_object_set_instance(gd_object object, gd_string_name class_name, gd_instance_id instance) {
    gde_object_set_instance((GDExtensionObjectPtr)object.opaque, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionClassInstancePtr)instance);
}

static void *gd_trampoline_association_created(void *p_token, void *p_instance) {
    (void)p_token;
    gd_object object = { (uintptr_t)p_instance };
    return (void *)GD_ON(association_created)(object);
}
static void gd_trampoline_association_removed(void *p_token, void *p_instance, void *p_binding) {
    (void)p_token;
    gd_object object = { (uintptr_t)p_instance };
    GD_ON(association_removed)(object, (gd_association_id)p_binding);
}
static GDExtensionBool gd_trampoline_association_reference(void *p_token, void *p_binding, GDExtensionBool p_reference) {
    (void)p_token;
    return GD_ON(association_reference)((gd_association_id)p_binding, p_reference);
}
// The engine keeps the pointer to the callbacks for an object's
// association, which it keeps as the object's instance binding.
static const GDExtensionInstanceBindingCallbacks *gd_association_callbacks(void) {
    static GDExtensionInstanceBindingCallbacks callbacks;
    callbacks.create_callback = gd_trampoline_association_created;
    callbacks.free_callback = gd_trampoline_association_removed;
    callbacks.reference_callback = gd_trampoline_association_reference;
    return &callbacks;
}

GD_API void gd_object_associate(gd_object object, gd_association_id association) {
    gde_object_set_instance_binding((GDExtensionObjectPtr)object.opaque, gd_library, (void *)association, gd_association_callbacks());
}
GD_API gd_association_id gd_object_association(gd_object object, bool create) {
    // Without callbacks this is a plain lookup. With them, the engine asks
    // for an association when the object has none, and records whatever it is
    // given, a null one included, as one more entry every time it is asked.
    return (gd_association_id)gde_object_get_instance_binding((GDExtensionObjectPtr)object.opaque, gd_library, create ? gd_association_callbacks() : NULL);
}
GD_API void gd_object_dissociate(gd_object object) {
    gde_object_free_instance_binding((GDExtensionObjectPtr)object.opaque, gd_library);
}

//
// Extension scripts
//

static GDExtensionBool gd_trampoline_script_is_category(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionPropertyInfo *p_class_category) {
    gd_plist one;
    // for the answer: the engine has nothing in it, not even zeroes.
    gd_memset(p_class_category, 0, sizeof *p_class_category);
    return GD_ON(script_is_category)((gd_instance_id)p_instance, gd_plist_wrap(&one, p_class_category));
}
static GDExtensionObjectPtr gd_trampoline_script_get_owner(GDExtensionScriptInstanceDataPtr p_instance) {
    return (GDExtensionObjectPtr)GD_ON(script_get_owner)((gd_instance_id)p_instance).opaque;
}
static void gd_trampoline_script_get_property_state(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionScriptInstancePropertyStateAdd p_add_func, void *p_userdata) {
    gd_script_property_adder add = { (uintptr_t)p_add_func };
    GD_ON(script_get_property_state)((gd_instance_id)p_instance, add, (gd_addr)p_userdata);
    GD_AFTER_CALLBACK();
}
static GDExtensionVariantType gd_trampoline_script_get_property_type(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionBool *r_is_valid) {
    bool valid = false;
    gd_type type = GD_ON(script_get_property_type)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, &valid);
    *r_is_valid = valid;
    return (GDExtensionVariantType)type;
}
static GDExtensionBool gd_trampoline_script_set_fallback(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionConstVariantPtr p_value) {
    const gd_variant *value = (const gd_variant *)p_value;
    GDExtensionBool ok = GD_ON(script_set_fallback)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, GD_PASS_VARIANT(*value));
    GD_AFTER_CALLBACK();
    return ok;
}
static GDExtensionBool gd_trampoline_script_get_fallback(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionVariantPtr r_ret) {
    GDExtensionBool ok = GD_ON(script_get_fallback)((gd_instance_id)p_instance, *(const gd_string_name *)p_name, (gd_variant *)r_ret);
    GD_AFTER_CALLBACK();
    return ok;
}
// The engine wants a script's methods described another way than a class's:
// they are converted, and the list they came from is kept just before them
// until the engine hands them back.
#define GD_MINFO_HEADER ((sizeof(gd_mlist *) + 15) & ~(size_t)15)
static const GDExtensionMethodInfo *gd_trampoline_script_get_method_list(GDExtensionScriptInstanceDataPtr p_instance, uint32_t *r_count) {
    gd_method_list list = GD_ON(script_get_method_list)((gd_instance_id)p_instance);
    gd_mlist *l = gd_mlist_of(list);
    *r_count = 0;
    if (!l) return NULL;
    size_t n = (size_t)l->push;
    uint8_t *block = (uint8_t *)gd_alloc(GD_MINFO_HEADER + (n ? n : 1) * sizeof(GDExtensionMethodInfo));
    *(gd_mlist **)block = l;
    GDExtensionMethodInfo *out = (GDExtensionMethodInfo *)(block + GD_MINFO_HEADER);
    for (size_t i = 0; i < n; i++) {
        const GDExtensionClassMethodInfo *in = &l->info[i];
        out[i].name = in->name;
        out[i].return_value = (in->has_return_value && in->return_value_info) ? *in->return_value_info : gd_nil_property();
        out[i].flags = in->method_flags;
        out[i].id = (int32_t)i;
        out[i].argument_count = in->argument_count;
        out[i].arguments = in->arguments_info;
        out[i].default_argument_count = in->default_argument_count;
        out[i].default_arguments = in->default_arguments;
    }
    *r_count = (uint32_t)n;
    return out;
}
static void gd_trampoline_script_free_method_list(GDExtensionScriptInstanceDataPtr p_instance, const GDExtensionMethodInfo *p_list, uint32_t p_count) {
    (void)p_instance;
    (void)p_count;
    if (!p_list) return;
    uint8_t *block = (uint8_t *)p_list - GD_MINFO_HEADER;
    gd_mlist *l = *(gd_mlist **)block;
    for (int32_t i = 0; l && i < l->push; i++) {
        // the property lists each entry was pushed with go with it: a list's
        // header sits just before its descriptions.
        const GDExtensionClassMethodInfo *in = &l->info[i];
        if (in->return_value_info) gd_release((uint8_t *)in->return_value_info - GD_PLIST_HEADER);
        if (in->arguments_info) gd_release((uint8_t *)in->arguments_info - GD_PLIST_HEADER);
    }
    gd_method_list list = { (uintptr_t)l };
    gd_method_list_free(list);
    gd_release(block);
}
static GDExtensionBool gd_trampoline_script_has_method(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionConstStringNamePtr p_name) {
    return GD_ON(script_has_method)((gd_instance_id)p_instance, *(const gd_string_name *)p_name);
}
static GDExtensionInt gd_trampoline_script_method_argument_count(GDExtensionScriptInstanceDataPtr p_instance, GDExtensionConstStringNamePtr p_name, GDExtensionBool *r_is_valid) {
    int64_t count = GD_ON(script_method_argument_count)((gd_instance_id)p_instance, *(const gd_string_name *)p_name);
    *r_is_valid = count >= 0;
    return count >= 0 ? count : 0;
}
static void gd_trampoline_script_call(GDExtensionScriptInstanceDataPtr p_self, GDExtensionConstStringNamePtr p_method, const GDExtensionConstVariantPtr *p_args, GDExtensionInt p_argument_count, GDExtensionVariantPtr r_return, GDExtensionCallError *r_error) {
    GD_ON(script_call)((gd_instance_id)p_self, *(const gd_string_name *)p_method, p_argument_count, (const gd_variant *const *)p_args, (gd_variant *)r_return, (gd_call_error *)r_error);
    GD_AFTER_CALLBACK();
}
static void gd_trampoline_script_refcount_incremented(GDExtensionScriptInstanceDataPtr p_instance) {
    GD_ON(script_reference)((gd_instance_id)p_instance, true);
}
static GDExtensionBool gd_trampoline_script_refcount_decremented(GDExtensionScriptInstanceDataPtr p_instance) {
    return GD_ON(script_reference)((gd_instance_id)p_instance, false);
}
static GDExtensionObjectPtr gd_trampoline_script_get(GDExtensionScriptInstanceDataPtr p_instance) {
    return (GDExtensionObjectPtr)GD_ON(script_get)((gd_instance_id)p_instance).opaque;
}
static GDExtensionBool gd_trampoline_script_is_placeholder(GDExtensionScriptInstanceDataPtr p_instance) {
    return GD_ON(script_is_placeholder)((gd_instance_id)p_instance);
}
static GDExtensionScriptLanguagePtr gd_trampoline_script_get_language(GDExtensionScriptInstanceDataPtr p_instance) {
    return (GDExtensionScriptLanguagePtr)GD_ON(script_get_language)((gd_instance_id)p_instance).opaque;
}
static void gd_trampoline_script_free(GDExtensionScriptInstanceDataPtr p_instance) {
    GD_ON(instance_free)((gd_instance_id)p_instance);
}

GD_API gd_script_instance gd_script_instance_new(gd_instance_id instance) {
    // The engine keeps the pointer to a script instance's functions.
    static GDExtensionScriptInstanceInfo3 info;
    info.set_func = gd_trampoline_instance_set;
    info.get_func = gd_trampoline_instance_get;
    info.get_property_list_func = gd_trampoline_instance_property_list;
    info.free_property_list_func = gd_trampoline_instance_free_property_list;
    info.get_class_category_func = gd_trampoline_script_is_category;
    info.property_can_revert_func = gd_trampoline_instance_property_has_default;
    info.property_get_revert_func = gd_trampoline_instance_property_get_default;
    info.get_owner_func = gd_trampoline_script_get_owner;
    info.get_property_state_func = gd_trampoline_script_get_property_state;
    info.get_method_list_func = gd_trampoline_script_get_method_list;
    info.free_method_list_func = gd_trampoline_script_free_method_list;
    info.get_property_type_func = gd_trampoline_script_get_property_type;
    info.validate_property_func = gd_trampoline_instance_property_validation;
    info.has_method_func = gd_trampoline_script_has_method;
    info.get_method_argument_count_func = gd_trampoline_script_method_argument_count;
    info.call_func = gd_trampoline_script_call;
    info.notification_func = gd_trampoline_instance_notification;
    info.to_string_func = gd_trampoline_instance_to_string;
    info.refcount_incremented_func = gd_trampoline_script_refcount_incremented;
    info.refcount_decremented_func = gd_trampoline_script_refcount_decremented;
    info.get_script_func = gd_trampoline_script_get;
    info.is_placeholder_func = gd_trampoline_script_is_placeholder;
    info.set_fallback_func = gd_trampoline_script_set_fallback;
    info.get_fallback_func = gd_trampoline_script_get_fallback;
    info.get_language_func = gd_trampoline_script_get_language;
    info.free_func = gd_trampoline_script_free;
    gd_script_instance made = { (uintptr_t)gde_script_instance_create3(&info, (GDExtensionScriptInstanceDataPtr)instance) };
    return made;
}
GD_API gd_script_instance gd_script_placeholder_new(gd_object language, gd_object script, gd_object owner) {
    gd_script_instance made = { (uintptr_t)gde_placeholder_script_instance_create((GDExtensionObjectPtr)language.opaque, (GDExtensionObjectPtr)script.opaque, (GDExtensionObjectPtr)owner.opaque) };
    return made;
}
GD_API void gd_script_placeholder_update(gd_script_instance placeholder, gd_array properties, gd_dictionary values) {
    gde_placeholder_script_instance_update((GDExtensionScriptInstancePtr)placeholder.opaque, (GDExtensionConstTypePtr)&properties, (GDExtensionConstTypePtr)&values);
}

GD_API void gd_object_set_script_instance(gd_object object, gd_script_instance instance) {
    gde_object_set_script_instance((GDExtensionObjectPtr)object.opaque, (GDExtensionScriptInstanceDataPtr)instance.opaque);
}
GD_API gd_instance_id gd_object_get_script_instance(gd_object object, gd_object language) {
    return (gd_instance_id)gde_object_get_script_instance((GDExtensionConstObjectPtr)object.opaque, (GDExtensionObjectPtr)language.opaque);
}
GD_API bool gd_object_has_script_method(gd_object object, gd_string_name method) {
    return gde_object_has_script_method((GDExtensionConstObjectPtr)object.opaque, (GDExtensionConstStringNamePtr)&method);
}
GD_API void gd_object_call_script_method(gd_object object, gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err) {
    gd_call_error ignored;
    gd_variants frame;
    gd_variants_make(&frame, arg_count, args);
    gde_object_call_script_method((GDExtensionObjectPtr)object.opaque, (GDExtensionConstStringNamePtr)&method, (const GDExtensionConstVariantPtr *)frame.points, arg_count,
        (GDExtensionUninitializedVariantPtr)result, (GDExtensionCallError *)(err ? err : &ignored));
    gd_variants_done(&frame);
}

GD_API void gd_script_property_add(gd_script_property_adder add, gd_addr userdata, gd_string_name name, GD_VARIANT(value)) {
    gd_variant val = GD_TAKE_VARIANT(value);
    ((GDExtensionScriptInstancePropertyStateAdd)add.opaque)((GDExtensionConstStringNamePtr)&name, (GDExtensionConstVariantPtr)&val, (void *)userdata);
}

//
// Editor
//

GD_API void gd_editor_add_documentation(const char *xml, int64_t len) {
    if (!xml || len <= 0 || !gde_editor_help_load_xml_from_utf8_chars_and_len) return;
    gde_editor_help_load_xml_from_utf8_chars_and_len(xml, len);
}
GD_API void gd_editor_add_plugin(gd_string_name class_name) {
    gde_editor_add_plugin((GDExtensionConstStringNamePtr)&class_name);
}
GD_API void gd_editor_remove_plugin(gd_string_name class_name) {
    gde_editor_remove_plugin((GDExtensionConstStringNamePtr)&class_name);
}

//
// Shortcuts
//

GD_API void gd_file_access_write(gd_object file, const char *buf, int64_t len) {
    if (len <= 0) return;
    gde_file_access_store_buffer((GDExtensionObjectPtr)file.opaque, (const uint8_t *)buf, (uint64_t)len);
}
GD_API int64_t gd_file_access_read(gd_object file, char *buf, int64_t cap) {
    if (cap <= 0) return 0;
    return (int64_t)gde_file_access_get_buffer((GDExtensionConstObjectPtr)file.opaque, (uint8_t *)buf, (uint64_t)cap);
}
GD_API gd_addr gd_image_data(gd_object image) {
    return (gd_addr)gde_image_ptr((GDExtensionObjectPtr)image.opaque);
}
GD_API gd_addr gd_image_edit(gd_object image) {
    return (gd_addr)gde_image_ptrw((GDExtensionObjectPtr)image.opaque);
}
GD_API uint8_t gd_image_byte(gd_object image, int64_t offset) {
    const uint8_t *data = gde_image_ptr((GDExtensionObjectPtr)image.opaque);
    return data ? data[offset] : 0;
}
GD_API int64_t gd_xml_parser_load(gd_object parser, const char *buf, int64_t len) {
    return gde_xml_parser_open_buffer((GDExtensionObjectPtr)parser.opaque, (const uint8_t *)buf, len > 0 ? (size_t)len : 0);
}

static void gd_trampoline_task(void *p_userdata) {
    GD_ON(task)((gd_task_id)p_userdata);
}
static void gd_trampoline_group_task(void *p_userdata, uint32_t p_index) {
    GD_ON(group_task)((gd_task_id)p_userdata, p_index);
}

GD_API void gd_worker_thread_pool_add_task(gd_object pool, gd_task_id task, bool high_priority, gd_string description) {
    gde_worker_thread_pool_add_native_task((GDExtensionObjectPtr)pool.opaque, gd_trampoline_task, (void *)task, high_priority, (GDExtensionConstStringPtr)&description);
}
GD_API void gd_worker_thread_pool_add_group_task(gd_object pool, gd_task_id task, int32_t elements, int32_t tasks, bool high_priority, gd_string description) {
    gde_worker_thread_pool_add_native_group_task((GDExtensionObjectPtr)pool.opaque, gd_trampoline_group_task, (void *)task, elements, tasks, high_priority, (GDExtensionConstStringPtr)&description);
}

#if defined(__cplusplus)
}
#endif

#endif // !GD_CGO || GD_CGO_UNIT
