//go:build cpp && !precision_double

package gdunsafe

// What the engine calls in the cpp build, as the engine's compiler_gd/gdunsafe.cpp
// declares it.

import (
	"unsafe"

	"graphics.gd/internal/threadcheck"
)

func variantsAt(args **Variant, count int64) Variants {
	return Variants{first: PointerTo[PointerTo[Variant]]{unsafe.Pointer(args)}, count: int(count)}
}

// Lifecycle.

//go:linkname on_engine_init github.com/splizard/godot.c_gd_on_engine_init
func on_engine_init(level uint32) {
	threadcheck.Mark()
	if extension != nil {
		extension.EngineInit(InitializationLevel(level))
	}
}

//go:linkname on_engine_exit github.com/splizard/godot.c_gd_on_engine_exit
func on_engine_exit(level uint32) {
	threadcheck.Mark()
	if extension != nil {
		extension.EngineExit(InitializationLevel(level))
	}
}

//go:linkname on_first_frame github.com/splizard/godot.c_gd_on_first_frame
func on_first_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.FirstFrame()
	}
}

//go:linkname on_every_frame github.com/splizard/godot.c_gd_on_every_frame
func on_every_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.EveryFrame()
	}
}

//go:linkname on_final_frame github.com/splizard/godot.c_gd_on_final_frame
func on_final_frame() {
	threadcheck.Mark()
	if extension != nil {
		extension.FinalFrame()
	}
}

// Classes.

//go:linkname on_class_create github.com/splizard/godot.c_gd_on_class_create
func on_class_create(id uint64, notify uint8) word {
	threadcheck.Mark()
	if byID(token(id)) {
		return ids.ClassCreate(uintptr(id), notify != 0).raw
	}
	return classes.Get(untagged(token(id))).Create(notify != 0).raw
}

//go:linkname on_class_virtual github.com/splizard/godot.c_gd_on_class_virtual
func on_class_virtual(id uint64, method *word, hash uint32) uint64 {
	threadcheck.Mark()
	name := StringName{raw: *method}
	if byID(token(id)) {
		return uint64(ids.ClassVirtual(uintptr(id), name, hash))
	}
	key := virtualKey{class: token(id), name: name.raw, hash: hash}
	if handle, ok := virtuals.Lookup(key); ok {
		return uint64(handle)
	}
	var handle token
	if fn := classes.Get(untagged(token(id))).Virtual(name, hash); fn != nil {
		handle = tagged(functions.New(fn))
	}
	virtuals.Insert(key, handle)
	return uint64(handle)
}

// Instances.

//go:linkname on_instance_set github.com/splizard/godot.c_gd_on_instance_set
func on_instance_set(instance uint64, property *word, value *Variant) uint8 {
	threadcheck.Mark()
	name := StringName{raw: *property}
	if byID(token(instance)) {
		return bool8(ids.InstanceSet(uintptr(instance), name, *value))
	}
	return bool8(instances.Get(untagged(token(instance))).Set(name, *value))
}

//go:linkname on_instance_get github.com/splizard/godot.c_gd_on_instance_get
func on_instance_get(instance uint64, property *word, result *Variant) uint8 {
	threadcheck.Mark()
	var v Variant
	var ok bool
	if byID(token(instance)) {
		v, ok = ids.InstanceGet(uintptr(instance), StringName{raw: *property})
	} else {
		v, ok = instances.Get(untagged(token(instance))).Get(StringName{raw: *property})
	}
	if ok {
		*result = v
	}
	return bool8(ok)
}

//go:linkname on_instance_property_list github.com/splizard/godot.c_gd_on_instance_property_list
func on_instance_property_list(instance uint64) word {
	threadcheck.Mark()
	if byID(token(instance)) {
		return ids.InstancePropertyList(uintptr(instance)).raw
	}
	return instances.Get(untagged(token(instance))).PropertyList().raw
}

//go:linkname on_instance_property_has_default github.com/splizard/godot.c_gd_on_instance_property_has_default
func on_instance_property_has_default(instance uint64, property *word) uint8 {
	threadcheck.Mark()
	if byID(token(instance)) {
		return bool8(ids.InstanceHasDefault(uintptr(instance), StringName{raw: *property}))
	}
	return bool8(instances.Get(untagged(token(instance))).HasDefault(StringName{raw: *property}))
}

