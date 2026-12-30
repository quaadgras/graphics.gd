//go:build !generate && !precision_double && cgo && !wasm && !cpp

package gd

import (
	"math"
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	float "graphics.gd/variant/Float"
)

// CallSetterVector2 is [CallSetter] for a method that takes a vector. It is
// written out, as a call of CallSetter may or may not be inlined, and the call
// would be recorded with the wrong caller if it was not.
//
//go:noinline
func CallSetterVector2(obj [1]gdreference.Object, method gdunsafe.Method, x, y float.X) {
	word := uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32
	if pc := threadcheck.MainCaller(); pc != 0 {
		if raw := gdreference.PinnedObject(obj[0]); raw != (gdunsafe.Object{}) {
			if e := ring.Main.Next(); e != nil {
				e.Object = gdcast.To[uintptr](raw)
				e.Method = gdcast.To[uintptr](method)
				e.Shape = uint64(gdunsafe.ShapeVector2 << 4)
				*(*uint64)(unsafe.Pointer(&e.Args)) = word
				e.PC = pc
				runtime.KeepAlive(obj[0].Anchor())
				return
			}
		}
	}
	callSetter(obj, method, gdunsafe.ShapeVector2<<4, word)
}
