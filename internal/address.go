//go:build !generate && !cpp

package gd

import gdunsafe "graphics.gd"

// PointerOf returns an address in the engine's memory that a program has as an
// integer, and AddressOf the integer.
func PointerOf(address uintptr) gdunsafe.Pointer { return gdunsafe.Pointer(address) }
func AddressOf(ptr gdunsafe.Pointer) uintptr     { return uintptr(ptr) }
