// gdunsafe_cgo.h is what cgo needs on top of gd.h. cgo cannot spell a parameter
// list that changes with the engine's precision, so each function that takes
// a variant (or a callable, or a packed array) by value as its words has a
// gdv_ twin here that takes the struct. The implementation is compiled into
// the same translation unit (see gdunsafe_cgo.go), so these cost nothing.

#ifndef GD_CGO_H
#define GD_CGO_H

#include "gd.h"

static inline gd_type gdv_variant_type(gd_variant v) { return gd_variant_type(GD_PASS_VARIANT(v)); }
static inline void gdv_variant_copy(gd_variant v, bool deep, gd_variant *result) { gd_variant_copy(GD_PASS_VARIANT(v), deep, result); }
static inline void gdv_variant_free(gd_variant v) { gd_variant_free(GD_PASS_VARIANT(v)); }
static inline void gdv_variant_into(gd_type type, gd_variant v, void *result) { gd_variant_into(type, GD_PASS_VARIANT(v), result); }
static inline gd_addr gdv_variant_data(gd_type type, gd_variant v) { return gd_variant_data(type, GD_PASS_VARIANT(v)); }
static inline uint64_t gdv_variant_object_id(gd_variant v) { return gd_variant_object_id(GD_PASS_VARIANT(v)); }
static inline bool gdv_variant_bool(gd_variant v) { return gd_variant_bool(GD_PASS_VARIANT(v)); }
static inline gd_string gdv_variant_text(gd_variant v) { return gd_variant_text(GD_PASS_VARIANT(v)); }
static inline int64_t gdv_variant_hash(gd_variant v, int64_t recursion_count) { return gd_variant_hash(GD_PASS_VARIANT(v), recursion_count); }
static inline void gdv_variant_call(gd_variant v, gd_string_name method, int64_t arg_count, const gd_variant *args, gd_variant *result, gd_call_error *err) { gd_variant_call(GD_PASS_VARIANT(v), method, arg_count, args, result, err); }
static inline bool gdv_variant_evaluate(gd_operator op, gd_variant a, gd_variant b, gd_variant *result) { return gd_variant_evaluate(op, GD_PASS_VARIANT(a), GD_PASS_VARIANT(b), result); }
static inline bool gdv_variant_has_method(gd_variant v, gd_string_name method) { return gd_variant_has_method(GD_PASS_VARIANT(v), method); }
static inline bool gdv_variant_hash_compare(gd_variant a, gd_variant b) { return gd_variant_hash_compare(GD_PASS_VARIANT(a), GD_PASS_VARIANT(b)); }
static inline bool gdv_variant_get(gd_variant v, gd_variant key, gd_variant *result) { return gd_variant_get(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), result); }
static inline bool gdv_variant_set(gd_variant *v, gd_variant key, gd_variant value) { return gd_variant_set(v, GD_PASS_VARIANT(key), GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_get_named(gd_variant v, gd_string_name name, gd_variant *result) { return gd_variant_get_named(GD_PASS_VARIANT(v), name, result); }
static inline bool gdv_variant_set_named(gd_variant *v, gd_string_name name, gd_variant value) { return gd_variant_set_named(v, name, GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_get_keyed(gd_variant v, gd_variant key, gd_variant *result) { return gd_variant_get_keyed(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), result); }
static inline bool gdv_variant_set_keyed(gd_variant *v, gd_variant key, gd_variant value) { return gd_variant_set_keyed(v, GD_PASS_VARIANT(key), GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_has_key(gd_variant v, gd_variant key, bool *valid) { return gd_variant_has_key(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), valid); }
static inline bool gdv_variant_get_indexed(gd_variant v, int64_t index, gd_variant *result, bool *out_of_bounds) { return gd_variant_get_indexed(GD_PASS_VARIANT(v), index, result, out_of_bounds); }
static inline bool gdv_variant_set_indexed(gd_variant *v, int64_t index, gd_variant value, bool *out_of_bounds) { return gd_variant_set_indexed(v, index, GD_PASS_VARIANT(value), out_of_bounds); }
static inline bool gdv_variant_iter_init(gd_variant v, gd_variant *iter) { return gd_variant_iter_init(GD_PASS_VARIANT(v), iter); }
static inline bool gdv_variant_iter_next(gd_variant v, gd_variant *iter) { return gd_variant_iter_next(GD_PASS_VARIANT(v), iter); }
static inline bool gdv_variant_iter_get(gd_variant v, gd_variant iter, gd_variant *result) { return gd_variant_iter_get(GD_PASS_VARIANT(v), GD_PASS_VARIANT(iter), result); }

static inline void gdv_array_set(gd_array array, int64_t index, gd_variant value) { gd_array_set(array, index, GD_PASS_VARIANT(value)); }
static inline void gdv_array_set_typed(gd_array array, gd_type type, gd_string_name class_name, gd_variant script) { gd_array_set_typed(array, type, class_name, GD_PASS_VARIANT(script)); }
static inline bool gdv_dictionary_get(gd_dictionary dictionary, gd_variant key, gd_variant *result) { return gd_dictionary_get(dictionary, GD_PASS_VARIANT(key), result); }
static inline void gdv_dictionary_set(gd_dictionary dictionary, gd_variant key, gd_variant value) { gd_dictionary_set(dictionary, GD_PASS_VARIANT(key), GD_PASS_VARIANT(value)); }
static inline void gdv_dictionary_set_typed(gd_dictionary dictionary, gd_type key_type, gd_string_name key_class_name, gd_variant key_script, gd_type value_type, gd_string_name value_class_name, gd_variant value_script) {
    gd_dictionary_set_typed(dictionary, key_type, key_class_name, GD_PASS_VARIANT(key_script), value_type, value_class_name, GD_PASS_VARIANT(value_script));
}
static inline gd_addr gdv_packed_array_data(gd_type type, gd_packed_array array, int64_t index) { return gd_packed_array_data(type, GD_PASS_PACKED(array), index); }
static inline gd_callable_id gdv_callable_get_id(gd_callable callable) { return gd_callable_get_id(GD_PASS_CALLABLE(callable)); }
static inline void gdv_script_property_add(gd_script_property_adder add, gd_addr userdata, gd_string_name name, gd_variant value) { gd_script_property_add(add, userdata, name, GD_PASS_VARIANT(value)); }


// gdunsafe_cgo.h is what the Go runtime needs from the engine's side on top of
// gd.h, to make its calls cheaply. None of it is part of the interface: it
// is compiled into the same translation unit as the implementation (see
// gdunsafe_cgo.go) and uses its internals.


// The largest result a shaped call can have: a gd_projection.
#define GDU_RESULT_SIZE (16 * sizeof(gd_float))

// gdu_result carries a result back by value. A call made through cgo from a
// goroutine must not have the engine write its result through a pointer
// into the goroutine's stack: the call can run Go code that moves it.
typedef struct { uint64_t word[GDU_RESULT_SIZE / 8]; } gdu_result;

static uint64_t gdu_method_call_8(gd_method method, gd_object object, gd_shape shape, const void *args) {
    uint64_t result = 0;
    gd_method_call(method, object, shape, args, &result);
    return result;
}
static gdu_result gdu_method_call_any(gd_method method, gd_object object, gd_shape shape, const void *args) {
    gdu_result result;
    gd_method_call(method, object, shape, args, &result);
    return result;
}

typedef struct { gd_variant result; gd_call_error err; } gdu_variant_result;

static gdu_variant_result gdu_object_call(gd_method method, gd_object object, int64_t arg_count, const gd_variant *args) {
    gdu_variant_result r;
    gd_memset(&r, 0, sizeof r);
    gd_object_call(method, object, arg_count, args, &r.result, &r.err);
    return r;
}

// Resident calls. While the engine's main thread is resident in Go (see
// internal/fastcb), a call is made without leaving Go's scheduler, through
// a function that takes one pointer. What it points to is a pack that Go
// keeps in memory that never moves, so nothing needs staging.

// gdu_call_pack mirrors callPack in gdunsafe_cgo.go.
typedef struct {
    uintptr_t object;
    uintptr_t method;
    uint64_t shape;
    uint8_t args[256];
    uint8_t result[GDU_RESULT_SIZE];
} gdu_call_pack;

static void gdu_resident_call(void *v) {
    gdu_call_pack *p = (gdu_call_pack *)v;
    const void *points[16];
    size_t offset = 0;
    int count = 0;
    for (gd_shape rest = p->shape >> 4; rest; rest >>= 4) {
        unsigned code = (unsigned)(rest & 0xF);
        size_t align = gd_shape_aligns[code];
        if (align > GD_ALIGN_LIMIT) align = GD_ALIGN_LIMIT;
        offset = (offset + (align - 1)) & ~(align - 1);
        points[count++] = p->args + offset;
        offset += gd_shape_sizes[code];
    }
    gd_clear_result(p->shape, p->result);
    gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)p->method, (GDExtensionObjectPtr)p->object, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)p->result);
}
static void *gdu_resident_call_addr(void) { return (void *)&gdu_resident_call; }

#define GDU_VARIANT_PACK_ARGS 10

// gdu_variant_pack mirrors variantPack in gdunsafe_cgo.go.
typedef struct {
    uintptr_t object;
    uintptr_t method;
    int64_t arg_count;
    gd_variant args[GDU_VARIANT_PACK_ARGS];
    gd_variant result;
    gd_call_error err;
} gdu_variant_pack;

static void gdu_resident_variant_call(void *v) {
    gdu_variant_pack *p = (gdu_variant_pack *)v;
    GDExtensionConstVariantPtr points[GDU_VARIANT_PACK_ARGS];
    for (int64_t i = 0; i < p->arg_count; i++) points[i] = &p->args[i];
    gd_memset(&p->result, 0, sizeof p->result);
    gd_memset(&p->err, 0, sizeof p->err);
    gde_object_method_bind_call((GDExtensionMethodBindPtr)p->method, (GDExtensionObjectPtr)p->object, points, p->arg_count,
        (GDExtensionUninitializedVariantPtr)&p->result, (GDExtensionCallError *)&p->err);
}
static void *gdu_resident_variant_call_addr(void) { return (void *)&gdu_resident_variant_call; }

// Virtual calls and notifications. The engine makes them far more often
// than any other callback, so three things are done for them here.
//
// gdu_virtual_entry, when Go has set it, is a function that enters Go for a
// virtual call without the cost of a callback through cgo, and falls back
// to gd_stock_instance_virtual_call (whose address Go gives it) whenever
// that is not safe. The notifications that are sent to every processing
// node every frame (16, 17, 25 and 26: the process and physics-process
// ticks and their internal forms) are dropped until Go says that a class
// wants them. And the calls a callback buffered are made as it returns.
static void *gdu_stock_virtual_entry(void) { return (void *)&gd_stock_instance_virtual_call; }
static void gdu_set_virtual_entry(void *entry) { gdu_virtual_entry = entry; }
static void *gdu_get_virtual_entry(void) { return gdu_virtual_entry; }
static void gdu_set_frame_notifications(bool wanted) { gdu_frame_notifications = wanted; }

// gdu_object_set_instance_id is gd_object_set_instance for an extension
// that keeps its own instance ids: the id is also recorded as the object's
// association, with no callbacks, which is how the instance of an object is
// found again (gd_object_association).
static GDExtensionInstanceBindingCallbacks gdu_no_association_callbacks;
static void gdu_object_set_instance_id(gd_object object, gd_string_name class_name, gd_instance_id instance) {
    gde_object_set_instance((GDExtensionObjectPtr)object.opaque, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionClassInstancePtr)instance);
    gde_object_set_instance_binding((GDExtensionObjectPtr)object.opaque, gd_library, (void *)instance, &gdu_no_association_callbacks);
}

