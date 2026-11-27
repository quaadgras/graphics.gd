//go:build wasip1

package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdextension"
)

// The wasip1 build is the hot-reloading guest (see graphics.gd/startup
// with -tags reloads): it runs inside a wazero runtime embedded in the
// native host, and every gdextension.Pointer it is handed addresses the
// HOST's memory, not the guest's linear memory. Pointers are 64-bit on
// GOARCH=wasm so they survive the trip, but they must never be
// dereferenced directly — a virtual method's argument frame is an array
// of native pointers into engine memory, and reading it as a guest
// address traps with "out of bounds memory access". All accesses go
// through the host instead (see gdunsafe.Pointer.Read).

type gdptr uint64

type EnginePointer = uint64
type PackedPointers = [2]uint64

func UnsafeGet[T any](frame gdextension.Pointer, index int) (value T) {
	// frame is a list of native pointers, one per argument.
	var addr uint64
	gdunsafe.Pointer(frame+gdextension.Pointer(index)*gdextension.Pointer(unsafe.Sizeof(addr))).Read(unsafe.Pointer(&addr), unsafe.Sizeof(addr))
	gdunsafe.Pointer(addr).Read(unsafe.Pointer(&value), unsafe.Sizeof(value))
	return value
}

func UnsafeSet[T any](addr gdextension.Pointer, value T) {
	gdunsafe.MutablePointer(addr).Write(unsafe.Pointer(&value), unsafe.Sizeof(value))
}
