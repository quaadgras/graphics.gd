//go:build wasip1

package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// The wasip1 build is the hot-reloading guest (see graphics.gd/startup
// with -tags reloads): it runs inside a wazero runtime embedded in the
// native host, and every gdunsafe.Pointer it is handed addresses the
// HOST's memory, not the guest's linear memory. Pointers are 64-bit on
// GOARCH=wasm so they survive the trip, but they must never be
// dereferenced directly — a virtual method's argument frame is an array
// of native pointers into engine memory, and reading it as a guest
// address traps with "out of bounds memory access". All accesses go
// through the host instead (see gdunsafe.Pointer.Read).

type gdptr uint64

type EnginePointer = uint64

func UnsafeGet[T any](frame gdunsafe.Pointer, index int) (value T) {
	// frame is a list of native pointers, one per argument.
	var addr uint64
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
