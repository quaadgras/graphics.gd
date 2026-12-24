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

func TestSmoothstepEqualEdges(t *testing.T) {
	// Godot math_funcs.h: when from/to are approximately equal, return a
	// 0/1 step at the shared edge, not the edge value itself.
	if got := Float.Smoothstep(0.5, 0.5, 0.4); got != 0 {
		t.Errorf("Smoothstep(0.5, 0.5, 0.4) = %v, want 0", got)
	}
	if got := Float.Smoothstep(0.5, 0.5, 0.5); got != 0 {
		t.Errorf("Smoothstep(0.5, 0.5, 0.5) = %v, want 0", got)
	}
	if got := Float.Smoothstep(0.5, 0.5, 0.6); got != 1 {
		t.Errorf("Smoothstep(0.5, 0.5, 0.6) = %v, want 1", got)
	}
	if got := Float.Smoothstep(0.5, 0.5, 0.4); got != 0 {
		t.Errorf("reversed Smoothstep(0.5, 0.5, 0.4) = %v, want 0", got)
	}
}
