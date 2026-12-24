package Dictionary_test

import (
	"testing"

	"graphics.gd/variant/Dictionary"
)

func TestAssignReplacesContents(t *testing.T) {
	// Godot Dictionary::assign replaces variant_map ("Resizes the dictionary
	// to match dictionary", per the Go doc comment).
	dst := Dictionary.New[string, int]()
	dst.SetIndex("old", 1)
	src := Dictionary.New[string, int]()
	src.SetIndex("new", 2)
	dst.Assign(src)
	if dst.Len() != 1 || dst.Has("old") || !dst.Has("new") {
		t.Errorf("after Assign: len=%d has(old)=%v has(new)=%v, want len 1, old gone, new present",
			dst.Len(), dst.Has("old"), dst.Has("new"))
	}
}

func TestRecursivelyEqualToExtraKeys(t *testing.T) {
	// Equality is symmetric: a dictionary with an extra key is not equal.
	a := Dictionary.New[int, int]()
	a.SetIndex(1, 1)
	b := Dictionary.New[int, int]()
	b.SetIndex(1, 1)
	b.SetIndex(2, 2)
	if b.RecursivelyEqualTo(a) {
		t.Error("b (extra key) RecursivelyEqualTo(a) = true, want false")
	}
	if a.RecursivelyEqualTo(b) {
		t.Error("a RecursivelyEqualTo(b) = true, want false")
	}
}

func TestHashIsContentSensitive(t *testing.T) {
	// Godot's Dictionary::hash changes when entries are added, removed or
	// modified, and is unchanged by duplicate.
	d := Dictionary.New[int, int]()
	d.SetIndex(1, 1)
	h := d.Hash()
	if h == 0 {
		t.Error("Hash of non-empty dictionary is 0")
	}
	d.SetIndex(0, 0)
	if d.Hash() == h {
		t.Error("Hash unchanged after adding an entry")
	}
	d.Erase(0)
	if d.Hash() != h {
		t.Error("Hash changed after restoring the original contents")
	}
	if Dictionary.Duplicate(d).Hash() != h {
		t.Error("Duplicate changed the hash")
	}
}
