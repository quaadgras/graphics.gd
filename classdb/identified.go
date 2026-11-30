package classdb

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
)

// The engine is to know the classes, instances and methods registered here
// by ids of this package's own, which it hands back to extension: each of
// the following is what gdunsafe is given for one, and has the ID method
// that gdunsafe looks for. Their other methods do what extension does for
// the id, though with an ID they are not what the engine's calls reach.

// classByID is a class, by twice where it is in classes.
type classByID struct {
	id     uintptr
	parent gdunsafe.Class
	icon   gdunsafe.String
}

func (class classByID) ID() uintptr            { return class.id }
func (class classByID) Parent() gdunsafe.Class { return class.parent }
func (class classByID) Icon() gdunsafe.String  { return class.icon }
func (class classByID) IsVirtual() bool        { return false }
func (class classByID) IsAbstract() bool       { return false }
func (class classByID) IsExposed() bool        { return true }
func (class classByID) IsRuntime() bool        { return false }

func (class classByID) Create(notifyPostInitialize bool) gdunsafe.Object {
	return extension{}.ClassCreate(class.id, notifyPostInitialize)
}

func (class classByID) Recreate(gdunsafe.Object) gdunsafe.InstanceImplementation { return nil }

func (class classByID) Virtual(name gdunsafe.StringName, hash uint32) gdunsafe.MethodImplementation {
	if id := (extension{}).ClassVirtual(class.id, name, hash); id != 0 {
		return virtualByID(id)
	}
	return nil
}

// instanceByID is an instance, by its dispatch word (see instanceID).
type instanceByID instanceImplementation

func (instance *instanceByID) ID() uintptr { return instance.id }

func (instance *instanceByID) Set(property gdunsafe.StringName, value gdunsafe.Variant) bool {
	return extension{}.InstanceSet(instance.id, property, value)
}
func (instance *instanceByID) Get(property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	return extension{}.InstanceGet(instance.id, property)
}
func (instance *instanceByID) PropertyList() gdunsafe.PropertyList {
	return extension{}.InstancePropertyList(instance.id)
}
func (instance *instanceByID) HasDefault(property gdunsafe.StringName) bool {
	return extension{}.InstanceHasDefault(instance.id, property)
}
func (instance *instanceByID) GetDefault(property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	return extension{}.InstanceGetDefault(instance.id, property)
}
func (instance *instanceByID) ValidateProperty(property *gdunsafe.Property) bool {
	return extension{}.InstanceValidateProperty(instance.id, property)
}
func (instance *instanceByID) Notification(what int32, reversed bool) {
	extension{}.InstanceNotification(instance.id, what, reversed)
}
func (instance *instanceByID) EngineString() gdunsafe.String {
	return extension{}.InstanceString(instance.id)
}
func (instance *instanceByID) String() string {
	text := instance.EngineString()
	if text == (gdunsafe.String{}) {
		return ""
	}
	defer gdunsafe.Free(text)
	return gdunsafe.UTF8.EncodeToString(text)
}
func (instance *instanceByID) Reference(increment bool) bool {
	extension{}.InstanceReference(instance.id, increment)
	return true
}
func (instance *instanceByID) Free() { extension{}.InstanceFree(instance.id) }

// idOf returns the id of the instance a method is called on, 0 for a
// static method.
func idOf(instance gdunsafe.InstanceImplementation) uintptr {
	if known, ok := instance.(*instanceByID); ok && known != nil {
		return known.id
	}
	return 0
}

// methodByID is a method, by twice where it is in methods.
type methodByID uintptr

func (method methodByID) ID() uintptr { return uintptr(method) }

func (method methodByID) PointerCall(instance gdunsafe.InstanceImplementation, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	extension{}.PointerCall(idOf(instance), uintptr(method), args, result)
}
func (method methodByID) DynamicCall(instance gdunsafe.InstanceImplementation, args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	return extension{}.DynamicCall(idOf(instance), uintptr(method), args)
}

// virtualByID is the implementation of a virtual method, by its own word
// (see virtualWord).
type virtualByID uintptr

func (virtual virtualByID) ID() uintptr { return uintptr(virtual) }

func (virtual virtualByID) PointerCall(instance gdunsafe.InstanceImplementation, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	extension{}.VirtualCall(idOf(instance), uintptr(virtual), args, result)
}
func (virtual virtualByID) DynamicCall(gdunsafe.InstanceImplementation, gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	return gdunsafe.Variant{}, gdunsafe.ErrInvalidMethod()
}

// objectInstanceID returns the id an object's instance was given, 0 if it
// has none.
//
//go:linkname objectInstanceID graphics%2egd.instanceID
func objectInstanceID(object uintptr) uintptr
