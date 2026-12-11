package classdb

import (
	gdunsafe "graphics.gd"
)

// inheritedMember reports whether the class named parent has a method,
// signal, constant, enum or property of that name, its own or one of its
// ancestors'. Since Godot 4.8 the members of a class and of its ancestors
// are one set of names, and the engine refuses, with an error, to register
// a member under a name that is taken: an exported Ready method was the
// method 'ready' of its class before, where a Node has a signal of that
// name. Such a method or field is not registered.
func inheritedMember(parent, name string) bool {
	var names []gdunsafe.StringName
	defer func() {
		for _, name := range names {
			gdunsafe.Free(name)
		}
	}()
	intern := func(s string) gdunsafe.StringName {
		name := gdunsafe.UTF8.DecodeName(s)
		names = append(names, name)
		return name
	}
	db := gdunsafe.Singleton(intern("ClassDB"))
	if db == (gdunsafe.Object{}) {
		return false
	}
	classdb := gdunsafe.NewVariant(db)
	defer classdb.Free()
	class := gdunsafe.NewVariant(intern(parent))
	defer class.Free()
	member := gdunsafe.NewVariant(intern(name))
	defer member.Free()
	for _, has := range [...]string{"class_has_method", "class_has_signal", "class_has_integer_constant", "class_has_enum"} {
		result, err := classdb.Call(intern(has), class, member)
		taken := !err.Failed() && result.Bool()
		result.Free()
		if taken {
			return true
		}
	}
	for _, accessor := range [...]string{"class_get_property_getter", "class_get_property_setter"} {
		result, err := classdb.Call(intern(accessor), class, member)
		taken := !err.Failed() && result.To[gdunsafe.StringName]() != (gdunsafe.StringName{})
		result.Free()
		if taken {
			return true
		}
	}
	return false
}