// The ring. Calls with no result are written by Go to a ring of entries,
// which are made here: in one crossing when Go flushes it, and with none
// when a callback returns (gdu_ring_drain, see GD_AFTER_CALLBACK), where
// the engine is being re-entered anyway. See graphics.gd/internal/ring,
// whose layouts these mirror.

typedef struct {
    uintptr_t object;
    uintptr_t method;
    uint64_t  shape;
    uint8_t   args[256];
    uint8_t   result[64];
    uint16_t  refs[16];
    uintptr_t owner;
    uintptr_t pc;
} gdu_ring_entry;
// gdu_ring_look_ahead asks for the memory of a node that is moved a few calls
// from now, so that it is there by then. Many nodes do not fit in the cache, and
// the processor can not look past a whole call by itself.
//
// It is only for what it was measured to help, which are the methods of 2D nodes
// that set a vector, on Apple's processors: 20,000 sprites that one _process
// moves take an M4 39 ns each, and 65 without it. On a Ryzen, and for 3D nodes,
// it only took time.
//
// The offsets are the parts that Node2D::set_position uses of a node of Godot
// 4.8, in lines of 128 bytes. Wrong ones cost a nanosecond and nothing else: a
// prefetch can not fault, whatever the address, even if the node has been freed.
#if defined(__APPLE__) && defined(__aarch64__)
#define GDU_LOOK_AHEAD 7
static inline void gdu_ring_look_ahead(const gdu_ring_entry *ring, uint32_t i, uint32_t head) {
    if (head - i <= GDU_LOOK_AHEAD) return;
    const gdu_ring_entry *e = &ring[(i + GDU_LOOK_AHEAD) & 0xFF];
    if (e->shape != (uint64_t)GD_SHAPE_VECTOR2 << 4) return;
    const char *node = (const char *)e->object;
    __builtin_prefetch(node + 2 * 128);
    __builtin_prefetch(node + 3 * 128);
    __builtin_prefetch(node + 5 * 128);
    __builtin_prefetch(node + 6 * 128);
    __builtin_prefetch(node + 8 * 128);
}
#else
static inline void gdu_ring_look_ahead(const gdu_ring_entry *ring, uint32_t i, uint32_t head) {}
#endif
void gdu_ring_flush(void *entries, uint32_t tail, uint32_t head, uint32_t *crash_index) {
    gdu_ring_entry *ring = (gdu_ring_entry *)entries;
    for (uint32_t i = tail; i != head; i++) {
        gdu_ring_entry *e = &ring[i & 0xFF];
        gdu_ring_look_ahead(ring, i, head);
        *crash_index = i & 0xFF;
        const void *points[16];
        gd_frame(1, points, e->shape, e->args, NULL);
        // The result slot must look like a default-constructed value before
        // ptrcall writes to it: Godot's PtrToArg<T>::encode assigns through
        // T::operator=, which unrefs whatever the destination bytes appear
        // to point at. Entries are reused every lap of the ring, so stale
        // result bytes from an earlier call would be unref'd here — freeing
        // a value that a previous caller copied out and still owns (the
        // direct call paths zero their local result buffer the same way).
        // Void methods (result nibble empty) never write the slot, so the
        // zeroing is skipped for them — they are the bulk of buffered calls.
        if (e->shape & 0xF) __builtin_memset(e->result, 0, sizeof e->result);
        gde_object_method_bind_ptrcall(
            (GDExtensionMethodBindPtr)e->method,
            (GDExtensionObjectPtr)e->object,
            (const GDExtensionConstTypePtr*)&points[0],
            (GDExtensionTypePtr)e->result
        );
    }
    *crash_index = 0xFFFFFFFF;
}
// C-side draining of the main thread's call ring at engine->Go callback
// boundaries. Go registers the ring once from the main thread (gdu_ring_adopt);
// after that, the callback trampolines call gdu_ring_drain when a callback
// returns, so entries the callback buffered execute right here in C — no
// Go->C crossing pays for the flush, and Go's own Flush sites find the ring
// already empty. gdu_ring_owner is thread-local: virtuals arriving on worker
// threads (resource loader, audio) must not touch the main thread's ring.
typedef struct {
    uint32_t head;
    uint32_t tail;
    uint32_t floor;
    uint32_t depth;
    gdu_ring_entry entries[256];
} gdu_ring_buffer;
#if defined(__cplusplus)
static_assert(offsetof(gdu_ring_buffer, entries) == 16,
    "gdu_ring_buffer prefix must match ring.Ring (head, tail, floor, depth uint32)");
