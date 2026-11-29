package GDExtension

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
)

// LibraryPath is the path to the shared library that contains the current GD extension.
func LibraryPath() string {
	return pointers.New[gd.String](gdcast.StringWord(libraryLocation())).String()
}

// libraryLocation is the engine's, by way of graphics.gd, which has no
// reason to export it.
//
//go:linkname libraryLocation graphics%2egd.libraryLocation
func libraryLocation() gdunsafe.String
