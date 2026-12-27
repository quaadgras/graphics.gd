package gd_test

import (
	"runtime"
	"testing"
)

//go:noinline
func secondOf(pair *[2]int) int { return pair[1] }

// A nil pointer is a panic, and can be recovered from, only for as long as the
// engine leaves the signal that it raises to Go.
func TestRecoverNilPointer(t *testing.T) {
	defer func() {
		if _, ok := recover().(runtime.Error); !ok {
			t.Error("reading through a nil pointer did not panic with a runtime.Error")
		}
	}()
	secondOf(nil)
}
