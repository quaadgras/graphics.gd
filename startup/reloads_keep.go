//go:build reloads && !wasip1

package startup

import (
	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/variant"
	"graphics.gd/variant/Object"
)

// What the engine set the properties of instances to (as it loaded a scene
// that they are in, or as they were edited), which has to outlive the module
// that has the instances: the editor has the scene open still, and would save
// it with every property as the class's constructor leaves it.
//
// A resource that the class's constructor made is not set, but the editor that
// shows it can change what is in it (and saves it with the scene): one that
// the engine was given is kept as if it had been set.
//
// Each value is written down as it is set, and brought up to date from the
// module just before another takes its place (see reloadsKeepInstances): one
// that dies cannot be asked. Until there is another, the engine is answered
// with what is here.

type reloadsProperty struct {
	name  string
	value gdunsafe.Variant
}

var (
	reloadsKept    = map[uint64][]reloadsProperty{} // by the engine's object, guarded by reloadsStateMu
	reloadsPlugins []reloadsPlugin                  // out of the tree for a swap, on the main thread
)

// reloadsKeep writes down what a property of an instance was set to.
func reloadsKeep(instance uint64, name string, value gdunsafe.Variant) {
	value = value.Copy(false)
	reloadsStateMu.Lock()
	info, ok := reloadsInstances[instance]
	if ok {
		kept := reloadsKept[info.obj]
		for i := range kept {
			if kept[i].name == name {
				kept[i].value, value = value, kept[i].value
				reloadsStateMu.Unlock()
				value.Free()
				return
			}
		}
		reloadsKept[info.obj] = append(kept, reloadsProperty{name, value})
	}
	reloadsStateMu.Unlock()
	if !ok {
		value.Free()
	}
}

// reloadsHoldsObject reports whether a value is an object, or a list of them.
func reloadsHoldsObject(value gdunsafe.Variant) bool {
	switch value.Type() {
	case variant.TypeObject:
		return value.ObjectID() != 0
	case variant.TypeArray:
		first, ok, outside := value.Index(0)
		if !ok || outside {
			return false
		}
		defer first.Free()
		return first.Type() == variant.TypeObject
	}
	return false
}

// reloadsKeptValue returns a copy of what a property was set to.
func reloadsKeptValue(instance uint64, name string) (gdunsafe.Variant, bool) {
	reloadsStateMu.Lock()
	defer reloadsStateMu.Unlock()
	info, ok := reloadsInstances[instance]
	if !ok {
		return gdunsafe.Variant{}, false
	}
	for _, kept := range reloadsKept[info.obj] {
		if kept.name == name {
			return kept.value.Copy(false), true
		}
	}
	return gdunsafe.Variant{}, false
}

// reloadsForget forgets an object: it is gone, or it is a new one, that has
// the address of one that is.
func reloadsForget(obj uint64) {
	reloadsStateMu.Lock()
	kept := reloadsKept[obj]
	delete(reloadsKept, obj)
	reloadsStateMu.Unlock()
	for _, property := range kept {
		property.value.Free()
	}
}

// reloadsKeepInstances is called as the module that is live is about to be
// swapped out, which can be asked what the properties are by now.
func reloadsKeepInstances() {
	reloadsStateMu.Lock()
	names := make(map[uint64][]string)
	for id, info := range reloadsInstances {
		if info.epoch != reloadsEpoch.Load() {
			continue
		}
		for _, kept := range reloadsKept[info.obj] {
			names[id] = append(names[id], kept.name)
		}
	}
	reloadsStateMu.Unlock()
	for id, names := range names {
		for _, name := range names {
			property := gdunsafe.UTF8.DecodeName(name)
			if value, ok := (reloadsExtension{}).InstanceGet(uintptr(id), property); ok {
				reloadsKeep(id, name, value)
				value.Free()
			}
			gdunsafe.Free(property)
		}
	}
	reloadsLeaveTree()
}

// reloadsRestoreInstances gives the instances that the live module has taken
// over (their ids) the values of their properties.
func reloadsRestoreInstances(adopted []uint64) {
	for _, id := range adopted {
		reloadsStateMu.Lock()
		obj := reloadsInstances[id].obj
		kept := reloadsKept[obj]
		delete(reloadsKept, obj)
		reloadsStateMu.Unlock()
		for _, property := range kept {
			// one that is an object may have been freed since.
			if object := property.value.ObjectID(); object == 0 || object.Object() != (gdunsafe.Object{}) {
				name := gdunsafe.UTF8.DecodeName(property.name)
				(reloadsExtension{}).InstanceSet(uintptr(id), name, property.value) // which keeps it again.
				gdunsafe.Free(name)
			}
			property.value.Free()
		}
	}
	reloadsEnterTree()
}

// reloadsPlugin is an editor plugin of the project's, and what it was in.
type reloadsPlugin struct{ node, parent Object.Instance }

// reloadsLeaveTree takes the project's editor plugins out of the editor's
// tree: what a plugin added to the editor as it entered (a dock, a menu item)
// is known to the module that is about to go, which removes it in ExitTree.
func reloadsLeaveTree() {
	reloadsStateMu.Lock()
	var objects []uint64
	for _, info := range reloadsInstances {
		if info.epoch == reloadsEpoch.Load() && info.class != "GoEditorPlugin" {
			objects = append(objects, info.obj)
		}
	}
	reloadsStateMu.Unlock()
	for _, obj := range objects {
		node := Object.Instance{gdreference.LetObject(reloadsObject(obj))}
		if is, _ := Object.Call(node, "is_class", "EditorPlugin").(bool); !is {
			continue
		}
		parent, ok := Object.Call(node, "get_parent").(Object.Any)
		if !ok || parent == nil {
			continue
		}
		plugin := reloadsPlugin{node, Object.Instance(parent.AsObject())}
		Object.Call(plugin.parent, "remove_child", plugin.node)
		reloadsPlugins = append(reloadsPlugins, plugin)
	}
	gd.Flush()
}

// reloadsEnterTree puts them back, for the module that has taken over to add
// what it does in EnterTree.
func reloadsEnterTree() {
	plugins := reloadsPlugins
	reloadsPlugins = nil
	for _, plugin := range plugins {
		Object.Call(plugin.parent, "add_child", plugin.node)
	}
}

// reloadsPropertyName is what a property is kept as.
func reloadsPropertyName(name gdunsafe.StringName) string {
	return reloadsNameOf(gdcast.To[uint64](name))
}
