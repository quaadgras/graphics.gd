//go:build !cgo && !wasm && !cpp && !godot

package gdunsafe

// Without cgo there is no engine for a native program to reach: this
// package still builds, so that what does not need the engine can be built
// and tested (graphics.gd/shaders, say), and every call that would reach it
// panics.

import "unsafe"

func noEngine() {
	panic("gdunsafe: there is no engine in a build without cgo: use gd run in place of go run (go install graphics.gd/cmd/gd@release), gd brings the engine and a C compiler")
}

func missing(name string) { noEngine() }

// Init reports that there is no engine.
func Init(impl ExtensionImplementation, getProcAddress, library, initialization unsafe.Pointer) bool {
	setExtension(impl)
	return false
}

// read copies size bytes from the engine's memory to dst.
func (ptr Pointer) read(dst unsafe.Pointer, size uintptr) { noEngine() }

// write copies size bytes from src to the engine's memory.
func (ptr MutablePointer) write(src unsafe.Pointer, size uintptr) { noEngine() }

// Get returns the T that ptr points to.
func (ptr PointerTo[T]) Get() (v T) { noEngine(); return v }

// Set stores v where ptr points.
func (ptr MutablePointerTo[T]) Set(v T) { noEngine() }

// CallShaped calls a method: see the one that cgo builds have.
func (obj Object) CallShaped[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	noEngine()
	return result
}

// CallShapedAnywhere is [Object.CallShaped] for the methods that the engine
// itself guards against concurrent use, which a goroutine of the program's
// own calls on its own thread, at once, instead of having the main thread
// make the call. On the main thread it is [Object.CallShaped].
func (obj Object) CallShapedAnywhere[T Returnable](method Method, shape Shape, args unsafe.Pointer) (result T) {
	noEngine()
	return result
}

func gd_version_major() (_ uint32) {
	noEngine()
	return
}

func gd_version_minor() (_ uint32) {
	noEngine()
	return
}

func gd_version_patch() (_ uint32) {
	noEngine()
	return
}

func gd_version_hex() (_ uint32) {
	noEngine()
	return
}

func gd_version_timestamp() (_ uint64) {
	noEngine()
	return
}

func gd_version_string() (_ word) {
	noEngine()
	return
}

func gd_version_status() (_ word) {
	noEngine()
	return
}

func gd_version_build() (_ word) {
	noEngine()
	return
}

func gd_version_hash() (_ word) {
	noEngine()
	return
}

func gd_library_location() (_ word) {
	noEngine()
	return
}

func gd_thread_is_main() (_ bool) {
	noEngine()
	return
}

func gd_log(level uint32, text string, code string, fn string, file string, line int32, notify_editor bool) {
	noEngine()
}

func gd_memory_alloc(size int64, padded bool) (_ MutablePointer) {
	noEngine()
	return
}

func gd_memory_resize(ptr MutablePointer, size int64, padded bool) (_ MutablePointer) {
	noEngine()
	return
}

func gd_memory_free(ptr MutablePointer, padded bool) {
	noEngine()
}

func gd_memory_clear(ptr MutablePointer, size int64) {
	noEngine()
}

func gd_memory_sizeof(native_struct word) (_ int64) {
	noEngine()
	return
}

func gd_string_decode(encoding uint32, text unsafe.Pointer, size int) (_ word) {
	noEngine()
	return
}

func gd_string_encode(encoding uint32, s word, buf unsafe.Pointer, size int) (_ int64) {
	noEngine()
	return
}

func gd_string_intern(encoding uint32, text unsafe.Pointer, size int) (_ word) {
	noEngine()
	return
}

func gd_string_at(s word, index int64) (_ int32) {
	noEngine()
	return
}

func gd_string_data(s word) (_ Pointer) {
	noEngine()
	return
}

func gd_string_edit(s *word, index int64) (_ MutablePointer) {
	noEngine()
	return
}

func gd_string_resize(s word, size int64) (_ word) {
	noEngine()
	return
}

func gd_string_append(s word, other word) (_ word) {
	noEngine()
	return
}

func gd_string_append_rune(s word, r rune) (_ word) {
	noEngine()
	return
}

func gd_variant_nil(result *Variant) {
	noEngine()
}

func gd_variant_type(v Variant) (_ uint32) {
	noEngine()
	return
}

func gd_variant_copy(v Variant, deep bool, result *Variant) {
	noEngine()
}

func gd_variant_free(v Variant) {
	noEngine()
}

func gd_variant_from(vtype uint32, value unsafe.Pointer, result *Variant) {
	noEngine()
}

func gd_variant_into(vtype uint32, v Variant, result unsafe.Pointer) {
	noEngine()
}

func gd_variant_data(vtype uint32, v Variant) (_ Pointer) {
	noEngine()
	return
}

func gd_variant_object_id(v Variant) (_ uint64) {
	noEngine()
	return
}

