package Angle_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Angle"
)

func TestAcoshBelowOne(t *testing.T) {
	// Godot math_funcs.h: acosh returns 0 for p_x < 1 (clamped, never NaN).
	for _, x := range []float64{-2, -0.1, 0.1, 0.5} {
		if got := float64(Angle.Acosh(x)); got != 0 {
			t.Errorf("Acosh(%v) = %v, want 0", x, got)
		}
	}
	if got := float64(Angle.Acosh(2.0)); math.Abs(got-1.3169578969) > 1e-5 {
		t.Errorf("Acosh(2) = %v, want about 1.3169578969", got)
	}
}
