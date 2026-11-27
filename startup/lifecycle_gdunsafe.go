package startup

import gdunsafe "graphics.gd"

// gdunsafe reports the engine's lifecycle, on every platform.
func init() {
	gdunsafe.OnEngineInit(func(level gdunsafe.InitializationLevel) { lifecycle.Engine.Init(level) })
	gdunsafe.OnEngineExit(func(level gdunsafe.InitializationLevel) { lifecycle.Engine.Exit(level) })
	gdunsafe.OnFirstFrame(func() { lifecycle.MainLoop.FirstFrame() })
	gdunsafe.OnEveryFrame(func() { lifecycle.MainLoop.EveryFrame() })
	gdunsafe.OnFinalFrame(func() { lifecycle.MainLoop.FinalFrame() })
}
