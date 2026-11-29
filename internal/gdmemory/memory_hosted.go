//go:build wasip1 || js

package gdmemory

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// Where the engine's memory is not this program's (the web, and the guest
// of the reloads host), it is read and written through graphics.gd.

func Get[T gdunsafe.Addressable](frame gdunsafe.Pointer) (value T) {
	if frame == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.Pointer(frame).Read(unsafe.Pointer(&value), unsafe.Sizeof(value))
	return value
}

func Set[T gdunsafe.Addressable](frame gdunsafe.Pointer, value T) {
	if frame == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.MutablePointer(frame).Write(unsafe.Pointer(&value), unsafe.Sizeof(value))
}

func IntoSlice[T gdunsafe.Packable](ptr gdunsafe.Pointer, len int) []T {
	if len == 0 {
		return []T{}
	}
	if ptr == 0 {
		panic("nil pointer dereference")
	}
	var slice = make([]T, len)
	gdunsafe.Pointer(ptr).Read(unsafe.Pointer(&slice[0]), uintptr(len)*unsafe.Sizeof(slice[0]))
	return slice
}

func LoadSlice[T gdunsafe.Packable](ptr gdunsafe.Pointer, slice []T) {
	if len(slice) == 0 {
		return
	}
	if ptr == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.MutablePointer(ptr).Write(unsafe.Pointer(&slice[0]), uintptr(len(slice))*unsafe.Sizeof(slice[0]))
}

func (ptr *Pointer[T]) UnsafePointer() (unsafe.Pointer, bool) {
	return nil, false
}
