//go:build !go1.26 || (!amd64 && !arm64) || cpp

package threadcheck

import "runtime"

// MainCaller returns 0 if the caller is not running on the main thread, or else
// the PC of the caller's caller. The caller must not be inlined.
func MainCaller() uintptr {
	if !Main() {
		return 0
	}
	var pcs [1]uintptr
	runtime.Callers(4, pcs[:]) // after Callers, MainCaller, its caller and that one
	return pcs[0]
}