#else
_Static_assert(offsetof(gdu_ring_buffer, entries) == 16,
    "gdu_ring_buffer prefix must match ring.Ring (head, tail, floor, depth uint32)");
#endif
// gdu_mpsc_shared mirrors the Go side's ring.mpscShared: the C-visible state of
// the cross-thread (MPSC) command ring. head and seq are written by producer
// goroutines on other threads, so C accesses them with the same atomic
// ordering as Go's atomic.Uint32 (acquire on seq to observe the published
// entry bytes, release on the slot's transition out of published). cursor,
// draining and cdrained are main-thread-only, shared with the Go drain that
// runs on this same thread.
typedef struct {
    uint32_t head;
    uint32_t cursor;
    uint32_t draining;
    uint32_t cdrained;
    uint32_t seq[256];
    uint8_t  kind[256];
    // executed counts kindCall entries either drain has run (loss
    // diagnostics, mirrors ring.mpscShared.executed). Main-thread writes;
    // atomic so Go may read it from any goroutine.
    uint64_t executed;
} gdu_mpsc_shared;
#if defined(__cplusplus)
static_assert(offsetof(gdu_mpsc_shared, seq) == 16 && offsetof(gdu_mpsc_shared, kind) == 1040,
    "gdu_mpsc_shared must match ring.mpscShared");
