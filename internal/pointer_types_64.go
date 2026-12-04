//go:build (amd64 || arm64) && !cpp

package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

type gdptr uint64

type EnginePointer = uint64

func UnsafeGet[T any](frame gdunsafe.Pointer, index int) T {
	ptrs := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	return *unsafe.Slice((**T)(ptrs), index+1)[index]
}

func UnsafeSet[T any](frame gdunsafe.Pointer, value T) {
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&frame))
	*(*T)(ptr) = value
}
