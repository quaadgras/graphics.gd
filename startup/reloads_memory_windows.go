//go:build reloads

package startup

import (
	"syscall"
	"unsafe"
)

var (
	reloadsKernel32     = syscall.NewLazyDLL("kernel32.dll")
	reloadsVirtualAlloc = reloadsKernel32.NewProc("VirtualAlloc")
	reloadsVirtualFree  = reloadsKernel32.NewProc("VirtualFree")
)

const (
	reloadsMemCommit     = 0x1000
	reloadsMemReserve    = 0x2000
	reloadsMemRelease    = 0x8000
	reloadsPageReadWrite = 0x04
)

// reloadsReserve returns memory that can only be used once it is committed.
func reloadsReserve(size uint64) ([]byte, error) {
	addr, _, err := reloadsVirtualAlloc.Call(0, uintptr(size), reloadsMemReserve, reloadsPageReadWrite)
	if addr == 0 {
		return nil, err
	}
	return unsafe.Slice(*(**byte)(unsafe.Pointer(&addr)), int(size)), nil
}

func reloadsCommit(memory []byte) error {
	addr, _, err := reloadsVirtualAlloc.Call(uintptr(unsafe.Pointer(unsafe.SliceData(memory))), uintptr(len(memory)), reloadsMemCommit, reloadsPageReadWrite)
	if addr == 0 {
		return err
	}
	return nil
}

func reloadsRelease(memory []byte) {
	reloadsVirtualFree.Call(uintptr(unsafe.Pointer(unsafe.SliceData(memory))), 0, reloadsMemRelease)
}
