package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// On the web the engine is a WebAssembly module of its own, whose memory is
// not this program's: a gdunsafe.Pointer is an address in it, which is
// read and written through graphics.gd (see gdunsafe.Pointer.Read).

type gdptr uint32

type EnginePointer = uint32

func UnsafeGet[T any](frame gdunsafe.Pointer, index int) (value T) {
	// frame is a list of the engine's pointers, one per argument.
	var addr uint32
	at := gdunsafe.Pointer(frame + gdunsafe.Pointer(index)*gdunsafe.Pointer(unsafe.Sizeof(addr)))
	at.Read(unsafe.Slice((*byte)(unsafe.Pointer(&addr)), unsafe.Sizeof(addr)))
	r := gdunsafe.Pointer(addr)
	r.Read(unsafe.Slice((*byte)(unsafe.Pointer(&value)), unsafe.Sizeof(value)))
	return value
}

func UnsafeSet[T any](addr gdunsafe.Pointer, value T) {
	w := gdunsafe.MutablePointer(addr)
	w.Write(unsafe.Slice((*byte)(unsafe.Pointer(&value)), unsafe.Sizeof(value)))
}
