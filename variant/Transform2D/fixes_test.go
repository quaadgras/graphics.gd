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
