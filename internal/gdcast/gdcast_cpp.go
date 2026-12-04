//go:build cpp

// Package gdcast views a value as another type of the same layout, such as
// one of graphics.gd's handles as the word it holds.
package gdcast

import (
	"reflect"
	"unsafe"
)

// To returns v as a To, which has to have the layout of From: nothing
// checks that it does. A handle is a pointer in this build, and the word that
// it is viewed as is made of it, or it of the word.
func To[To, From any](v From) To {
	if unsafe.Sizeof(v) == unsafe.Sizeof(uintptr(0)) {
		from, to := reflect.TypeFor[From](), reflect.TypeFor[To]()
		if a, b := hasPointer(from), hasPointer(to); a && !b {
			word := uintptr(*(*unsafe.Pointer)(unsafe.Pointer(&v)))
			return *(*To)(unsafe.Pointer(&word))
		} else if b && !a {
			ptr := unsafe.Pointer(*(*uintptr)(unsafe.Pointer(&v)))
			return *(*To)(unsafe.Pointer(&ptr))
		}
	}
	return *(*To)(unsafe.Pointer(&v))
}

// hasPointer reports whether a type of one word is a pointer.
func hasPointer(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.UnsafePointer, reflect.Func, reflect.Map, reflect.Chan:
		return true
	case reflect.Struct:
		for i := range t.NumField() {
			if f := t.Field(i).Type; f.Size() > 0 && hasPointer(f) {
				return true
			}
		}
	case reflect.Array:
		return t.Len() > 0 && hasPointer(t.Elem())
	}
	return false
}

// Ptr returns a pointer to v as a pointer to a To, which has to have the
// layout of From.
func Ptr[To, From any](v *From) *To { return (*To)(unsafe.Pointer(v)) }

// Slice returns s as a slice of To, each of which has to have the layout of
// a From.
func Slice[To, From any](s []From) []To {
	return unsafe.Slice((*To)(unsafe.Pointer(unsafe.SliceData(s))), len(s))
}