#else
_Static_assert(offsetof(gdu_mpsc_shared, seq) == 16 && offsetof(gdu_mpsc_shared, kind) == 1040,
    "gdu_mpsc_shared must match ring.mpscShared");
#endif
static gdu_ring_buffer *gdu_ring_main = NULL;
static uint32_t *gdu_ring_main_crash_index = NULL;
static gdu_mpsc_shared *gdu_ring_threads = NULL;
static gdu_ring_entry *gdu_ring_threads_entries = NULL;
// gdu_ring_owner is the thread that drains the main ring: the main thread.
// Every callback asks whether it is on it, so it is told by the thread pointer,
// which is a register, where that is known: a thread-local variable takes a
// call to find from a library, and always does on Apple's systems.
#if (defined(__x86_64__) || defined(__aarch64__)) && (defined(__ELF__) || defined(__APPLE__))
static uintptr_t gdu_ring_owner = 0;
static inline uintptr_t gdu_this_thread(void) {
    uintptr_t self;
#if defined(__x86_64__) && defined(__APPLE__)
    __asm__("movq %%gs:0, %0" : "=r"(self));
#elif defined(__x86_64__)
    __asm__("movq %%fs:0, %0" : "=r"(self));
#elif defined(__APPLE__)
    __asm__("mrs %0, tpidrro_el0" : "=r"(self));
    self &= ~(uintptr_t)7; // older kernels keep the processor's number there
#else
    __asm__("mrs %0, tpidr_el0" : "=r"(self));
#endif
    return self;
}
#else
static __thread uintptr_t gdu_ring_owner = 0;
static inline uintptr_t gdu_this_thread(void) { return 1; }
#endif
void gdu_ring_adopt(void *ring, uint32_t *crash_index, void *threads_shared, void *threads_entries) {
    gdu_ring_main = (gdu_ring_buffer *)ring;
    gdu_ring_main_crash_index = crash_index;
    gdu_ring_threads = (gdu_mpsc_shared *)threads_shared;
    gdu_ring_threads_entries = (gdu_ring_entry *)threads_entries;
    gdu_ring_owner = gdu_this_thread();
}
// Drains the published fire-and-forget prefix of the cross-thread ring: runs
// of kind==0 entries (plain engine calls). Thunks and parked calls (kind!=0)
// stop the scan — they need the Go drain (Go functions, cond signalling) and
// FIFO order must hold. Claim-then-execute: cursor advances before the call so
// a nested drain (from a callback the call triggers) skips the entry.
static inline bool gdu_ring_threads_pending(void) {
    // Whether anything is published at the cursor: asked after EVERY
    // engine->Go callback, so it is apart from the drain, which has more to
    // set up. The acquire load is the check that its loop makes first.
    gdu_mpsc_shared *s = gdu_ring_threads;
    return __atomic_load_n(&s->seq[s->cursor & 0xFF], __ATOMIC_ACQUIRE) == s->cursor + 1;
}
static __attribute__((noinline)) void gdu_ring_drain_threads(void) {
    gdu_mpsc_shared *s = gdu_ring_threads;
    if (s->draining) return;
    // Hold the drain flag for the loop, exactly like the Go drain: an entry's
    // engine call can re-enter Go, and neither a nested Go flush nor a nested
    // C drain may execute later entries before this one completes (FIFO).
    s->draining = 1;
    int released = 0;
    for (;;) {
        uint32_t i = s->cursor;
        if (__atomic_load_n(&s->seq[i & 0xFF], __ATOMIC_ACQUIRE) != i + 1) break;
        if (s->kind[i & 0xFF] != 0) break;
        s->cursor = i + 1;
        gdu_ring_flush(gdu_ring_threads_entries, i, i + 1, gdu_ring_main_crash_index);
        __atomic_fetch_add(&s->executed, 1, __ATOMIC_RELAXED);
        // released: free for the producer of index i+Size. C cannot signal the
        // Go-side cond a lapped producer parks on; cdrained defers that wake
        // to the next Go drain.
        __atomic_store_n(&s->seq[i & 0xFF], i + 256, __ATOMIC_RELEASE);
        released = 1;
    }
    if (released) s->cdrained = 1;
    s->draining = 0;
}
// gdu_ring_main_flush runs the pending entries of the main ring: the same
// protocol as the Go side's Ring.Flush. Claim-then-execute: tail advances
// before executing, so re-entrant flushes (nested callbacks buffering and
// flushing) only see newly-buffered entries. The claimed slots stay in use
// until the batch returns, floor keeps the Go side's Buffer off them: it
// holds at the start of the outermost running batch, and follows tail again
// once nothing is running. A nested batch hands its slots back when it is
// done and nothing was buffered behind it, and a ring that is empty starts
// over from its first entry, which is still in the processor's cache.
static void gdu_ring_main_flush(gdu_ring_buffer *r) {
    uint32_t tail = r->tail, head = r->head;
    r->tail = head;
    r->depth++;
    gdu_ring_flush(r->entries, tail, head, gdu_ring_main_crash_index);
    r->depth--;
    if (r->depth == 0) {
        if (r->head == r->tail) r->head = r->tail = 0;
        r->floor = r->tail;
    } else if (r->head == r->tail) {
        r->head = tail;
        r->tail = tail;
    }
}
static __attribute__((noinline)) void gdu_ring_drain_pending(gdu_ring_buffer *r) {
    uint32_t tail = r->tail;
    gdu_ring_entry *e = &r->entries[tail & 0xFF];
    if (r->head - tail == 1 && r->depth == 0 && (e->shape & ~(uint64_t)0xF0) == 0) {
        // gdu_ring_main_flush, for the one call that a _process which moves
        // its node leaves, of a method that takes one argument at most and has
        // no result: the argument is where it is, with nothing to decode.
        // (A method can have a result that Go has no use for, and its call says
        // that there is none: the engine writes it all the same.)
        const void *points[2] = { e->args, NULL };
        uint32_t *crash_index = gdu_ring_main_crash_index;
        r->tail = tail + 1;
        r->depth = 1;
        *crash_index = tail & 0xFF;
        gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)e->method, (GDExtensionObjectPtr)e->object, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)e->result);
        *crash_index = 0xFFFFFFFF;
        r->depth = 0;
        if (r->head == r->tail) r->head = r->tail = 0;
        r->floor = r->tail;
    }
    while (r->tail != r->head) gdu_ring_main_flush(r);
    if (!gdu_ring_threads_pending()) return;
    gdu_ring_drain_threads();
    // A threads entry can buffer main-ring work via a nested callback whose
    // own trampoline drained it already; this final sweep only catches calls
    // buffered by paths without a drain of their own (cheap when empty).
    if (r->tail != r->head) gdu_ring_main_flush(r);
}
void gdu_ring_drain(void) {
    if (gdu_ring_owner != gdu_this_thread()) return; // nor before gdu_ring_adopt
    gdu_ring_buffer *r = gdu_ring_main;
    if (r->tail != r->head || gdu_ring_threads_pending()) gdu_ring_drain_pending(r);
}

