package Rect2i_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Rect2i"
)

func TestInside(t *testing.T) {
	gdtests.That(t, Rect2i.Inside(Rect2i.New(0, 10, 20, 20), Rect2i.New(5, 12, 2, 2)), true)
	gdtests.That(t, Rect2i.Inside(Rect2i.New(10, 0, 20, 20), Rect2i.New(5, 5, 2, 2)), false)
}
