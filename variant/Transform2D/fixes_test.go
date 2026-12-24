package Transform2D_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Vector2"
)

func TestDeterminant(t *testing.T) {
	m := Transform2D.OriginXY{X: Vector2.New(1, 2), Y: Vector2.New(3, 4)}
	gdtests.That(t, Transform2D.Determinant(m), Float.X(-2))
}

func TestInverse(t *testing.T) {
	m := Transform2D.OriginXY{X: Vector2.New(0, 1), Y: Vector2.New(-1, 0), Origin: Vector2.New(3, 4)}
	want := Transform2D.OriginXY{X: Vector2.New(0, -1), Y: Vector2.New(1, 0), Origin: Vector2.New(-4, 3)}
	if got := Transform2D.Inverse(m); got != want {
		t.Errorf("Inverse = %v, want %v", got, want)
	}
	if got := Transform2D.InverseBasisTransform(m, Vector2.New(1, 2)); got != Vector2.New(2, -1) {
		t.Errorf("InverseBasisTransform(1,2) = %v, want (2,-1)", got)
	}
}

func TestLookingAt(t *testing.T) {
	// Identity basis, origin (3,4), target (3,9): X should point up.
	t0 := Transform2D.OriginXY{X: Vector2.New(1, 0), Y: Vector2.New(0, 1), Origin: Vector2.New(3, 4)}
	got := Transform2D.LookingAt(Vector2.New(3, 9), t0)
	want := Transform2D.OriginXY{X: Vector2.New(0, 1), Y: Vector2.New(-1, 0), Origin: Vector2.New(3, 4)}
	if !Transform2D.IsApproximatelyEqual(got, want) {
		t.Errorf("LookingAt = %v, want %v", got, want)
	}
	// Non-zero initial rotation: rotate 90 degrees, then look at (3,9).
	t1 := Transform2D.Rotated(t0, Angle.Radians(1.57079632679))
	got = Transform2D.LookingAt(Vector2.New(3, 9), t1)
	if got.Origin != t1.Origin {
		t.Errorf("LookingAt changed origin: %v, want %v", got.Origin, t1.Origin)
	}
	// After looking, the X axis should point from the (rotated) origin
	// toward the target: direction (3-(-4), 9-3) = (7, 6), normalized.
	wantX := Vector2.New(7.0/math.Sqrt(85), 6.0/math.Sqrt(85))
	if !Vector2.IsApproximatelyEqual(got.X, wantX) {
		t.Errorf("LookingAt from rotated transform X = %v, want %v", got.X, wantX)
	}
}

func TestTranslates(t *testing.T) {
	got := Transform2D.Translates(Vector2.New(5, 6))
	want := Transform2D.OriginXY{X: Vector2.New(1, 0), Y: Vector2.New(0, 1), Origin: Vector2.New(5, 6)}
	if got != want {
		t.Errorf("Translates((5,6)) = %v, want %v", got, want)
	}
}
