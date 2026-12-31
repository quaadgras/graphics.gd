package startup

import (
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/variant/Callable"

	_ "unsafe"
)

//go:linkname keep_reachable_instances_alive graphics.gd/classdb.keep_reachable_instances_alive
func keep_reachable_instances_alive()

//go:linkname end_neighbours graphics.gd/classdb.endNeighbours
func end_neighbours()

// callDeferred calls the functions that [Callable.Defer] was given, after the engine
// calls that were made before it was: a goroutine's calls wait for the main thread,
// so that the function would find that they had not been made. The engine must not
// be in the middle of anything, see [ring.Threads].
func callDeferred() {
	Callable.CycleAfter(func() {
		ring.Main.Flush() // which a goroutine may have waited for.
		ring.Threads.Settle()
	})
}

func init() {
	lifecycle.MainLoop.EveryFrame = func() {
		// Engage/refresh resident-callback mode for engine-owns-loop builds
		// (no-op on static builds and without the fastcb runtime patch).
		fastcbFrame()
		// Hand the main ring to C (idempotent): from here on the callback
		// trampolines drain buffered calls in C as each callback returns, so
		// the flushes below usually find the ring empty.
		ring.Adopt()
		// Release any sticky-P held across this frame's virtual-call batch
		// before the frame-boundary GC/flush work below (which allocates and
		// must not run while a P is held sticky). No-op until sticky is armed.
		stickyEndFrame()
		end_neighbours() // before anything that is to run in between frames.
		callDeferred()
		ring.Main.Flush()
		// Drain calls queued by user goroutines (cross-thread dispatch),
		// keeping a frame-period-sized window open for the follow-up calls
		// of goroutines released by the drain (see ring.FollowUpRatio), then
		// flush anything their engine callbacks buffered in response.
		ring.Threads.FlushFrame()
		ring.Main.Flush()
		keep_reachable_instances_alive()
		gd.CycleAnchors()
		gdreference.GC(gd.Free)
		pointers.Cycle()
	}
	lifecycle.MainLoop.FinalFrame = func() {
		fastcbShutdown()
	}
}
