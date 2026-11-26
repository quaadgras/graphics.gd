//go:build gd && wasm.gc

package classdb

import "graphics.gd/internal/gdextension"

// virtualWord returns the word the engine holds for a virtual function and
// hands back on every call of it. With compiler.gd's WebAssembly GC port a
// pointer cannot be made of an integer, so the word is where the function
// (the last one made) is in pinnedVirtuals, counted from 1, and doubled: the
// engine is given even numbers (see gdunsafe.FunctionID).
func virtualWord(pv *pinnedVirtualFunc) uintptr { return uintptr(len(pinnedVirtuals)) * 2 }

// virtualOf returns the virtual function that the engine's word is for.
func virtualOf(callData gdextension.Pointer) *pinnedVirtualFunc {
	return pinnedVirtuals[callData/2-1]
}
