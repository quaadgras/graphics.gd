package gdunsafe

import "unsafe"

// Extension classes, with the extension's own ids.
//
// [RegisterClass] and its companions keep a table of what the engine holds
// and hand the engine an entry's number. An extension that keeps its own
// records can instead give the engine ids of its own, which are what gd.h
// passes: the address of a pinned value, say, that it can find again
// without a lookup. The engine hands them back to a single [Extension].
//
// An id must be even, and not zero: that is how it is told apart from the
// entries of the tables, when both are in use.

type (
	ClassID    word // ClassID identifies an extension class to the extension that registered it.
	InstanceID word // InstanceID identifies an instance of an extension class.
	FunctionID word // FunctionID identifies a method, or the implementation of a virtual method.
)

// Extension is implemented by an extension that keeps its own ids, to be
// called by the engine: see [SetExtension].
type Extension interface {
	// ClassCreate returns a new instance of the class: see
	// [ExtensionClass].
	ClassCreate(class ClassID, notifyPostInitialize bool) Object
	// ClassRecreate returns an instance for an object that already exists,
	// 0 if that is not supported.
	ClassRecreate(class ClassID, obj Object) InstanceID
	// ClassVirtual returns the function that overrides the named virtual
	// method, 0 if the class does not override it. The engine may ask more
	// than once.
	ClassVirtual(class ClassID, name StringName, hash uint32) FunctionID

	// The following are as the methods of [ExtensionInstance].
	InstanceSet(instance InstanceID, property StringName, value Variant) bool
	InstanceGet(instance InstanceID, property StringName) (Variant, bool)
	InstancePropertyList(instance InstanceID) PropertyList
	InstanceHasDefault(instance InstanceID, property StringName) bool
	InstanceGetDefault(instance InstanceID, property StringName) (Variant, bool)
	InstanceValidateProperty(instance InstanceID, property *Property) bool
	InstanceNotification(instance InstanceID, what int32, reversed bool)
	InstanceString(instance InstanceID) String
	InstanceReference(instance InstanceID, increment bool)
	// InstanceFree is called when the engine is done with the instance.
	InstanceFree(instance InstanceID)

	// VirtualCall calls a function that [Extension.ClassVirtual] returned,
	// with one pointer per argument and a place for the result.
	VirtualCall(instance InstanceID, function FunctionID, args PointerTo[Pointer], result MutablePointer)
	// PointerCall calls a method (see [MethodList.PushID]) the same way.
	PointerCall(instance InstanceID, function FunctionID, args PointerTo[Pointer], result MutablePointer)
	// DynamicCall calls a method with variants that have not been checked.
	// The result is handed to the engine.
	DynamicCall(instance InstanceID, function FunctionID, args Variants) (Variant, Error)
}

var extension Extension

// SetExtension sets what the engine calls for the classes, instances and
// functions that were given to it by id. There is one for the program.
func SetExtension(impl Extension) { extension = impl }

// byID reports whether id is one of the extension's own.
func byID(id word) bool { return id&1 == 0 && extension != nil }

// The entries of the tables are given to the engine as odd numbers.
func tagged(handle word) word { return handle<<1 | 1 }
func untagged(id word) word   { return id >> 1 }

// RegisterClassID registers an extension class that [Extension] answers
// for, under id.
func RegisterClassID(name, parent Class, id ClassID, isVirtual, isAbstract, isExposed, isRuntime bool, icon String) {
	gd_class_register(StringName(name).raw, StringName(parent).raw, word(id), isVirtual, isAbstract, isExposed, isRuntime, icon.raw)
}

// SetInstanceID makes the object an instance of an extension class that
// [Extension] answers for, under id.
func (obj Object) SetInstanceID(class Class, id InstanceID) {
	gd_object_set_instance_id(obj.raw, StringName(class).raw, word(id))
}

// InstanceID returns the id an object was given with [Object.SetInstanceID],
// 0 if it was given none.
func (obj Object) InstanceID() InstanceID { return InstanceID(gd_object_get_binding(obj.raw, false)) }

// PushID is [MethodList.Push] for a method that [Extension] answers for,
// under id.
func (list MethodList) PushID(name StringName, id FunctionID, flags uint32, result, args PropertyList, values ...Variant) {
	list.push(name, word(id), flags, result, args, values)
}

// Info returns the last property that was pushed to the list.
func (list PropertyList) Info() Property { return propertyInfo(list.raw) }

func (list MethodList) push(name StringName, function word, flags uint32, result, args PropertyList, values []Variant) {
	var memory MutablePointer
	if len(values) > 0 {
		size := unsafe.Sizeof(Variant{}) * uintptr(len(values))
		memory = Alloc(size, false)
		memory.Write(unsafe.Pointer(unsafe.SliceData(values)), size)
		kept, _ := defaults.Lookup(list.raw)
		defaults.Insert(list.raw, append(kept, memory))
	}
	gd_method_list_push(list.raw, name.raw, function, flags, result.raw, args.raw, int64(len(values)), Pointer(memory))
}
