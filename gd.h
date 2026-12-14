// gd.h is the C interface between the Godot engine and a language runtime
// that extends it. The engine side implements the gd_* functions (on top of
// GDExtension); the extension side implements the gd_on_* callbacks.
//
// The header is written to be read: by people, and by whoever writes the
// adapter that binds it for a given language and platform. Nothing in it is
// specific to one language.
//
// # Conventions
//
// Names. Everything is prefixed gd_ (GD_ for macros). Functions are named
// gd_<subject>_<verb>. Callbacks are named gd_on_<subject>_<event>.
//
// Parameters. In order: the receiver, what selects the operation, the
// inputs, then the outputs (result, then any error or validity flag).
//
// Ownership. Arguments are borrowed: the callee neither keeps nor frees
// them. Results that hold a reference are owned by the caller, who must free
// them (gd_builtin_free, gd_variant_free); these are marked GD_OWNED. The
// exceptions are stated on the function. gd_object is never reference
// counted by this interface: see the Objects section.
//
// Memory. A C pointer parameter (T *) points into the caller's memory, and
// only for the duration of the call. Where the extension does not share the
// engine's address space (WebAssembly), its adapter has to bounce these
// through engine memory. A gd_addr is an address in the engine's memory,
// which the extension may be unable to dereference: gd_memory_load_* and
// gd_memory_store_* always can.
//
// Variants by value. A variant argument is passed as its words, declared
// with GD_VARIANT(name), so that it travels in registers and never needs
// memory the other side can see. The same goes for GD_CALLABLE and
// GD_PACKED. GD_PASS_* and GD_TAKE_* convert to and from the structs.
//
// Shapes. Functions that take `gd_shape shape, const void *args` receive
// their arguments packed one after another, each at its natural alignment,
// in a single block of memory. The shape says how to unpack it: see
// gd_shape.
//
// Ordering. Calls take effect in the order they are made. An adapter may
// hold back the calls marked GD_BUFFERED and deliver them later in a batch,
// so long as every call that is not marked GD_PURE first delivers what was
// held back. GD_PURE calls neither observe nor change anything a held-back
// call can touch, and may be made at any time.
//
// Threads. Unless a function says otherwise, it must be called on the
// engine's main thread, or on an engine thread from inside a callback.

#ifndef GD_H
#define GD_H

#include <stdbool.h>
#include <stdint.h>

