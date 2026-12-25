package classdb

import (
	"reflect"

	gdunsafe "graphics.gd"

	"graphics.gd/internal/gdcast"

	"graphics.gd/classdb/Node"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Object"
)

func init() {
	gd.ExtensionInstanceAdopt = adoptForReload
	gd.ExtensionInstanceAdopted = adoptedForReload
}

// adoptedForReload is called for each instance that was adopted, once all of
// them are: a node that is ready has its children in its fields, as it had in
// the previous module (its Ready is not called again).
func adoptedForReload(id uintptr) {
	defer gd.Recover()
	instance := instanceOf(id)
	val, ok := instance.Interface()
	if !ok {
		return
	}
	if node, ok := Object.As[Node.Instance](Object.Instance(gdclass.GetObjectFromInterface(val))); ok && node.IsNodeReady() {
		instance.bindChildren(val, node)
	}
}

// adoptForReload wraps an existing engine object of the given registered
// class in a fresh Go instance and rebinds the object's extension
// instance to it. It exists for the hot-reload host (see
// graphics.gd/startup with -tags reloads): after a module swap, engine
// objects created by the previous module are handed off to the new one
// so they keep dispatching into live Go code. The Go-side state of the
// adopted instance starts as the class's constructor has it: the host then
// sets the properties that the engine had set (see startup/reloads_keep.go).
func adoptForReload(class uintptr, raw gdunsafe.Object) uintptr {
	impl := classes.Get(class >> 1) // the engine has twice where the class is
	if impl == nil {
		return 0
	}
	value := impl.Constructor()
	super := (*gdreference.Object)(value.UnsafePointer())
	gdreference.PinObject(super, raw)
	instance := impl.reloadInstance(value, super)
	id := instances.New(instance, value)
	raw.SetInstance(gdcast.Class(pointers.Get(impl.Name)), (*instanceByID)(instance))
	instance.carrySignals()
	if keepalive := compile_keepalive_for_class(reflect.PointerTo(impl.Type)); keepalive != nil {
		roots.Insert(value, keepalive)
	}
	// The engine owns adopted objects (they were alive before this
	// module existed), so the wrapper is rooted strongly and no
	// free-on-collect cleanup is attached.
	s, _ := reflect.TypeAssert[gdclass.Pointer](value)
	instance.setStrong(s)
	for _, field := range impl.Singletons {
		if singleton, ok := singletons.Lookup(field.Type.Elem()); ok {
			value.Elem().FieldByIndex(field.Index).Set(singleton)
		}
	}
	instance.OnCreate(value)
	return id
}
