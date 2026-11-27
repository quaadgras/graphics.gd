//go:build cgo && !wasm

package gdunsafe

// The callbacks of gd.h, exported to C with a go_ prefix (see
// gdunsafe_cgo.go). This file only needs the header's types.

/*
#define GD_CALLBACK(result, name, params)
#include "gd.h"
*/
import "C"

import (
	"graphics.gd/internal/threadcheck"
	"unsafe"

	"graphics.gd/variant"
)

func goName(name C.gd_string_name) StringName { return StringName{raw: uintptr(name.opaque)} }
func goObject(obj C.gd_object) Object         { return Object{raw: uintptr(obj.opaque)} }
func goVariants(args **C.gd_variant, count C.int64_t) Variants {
	return Variants{first: PointerTo[PointerTo[Variant]](uintptr(unsafe.Pointer(args))), count: int(count)}
}

// setResult hands a variant and an error to the engine.
func setResult(result *C.gd_variant, v Variant, err *C.gd_call_error, e Error) {
	*(*Variant)(unsafe.Pointer(result)) = v
	*(*Error)(unsafe.Pointer(err)) = e
}

// Lifecycle.

//export go_gd_on_engine_init
func go_gd_on_engine_init(level C.gd_init_level) {
	threadcheck.Mark()
	if extension != nil {
		extension.EngineInit(InitializationLevel(level))
	}
}

//export go_gd_on_engine_exit
func go_gd_on_engine_exit(level C.gd_init_level) {
	threadcheck.Mark()
	if extension != nil {
		extension.EngineExit(InitializationLevel(level))
	}
}

//export go_gd_on_first_frame
func go_gd_on_first_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.FirstFrame()
	}
}

//export go_gd_on_every_frame
func go_gd_on_every_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.EveryFrame()
	}
}

//export go_gd_on_final_frame
func go_gd_on_final_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.FinalFrame()
	}
}

// Classes.

//export go_gd_on_class_create
func go_gd_on_class_create(id C.gd_class_id, notify C.bool) C.gd_object {
	threadcheck.Mark()
	if byID(uintptr(id)) {
		return C.gd_object{opaque: C.uintptr_t(extension.ClassCreate(ClassID(id), bool(notify)).raw)}
	}
	return C.gd_object{opaque: C.uintptr_t(classes.Get(untagged(uintptr(id))).Create(bool(notify)).raw)}
}

//export go_gd_on_class_recreate
func go_gd_on_class_recreate(id C.gd_class_id, object C.gd_object) C.gd_instance_id {
	threadcheck.Mark()
	if byID(uintptr(id)) {
		return C.gd_instance_id(extension.ClassRecreate(ClassID(id), goObject(object)))
	}
	instance := classes.Get(untagged(uintptr(id))).Recreate(goObject(object))
	if instance == nil {
		return 0
	}
	return C.gd_instance_id(tagged(instances.New(instance)))
}

//export go_gd_on_class_virtual
func go_gd_on_class_virtual(id C.gd_class_id, method C.gd_string_name, hash C.uint32_t) C.gd_function_id {
	threadcheck.Mark()
	if byID(uintptr(id)) {
		return C.gd_function_id(extension.ClassVirtual(ClassID(id), goName(method), uint32(hash)))
	}
	key := virtualKey{class: uintptr(id), name: uintptr(method.opaque), hash: uint32(hash)}
	if handle, ok := virtuals.Lookup(key); ok {
		return C.gd_function_id(handle)
	}
	var handle uintptr
	if fn := classes.Get(untagged(uintptr(id))).Virtual(goName(method), uint32(hash)); fn != nil {
		handle = tagged(functions.New(fn))
	}
	virtuals.Insert(key, handle)
	return C.gd_function_id(handle)
}

// Instances.

//export go_gd_on_instance_set_v
func go_gd_on_instance_set_v(instance C.gd_instance_id, property C.gd_string_name, value C.gd_variant) C.bool {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		return C.bool(extension.InstanceSet(InstanceID(instance), goName(property), *(*Variant)(unsafe.Pointer(&value))))
	}
	return C.bool(instances.Get(untagged(uintptr(instance))).Set(goName(property), *(*Variant)(unsafe.Pointer(&value))))
}

//export go_gd_on_instance_get
func go_gd_on_instance_get(instance C.gd_instance_id, property C.gd_string_name, result *C.gd_variant) C.bool {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		v, ok := extension.InstanceGet(InstanceID(instance), goName(property))
		if ok {
			*(*Variant)(unsafe.Pointer(result)) = v
		}
		return C.bool(ok)
	}
	v, ok := instances.Get(untagged(uintptr(instance))).Get(goName(property))
	if ok {
		*(*Variant)(unsafe.Pointer(result)) = v
	}
	return C.bool(ok)
}

