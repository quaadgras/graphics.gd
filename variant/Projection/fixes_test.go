package Projection_test

import (
	"testing"

	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
)

// Expected values computed independently (Python) from Godot 4.8's
// projection.cpp formulas, not from this package's output.

func TestHeadMountedDisplayFix(t *testing.T) {
	got := Projection.HeadMountedDisplay[float64, int](1, 1.777, 0.06, 0.5, 0.04, 1, 0.1, 100)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.32, 0, 0, 0}, {0, 0.56864, 0, 0}, {-0.76, 0, -1.002002, -1}, {0, 0, -0.2002, 0},
	})
	// Right eye: only the Z.X skew sign flips.
	got = Projection.HeadMountedDisplay[float64, int](2, 1.777, 0.06, 0.5, 0.04, 1, 0.1, 100)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.32, 0, 0, 0}, {0, 0.56864, 0, 0}, {0.76, 0, -1.002002, -1}, {0, 0, -0.2002, 0},
	})
}

func TestHeadMountedDisplayPerspectiveFix(t *testing.T) {
	got := Projection.HeadMountedDisplayPerspective(Angle.Degrees(90), 1.777, 0.1, 100, false, 1, 0.06, 1.0)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.562746, 0, 0, 0}, {0, 1, 0, 0}, {0.016882, 0, -1.002002, -1}, {0.016882, 0, -0.2002, 0},
	})
	// Right eye: skew and translation signs flip.
	got = Projection.HeadMountedDisplayPerspective(Angle.Degrees(90), 1.777, 0.1, 100, false, 2, 0.06, 1.0)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.562746, 0, 0, 0}, {0, 1, 0, 0}, {-0.016882, 0, -1.002002, -1}, {-0.016882, 0, -0.2002, 0},
	})
	// Mono (eye 0) must match plain Perspective.
	checkProjectionApprox(t, Projection.HeadMountedDisplayPerspective(Angle.Degrees(90), 1.777, 0.1, 100, false, 0, 0.06, 1.0),
		[4][4]float64{
			{0.562746, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -1.002002, -1}, {0, 0, -0.2002, 0},
		})
}

func TestFrustumAspectRatioFix(t *testing.T) {
	got := Projection.FrustumAspectRatio(2.0, 2.0, Vector2.XY{X: 0.5, Y: -0.25}, 1.0, 10.0, false)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.5, 0, 0, 0}, {0, 1, 0, 0}, {0.25, -0.25, -1.222222, -1}, {0, 0, -2.222222, 0},
	})
}

func TestOrthogonalAspectRatioFix(t *testing.T) {
	got := Projection.OrthogonalAspectRatio(2.0, 2.0, 1.0, 10.0, false)
	checkProjectionApprox(t, got, [4][4]float64{
		{0.5, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -0.222222, 0}, {0, 0, -1.222222, 1},
	})
}

func TestPerspectiveFlipFovFix(t *testing.T) {
	// flip_fov converts fovy 90 at aspect 2 to get_fovy(90, 1/2) = 53.1301 deg.
	got := Projection.Perspective(Angle.Degrees(90), 2.0, 1.0, 10.0, true)
	checkProjectionApprox(t, got, [4][4]float64{
		{1, 0, 0, 0}, {0, 2, 0, 0}, {0, 0, -1.222222, -1}, {0, 0, -2.222222, 0},
	})
}

func TestViewportHalfExtentsFix(t *testing.T) {
	// 90 degree camera, aspect 1, near 1: half extents (1, 1).
	got := Projection.ViewportHalfExtents(Projection.Perspective(Angle.Degrees(90), 1.0, 1.0, 40.0, false))
	approx(t, float64(got.X), 1)
	approx(t, float64(got.Y), 1)
}

func TestClippingPlanesOrthogonalFix(t *testing.T) {
	// Orthogonal(15, 20, 10, 12, 5, 15): box x in [15,20], y in [10,12], z in [-15,-5]
	// in Godot's view space (near at z=-5, far at z=-15). Outward normals, D from geometry.
	p := Projection.Orthogonal(15.0, 20.0, 10.0, 12.0, 5.0, 15.0)
	want := []struct {
		plane Projection.ClippingPlane
		n     Vector3.XYZ
		d     float64
	}{
		{Projection.PlaneNear, Vector3.XYZ{Z: 1}, -5},
		{Projection.PlaneFar, Vector3.XYZ{Z: -1}, 15},
		{Projection.PlaneLeft, Vector3.XYZ{X: -1}, -15},
		{Projection.PlaneTop, Vector3.XYZ{Y: 1}, 12},
		{Projection.PlaneRight, Vector3.XYZ{X: 1}, 20},
		{Projection.PlaneBottom, Vector3.XYZ{Y: -1}, -10},
	}
	for _, w := range want {
		got := w.plane.For(p)
		approx(t, float64(got.Normal.X), float64(w.n.X))
		approx(t, float64(got.Normal.Y), float64(w.n.Y))
		approx(t, float64(got.Normal.Z), float64(w.n.Z))
		approx(t, float64(got.D), w.d)
	}
}

func TestFrustumDegenerateFix(t *testing.T) {
	for _, p := range []Projection.XYZW{
		Projection.Frustum(1.0, 1.0, -1.0, 1.0, 1.0, 10.0),   // right <= left
		Projection.Frustum(-1.0, 1.0, 1.0, 1.0, 1.0, 10.0),   // top <= bottom
		Projection.Frustum(-1.0, 1.0, -1.0, 1.0, 10.0, 10.0), // far <= near
	} {
		if p != Projection.Identity {
			t.Errorf("degenerate frustum: got %v, want identity", p)
		}
	}
}

func TestPerspectiveDegenerateFix(t *testing.T) {
	for _, p := range []Projection.XYZW{
		Projection.Perspective(Angle.Degrees(90), 1.0, 5.0, 5.0, false),  // deltaZ == 0
		Projection.Perspective(Angle.Degrees(0), 1.0, 1.0, 10.0, false),  // sine == 0
		Projection.Perspective(Angle.Degrees(90), 0.0, 1.0, 10.0, false), // aspect == 0
	} {
		if p != Projection.Identity {
			t.Errorf("degenerate perspective: got %v, want identity", p)
		}
	}
}

func TestInverseSmallPivotFix(t *testing.T) {
	p := Projection.Orthogonal(-1.0, 1.0, -1.0, 1.0, 0.01, 1e6)
	got := Projection.Inverse(p)
	// Godot's exact-zero pivot test inverts this; Z.Z is about -5e5.
	if got == Projection.Zero {
		t.Fatalf("inverse of orthogonal with far 1e6: got Zero, want valid inverse")
	}
	approx(t, float64(got.Z.Z), -5e5)
}

func TestHeadMountedDisplayInvalidEyeFix(t *testing.T) {
	if p := Projection.HeadMountedDisplay[float64, int](3, 1.777, 0.06, 0.5, 0.04, 1, 0.1, 100); p != Projection.Identity {
		t.Errorf("invalid eye: got %v, want identity", p)
	}
}
