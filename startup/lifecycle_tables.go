//go:build !cgo || wasm

package startup

import "graphics.gd/internal/gdextension"

// The web and the reloads guest are still initialised through the table of
// callbacks, which reports the engine's lifecycle.
func init() {
	gdextension.On.Engine.Init = func(level gdextension.InitializationLevel) { lifecycle.Engine.Init(level) }
	gdextension.On.Engine.Exit = func(level gdextension.InitializationLevel) { lifecycle.Engine.Exit(level) }
	gdextension.On.MainLoop.FirstFrame = func() { lifecycle.MainLoop.FirstFrame() }
	gdextension.On.MainLoop.EveryFrame = func() { lifecycle.MainLoop.EveryFrame() }
	gdextension.On.MainLoop.FinalFrame = func() { lifecycle.MainLoop.FinalFrame() }
}
