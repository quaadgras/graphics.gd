// gd_cgo.h is what cgo needs on top of gd.h. cgo cannot spell a parameter
// list that changes with the engine's precision, so each function that takes
// a variant (or a callable, or a packed array) by value as its words has a
// gdv_ twin here that takes the struct. The implementation is compiled into
// the same translation unit (see backend_cgo.go), so these cost nothing.

#ifndef GD_CGO_H
#define GD_CGO_H

#include "../gd.h"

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
static inline bool gdv_variant_set(gd_variant v, gd_variant key, gd_variant value) { return gd_variant_set(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_get_named(gd_variant v, gd_string_name name, gd_variant *result) { return gd_variant_get_named(GD_PASS_VARIANT(v), name, result); }
static inline bool gdv_variant_set_named(gd_variant v, gd_string_name name, gd_variant value) { return gd_variant_set_named(GD_PASS_VARIANT(v), name, GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_get_keyed(gd_variant v, gd_variant key, gd_variant *result) { return gd_variant_get_keyed(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), result); }
static inline bool gdv_variant_set_keyed(gd_variant v, gd_variant key, gd_variant value) { return gd_variant_set_keyed(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), GD_PASS_VARIANT(value)); }
static inline bool gdv_variant_has_key(gd_variant v, gd_variant key, bool *valid) { return gd_variant_has_key(GD_PASS_VARIANT(v), GD_PASS_VARIANT(key), valid); }
static inline bool gdv_variant_get_indexed(gd_variant v, int64_t index, gd_variant *result, bool *out_of_bounds) { return gd_variant_get_indexed(GD_PASS_VARIANT(v), index, result, out_of_bounds); }
static inline bool gdv_variant_set_indexed(gd_variant v, int64_t index, gd_variant value, bool *out_of_bounds) { return gd_variant_set_indexed(GD_PASS_VARIANT(v), index, GD_PASS_VARIANT(value), out_of_bounds); }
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

#endif // GD_CGO_H
