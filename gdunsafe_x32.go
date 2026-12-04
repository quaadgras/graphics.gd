//go:build js

package gdunsafe

// word is what the engine keeps a pointer or a handle in, and packed is what
// it keeps a packed array in. The engine on the web is 32-bit whatever Go
// is, and values are packed for it as it lays them out.
type (
	word   = uint32
	packed = [1]uint64
)

// address is an address in the engine's memory, token is what the engine
// keeps an id of the program's in, and the others are the values that it
// keeps in more than a word.
type (
	address       = word
	token         = word
	callableWords = [2]uint64
	signalWords   = [2]uint64
)

const (
	wide          = 0        // 1 where a pointer is 8 bytes, 0 where it is 4
	bytesCallable = bytes8x2 // a [Callable]
)

// advance returns the address offset bytes further on.
func advance[P ~address](ptr P, offset uintptr) P { return ptr + P(offset) }

// addressOf returns the address as an integer.
func addressOf[P ~address](ptr P) uintptr { return uintptr(ptr) }
