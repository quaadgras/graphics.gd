//go:build cpp && !precision_double

package gdunsafe

// What the program and the engine have of each other in the cpp build: the
// engine's start, and the program's classes and callables. compiler_gd/gdunsafe.cpp
// of the engine's module has the engine's side. The
// engine calls the program by functions that are only declared there, and that
// are defined here, by the name that they have there.

import "unsafe"

// Starting the engine, which graphics.gd/startup links to.

//go:linkname engine_new github.com/splizard/godot.c_gd_engine_new
func engine_new(argc int32, argv **int8) word

//go:linkname engine_start github.com/splizard/godot.c_gd_engine_start
func engine_start(engine word) uint8

//go:linkname engine_iteration github.com/splizard/godot.c_gd_engine_iteration
func engine_iteration(engine word) uint8

//go:linkname engine_free github.com/splizard/godot.c_gd_engine_free
func engine_free(engine word)

// engineNew returns the engine's instance (see classdb/Startup), or null if it
// could not be made, or has nothing to do with these arguments but report.
func engineNew(args []string) Object {
	argv := make([]*int8, len(args)+1)
	for i, arg := range args {
		argv[i] = ctext(arg)
	}
	return Object{raw: engine_new(int32(len(args)), &argv[0])}
}

// engineStart starts an engine, and reports whether there is one to run.
func engineStart(engine Object) bool { return engine_start(engine.raw) != 0 }

// engineIteration runs a frame, and reports whether it was the last.
func engineIteration(engine Object) bool { return engine_iteration(engine.raw) != 0 }

// engineFree stops and frees an engine.
func engineFree(engine Object) { engine_free(engine.raw) }

// Property and method lists.

//go:linkname properties_new github.com/splizard/godot.c_gd_properties_new
func properties_new(capacity int64) word

//go:linkname properties_push github.com/splizard/godot.c_gd_properties_push
func properties_push(list word, vtype uint32, name, class *word, hint uint32, hintString *word, usage, meta uint32)

//go:linkname properties_free github.com/splizard/godot.c_gd_properties_free
func properties_free(list word)

//go:linkname properties_type github.com/splizard/godot.c_gd_properties_type
func properties_type(list word) uint32

//go:linkname properties_hint github.com/splizard/godot.c_gd_properties_hint
func properties_hint(list word) uint32

//go:linkname properties_usage github.com/splizard/godot.c_gd_properties_usage
func properties_usage(list word) uint32

//go:linkname properties_text github.com/splizard/godot.c_gd_properties_text
func properties_text(list word, name, class, hintString *word)

//go:linkname properties_set github.com/splizard/godot.c_gd_properties_set
func properties_set(list word, vtype uint32, name, class *word, hint uint32, hintString *word, usage uint32)

//go:linkname methods_new github.com/splizard/godot.c_gd_methods_new
func methods_new(capacity int64) word

//go:linkname methods_push github.com/splizard/godot.c_gd_methods_push
func methods_push(list word, name *word, function uint64, flags uint32, result, args word, defaultCount int64, defaults **Variant)

//go:linkname methods_free github.com/splizard/godot.c_gd_methods_free
func methods_free(list word)

func gd_property_list_new(capacity int64) word { return properties_new(capacity) }
func gd_property_list_push(list word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32, meta uint32) {
	properties_push(list, vtype, &name, &class_name, hint, &hint_string, usage, meta)
}
func gd_property_list_free(list word)         { properties_free(list) }
func gd_property_info_type(info word) uint32  { return properties_type(info) }
func gd_property_info_hint(info word) uint32  { return properties_hint(info) }
func gd_property_info_usage(info word) uint32 { return properties_usage(info) }
func gd_property_info_name(info word) word {
	name, _, _ := propertyText(info)
	return name
}
func gd_property_info_class_name(info word) word {
	_, class, _ := propertyText(info)
	return class
}
func gd_property_info_hint_string(info word) word {
	_, _, hint := propertyText(info)
	return hint
}

// propertyText returns the text of the last property of a list, which is the
// list's: the copies are let go of before they are returned, and what is
// returned is read first, as a destructor leaves what it destroys empty.
func propertyText(list word) (name, class, hint word) {
	properties_text(list, &name, &class, &hint)
	listName, listClass, listHint := name, class, hint
	string_name_destroy(unsafe.Pointer(&name))
	string_name_destroy(unsafe.Pointer(&class))
	string_destroy(unsafe.Pointer(&hint))
	return listName, listClass, listHint
}
func gd_property_info_set(info word, vtype uint32, name word, class_name word, hint uint32, hint_string word, usage uint32) {
	properties_set(info, vtype, &name, &class_name, hint, &hint_string, usage)
}
func gd_method_list_new(capacity int64) word { return methods_new(capacity) }
func gd_method_list_push(list word, name word, function token, flags uint32, result word, arguments word, default_count int64, defaults Pointer) {
	var first **Variant
	if default_count > 0 {
		frame := make([]*Variant, default_count)
		for i := range frame {
			frame[i] = (*Variant)(unsafe.Add(defaults.raw, uintptr(i)*unsafe.Sizeof(Variant{})))
		}
		first = &frame[0]
	}
	methods_push(list, &name, uint64(function), flags, result, arguments, default_count, first)
}
func gd_method_list_free(list word) { methods_free(list) }

