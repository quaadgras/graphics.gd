package Array_test

import (
	"testing"

	"graphics.gd/variant/Array"
)

func TestIndexNegative(t *testing.T) {
	// Contains.Index documents negative indexes counting from the end.
	a := Array.New(1, 2, 3)
	if got := a.Index(-1); got != 3 {
		t.Errorf("Index(-1) = %d, want 3", got)
	}
	if got := a.Index(-3); got != 1 {
		t.Errorf("Index(-3) = %d, want 1", got)
	}
	if got := Array.Last(a); got != 3 {
		t.Errorf("Last = %d, want 3", got)
	}
}

func TestInsertIntoEmpty(t *testing.T) {
	// Godot test_array.cpp: resize(0) then insert(0, 8) succeeds.
	a := Array.New[int]()
	a.Insert(0, 8)
	if a.Len() != 1 || a.Index(0) != 8 {
		t.Errorf("after Insert into empty: len=%d, want [8]", a.Len())
	}
}

func TestRemoveFromEmpty(t *testing.T) {
	// Godot test_array.cpp: remove_at on an empty array leaves it empty.
	a := Array.New[int]()
	Array.Remove(a, 0)
	if a.Len() != 0 {
		t.Errorf("Remove from empty changed len to %d", a.Len())
	}
}
