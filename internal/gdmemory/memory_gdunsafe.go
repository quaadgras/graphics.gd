package gdmemory

import (
	"unsafe"

	gdunsafe "graphics.gd"
)

// null is no address.
var null gdunsafe.Pointer

func copyIntoEngine(bytes int, args unsafe.Pointer, into gdunsafe.Pointer) gdunsafe.Pointer {
	if into == null {
		panic("nil pointer dereference")
	}
	w := gdunsafe.MutablePointer(into)
	w.Write(unsafe.Slice((*byte)(args), bytes))
	return into
}

// CopyBufferToEngine returns a copy of buf in the engine's memory, which
// [CopyBufferToGo] frees.
func CopyBufferToEngine(buf []byte) gdunsafe.Pointer {
	ptr := gdunsafe.Allocation(uintptr(len(buf)))
	w := ptr
	w.Write(buf)
	return gdunsafe.Pointer(ptr)
}

// CopyBufferToGo fills buf from the engine's memory at ptr, and frees it.
func CopyBufferToGo(ptr gdunsafe.Pointer, buf []byte) {
	if ptr == null {
		panic("nil pointer dereference")
	}
	r := ptr
	r.Read(buf)
	gdunsafe.MutablePointer(ptr).Free()
}
