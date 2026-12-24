package Quaternion_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Float"
	"graphics.gd/variant/Quaternion"
	"graphics.gd/variant/Vector3"
)

func axisAngleY(deg float64) Quaternion.IJKX {
	half := deg * math.Pi / 360
	return Quaternion.IJKX{J: Float.X(math.Sin(half)), X: Float.X(math.Cos(half))}
}

func TestSlerpFix(t *testing.T) {
	a, b := Quaternion.Identity, axisAngleY(90)
	if got := Slerp(a, b, 0); !Quaternion.IsApproximatelyEqual(got, a) {
		t.Errorf("weight 0: got %v, want %v", got, a)
	}
	if got := Slerp(a, b, 1); !Quaternion.IsApproximatelyEqual(got, b) {
		t.Errorf("weight 1: got %v, want %v", got, b)
	}
	want := axisAngleY(45)
	if got := Slerp(a, b, 0.5); !Quaternion.IsApproximatelyEqual(got, want) {
		t.Errorf("weight 0.5: got %v, want %v", got, want)
	}
	// Negative dot: -b is the same rotation as b.
	if got := Slerp(a, Quaternion.Neg(b), 0.5); !Quaternion.IsApproximatelyEqual(got, want) {
		t.Errorf("negative dot, weight 0.5: got %v, want %v", got, want)
	}
	if got := Slerp(a, Quaternion.Neg(b), 1); !Quaternion.IsApproximatelyEqual(got, b) {
		t.Errorf("negative dot, weight 1: got %v, want %v (flipped sign)", got, b)
	}
	// Geometry: halfway from no rotation to 90 deg about Y maps X to 45 deg.
	if got := Quaternion.Rotate(Vector3.New(1, 0, 0), Slerp(a, b, 0.5)); !Vector3.IsApproximatelyEqual(got, Vector3.New(math.Cos(math.Pi/4), 0, -math.Sin(math.Pi/4))) {
		t.Errorf("rotate X at weight 0.5: got %v", got)
	}
}

func Slerp(a, b Quaternion.IJKX, w float64) Quaternion.IJKX {
	return Quaternion.Slerp(a, b, Float.X(w))
}
func TestExponentialFix(t *testing.T) {
	got := Quaternion.Exponential(Quaternion.IJKX{J: Float.X(math.Pi / 2)})
	want := Quaternion.IJKX{J: Float.X(math.Sin(math.Pi / 4)), X: Float.X(math.Cos(math.Pi / 4))}
	if !Quaternion.IsApproximatelyEqual(got, want) {
		t.Errorf("exp of (0,pi/2,0): got %v, want %v", got, want)
	}
}
func TestLogNearIdentityFix(t *testing.T) {
	q := Quaternion.IJKX{I: 0.001, X: Float.X(math.Sqrt(1 - 1e-6))}
	got := Quaternion.Log(q)
	if Float.Abs(got.I-0.002) > 1e-6 {
		t.Errorf("log near identity: got %v, want I=0.002", got)
	}
}
func axisAngleX(deg float64) Quaternion.IJKX {
	half := deg * 0.017453292519943295 / 2
	return Quaternion.IJKX{I: Float.X(math.Sin(half)), X: Float.X(math.Cos(half))}
}
func axisAngleZ(deg float64) Quaternion.IJKX {
	half := deg * 0.017453292519943295 / 2
	return Quaternion.IJKX{K: Float.X(math.Sin(half)), X: Float.X(math.Cos(half))}
}

