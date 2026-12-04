//go:build cgo && !cpp

package startup

import "C"

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// graphics_gd_extension_init is what the extension's entry symbol
// (cgo_extension_init, in startup_cgo.c) passes the engine's arguments on
// to, so that gdunsafe.Init is given the program's extension with them.
//
//export graphics_gd_extension_init
func graphics_gd_extension_init(getProcAddress, library, initialization unsafe.Pointer) uint8 {
	if gdunsafe.Init(extension, getProcAddress, library, initialization) {
		return 1
	}
	return 0
}
