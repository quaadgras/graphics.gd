//go:build wasip1

package gdmemory

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdextension"
)

// The wasip1 build is the guest of the reloads host: the engine's memory is
// the host's, and is read and written through it.

func Get[T gdextension.AnyVariant | gdextension.CallError](frame gdextension.Pointer) (value T) {
	if frame == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.Pointer(frame).Read(unsafe.Pointer(&value), unsafe.Sizeof(value))
	return value
}

func Set[T gdextension.AnyVariant | gdextension.CallError](frame gdextension.Pointer, value T) {
	if frame == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.MutablePointer(frame).Write(unsafe.Pointer(&value), unsafe.Sizeof(value))
}

func IntoSlice[T gdextension.Packable](ptr gdextension.Pointer, len int) []T {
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

func LoadSlice[T gdextension.Packable](ptr gdextension.Pointer, slice []T) {
	if len(slice) == 0 {
		return
	}
	if ptr == 0 {
		panic("nil pointer dereference")
	}
	gdunsafe.MutablePointer(ptr).Write(unsafe.Pointer(&slice[0]), uintptr(len(slice))*unsafe.Sizeof(slice[0]))
}

func IndexVariants(addr gdextension.Accepts[gdextension.Variant], len, idx int) gdextension.Variant {
	if addr == [1]gdextension.Accepts[gdextension.Variant]{}[0] {
		panic("nil pointer dereference")
	}
	ptr := Get[gdextension.Object](gdextension.Pointer(addr) + gdextension.Pointer(idx)*gdextension.Pointer(unsafe.Sizeof(gdextension.Pointer(0))))
	if ptr == 0 {
		return gdextension.Variant{}
	}
	return Get[gdextension.Variant](gdextension.Pointer(ptr))
}

func (ptr *Pointer[T]) UnsafePointer() (unsafe.Pointer, bool) {
	return nil, false
}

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
