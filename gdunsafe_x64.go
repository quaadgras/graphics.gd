//go:build !js

package gdunsafe

// word is what the engine keeps a pointer or a handle in, and packed is what
// it keeps a packed array in: wherever Go and the engine share an address
// space they are Go's own.
type (
	word   = uintptr
	packed = [2]uintptr
)
