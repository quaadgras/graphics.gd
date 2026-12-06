//go:build wasip1

package gdunsafe

// gd.h's callbacks, as a WebAssembly guest exports them for the host to call
// (see gdunsafe_wasip1.go for how values are passed). A variant the engine
// passes by value arrives as its three words, and wherever the engine wants a
// result written is an address in its memory.
//
// Classes and their instances are the extension's (see [Init]), by
// the ids it chose: the host keeps what it is given, and cannot hold a Go
// value of this program's.

import "graphics.gd/internal/ring"

// drain makes the calls that the callback left buffered, as the engine's
// side does for a program it shares memory with.
func drain() {
	if ring.Main.Pending() {
		ring.Main.Flush()
	}
}

func wireVariants(count int64, args uint64) Variants {
	return Variants{first: PointerTo[PointerTo[Variant]](args), count: int(count)}
}

// Lifecycle.

//go:wasmexport gd_on_engine_init
func wire_on_engine_init(level uint32) {
	if extension != nil {
		extension.EngineInit(InitializationLevel(level))
	}
	drain()
}

//go:wasmexport gd_on_engine_exit
func wire_on_engine_exit(level uint32) {
	if extension != nil {
		extension.EngineExit(InitializationLevel(level))
	}
	drain()
}

//go:wasmexport gd_on_first_frame
func wire_on_first_frame() {
	if extension != nil {
		extension.FirstFrame()
	}
	drain()
}

//go:wasmexport gd_on_every_frame
func wire_on_every_frame() {
	if extension != nil {
		extension.EveryFrame()
	}
	drain()
}

//go:wasmexport gd_on_final_frame
func wire_on_final_frame() {
	if extension != nil {
		extension.FinalFrame()
	}
	drain()
}

// Classes.

//go:wasmexport gd_on_class_create
func wire_on_class_create(id uint64, notify uint32) uint64 {
	object := ids.ClassCreate(uintptr(id), notify != 0)
	drain()
	return uint64(object.raw)
}

//go:wasmexport gd_on_class_virtual
func wire_on_class_virtual(id uint64, method uint64, hash uint32) uint64 {
	return uint64(ids.ClassVirtual(uintptr(id), StringName{raw: word(method)}, hash))
}

// Instances.

//go:wasmexport gd_on_instance_set
func wire_on_instance_set(instance uint64, property uint64, v0, v1, v2 uint64) uint32 {
	ok := ids.InstanceSet(uintptr(instance), StringName{raw: word(property)}, Variant{raw: [3]uint64{v0, v1, v2}})
	drain()
	return wireBool(ok)
}

//go:wasmexport gd_on_instance_get
func wire_on_instance_get(instance uint64, property uint64, result uint64) uint32 {
	v, ok := ids.InstanceGet(uintptr(instance), StringName{raw: word(property)})
	if ok {
		MutablePointerTo[Variant](result).Set(v)
	}
	drain()
	return wireBool(ok)
}

//go:wasmexport gd_on_instance_property_list
func wire_on_instance_property_list(instance uint64) uint64 {
	return uint64(ids.InstancePropertyList(uintptr(instance)).raw)
}

//go:wasmexport gd_on_instance_property_has_default
func wire_on_instance_property_has_default(instance uint64, property uint64) uint32 {
	return wireBool(ids.InstanceHasDefault(uintptr(instance), StringName{raw: word(property)}))
}

//go:wasmexport gd_on_instance_property_get_default
func wire_on_instance_property_get_default(instance uint64, property uint64, result uint64) uint32 {
	v, ok := ids.InstanceGetDefault(uintptr(instance), StringName{raw: word(property)})
	if ok {
		MutablePointerTo[Variant](result).Set(v)
	}
	return wireBool(ok)
}