//export go_gd_on_instance_property_list
func go_gd_on_instance_property_list(instance C.gd_instance_id) C.gd_property_list {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		return C.gd_property_list{opaque: C.uintptr_t(extension.InstancePropertyList(InstanceID(instance)).raw)}
	}
	return C.gd_property_list{opaque: C.uintptr_t(instances.Get(untagged(uintptr(instance))).PropertyList().raw)}
}

//export go_gd_on_instance_property_has_default
func go_gd_on_instance_property_has_default(instance C.gd_instance_id, property C.gd_string_name) C.bool {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		return C.bool(extension.InstanceHasDefault(InstanceID(instance), goName(property)))
	}
	return C.bool(instances.Get(untagged(uintptr(instance))).HasDefault(goName(property)))
}

//export go_gd_on_instance_property_get_default
func go_gd_on_instance_property_get_default(instance C.gd_instance_id, property C.gd_string_name, result *C.gd_variant) C.bool {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		v, ok := extension.InstanceGetDefault(InstanceID(instance), goName(property))
		if ok {
			*(*Variant)(unsafe.Pointer(result)) = v
		}
		return C.bool(ok)
	}
	v, ok := instances.Get(untagged(uintptr(instance))).GetDefault(goName(property))
	if ok {
		*(*Variant)(unsafe.Pointer(result)) = v
	}
	return C.bool(ok)
}

//export go_gd_on_instance_property_validation
func go_gd_on_instance_property_validation(instance C.gd_instance_id, info C.gd_property_list) C.bool {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		property := propertyInfo(uintptr(info.opaque))
		before := property
		if !extension.InstanceValidateProperty(InstanceID(instance), &property) {
			return false
		}
		if property != before {
			gd_property_info_set(uintptr(info.opaque), uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
		}
		return true
	}
	property := propertyInfo(uintptr(info.opaque))
	if !instances.Get(untagged(uintptr(instance))).ValidateProperty(&property) {
		return false
	}
	gd_property_info_set(uintptr(info.opaque), uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	return true
}

//export go_gd_on_instance_notification
func go_gd_on_instance_notification(instance C.gd_instance_id, what C.int32_t, reversed C.bool) {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		extension.InstanceNotification(InstanceID(instance), int32(what), bool(reversed))
		return
	}
	instances.Get(untagged(uintptr(instance))).Notification(int32(what), bool(reversed))
}

//export go_gd_on_instance_to_string
func go_gd_on_instance_to_string(instance C.gd_instance_id) C.gd_string {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		return C.gd_string{opaque: C.uintptr_t(extension.InstanceString(InstanceID(instance)).raw)}
	}
	return C.gd_string{opaque: C.uintptr_t(instances.Get(untagged(uintptr(instance))).UnsafeString().raw)}
}

//export go_gd_on_instance_reference
func go_gd_on_instance_reference(instance C.gd_instance_id, increment C.bool) {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		extension.InstanceReference(InstanceID(instance), bool(increment))
		return
	}
	instances.Get(untagged(uintptr(instance))).Reference(bool(increment))
}

//export go_gd_on_instance_free
func go_gd_on_instance_free(instance C.gd_instance_id) {
	threadcheck.Mark()
	if byID(uintptr(instance)) {
		extension.InstanceFree(InstanceID(instance))
		return
	}
	if freed, ok := instances.Get(untagged(uintptr(instance))).(interface{ Free() }); ok {
		freed.Free()
	}
	instances.Del(untagged(uintptr(instance)))
}

//export go_gd_on_instance_virtual_call
func go_gd_on_instance_virtual_call(instance C.gd_instance_id, method C.gd_string_name, function C.gd_function_id, args *unsafe.Pointer, result unsafe.Pointer) {
	threadcheck.Mark()
	if byID(uintptr(function)) {
		extension.VirtualCall(InstanceID(instance), FunctionID(function), PointerTo[Pointer](uintptr(unsafe.Pointer(args))), MutablePointer(uintptr(result)))
		return
	}
	functions.Get(untagged(uintptr(function))).PointerCall(instances.Get(untagged(uintptr(instance))),
		PointerTo[Pointer](uintptr(unsafe.Pointer(args))), MutablePointer(uintptr(result)))
}

//export go_gd_on_instance_checked_call
func go_gd_on_instance_checked_call(instance C.gd_instance_id, function C.gd_function_id, args *unsafe.Pointer, result unsafe.Pointer) {
	threadcheck.Mark()
	if byID(uintptr(function)) {
		extension.PointerCall(InstanceID(instance), FunctionID(function), PointerTo[Pointer](uintptr(unsafe.Pointer(args))), MutablePointer(uintptr(result)))
		return
	}
	functions.Get(untagged(uintptr(function))).PointerCall(instances.Get(untagged(uintptr(instance))),
		PointerTo[Pointer](uintptr(unsafe.Pointer(args))), MutablePointer(uintptr(result)))
}

