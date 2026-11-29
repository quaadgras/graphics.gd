package gd

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
)

// CurrentExtension returns the program's extension, what gdunsafe.Init was
// given, which gdunsafe has no reason to export.
//
//go:linkname CurrentExtension graphics%2egd.currentExtension
func CurrentExtension() gdunsafe.Extension
