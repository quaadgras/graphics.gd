package startup

// The wasip1 build of graphics.gd is the hot-reloadable "guest" half of
// the reloads runtime (see reloads.go, built with -tags reloads): the
// native host process owns the engine and re-instantiates this module
// whenever the project's source changes. All engine calls tunnel through
// the "gd" wasm import module and all engine callbacks arrive through
// the on_* wasm exports (startup_wasip1_v2.go).
//
// Everything runs on the host's engine main thread: the guest never
// blocks. Instead of parking in Scene(), it repeatedly calls the host's
// yield import, and the host runs one engine iteration inside each call.
// Engine callbacks therefore re-enter this module only as nested calls
// while it is suspended inside a host import, which is the supported
// wasmexport reentrancy pattern — no cross-thread entry ever happens.

import (
	"iter"
	"os"
	"slices"
	"time"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	EngineClass "graphics.gd/classdb/Engine"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	internal "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
)

// reloads_adopt hands an engine object that outlived the previous
// module over to this one: a fresh Go instance of the given class (this
// module's class token) is bound to the existing object. Called by the
// host after a swap, once this module's registrations have flushed.
//
//go:wasmexport reloads_adopt
func reloads_adopt(class uint64, obj uint64) uint64 {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	return uint64(gd.ExtensionInstanceAdopt(uintptr(class), gdcast.To[gdunsafe.Object](obj)))
}

// reloads_adopted follows for each instance that reloads_adopt returned, once
// it has been called for every object.
//
//go:wasmexport reloads_adopted
func reloads_adopted(instance uint64) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	gd.ExtensionInstanceAdopted(uintptr(instance))
}

// reloads_adopt_script attaches the class of a script to an object that has
// a script instance of the previous module's: the host gives that instance
// to this module, in place of a new one (see gd_script_instance_new there).
//
//go:wasmexport reloads_adopt_script
func reloads_adopt_script(script uint64, owner uint64) {
	defer threadcheck.LeaveFrame(threadcheck.EnterFrame())
	if gd.ScriptInstanceAdopt != nil {
		gd.ScriptInstanceAdopt(gdcast.To[gdunsafe.Object](script), gdcast.To[gdunsafe.Object](owner))
	}
}

// reloads_ready signals that the guest's registrations are queued: the
// host binds this module's exports and replays the engine initialization
// levels into on_engine_init before returning, so the call comes back
// with the guest fully linked and its classes registered.
//
//go:wasmimport reloads ready
func reloads_ready()

// reloads_yield runs one engine iteration on the host. It reports 0 to
// keep going, 1 when the engine is shutting down and 2 when the host
// wants to swap this module out for a newer build.
//
//go:wasmimport reloads yield
func reloads_yield() uint32

// reloads_frame is reloads_yield, except that it returns after each frame:
// when the engine runs its own frames (in a godot process), reloads_yield
// returns once there is something else than frames.
//
//go:wasmimport reloads frame
func reloads_frame() uint32

// reloads_build has the host build the project again if its source has
// changed, and reports whether the project builds (1) or not (0): what the
// compiler said is shown by the host.
//
//go:wasmimport reloads build
func reloads_build() uint32

func init() {
	editorBuild = func() bool { return reloads_build() != 0 }
}

const (
	reloadsKeepRunning = 0
	reloadsShutdown    = 1
	reloadsSwap        = 2
)

func (engine *engineAsSharedLibrary) Start() {
	reloads_ready()
	if EngineClass.IsEditorHint() {
		// A native build never runs the project's main past LoadingScene
		// in the editor (stop_main): the code after it expects a running
		// game, and in a godot process the editor is still in the middle
		// of its scene-level initialization here (#344). Serve the
		// session from here and end main once it is over.
		engine.Scene()
		os.Exit(0)
	}
}

func (engine *engineAsSharedLibrary) Scene() {
	code := uint32(reloadsKeepRunning)
	for code == reloadsKeepRunning {
		code = reloads_yield()
	}
	engine.leave(code)
}

// leave follows the last frame that this module has, for the reason that the
// host gave.
func (engine *engineAsSharedLibrary) leave(code uint32) {
	if code == reloadsSwap {
		// The module is being swapped out while the engine keeps
		// running: run NO cleanups — they would unregister classes and
		// free engine objects that live engine state still references
		// (Godot frees extension method binds with no live-instance
		// protection). The host marks everything this module owned as
		// stale instead, and the replacement module takes over.
		return
	}
	reloadsCleanup()
}

// reloadsCleanedUp records that the cleanups already ran from the scene
// level exit callback (the static host tears the engine down while this
// module is still inside reloads_yield), so Scene must not repeat them
// against an engine that is gone.
var reloadsCleanedUp bool

func reloadsCleanup() {
	if reloadsCleanedUp {
		return
	}
	reloadsCleanedUp = true
	for _, cleanup := range slices.Backward(gd.Cleanups()) {
		cleanup()
	}
	// The frames have stopped, so nothing sweeps the objects Go
	// was still holding in the last of them: release them here
	// (one pass to expire, one to free) or they leak at exit.
	// Likewise the ones made off the main thread, which wait on the
	// garbage collector.
	gdreference.GC(gd.Free)
	gdreference.GC(gd.Free)
	gdreference.FreeThreadObjects()
	pointers.Cycle()
	pointers.Cycle()
	internal.Linked = false
}

func (engine *engineAsSharedLibrary) Rendering() iter.Seq[Float.X] {
	classdb.Register[goSceneTree]()
	startup.Start() // does not return in the editor.
	return func(yield func(dt Float.X) bool) {
		last := time.Now()
		for {
			if code := reloads_frame(); code != reloadsKeepRunning {
				engine.leave(code)
				return
			}
			now := time.Now()
			dt := now.Sub(last)
			last = now
			if !yield(Float.X(dt.Seconds())) {
				break
			}
		}
		// The engine is the host's, and closes as it does for any project.
		if tree, ok := Object.As[SceneTree.Instance](EngineClass.GetMainLoop()); ok {
			tree.Quit()
		}
		engine.Scene()
	}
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
			// On a module swap the engine keeps running and never fires
			// exit callbacks, so cleanup normally runs at the end of
			// Scene. When the host does forward the scene level exit,
			// the engine is shutting down underneath this module: clean
			// up now, after the scene tree is gone and before the engine
			// is, exactly where a native extension would.
			if level == 2 {
				reloadsCleanup()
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
		Callable.Cycle()
		// Nothing drains the guest's ring at callback returns (natively
		// gd.c does), so flush buffered calls once a frame, as the native
		// EveryFrame does: otherwise a QueueRedraw from Process waits for
		// the next value-returning call or a full ring (256 calls).
		ring.Main.Flush()
		// The same frame sweep the native EveryFrame runs: without it
		// nothing ever releases the objects the guest creates.
		keep_reachable_instances_alive()
		gd.CycleAnchors()
		gdreference.GC(gd.Free)
		pointers.Cycle()
	}
	lifecycle.MainLoop.FinalFrame = func() {}
}
