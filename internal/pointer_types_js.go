package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdextension"
)

// On the web the engine is a WebAssembly module of its own, whose memory is
// not this program's: a gdextension.Pointer is an address in it, which is
// read and written through graphics.gd (see gdunsafe.Pointer.Read).

type gdptr uint32

type EnginePointer = uint32
type PackedPointers = [1]uint64

func UnsafeGet[T any](frame gdextension.Pointer, index int) (value T) {
	// frame is a list of the engine's pointers, one per argument.
	var addr uint32
	gdunsafe.Pointer(frame+gdextension.Pointer(index)*gdextension.Pointer(unsafe.Sizeof(addr))).Read(unsafe.Pointer(&addr), unsafe.Sizeof(addr))
	gdunsafe.Pointer(addr).Read(unsafe.Pointer(&value), unsafe.Sizeof(value))
	return value
}

func UnsafeSet[T any](addr gdextension.Pointer, value T) {
	gdunsafe.MutablePointer(addr).Write(unsafe.Pointer(&value), unsafe.Sizeof(value))
}