// gdu_ring_flush_g0 is gdu_ring_flush behind a single pointer, so that a
// resident main thread can flush without leaving Go's scheduler. The pack
// is a Go global (see gdu_resident_call).
struct gdu_ring_flush_pack {
    void     *entries;
    uint32_t  tail;
    uint32_t  head;
    uint32_t *crash_index;
};
static void gdu_ring_flush_g0(void *v) {
    struct gdu_ring_flush_pack *p = (struct gdu_ring_flush_pack *)v;
    gdu_ring_flush(p->entries, p->tail, p->head, p->crash_index);
}
void *gdu_ring_flush_g0_addr(void) { return (void *)&gdu_ring_flush_g0; }

// gdu_iterate_g0 makes a call with a result of at most 8 bytes behind a
// single pointer: the main loop's call of the engine's iteration, made
// without leaving Go's scheduler so that the callbacks of a whole frame
// find it as it was.
struct gdu_iter_args { uintptr_t obj; uintptr_t method; uint64_t shape; void *args; uint64_t result; };
void gdu_iterate_g0(struct gdu_iter_args *a) {
    gd_method method = { a->method };
    gd_object object = { a->obj };
    a->result = gdu_method_call_8(method, object, a->shape, a->args);
}
void *gdu_iterate_g0_addr(void) { return (void *)&gdu_iterate_g0; }

