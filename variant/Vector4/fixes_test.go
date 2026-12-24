package Vector4_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Vector4"
)

func TestLessFix(t *testing.T) {
	if !Vector4.Less(Vector4.New(1, 99, 99, 99), Vector4.New(2, 0, 0, 0)) {
		t.Error("(1,99,99,99) < (2,0,0,0) should be true")
	}
	if !Vector4.Less(Vector4.New(1, 2, 99, 99), Vector4.New(1, 3, 0, 0)) {
		t.Error("(1,2,99,99) < (1,3,0,0) should be true")
	}
	if !Vector4.Less(Vector4.New(1, 2, 3, 4), Vector4.New(1, 2, 3, 5)) {
		t.Error("(1,2,3,4) < (1,2,3,5) should be true")
	}
	if Vector4.Less(Vector4.New(2, 0, 0, 0), Vector4.New(1, 99, 99, 99)) {
		t.Error("(2,0,0,0) < (1,99,99,99) should be false")
	}
	if !Vector4.Less(Vector4.New(1, 2, 3, 99), Vector4.New(1, 2, 4, 0)) {
		t.Error("(1,2,3,99) < (1,2,4,0) should be true (Z decides)")
	}
}
func TestIsNormalizedFix(t *testing.T) {
	if !Vector4.IsNormalized(Vector4.New(math.Sqrt(1.0005), 0, 0, 0)) {
		t.Error("length_squared 1.0005 should be normalized")
	}
}

func TestIsApproximatelyZeroFix(t *testing.T) {
	if Vector4.IsApproximatelyZero(Vector4.New(0, 0, 0, 1)) {
		t.Error("(0,0,0,1) should not be approximately zero")
	}
	if !Vector4.IsApproximatelyZero(Vector4.Zero) {
		t.Error("zero should be approximately zero")
	}
}