#if defined(__cplusplus)
extern "C" {
#endif

// GD_API is the linkage of every function declared here. It is empty
// unless a build defines it: as static, when the implementation is compiled
// into the same translation unit as its only caller, or as an export
// attribute.
#ifndef GD_API
#define GD_API
#endif
// GD_OWNED marks a result the caller must free.
#define GD_OWNED
// GD_PURE marks a call that is independent of every buffered call.
#define GD_PURE
// GD_BUFFERED marks a call an adapter may hold back and deliver in a batch.
#define GD_BUFFERED

#if defined(__cplusplus)
#define GD_STATIC_ASSERT(cond, msg) static_assert(cond, msg)
#else
#define GD_STATIC_ASSERT(cond, msg) _Static_assert(cond, msg)
#endif

//
// Values
//

// gd_float is the engine's real_t: double when the engine is built with
// precision=double (define GD_PRECISION_DOUBLE to match), otherwise float.
#if defined(GD_PRECISION_DOUBLE)
typedef double gd_float;
#define GD_VARIANT_WORDS 5
#else
typedef float gd_float;
#define GD_VARIANT_WORDS 3
#endif

// gd_addr is an address in the engine's memory.
typedef uintptr_t gd_addr;

// gd_type identifies a variant type, with the values of Variant.Type.
typedef uint32_t gd_type;
#define GD_TYPE_NIL                  0
#define GD_TYPE_BOOL                 1
#define GD_TYPE_INT                  2
#define GD_TYPE_FLOAT                3
#define GD_TYPE_STRING               4
#define GD_TYPE_VECTOR2              5
#define GD_TYPE_VECTOR2I             6
#define GD_TYPE_RECT2                7
#define GD_TYPE_RECT2I               8
#define GD_TYPE_VECTOR3              9
#define GD_TYPE_VECTOR3I             10
#define GD_TYPE_TRANSFORM2D          11
#define GD_TYPE_VECTOR4              12
#define GD_TYPE_VECTOR4I             13
#define GD_TYPE_PLANE                14
#define GD_TYPE_QUATERNION           15
#define GD_TYPE_AABB                 16
#define GD_TYPE_BASIS                17
#define GD_TYPE_TRANSFORM3D          18
#define GD_TYPE_PROJECTION           19
#define GD_TYPE_COLOR                20
#define GD_TYPE_STRING_NAME          21
#define GD_TYPE_NODE_PATH            22
#define GD_TYPE_RID                  23
#define GD_TYPE_OBJECT               24
#define GD_TYPE_CALLABLE             25
#define GD_TYPE_SIGNAL               26
#define GD_TYPE_DICTIONARY           27
#define GD_TYPE_ARRAY                28
#define GD_TYPE_PACKED_BYTE_ARRAY    29
#define GD_TYPE_PACKED_INT32_ARRAY   30
#define GD_TYPE_PACKED_INT64_ARRAY   31
#define GD_TYPE_PACKED_FLOAT32_ARRAY 32
#define GD_TYPE_PACKED_FLOAT64_ARRAY 33
#define GD_TYPE_PACKED_STRING_ARRAY  34
#define GD_TYPE_PACKED_VECTOR2_ARRAY 35
#define GD_TYPE_PACKED_VECTOR3_ARRAY 36
#define GD_TYPE_PACKED_COLOR_ARRAY   37
#define GD_TYPE_PACKED_VECTOR4_ARRAY 38
// gd_operator identifies a variant operator, with the values of Variant.Operator.
typedef uint32_t gd_operator;

// gd_variant can hold a value of any gd_type.
typedef struct { uint64_t word[GD_VARIANT_WORDS]; } gd_variant;

// gd_string is a reference to a copy-on-write UTF-32 string.
typedef struct { uintptr_t opaque; } gd_string;
// gd_string_name is a reference to an interned string.
typedef struct { uintptr_t opaque; } gd_string_name;
// gd_node_path is a reference to a parsed path to a node.
typedef struct { uintptr_t opaque; } gd_node_path;
// gd_array is a reference to a shared array of variants.
typedef struct { uintptr_t opaque; } gd_array;
// gd_dictionary is a reference to a shared map of variants to variants.
typedef struct { uintptr_t opaque; } gd_dictionary;
// gd_packed_array is a reference to a copy-on-write array of one element type.
typedef struct { uintptr_t opaque[2]; } gd_packed_array;
// gd_callable is a reference to something that can be called.
typedef struct { uint64_t opaque[2]; } gd_callable;
// gd_signal identifies a signal of an object.
typedef struct { uint64_t opaque[2]; } gd_signal;
// gd_object points to an instance of an engine class, null when opaque is 0.
typedef struct { uintptr_t opaque; } gd_object;
// gd_rid identifies a resource held by one of the engine's servers.
typedef uint64_t gd_rid;

typedef struct { gd_float x, y; } gd_vector2;
typedef struct { int32_t x, y; } gd_vector2i;
typedef struct { gd_float x, y, z; } gd_vector3;
typedef struct { int32_t x, y, z; } gd_vector3i;
typedef struct { gd_float x, y, z, w; } gd_vector4;
typedef struct { int32_t x, y, z, w; } gd_vector4i;
typedef struct { gd_vector2 position, size; } gd_rect2;
typedef struct { gd_vector2i position, size; } gd_rect2i;
typedef struct { gd_vector2 x, y, origin; } gd_transform2d;
typedef struct { gd_vector3 normal; gd_float d; } gd_plane;
typedef struct { gd_float x, y, z, w; } gd_quaternion;
typedef struct { gd_vector3 position, size; } gd_aabb;
typedef struct { gd_vector3 rows[3]; } gd_basis;
typedef struct { gd_basis basis; gd_vector3 origin; } gd_transform3d;
typedef struct { gd_vector4 columns[4]; } gd_projection;
// gd_color is four 32-bit floats whatever the engine's precision.
typedef struct { float r, g, b, a; } gd_color;

// GD_VARIANT declares a variant parameter passed by value, as its words.
#if GD_VARIANT_WORDS == 3
#define GD_VARIANT(name) uint64_t name##_0, uint64_t name##_1, uint64_t name##_2
#define GD_PASS_VARIANT(v) (v).word[0], (v).word[1], (v).word[2]
#define GD_TAKE_VARIANT(name) { { name##_0, name##_1, name##_2 } }
#else
#define GD_VARIANT(name) uint64_t name##_0, uint64_t name##_1, uint64_t name##_2, uint64_t name##_3, uint64_t name##_4
#define GD_PASS_VARIANT(v) (v).word[0], (v).word[1], (v).word[2], (v).word[3], (v).word[4]
#define GD_TAKE_VARIANT(name) { { name##_0, name##_1, name##_2, name##_3, name##_4 } }
#endif
// GD_CALLABLE declares a callable parameter passed by value, as its words.
#define GD_CALLABLE(name) uint64_t name##_0, uint64_t name##_1
#define GD_PASS_CALLABLE(c) (c).opaque[0], (c).opaque[1]
#define GD_TAKE_CALLABLE(name) { { name##_0, name##_1 } }
// GD_PACKED declares a packed array parameter passed by value, as its words.
#define GD_PACKED(name) uintptr_t name##_0, uintptr_t name##_1
#define GD_PASS_PACKED(p) (p).opaque[0], (p).opaque[1]
#define GD_TAKE_PACKED(name) { { name##_0, name##_1 } }

//
// Shapes
//

// gd_shape describes the layout of a result and of up to 15 packed
// arguments, four bits each. The lowest four bits are the result (GD_BYTES_0
// for none). If the function takes a `self` pointer, the next four bits
// describe what it points to. The arguments follow in order, and the first
// GD_BYTES_0 ends them. Each argument sits in the args block at the next
// offset that satisfies its alignment, which is no more than 4 bytes on a
// 32-bit machine (x86 and arm, not the web).
typedef uint64_t gd_shape;

#define GD_BYTES_0   0 // nothing
#define GD_BYTES_1x1 1 // 1 byte, alignment 1
#define GD_BYTES_2x1 2 // 2 bytes, alignment 2
#define GD_BYTES_4x1 3 // 4 bytes, alignment 4
#define GD_BYTES_8x1 4 // 8 bytes, alignment 8
#define GD_BYTES_4x2 5 // 8 bytes, alignment 4
#define GD_BYTES_4x3 6 // 12 bytes, alignment 4
#define GD_BYTES_8x2 7 // 16 bytes, alignment 8
#define GD_BYTES_4x4 8 // 16 bytes, alignment 4
#define GD_BYTES_8x3 9 // 24 bytes, alignment 8
#if defined(GD_PRECISION_DOUBLE)
#define GD_BYTES_8x4  10 // 32 bytes, alignment 8
#define GD_BYTES_8x5  11 // 40 bytes, alignment 8
#define GD_BYTES_8x6  12 // 48 bytes, alignment 8
#define GD_BYTES_8x9  13 // 72 bytes, alignment 8
#define GD_BYTES_8x12 14 // 96 bytes, alignment 8
#define GD_BYTES_8x16 15 // 128 bytes, alignment 8
#else
#define GD_BYTES_4x6  10 // 24 bytes, alignment 4
#define GD_BYTES_4x9  11 // 36 bytes, alignment 4
#define GD_BYTES_4x12 12 // 48 bytes, alignment 4
#define GD_BYTES_4x16 13 // 64 bytes, alignment 4
#endif

// The shape of each variant type, as it is packed. A bool is one byte, an
// int is an int64_t and a float is a double, whatever the engine's precision.
#define GD_SHAPE_BOOL     GD_BYTES_1x1
#define GD_SHAPE_INT      GD_BYTES_8x1
#define GD_SHAPE_FLOAT    GD_BYTES_8x1
#define GD_SHAPE_VECTOR2I GD_BYTES_4x2
#define GD_SHAPE_VECTOR3I GD_BYTES_4x3
#define GD_SHAPE_VECTOR4I GD_BYTES_4x4
#define GD_SHAPE_RECT2I   GD_BYTES_4x4
#define GD_SHAPE_COLOR    GD_BYTES_4x4
#define GD_SHAPE_RID      GD_BYTES_8x1
#define GD_SHAPE_CALLABLE GD_BYTES_8x2
#define GD_SHAPE_SIGNAL   GD_BYTES_8x2
#if UINTPTR_MAX > 0xFFFFFFFFu
#define GD_SHAPE_POINTER      GD_BYTES_8x1
#define GD_SHAPE_PACKED_ARRAY GD_BYTES_8x2
#else
#define GD_SHAPE_POINTER      GD_BYTES_4x1
#define GD_SHAPE_PACKED_ARRAY GD_BYTES_4x2
#endif
#define GD_SHAPE_STRING      GD_SHAPE_POINTER
#define GD_SHAPE_STRING_NAME GD_SHAPE_POINTER
#define GD_SHAPE_NODE_PATH   GD_SHAPE_POINTER
#define GD_SHAPE_OBJECT      GD_SHAPE_POINTER
#define GD_SHAPE_ARRAY       GD_SHAPE_POINTER
#define GD_SHAPE_DICTIONARY  GD_SHAPE_POINTER
#if defined(GD_PRECISION_DOUBLE)
#define GD_SHAPE_VARIANT     GD_BYTES_8x5
#define GD_SHAPE_VECTOR2     GD_BYTES_8x2
#define GD_SHAPE_VECTOR3     GD_BYTES_8x3
#define GD_SHAPE_VECTOR4     GD_BYTES_8x4
#define GD_SHAPE_RECT2       GD_BYTES_8x4
#define GD_SHAPE_TRANSFORM2D GD_BYTES_8x6
#define GD_SHAPE_PLANE       GD_BYTES_8x4
#define GD_SHAPE_QUATERNION  GD_BYTES_8x4
#define GD_SHAPE_AABB        GD_BYTES_8x6
#define GD_SHAPE_BASIS       GD_BYTES_8x9
#define GD_SHAPE_TRANSFORM3D GD_BYTES_8x12
#define GD_SHAPE_PROJECTION  GD_BYTES_8x16
#else
#define GD_SHAPE_VARIANT     GD_BYTES_8x3
#define GD_SHAPE_VECTOR2     GD_BYTES_4x2
#define GD_SHAPE_VECTOR3     GD_BYTES_4x3
#define GD_SHAPE_VECTOR4     GD_BYTES_4x4
#define GD_SHAPE_RECT2       GD_BYTES_4x4
#define GD_SHAPE_TRANSFORM2D GD_BYTES_4x6
#define GD_SHAPE_PLANE       GD_BYTES_4x4
#define GD_SHAPE_QUATERNION  GD_BYTES_4x4
#define GD_SHAPE_AABB        GD_BYTES_4x6
#define GD_SHAPE_BASIS       GD_BYTES_4x9
#define GD_SHAPE_TRANSFORM3D GD_BYTES_4x12
#define GD_SHAPE_PROJECTION  GD_BYTES_4x16
#endif

// The structs above must have the sizes their shapes promise.
GD_STATIC_ASSERT(sizeof(gd_variant) == 8 * GD_VARIANT_WORDS, "gd_variant");
GD_STATIC_ASSERT(sizeof(gd_vector2) == 2 * sizeof(gd_float), "gd_vector2");
GD_STATIC_ASSERT(sizeof(gd_vector3) == 3 * sizeof(gd_float), "gd_vector3");
GD_STATIC_ASSERT(sizeof(gd_vector4) == 4 * sizeof(gd_float), "gd_vector4");
GD_STATIC_ASSERT(sizeof(gd_rect2) == 4 * sizeof(gd_float), "gd_rect2");
GD_STATIC_ASSERT(sizeof(gd_transform2d) == 6 * sizeof(gd_float), "gd_transform2d");
GD_STATIC_ASSERT(sizeof(gd_plane) == 4 * sizeof(gd_float), "gd_plane");
GD_STATIC_ASSERT(sizeof(gd_quaternion) == 4 * sizeof(gd_float), "gd_quaternion");
GD_STATIC_ASSERT(sizeof(gd_aabb) == 6 * sizeof(gd_float), "gd_aabb");
GD_STATIC_ASSERT(sizeof(gd_basis) == 9 * sizeof(gd_float), "gd_basis");
GD_STATIC_ASSERT(sizeof(gd_transform3d) == 12 * sizeof(gd_float), "gd_transform3d");
GD_STATIC_ASSERT(sizeof(gd_projection) == 16 * sizeof(gd_float), "gd_projection");
GD_STATIC_ASSERT(sizeof(gd_color) == 16, "gd_color");
GD_STATIC_ASSERT(sizeof(gd_vector2i) == 8 && sizeof(gd_vector3i) == 12 && sizeof(gd_vector4i) == 16 && sizeof(gd_rect2i) == 16, "integer vectors");
GD_STATIC_ASSERT(sizeof(gd_callable) == 16 && sizeof(gd_signal) == 16, "gd_callable, gd_signal");
GD_STATIC_ASSERT(sizeof(gd_packed_array) == 2 * sizeof(uintptr_t), "gd_packed_array");

//
// Errors
//

// gd_call_error reports why a call that takes variants could not be made.
// code is GD_CALL_OK when it was.
typedef struct { uint32_t code; int32_t argument; int32_t expected; } gd_call_error;

#define GD_CALL_OK                     0
#define GD_CALL_INVALID_METHOD         1
#define GD_CALL_INVALID_ARGUMENT       2 // argument is its index, expected its gd_type
#define GD_CALL_TOO_MANY_ARGUMENTS     3 // expected is the number wanted
#define GD_CALL_TOO_FEW_ARGUMENTS      4 // expected is the number wanted
#define GD_CALL_INSTANCE_IS_NULL       5
#define GD_CALL_METHOD_NOT_CONST       6

//
// Engine
//

// gd_extension_init is the GDExtension entry point: an extension's
// entry_symbol resolves to it, with GDExtension's own argument types.
GD_API uint8_t gd_extension_init(void *get_proc_address, void *library, void *initialization);

// gd_version_major returns the engine's major version, the 4 of 4.7.1.
GD_API GD_PURE uint32_t gd_version_major(void);
// gd_version_minor returns the engine's minor version, the 7 of 4.7.1.
GD_API GD_PURE uint32_t gd_version_minor(void);
// gd_version_patch returns the engine's patch version, the 1 of 4.7.1.
GD_API GD_PURE uint32_t gd_version_patch(void);
// gd_version_hex returns the version as 0xMMmmpp.
GD_API GD_PURE uint32_t gd_version_hex(void);
// gd_version_timestamp returns when the engine was built, in Unix seconds.
GD_API GD_PURE uint64_t gd_version_timestamp(void);
// gd_version_string returns the full version, such as "Godot Engine v4.7.1.stable.official".
GD_API GD_PURE GD_OWNED gd_string gd_version_string(void);
// gd_version_status returns the release status, such as "stable" or "beta1".
GD_API GD_PURE GD_OWNED gd_string gd_version_status(void);
// gd_version_build returns the build name, such as "official".
GD_API GD_PURE GD_OWNED gd_string gd_version_build(void);
// gd_version_hash returns the hash of the commit the engine was built from.
GD_API GD_PURE GD_OWNED gd_string gd_version_hash(void);

// gd_library_location returns the path of the extension's library.
GD_API GD_PURE GD_OWNED gd_string gd_library_location(void);

// gd_thread_is_main reports whether the caller is on the engine's main
// thread. It may be called from any thread.
GD_API GD_PURE bool gd_thread_is_main(void);

//
// Logging
//

typedef uint32_t gd_log_level;
#define GD_LOG_ERROR        0
#define GD_LOG_WARNING      1
#define GD_LOG_SCRIPT_ERROR 2 // an error in a script, not in the engine or the extension

// gd_log reports an error or a warning the way the engine reports its own.
// text is the message and code the condition that failed; func, file and
// line say where. None of the strings need a terminator. With notify_editor
// the editor shows it as a notification too. It may be called from any thread.
GD_API void gd_log(gd_log_level level,
    const char *text, int64_t text_len,
    const char *code, int64_t code_len,
    const char *func, int64_t func_len,
    const char *file, int64_t file_len,
    int32_t line, bool notify_editor);

//
// Engine memory
//

// gd_memory_alloc allocates size bytes with the engine's allocator. With
// padded, the engine keeps its own bookkeeping in the 8 bytes or more before
// the address it returns, as it does for memory it will later resize or
// free itself. An allocation is resized and freed with the same padded.
GD_API GD_PURE gd_addr gd_memory_alloc(int64_t size, bool padded);
// gd_memory_resize resizes an allocation, keeping its contents. The
// allocation may move: addr is no longer valid.
GD_API GD_PURE gd_addr gd_memory_resize(gd_addr addr, int64_t size, bool padded);
// gd_memory_free releases an allocation.
GD_API GD_PURE void gd_memory_free(gd_addr addr, bool padded);
// gd_memory_clear zeroes size bytes.
GD_API GD_PURE void gd_memory_clear(gd_addr addr, int64_t size);
// gd_memory_sizeof returns the size of one of the engine's native structs
// (such as "ObjectID" or "AudioFrame"), 0 if there is none of that name.
GD_API GD_PURE int64_t gd_memory_sizeof(gd_string_name native_struct);

// gd_memory_load_u8 reads one byte.
GD_API GD_PURE uint8_t gd_memory_load_u8(gd_addr addr);
// gd_memory_load_u16 reads two bytes.
GD_API GD_PURE uint16_t gd_memory_load_u16(gd_addr addr);
// gd_memory_load_u32 reads four bytes.
GD_API GD_PURE uint32_t gd_memory_load_u32(gd_addr addr);
// gd_memory_load_u64 reads eight bytes.
GD_API GD_PURE uint64_t gd_memory_load_u64(gd_addr addr);

// gd_memory_store_u8 writes one byte.
GD_API GD_PURE void gd_memory_store_u8(gd_addr addr, uint8_t value);
// gd_memory_store_u16 writes two bytes.
GD_API GD_PURE void gd_memory_store_u16(gd_addr addr, uint16_t value);
// gd_memory_store_u32 writes four bytes.
GD_API GD_PURE void gd_memory_store_u32(gd_addr addr, uint32_t value);
// gd_memory_store_u64 writes eight bytes.
GD_API GD_PURE void gd_memory_store_u64(gd_addr addr, uint64_t value);
// gd_memory_store_128 writes 16 bytes in one call.
GD_API GD_PURE void gd_memory_store_128(gd_addr addr, uint64_t a, uint64_t b);
// gd_memory_store_256 writes 32 bytes in one call.
GD_API GD_PURE void gd_memory_store_256(gd_addr addr, uint64_t a, uint64_t b, uint64_t c, uint64_t d);
// gd_memory_store_512 writes 64 bytes in one call.
GD_API GD_PURE void gd_memory_store_512(gd_addr addr, uint64_t a, uint64_t b, uint64_t c, uint64_t d, uint64_t e, uint64_t f, uint64_t g, uint64_t h);

//
// Strings
//

// gd_encoding names a text encoding. For UTF-16 and UTF-32 lengths are
// still in bytes, and the byte order is the platform's. GD_UTF16_LE and
// GD_UTF16_BE say what to assume when decoding text that has no byte order
// mark; encoding with them writes the platform's order.
typedef uint32_t gd_encoding;
#define GD_LATIN1   0
#define GD_UTF8     1
#define GD_UTF16    2
#define GD_UTF16_LE 3
#define GD_UTF16_BE 4
#define GD_UTF32    5
#define GD_WIDE     6 // wchar_t

// gd_string_decode returns a new string from len bytes of encoded text.
GD_API GD_PURE GD_OWNED gd_string gd_string_decode(gd_encoding encoding, const char *text, int64_t len);
// gd_string_encode writes the string to buf in the given encoding, up to
// cap bytes and without a terminator. It returns the number of bytes the
// whole string needs, which may be more than cap.
GD_API GD_PURE int64_t gd_string_encode(gd_encoding encoding, gd_string s, char *buf, int64_t cap);
// gd_string_intern returns the string name for len bytes of encoded text.
// The encoding must be GD_LATIN1 or GD_UTF8.
GD_API GD_PURE GD_OWNED gd_string_name gd_string_intern(gd_encoding encoding, const char *text, int64_t len);

// gd_string_at returns the code point at index, which must be in range.
GD_API GD_PURE int32_t gd_string_at(gd_string s, int64_t index);
// gd_string_data returns the address of the string's code points, 0 for an
// empty string. They are read-only, and stay where they are until s is
// modified or freed.
GD_API GD_PURE gd_addr gd_string_data(gd_string s);
// gd_string_edit returns the address of the code point at index, for
// writing. The string is first made the only owner of its buffer, which
// can replace the reference: s is updated in place.
GD_API gd_addr gd_string_edit(gd_string *s, int64_t index);

// gd_string_resize sets the string's length in code points, including its
// terminator. It consumes s and returns the string to use in its place.
GD_API GD_OWNED gd_string gd_string_resize(gd_string s, int64_t size);
// gd_string_append appends other to s. It consumes s and returns the
// string to use in its place.
GD_API GD_OWNED gd_string gd_string_append(gd_string s, gd_string other);
// gd_string_append_rune appends one code point to s. It consumes s and
// returns the string to use in its place.
GD_API GD_OWNED gd_string gd_string_append_rune(gd_string s, int32_t rune);

//
// Variants
//

// gd_variant_nil sets result to the nil variant. Nil needs no freeing.
GD_API GD_PURE void gd_variant_nil(gd_variant *result);
// gd_variant_type returns the type of the value the variant holds.
GD_API GD_PURE gd_type gd_variant_type(GD_VARIANT(v));
// gd_variant_copy sets result to a new reference to the variant's value.
// With deep, arrays and dictionaries are duplicated, all the way down.
GD_API void gd_variant_copy(GD_VARIANT(v), bool deep, GD_OWNED gd_variant *result);
// gd_variant_free releases the variant's reference to its value.
GD_API void gd_variant_free(GD_VARIANT(v));

// gd_variant_from sets result to a variant holding the value of the given
// type that value points to (a gd_vector2, a gd_string and so on). It takes
// its own reference: the caller still owns what value points to.
GD_API void gd_variant_from(gd_type type, const void *value, GD_OWNED gd_variant *result);
// gd_variant_into converts the variant to the given type and stores the
// value in result, which the caller then owns.
GD_API void gd_variant_into(gd_type type, GD_VARIANT(v), GD_OWNED void *result);
// gd_variant_data returns the address of the value inside a variant of the
// given type, for types whose value the variant keeps outside itself (such
// as gd_transform3d, gd_projection and the packed arrays). For a type whose
// value is in the variant's own words the address is of no use: it is of a
// copy that is gone when the call returns.
GD_API gd_addr gd_variant_data(gd_type type, GD_VARIANT(v));
// gd_variant_object_id returns the instance ID of the object the variant
// refers to, 0 if it holds no object. The object need not still exist.
GD_API GD_PURE uint64_t gd_variant_object_id(GD_VARIANT(v));

// gd_variant_bool reports whether the value counts as true.
GD_API bool gd_variant_bool(GD_VARIANT(v));
// gd_variant_text returns the value as text.
GD_API GD_OWNED gd_string gd_variant_text(GD_VARIANT(v));
// gd_variant_hash returns a hash of the value. Arrays and dictionaries are
// hashed recursively, with recursion_count the depth already reached (0).
GD_API int64_t gd_variant_hash(GD_VARIANT(v), int64_t recursion_count);

// gd_variant_call calls a method of the value by name.
GD_API void gd_variant_call(GD_VARIANT(v), gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err);
// gd_variant_evaluate applies an operator to a and b (b is ignored by the
// unary operators). It reports whether the operator applies to them.
GD_API bool gd_variant_evaluate(gd_operator op, GD_VARIANT(a), GD_VARIANT(b), GD_OWNED gd_variant *result);
// gd_variant_has_method reports whether the value has a method of that name.
GD_API bool gd_variant_has_method(GD_VARIANT(v), gd_string_name method);
// gd_variant_hash_compare reports whether two values are equal the way
// dictionary keys are: NaN equals NaN, and arrays compare by content.
GD_API bool gd_variant_hash_compare(GD_VARIANT(a), GD_VARIANT(b));

// gd_variant_get gets what `v[key]` does in a script: a member by name, an
// element by index or a value by key, whichever the types call for. It
// reports whether that is possible; if not, result is nil.
GD_API bool gd_variant_get(GD_VARIANT(v), GD_VARIANT(key), GD_OWNED gd_variant *result);
// gd_variant_set sets what `v[key] = value` does in a script. It reports
// whether that is possible. Like the setters below, it takes the variant
// where it is: a variant that holds its value itself (a vector, say, where
// an array or an object is a reference) is changed in place.
GD_API bool gd_variant_set(gd_variant *v, GD_VARIANT(key), GD_VARIANT(value));

// gd_variant_get_named gets a property or member by name. It reports
// whether there is one; if not, result is nil.
GD_API bool gd_variant_get_named(GD_VARIANT(v), gd_string_name name, GD_OWNED gd_variant *result);
// gd_variant_set_named sets a property or member by name. It reports
// whether there is one that accepts the value.
GD_API bool gd_variant_set_named(gd_variant *v, gd_string_name name, GD_VARIANT(value));
// gd_variant_get_keyed gets the value under a key. It reports whether the
// variant can be keyed that way; if not, result is nil.
GD_API bool gd_variant_get_keyed(GD_VARIANT(v), GD_VARIANT(key), GD_OWNED gd_variant *result);
// gd_variant_set_keyed sets the value under a key. It reports whether the
// variant can be keyed that way.
GD_API bool gd_variant_set_keyed(gd_variant *v, GD_VARIANT(key), GD_VARIANT(value));
// gd_variant_has_key reports whether the variant has a value under the
// key. valid is set if the variant can be keyed that way at all.
GD_API bool gd_variant_has_key(GD_VARIANT(v), GD_VARIANT(key), bool *valid);
// gd_variant_get_indexed gets the value at an integer index. It reports
// whether the variant can be indexed; out_of_bounds is set if it can but
// the index is past its end. In either failure result is nil.
GD_API bool gd_variant_get_indexed(GD_VARIANT(v), int64_t index, GD_OWNED gd_variant *result, bool *out_of_bounds);
// gd_variant_set_indexed sets the value at an integer index. It reports
// whether the variant can be indexed and accepts the value; out_of_bounds
// is set if it can but the index is past its end.
GD_API bool gd_variant_set_indexed(gd_variant *v, int64_t index, GD_VARIANT(value), bool *out_of_bounds);

// gd_variant_iter_init starts iterating the variant, as `for x in v` does.
// It sets iter to the iterator's state (which the caller owns) and reports
// whether there is a first element.
GD_API bool gd_variant_iter_init(GD_VARIANT(v), GD_OWNED gd_variant *iter);
// gd_variant_iter_next advances iter, in place, and reports whether there
// is another element.
GD_API bool gd_variant_iter_next(GD_VARIANT(v), gd_variant *iter);
// gd_variant_iter_get gets the element iter is at. It reports whether iter
// is valid for the variant.
GD_API bool gd_variant_iter_get(GD_VARIANT(v), GD_VARIANT(iter), GD_OWNED gd_variant *result);

//
// Variant types
//

// gd_type_name returns the name of a variant type, such as "Vector2".
GD_API GD_PURE GD_OWNED gd_string gd_type_name(gd_type type);
// gd_type_find returns the variant type of that name, GD_TYPE_NIL if there
// is none.
GD_API GD_PURE gd_type gd_type_find(gd_string name);
// gd_type_convertible reports whether a value of one type converts to
// another. With strict, only conversions that lose nothing count.
GD_API GD_PURE bool gd_type_convertible(gd_type from, gd_type to, bool strict);
// gd_type_has_member reports whether the type has a member of that name.
GD_API GD_PURE bool gd_type_has_member(gd_type type, gd_string_name member);
// gd_type_constant sets result to a constant of the type, such as
// Vector2.ZERO, or to nil if it has none of that name.
GD_API GD_PURE void gd_type_constant(gd_type type, gd_string_name constant, GD_OWNED gd_variant *result);
// gd_type_construct constructs a value of the type from variant arguments.
GD_API void gd_type_construct(gd_type type, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err);
// gd_type_call calls a static method of the type by name.
GD_API void gd_type_call(gd_type type, gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err);

//
// Builtin functions
//
// The constructors, methods, operators and members of the variant types,
// and the engine's utility functions, called without variants: arguments
// are packed (see gd_shape) and results are written as their own types.
// The gd_*_find functions are looked up once and kept; they return 0 when
// the engine has no such function.

// gd_builtin_constructor constructs a value of a variant type.
typedef struct { uintptr_t opaque; } gd_builtin_constructor;
// gd_builtin_method is a method of a variant type.
typedef struct { uintptr_t opaque; } gd_builtin_method;
// gd_builtin_operator applies an operator to two variant types.
typedef struct { uintptr_t opaque; } gd_builtin_operator;
// gd_builtin_getter gets a member of a variant type.
typedef struct { uintptr_t opaque; } gd_builtin_getter;
// gd_builtin_setter sets a member of a variant type.
typedef struct { uintptr_t opaque; } gd_builtin_setter;
// gd_utility is one of the engine's global functions, such as lerp or print.
typedef struct { uintptr_t opaque; } gd_utility;

// gd_builtin_constructor_find returns the type's nth constructor, in the
// order of the engine's API description.
GD_API GD_PURE gd_builtin_constructor gd_builtin_constructor_find(gd_type type, int64_t n);
// gd_builtin_method_find returns a method of the type. The hash is the one
// the engine's API description gives for it.
GD_API GD_PURE gd_builtin_method gd_builtin_method_find(gd_type type, gd_string_name method, int64_t hash);
// gd_builtin_operator_find returns the operator for two operand types
// (b is GD_TYPE_NIL, 0, for a unary operator).
GD_API GD_PURE gd_builtin_operator gd_builtin_operator_find(gd_operator op, gd_type a, gd_type b);
// gd_builtin_getter_find returns the getter of a member of the type.
GD_API GD_PURE gd_builtin_getter gd_builtin_getter_find(gd_type type, gd_string_name member);
// gd_builtin_setter_find returns the setter of a member of the type.
GD_API GD_PURE gd_builtin_setter gd_builtin_setter_find(gd_type type, gd_string_name member);
// gd_utility_find returns a utility function. The hash is the one the
// engine's API description gives for it.
GD_API GD_PURE gd_utility gd_utility_find(gd_string_name name, int64_t hash);

// gd_builtin_construct constructs a value from packed arguments.
GD_API void gd_builtin_construct(gd_builtin_constructor fn, gd_shape shape, const void *args, GD_OWNED void *result);
// gd_builtin_call calls a method on the value self points to, which the
// method may modify in place.
GD_API void gd_builtin_call(gd_builtin_method fn, void *self, gd_shape shape, const void *args, GD_OWNED void *result);
// gd_builtin_operate applies an operator to its one or two packed operands.
GD_API void gd_builtin_operate(gd_builtin_operator fn, gd_shape shape, const void *args, GD_OWNED void *result);
// gd_builtin_get gets a member of the value self points to.
GD_API void gd_builtin_get(gd_builtin_getter fn, const void *self, gd_shape shape, GD_OWNED void *result);
// gd_builtin_set sets a member of the value self points to, in place. The
// one packed argument is the member's new value.
GD_API void gd_builtin_set(gd_builtin_setter fn, void *self, gd_shape shape, const void *args);
// gd_builtin_get_indexed gets the element at index of the value self
// points to, which must be of an indexable type and long enough.
GD_API void gd_builtin_get_indexed(gd_type type, const void *self, int64_t index, gd_shape shape, GD_OWNED void *result);
// gd_builtin_set_indexed sets the element at index of the value self
// points to, in place. The one packed argument is the element.
GD_API void gd_builtin_set_indexed(gd_type type, void *self, int64_t index, gd_shape shape, const void *args);
// gd_builtin_get_keyed gets the element under a key of the value self
// points to. The one packed argument is the key, a gd_variant.
GD_API void gd_builtin_get_keyed(gd_type type, const void *self, gd_shape shape, const void *args, GD_OWNED void *result);
// gd_builtin_set_keyed sets the element under a key of the value self
// points to, in place. The packed arguments are the key and the element,
// both gd_variant.
GD_API void gd_builtin_set_keyed(gd_type type, void *self, gd_shape shape, const void *args);
// gd_builtin_has_key reports whether the value self points to has an
// element under a key. The one packed argument is the key, a gd_variant.
GD_API bool gd_builtin_has_key(gd_type type, const void *self, gd_shape shape, const void *args);
// gd_builtin_free releases the value of the given type that value points
// to. It is how every GD_OWNED result other than a gd_variant is freed.
GD_API void gd_builtin_free(gd_type type, void *value);

// gd_utility_call calls a utility function with packed arguments.
GD_API void gd_utility_call(gd_utility fn, gd_shape shape, const void *args, GD_OWNED void *result);

//
// Arrays, dictionaries and packed arrays
//

// gd_array_get sets result to a new reference to the element at index,
// which must be in range.
GD_API void gd_array_get(gd_array array, int64_t index, GD_OWNED gd_variant *result);
// gd_array_set replaces the element at index, which must be in range. The
// array takes its own reference to the value.
GD_API void gd_array_set(gd_array array, int64_t index, GD_VARIANT(value));
// gd_array_ref makes the array at array refer to the same elements as from,
// dropping the reference it held.
GD_API void gd_array_ref(gd_array *array, gd_array from);
// gd_array_set_typed restricts an empty array to elements of one type. For
// objects, class_name and script (a variant, nil for none) narrow it further.
GD_API void gd_array_set_typed(gd_array array, gd_type type, gd_string_name class_name, GD_VARIANT(script));

// gd_dictionary_get sets result to a new reference to the value under key.
// It reports whether there is one; if not, result is nil.
GD_API bool gd_dictionary_get(gd_dictionary dictionary, GD_VARIANT(key), GD_OWNED gd_variant *result);
// gd_dictionary_set sets the value under key, adding the key if it is new.
// The dictionary takes its own references to both.
GD_API void gd_dictionary_set(gd_dictionary dictionary, GD_VARIANT(key), GD_VARIANT(value));
// gd_dictionary_set_typed restricts an empty dictionary to keys and values
// of one type each, as gd_array_set_typed does for an array's elements.
GD_API void gd_dictionary_set_typed(gd_dictionary dictionary,
    gd_type key_type, gd_string_name key_class_name, GD_VARIANT(key_script),
    gd_type value_type, gd_string_name value_class_name, GD_VARIANT(value_script));

// gd_packed_array_data returns the address of the element at index of a
// packed array of the given type (GD_TYPE_PACKED_BYTE_ARRAY and so on), 0
// if the array is empty. The elements from there to the end of the array
// follow it. They are read-only, and stay where they are until the array is
// modified or freed.
GD_API gd_addr gd_packed_array_data(gd_type type, GD_PACKED(array), int64_t index);
// gd_packed_array_edit returns the address of the element at index, for
// writing. The array is first made the only owner of its elements, which
// can replace the reference: array is updated in place.
GD_API gd_addr gd_packed_array_edit(gd_type type, gd_packed_array *array, int64_t index);

//
// Objects
//
// A gd_object is a bare pointer. This interface takes and drops no
// references to it: an object that is RefCounted has its count managed
// through its own methods (init_ref, reference, unreference), and one that
// is not lives until gd_object_free. gd_object_id and gd_object_from_id are
// the way to hold on to an object that something else may free.

// gd_class identifies an engine class, for gd_object_cast.
typedef struct { uintptr_t opaque; } gd_class;
// gd_method is a method of an engine class.
typedef struct { uintptr_t opaque; } gd_method;

// gd_class_find returns the class of that name, 0 if the engine has none.
// It is looked up once and kept: there is nothing to free.
GD_API gd_class gd_class_find(gd_string_name name);
// gd_method_find returns a method of a class, 0 if the engine has no such
// method (it may be built without it). The hash is the one the engine's API
// description gives for it. It is looked up once and kept.
GD_API gd_method gd_method_find(gd_string_name class_name, gd_string_name method, int64_t hash);

// gd_object_new returns a new instance of the named class, null if the
// class cannot be instantiated.
GD_API gd_object gd_object_new(gd_string_name class_name);
// gd_object_free destroys an object.
GD_API void gd_object_free(gd_object object);
// gd_object_class returns the name of the object's class.
GD_API GD_OWNED gd_string_name gd_object_class(gd_object object);
// gd_object_cast returns the object if it is an instance of the class (or
// of one that inherits it), otherwise null.
GD_API gd_object gd_object_cast(gd_object object, gd_class to);
// gd_object_id returns the object's instance ID.
GD_API uint64_t gd_object_id(gd_object object);
// gd_object_from_id returns the object with that instance ID, null if it
// no longer exists.
GD_API gd_object gd_object_from_id(uint64_t id);
// gd_object_singleton returns the named singleton, null if there is none.
GD_API gd_object gd_object_singleton(gd_string_name name);

// gd_method_call calls a method with packed arguments. A call with no
// result is the one kind an adapter may buffer.
GD_API GD_BUFFERED void gd_method_call(gd_method method, gd_object object, gd_shape shape, const void *args, GD_OWNED void *result);
// gd_object_call calls a method with variant arguments, which the engine
// checks and converts.
GD_API void gd_object_call(gd_method method, gd_object object, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err);

// gd_ref_get returns the object that the Ref at addr refers to, null if none.
GD_API gd_object gd_ref_get(gd_addr ref);
// gd_ref_set makes the Ref at addr refer to an object, taking a reference
// to it and dropping the one it held.
GD_API void gd_ref_set(gd_addr ref, gd_object object);

//
// Callables
//

// gd_callable_id is whatever the extension uses to identify one of its
// callables, other than 0. The engine hands it back in gd_on_callable_*.
typedef uintptr_t gd_callable_id;

// gd_callable_new sets result to a callable backed by the extension. If
// object_id is not 0 the callable is bound to that object, and is invalid
// once the object is gone. gd_on_callable_free is called when the last
// reference to the callable is dropped.
GD_API void gd_callable_new(gd_callable_id id, uint64_t object_id, GD_OWNED gd_callable *result);
// gd_callable_get_id returns the id a callable was made with by this
// extension, 0 for any other callable.
GD_API gd_callable_id gd_callable_get_id(GD_CALLABLE(callable));

//
// Extension classes
//
// An extension class is registered with the engine under a gd_class_id.
// The engine asks for instances of it with gd_on_class_create, which makes
// an object of the parent class (gd_object_new) and attaches the
// extension's own gd_instance_id to it (gd_object_set_instance). From then
// on the engine reports what happens to the object through gd_on_instance_*.

// gd_class_id is whatever the extension uses to identify one of its classes.
typedef uintptr_t gd_class_id;
// gd_instance_id is whatever the extension uses to identify an instance of
// one of its classes, other than 0.
typedef uintptr_t gd_instance_id;
// gd_function_id is whatever the extension uses to identify one of its
// methods, other than 0.
typedef uintptr_t gd_function_id;

// gd_property_list is a list of property descriptions under construction.
typedef struct { uintptr_t opaque; } gd_property_list;
// gd_method_list is a list of method descriptions under construction.
typedef struct { uintptr_t opaque; } gd_method_list;

// gd_property_list_new returns an empty list with room for capacity entries.
GD_API GD_PURE GD_OWNED gd_property_list gd_property_list_new(int64_t capacity);
// gd_property_list_push adds a property to the list (nothing happens if it
// is full). hint, usage and meta take the values of PropertyHint,
// PropertyUsageFlags and GDExtensionClassMethodArgumentMetadata. The list
// keeps name, class_name and hint_string without taking references: they
// must stay valid for as long as the list is in use.
GD_API GD_PURE void gd_property_list_push(gd_property_list list, gd_type type, gd_string_name name, gd_string_name class_name, uint32_t hint, gd_string hint_string, uint32_t usage, uint32_t meta);
// gd_property_list_free frees a list the extension still owns.
GD_API GD_PURE void gd_property_list_free(gd_property_list list);

// The gd_property_info_* functions read the last entry of a list, for the
// callbacks that are handed a single property to inspect. What they return
// belongs to the list.

// gd_property_info_type returns the property's type.
GD_API GD_PURE gd_type gd_property_info_type(gd_property_list info);
// gd_property_info_name returns the property's name.
GD_API GD_PURE gd_string_name gd_property_info_name(gd_property_list info);
// gd_property_info_class_name returns the property's class name.
GD_API GD_PURE gd_string_name gd_property_info_class_name(gd_property_list info);
// gd_property_info_hint returns the property's hint.
GD_API GD_PURE uint32_t gd_property_info_hint(gd_property_list info);
// gd_property_info_hint_string returns the property's hint string.
GD_API GD_PURE gd_string gd_property_info_hint_string(gd_property_list info);
// gd_property_info_usage returns the property's usage flags.
GD_API GD_PURE uint32_t gd_property_info_usage(gd_property_list info);
// gd_property_info_set rewrites the last entry of a list, for the callbacks
// that may change the property they are handed. The engine takes its own
// references to the names and the hint string.
GD_API GD_PURE void gd_property_info_set(gd_property_list info, gd_type type, gd_string_name name, gd_string_name class_name, uint32_t hint, gd_string hint_string, uint32_t usage);

// gd_method_list_new returns an empty list with room for capacity entries.
GD_API GD_PURE GD_OWNED gd_method_list gd_method_list_new(int64_t capacity);
// gd_method_list_push adds a method to the list (nothing happens if it is
// full). flags takes the values of MethodFlags. result is a list of one
// property describing what the method returns (0 for nothing) and
// arguments a list of one per argument (0 for none). The last
// default_count arguments take their defaults from the variants at
// defaults. The list keeps name, both property lists and the memory at
// defaults without copying them: they must stay valid, and unmoved, until
// the list has been registered and freed.
GD_API GD_PURE void gd_method_list_push(gd_method_list list, gd_string_name name, gd_function_id function, uint32_t flags, gd_property_list result, gd_property_list arguments, int64_t default_count, const gd_variant *defaults);
// gd_method_list_free frees the list.
GD_API GD_PURE void gd_method_list_free(gd_method_list list);

// gd_class_register registers an extension class that inherits parent. A
// virtual class has methods for scripts to override; an abstract one cannot
// be instantiated; an exposed one is visible to scripts and the editor; a
// runtime one does not run in the editor, where a placeholder stands in for
// it. icon_path is the path of the editor icon, or empty.
GD_API void gd_class_register(gd_string_name name, gd_string_name parent, gd_class_id id, bool is_virtual, bool is_abstract, bool is_exposed, bool is_runtime, gd_string icon_path);
// gd_class_unregister removes an extension class. Classes that inherit it
// must be removed first.
GD_API void gd_class_unregister(gd_string_name name);
// gd_class_register_methods registers every method in the list. Calls to
// them arrive as gd_on_instance_checked_call and gd_on_instance_dynamic_call.
GD_API void gd_class_register_methods(gd_string_name class_name, gd_method_list methods);
// gd_class_register_virtual declares a virtual method that scripts and
// classes inheriting this one may override. result and arguments describe
// it as they do for gd_method_list_push. The extension calls an override
// as it would any method of the object.
GD_API void gd_class_register_virtual(gd_string_name class_name, gd_string_name method, uint32_t flags, gd_property_list result, gd_property_list arguments);
// gd_class_register_constant registers an integer constant, which belongs
// to the named enum unless enum_name is empty. bitfield marks the enum as
// a set of flags.
GD_API void gd_class_register_constant(gd_string_name class_name, gd_string_name enum_name, gd_string_name constant, int64_t value, bool bitfield);
// gd_class_register_property registers the property that is the list's
// first entry. setter and getter name registered methods (empty for none).
GD_API void gd_class_register_property(gd_string_name class_name, gd_property_list property, gd_string_name setter, gd_string_name getter);
// gd_class_register_property_indexed is gd_class_register_property for a
// setter and getter shared by several properties, which take index as
// their first argument.
GD_API void gd_class_register_property_indexed(gd_string_name class_name, gd_property_list property, gd_string_name setter, gd_string_name getter, int64_t index);
// gd_class_register_property_group starts a group in the inspector. The
// properties registered after it whose names begin with prefix are in it.
GD_API void gd_class_register_property_group(gd_string_name class_name, gd_string group, gd_string prefix);
// gd_class_register_property_subgroup starts a subgroup of the current group.
GD_API void gd_class_register_property_subgroup(gd_string_name class_name, gd_string subgroup, gd_string prefix);
// gd_class_register_signal registers a signal with one argument per entry
// of the list (0 for none).
GD_API void gd_class_register_signal(gd_string_name class_name, gd_string_name signal, gd_property_list arguments);

// gd_object_set_instance makes an object an instance of the named extension
// class: the engine then reports on it through gd_on_instance_*.
GD_API void gd_object_set_instance(gd_object object, gd_string_name class_name, gd_instance_id instance);

// gd_association_id is whatever the extension uses to identify what it keeps
// alongside an engine object it holds on to, of any class: its wrapper for
// the object, or for an instance of its own class the gd_instance_id.
typedef uintptr_t gd_association_id;

// gd_object_associate associates an object with what the extension keeps
// for it. The engine reports on the association through
// gd_on_association_removed and gd_on_association_reference.
GD_API void gd_object_associate(gd_object object, gd_association_id association);
// gd_object_association returns what an object is associated with, 0 if
// nothing. With create, an object without an association is given the one
// that gd_on_association_created returns for it.
GD_API gd_association_id gd_object_association(gd_object object, bool create);
// gd_object_dissociate ends an object's association, with
// gd_on_association_removed called for it.
GD_API void gd_object_dissociate(gd_object object);

//
// Extension scripts
//
// An extension can implement a scripting language: its ScriptLanguage and
// Script classes are extension classes like any other, and what a Script
// attaches to an object is a script instance, identified to the extension
// by a gd_instance_id.

// gd_script_instance is the engine's handle on a script instance.
typedef struct { uintptr_t opaque; } gd_script_instance;
// gd_script_property_adder is the function gd_on_script_get_property_state
// is given to report properties with, through gd_script_property_add.
typedef struct { uintptr_t opaque; } gd_script_property_adder;

// gd_script_instance_new returns a script instance backed by the extension,
// to be attached with gd_object_set_script_instance. gd_on_instance_free is
// called when the engine is done with it.
GD_API gd_script_instance gd_script_instance_new(gd_instance_id instance);
// gd_script_placeholder_new returns one of the engine's own placeholder
// instances for the script, which only stores property values. It is what
// a tool-less script uses in the editor.
GD_API gd_script_instance gd_script_placeholder_new(gd_object language, gd_object script, gd_object owner);
// gd_script_placeholder_update tells a placeholder what properties the
// script has (an array of property dictionaries) and their default values.
GD_API void gd_script_placeholder_update(gd_script_instance placeholder, gd_array properties, gd_dictionary values);

// gd_object_set_script_instance attaches a script instance to an object,
// replacing the one it had.
GD_API void gd_object_set_script_instance(gd_object object, gd_script_instance instance);
// gd_object_get_script_instance returns the instance that a script of the
// given language (belonging to this extension) attached to the object, 0 if
// there is none.
GD_API gd_instance_id gd_object_get_script_instance(gd_object object, gd_object language);
// gd_object_has_script_method reports whether the object's script defines
// the method.
GD_API bool gd_object_has_script_method(gd_object object, gd_string_name method);
// gd_object_call_script_method calls a method that the object's script defines.
GD_API void gd_object_call_script_method(gd_object object, gd_string_name method, int64_t arg_count, const gd_variant *args, GD_OWNED gd_variant *result, gd_call_error *err);

// gd_script_property_add reports one property and its value from inside
// gd_on_script_get_property_state, passing on that callback's add and
// userdata.
GD_API void gd_script_property_add(gd_script_property_adder add, gd_addr userdata, gd_string_name name, GD_VARIANT(value));

//
// Editor
//

// gd_editor_add_documentation loads class documentation, len bytes of the
// XML the engine's --doctool writes, in UTF-8.
GD_API void gd_editor_add_documentation(const char *xml, int64_t len);
// gd_editor_add_plugin adds the named EditorPlugin class to the editor.
GD_API void gd_editor_add_plugin(gd_string_name class_name);
// gd_editor_remove_plugin removes it again.
GD_API void gd_editor_remove_plugin(gd_string_name class_name);

//
// Shortcuts
//
// Operations on particular engine classes that have to move bytes in bulk,
// which a method call would have to copy through a packed array.

// gd_file_access_write writes len bytes to a FileAccess.
GD_API void gd_file_access_write(gd_object file, const char *buf, int64_t len);
// gd_file_access_read reads up to cap bytes from a FileAccess and returns
// how many it read.
GD_API int64_t gd_file_access_read(gd_object file, char *buf, int64_t cap);
// gd_image_data returns the address of an Image's pixels. They are
// read-only, and stay where they are until the image is modified or freed.
GD_API gd_addr gd_image_data(gd_object image);
// gd_image_edit returns the address of an Image's pixels, for writing.
GD_API gd_addr gd_image_edit(gd_object image);
// gd_image_byte returns the byte at offset of an Image's pixels.
GD_API uint8_t gd_image_byte(gd_object image, int64_t offset);
// gd_xml_parser_load opens len bytes of XML in an XMLParser, and returns
// the engine's Error code. The parser reads from buf as it goes: buf must
// stay valid for as long as the parser is in use.
GD_API int64_t gd_xml_parser_load(gd_object parser, const char *buf, int64_t len);

// gd_task_id is whatever the extension uses to identify a task it queued.
typedef uintptr_t gd_task_id;

// gd_worker_thread_pool_add_task queues gd_on_task(task) to run on one of
// the pool's threads.
GD_API void gd_worker_thread_pool_add_task(gd_object pool, gd_task_id task, bool high_priority, gd_string description);
// gd_worker_thread_pool_add_group_task queues gd_on_group_task(task, i) for
// each i below elements, spread over at most tasks threads (-1 for as many
// as the pool has).
GD_API void gd_worker_thread_pool_add_group_task(gd_object pool, gd_task_id task, int32_t elements, int32_t tasks, bool high_priority, gd_string description);

//
// Callbacks
//
// What the engine calls in the extension. An extension defines every one
// of them. Before including this header a build may define GD_CALLBACK to
// declare them some other way (as function pointers to be filled in, or as
// imports of another module): by default they are plain functions that the
// linker resolves.
//
// Ownership runs the other way here. Arguments still belong to the caller,
// the engine, and are only valid during the callback. Results marked
// GD_OWNED are handed to the engine, which frees them.

#ifndef GD_CALLBACK
#define GD_CALLBACK(result, name, params) extern result name params
#endif

// gd_init_level is a stage of the engine's start-up, with the values of
// GDExtension.InitializationLevel: core, servers, scene, editor.
typedef uint32_t gd_init_level;
#define GD_INIT_CORE    0
#define GD_INIT_SERVERS 1
#define GD_INIT_SCENE   2
#define GD_INIT_EDITOR  3

// gd_on_engine_init is called as the engine reaches each level, in order.
// Classes are registered at the level they depend on.
GD_CALLBACK(void, gd_on_engine_init, (gd_init_level level));
// gd_on_engine_exit is called as the engine leaves each level, in reverse.
GD_CALLBACK(void, gd_on_engine_exit, (gd_init_level level));
// gd_on_first_frame is called once, before the first frame.
GD_CALLBACK(void, gd_on_first_frame, (void));
// gd_on_every_frame is called once a frame, after the scene has processed.
GD_CALLBACK(void, gd_on_every_frame, (void));
// gd_on_final_frame is called once, after the last frame.
GD_CALLBACK(void, gd_on_final_frame, (void));

// gd_on_class_create returns a new instance of an extension class: an
// object of the engine class it inherits, with gd_object_set_instance
// applied. With notify_postinitialize the extension sends the object
// NOTIFICATION_POSTINITIALIZE before returning it.
GD_CALLBACK(gd_object, gd_on_class_create, (gd_class_id id, bool notify_postinitialize));
// gd_on_class_recreate returns a new instance for an object that already
// exists, 0 if that is not supported. The engine asks when it reloads the
// extension's library while objects of its classes are alive.
GD_CALLBACK(gd_instance_id, gd_on_class_recreate, (gd_class_id id, gd_object object));
// gd_on_class_virtual returns the function that overrides the named
// virtual method in an extension class, 0 if it does not. hash is the one
// the engine's API description gives the virtual method.
GD_CALLBACK(gd_function_id, gd_on_class_virtual, (gd_class_id id, gd_string_name method, uint32_t hash));

// gd_on_instance_set sets a property that is not registered with a setter.
// It reports whether the instance has that property.
GD_CALLBACK(bool, gd_on_instance_set, (gd_instance_id instance, gd_string_name property, GD_VARIANT(value)));
// gd_on_instance_get gets a property that is not registered with a getter.
// It reports whether the instance has that property.
GD_CALLBACK(bool, gd_on_instance_get, (gd_instance_id instance, gd_string_name property, GD_OWNED gd_variant *result));
// gd_on_instance_property_list returns the instance's own properties, on
// top of those registered for its class, 0 for none. The engine frees the
// list.
GD_CALLBACK(GD_OWNED gd_property_list, gd_on_instance_property_list, (gd_instance_id instance));
// gd_on_instance_property_has_default reports whether a property can be
// reverted to a default.
GD_CALLBACK(bool, gd_on_instance_property_has_default, (gd_instance_id instance, gd_string_name property));
// gd_on_instance_property_get_default gets the default a property reverts to.
GD_CALLBACK(bool, gd_on_instance_property_get_default, (gd_instance_id instance, gd_string_name property, GD_OWNED gd_variant *result));
// gd_on_instance_property_validation lets the instance adjust how one of
// its properties is presented (see Object._validate_property). info is
// read with gd_property_info_*. It reports whether anything was changed.
GD_CALLBACK(bool, gd_on_instance_property_validation, (gd_instance_id instance, gd_property_list info));
// gd_on_instance_notification delivers a notification (see
// Object._notification). With reversed it is being delivered from the most
// derived class to the least.
GD_CALLBACK(void, gd_on_instance_notification, (gd_instance_id instance, int32_t what, bool reversed));
// gd_on_instance_to_string returns the instance as text, 0 to leave it to
// the engine.
GD_CALLBACK(GD_OWNED gd_string, gd_on_instance_to_string, (gd_instance_id instance));
// gd_on_instance_reference is called when the reference count of a
// RefCounted instance goes up (increment) or down.
GD_CALLBACK(void, gd_on_instance_reference, (gd_instance_id instance, bool increment));
// gd_on_instance_free is called as the object is destroyed, or as the
// engine lets go of a script instance. The instance is not used again.
GD_CALLBACK(void, gd_on_instance_free, (gd_instance_id instance));

// gd_on_instance_virtual_call calls a function returned by
// gd_on_class_virtual. args points to one pointer per argument, each to a
// value of the argument's own type; the result is written to result.
GD_CALLBACK(void, gd_on_instance_virtual_call, (gd_instance_id instance, gd_string_name method, gd_function_id function, const void *const *args, void *result));
// gd_on_instance_checked_call calls a registered method the same way: the
// engine has already checked the arguments against the method's description.
GD_CALLBACK(void, gd_on_instance_checked_call, (gd_instance_id instance, gd_function_id function, const void *const *args, void *result));
// gd_on_instance_dynamic_call calls a registered method with variants that
// have not been checked. args points to one pointer per argument.
GD_CALLBACK(void, gd_on_instance_dynamic_call, (gd_instance_id instance, gd_function_id function, int64_t arg_count, const gd_variant *const *args, GD_OWNED gd_variant *result, gd_call_error *err));

// gd_on_association_created returns the association for an object that
// has none, when gd_object_association asks for one to be created.
GD_CALLBACK(gd_association_id, gd_on_association_created, (gd_object object));
// gd_on_association_removed is called as an associated object is
// destroyed, or dissociated.
GD_CALLBACK(void, gd_on_association_removed, (gd_object object, gd_association_id association));
// gd_on_association_reference is called as the reference count of an
// associated RefCounted object goes up (reference) or down. It reports whether
// the object may be destroyed when the count reaches zero.
GD_CALLBACK(bool, gd_on_association_reference, (gd_association_id association, bool reference));

// gd_on_callable_call calls a callable made by gd_callable_new. args
// points to one pointer per argument.
GD_CALLBACK(void, gd_on_callable_call, (gd_callable_id id, int64_t arg_count, const gd_variant *const *args, GD_OWNED gd_variant *result, gd_call_error *err));
// gd_on_callable_is_valid reports whether the callable can still be called.
GD_CALLBACK(bool, gd_on_callable_is_valid, (gd_callable_id id));
// gd_on_callable_free is called when the engine has dropped its last
// reference to the callable.
GD_CALLBACK(void, gd_on_callable_free, (gd_callable_id id));
// gd_on_callable_hash returns a hash that is equal for equal callables.
GD_CALLBACK(uint32_t, gd_on_callable_hash, (gd_callable_id id));
// gd_on_callable_equal reports whether two of the extension's callables
// are the same.
GD_CALLBACK(bool, gd_on_callable_equal, (gd_callable_id a, gd_callable_id b));
// gd_on_callable_less_than orders two of the extension's callables.
GD_CALLBACK(bool, gd_on_callable_less_than, (gd_callable_id a, gd_callable_id b));
// gd_on_callable_to_string returns the callable as text, 0 if it has no
// text form.
GD_CALLBACK(GD_OWNED gd_string, gd_on_callable_to_string, (gd_callable_id id));
// gd_on_callable_argument_count returns how many arguments the callable
// takes, -1 if that is not known.
GD_CALLBACK(int64_t, gd_on_callable_argument_count, (gd_callable_id id));

// gd_on_script_is_category reports whether a property (read with
// gd_property_info_*) is the category heading for the script's own
// properties, and may fill it in.
GD_CALLBACK(bool, gd_on_script_is_category, (gd_instance_id instance, gd_property_list info));
// gd_on_script_get_owner returns the object the script instance is attached to.
GD_CALLBACK(gd_object, gd_on_script_get_owner, (gd_instance_id instance));
// gd_on_script_get_property_state reports every property of the script
// instance and its value, each with gd_script_property_add(add, userdata, ...).
GD_CALLBACK(void, gd_on_script_get_property_state, (gd_instance_id instance, gd_script_property_adder add, gd_addr userdata));
// gd_on_script_get_property_type returns the type of one of the script's
// properties. valid is set if the script has that property.
GD_CALLBACK(gd_type, gd_on_script_get_property_type, (gd_instance_id instance, gd_string_name property, bool *valid));
// gd_on_script_set_fallback sets a property the script does not declare,
// which the editor asks for when the script cannot run (a placeholder, or
// a script with errors). It reports whether the value was kept.
GD_CALLBACK(bool, gd_on_script_set_fallback, (gd_instance_id instance, gd_string_name property, GD_VARIANT(value)));
// gd_on_script_get_fallback gets a property kept by gd_on_script_set_fallback.
GD_CALLBACK(bool, gd_on_script_get_fallback, (gd_instance_id instance, gd_string_name property, GD_OWNED gd_variant *result));
// gd_on_script_get_method_list returns the script's methods, 0 for none.
// Only the name, flags, result and arguments of each entry are used. The
// engine frees the list, and with it the property lists its entries were
// pushed with: each entry needs lists of its own.
GD_CALLBACK(GD_OWNED gd_method_list, gd_on_script_get_method_list, (gd_instance_id instance));
// gd_on_script_reference is called when the reference count of the object
// a script instance is attached to goes up (increment) or down. Going
// down, it reports whether the object may be destroyed at zero.
GD_CALLBACK(bool, gd_on_script_reference, (gd_instance_id instance, bool increment));
// gd_on_script_call calls one of the script's methods by name, with
// variants that have not been checked. args points to one pointer per
// argument.
GD_CALLBACK(void, gd_on_script_call, (gd_instance_id instance, gd_string_name method, int64_t arg_count, const gd_variant *const *args, GD_OWNED gd_variant *result, gd_call_error *err));
// gd_on_script_has_method reports whether the script defines the method.
GD_CALLBACK(bool, gd_on_script_has_method, (gd_instance_id instance, gd_string_name method));
// gd_on_script_method_argument_count returns how many arguments one of the
// script's methods takes.
GD_CALLBACK(int64_t, gd_on_script_method_argument_count, (gd_instance_id instance, gd_string_name method));
// gd_on_script_get returns the Script object the instance is an instance of.
GD_CALLBACK(gd_object, gd_on_script_get, (gd_instance_id instance));
// gd_on_script_is_placeholder reports whether the instance only stores
// property values and runs no code.
GD_CALLBACK(bool, gd_on_script_is_placeholder, (gd_instance_id instance));
// gd_on_script_get_language returns the script's ScriptLanguage object.
GD_CALLBACK(gd_object, gd_on_script_get_language, (gd_instance_id instance));

// gd_on_editor_classes_used appends to a PackedStringArray the names of
// the engine classes the extension's code uses, which the editor asks for
// when it works out what an export's build profile can leave out. The array
// is edited in place.
GD_CALLBACK(void, gd_on_editor_classes_used, (gd_packed_array *classes));

// gd_on_task runs a task queued by gd_worker_thread_pool_add_task, on one
// of the pool's threads.
GD_CALLBACK(void, gd_on_task, (gd_task_id task));
// gd_on_group_task runs one element of a task queued by
// gd_worker_thread_pool_add_group_task, on one of the pool's threads.
GD_CALLBACK(void, gd_on_group_task, (gd_task_id task, uint32_t index));

#if defined(__cplusplus)
}
#endif

#endif // GD_H
