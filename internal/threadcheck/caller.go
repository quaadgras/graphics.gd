//go:build go1.26 && (amd64 || arm64) && !cpp

package threadcheck

// MainCaller is [Main] and callerpc.Callerpc in one, for a call into the engine
// to be recorded with where it was made: 0 if the caller is not running on the
// main thread, or else the PC of the caller's caller. Neither can be inlined, so
// asking for them together is half of the work. The caller has to have a frame
// of its own: it must not be inlined.
func MainCaller() uintptr
