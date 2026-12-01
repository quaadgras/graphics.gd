//go:build cpp

package gd

import (
	gdunsafe "graphics.gd"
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
