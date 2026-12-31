//go:build !generate && (!cgo || wasm || cpp) && !(js && !precision_double)

package gd

import (
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
)

// CallSetter calls a method of obj that has no result and takes one argument of
// up to eight bytes, which is in the low bytes of word.
func CallSetter(obj [1]gdreference.Object, method gdunsafe.Method, shape gdunsafe.Shape, word uint64) {
	ObjectChecked(obj).CallShaped[struct{}](method, shape, unsafe.Pointer(&word))
	runtime.KeepAlive(obj[0].Anchor())
}
