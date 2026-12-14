//go:build !(windows && 386)

package gd

// align64 and pad64 are nothing where Go lays a structure with a 64-bit
// value in it out as C does (see hostlayout_win32.go).
type (
	align64 = [0]uint64
	pad64   = [0]byte
)
