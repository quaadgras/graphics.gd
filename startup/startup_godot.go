//go:build godot

package startup

// A program that the Godot engine is the operating system of (GOOS=godot)
// is loaded by the engine, which runs it: the engine's functions are the
// engine's own (see gdunsafe_raw.go), and so is the main loop. The
// program's main runs on the engine's main thread, as a thread of its own
// there: it goes on while the engine waits, and the engine goes on where
// the program waits for it, in LoadingScene (until the first frame) and in
// Scene (until the engine shuts down). What the engine calls of the
// program meanwhile is called in those calls.

import (
	"iter"
	"runtime"
	"slices"

	gdunsafe "graphics.gd"
	EngineClass "graphics.gd/classdb/Engine"
	gd "graphics.gd/internal"
	internal "graphics.gd/internal"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
)

// thimble_ready has the engine register what the program has queued, and
// returns at the first frame.
//
//gd:unsafe thimble_ready
func thimble_ready()

// thimble_yield returns when the engine shuts down.
//
//gd:unsafe thimble_yield
func thimble_yield() uint32

func init() {
	// The main goroutine is the engine's main thread's.
	runtime.LockOSThread()
	threadcheck.Init()
	gdunsafe.Init(extension, nil, nil, nil)
}

func (engine *engineAsSharedLibrary) Start() {
	thimble_ready()
}

func (engine *engineAsSharedLibrary) Scene() {
	thimble_yield()
	godotCleanup()
}

var godotCleanedUp bool

// godotCleanup is what an extension does as the engine's scene level ends.
func godotCleanup() {
	if godotCleanedUp {
		return
	}
	godotCleanedUp = true
	for _, cleanup := range slices.Backward(gd.Cleanups()) {
		cleanup()
	}
	// The frames have stopped, so nothing sweeps the objects Go was still
	// holding in the last of them: they are released here, and so are the
	// ones made off the main thread, which wait on the garbage collector.
	gdreference.GC(gd.Free)
	gdreference.GC(gd.Free)
	gdreference.FreeThreadObjects()
	pointers.Cycle()
	pointers.Cycle()
	internal.Linked = false
}

func (engine *engineAsSharedLibrary) Rendering() iter.Seq[Float.X] {
	panic("startup.Rendering is not supported where the engine runs the program")
}

func init() {
	lifecycle.Engine = engineCallbacks{
		Init: func(level gdunsafe.InitializationLevel) {
			gd.Init(gdunsafe.InitializationLevel(level))
			if level == 2 {
				for _, fn := range gd.StartupFunctions {
					fn()
				}
				for _, fn := range gd.PostStartupFunctions {
					fn()
				}
			}
		},
		Exit: func(level gdunsafe.InitializationLevel) {
			if level == 2 {
				godotCleanup()
			}
		},
	}
	lifecycle.MainLoop.FirstFrame = func() {
		internal.LinkPlatform() // the platform API classes exist now (see internal.PlatformLinks)
		Callable.Cycle()
		if EngineClass.IsEditorHint() {
			editorSetup()
		}
	}
	lifecycle.MainLoop.EveryFrame = func() {
		// The engine's calls of the program stay in Go's scheduler for the
		// frame (no-op where the runtime has no such mode).
		fastcbFrame()
		Callable.Cycle()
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