func TestSphericalCubicInterpolateFix(t *testing.T) {
	pre, a, b, post := axisAngleY(-90), axisAngleY(0), axisAngleY(90), axisAngleY(180)
	if got := Quaternion.SphericalCubicInterpolate(a, b, pre, post, Float.X(0)); !Quaternion.IsApproximatelyEqual(got, a) {
		t.Errorf("weight 0: got %v, want %v", got, a)
	}
	if got := Quaternion.SphericalCubicInterpolate(a, b, pre, post, Float.X(1)); !Quaternion.IsApproximatelyEqual(got, b) {
		t.Errorf("weight 1: got %v, want %v", got, b)
	}
	if got := Quaternion.SphericalCubicInterpolate(a, b, pre, post, Float.X(0.5)); !Quaternion.IsApproximatelyEqual(got, axisAngleY(45)) {
		t.Errorf("weight 0.5: got %v, want 45 deg about Y", got)
	}
	if got := Quaternion.SphericalCubicInterpolateInTime(a, b, pre, post, Float.X(1), Float.X(1), Float.X(-1), Float.X(2)); !Quaternion.IsApproximatelyEqual(got, b) {
		t.Errorf("in_time weight 1: got %v, want %v", got, b)
	}
	// Different axes: 90 deg about Y to 90 deg about X, pre=a, post=b.
	// Expected from Godot's pre-blend expmap formula: 45 deg about (1,1,0)/sqrt(2).
	half := 0.7071067811865476
	a90 := Quaternion.IJKX{J: Float.X(half), X: Float.X(half)}
	b90 := Quaternion.IJKX{I: Float.X(half), X: Float.X(half)}
	want := Quaternion.IJKX{I: Float.X(0.408248290463863), J: Float.X(0.408248290463863), X: Float.X(0.8164965809277261)}
	if got := Quaternion.SphericalCubicInterpolate(a90, b90, a90, b90, Float.X(0.5)); !Quaternion.IsApproximatelyEqual(got, want) {
		t.Errorf("multi-axis weight 0.5: got %v, want %v", got, want)
	}
	// Asymmetric, different axes: identity to 90 deg about Y, pre 60 deg about X, post 90 deg about Z.
	// Expected from Godot's pre-blend expmap formula (computed in Python).
	want2 := Quaternion.IJKX{I: Float.X(-0.038800760629705305), J: Float.X(0.22203015793982317), K: Float.X(-0.024919152251675257), X: Float.X(0.9739487387901024)}
	if got := Quaternion.SphericalCubicInterpolate(Quaternion.Identity, axisAngleY(90), axisAngleX(60), axisAngleZ(90), Float.X(0.3)); !Quaternion.IsApproximatelyEqual(got, want2) {
		t.Errorf("asymmetric weight 0.3: got %v, want %v", got, want2)
	}
}

func TestSphericalCubicInterpolateInTimeFix(t *testing.T) {
	want := Quaternion.IJKX{I: Float.X(-0.10327824726197878), J: Float.X(0.18419198709308476), K: Float.X(-0.013265752145266416), X: Float.X(0.9773591639480415)}
	if got := Quaternion.SphericalCubicInterpolateInTime(Quaternion.Identity, axisAngleY(90), axisAngleX(60), axisAngleZ(90), Float.X(0.3), Float.X(1), Float.X(-0.5), Float.X(2.5)); !Quaternion.IsApproximatelyEqual(got, want) {
		t.Errorf("asymmetric uneven times: got %v, want %v", got, want)
	}
}
func TestIsNormalizedFix(t *testing.T) {
	// length_squared = 1.0005: within UNIT_EPSILON (0.001), outside CMP_EPSILON.
	q := Quaternion.IJKX{X: Float.X(math.Sqrt(1.0005))}
	if !Quaternion.IsNormalized(q) {
		t.Errorf("length_squared 1.0005 should be normalized")
	}
}

func TestDivFix(t *testing.T) {
	// Div(Mul(a, b), b) must give back a for unit quaternions.
	a := Quaternion.IJKX{I: Float.X(0.5), J: Float.X(0.5), K: Float.X(0.5), X: Float.X(0.5)}
	b := Quaternion.IJKX{I: Float.X(0), J: Float.X(0), K: Float.X(math.Sqrt(2) / 2), X: Float.X(math.Sqrt(2) / 2)}
	if got := Quaternion.Div(Quaternion.Mul(a, b), b); !Quaternion.IsApproximatelyEqual(got, a) {
		t.Errorf("Div(Mul(a,b), b): got %v, want %v", got, a)
	}
	// Dividing by the identity leaves a unchanged.
	if got := Quaternion.Div(a, Quaternion.Identity); !Quaternion.IsApproximatelyEqual(got, a) {
		t.Errorf("Div(a, identity): got %v, want %v", got, a)
	}
}
