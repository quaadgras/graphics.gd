package Transform3D_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector3"
)

func TestLerpFix(t *testing.T) {
	dst := Transform3D.BasisOrigin{Basis: Basis.RotatesAxisAngle(Vector3.New(0, 1, 0), 0.0)}
	// Build 90-degree Y rotation via Basis constructor helper.
	dst.Basis = Basis.RotatesAxisAngle(Vector3.New(0, 1, 0), math.Pi/2)
	got := Transform3D.Lerp(Transform3D.Identity, dst, 1.0/3.0)
	x := got.Basis.X
	want := Vector3.New(math.Cos(math.Pi/6), 0, -math.Sin(math.Pi/6))
	if !Vector3.IsApproximatelyEqual(x, want) {
		t.Errorf("halfway X axis: got %v, want %v", x, want)
	}
}
