package Vector3i_test

import (
	"testing"

	"graphics.gd/variant/Vector3i"
)

func TestMinMaxAxisFix(t *testing.T) {
	if got := Vector3i.MinAxis(Vector3i.New(1, 3, 2)); got != Vector3i.X {
		t.Errorf("(1,3,2) MinAxis: got %v want X", got)
	}
	if got := Vector3i.MinAxis(Vector3i.New(2, 2, 2)); got != Vector3i.Z {
		t.Errorf("(2,2,2) MinAxis: got %v want Z", got)
	}
	if got := Vector3i.MaxAxis(Vector3i.New(1, 3, 2)); got != Vector3i.Y {
		t.Errorf("(1,3,2) MaxAxis: got %v want Y", got)
	}
	if got := Vector3i.MinAxis(Vector3i.New(3, 1, 2)); got != Vector3i.Y {
		t.Errorf("(3,1,2) MinAxis: got %v want Y", got)
	}
}
