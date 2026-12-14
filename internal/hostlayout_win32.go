//go:build windows && 386

package gd

import "sync/atomic"

// align64 has a structure aligned as C aligns one with a 64-bit value in it
// on 32-bit Windows, to 8 bytes (Go aligns a uint64 to 4 there, as C does on
// the other 32-bit systems of x86), and pad64 is what C leaves before such a
// value after a pointer.
type (
	align64 = [0]atomic.Uint64
	pad64   = [4]byte
)
