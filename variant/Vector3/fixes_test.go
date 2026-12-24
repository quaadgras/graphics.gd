package Vector3_test

import (
	"testing"

	"graphics.gd/variant/Vector3"
	"math"

	"graphics.gd/variant/Float"
	"graphics.gd/variant/Vector2"
)

func TestMinMaxAxisFix(t *testing.T) {
	if got := Vector3.MinAxis(Vector3.New(1, 3, 2)); got != Vector3.X {
		t.Errorf("(1,3,2) MinAxis: got %v want X", got)
	}
	if got := Vector3.MinAxis(Vector3.New(2, 1, 3)); got != Vector3.Y {
		t.Errorf("(2,1,3) MinAxis: got %v want Y", got)
	}
	if got := Vector3.MinAxis(Vector3.New(2, 3, 1)); got != Vector3.Z {
		t.Errorf("(2,3,1) MinAxis: got %v want Z", got)
	}
	if got := Vector3.MinAxis(Vector3.New(2, 2, 2)); got != Vector3.Z {
		t.Errorf("(2,2,2) MinAxis: got %v want Z (Godot tie)", got)
	}
	if got := Vector3.MaxAxis(Vector3.New(2, 2, 2)); got != Vector3.X {
		t.Errorf("(2,2,2) MaxAxis: got %v want X", got)
	}
	if got := Vector3.MaxAxis(Vector3.New(1, 3, 2)); got != Vector3.Y {
		t.Errorf("(1,3,2) MaxAxis: got %v want Y", got)
	}
	if got := Vector3.MinAxis(Vector3.New(3, 1, 2)); got != Vector3.Y {
		t.Errorf("(3,1,2) MinAxis: got %v want Y", got)
	}
}
func TestLessFix(t *testing.T) {
	if !Vector3.Less(Vector3.New(1, 99, 99), Vector3.New(2, 0, 0)) {
		t.Error("(1,99,99) < (2,0,0) should be true (X decides)")
	}
	if Vector3.Less(Vector3.New(2, 0, 0), Vector3.New(1, 99, 99)) {
		t.Error("(2,0,0) < (1,99,99) should be false")
	}
	if !Vector3.Less(Vector3.New(1, 2, 99), Vector3.New(1, 3, 0)) {
		t.Error("(1,2,99) < (1,3,0) should be true (Y decides)")
	}
	if !Vector3.Less(Vector3.New(1, 2, 3), Vector3.New(1, 2, 4)) {
		t.Error("(1,2,3) < (1,2,4) should be true")
	}
}
func TestIsNormalizedFix(t *testing.T) {
	if !Vector3.IsNormalized(Vector3.New(math.Sqrt(1.0005), 0, 0)) {
		t.Error("length_squared 1.0005 should be normalized")
	}
}

func TestOctahedronRoundTripFix(t *testing.T) {
	for _, d := range []Vector3.XYZ{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1},
		{1, 1, 1}, {1, 1, -1}, {1, -1, 1}, {1, -1, -1}, {-1, 1, 1}, {-1, 1, -1}, {-1, -1, 1}, {-1, -1, -1}, {1, 2, -3}} {
		n := Vector3.Normalized(d)
		got := Vector3.OctahedronDecode(Vector3.OctahedronEncode(n))
		if !Vector3.IsApproximatelyEqual(got, n) {
			t.Errorf("round trip %v: got %v", n, got)
		}
	}
	var _ Vector2.XY
	var _ Float.X
}
