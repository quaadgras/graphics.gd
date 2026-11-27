//go:build !js

package gdmemory

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdextension"
)

func copyIntoEngine(bytes int, args unsafe.Pointer, into gdextension.Pointer) gdextension.Pointer {
	if into == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.MutablePointer(into).Write(args, uintptr(bytes))
	return into
}

// CopyBufferToEngine returns a copy of buf in the engine's memory, which
// [CopyBufferToGo] frees.
func CopyBufferToEngine(buf []byte) gdextension.Pointer {
	ptr := gdunsafe.Alloc(uintptr(len(buf)), false)
	if len(buf) > 0 {
		ptr.Write(unsafe.Pointer(&buf[0]), uintptr(len(buf)))
	}
	return gdextension.Pointer(ptr)
}

// CopyBufferToGo fills buf from the engine's memory at ptr, and frees it.
func CopyBufferToGo(ptr gdextension.Pointer, buf []byte) {
	if ptr == 0 {
		panic("nil pointer dereference")
	}
	if len(buf) > 0 {
		gdunsafe.Pointer(ptr).Read(unsafe.Pointer(&buf[0]), uintptr(len(buf)))
	}
	gdunsafe.MutablePointer(ptr).Free(false)
}
