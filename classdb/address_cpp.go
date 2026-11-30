//go:build cpp

package classdb

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// pointerTo returns an address in the engine's memory as a pointer.
func pointerTo(addr gdunsafe.Pointer) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
