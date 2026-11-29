//go:build js

package gdunsafe

// The callbacks of gd.h, as this program exports them for engine.js to point
// the engine's at (see gdunsafe_js.go): the same as graphics.gd's cgo build
// has, with handles, ids and addresses in the engine as 32 bits, a variant
// passed by value as its words, and every result written where the engine
// said, in its memory. While one runs, its goroutine is the one that drives
// the frame (see graphics.gd/internal/threadcheck).

import (
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant"
)

func webName(name uint32) StringName { return StringName{raw: name} }
func webObject(obj uint32) Object    { return Object{raw: obj} }
func webVariants(args uint32, count int64) Variants {
	return Variants{first: PointerTo[PointerTo[Variant]](args), count: int(count)}
}

// webResult hands a variant and an error to the engine.
func webResult(result uint32, v Variant, err uint32, e Error) {
	MutablePointerTo[Variant](result).Set(v)
	MutablePointerTo[Error](err).Set(e)
}

// webVariantResult hands a variant to the engine, where it wants one.
func webVariantResult(result uint32, v Variant, ok bool) uint32 {
	if ok {
		MutablePointerTo[Variant](result).Set(v)
	}
	return webBool(ok)
}

// Lifecycle.

//go:wasmexport gd_on_engine_init
func web_on_engine_init(level uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension != nil {
		extension.EngineInit(InitializationLevel(level))
	}
}

//go:wasmexport gd_on_engine_exit
func web_on_engine_exit(level uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension != nil {
		extension.EngineExit(InitializationLevel(level))
	}
}

//go:wasmexport gd_on_first_frame
func web_on_first_frame() {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension != nil {
		extension.FirstFrame()
	}
}

//go:wasmexport gd_on_every_frame
func web_on_every_frame() {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension != nil {
		extension.EveryFrame()
	}
}

//go:wasmexport gd_on_final_frame
func web_on_final_frame() {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension != nil {
		extension.FinalFrame()
	}
}

// Classes.

//go:wasmexport gd_on_class_create
func web_on_class_create(id uint32, notify uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(id) {
		return ids.ClassCreate(uintptr(id), notify != 0).raw
	}
	return classes.Get(untagged(id)).Create(notify != 0).raw
}

//go:wasmexport gd_on_class_recreate
func web_on_class_recreate(id uint32, object uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(id) {
		return uint32(ids.ClassRecreate(uintptr(id), webObject(object)))
	}
	instance := classes.Get(untagged(id)).Recreate(webObject(object))
	if instance == nil {
		return 0
	}
	return tagged(instances.New(instance))
}

//go:wasmexport gd_on_class_virtual
func web_on_class_virtual(id uint32, method uint32, hash uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(id) {
		return uint32(ids.ClassVirtual(uintptr(id), webName(method), hash))
	}
	key := virtualKey{class: id, name: method, hash: hash}
	if handle, ok := virtuals.Lookup(key); ok {
		return handle
	}
	var handle word
	if fn := classes.Get(untagged(id)).Virtual(webName(method), hash); fn != nil {
		handle = tagged(functions.New(fn))
	}
	virtuals.Insert(key, handle)
	return handle
}

// Instances.

//go:wasmexport gd_on_instance_set
func web_on_instance_set(instance uint32, property uint32, v0, v1, v2 uint64) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	value := Variant{v0, v1, v2}
	if byID(instance) {
		return webBool(ids.InstanceSet(uintptr(instance), webName(property), value))
	}
	return webBool(instances.Get(untagged(instance)).Set(webName(property), value))
}

//go:wasmexport gd_on_instance_get
func web_on_instance_get(instance uint32, property uint32, result uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		v, ok := ids.InstanceGet(uintptr(instance), webName(property))
		return webVariantResult(result, v, ok)
	}
	v, ok := instances.Get(untagged(instance)).Get(webName(property))
	return webVariantResult(result, v, ok)
}

//go:wasmexport gd_on_instance_property_list
func web_on_instance_property_list(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		return ids.InstancePropertyList(uintptr(instance)).raw
	}
	return instances.Get(untagged(instance)).PropertyList().raw
}

//go:wasmexport gd_on_instance_property_has_default
func web_on_instance_property_has_default(instance uint32, property uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		return webBool(ids.InstanceHasDefault(uintptr(instance), webName(property)))
	}
	return webBool(instances.Get(untagged(instance)).HasDefault(webName(property)))
}

//go:wasmexport gd_on_instance_property_get_default
func web_on_instance_property_get_default(instance uint32, property uint32, result uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		v, ok := ids.InstanceGetDefault(uintptr(instance), webName(property))
		return webVariantResult(result, v, ok)
	}
	v, ok := instances.Get(untagged(instance)).GetDefault(webName(property))
	return webVariantResult(result, v, ok)
}

