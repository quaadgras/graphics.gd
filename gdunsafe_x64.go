//go:build !js && !cpp

package gdunsafe

// word is what the engine keeps a pointer or a handle in, and packed is what
// it keeps a packed array in: wherever Go and the engine share an address
// space they are Go's own.
type (
	word   = uintptr
	packed = [2]uintptr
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
	// 1 where a pointer is 8 bytes, 0 where it is 4 (a 32-bit machine's).
	wide          = 1 << (^uintptr(0) >> 63) >> 1
	bytesCallable = bytes8x2 // a [Callable]
)

// advance returns the address offset bytes further on.
func advance[P ~address](ptr P, offset uintptr) P { return ptr + P(offset) }

// addressOf returns the address as an integer.
func addressOf[P ~address](ptr P) uintptr { return uintptr(ptr) }
