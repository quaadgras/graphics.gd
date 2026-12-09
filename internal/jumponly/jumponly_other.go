//go:build O0 || !(go1.26 && (amd64 || arm64)) || cpp || godot

package jumponly

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// PtrcallFn is unused on unsupported platforms.
var PtrcallFn uintptr

// Call is gdunsafe.Object.CallShaped on unsupported platforms.
func Call[T gdunsafe.Returnable](object gdunsafe.Object, method gdunsafe.Method, shape gdunsafe.Shape, args unsafe.Pointer) T {
	return object.CallShaped[T](method, shape, args)
}