//go:linkname on_instance_property_get_default github.com/splizard/godot.c_gd_on_instance_property_get_default
func on_instance_property_get_default(instance uint64, property *word, result *Variant) uint8 {
	threadcheck.Mark()
	var v Variant
	var ok bool
	if byID(token(instance)) {
		v, ok = ids.InstanceGetDefault(uintptr(instance), StringName{raw: *property})
	} else {
		v, ok = instances.Get(untagged(token(instance))).GetDefault(StringName{raw: *property})
	}
	if ok {
		*result = v
	}
	return bool8(ok)
}

//go:linkname on_instance_property_validation github.com/splizard/godot.c_gd_on_instance_property_validation
func on_instance_property_validation(instance uint64, info word) uint8 {
	threadcheck.Mark()
	property := propertyInfo(info)
	before := property
	var ok bool
	if byID(token(instance)) {
		ok = ids.InstanceValidateProperty(uintptr(instance), &property)
	} else {
		ok = instances.Get(untagged(token(instance))).ValidateProperty(&property)
	}
	if ok && property != before {
		gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	}
	return bool8(ok)
}

//go:linkname on_instance_notification github.com/splizard/godot.c_gd_on_instance_notification
func on_instance_notification(instance uint64, what int32, reversed uint8) {
	threadcheck.Mark()
	if byID(token(instance)) {
		ids.InstanceNotification(uintptr(instance), what, reversed != 0)
		return
	}
	instances.Get(untagged(token(instance))).Notification(what, reversed != 0)
}

//go:linkname on_instance_to_string github.com/splizard/godot.c_gd_on_instance_to_string
func on_instance_to_string(instance uint64, result *word) uint8 {
	threadcheck.Mark()
	var s String
	if byID(token(instance)) {
		s = ids.InstanceString(uintptr(instance))
	} else {
		s = instances.Get(untagged(token(instance))).EngineString()
	}
	if s.raw == nil {
		return 0
	}
	*result = s.raw // which was empty
	return 1
}

//go:linkname on_instance_reference github.com/splizard/godot.c_gd_on_instance_reference
func on_instance_reference(instance uint64, increment uint8) {
	threadcheck.Mark()
	if byID(token(instance)) {
		ids.InstanceReference(uintptr(instance), increment != 0)
		return
	}
	instances.Get(untagged(token(instance))).Reference(increment != 0)
}

//go:linkname on_instance_free github.com/splizard/godot.c_gd_on_instance_free
func on_instance_free(instance uint64) {
	threadcheck.Mark()
	if byID(token(instance)) {
		ids.InstanceFree(uintptr(instance))
		return
	}
	if freed, ok := instances.Get(untagged(token(instance))).(interface{ Free() }); ok {
		freed.Free()
	}
	instances.Del(untagged(token(instance)))
}

//go:linkname on_instance_virtual_call github.com/splizard/godot.c_gd_on_instance_virtual_call
func on_instance_virtual_call(instance, function uint64, args *unsafe.Pointer, result unsafe.Pointer) {
	threadcheck.Mark()
	first, dest := PointerTo[Pointer]{unsafe.Pointer(args)}, MutablePointer{result}
	if byID(token(function)) {
		ids.VirtualCall(uintptr(instance), uintptr(function), first, dest)
		return
	}
	functions.Get(untagged(token(function))).PointerCall(instances.Get(untagged(token(instance))), first, dest)
}

//go:linkname on_instance_checked_call github.com/splizard/godot.c_gd_on_instance_checked_call
func on_instance_checked_call(instance, function uint64, args *unsafe.Pointer, result unsafe.Pointer) {
	threadcheck.Mark()
	first, dest := PointerTo[Pointer]{unsafe.Pointer(args)}, MutablePointer{result}
	if byID(token(function)) {
		ids.PointerCall(uintptr(instance), uintptr(function), first, dest)
		return
	}
	functions.Get(untagged(token(function))).PointerCall(instances.Get(untagged(token(instance))), first, dest)
}