// gdu_resident_script_call is gdu_resident_variant_call for a method of an
// object's script, named by the pack's method.
static void gdu_resident_script_call(void *v) {
    gdu_variant_pack *p = (gdu_variant_pack *)v;
    GDExtensionConstVariantPtr points[GDU_VARIANT_PACK_ARGS];
    for (int64_t i = 0; i < p->arg_count; i++) points[i] = &p->args[i];
    gd_memset(&p->result, 0, sizeof p->result);
    gd_memset(&p->err, 0, sizeof p->err);
    gde_object_call_script_method((GDExtensionObjectPtr)p->object, (GDExtensionConstStringNamePtr)&p->method, points, p->arg_count,
        (GDExtensionUninitializedVariantPtr)&p->result, (GDExtensionCallError *)&p->err);
}
void *gdu_resident_script_call_addr(void) { return (void *)&gdu_resident_script_call; }

// gdu_ptrcall_fn_addr returns the engine's own function for calling a
// method, which Go calls directly for the methods known to be trivial.
uintptr_t gdu_ptrcall_fn_addr(void) { return (uintptr_t)gde_object_method_bind_ptrcall; }

// gdu_extension_init is the GDExtension entry point, for the C that the
// engine is given as the extension's entry symbol to pass on to.
uint8_t gdu_extension_init(void *get_proc_address, void *library, void *initialization) {
    return gd_extension_init(get_proc_address, library, initialization);
}

#endif // GD_CGO_H
