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

func TestAtanhBeyondOne(t *testing.T) {
	// Godot math_funcs.h: atanh returns -INF for p_x <= -1 and +INF for
	// p_x >= 1, not NaN for |p_x| > 1.
	for _, x := range []float64{-2, -1, 1, 1.5, 450} {
		got := float64(Angle.Atanh(x))
		if !math.IsInf(got, 0) {
			t.Errorf("Atanh(%v) = %v, want +/-Inf", x, got)
		}
		if x < 0 && !math.IsInf(got, -1) {
			t.Errorf("Atanh(%v) = %v, want -Inf", x, got)
		}
		if x > 0 && !math.IsInf(got, 1) {
			t.Errorf("Atanh(%v) = %v, want +Inf", x, got)
		}
	}
}

func TestDifferenceOpposite(t *testing.T) {
	// Godot test_math_funcs.cpp: angle_difference(0, PI) == -PI and
	// angle_difference(0, -PI) == PI; the float32 2*diff rounds below Tau.
	if got := float64(Angle.Difference(0, Angle.Pi)); got != -float64(Angle.Pi) {
		t.Errorf("Difference(0, Pi) = %v, want %v", got, -float64(Angle.Pi))
	}
	if got := float64(Angle.Difference(0, -Angle.Pi)); got != float64(Angle.Pi) {
		t.Errorf("Difference(0, -Pi) = %v, want %v", got, float64(Angle.Pi))
	}
	if got := float64(Angle.Lerp(Angle.Radians(0.25*float64(Angle.Tau)), Angle.Radians(0.75*float64(Angle.Tau)), 0.5)); math.Abs(got) > 1e-5 {
		t.Errorf("Lerp(0.25*Tau, 0.75*Tau, 0.5) = %v, want about 0", got)
	}
}
