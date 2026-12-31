//go:build !generate && !precision_double && js

package gd

import (
	"math"
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	float "graphics.gd/variant/Float"
)

// CallSetterVector2 is [CallSetter] for a method that takes a vector.
func CallSetterVector2(obj [1]gdreference.Object, method gdunsafe.Method, x, y float.X) {
	CallSetter(obj, method, gdunsafe.ShapeVector2<<4, uint64(math.Float32bits(x))|uint64(math.Float32bits(y))<<32)
}

// CallSetter calls a method of obj that has no result and takes one argument of
// up to eight bytes, which is in the low bytes of word. It fills in the entry
// of the ring itself, as natively, where nothing has to be looked up first.
func CallSetter(obj [1]gdreference.Object, method gdunsafe.Method, shape gdunsafe.Shape, word uint64) {
	if raw := gdreference.PinnedObject(obj[0]); raw != (gdunsafe.Object{}) {
		if e := ring.Main.Next(); e != nil {
			e.Object = gdcast.To[uintptr](raw)
			e.Method = gdcast.To[uintptr](method)
			e.Shape = uint64(shape)
			*(*uint64)(unsafe.Pointer(&e.Args)) = word
			runtime.KeepAlive(obj[0].Anchor())
			return
		}
	}
	ObjectChecked(obj).CallShaped[struct{}](method, shape, unsafe.Pointer(&word))
	runtime.KeepAlive(obj[0].Anchor())
}
