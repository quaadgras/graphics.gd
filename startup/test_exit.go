//go:build cgo && !cpp

package startup

import (
	"fmt"
	"os"
	"runtime"
	"time"

	EngineClass "graphics.gd/classdb/Engine"
	"graphics.gd/classdb/SceneTree"
	"graphics.gd/internal/fastcb"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Object"
)

// closeEngineAfterTests has the engine closed when the tests of a gd test are
// over, which they say with os.Exit, on Windows. The process ends there with
// the engine in the middle of a frame, and Windows still has the engine's
// static variables destroyed: they reported what was in use, of the engine's
// own, as leaks, after every run. An engine that is closed reports only what is
// leaked. (Elsewhere os.Exit ends the process without a word.)
func closeEngineAfterTests() {
	if runtime.GOOS != "windows" {
		return
	}
	code := 1 // of a run that failed, as go test has it.
	fastcb.AtExit(func() { closeEngine(code) }, true)
	fastcb.AtExit(func() { code = 0 }, false) // which is called first.
}

// closeEngine closes the engine, which ends the process. It returns if that
// cannot be, for os.Exit to end it.
func closeEngine(code int) {
	if threadcheck.Main() {
		return // the engine is waiting for this very call.
	}
	defer func() { recover() }() // the engine is closing already.
	tree, ok := Object.As[SceneTree.Instance](EngineClass.GetMainLoop())
	if !ok {
		return
	}
	tree.MoreArgs().Quit(code)
	time.Sleep(closeEngineLimit)
	fmt.Fprintln(os.Stderr, "graphics.gd: the engine did not close after the tests, which have ended")
}

const closeEngineLimit = 20 * time.Second