//export go_gd_on_instance_dynamic_call
func go_gd_on_instance_dynamic_call(instance C.gd_instance_id, function C.gd_function_id, count C.int64_t, args **C.gd_variant, result *C.gd_variant, err *C.gd_call_error) {
	threadcheck.Mark()
	if byID(uintptr(function)) {
		v, e := extension.DynamicCall(InstanceID(instance), FunctionID(function), goVariants(args, count))
		setResult(result, v, err, e)
		return
	}
	v, e := functions.Get(untagged(uintptr(function))).DynamicCall(instances.Get(untagged(uintptr(instance))), goVariants(args, count))
	setResult(result, v, err, e)
}

// Bindings.

//export go_gd_on_binding_created
func go_gd_on_binding_created(object C.gd_object) C.gd_binding_id {
	threadcheck.Mark()
	if extension == nil {
		return 0
	}
	binding := extension.BindingCreated(goObject(object))
	if binding == nil {
		return 0
	}
	return C.gd_binding_id(bindings.New(binding))
}

//export go_gd_on_binding_removed
func go_gd_on_binding_removed(object C.gd_object, binding C.gd_binding_id) {
	threadcheck.Mark()
	if binding == 0 {
		return
	}
	bindings.Get(uintptr(binding)).Removed()
	bindings.Del(uintptr(binding))
}

//export go_gd_on_binding_reference
func go_gd_on_binding_reference(binding C.gd_binding_id, reference C.bool) C.bool {
	threadcheck.Mark()
	if binding == 0 {
		return true
	}
	return C.bool(bindings.Get(uintptr(binding)).ReferenceCount(bool(reference)))
}

// Callables.

//export go_gd_on_callable_call
func go_gd_on_callable_call(id C.gd_callable_id, count C.int64_t, args **C.gd_variant, result *C.gd_variant, err *C.gd_call_error) {
	threadcheck.Mark()
	v, e := callables.Get(uintptr(id)).Call(goVariants(args, count))
	setResult(result, v, err, e)
}

//export go_gd_on_callable_is_valid
func go_gd_on_callable_is_valid(id C.gd_callable_id) C.bool {
	threadcheck.Mark()
	return C.bool(callables.Get(uintptr(id)).IsValid())
}

//export go_gd_on_callable_free
func go_gd_on_callable_free(id C.gd_callable_id) {
	threadcheck.Mark()
	if freed, ok := callables.Get(uintptr(id)).(interface{ Free() }); ok {
		freed.Free()
	}
	callables.Del(uintptr(id))
}

//export go_gd_on_callable_hash
func go_gd_on_callable_hash(id C.gd_callable_id) C.uint32_t {
	threadcheck.Mark()
	return C.uint32_t(callables.Get(uintptr(id)).Hash())
}

//export go_gd_on_callable_equal
func go_gd_on_callable_equal(a, b C.gd_callable_id) C.bool {
	threadcheck.Mark()
	return C.bool(callables.Get(uintptr(a)).Compare(callables.Get(uintptr(b))) == 0)
}

//export go_gd_on_callable_less_than
func go_gd_on_callable_less_than(a, b C.gd_callable_id) C.bool {
	threadcheck.Mark()
	return C.bool(callables.Get(uintptr(a)).Compare(callables.Get(uintptr(b))) < 0)
}

//export go_gd_on_callable_to_string
func go_gd_on_callable_to_string(id C.gd_callable_id) C.gd_string {
	threadcheck.Mark()
	return C.gd_string{opaque: C.uintptr_t(callables.Get(uintptr(id)).UnsafeString().raw)}
}

//export go_gd_on_callable_argument_count
func go_gd_on_callable_argument_count(id C.gd_callable_id) C.int64_t {
	threadcheck.Mark()
	return C.int64_t(callables.Get(uintptr(id)).ArgumentCount())
}

// Scripts.

func script(instance C.gd_instance_id) ExtensionScript {
	impl, _ := instances.Get(untagged(uintptr(instance))).(ExtensionScript)
	return impl
}

//export go_gd_on_script_is_category
func go_gd_on_script_is_category(instance C.gd_instance_id, info C.gd_property_list) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return false
	}
	property := propertyInfo(uintptr(info.opaque))
	if !impl.IsCategory(&property) {
		return false
	}
	gd_property_info_set(uintptr(info.opaque), uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	return true
}

