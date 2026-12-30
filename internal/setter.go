//go:build !generate && cgo && !wasm && !cpp

package gd

import (
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// CallSetter calls a method of obj that has no result and takes one argument of
// up to eight bytes, which is in the low bytes of word. That is most of the
// methods that set something, and what a _process mostly ends in, so it is
// [ObjectChecked] and [gdunsafe.Object.CallShaped] in one function: the
// reference is checked and the call is written to the ring, with nothing in
// between. The argument is in a register all the way, and is written once, as
// the word that the engine reads: the parts of a vector that are written one by
// one and then read together have the processor wait for them.
//
// Its caller is a method of a class, which is too large to be inlined (as
// TestCallerOfSetter checks): the call is recorded with where that was called, to
// be reported if it crashes the engine.
//
//go:noinline
func CallSetter(obj [1]gdreference.Object, method gdunsafe.Method, shape gdunsafe.Shape, word uint64) {
	if pc := threadcheck.MainCaller(); pc != 0 {
		if raw := gdreference.PinnedObject(obj[0]); raw != (gdunsafe.Object{}) {
			if e := ring.Main.Next(); e != nil {
				e.Object = gdcast.To[uintptr](raw)
				e.Method = gdcast.To[uintptr](method)
				e.Shape = uint64(shape)
				*(*uint64)(unsafe.Pointer(&e.Args)) = word
				e.PC = pc
				runtime.KeepAlive(obj[0].Anchor())
				return
			}
		}
	}
	callSetter(obj, method, shape, word)
}

// callSetter does the same for any reference, on any thread.
//
//go:noinline
func callSetter(obj [1]gdreference.Object, method gdunsafe.Method, shape gdunsafe.Shape, word uint64) {
	ObjectChecked(obj).CallShaped[struct{}](method, shape, unsafe.Pointer(&word))
	runtime.KeepAlive(obj[0].Anchor())
}