//go:wasmexport gd_on_instance_property_validation
func web_on_instance_property_validation(instance uint32, info uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	property := propertyInfo(info)
	before := property
	if byID(instance) {
		if !ids.InstanceValidateProperty(uintptr(instance), &property) {
			return 0
		}
	} else if !instances.Get(untagged(instance)).ValidateProperty(&property) {
		return 0
	}
	if property != before {
		gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	}
	return 1
}

//go:wasmexport gd_on_instance_notification
func web_on_instance_notification(instance uint32, what int32, reversed uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		ids.InstanceNotification(uintptr(instance), what, reversed != 0)
		return
	}
	instances.Get(untagged(instance)).Notification(what, reversed != 0)
}

//go:wasmexport gd_on_instance_to_string
func web_on_instance_to_string(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		return ids.InstanceString(uintptr(instance)).raw
	}
	return instances.Get(untagged(instance)).UnsafeString().raw
}

//go:wasmexport gd_on_instance_reference
func web_on_instance_reference(instance uint32, increment uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		ids.InstanceReference(uintptr(instance), increment != 0)
		return
	}
	instances.Get(untagged(instance)).Reference(increment != 0)
}

//go:wasmexport gd_on_instance_free
func web_on_instance_free(instance uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(instance) {
		ids.InstanceFree(uintptr(instance))
		return
	}
	if freed, ok := instances.Get(untagged(instance)).(interface{ Free() }); ok {
		freed.Free()
	}
	instances.Del(untagged(instance))
}

//go:wasmexport gd_on_instance_virtual_call
func web_on_instance_virtual_call(instance uint32, method uint32, function uint32, args uint32, result uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(function) {
		ids.VirtualCall(uintptr(instance), uintptr(function), PointerTo[Pointer](args), MutablePointer(result))
		return
	}
	functions.Get(untagged(function)).PointerCall(instances.Get(untagged(instance)), PointerTo[Pointer](args), MutablePointer(result))
}

//go:wasmexport gd_on_instance_checked_call
func web_on_instance_checked_call(instance uint32, function uint32, args uint32, result uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(function) {
		ids.PointerCall(uintptr(instance), uintptr(function), PointerTo[Pointer](args), MutablePointer(result))
		return
	}
	functions.Get(untagged(function)).PointerCall(instances.Get(untagged(instance)), PointerTo[Pointer](args), MutablePointer(result))
}

//go:wasmexport gd_on_instance_dynamic_call
func web_on_instance_dynamic_call(instance uint32, function uint32, count int64, args uint32, result uint32, err uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if byID(function) {
		v, e := ids.DynamicCall(uintptr(instance), uintptr(function), webVariants(args, count))
		webResult(result, v, err, e)
		return
	}
	v, e := functions.Get(untagged(function)).DynamicCall(instances.Get(untagged(instance)), webVariants(args, count))
	webResult(result, v, err, e)
}

// Associations.

//go:wasmexport gd_on_association_created
func web_on_association_created(object uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension == nil {
		return 0
	}
	association := extension.NewAssociation(webObject(object))
	if association == nil {
		return 0
	}
	return associations.New(association)
}

//go:wasmexport gd_on_association_removed
func web_on_association_removed(object uint32, association uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if association == 0 {
		return
	}
	associations.Get(association).Removed()
	associations.Del(association)
}

//go:wasmexport gd_on_association_reference
func web_on_association_reference(association uint32, reference uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if association == 0 {
		return 1
	}
	return webBool(associations.Get(association).ReferenceCount(reference != 0))
}

// Callables.

//go:wasmexport gd_on_callable_call
func web_on_callable_call(id uint32, count int64, args uint32, result uint32, err uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	v, e := callables.Get(id).Call(webVariants(args, count))
	webResult(result, v, err, e)
}

//go:wasmexport gd_on_callable_is_valid
func web_on_callable_is_valid(id uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return webBool(callables.Get(id).IsValid())
}

//go:wasmexport gd_on_callable_free
func web_on_callable_free(id uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if freed, ok := callables.Get(id).(interface{ Free() }); ok {
		freed.Free()
	}
	callables.Del(id)
}

//go:wasmexport gd_on_callable_hash
func web_on_callable_hash(id uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return callables.Get(id).Hash()
}

//go:wasmexport gd_on_callable_equal
func web_on_callable_equal(a, b uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return webBool(callables.Get(a).Compare(callables.Get(b)) == 0)
}

