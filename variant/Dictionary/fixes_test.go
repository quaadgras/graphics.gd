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