//go:linkname on_instance_dynamic_call github.com/splizard/godot.c_gd_on_instance_dynamic_call
func on_instance_dynamic_call(instance, function uint64, count int64, args **Variant, result *Variant, err *Error) {
	threadcheck.Mark()
	if byID(token(function)) {
		*result, *err = ids.DynamicCall(uintptr(instance), uintptr(function), variantsAt(args, count))
		return
	}
	*result, *err = functions.Get(untagged(token(function))).DynamicCall(instances.Get(untagged(token(instance))), variantsAt(args, count))
}

// Callables.

//go:linkname on_callable_call github.com/splizard/godot.c_gd_on_callable_call
func on_callable_call(id uint64, count int64, args **Variant, result *Variant, err *Error) {
	threadcheck.Mark()
	*result, *err = callables.Get(token(id)).Call(variantsAt(args, count))
}

//go:linkname on_callable_is_valid github.com/splizard/godot.c_gd_on_callable_is_valid
func on_callable_is_valid(id uint64) uint8 {
	threadcheck.Mark()
	return bool8(callables.Get(token(id)).IsValid())
}

//go:linkname on_callable_free github.com/splizard/godot.c_gd_on_callable_free
func on_callable_free(id uint64) {
	threadcheck.Mark()
	if freed, ok := callables.Get(token(id)).(interface{ Free() }); ok {
		freed.Free()
	}
	callables.Del(token(id))
}

//go:linkname on_callable_hash github.com/splizard/godot.c_gd_on_callable_hash
func on_callable_hash(id uint64) uint32 {
	threadcheck.Mark()
	return callables.Get(token(id)).Hash()
}

//go:linkname on_callable_equal github.com/splizard/godot.c_gd_on_callable_equal
func on_callable_equal(a, b uint64) uint8 {
	threadcheck.Mark()
	return bool8(callables.Get(token(a)).Compare(callables.Get(token(b))) == 0)
}

//go:linkname on_callable_less_than github.com/splizard/godot.c_gd_on_callable_less_than
func on_callable_less_than(a, b uint64) uint8 {
	threadcheck.Mark()
	return bool8(callables.Get(token(a)).Compare(callables.Get(token(b))) < 0)
}

//go:linkname on_callable_to_string github.com/splizard/godot.c_gd_on_callable_to_string
func on_callable_to_string(id uint64, result *word) uint8 {
	threadcheck.Mark()
	s := callables.Get(token(id)).EngineString()
	if s.raw == nil {
		return 0
	}
	*result = s.raw // which was empty
	return 1
}

//go:linkname on_callable_argument_count github.com/splizard/godot.c_gd_on_callable_argument_count
func on_callable_argument_count(id uint64) int64 {
	threadcheck.Mark()
	return int64(callables.Get(token(id)).ArgumentCount())
}

// Associations.

//go:linkname on_association_created github.com/splizard/godot.c_gd_on_association_created
func on_association_created(object word) uint64 {
	if extension == nil {
		return 0
	}
	association := extension.NewAssociation(Object{raw: object})
	if association == nil {
		return 0
	}
	return uint64(associations.New(association))
}

//go:linkname on_association_removed github.com/splizard/godot.c_gd_on_association_removed
func on_association_removed(association uint64) {
	if association == 0 {
		return
	}
	associations.Get(token(association)).Removed()
	associations.Del(token(association))
}

//go:linkname on_association_reference github.com/splizard/godot.c_gd_on_association_reference
func on_association_reference(association uint64, increment uint8) uint8 {
	if association == 0 {
		return 1
	}
	return bool8(associations.Get(token(association)).Reference(increment != 0))
}

// Scripts.

func script(instance uint64) ScriptImplementation {
	impl, _ := instances.Get(untagged(token(instance))).(ScriptImplementation)
	return impl
}

//go:linkname on_script_is_category github.com/splizard/godot.c_gd_on_script_is_category
func on_script_is_category(instance uint64, info word) uint8 {
	impl := script(instance)
	if impl == nil {
		return 0
	}
	property := propertyInfo(info)
	if !impl.IsCategory(&property) {
		return 0
	}
	gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	return 1
}

//go:linkname on_script_get_owner github.com/splizard/godot.c_gd_on_script_get_owner
func on_script_get_owner(instance uint64) word {
	if impl := script(instance); impl != nil {
		return impl.Owner().raw
	}
	return nil
}

