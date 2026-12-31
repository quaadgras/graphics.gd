//go:build !cpp

// Package gdcast views a value as another type of the same layout, such as
// one of graphics.gd's handles as the word it holds.
package gdcast

import "unsafe"

// To returns v as a To, which has to have the layout of From: nothing
// checks that it does. On the web a handle is 32 bits and a uintptr 64: the
// upper half of a To that is the larger of the two is zero.
func To[To, From any](v From) (to To) {
	if unsafe.Sizeof(to) > unsafe.Sizeof(v) {
		*(*From)(unsafe.Pointer(&to)) = v
		return to
	}
	return *(*To)(unsafe.Pointer(&v))
}

// Ptr returns a pointer to v as a pointer to a To, which has to have the
// layout of From.
func Ptr[To, From any](v *From) *To { return (*To)(unsafe.Pointer(v)) }

// Slice returns s as a slice of To, each of which has to have the layout of
// a From.
func Slice[To, From any](s []From) []To {
	return unsafe.Slice((*To)(unsafe.Pointer(unsafe.SliceData(s))), len(s))
}
