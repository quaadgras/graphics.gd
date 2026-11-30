//go:build js

package gdunsafe

// word is what the engine keeps a pointer or a handle in, and packed is what
// it keeps a packed array in. The engine on the web is 32-bit whatever Go
// is, and values are packed for it as it lays them out.
type (
	word   = uint32
	packed = [1]uint64
)
