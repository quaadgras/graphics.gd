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

// Nothing here keeps an association of its own for an engine object, or
// tells the editor which classes are in use.
func (lifecycleCallbacks) NewAssociation(gdunsafe.Object) gdunsafe.ObjectAssociation { return nil }
func (lifecycleCallbacks) EditorClassesUsed(*gdunsafe.PackedArray[gdunsafe.String])  {}

// extension is what the engine is to call, which the program gives to
// gdunsafe.Init as it starts: this package's part, and classdb's, which has
// the classes.
var extension gdunsafe.ExtensionImplementation = lifecycleCallbacks{}

func init() {
	if internal.ExtensionWithClasses != nil {
		extension = internal.ExtensionWithClasses(extension)
	}
}
