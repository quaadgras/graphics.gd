package Color_test

import (
	"math"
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

func TestToLinearBoundary(t *testing.T) {
	// Godot: r < 0.04045 ? r/12.92 : pow((r+0.055)/1.055, 2.4).
	// At exactly 0.04045 the power branch applies.
	got := Color.ToLinear(Color.RGBA{R: 0.04045, G: 0, B: 0, A: 1})
	want := math.Pow((0.04045+0.055)/1.055, 2.4)
	if math.Abs(float64(got.R)-want) > 1e-6 {
		t.Errorf("ToLinear(0.04045) = %v, want %v", got.R, want)
	}
}
