//go:build cpp && !precision_double

package gdunsafe

// Scripts, the editor, and what the engine has for an extension to do without
// a method call, in the cpp build: see gdunsafe_cpp_extension.go.

import (
	"unsafe"

	"graphics.gd/variant"
)

// Scripts.

//go:linkname script_new github.com/splizard/godot.c_gd_script_new
func script_new(id uint64) word

//go:linkname script_placeholder github.com/splizard/godot.c_gd_script_placeholder
func script_placeholder(language, script, owner word) word

//go:linkname script_placeholder_set github.com/splizard/godot.c_gd_script_placeholder_set
func script_placeholder_set(placeholder word, properties, values *word)

//go:linkname script_assign github.com/splizard/godot.c_gd_script_assign
func script_assign(object, instance word)

//go:linkname script_of github.com/splizard/godot.c_gd_script_of
func script_of(object, language word) uint64

//go:linkname script_method_has github.com/splizard/godot.c_gd_script_method_has
func script_method_has(object word, method *word) uint8

//go:linkname script_method_call github.com/splizard/godot.c_gd_script_method_call
func script_method_call(object word, method *word, args **Variant, count int32, result *Variant, err *Error)

//go:linkname state_add github.com/splizard/godot.c_gd_state_add
func state_add(state word, name *word, value *Variant)

func gd_script_instance_new(instance token) word { return script_new(uint64(instance)) }
func gd_script_placeholder_new(language word, script word, owner word) word {
	return script_placeholder(language, script, owner)
}
func gd_script_placeholder_update(placeholder word, properties word, values word) {
	script_placeholder_set(placeholder, &properties, &values)
}
func gd_object_set_script_instance(object word, instance word) { script_assign(object, instance) }
func gd_object_get_script_instance(object word, language word) token {
	return token(script_of(object, language))
}
func gd_object_has_script_method(object word, method word) bool {
	return script_method_has(object, &method) != 0
}
func gd_object_call_script_method(object word, method word, args []Variant, result *Variant, err *Error) {
	frame, count := pointersTo(args)
	script_method_call(object, &method, frame, count, result, err)
}
func gd_script_property_add(add word, userdata Pointer, name word, value Variant) {
	state_add(add, &name, &value)
}

// The editor.

//go:linkname editor_documentation github.com/splizard/godot.c_gd_editor_documentation
func editor_documentation(xml *int8, size int64)

//go:linkname editor_plugin_add github.com/splizard/godot.c_gd_editor_plugin_add
func editor_plugin_add(name *word)

//go:linkname editor_plugin_remove github.com/splizard/godot.c_gd_editor_plugin_remove
func editor_plugin_remove(name *word)

func gd_editor_add_documentation(xml string) {
	if xml != "" {
		editor_documentation(ctext(xml), int64(len(xml)))
	}
}
func gd_editor_add_plugin(class_name word)    { editor_plugin_add(&class_name) }
func gd_editor_remove_plugin(class_name word) { editor_plugin_remove(&class_name) }

// Shortcuts.

//go:linkname file_store github.com/splizard/godot.c_gd_file_store
func file_store(file word, buf *byte, size uint64)

//go:linkname file_load github.com/splizard/godot.c_gd_file_load
func file_load(file word, buf *byte, size uint64) uint64

//go:linkname image_ptr github.com/splizard/godot.c_gd_image_ptr
func image_ptr(image word) unsafe.Pointer

//go:linkname image_ptrw github.com/splizard/godot.c_gd_image_ptrw
func image_ptrw(image word) unsafe.Pointer

//go:linkname xml_open github.com/splizard/godot.c_gd_xml_open
func xml_open(parser word, buf *byte, size uint64) int64

//go:linkname task_add github.com/splizard/godot.c_gd_task_add
func task_add(pool word, id uint64, highPriority uint8, description *word)

//go:linkname group_task_add github.com/splizard/godot.c_gd_group_task_add
func group_task_add(pool word, id uint64, elements, threads int32, highPriority uint8, description *word)

//go:linkname native_size github.com/splizard/godot.c_gd_native_size
func native_size(name *word) uint64

//go:linkname library_path github.com/splizard/godot.c_gd_library_path
func library_path(result *word)

//go:linkname ref_object github.com/splizard/godot.c_gd_ref_object
func ref_object(ref unsafe.Pointer) word

//go:linkname variant_outside github.com/splizard/godot.c_gd_variant_outside
func variant_outside(v *Variant, vtype uint32) unsafe.Pointer

func gd_file_access_write(file word, buf []byte) {
	if len(buf) > 0 {
		file_store(file, &buf[0], uint64(len(buf)))
	}
}
func gd_file_access_read(file word, buf []byte) int64 {
	if len(buf) == 0 {
		return 0
	}
	return int64(file_load(file, &buf[0], uint64(len(buf))))
}
func gd_image_data(image word) Pointer        { return Pointer{image_ptr(image)} }
func gd_image_edit(image word) MutablePointer { return MutablePointer{image_ptrw(image)} }
func gd_image_byte(image word, offset int64) byte {
	data := image_ptr(image)
	if data == nil {
		return 0
	}
	return *(*byte)(unsafe.Add(data, offset))
}
func gd_xml_parser_load(parser word, buf unsafe.Pointer, size int) int64 {
	if size <= 0 {
		return xml_open(parser, nil, 0)
	}
	return xml_open(parser, (*byte)(buf), uint64(size))
}
func gd_worker_thread_pool_add_task(pool word, task token, high_priority bool, description word) {
	task_add(pool, uint64(task), bool8(high_priority), &description)
}
func gd_worker_thread_pool_add_group_task(pool word, task token, elements int32, threads int32, high_priority bool, description word) {
	group_task_add(pool, uint64(task), elements, threads, bool8(high_priority), &description)
}
func gd_memory_sizeof(native_struct word) int64 { return int64(native_size(&native_struct)) }
func gd_library_location() (path word) {
	library_path(&path)
	return path
}
func gd_ref_get(ref Pointer) word { return ref_object(ref.raw) }

func gd_variant_data(vtype uint32, v Variant) Pointer {
	if vtype == uint32(variant.TypeNil) {
		return Pointer{}
	}
	kept := new(Variant) // which a value that is not outside it would be in
	*kept = v
	return Pointer{variant_outside(kept, vtype)}
}
