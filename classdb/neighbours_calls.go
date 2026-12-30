package classdb

import (
	gd "graphics.gd/internal"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/notifyfilter"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
)

// The calls that a node makes to the engine wait in the ring, until the engine
// is returned to. When it is the engine that processes each node, that is before
// the next one is: whatever a call does (remove a node, or have a signal call
// into Go) has been done by then. So it has to be when they are processed from
// here, except that there is no telling for a call that only changes something
// about the node, which those here do. They are most of what many small nodes
// do, and having these wait for each other is what makes them fast.
//
// A node can be told that it was moved (set_notify_local_transform), so there
// are none of these once there is a class that listens to its notifications.
var quietMethods = [...]struct {
	class, name string
	hash        int64
}{
	{"Node2D", "translate", 743155724},
	{"Node2D", "rotate", 373806689},
	{"Node2D", "move_local_x", 2087892650},
	{"Node2D", "move_local_y", 2087892650},
	{"Node2D", "global_translate", 743155724},
	{"Node2D", "apply_scale", 743155724},
	{"Node2D", "set_position", 743155724},
	{"Node2D", "set_rotation", 373806689},
	{"Node2D", "set_rotation_degrees", 373806689},
	{"Node2D", "set_skew", 373806689},
	{"Node2D", "set_scale", 743155724},
	{"Node2D", "set_global_position", 743155724},
	{"Node2D", "set_global_rotation", 373806689},
	{"Node2D", "set_global_rotation_degrees", 373806689},
	{"Node2D", "set_global_scale", 743155724},
	{"Node2D", "set_transform", 2761652528},
	{"Node2D", "set_global_transform", 2761652528},
	{"Node3D", "set_position", 3460891852},
	{"Node3D", "set_rotation", 3460891852},
	{"Node3D", "set_rotation_degrees", 3460891852},
	{"Node3D", "set_scale", 3460891852},
	{"Node3D", "set_quaternion", 1727505552},
	{"Node3D", "set_basis", 1055510324},
	{"Node3D", "set_transform", 2952846383},
	{"Node3D", "set_global_transform", 2952846383},
	{"Node3D", "set_global_position", 3460891852},
	{"Node3D", "set_global_rotation", 3460891852},
	{"Node3D", "translate", 3460891852},
	{"Node3D", "rotate_x", 373806689},
	{"Node3D", "rotate_y", 373806689},
	{"Node3D", "rotate_z", 373806689},
	{"CanvasItem", "set_modulate", 2920490490},
	{"CanvasItem", "set_self_modulate", 2920490490},
	{"CanvasItem", "queue_redraw", 3218959716},
}

// quiet has these methods, each at the first empty place from its quietIndex on.
var quiet [256]uintptr

func quietIndex(method uintptr) uint8 { return uint8(method>>4 ^ method>>12) }

func isQuiet(method uintptr) bool {
	i := quietIndex(method)
	for quiet[i] != method {
		if quiet[i] == 0 {
			return false
		}
		i++
	}
	return true
}

// linkQuietMethods returns those that the engine doesn't have.
func linkQuietMethods() (unknown []string) {
	for _, method := range quietMethods {
		class, name := gd.NewStringName(method.class), gd.NewStringName(method.name)
		if raw := gdcast.To[uintptr](gdunsafe.Class(pointers.Get(class)).MethodByName(pointers.Get(name), method.hash)); raw != 0 {
			i := quietIndex(raw)
			for quiet[i] != 0 && quiet[i] != raw {
				i++
			}
			quiet[i] = raw
		} else {
			unknown = append(unknown, method.class+"."+method.name)
		}
		class.Free()
		name.Free()
	}
	return unknown
}

// finishCalls has the engine do what the node before asked it to, if that could
// make a difference to the next. seen is where the ring was as it was called
// last, and it returns where it is now.
func finishCalls(seen uint32) uint32 {
	calls := ring.Main.Since(&seen)
	if calls > 0 && notifyfilter.Wanted() {
		ring.Main.Flush()
		return ring.Main.Head()
	}
	for ; calls > 0; calls-- {
		method := ring.Main.Entries[seen%ring.Size].Method
		if !isQuiet(method) {
			ring.Main.Flush()
			return ring.Main.Head()
		}
		seen++
	}
	return seen
}
