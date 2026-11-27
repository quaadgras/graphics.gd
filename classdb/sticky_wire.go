//go:build go1.26 && (amd64 || arm64) && cgo && !O0

package classdb

import (
	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/sticky"
)

// Wire the sticky-P dispatch target to the same logic as
// extension.VirtualCall (callbacks.go). The sticky entry thunk — once
// written and armed (see internal/sticky/DESIGN.md) — calls this after
// establishing the Go execution context. Assigning it here is inert until that
// thunk is registered as the engine's call_virtual_with_data_func; the stock
// cgocallback path continues to call the Called handler directly.
func init() {
	if registrationDisabled {
		// Reloads host: the host registers no classes of its own, so the
		// instance and userdata of a resident virtual call are the wasm
		// guest's tokens, not host pointers to a pinnedVirtualFunc — the
		// dispatch below would fault on the first _process tick. Route
		// through the extension that startup/reloads.go sets, which passes
		// the call on to the guest.
		type virtualCaller interface {
			VirtualCall(instance, function uintptr, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer)
		}
		var guest virtualCaller // the extension, which is set after this runs
		forward := func(instance, userdata, result, args uintptr) {
			if guest == nil {
				guest, _ = gdunsafe.CurrentExtension().(virtualCaller)
			}
			guest.VirtualCall(instance, userdata,
				gdunsafe.PointerTo[gdunsafe.Pointer](args), gdunsafe.MutablePointer(result))
		}
		sticky.Dispatch = forward
		gd.RearmVirtualDispatch(forward)
		return
	}
	dispatch := func(instance, userdata, result, args uintptr) {
		virtualCall(gdextension.ExtensionInstanceID(instance), gdextension.Pointer(userdata), gdextension.Pointer(result), gdextension.Pointer(args))
	}
	sticky.Dispatch = dispatch
	// Re-arm the direct entry with the closure itself: package gd armed its
	// init-order trampoline (dispatchVirtual) before this package initialised;
	// dispatching straight to the closure drops that hop from every resident
	// virtual call.
	gd.RearmVirtualDispatch(dispatch)
}
