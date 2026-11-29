package gd

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
)

// CurrentExtension returns the program's extension, what gdunsafe.Init was
// given, which gdunsafe has no reason to export.
//
//go:linkname CurrentExtension graphics%2egd.currentExtension
func CurrentExtension() gdunsafe.ExtensionImplementation

// EngineLog reports a message the way the engine reports its own, as an
// error (level 0), a warning (1) or an error in a script (2), which gdunsafe
// has no reason to export.
//
//go:linkname EngineLog graphics%2egd.engineLog
func EngineLog(level uint32, text, code, fn, file string, line int, notifyEditor bool)
