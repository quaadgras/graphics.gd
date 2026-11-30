//go:build cpp

package classdb

import "unsafe"

// virtualWord returns the word the engine holds for a virtual function and
// hands back on every call of it: its address, as it is kept.
func virtualWord(pv *pinnedVirtualFunc) uintptr { return uintptr(unsafe.Pointer(pv)) }

// virtualOf returns the virtual function that the engine's word is for.
func virtualOf(callData uintptr) *pinnedVirtualFunc {
	return (*pinnedVirtualFunc)(unsafe.Pointer(callData)) // in pinnedVirtuals
}
