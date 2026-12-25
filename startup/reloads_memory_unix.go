//go:build reloads && unix

package startup

import "syscall"

// reloadsReserve returns memory that is only there once it is written to.
func reloadsReserve(size uint64) ([]byte, error) {
	return syscall.Mmap(-1, 0, int(size), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE|reloadsNoReserve)
}

func reloadsCommit([]byte) error { return nil }

func reloadsRelease(memory []byte) { syscall.Munmap(memory) }