//export go_gd_on_script_get_owner
func go_gd_on_script_get_owner(instance C.gd_instance_id) C.gd_object {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return C.gd_object{}
	}
	return C.gd_object{opaque: C.uintptr_t(impl.Owner().raw)}
}

//export go_gd_on_script_get_property_state
func go_gd_on_script_get_property_state(instance C.gd_instance_id, add C.gd_script_property_adder, userdata C.gd_addr) {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return
	}
	impl.PropertyState(func(property StringName, value Variant) bool {
		gd_script_property_add(uintptr(add.opaque), Pointer(userdata), property.raw, value)
		return true
	})
}

//export go_gd_on_script_get_property_type
func go_gd_on_script_get_property_type(instance C.gd_instance_id, property C.gd_string_name, valid *C.bool) C.gd_type {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		*valid = false
		return C.gd_type(variant.TypeNil)
	}
	vtype, ok := impl.PropertyType(goName(property))
	*valid = C.bool(ok)
	return C.gd_type(vtype)
}

//export go_gd_on_script_set_fallback_v
func go_gd_on_script_set_fallback_v(instance C.gd_instance_id, property C.gd_string_name, value C.gd_variant) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	return C.bool(impl != nil && impl.SetFallback(goName(property), *(*Variant)(unsafe.Pointer(&value))))
}

//export go_gd_on_script_get_fallback
func go_gd_on_script_get_fallback(instance C.gd_instance_id, property C.gd_string_name, result *C.gd_variant) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return false
	}
	v, ok := impl.GetFallback(goName(property))
	if ok {
		*(*Variant)(unsafe.Pointer(result)) = v
	}
	return C.bool(ok)
}

//export go_gd_on_script_get_method_list
func go_gd_on_script_get_method_list(instance C.gd_instance_id) C.gd_method_list {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return C.gd_method_list{}
	}
	return C.gd_method_list{opaque: C.uintptr_t(impl.MethodList().raw)}
}

//export go_gd_on_script_reference
func go_gd_on_script_reference(instance C.gd_instance_id, increment C.bool) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	return C.bool(impl == nil || impl.ReferenceCount(bool(increment)))
}

//export go_gd_on_script_has_method
func go_gd_on_script_has_method(instance C.gd_instance_id, method C.gd_string_name) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	return C.bool(impl != nil && impl.HasMethod(goName(method)))
}

//export go_gd_on_script_method_argument_count
func go_gd_on_script_method_argument_count(instance C.gd_instance_id, method C.gd_string_name) C.int64_t {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return 0
	}
	return C.int64_t(impl.MethodArgumentCount(goName(method)))
}

//export go_gd_on_script_call
func go_gd_on_script_call(instance C.gd_instance_id, method C.gd_string_name, count C.int64_t, args **C.gd_variant, result *C.gd_variant, err *C.gd_call_error) {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		setResult(result, Nil(), err, InstanceIsNull())
		return
	}
	v, e := impl.Call(goName(method), goVariants(args, count))
	setResult(result, v, err, e)
}

//export go_gd_on_script_get
func go_gd_on_script_get(instance C.gd_instance_id) C.gd_object {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return C.gd_object{}
	}
	return C.gd_object{opaque: C.uintptr_t(impl.Script().raw)}
}

//export go_gd_on_script_is_placeholder
func go_gd_on_script_is_placeholder(instance C.gd_instance_id) C.bool {
	threadcheck.Mark()
	impl := script(instance)
	return C.bool(impl != nil && impl.IsPlaceholder())
}

//export go_gd_on_script_get_language
func go_gd_on_script_get_language(instance C.gd_instance_id) C.gd_object {
	threadcheck.Mark()
	impl := script(instance)
	if impl == nil {
		return C.gd_object{}
	}
	return C.gd_object{opaque: C.uintptr_t(impl.Language().raw)}
}

// Editor.

//export go_gd_on_editor_classes_used
func go_gd_on_editor_classes_used(classes *C.gd_packed_array) {
	threadcheck.Mark()
	if extension != nil {
		extension.EditorClassesUsed((*PackedArray[String])(unsafe.Pointer(classes)))
	}
}

// Tasks.

//export go_gd_on_task
func go_gd_on_task(id C.gd_task_id) {
	threadcheck.Mark()
	t := tasks.Get(uintptr(id))
	t.single()
	tasks.Del(uintptr(id))
}

//export go_gd_on_group_task
func go_gd_on_group_task(id C.gd_task_id, index C.uint32_t) {
	threadcheck.Mark()
	t := tasks.Get(uintptr(id))
	t.group(int(index))
	if t.left.Add(-1) == 0 {
		tasks.Del(uintptr(id))
	}
}
