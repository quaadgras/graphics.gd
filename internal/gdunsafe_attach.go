//go:build cgo && !wasm

package gd

// extern void *gd_legacy_get_proc_address(void);
// extern void *gd_legacy_library(void);
import "C"

import (
	"sync"

	"graphics.gd/gdunsafe"
)

var attachUnsafe sync.Once

// AttachUnsafe connects the gdunsafe package to the engine this package
// initialised, so that the two can be used side by side while the one
// takes over from the other: the calls made through noescape already go to
// gdunsafe. It is called as the engine reaches its core level.
func AttachUnsafe() {
	attachUnsafe.Do(func() {
		gdunsafe.Attach(C.gd_legacy_get_proc_address(), C.gd_legacy_library())
	})
}
