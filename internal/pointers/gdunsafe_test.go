package pointers_test

import (
	"testing"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
)

// Pointers that hold gdunsafe's handles, which are structs rather than
// arrays of words: one of a word, and one of two.

var freedArrays, freedCallables []uint64

type wrappedArray pointers.Type[wrappedArray, gdunsafe.Array]

func (ptr wrappedArray) Free() {
	if raw, ok := pointers.End(ptr); ok {
		freedArrays = append(freedArrays, uint64(gdcast.To[[1]uintptr](raw)[0]))
	}
}

type wrappedCallable pointers.Type[wrappedCallable, gdunsafe.Callable]

func (ptr wrappedCallable) Free() {
	if raw, ok := pointers.End(ptr); ok {
		words := gdcast.To[[2]uint64](raw)
		freedCallables = append(freedCallables, words[0], words[1])
	}
}

func TestStructHandles(t *testing.T) {
	array := gdcast.To[gdunsafe.Array]([1]uintptr{42})
	callable := gdcast.To[gdunsafe.Callable]([2]uint64{7, 9})
	a := pointers.New[wrappedArray](array)
	c := pointers.New[wrappedCallable](callable)
	if pointers.Get(a) != array || pointers.Get(c) != callable {
		t.Fatal("a handle does not come back as it went in")
	}
	// Two cycles without a use: the cycle frees both, calling each type's
	// Free with the value it holds.
	for range 3 {
		pointers.Cycle()
	}
	if len(freedArrays) != 1 || freedArrays[0] != 42 {
		t.Fatalf("freed arrays: %v", freedArrays)
	}
	if len(freedCallables) != 2 || freedCallables[0] != 7 || freedCallables[1] != 9 {
		t.Fatalf("freed callables: %v", freedCallables)
	}
	// End on one that is still live returns what it holds.
	b := pointers.New[wrappedArray](gdcast.To[gdunsafe.Array]([1]uintptr{5}))
	if raw, ok := pointers.End(b); !ok || raw != gdcast.To[gdunsafe.Array]([1]uintptr{5}) {
		t.Fatal("End did not return the handle")
	}
}
