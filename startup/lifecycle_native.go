//go:build cgo && !wasm

package startup

import (
	"graphics.gd/gdunsafe"
	"graphics.gd/internal/gdextension"
)

// The engine is initialised with gdunsafe (see cgo_extension_init), which
// reports its lifecycle.
func init() {
	gdunsafe.OnEngineInit(func(level gdunsafe.InitializationLevel) {
		lifecycle.Engine.Init(gdextension.InitializationLevel(level))
	})
	gdunsafe.OnEngineExit(func(level gdunsafe.InitializationLevel) {
		lifecycle.Engine.Exit(gdextension.InitializationLevel(level))
	})
	gdunsafe.OnFirstFrame(func() { lifecycle.MainLoop.FirstFrame() })
	gdunsafe.OnEveryFrame(func() { lifecycle.MainLoop.EveryFrame() })
	gdunsafe.OnFinalFrame(func() { lifecycle.MainLoop.FinalFrame() })
}
