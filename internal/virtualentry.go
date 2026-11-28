//go:build go1.26 && (amd64 || arm64) && cgo && !O0

package gd

import "unsafe"

// What the engine's virtual calls are made through is gdunsafe's to set,
// for this package alone.

// stockVirtualEntry returns the address of the C function that delivers a
// virtual call the stock way.
//
//go:linkname stockVirtualEntry graphics%2egd.stockVirtualEntry
func stockVirtualEntry() unsafe.Pointer

// setVirtualEntry has the engine's virtual calls made through the C
// function at entry, nil for the stock way.
//
//go:linkname setVirtualEntry graphics%2egd.setVirtualEntry
func setVirtualEntry(entry unsafe.Pointer)

// virtualEntry returns what setVirtualEntry was last given.
//
//go:linkname virtualEntry graphics%2egd.virtualEntry
func virtualEntry() unsafe.Pointer
