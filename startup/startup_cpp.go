//go:build cpp

package startup

import (
	"iter"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"

	"graphics.gd/classdb"
	EngineClass "graphics.gd/classdb/Engine"
	internal "graphics.gd/internal"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
)

// The engine is a package, which cmd/cc translates to Go and the program
// imports in a file with the cpp tag:
//
//	import _ "github.com/splizard/godot"
//
// It is not imported here, as go mod tidy and go get do not look at build tags:
// every program that uses graphics.gd would download the engine's source.

// The engine is part of the program, which starts it.

//go:linkname engineNew graphics%2egd.engineNew
func engineNew(args []string) gdunsafe.Object

//go:linkname engineStart graphics%2egd.engineStart
func engineStart(engine gdunsafe.Object) bool

//go:linkname engineIteration graphics%2egd.engineIteration
func engineIteration(engine gdunsafe.Object) bool

//go:linkname engineFree graphics%2egd.engineFree
func engineFree(engine gdunsafe.Object)

// engineAsPartOfProgram is an engine that this program has made.
type engineAsPartOfProgram struct{ engine gdunsafe.Object }

func init() {
	runtime.LockOSThread() // the thread that runs main is the engine's main thread
	threadcheck.Init()
	lifecycle.Engine = engineCallbacks{Init: engineReached, Exit: engineLeaving}
	lifecycle.MainLoop.FirstFrame = func() {
		internal.LinkPlatform() // the platform API classes exist now (see internal.PlatformLinks)
		Callable.Cycle()
		if EngineClass.IsEditorHint() {
			editorSetup()
		}
	}
	setMainExtension()
	gdunsafe.Init(extension, nil, nil, nil)
	args := os.Args
	if testing.Testing() {
		args = []string{os.Args[0], "--headless", "--path", "graphics"} // the arguments are the tests'
	}
	engine := engineNew(args)
	if engine == (gdunsafe.Object{}) {
		os.Exit(0)
	}
	startup = &engineAsPartOfProgram{engine}
}

func engineReached(level gdunsafe.InitializationLevel) {
	internal.Init(level)
	if level == gdunsafe.InitializationLevelScene {
		ring.Threads.Open()
		for _, fn := range internal.StartupFunctions {
			fn()
		}
		for _, fn := range internal.PostStartupFunctions {
			fn()
		}
	}
}

func engineLeaving(level gdunsafe.InitializationLevel) {
	if level != gdunsafe.InitializationLevelScene {
		return
	}
	ring.Threads.Close()
	for _, cleanup := range slices.Backward(internal.Cleanups()) {
		cleanup()
	}
	// The frames have stopped, so nothing sweeps the objects Go was still
	// holding in the last of them: release them here (one pass to expire, one
	// to free) or they leak at exit.
	gdreference.GC(internal.Free)
	gdreference.GC(internal.Free)
	gdreference.FreeThreadObjects()
	pointers.Cycle()
	pointers.Cycle()
	internal.Linked = false
}

func (program *engineAsPartOfProgram) Start() {
	if !startingEngine() {
		return
	}
	if !engineStart(program.engine) {
		os.Exit(1)
	}
}

func (program *engineAsPartOfProgram) Scene() {
	for !engineIteration(program.engine) {
	}
	engineFree(program.engine)
}

func (program *engineAsPartOfProgram) Rendering() iter.Seq[Float.X] {
	classdb.Register[goSceneTree]()
	program.Start()
	if EngineClass.IsEditorHint() {
		program.Scene()
		return func(yield func(dt Float.X) bool) {}
	}
	return func(yield func(dt Float.X) bool) {
		last := time.Now()
		for !engineIteration(program.engine) {
			now := time.Now()
			dt := now.Sub(last)
			last = now
			if !yield(Float.X(dt.Seconds())) {
				break
			}
		}
		engineFree(program.engine)
	}
}