//go:linkname on_script_get_property_state github.com/splizard/godot.c_gd_on_script_get_property_state
func on_script_get_property_state(instance uint64, state word) {
	if impl := script(instance); impl != nil {
		impl.PropertyState(func(property StringName, value Variant) bool {
			gd_script_property_add(state, Pointer{}, property.raw, value)
			return true
		})
	}
}

//go:linkname on_script_get_property_type github.com/splizard/godot.c_gd_on_script_get_property_type
func on_script_get_property_type(instance uint64, property *word, valid *uint8) uint32 {
	impl := script(instance)
	if impl == nil {
		*valid = 0
		return 0
	}
	vtype, ok := impl.PropertyType(StringName{raw: *property})
	*valid = bool8(ok)
	return uint32(vtype)
}

//go:linkname on_script_set_fallback github.com/splizard/godot.c_gd_on_script_set_fallback
func on_script_set_fallback(instance uint64, property *word, value *Variant) uint8 {
	impl := script(instance)
	return bool8(impl != nil && impl.SetFallback(StringName{raw: *property}, *value))
}

//go:linkname on_script_get_fallback github.com/splizard/godot.c_gd_on_script_get_fallback
func on_script_get_fallback(instance uint64, property *word, result *Variant) uint8 {
	impl := script(instance)
	if impl == nil {
		return 0
	}
	v, ok := impl.GetFallback(StringName{raw: *property})
	if ok {
		*result = v
	}
	return bool8(ok)
}

//go:linkname on_script_get_method_list github.com/splizard/godot.c_gd_on_script_get_method_list
func on_script_get_method_list(instance uint64) word {
	if impl := script(instance); impl != nil {
		return impl.MethodList().raw
	}
	return nil
}

//go:linkname on_script_reference github.com/splizard/godot.c_gd_on_script_reference
func on_script_reference(instance uint64, increment uint8) uint8 {
	impl := script(instance)
	return bool8(impl == nil || impl.Reference(increment != 0))
}

//go:linkname on_script_has_method github.com/splizard/godot.c_gd_on_script_has_method
func on_script_has_method(instance uint64, method *word) uint8 {
	impl := script(instance)
	return bool8(impl != nil && impl.HasMethod(StringName{raw: *method}))
}

//go:linkname on_script_method_argument_count github.com/splizard/godot.c_gd_on_script_method_argument_count
func on_script_method_argument_count(instance uint64, method *word) int64 {
	if impl := script(instance); impl != nil {
		return int64(impl.MethodArgumentCount(StringName{raw: *method}))
	}
	return 0
}

//go:linkname on_script_call github.com/splizard/godot.c_gd_on_script_call
func on_script_call(instance uint64, method *word, count int64, args **Variant, result *Variant, err *Error) {
	impl := script(instance)
	if impl == nil {
		*result, *err = Variant{}, ErrInstanceIsNull()
		return
	}
	*result, *err = impl.Call(StringName{raw: *method}, variantsAt(args, count))
}

//go:linkname on_script_get github.com/splizard/godot.c_gd_on_script_get
func on_script_get(instance uint64) word {
	if impl := script(instance); impl != nil {
		return impl.Script().raw
	}
	return nil
}

//go:linkname on_script_is_placeholder github.com/splizard/godot.c_gd_on_script_is_placeholder
func on_script_is_placeholder(instance uint64) uint8 {
	impl := script(instance)
	return bool8(impl != nil && impl.IsPlaceholder())
}

//go:linkname on_script_get_language github.com/splizard/godot.c_gd_on_script_get_language
func on_script_get_language(instance uint64) word {
	if impl := script(instance); impl != nil {
		return impl.Language().raw
	}
	return nil
}

// The editor.

//go:linkname on_editor_classes_used github.com/splizard/godot.c_gd_on_editor_classes_used
func on_editor_classes_used(classes *PackedArray[String]) {
	if extension != nil {
		extension.EditorClassesUsed(classes)
	}
}

// Tasks, which run on the engine's threads.

//go:linkname on_task github.com/splizard/godot.c_gd_on_task
func on_task(id uint64) {
	t := tasks.Get(token(id))
	t.single()
	tasks.Del(token(id))
}

//go:linkname on_group_task github.com/splizard/godot.c_gd_on_group_task
func on_group_task(id uint64, index uint32) {
	t := tasks.Get(token(id))
	t.group(int(index))
	if t.left.Add(-1) == 0 {
		tasks.Del(token(id))
	}
}