//go:wasmexport gd_on_instance_property_validation
func wire_on_instance_property_validation(instance uint64, info uint64) uint32 {
	property := propertyInfo(word(info))
	before := property
	if !ids.InstanceValidateProperty(uintptr(instance), &property) {
		return 0
	}
	if property != before {
		gd_property_info_set(word(info), uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	}
	return 1
}

//go:wasmexport gd_on_instance_notification
func wire_on_instance_notification(instance uint64, what int32, reversed uint32) {
	ids.InstanceNotification(uintptr(instance), what, reversed != 0)
	drain()
}

//go:wasmexport gd_on_instance_to_string
func wire_on_instance_to_string(instance uint64) uint64 {
	return uint64(ids.InstanceString(uintptr(instance)).raw)
}

//go:wasmexport gd_on_instance_reference
func wire_on_instance_reference(instance uint64, increment uint32) {
	ids.InstanceReference(uintptr(instance), increment != 0)
}

//go:wasmexport gd_on_instance_free
func wire_on_instance_free(instance uint64) {
	ids.InstanceFree(uintptr(instance))
	drain()
}

//go:wasmexport gd_on_instance_virtual_call
func wire_on_instance_virtual_call(instance uint64, function uint64, args uint64, result uint64) {
	ids.VirtualCall(uintptr(instance), uintptr(function), PointerTo[Pointer](args), MutablePointer(result))
	drain()
}

//go:wasmexport gd_on_instance_checked_call
func wire_on_instance_checked_call(instance uint64, function uint64, args uint64, result uint64) {
	ids.PointerCall(uintptr(instance), uintptr(function), PointerTo[Pointer](args), MutablePointer(result))
	drain()
}

//go:wasmexport gd_on_instance_dynamic_call
func wire_on_instance_dynamic_call(instance uint64, function uint64, count int64, args uint64, result uint64, err uint64) {
	v, e := ids.DynamicCall(uintptr(instance), uintptr(function), wireVariants(count, args))
	MutablePointerTo[Variant](result).Set(v)
	MutablePointerTo[Error](err).Set(e)
	drain()
}

// Callables.

//go:wasmexport gd_on_callable_call
func wire_on_callable_call(id uint64, count int64, args uint64, result uint64, err uint64) {
	v, e := callables.Get(word(id)).Call(wireVariants(count, args))
	MutablePointerTo[Variant](result).Set(v)
	MutablePointerTo[Error](err).Set(e)
	drain()
}

//go:wasmexport gd_on_callable_is_valid
func wire_on_callable_is_valid(id uint64) uint32 {
	return wireBool(callables.Get(word(id)).IsValid())
}

//go:wasmexport gd_on_callable_free
func wire_on_callable_free(id uint64) {
	if freed, ok := callables.Get(word(id)).(interface{ Free() }); ok {
		freed.Free()
	}
	callables.Del(word(id))
}

//go:wasmexport gd_on_callable_hash
func wire_on_callable_hash(id uint64) uint32 { return callables.Get(word(id)).Hash() }

//go:wasmexport gd_on_callable_equal
func wire_on_callable_equal(a, b uint64) uint32 {
	return wireBool(callables.Get(word(a)).Compare(callables.Get(word(b))) == 0)
}

//go:wasmexport gd_on_callable_less_than
func wire_on_callable_less_than(a, b uint64) uint32 {
	return wireBool(callables.Get(word(a)).Compare(callables.Get(word(b))) < 0)
}

//go:wasmexport gd_on_callable_to_string
func wire_on_callable_to_string(id uint64) uint64 {
	return uint64(callables.Get(word(id)).EngineString().raw)
}

//go:wasmexport gd_on_callable_argument_count
func wire_on_callable_argument_count(id uint64) int64 {
	return int64(callables.Get(word(id)).ArgumentCount())
}

// Scripts. The id is the one that gd_script_instance_new was given.

func wireScript(id uint64) ScriptImplementation {
	impl, _ := instances.Get(untagged(token(id))).(ScriptImplementation)
	return impl
}

//go:wasmexport gd_on_script_property_set
func wire_on_script_property_set(id uint64, property uint64, v0, v1, v2 uint64) uint32 {
	impl := wireScript(id)
	ok := impl != nil && impl.Set(StringName{raw: word(property)}, Variant{raw: [3]uint64{v0, v1, v2}})
	drain()
	return wireBool(ok)
}

//go:wasmexport gd_on_script_property_get
func wire_on_script_property_get(id uint64, property uint64, result uint64) uint32 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	v, ok := impl.Get(StringName{raw: word(property)})
	if ok {
		MutablePointerTo[Variant](result).Set(v)
	}
	drain()
	return wireBool(ok)
}

