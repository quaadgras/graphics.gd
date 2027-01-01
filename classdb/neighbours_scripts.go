package classdb

import (
	"strings"
	"sync/atomic"
	"time"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb/FileAccess"
	gd "graphics.gd/internal"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/threadcheck"
)

// A script may ask the engine whether a node is processing, or have it stop, so
// there is no list once a script has been loaded. The engine doesn't tell which
// there are, but it does ask each loader of resources whether it is the one for a
// file, right before that is loaded: so there is a loader here that is for none, and
// hears of every script, whatever thread loads it and wherever from. One that is in
// the project and never loaded makes no difference, such as that of an addon which
// is for the editor.
//
// There is no such loader in a browser, where the threads that load things can't call
// Go: there it goes by what there is in the project (see neighbours_scripts_js.go).
//
// It goes by the names of files. A script that is saved within a scene isn't heard
// of, nor is a signal of a scene that is connected to set_process: that takes
// reading everything that is loaded. It only matters if they have a node stop or
// start that Go processes, and GDDEBUG=noneighbours is there for a program that has
// such a scene.

var (
	neighboursFound string // what there is no list because of
	programLooked   bool   // whether [scriptsOfProgram] is done
)

// scriptFile is the path of the script that was heard of first.
var scriptFile atomic.Pointer[string]

// scriptHeard ends the list if a script was loaded. That is before it is, if the
// main thread loads it, or before anything in Go gets to have what another thread
// loaded, and as a frame begins or ends.
func scriptHeard() {
	if gd.ScriptHeard.Load() != 2 || !threadcheck.Main() {
		return
	}
	gd.ScriptHeard.Store(3)
	neighboursOff(*scriptFile.Load())
}

// scriptsOfProgram returns what there is that may have scripts, or work like one,
// without any of it being heard of as it is loaded. It is done a little at a time if
// that takes a while, each time that it is called.
func scriptsOfProgram() (what string, done bool) {
	if what := scriptsLinked(); what != "" {
		return what, true
	}
	return scriptsNamed(scriptsSpend)
}

// scriptsSpend is how long [scriptsNamed] may take in each frame.
const scriptsSpend = 500 * time.Microsecond

// scriptsLinked is the part of [scriptsOfProgram] that isn't in the project's files.
func scriptsLinked() string {
	if gd.UsesGDScript {
		return "the GDScript package in the program"
	}
	name := gd.NewStringName("CSharpScript")
	dotnet := gdunsafe.Class(pointers.Get(name)).Tag() != (gdunsafe.ClassTag{})
	name.Free()
	if dotnet {
		return "C# in the engine"
	}
	// extensions other than this one.
	if list := string(FileAccess.GetFileAsBytes("res://.godot/extension_list.cfg")); len(strings.Fields(list)) > 1 {
		return "another extension in the project"
	}
	return ""
}
