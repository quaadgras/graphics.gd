package Color_test

import (
	"testing"

	"graphics.gd/variant/Color"
)

func TestLessFix(t *testing.T) {
	// Godot compares R, then G only if R is equal, then B, then A.
	if !Color.Less(Color.RGBA{R: 1, G: 99, B: 99, A: 99}, Color.RGBA{R: 2, G: 0, B: 0, A: 0}) {
		t.Error("(1,99,99,99) < (2,0,0,0) should be true: smaller R wins")
	}
	if !Color.Less(Color.RGBA{R: 1, G: 1, B: 99, A: 99}, Color.RGBA{R: 1, G: 2, B: 0, A: 0}) {
		t.Error("(1,1,99,99) < (1,2,0,0) should be true: equal R, smaller G wins")
	}
	if !Color.Less(Color.RGBA{R: 1, G: 1, B: 1, A: 99}, Color.RGBA{R: 1, G: 1, B: 2, A: 0}) {
		t.Error("(1,1,1,99) < (1,1,2,0) should be true: equal R,G, smaller B wins")
	}
	if Color.Less(Color.RGBA{R: 1, G: 1, B: 1, A: 1}, Color.RGBA{R: 1, G: 1, B: 1, A: 1}) {
		t.Error("equal colors should not be less")
	}
	if Color.Less(Color.RGBA{R: 2, G: 0, B: 0, A: 0}, Color.RGBA{R: 1, G: 99, B: 99, A: 99}) {
		t.Error("(2,0,0,0) < (1,99,99,99) should be false")
	}
}
