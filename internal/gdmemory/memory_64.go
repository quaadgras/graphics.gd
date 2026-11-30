//go:build !wasm

package gdmemory

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

func Get[T gdunsafe.Addressable](frame gdunsafe.Pointer) T {
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	return *(*T)(ptr)
}

func Set[T gdunsafe.Addressable](frame gdunsafe.Pointer, value T) {
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	*(*T)(ptr) = value
}

func IntoSlice[T gdunsafe.Packable](ptr gdunsafe.Pointer, len int) []T {
	var slice = make([]T, len)
	copy(slice, unsafe.Slice(*(**T)(unsafe.Pointer(&ptr)), len))
	return slice
}

func LoadSlice[T gdunsafe.Packable](ptr gdunsafe.Pointer, slice []T) {
	if len(slice) == 0 {
		return
	}
	copy(unsafe.Slice(*(**T)(unsafe.Pointer(&ptr)), len(slice)), slice)
}

// UnsafePointer returns the underlying [unsafe.Pointer] for
// the Pointer[T] and true if the result is valid.
func (ptr *Pointer[T]) UnsafePointer() (unsafe.Pointer, bool) {
	return ptrconv(ptr.raw), true
}

//go:nosplit
func ptrconv(ptr gdunsafe.Pointer) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&ptr))
}
