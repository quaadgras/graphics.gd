package Vector2_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Vector2"
)

func TestLessFix(t *testing.T) {
	if !Vector2.Less(Vector2.New(1, 99), Vector2.New(2, 0)) {
		t.Error("(1,99) < (2,0) should be true")
	}
	if !Vector2.Less(Vector2.New(1, 2), Vector2.New(1, 3)) {
		t.Error("(1,2) < (1,3) should be true")
	}
	if Vector2.Less(Vector2.New(2, 0), Vector2.New(1, 99)) {
		t.Error("(2,0) < (1,99) should be false")
	}
	if Vector2.Less(Vector2.New(1, 2), Vector2.New(1, 2)) {
		t.Error("(1,2) < (1,2) should be false")
	}
}
func TestIsNormalizedFix(t *testing.T) {
	if !Vector2.IsNormalized(Vector2.New(math.Sqrt(1.0005), 0)) {
		t.Error("length_squared 1.0005 should be normalized")
	}
}