//go:wasmexport gd_on_callable_less_than
func web_on_callable_less_than(a, b uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return webBool(callables.Get(a).Compare(callables.Get(b)) < 0)
}

//go:wasmexport gd_on_callable_to_string
func web_on_callable_to_string(id uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return callables.Get(id).UnsafeString().raw
}

//go:wasmexport gd_on_callable_argument_count
func web_on_callable_argument_count(id uint32) int64 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return int64(callables.Get(id).ArgumentCount())
}

// Scripts.

func webScript(instance uint32) ExtensionScript {
	impl, _ := instances.Get(untagged(instance)).(ExtensionScript)
	return impl
}

//go:wasmexport gd_on_script_is_category
func web_on_script_is_category(instance uint32, info uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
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

//go:wasmexport gd_on_script_get_owner
func web_on_script_get_owner(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if impl := webScript(instance); impl != nil {
		return impl.Owner().raw
	}
	return 0
}

//go:wasmexport gd_on_script_get_property_state
func web_on_script_get_property_state(instance uint32, add uint32, userdata uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	if impl == nil {
		return
	}
	impl.PropertyState(func(property StringName, value Variant) bool {
		gd_script_property_add(add, Pointer(userdata), property.raw, value)
		return true
	})
}

//go:wasmexport gd_on_script_get_property_type
func web_on_script_get_property_type(instance uint32, property uint32, valid uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	if impl == nil {
		MutablePointerTo[byte](valid).Set(0)
		return uint32(variant.TypeNil)
	}
	vtype, ok := impl.PropertyType(webName(property))
	MutablePointerTo[byte](valid).Set(byte(webBool(ok)))
	return uint32(vtype)
}

//go:wasmexport gd_on_script_set_fallback
func web_on_script_set_fallback(instance uint32, property uint32, v0, v1, v2 uint64) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	return webBool(impl != nil && impl.SetFallback(webName(property), Variant{v0, v1, v2}))
}

//go:wasmexport gd_on_script_get_fallback
func web_on_script_get_fallback(instance uint32, property uint32, result uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	if impl == nil {
		return 0
	}
	v, ok := impl.GetFallback(webName(property))
	return webVariantResult(result, v, ok)
}

//go:wasmexport gd_on_script_get_method_list
func web_on_script_get_method_list(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if impl := webScript(instance); impl != nil {
		return impl.MethodList().raw
	}
	return 0
}

//go:wasmexport gd_on_script_reference
func web_on_script_reference(instance uint32, increment uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	return webBool(impl == nil || impl.ReferenceCount(increment != 0))
}

//go:wasmexport gd_on_script_has_method
func web_on_script_has_method(instance uint32, method uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	return webBool(impl != nil && impl.HasMethod(webName(method)))
}

//go:wasmexport gd_on_script_method_argument_count
func web_on_script_method_argument_count(instance uint32, method uint32) int64 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if impl := webScript(instance); impl != nil {
		return int64(impl.MethodArgumentCount(webName(method)))
	}
	return 0
}

//go:wasmexport gd_on_script_call
func web_on_script_call(instance uint32, method uint32, count int64, args uint32, result uint32, err uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	if impl == nil {
		webResult(result, Nil(), err, ErrInstanceIsNull())
		return
	}
	v, e := impl.Call(webName(method), webVariants(args, count))
	webResult(result, v, err, e)
}

//go:wasmexport gd_on_script_get
func web_on_script_get(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if impl := webScript(instance); impl != nil {
		return impl.Script().raw
	}
	return 0
}

//go:wasmexport gd_on_script_is_placeholder
func web_on_script_is_placeholder(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	impl := webScript(instance)
	return webBool(impl != nil && impl.IsPlaceholder())
}

//go:wasmexport gd_on_script_get_language
func web_on_script_get_language(instance uint32) uint32 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if impl := webScript(instance); impl != nil {
		return impl.Language().raw
	}
	return 0
}

// Editor.

//go:wasmexport gd_on_editor_classes_used
func web_on_editor_classes_used(classes uint32) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if extension == nil {
		return
	}
	// The array is the engine's: work on a copy of it here, and hand it back.
	array := PointerTo[PackedArray[String]](classes).Get()
	extension.EditorClassesUsed(&array)
	MutablePointerTo[PackedArray[String]](classes).Set(array)
}

// Tasks are not run here: the engine's worker threads cannot call into this
// program, so none are given to it (see gd_worker_thread_pool_add_task).

//go:wasmexport gd_on_task
func web_on_task(id uint32) {
}

//go:wasmexport gd_on_group_task
func web_on_group_task(id uint32, index uint32) {
}
