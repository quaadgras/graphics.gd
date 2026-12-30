//go:build (!go1.26 || (!amd64 && !arm64 && !386)) && !wasm

package threadcheck

func Init() {}

// ToldApart is set if a goroutine of the program's own can be told from one that
// the engine called, on a thread of its own.
// They can't be here: see [Engine].
const ToldApart = false

// Main falls back to the cgo-based thread check on platforms
// without assembly support or unsupported Go versions.
func Main() bool { return IsMain() }

// FrameTemporaries reports whether the caller's wrappers may be tracked as
// main-thread frame-temporaries, see the amd64/arm64 implementation.
func FrameTemporaries() bool {
	return Main()
}

// Mark is a no-op on platforms without fast thread identification.
func Mark() {}

// EnterCall is a no-op on platforms without fast thread identification.
func EnterCall() {}

// LeaveCall is a no-op on platforms without fast thread identification.
func LeaveCall() {}

// Engine reports true so that off-main-thread calls are dispatched directly
// (the pre-dispatch-ring behaviour) on platforms where engine-owned threads
// cannot be told apart from user threads.
func Engine() bool { return true }