//go:wasmexport gd_on_script_property_list
func wire_on_script_property_list(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.PropertyList().raw)
}

//go:wasmexport gd_on_script_property_type
func wire_on_script_property_type(id uint64, property uint64) int64 {
	impl := wireScript(id)
	if impl == nil {
		return -1
	}
	vtype, ok := impl.PropertyType(StringName{raw: word(property)})
	if !ok {
		return -1
	}
	return int64(vtype)
}

//go:wasmexport gd_on_script_property_state
func wire_on_script_property_state(id uint64, add uint64, userdata uint64) {
	impl := wireScript(id)
	if impl == nil {
		return
	}
	impl.PropertyState(func(property StringName, value Variant) bool {
		gd_script_property_add(word(add), Pointer(userdata), property.raw, value)
		return true
	})
}

//go:wasmexport gd_on_script_is_category
func wire_on_script_is_category(id uint64, info uint64) uint32 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	property := propertyInfo(word(info))
	if !impl.IsCategory(&property) {
		return 0
	}
	gd_property_info_set(word(info), uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
	return 1
}

//go:wasmexport gd_on_script_set_fallback
func wire_on_script_set_fallback(id uint64, property uint64, v0, v1, v2 uint64) uint32 {
	impl := wireScript(id)
	return wireBool(impl != nil && impl.SetFallback(StringName{raw: word(property)}, Variant{raw: [3]uint64{v0, v1, v2}}))
}

//go:wasmexport gd_on_script_get_fallback
func wire_on_script_get_fallback(id uint64, property uint64, result uint64) uint32 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	v, ok := impl.GetFallback(StringName{raw: word(property)})
	if ok {
		MutablePointerTo[Variant](result).Set(v)
	}
	return wireBool(ok)
}

//go:wasmexport gd_on_script_notification
func wire_on_script_notification(id uint64, what int32, reversed uint32) {
	if impl := wireScript(id); impl != nil {
		impl.Notification(what, reversed != 0)
	}
	drain()
}

//go:wasmexport gd_on_script_to_string
func wire_on_script_to_string(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.EngineString().raw)
}

//go:wasmexport gd_on_script_reference
func wire_on_script_reference(id uint64, increment uint32) uint32 {
	impl := wireScript(id)
	return wireBool(impl == nil || impl.Reference(increment != 0))
}

//go:wasmexport gd_on_script_free
func wire_on_script_free(id uint64) {
	if freed, ok := instances.Get(untagged(token(id))).(interface{ Free() }); ok {
		freed.Free()
	}
	instances.Del(untagged(token(id)))
	drain()
}

//go:wasmexport gd_on_script_owner
func wire_on_script_owner(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.Owner().raw)
}

//go:wasmexport gd_on_script_object
func wire_on_script_object(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.Script().raw)
}

//go:wasmexport gd_on_script_language
func wire_on_script_language(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.Language().raw)
}

//go:wasmexport gd_on_script_is_placeholder
func wire_on_script_is_placeholder(id uint64) uint32 {
	impl := wireScript(id)
	return wireBool(impl != nil && impl.IsPlaceholder())
}

//go:wasmexport gd_on_script_method_list
func wire_on_script_method_list(id uint64) uint64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return uint64(impl.MethodList().raw)
}

//go:wasmexport gd_on_script_has_method
func wire_on_script_has_method(id uint64, method uint64) uint32 {
	impl := wireScript(id)
	return wireBool(impl != nil && impl.HasMethod(StringName{raw: word(method)}))
}

//go:wasmexport gd_on_script_method_argument_count
func wire_on_script_method_argument_count(id uint64, method uint64) int64 {
	impl := wireScript(id)
	if impl == nil {
		return 0
	}
	return int64(impl.MethodArgumentCount(StringName{raw: word(method)}))
}

//go:wasmexport gd_on_script_call
func wire_on_script_call(id uint64, method uint64, count int64, args uint64, result uint64, err uint64) {
	impl := wireScript(id)
	if impl == nil {
		MutablePointerTo[Error](err).Set(ErrInstanceIsNull())
		return
	}
	v, e := impl.Call(StringName{raw: word(method)}, wireVariants(count, args))
	MutablePointerTo[Variant](result).Set(v)
	MutablePointerTo[Error](err).Set(e)
	drain()
}
