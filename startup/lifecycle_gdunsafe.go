package startup

import (
	gdunsafe "graphics.gd"
	internal "graphics.gd/internal"
)

// lifecycleCallbacks is the part of the program's extension that the engine
// calls as it starts, runs its frames and stops.
type lifecycleCallbacks struct{}

func (lifecycleCallbacks) EngineInit(level gdunsafe.InitializationLevel) {
	lifecycle.Engine.Init(level)
}
func (lifecycleCallbacks) EngineExit(level gdunsafe.InitializationLevel) {
	lifecycle.Engine.Exit(level)
}
func (lifecycleCallbacks) FirstFrame() { lifecycle.MainLoop.FirstFrame() }
func (lifecycleCallbacks) EveryFrame() { lifecycle.MainLoop.EveryFrame() }
func (lifecycleCallbacks) FinalFrame() { lifecycle.MainLoop.FinalFrame() }

// Nothing here keeps a binding of its own for an engine object, or tells the
// editor which classes are in use.
func (lifecycleCallbacks) BindingCreated(gdunsafe.Object) gdunsafe.ExtensionBinding { return nil }
func (lifecycleCallbacks) EditorClassesUsed(*gdunsafe.PackedArray[gdunsafe.String]) {}

// The program's extension is this package's part and classdb's, which has
// the classes.
func init() {
	var program gdunsafe.Extension = lifecycleCallbacks{}
	if internal.ExtensionWithClasses != nil {
		program = internal.ExtensionWithClasses(program)
	}
	gdunsafe.SetExtension(program)
}
