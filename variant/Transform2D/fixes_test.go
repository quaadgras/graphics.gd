package Transform2D_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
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
