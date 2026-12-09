//go:build (!cgo || godot) && !js

package ring

import "unsafe"

// Call makes one of the buffered calls. It is set by the package that
// reaches the engine (graphics.gd), which this one cannot import.
var Call func(object, method uintptr, result unsafe.Pointer, shape uint64, args unsafe.Pointer)

// Adopt is a no-op here: there is no C side to drain the ring.
func Adopt() {}

func flush(entries unsafe.Pointer, tail, head uint32) {
	ring := (*[Size]Entry)(entries)
	for i := tail; i != head; i++ {
		CrashIndex = i & Mask
		e := &ring[i&Mask]
		Call(e.Object, e.Method, unsafe.Pointer(&e.Result[0]), e.Shape, unsafe.Pointer(&e.Args[0]))
	}
	CrashIndex = 0xFFFFFFFF
}
