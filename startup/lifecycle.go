package startup

import "graphics.gd/internal/gdextension"

// lifecycle is what this package does as the engine starts, runs its frames
// and stops. Each platform's start-up fills it in (and the reloads host
// wraps it, to pass each event on to its guest); lifecycle_*.go has the
// engine call it.
var lifecycle struct {
	Engine   engineCallbacks
	MainLoop mainLoopCallbacks
}

type engineCallbacks struct {
	Init func(level gdextension.InitializationLevel) // the engine has reached a level of its start-up
	Exit func(level gdextension.InitializationLevel) // the engine is leaving a level
}

type mainLoopCallbacks struct {
	FirstFrame func() // once, before the first frame
	EveryFrame func() // once a frame, after the scene has processed
	FinalFrame func() // once, after the last frame
}
