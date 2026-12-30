package gd

import (
	"runtime"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// Elsewhere reports whether the caller is a goroutine of the program's own,
// which is to have the main thread make its calls: see [Later] and [Wait].
func Elsewhere() bool { return !threadcheck.Main() && !threadcheck.Engine() }

// Later has the main thread run fn, which calls a method of obj, in the order
// of the caller's other calls, without waiting for it. Nothing is called if
// the object has been freed by then.
func Later(obj gdunsafe.Object, fn func()) {
	id := obj.ID()
	ring.Threads.Defer(func() {
		if id.Object() == obj {
			fn()
		}
	})
}

// Wait has the main thread run fn, after what was given to [Later], and waits
// for it.
func Wait(fn func()) { ring.Threads.Run(fn) }

// LaterStatic is [Later] for a method of a class.
func LaterStatic(fn func()) { ring.Threads.Defer(fn) }

// LaterWith is [Later] for a function that is given the objects, the first of
// which is the one that it calls a method of. It has to use those: the caller's
// own references may change at any time (it gives an object to the engine, say).
// Nothing is called if any of them has been freed by then.
func LaterWith(fn func(objects []gdreference.Object), objects ...[1]gdreference.Object) {
	ring.Threads.Defer(withObjects(fn, objects))
	runtime.KeepAlive(objects)
}

// WaitWith is [Wait] for a function that is given the objects, as [LaterWith] is.
func WaitWith(fn func(objects []gdreference.Object), objects ...[1]gdreference.Object) {
	ring.Threads.Run(withObjects(fn, objects))
	runtime.KeepAlive(objects)
}

func withObjects(fn func(objects []gdreference.Object), objects [][1]gdreference.Object) func() {
	ObjectChecked(objects[0])
	held := make([]gdreference.Object, len(objects))
	ids := make([]gdunsafe.ObjectID, len(objects))
	for i, obj := range objects {
		if raw := gdreference.GetObject(obj[0]); raw != (gdunsafe.Object{}) {
			held[i], ids[i] = gdreference.RawObject(raw), raw.ID()
		}
	}
	return func() {
		for i, obj := range held {
			if ids[i].Object() != gdreference.GetObject(obj) {
				return // it has been freed.
			}
		}
		fn(held)
		ring.Main.Flush() // the call that the caller made next is not to overtake it.
	}
}
