//go:build godot && !precision_double

package gdunsafe

// The callbacks of gd.h, for a program that the engine is the operating
// system of (see gdunsafe_raw.go). The engine calls the program with the
// arguments of a callback in a frame, a word each in the header's order (a
// variant that is passed by value is three), and finds the result in the
// frame's first word when the program returns. The program names what it
// has for each callback as it starts (gd_on).

import (
	"syscall"
	"unsafe"

	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant"
)

// frame is the arguments of a callback (the most that one has is six
// words), and where its result goes.
type frame [6]uint64

func (w *frame) bool(ok bool) { w[0] = uint64(flag(ok)) }

// gd_on has the engine call the program, by the handle, for the callback
// of the header that has the name: the engine has this function for the
// programs that it loads, the header does not.
//
//gd:unsafe gd_on
//go:noescape
func gd_on(name unsafe.Pointer, size int, handle uintptr)

// on registers a callback. The thread that the engine calls the program on
// is the engine's, unless Go called the engine on it, and what goroutines
// of the program's own left for the main thread is done as it returns to
// the engine.
func on(name string, callback func(w *frame)) {
	handle := syscall.NewCallback(func(p unsafe.Pointer) {
		threadcheck.Mark()
		callback((*frame)(p))
		if threadcheck.Main() {
			if !ringDrained && ring.Main.Pending() {
				ring.Main.Flush()
			}
			if ring.Threads.Pending() {
				ring.Threads.Flush()
			}
		}
	})
	gd_on(unsafe.Pointer(unsafe.StringData(name)), len(name), handle)
}

// virtualCaller is what an extension that answers by id may have: the
// function that its VirtualCall is, for the engine's call of a virtual
// function, which is the call that there is most of (one for each node
// that has a Process, each frame), to be of that function with nothing in
// between but what follows it here.
type virtualCaller interface {
	VirtualCallFunc() func(instance, function uintptr, args PointerTo[Pointer], result MutablePointer)
}

var virtualByID func(instance, function uintptr, args PointerTo[Pointer], result MutablePointer)

// onVirtualCall registers the callback of a virtual function's call. The
// engine's call is of the function here itself, with the callback's words
// in registers (syscall.NewCallbackWords): on the main thread, for a
// function that the extension has by id, it calls the extension's function
// and that is all; any other call is as on has it (callback).
func onVirtualCall(callback func(w *frame)) {
	if caller, ok := ids.(virtualCaller); ok {
		virtualByID = caller.VirtualCallFunc()
	}
	handle := syscall.NewCallbackWords(func(instance, name, function, args, result, _ uintptr) uintptr {
		main := threadcheck.Main()
		if main && function&1 == 0 && virtualByID != nil {
			virtualByID(instance, function, PointerTo[Pointer](args), MutablePointer(result))
		} else {
			w := frame{uint64(instance), uint64(name), uint64(function), uint64(args), uint64(result)}
			threadcheck.Mark()
			callback(&w)
		}
		if main {
			if !ringDrained && ring.Main.Pending() {
				ring.Main.Flush()
			}
			if ring.Threads.Pending() {
				ring.Threads.Flush()
			}
		}
		return 0
	})
	const name = "gd_on_instance_virtual_call"
	gd_on(unsafe.Pointer(unsafe.StringData(name)), len(name), handle)
	armVirtualEntry()
}

func rawVariant(w *frame, at int) Variant { return Variant{raw: [3]uint64{w[at], w[at+1], w[at+2]}} }
func rawVariants(count, args uint64) Variants {
	return Variants{first: PointerTo[PointerTo[Variant]](args), count: int(count)}
}

// setResult hands a variant and an error to the engine.
func setResult(result uint64, v Variant, err uint64, e Error) {
	MutablePointerTo[Variant](result).Set(v)
	MutablePointerTo[Error](err).Set(e)
}

func script(instance uint64) ScriptImplementation {
	impl, _ := instances.Get(untagged(word(instance))).(ScriptImplementation)
	return impl
}