func gd_variant_bool(v Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_text(v Variant) (_ word) {
	noEngine()
	return
}

func gd_variant_hash(v Variant, recursion_count int64) (_ int64) {
	noEngine()
	return
}

func gd_variant_call(v Variant, method word, args []Variant, result *Variant, err *Error) {
	noEngine()
}

func gd_variant_evaluate(op uint32, a Variant, b Variant, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_has_method(v Variant, method word) (_ bool) {
	noEngine()
	return
}

func gd_variant_hash_compare(a Variant, b Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_get(v Variant, key Variant, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_set(v *Variant, key Variant, value Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_get_named(v Variant, name word, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_set_named(v *Variant, name word, value Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_get_keyed(v Variant, key Variant, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_set_keyed(v *Variant, key Variant, value Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_has_key(v Variant, key Variant, valid *bool) (_ bool) {
	noEngine()
	return
}

func gd_variant_get_indexed(v Variant, index int64, result *Variant, out_of_bounds *bool) (_ bool) {
	noEngine()
	return
}

func gd_variant_set_indexed(v *Variant, index int64, value Variant, out_of_bounds *bool) (_ bool) {
	noEngine()
	return
}

func gd_variant_iter_init(v Variant, iter *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_iter_next(v Variant, iter *Variant) (_ bool) {
	noEngine()
	return
}

func gd_variant_iter_get(v Variant, iter Variant, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_type_name(vtype uint32) (_ word) {
	noEngine()
	return
}

func gd_type_find(name word) (_ uint32) {
	noEngine()
	return
}

func gd_type_convertible(from uint32, to uint32, strict bool) (_ bool) {
	noEngine()
	return
}

func gd_type_has_member(vtype uint32, member word) (_ bool) {
	noEngine()
	return
}

func gd_type_constant(vtype uint32, constant word, result *Variant) {
	noEngine()
}

func gd_type_construct(vtype uint32, args []Variant, result *Variant, err *Error) {
	noEngine()
}

func gd_type_call(vtype uint32, method word, args []Variant, result *Variant, err *Error) {
	noEngine()
}

func gd_builtin_constructor_find(vtype uint32, n int64) (_ word) {
	noEngine()
	return
}

func gd_builtin_method_find(vtype uint32, method word, hash int64) (_ word) {
	noEngine()
	return
}

func gd_builtin_operator_find(op uint32, a uint32, b uint32) (_ word) {
	noEngine()
	return
}

func gd_builtin_getter_find(vtype uint32, member word) (_ word) {
	noEngine()
	return
}

func gd_builtin_setter_find(vtype uint32, member word) (_ word) {
	noEngine()
	return
}

func gd_utility_find(name word, hash int64) (_ word) {
	noEngine()
	return
}

func gd_builtin_construct(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_call(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_operate(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_get(fn word, self unsafe.Pointer, shape Shape, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_set(fn word, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	noEngine()
}

func gd_builtin_get_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_set_indexed(vtype uint32, self unsafe.Pointer, index int64, shape Shape, args unsafe.Pointer) {
	noEngine()
}

func gd_builtin_get_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_builtin_set_keyed(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) {
	noEngine()
}

func gd_builtin_has_key(vtype uint32, self unsafe.Pointer, shape Shape, args unsafe.Pointer) (_ bool) {
	noEngine()
	return
}

func gd_builtin_free(vtype uint32, value unsafe.Pointer) {
	noEngine()
}

func gd_utility_call(fn word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_array_get(array word, index int64, result *Variant) {
	noEngine()
}

func gd_array_set(array word, index int64, value Variant) {
	noEngine()
}

func gd_array_ref(array *word, from word) {
	noEngine()
}

func gd_array_set_typed(array word, vtype uint32, class_name word, script Variant) {
	noEngine()
}

func gd_dictionary_get(dictionary word, key Variant, result *Variant) (_ bool) {
	noEngine()
	return
}

func gd_dictionary_set(dictionary word, key Variant, value Variant) {
	noEngine()
}

func gd_dictionary_set_typed(dictionary word, key_type uint32, key_class word, key_script Variant, value_type uint32, value_class word, value_script Variant) {
	noEngine()
}

func gd_packed_array_data(vtype uint32, array packed, index int64) (_ Pointer) {
	noEngine()
	return
}

func gd_packed_array_edit(vtype uint32, array *packed, index int64) (_ MutablePointer) {
	noEngine()
	return
}

func gd_class_find(name word) (_ word) {
	noEngine()
	return
}

func gd_method_find(class_name word, method word, hash int64) (_ word) {
	noEngine()
	return
}

func gd_object_new(class_name word) (_ word) {
	noEngine()
	return
}

func gd_object_free(object word) {
	noEngine()
}

func gd_object_class(object word) (_ word) {
	noEngine()
	return
}

func gd_object_cast(object word, to word) (_ word) {
	noEngine()
	return
}

func gd_object_id(object word) (_ uint64) {
	noEngine()
	return
}

func gd_object_from_id(id uint64) (_ word) {
	noEngine()
	return
}

func gd_object_singleton(name word) (_ word) {
	noEngine()
	return
}

func gd_method_call(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_method_send(method word, object word, shape Shape, args unsafe.Pointer) {
	noEngine()
}

func gd_method_call_now(method word, object word, shape Shape, args unsafe.Pointer, result unsafe.Pointer) {
	noEngine()
}

func gd_object_call(method word, object word, args []Variant, result *Variant, err *Error) {
	noEngine()
}

func gd_ref_get(ref Pointer) (_ word) {
	noEngine()
	return
}

func gd_ref_set(ref MutablePointer, object word) {
	noEngine()
}

func gd_callable_new(id word, object_id uint64, result *Callable) {
	noEngine()
}

func gd_callable_get_id(callable [2]uint64) (_ word) {
	noEngine()
	return
}

func gd_property_list_new(capacity int64) (_ word) {
	noEngine()
	return
}

func gd_property_list_push(list word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32, meta uint32) {
	noEngine()
}

func gd_property_list_free(list word) {
	noEngine()
}

func gd_property_info_type(info word) (_ uint32) {
	noEngine()
	return
}

func gd_property_info_name(info word) (_ word) {
	noEngine()
	return
}

func gd_property_info_class_name(info word) (_ word) {
	noEngine()
	return
}

func gd_property_info_hint(info word) (_ uint32) {
	noEngine()
	return
}

func gd_property_info_hint_string(info word) (_ word) {
	noEngine()
	return
}

func gd_property_info_usage(info word) (_ uint32) {
	noEngine()
	return
}

func gd_property_info_set(info word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32) {
	noEngine()
}

func gd_method_list_new(capacity int64) (_ word) {
	noEngine()
	return
}

func gd_method_list_push(list word, name word, function word, flags uint32, result word, arguments word, default_count int64, defaults Pointer) {
	noEngine()
}

func gd_method_list_free(list word) {
	noEngine()
}

func gd_class_register(name word, parent word, id word, is_virtual bool, is_abstract bool, is_exposed bool, is_runtime bool, icon_path word) {
	noEngine()
}

func gd_class_unregister(name word) {
	noEngine()
}

func gd_class_register_methods(class_name word, methods word) {
	noEngine()
}

func gd_class_register_virtual(class_name word, method word, flags uint32, result word, arguments word) {
	noEngine()
}

func gd_class_register_constant(class_name word, enum_name word, constant word, value int64, bitfield bool) {
	noEngine()
}

func gd_class_register_property(class_name word, property word, setter word, getter word) {
	noEngine()
}

func gd_class_register_property_indexed(class_name word, property word, setter word, getter word, index int64) {
	noEngine()
}

func gd_class_register_property_group(class_name word, group word, prefix word) {
	noEngine()
}

func gd_class_register_property_subgroup(class_name word, subgroup word, prefix word) {
	noEngine()
}

func gd_class_register_signal(class_name word, signal word, arguments word) {
	noEngine()
}

func gd_object_set_instance(object word, class_name word, instance word) {
	noEngine()
}

func gd_object_set_instance_id(object word, class_name word, instance word) {
	noEngine()
}

func gd_object_associate(object word, association word) {
	noEngine()
}

func gd_object_association(object word, create bool) (_ word) {
	noEngine()
	return
}

func gd_object_dissociate(object word) {
	noEngine()
}

func gd_script_instance_new(instance word) (_ word) {
	noEngine()
	return
}

func gd_script_placeholder_new(language word, script word, owner word) (_ word) {
	noEngine()
	return
}

func gd_script_placeholder_update(placeholder word, properties word, values word) {
	noEngine()
}

func gd_object_set_script_instance(object word, instance word) {
	noEngine()
}

func gd_object_get_script_instance(object word, language word) (_ word) {
	noEngine()
	return
}

func gd_object_has_script_method(object word, method word) (_ bool) {
	noEngine()
	return
}

func gd_object_call_script_method(object word, method word, args []Variant, result *Variant, err *Error) {
	noEngine()
}

func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	noEngine()
}

func gd_editor_add_documentation(xml string) {
	noEngine()
}

func gd_editor_add_plugin(class_name word) {
	noEngine()
}

func gd_editor_remove_plugin(class_name word) {
	noEngine()
}

func gd_file_access_write(file word, buf []byte) {
	noEngine()
}

func gd_file_access_read(file word, buf []byte) (_ int64) {
	noEngine()
	return
}

func gd_image_data(image word) (_ Pointer) {
	noEngine()
	return
}

func gd_image_edit(image word) (_ MutablePointer) {
	noEngine()
	return
}

func gd_image_byte(image word, offset int64) (_ byte) {
	noEngine()
	return
}

func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) (_ int64) {
	noEngine()
	return
}

func gd_worker_thread_pool_add_task(pool word, task word, high_priority bool, description word) {
	noEngine()
}

func gd_worker_thread_pool_add_group_task(pool word, task word, elements int32, tasks int32, high_priority bool, description word) {
	noEngine()
}
