package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// On the web the engine is a WebAssembly module of its own, whose memory is
// not this program's: a gdunsafe.Pointer is an address in it, which is
// read and written through graphics.gd (see gdunsafe.PointerTo).

type gdptr uint32

type EnginePointer = uint32

func UnsafeGet[T any](frame gdunsafe.Pointer, index int) (value T) {
	// frame is a list of the engine's pointers, one per argument.
	addr := gdunsafe.Pointer(gdunsafe.PointerTo[uint32](frame + gdunsafe.Pointer(index)*4).Get())
	addr.Read(unsafe.Slice((*byte)(unsafe.Pointer(&value)), unsafe.Sizeof(value)))
	return value
}

func UnsafeSet[T any](addr gdunsafe.Pointer, value T) {
	to := gdunsafe.MutablePointer(addr)
	to.Write(unsafe.Slice((*byte)(unsafe.Pointer(&value)), unsafe.Sizeof(value)))
}