func registerCallbacks() {
	// Lifecycle.

	on("gd_on_engine_init", func(w *frame) {
		if extension != nil {
			extension.EngineInit(InitializationLevel(w[0]))
		}
	})
	on("gd_on_engine_exit", func(w *frame) {
		if extension != nil {
			extension.EngineExit(InitializationLevel(w[0]))
		}
	})
	on("gd_on_first_frame", func(w *frame) {
		if extension != nil {
			extension.FirstFrame()
		}
	})
	on("gd_on_every_frame", func(w *frame) {
		if extension != nil {
			extension.EveryFrame()
		}
		if threadcheck.Main() {
			ring.Threads.FlushFrame()
		}
	})
	on("gd_on_final_frame", func(w *frame) {
		if extension != nil {
			extension.FinalFrame()
		}
	})

	// Classes.

	on("gd_on_class_create", func(w *frame) {
		id, notify := word(w[0]), w[1]&0xff != 0
		if byID(id) {
			w[0] = uint64(ids.ClassCreate(id, notify).raw)
			return
		}
		w[0] = uint64(classes.Get(untagged(id)).Create(notify).raw)
	})
	on("gd_on_class_recreate", func(w *frame) {
		id, object := word(w[0]), Object{raw: word(w[1])}
		if byID(id) {
			w[0] = uint64(ids.ClassRecreate(id, object))
			return
		}
		instance := classes.Get(untagged(id)).Recreate(object)
		if instance == nil {
			w[0] = 0
			return
		}
		w[0] = uint64(tagged(instances.New(instance)))
	})
	on("gd_on_class_virtual", func(w *frame) {
		id, method, hash := word(w[0]), StringName{raw: word(w[1])}, uint32(w[2])
		if byID(id) {
			w[0] = uint64(ids.ClassVirtual(id, method, hash))
			return
		}
		key := virtualKey{class: id, name: method.raw, hash: hash}
		if handle, ok := virtuals.Lookup(key); ok {
			w[0] = uint64(handle)
			return
		}
		var handle word
		if fn := classes.Get(untagged(id)).Virtual(method, hash); fn != nil {
			handle = tagged(functions.New(fn))
		}
		virtuals.Insert(key, handle)
		w[0] = uint64(handle)
	})

	// Instances.

	on("gd_on_instance_set", func(w *frame) {
		instance, property, value := word(w[0]), StringName{raw: word(w[1])}, rawVariant(w, 2)
		if byID(instance) {
			w.bool(ids.InstanceSet(instance, property, value))
			return
		}
		w.bool(instances.Get(untagged(instance)).Set(property, value))
	})
	on("gd_on_instance_get", func(w *frame) {
		instance, property, result := word(w[0]), StringName{raw: word(w[1])}, w[2]
		var v Variant
		var ok bool
		if byID(instance) {
			v, ok = ids.InstanceGet(instance, property)
		} else {
			v, ok = instances.Get(untagged(instance)).Get(property)
		}
		if ok {
			MutablePointerTo[Variant](result).Set(v)
		}
		w.bool(ok)
	})
	on("gd_on_instance_property_list", func(w *frame) {
		instance := word(w[0])
		if byID(instance) {
			w[0] = uint64(ids.InstancePropertyList(instance).raw)
			return
		}
		w[0] = uint64(instances.Get(untagged(instance)).PropertyList().raw)
	})
	on("gd_on_instance_property_has_default", func(w *frame) {
		instance, property := word(w[0]), StringName{raw: word(w[1])}
		if byID(instance) {
			w.bool(ids.InstanceHasDefault(instance, property))
			return
		}
		w.bool(instances.Get(untagged(instance)).HasDefault(property))
	})
	on("gd_on_instance_property_get_default", func(w *frame) {
		instance, property, result := word(w[0]), StringName{raw: word(w[1])}, w[2]
		var v Variant
		var ok bool
		if byID(instance) {
			v, ok = ids.InstanceGetDefault(instance, property)
		} else {
			v, ok = instances.Get(untagged(instance)).GetDefault(property)
		}
		if ok {
			MutablePointerTo[Variant](result).Set(v)
		}
		w.bool(ok)
	})
	on("gd_on_instance_property_validation", func(w *frame) {
		instance, info := word(w[0]), word(w[1])
		property := propertyInfo(info)
		if byID(instance) {
			before := property
			if !ids.InstanceValidateProperty(instance, &property) {
				w.bool(false)
				return
			}
			if property != before {
				gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
			}
			w.bool(true)
			return
		}
		if !instances.Get(untagged(instance)).ValidateProperty(&property) {
			w.bool(false)
			return
		}
		gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
		w.bool(true)
	})
	on("gd_on_instance_notification", func(w *frame) {
		instance, what, reversed := word(w[0]), int32(w[1]), w[2]&0xff != 0
		if byID(instance) {
			ids.InstanceNotification(instance, what, reversed)
			return
		}
		instances.Get(untagged(instance)).Notification(what, reversed)
	})
	on("gd_on_instance_to_string", func(w *frame) {
		instance := word(w[0])
		if byID(instance) {
			w[0] = uint64(ids.InstanceString(instance).raw)
			return
		}
		w[0] = uint64(instances.Get(untagged(instance)).EngineString().raw)
	})
	on("gd_on_instance_reference", func(w *frame) {
		instance, increment := word(w[0]), w[1]&0xff != 0
		if byID(instance) {
			ids.InstanceReference(instance, increment)
			return
		}
		instances.Get(untagged(instance)).Reference(increment)
	})
	on("gd_on_instance_free", func(w *frame) {
		instance := word(w[0])
		if byID(instance) {
			ids.InstanceFree(instance)
			return
		}
		if freed, ok := instances.Get(untagged(instance)).(interface{ Free() }); ok {
			freed.Free()
		}
		instances.Del(untagged(instance))
	})
	onVirtualCall(func(w *frame) {
		instance, function := word(w[0]), word(w[2]) // (w[1] is the method's name)
		args, result := PointerTo[Pointer](w[3]), MutablePointer(w[4])
		if byID(function) {
			ids.VirtualCall(instance, function, args, result)
			return
		}
		functions.Get(untagged(function)).PointerCall(instances.Get(untagged(instance)), args, result)
	})
	on("gd_on_instance_checked_call", func(w *frame) {
		instance, function := word(w[0]), word(w[1])
		args, result := PointerTo[Pointer](w[2]), MutablePointer(w[3])
		if byID(function) {
			ids.PointerCall(instance, function, args, result)
			return
		}
		functions.Get(untagged(function)).PointerCall(instances.Get(untagged(instance)), args, result)
	})
	on("gd_on_instance_dynamic_call", func(w *frame) {
		instance, function, args := word(w[0]), word(w[1]), rawVariants(w[2], w[3])
		if byID(function) {
			v, e := ids.DynamicCall(instance, function, args)
			setResult(w[4], v, w[5], e)
			return
		}
		v, e := functions.Get(untagged(function)).DynamicCall(instances.Get(untagged(instance)), args)
		setResult(w[4], v, w[5], e)
	})

	// Associations.

	on("gd_on_association_created", func(w *frame) {
		object := Object{raw: word(w[0])}
		w[0] = 0
		if extension == nil {
			return
		}
		if association := extension.NewAssociation(object); association != nil {
			w[0] = uint64(associations.New(association))
		}
	})
	on("gd_on_association_removed", func(w *frame) {
		association := word(w[1])
		if association == 0 {
			return
		}
		associations.Get(association).Removed()
		associations.Del(association)
	})
	on("gd_on_association_reference", func(w *frame) {
		association, reference := word(w[0]), w[1]&0xff != 0
		if association == 0 {
			w.bool(true)
			return
		}
		w.bool(associations.Get(association).Reference(reference))
	})

	// Callables.

	on("gd_on_callable_call", func(w *frame) {
		v, e := callables.Get(word(w[0])).Call(rawVariants(w[1], w[2]))
		setResult(w[3], v, w[4], e)
	})
	on("gd_on_callable_is_valid", func(w *frame) { w.bool(callables.Get(word(w[0])).IsValid()) })
	on("gd_on_callable_free", func(w *frame) {
		id := word(w[0])
		if freed, ok := callables.Get(id).(interface{ Free() }); ok {
			freed.Free()
		}
		callables.Del(id)
	})
	on("gd_on_callable_hash", func(w *frame) { w[0] = uint64(callables.Get(word(w[0])).Hash()) })
	on("gd_on_callable_equal", func(w *frame) {
		w.bool(callables.Get(word(w[0])).Compare(callables.Get(word(w[1]))) == 0)
	})
	on("gd_on_callable_less_than", func(w *frame) {
		w.bool(callables.Get(word(w[0])).Compare(callables.Get(word(w[1]))) < 0)
	})
	on("gd_on_callable_to_string", func(w *frame) {
		w[0] = uint64(callables.Get(word(w[0])).EngineString().raw)
	})
	on("gd_on_callable_argument_count", func(w *frame) {
		w[0] = uint64(callables.Get(word(w[0])).ArgumentCount())
	})

	// Scripts.

	on("gd_on_script_is_category", func(w *frame) {
		impl, info := script(w[0]), word(w[1])
		if impl == nil {
			w.bool(false)
			return
		}
		property := propertyInfo(info)
		if !impl.IsCategory(&property) {
			w.bool(false)
			return
		}
		gd_property_info_set(info, uint32(property.Type), property.Name.raw, property.ClassName.raw, property.Hint, property.HintString.raw, property.Usage)
		w.bool(true)
	})
	on("gd_on_script_get_owner", func(w *frame) {
		impl := script(w[0])
		w[0] = 0
		if impl != nil {
			w[0] = uint64(impl.Owner().raw)
		}
	})
	on("gd_on_script_get_property_state", func(w *frame) {
		impl, add, userdata := script(w[0]), word(w[1]), Pointer(w[2])
		if impl == nil {
			return
		}
		impl.PropertyState(func(property StringName, value Variant) bool {
			gd_script_property_add(add, userdata, property.raw, value)
			return true
		})
	})
	on("gd_on_script_get_property_type", func(w *frame) {
		impl, property, valid := script(w[0]), StringName{raw: word(w[1])}, MutablePointerTo[bool](w[2])
		if impl == nil {
			valid.Set(false)
			w[0] = uint64(variant.TypeNil)
			return
		}
		vtype, ok := impl.PropertyType(property)
		valid.Set(ok)
		w[0] = uint64(vtype)
	})
	on("gd_on_script_set_fallback", func(w *frame) {
		impl := script(w[0])
		w.bool(impl != nil && impl.SetFallback(StringName{raw: word(w[1])}, rawVariant(w, 2)))
	})
	on("gd_on_script_get_fallback", func(w *frame) {
		impl, property, result := script(w[0]), StringName{raw: word(w[1])}, w[2]
		if impl == nil {
			w.bool(false)
			return
		}
		v, ok := impl.GetFallback(property)
		if ok {
			MutablePointerTo[Variant](result).Set(v)
		}
		w.bool(ok)
	})
	on("gd_on_script_get_method_list", func(w *frame) {
		impl := script(w[0])
		w[0] = 0
		if impl != nil {
			w[0] = uint64(impl.MethodList().raw)
		}
	})
	on("gd_on_script_reference", func(w *frame) {
		impl := script(w[0])
		w.bool(impl == nil || impl.Reference(w[1]&0xff != 0))
	})
	on("gd_on_script_call", func(w *frame) {
		impl := script(w[0])
		if impl == nil {
			setResult(w[4], Nil(), w[5], ErrInstanceIsNull())
			return
		}
		v, e := impl.Call(StringName{raw: word(w[1])}, rawVariants(w[2], w[3]))
		setResult(w[4], v, w[5], e)
	})
	on("gd_on_script_has_method", func(w *frame) {
		impl := script(w[0])
		w.bool(impl != nil && impl.HasMethod(StringName{raw: word(w[1])}))
	})
	on("gd_on_script_method_argument_count", func(w *frame) {
		impl := script(w[0])
		if impl == nil {
			w[0] = 0
			return
		}
		w[0] = uint64(impl.MethodArgumentCount(StringName{raw: word(w[1])}))
	})
	on("gd_on_script_get", func(w *frame) {
		impl := script(w[0])
		w[0] = 0
		if impl != nil {
			w[0] = uint64(impl.Script().raw)
		}
	})
	on("gd_on_script_is_placeholder", func(w *frame) {
		impl := script(w[0])
		w.bool(impl != nil && impl.IsPlaceholder())
	})
	on("gd_on_script_get_language", func(w *frame) {
		impl := script(w[0])
		w[0] = 0
		if impl != nil {
			w[0] = uint64(impl.Language().raw)
		}
	})

	// Editor.

	on("gd_on_editor_classes_used", func(w *frame) {
		if extension != nil {
			extension.EditorClassesUsed((*PackedArray[String])(addr(Pointer(w[0]))))
		}
	})

	// Tasks.

	on("gd_on_task", func(w *frame) {
		id := word(w[0])
		t := tasks.Get(id)
		t.single()
		tasks.Del(id)
	})
	on("gd_on_group_task", func(w *frame) {
		id := word(w[0])
		t := tasks.Get(id)
		t.group(int(uint32(w[1])))
		if t.left.Add(-1) == 0 {
			tasks.Del(id)
		}
	})
}
