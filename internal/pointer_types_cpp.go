//go:build cpp

package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

type gdptr uint64

type EnginePointer = uint64

// UnsafeGet returns the argument at index of a frame, which is an array of
// pointers to anything: it is one of them that is a pointer to a T.
func UnsafeGet[T any](frame gdunsafe.Pointer, index int) T {
	first := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	arg := *(*unsafe.Pointer)(unsafe.Add(first, uintptr(index)*unsafe.Sizeof(first)))
	return *(*T)(arg)
}

func UnsafeSet[T any](frame gdunsafe.Pointer, value T) {
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	*(*T)(ptr) = value
}