// Classes.

//go:linkname class_register github.com/splizard/godot.c_gd_class_register
func class_register(name, parent *word, id uint64, isVirtual, isAbstract, isExposed, isRuntime uint8, icon *word)

//go:linkname class_unregister github.com/splizard/godot.c_gd_class_unregister
func class_unregister(name *word)

//go:linkname class_register_methods github.com/splizard/godot.c_gd_class_register_methods
func class_register_methods(name *word, list word)

//go:linkname class_register_virtual github.com/splizard/godot.c_gd_class_register_virtual
func class_register_virtual(name, method *word, flags uint32, result, args word)

//go:linkname class_register_constant github.com/splizard/godot.c_gd_class_register_constant
func class_register_constant(name, enum, constant *word, value int64, bitfield uint8)

//go:linkname class_register_property github.com/splizard/godot.c_gd_class_register_property
func class_register_property(name *word, property word, setter, getter *word, index int64)

//go:linkname class_register_group github.com/splizard/godot.c_gd_class_register_group
func class_register_group(name, group, prefix *word, sub uint8)

//go:linkname class_register_signal github.com/splizard/godot.c_gd_class_register_signal
func class_register_signal(name, signal *word, args word)

//go:linkname instance_assign github.com/splizard/godot.c_gd_instance_assign
func instance_assign(object word, class *word, id uint64)

//go:linkname instance_id github.com/splizard/godot.c_gd_instance_id
func instance_id(object word) uint64

//go:linkname ref_assign github.com/splizard/godot.c_gd_ref_assign
func ref_assign(ref unsafe.Pointer, object word)

func gd_class_register(name word, parent word, id token, is_virtual bool, is_abstract bool, is_exposed bool, is_runtime bool, icon_path word) {
	class_register(&name, &parent, uint64(id), bool8(is_virtual), bool8(is_abstract), bool8(is_exposed), bool8(is_runtime), &icon_path)
}
func gd_class_unregister(name word) { class_unregister(&name) }
func gd_class_register_methods(class_name word, methods word) {
	class_register_methods(&class_name, methods)
}
func gd_class_register_virtual(class_name word, method word, flags uint32, result word, arguments word) {
	class_register_virtual(&class_name, &method, flags, result, arguments)
}
func gd_class_register_constant(class_name word, enum_name word, constant word, value int64, bitfield bool) {
	class_register_constant(&class_name, &enum_name, &constant, value, bool8(bitfield))
}
func gd_class_register_property(class_name word, property word, setter word, getter word) {
	class_register_property(&class_name, property, &setter, &getter, -1)
}
func gd_class_register_property_indexed(class_name word, property word, setter word, getter word, index int64) {
	class_register_property(&class_name, property, &setter, &getter, index)
}
func gd_class_register_property_group(class_name word, group word, prefix word) {
	class_register_group(&class_name, &group, &prefix, 0)
}
func gd_class_register_property_subgroup(class_name word, subgroup word, prefix word) {
	class_register_group(&class_name, &subgroup, &prefix, 1)
}
func gd_class_register_signal(class_name word, signal word, arguments word) {
	class_register_signal(&class_name, &signal, arguments)
}
func gd_object_set_instance(object word, class_name word, instance token) {
	instance_assign(object, &class_name, uint64(instance))
}
func gd_object_set_instance_id(object word, class_name word, instance token) {
	instance_assign(object, &class_name, uint64(instance))
}

// gd_object_association returns the id of the instance that an object of one
// of the program's classes has, which is what the engine has it by, or what
// else is associated with the object.
func gd_object_association(object word, create bool) token {
	if id := instance_id(object); id != 0 {
		return token(id)
	}
	return token(association_get(object, bool8(create)))
}
func gd_object_associate(object word, association token) {
	association_set(object, uint64(association))
}
func gd_object_dissociate(object word) { association_free(object) }

func gd_ref_set(ref MutablePointer, object word) { ref_assign(ref.raw, object) }

//go:linkname association_set github.com/splizard/godot.c_gd_association_set
func association_set(object word, association uint64)

//go:linkname association_get github.com/splizard/godot.c_gd_association_get
func association_get(object word, create uint8) uint64

//go:linkname association_free github.com/splizard/godot.c_gd_association_free
func association_free(object word)

// Callables.

//go:linkname callable_make github.com/splizard/godot.c_gd_callable_make
func callable_make(result *callableWords, id, object uint64)

//go:linkname callable_id github.com/splizard/godot.c_gd_callable_id
func callable_id(callable *callableWords) uint64

func gd_callable_new(id token, object_id uint64, result *Callable) {
	callable_make(&result.raw, uint64(id), object_id)
}
func gd_callable_get_id(callable callableWords) token { return token(callable_id(&callable)) }
