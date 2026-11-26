// gd_go.h is what the Go runtime needs from the engine's side on top of
// gd.h, to make its calls cheaply. None of it is part of the interface: it
// is compiled into the same translation unit as the implementation (see
// backend_cgo.go) and uses its internals.

#ifndef GD_GO_H
#define GD_GO_H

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

// gdu_call_pack mirrors callPack in backend_cgo.go.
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
        offset = (offset + (align - 1)) & ~(align - 1);
        points[count++] = p->args + offset;
        offset += gd_shape_sizes[code];
    }
    gd_clear_result(p->shape, p->result);
    gde_object_method_bind_ptrcall((GDExtensionMethodBindPtr)p->method, (GDExtensionObjectPtr)p->object, (const GDExtensionConstTypePtr *)points, (GDExtensionTypePtr)p->result);
}
static void *gdu_resident_call_addr(void) { return (void *)&gdu_resident_call; }

#define GDU_VARIANT_PACK_ARGS 10

// gdu_variant_pack mirrors variantPack in backend_cgo.go.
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
// binding, with no callbacks, which is how the instance of an object is
// found again (gd_object_get_binding).
static GDExtensionInstanceBindingCallbacks gdu_no_binding_callbacks;
static void gdu_object_set_instance_id(gd_object object, gd_string_name class_name, gd_instance_id instance) {
    gde_object_set_instance((GDExtensionObjectPtr)object.opaque, (GDExtensionConstStringNamePtr)&class_name, (GDExtensionClassInstancePtr)instance);
    gde_object_set_instance_binding((GDExtensionObjectPtr)object.opaque, gd_library, (void *)instance, &gdu_no_binding_callbacks);
}

#endif // GD_GO_H
