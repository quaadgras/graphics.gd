package Plane_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Vector3"
)

func TestIntersect3Fix(t *testing.T) {
	// x=1, y=2, z=3 with non-unit normals.
	a := Plane.NormalD{Normal: Vector3.New(2, 0, 0), D: 2}
	b := Plane.NormalD{Normal: Vector3.New(0, 3, 0), D: 6}
	c := Plane.NormalD{Normal: Vector3.New(0, 0, 4), D: 12}
	got, ok := Plane.Intersect3(a, b, c)
	if !ok || !Vector3.IsApproximatelyEqual(got, Vector3.New(1, 2, 3)) {
		t.Errorf("Intersect3: got %v ok=%v, want (1,2,3)", got, ok)
	}
	_ = math.Pi
}
