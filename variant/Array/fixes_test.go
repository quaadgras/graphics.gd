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
