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
