//go:build !generate && (precision_double || !cgo || wasm || cpp) && !(js && !precision_double)

package gd

import (
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
	float "graphics.gd/variant/Float"
)

// CallSetterVector2 calls a method that has no result and takes a vector, which
// is too large for [CallSetter] where a Float.X is a float64.
func CallSetterVector2(obj [1]gdreference.Object, method gdunsafe.Method, x, y float.X) {
	v := [2]float.X{x, y}
	ObjectChecked(obj).CallShaped[struct{}](method, gdunsafe.ShapeVector2<<4, unsafe.Pointer(&v))
	runtime.KeepAlive(obj[0].Anchor())
}
