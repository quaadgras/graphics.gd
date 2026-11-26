// Package gdcast views one of the engine's words as another type of the
// same layout. It is how the code that still keeps its handles in the
// integer types of graphics.gd/internal/gdextension passes them to
// graphics.gd/gdunsafe and takes them back: a gdextension.Object and a
// gdunsafe.Object are the same word.
package gdcast

import "unsafe"

// To returns v as a To, which has to have the layout of From: nothing
// checks that it does.
func To[To, From any](v From) To { return *(*To)(unsafe.Pointer(&v)) }

// Ptr returns a pointer to v as a pointer to a To, which has to have the
// layout of From.
func Ptr[To, From any](v *From) *To { return (*To)(unsafe.Pointer(v)) }

// Slice returns s as a slice of To, each of which has to have the layout of
// a From.
func Slice[To, From any](s []From) []To {
	return unsafe.Slice((*To)(unsafe.Pointer(unsafe.SliceData(s))), len(s))
}
