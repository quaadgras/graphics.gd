//go:build cgo

package cgoexports

// #include "gd_legacy.h"
import "C"

import (
	gdunsafe "graphics.gd"
	"graphics.gd/internal/notifyfilter"
)

// Arm the notification-filter bridge: when classdb registers a class that
// implements a Notification handler, the engine-side filter (which drops
// per-frame process-tick notifications before they cross into Go) must be
// switched off, in gdunsafe and in gd.c here for what still registers
// through it. Registration can happen from another package's init before
// this one runs, so check the latch as well.
func init() {
	notifyfilter.Disable = func() {
		C.gd_go_handles_notifications = true
		gdunsafe.SetFrameNotifications(true)
	}
	if notifyfilter.Wanted() {
		notifyfilter.Disable()
	}
}
