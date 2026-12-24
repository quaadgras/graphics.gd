package Basis_test

import (
	"testing"

	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Vector3"
)

func TestScaleNegativeDeterminant(t *testing.T) {
	// Godot: get_scale() = SIGN(determinant()) * get_scale_abs().
	got := Basis.Scale(Basis.Scales(Vector3.New(-1, 2, 3)))
	want := Vector3.New(-1, -2, -3)
	if got != want {
		t.Errorf("Scale(Scales(-1,2,3)) = %v, want %v", got, want)
	}
	// Zero determinant: SIGN(0) == 0 in Godot.
	if got := Basis.Scale(Basis.XYZ{}); got != Vector3.Zero {
		t.Errorf("Scale(zero basis) = %v, want zero", got)
	}
}
