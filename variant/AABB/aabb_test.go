package AABB_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/AABB"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Vector3"
)

func box(position, size Vector3.XYZ) AABB.PositionSize {
	return AABB.PositionSize{Position: position, Size: size}
}

func TestAbs(t *testing.T) {
	gdtests.That(t, AABB.Abs(box(Vector3.New(2, 2, 2), Vector3.New(-1, -1, -1))), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1)))
}

func TestCenterVolumeEnd(t *testing.T) {
	var a = box(Vector3.New(1, 2, 3), Vector3.New(2, 4, 6))
	gdtests.That(t, AABB.Center(a), Vector3.New(2, 4, 6))
	gdtests.That(t, AABB.Volume(a), Float.X(48))
	gdtests.That(t, AABB.End(a), Vector3.New(3, 6, 9))
}

func TestExpandTo(t *testing.T) {
	var a = box(Vector3.New(-3, 2, 0), Vector3.New(1, 1, 1))
	gdtests.That(t, AABB.ExpandTo(Vector3.New(0, -1, 2), a), box(Vector3.New(-3, -1, 0), Vector3.New(3, 4, 2)))
}

func TestExpand(t *testing.T) {
	gdtests.That(t, AABB.Expand(box(Vector3.New(4, 4, 4), Vector3.New(8, 8, 8)), Float.X(4)), box(Vector3.New(0, 0, 0), Vector3.New(16, 16, 16)))
}

func TestMerge(t *testing.T) {
	gdtests.That(t, AABB.Merge(box(Vector3.New(0, 0, 0), Vector3.New(1, 1, 1)), box(Vector3.New(3, 3, 3), Vector3.New(1, 1, 1))), box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)))
}

func TestInside(t *testing.T) {
	gdtests.That(t, AABB.Inside(box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)), box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4))), true)
	gdtests.That(t, AABB.Inside(box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)), box(Vector3.New(2, 2, 2), Vector3.New(2, 2, 2))), true)
	gdtests.That(t, AABB.Inside(box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1))), true)
	gdtests.That(t, AABB.Inside(box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)), box(Vector3.New(3, 3, 3), Vector3.New(2, 2, 2))), false)
}

func TestIntersection(t *testing.T) {
	gdtests.That(t, AABB.Intersection(box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4)), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1))), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1)))
	gdtests.That(t, AABB.Intersection(box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1)), box(Vector3.New(0, 0, 0), Vector3.New(4, 4, 4))), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1)))
	gdtests.That(t, AABB.Intersection(box(Vector3.New(0, 0, 0), Vector3.New(2, 2, 2)), box(Vector3.New(1, 1, 1), Vector3.New(5, 5, 5))), box(Vector3.New(1, 1, 1), Vector3.New(1, 1, 1)))
	gdtests.That(t, AABB.Intersection(box(Vector3.New(0, 0, 0), Vector3.New(1, 1, 1)), box(Vector3.New(5, 5, 5), Vector3.New(1, 1, 1))), AABB.PositionSize{})
}

func TestHasPoint(t *testing.T) {
	var a = box(Vector3.New(0, 0, 0), Vector3.New(2, 2, 2))
	gdtests.That(t, AABB.HasPoint(Vector3.New(1, 1, 1), a), true)
	gdtests.That(t, AABB.HasPoint(Vector3.New(3, 1, 1), a), false)
}

func TestIntersects(t *testing.T) {
	gdtests.That(t, AABB.Intersects(box(Vector3.New(0, 0, 0), Vector3.New(2, 2, 2)), box(Vector3.New(1, 1, 1), Vector3.New(2, 2, 2))), true)
	// Boxes that only touch at a face do not intersect.
	gdtests.That(t, AABB.Intersects(box(Vector3.New(0, 0, 0), Vector3.New(2, 2, 2)), box(Vector3.New(2, 0, 0), Vector3.New(2, 2, 2))), false)
}

func TestLongestShortestAxisIndex(t *testing.T) {
	var a = box(Vector3.New(0, 0, 0), Vector3.New(1, 5, 3))
	gdtests.That(t, AABB.LongestAxisIndex(a), Vector3.Y)
	gdtests.That(t, AABB.ShortestAxisIndex(a), Vector3.X)
}

func TestIntersectsRay(t *testing.T) {
	var a = box(Vector3.New(0, 0, 0), Vector3.New(2, 2, 2))

	var clip, normal Vector3.XYZ
	var ok bool

	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(-5, 1, 1), Vector3.New(1, 0, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(0, 1, 1))
	gdtests.That(t, normal, Vector3.New(-1, 0, 0))

	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(-5, 1, 1), Vector3.New(2, 0, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(0, 1, 1))
	gdtests.That(t, normal, Vector3.New(-1, 0, 0))

	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(5, 1, 1), Vector3.New(-1, 0, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(2, 1, 1))
	gdtests.That(t, normal, Vector3.New(1, 0, 0))

	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(1, 5, 1), Vector3.New(0, -2, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(1, 2, 1))
	gdtests.That(t, normal, Vector3.New(0, 1, 0))

	clip, _, ok = AABB.IntersectsRay(a, Vector3.New(1, 1, 1), Vector3.New(1, 0, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(1, 1, 1))

	// When a ray meets an edge or a corner, Godot reports the last axis that ties.
	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(-1, -1, 1), Vector3.New(1, 1, 0))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(0, 0, 1))
	gdtests.That(t, normal, Vector3.New(0, -1, 0))

	clip, normal, ok = AABB.IntersectsRay(a, Vector3.New(-1, -1, -1), Vector3.New(1, 1, 1))
	gdtests.That(t, ok, true)
	gdtests.That(t, clip, Vector3.New(0, 0, 0))
	gdtests.That(t, normal, Vector3.New(0, 0, -1))

	_, _, ok = AABB.IntersectsRay(a, Vector3.New(-5, 5, 1), Vector3.New(1, 0, 0))
	gdtests.That(t, ok, false)

	_, _, ok = AABB.IntersectsRay(a, Vector3.New(5, 1, 1), Vector3.New(1, 0, 0))
	gdtests.That(t, ok, false)
}
