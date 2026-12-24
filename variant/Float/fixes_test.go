package Float_test

import (
	"testing"

	"graphics.gd/variant/Float"
)

func TestCubicInterpolateInTimeFix(t *testing.T) {
	// From Godot's Barry-Goldman formula in math_funcs.h: 0.5625.
	got := Float.CubicInterpolateInTime(Float.X(0), Float.X(1), Float.X(0), Float.X(0), Float.X(0.5), Float.X(1), Float.X(-1), Float.X(2))
	if Float.Abs(got-0.5625) > 1e-6 {
		t.Errorf("CubicInterpolateInTime: got %v, want 0.5625", got)
	}
}
