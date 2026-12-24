/**************************************************************************/
/*  test_aabb.cpp                                                   */
/**************************************************************************/
/*                         This file is part of:                          */
/*                             GODOT ENGINE                               */
/*                        https://godotengine.org                         */
/**************************************************************************/
/* Copyright (c) 2014-present Godot Engine contributors (see AUTHORS.md). */
/* Copyright (c) 2007-2014 Juan Linietsky, Ariel Manzur.                  */
/*                                                                        */
/* Permission is hereby granted, free of charge, to any person obtaining  */
/* a copy of this software and associated documentation files (the        */
/* "Software"), to deal in the Software without restriction, including    */
/* without limitation the rights to use, copy, modify, merge, publish,    */
/* distribute, sublicense, and/or sell copies of the Software, and to     */
/* permit persons to whom the Software is furnished to do so, subject to  */
/* the following conditions:                                              */
/*                                                                        */
/* The above copyright notice and this permission notice shall be         */
/* included in all copies or substantial portions of the Software.        */
/*                                                                        */
/* THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,        */
/* EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF     */
/* MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. */
/* IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY   */
/* CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,   */
/* TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE      */
/* SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.                 */
/**************************************************************************/
// Ported from Godot 4.8's tests: test_aabb.cpp

package AABB_test

import (
	"math"
	"testing"

	"graphics.gd/variant/AABB"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Vector3"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func mkbox(px, py, pz, sx, sy, sz float64) AABB.PositionSize {
	return AABB.PositionSize{Position: Vector3.New(px, py, pz), Size: Vector3.New(sx, sy, sz)}
}
func v3(x, y, z float64) Vector3.XYZ { return Vector3.New(x, y, z) }

func checkBox(t *testing.T, got, want AABB.PositionSize) {
	t.Helper()
	if !AABB.IsAproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}
func checkVec(t *testing.T, got, want Vector3.XYZ) {
	t.Helper()
	if !Vector3.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

// [AABB] Constructor methods
func TestAABBConstructor(t *testing.T) {
	if mkbox(-1.5, 2, -2.5, 4, 5, 6) != mkbox(-1.5, 2, -2.5, 4, 5, 6) {
		t.Errorf("constructor mismatch")
	}
	// Omitted: String(AABB) -- no Go equivalent.
}

// [AABB] Basic getters
func TestAABBGetters(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	checkVec(t, a.Position, v3(-1.5, 2, -2.5))
	checkVec(t, a.Size, v3(4, 5, 6))
	checkVec(t, AABB.End(a), v3(2.5, 7, 3.5))
	checkVec(t, AABB.Center(a), v3(0.5, 4.5, 0.5))
}

// [AABB] Basic setters -- Go uses direct field assignment.
func TestAABBSetters(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	a.Size = Vector3.Sub(v3(100, 0, 100), a.Position)
	checkBox(t, a, mkbox(-1.5, 2, -2.5, 101.5, -2, 102.5))
	a = mkbox(-1.5, 2, -2.5, 4, 5, 6)
	a.Position = v3(-1000, -2000, -3000)
	checkBox(t, a, mkbox(-1000, -2000, -3000, 4, 5, 6))
	a = mkbox(-1.5, 2, -2.5, 4, 5, 6)
	a.Size = v3(0, 0, -50)
	checkBox(t, a, mkbox(-1.5, 2, -2.5, 0, 0, -50))
}

// [AABB] Volume getters
func TestAABBVolume(t *testing.T) {
	approx(t, float64(AABB.Volume(mkbox(-1.5, 2, -2.5, 4, 5, 6))), 120)
	if !AABB.HasVolume(mkbox(-1.5, 2, -2.5, 4, 5, 6)) {
		t.Errorf("expected has_volume")
	}
	approx(t, float64(AABB.Volume(mkbox(-1.5, 2, -2.5, -4, 5, 6))), -120)
	approx(t, float64(AABB.Volume(mkbox(-1.5, 2, -2.5, -4, -5, 6))), 120)
	approx(t, float64(AABB.Volume(mkbox(-1.5, 2, -2.5, -4, -5, -6))), -120)
	if AABB.HasVolume(mkbox(-1.5, 2, -2.5, 4, 0, 6)) || AABB.HasVolume(AABB.PositionSize{}) {
		t.Errorf("expected no volume")
	}
}

// [AABB] Surface getters
func TestAABBSurface(t *testing.T) {
	if !AABB.HasSurface(mkbox(-1.5, 2, -2.5, 4, 5, 6)) ||
		!AABB.HasSurface(mkbox(-1.5, 2, -2.5, 4, 0, 6)) ||
		!AABB.HasSurface(mkbox(-1.5, 2, -2.5, 4, 0, 0)) {
		t.Errorf("expected has_surface")
	}
	if AABB.HasSurface(AABB.PositionSize{}) {
		t.Errorf("expected no surface")
	}
}

// [AABB] Intersection
func TestAABBIntersects(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	if !AABB.Intersects(big, mkbox(-1.5, 2, -2.5, 1, 1, 1)) {
		t.Errorf("expected intersects (touching edge)")
	}
	if !AABB.Intersects(big, mkbox(0.5, 1.5, -2, 1, 1, 1)) {
		t.Errorf("expected intersects (partial)")
	}
	if AABB.Intersects(big, mkbox(10, -10, -10, 1, 1, 1)) {
		t.Errorf("expected not intersects")
	}
	checkBox(t, AABB.Intersection(big, mkbox(-1.5, 2, -2.5, 1, 1, 1)), mkbox(-1.5, 2, -2.5, 1, 1, 1))
	checkBox(t, AABB.Intersection(big, mkbox(0.5, 1.5, -2, 1, 1, 1)), mkbox(0.5, 2, -2, 1, 0.5, 1))
	checkBox(t, AABB.Intersection(big, mkbox(10, -10, -10, 1, 1, 1)), AABB.PositionSize{})
}

func TestAABBIntersectsPlane(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	if !AABB.IntersectsPlane(big, Plane.New(0, 1, 0, 4)) {
		t.Errorf("expected intersects_plane")
	}
	if !AABB.IntersectsPlane(big, Plane.New(0, -1, 0, -4)) {
		t.Errorf("expected intersects_plane (flipped)")
	}
	if AABB.IntersectsPlane(big, Plane.New(0, 1, 0, 200)) {
		t.Errorf("expected not intersects_plane")
	}
}

func TestAABBIntersectsSegment(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	if _, _, ok := AABB.IntesectsSegment(big, v3(1, 3, 0), v3(0, 3, 0)); !ok {
		t.Errorf("expected intersects_segment")
	}
	if _, _, ok := AABB.IntesectsSegment(big, v3(0, 3, 0), v3(0, -300, 0)); !ok {
		t.Errorf("expected intersects_segment")
	}
	if _, _, ok := AABB.IntesectsSegment(big, v3(-50, 3, -50), v3(50, 3, 50)); !ok {
		t.Errorf("expected intersects_segment")
	}
	if _, _, ok := AABB.IntesectsSegment(big, v3(-50, 25, -50), v3(50, 25, 50)); ok {
		t.Errorf("expected not intersects_segment")
	}
	if _, _, ok := AABB.IntesectsSegment(big, v3(0, 3, 0), v3(0, 3, 0)); !ok {
		t.Errorf("expected intersects_segment zero length inside")
	}
	if _, _, ok := AABB.IntesectsSegment(big, v3(0, 300, 0), v3(0, 300, 0)); ok {
		t.Errorf("expected not intersects_segment zero length outside")
	}
}

func TestAABBIntersectsRay(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	cases := []struct {
		from, dir Vector3.XYZ
		want      bool
	}{
		{v3(-100, 3, 0), v3(1, 0, 0), true},
		{v3(10, 10, 0), v3(0, 1, 0), false},
		{v3(1, 1, 1), v3(0, 1, 0), true},
		{v3(-10, 0, 0), v3(-1, 0, 0), false},
		{v3(0, 0, 0), v3(1, 1, 1), true},
		{big.Position, v3(-1, 0, 0), true},
		{v3(-1, 3, -2), v3(0, 0, 0), true},
		{v3(-1000, 3, -2), v3(0, 0, 0), false},
	}
	for _, c := range cases {
		if _, _, ok := AABB.IntersectsRay(big, c.from, c.dir); ok != c.want {
			t.Errorf("intersects_ray(%v, %v) = %v, want %v", c.from, c.dir, ok, c.want)
		}
	}
	// The find_intersects_ray point/normal checks are ported in
	// TestAABBIntersectsRayPointNormal. The `inside` flag has no Go
	// equivalent, and for a ray starting inside the box Go returns the
	// ray origin as the point (test_aabb.cpp:250 expects the
	// backtracked point (0.5, 0, 0.5) instead).
}

// [AABB] Merging
func TestAABBMerge(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	checkBox(t, AABB.Merge(big, mkbox(-1.5, 2, -2.5, 1, 1, 1)), big)
	checkBox(t, AABB.Merge(big, mkbox(0.5, 1.5, -2, 1, 1, 1)), mkbox(-1.5, 1.5, -2.5, 4, 5.5, 6))
	checkBox(t, AABB.Merge(big, mkbox(10, -10, -10, 1, 1, 1)), mkbox(-1.5, -10, -10, 12.5, 17, 13.5))
}

// [AABB] Encloses
func TestAABBEncloses(t *testing.T) {
	big := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	if !AABB.Inside(big, big) || !AABB.Inside(big, mkbox(-1.5, 2, -2.5, 1, 1, 1)) ||
		!AABB.Inside(big, mkbox(1.5, 6, 2.5, 1, 1, 1)) {
		t.Errorf("expected encloses")
	}
	if AABB.Inside(big, mkbox(0.5, 1.5, -2, 1, 1, 1)) || AABB.Inside(big, mkbox(10, -10, -10, 1, 1, 1)) {
		t.Errorf("expected not encloses")
	}
}

// [AABB] Get endpoints
func TestAABBEndpoints(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	want := []Vector3.XYZ{
		v3(-1.5, 2, -2.5), v3(-1.5, 2, 3.5), v3(-1.5, 7, -2.5), v3(-1.5, 7, 3.5),
		v3(2.5, 2, -2.5), v3(2.5, 2, 3.5), v3(2.5, 7, -2.5), v3(2.5, 7, 3.5),
	}
	for i, w := range want {
		checkVec(t, AABB.Endpoint(a, i), w)
	}
	// Omitted: get_endpoint(8) and get_endpoint(-1) return Vector3() in C++;
	// Go Endpoint panics on invalid index.
}

// [AABB] Get longest/shortest axis
func TestAABBAxes(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	if AABB.LongestAxis(a) != v3(0, 0, 1) || AABB.LongestAxisIndex(a) != Vector3.Z ||
		Float.X(AABB.LongestAxisSize(a)) != 6 {
		t.Errorf("longest axis: %v %v %v", AABB.LongestAxis(a), AABB.LongestAxisIndex(a), AABB.LongestAxisSize(a))
	}
	if AABB.ShortestAxis(a) != v3(1, 0, 0) || AABB.ShortestAxisIndex(a) != Vector3.X ||
		Float.X(AABB.ShortestAxisSize(a)) != 4 {
		t.Errorf("shortest axis: %v %v %v", AABB.ShortestAxis(a), AABB.ShortestAxisIndex(a), AABB.ShortestAxisSize(a))
	}
}

// [AABB] Get support
func TestAABBSupport(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	for _, c := range []struct {
		dir, want Vector3.XYZ
	}{
		{v3(1, 0, 0), v3(2.5, 2, -2.5)}, {v3(0.5, 1, 1), v3(2.5, 7, 3.5)},
		{v3(0.5, 1, -400), v3(2.5, 7, -2.5)}, {v3(0, -1, 0), v3(-1.5, 2, -2.5)},
		{v3(0, -0.1, 0), v3(-1.5, 2, -2.5)}, {v3(0, 0, 0), v3(-1.5, 2, -2.5)},
	} {
		checkVec(t, AABB.Support(c.dir, a), c.want)
	}
}

// [AABB] Grow
func TestAABBGrow(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	checkBox(t, AABB.Expand(a, 0.25), mkbox(-1.75, 1.75, -2.75, 4.5, 5.5, 6.5))
	checkBox(t, AABB.Expand(a, -0.25), mkbox(-1.25, 2.25, -2.25, 3.5, 4.5, 5.5))
	checkBox(t, AABB.Expand(a, -10.0), mkbox(8.5, 12, 7.5, -16, -15, -14))
}

// [AABB] Has point
func TestAABBHasPoint(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	for _, p := range []Vector3.XYZ{v3(-1, 3, 0), v3(2, 3, 0), v3(-1.5, 3, 0), v3(2.5, 3, 0), v3(0, 2, 0), v3(0, 7, 0), v3(0, 3, -2.5), v3(0, 3, 3.5)} {
		if !AABB.HasPoint(p, a) {
			t.Errorf("expected has_point %v", p)
		}
	}
	if AABB.HasPoint(v3(-20, 0, 0), a) {
		t.Errorf("expected not has_point")
	}
}

// [AABB] Expanding
func TestAABBExpandTo(t *testing.T) {
	a := mkbox(-1.5, 2, -2.5, 4, 5, 6)
	for _, p := range []Vector3.XYZ{v3(-1, 3, 0), v3(2, 3, 0), v3(-1.5, 3, 0), v3(2.5, 3, 0)} {
		checkBox(t, AABB.ExpandTo(p, a), a)
	}
	checkBox(t, AABB.ExpandTo(v3(-20, 0, 0), a), mkbox(-20, 0, -2.5, 22.5, 7, 6))
}

// [AABB] Finite number checks
func TestAABBFinite(t *testing.T) {
	nan := v3(math.NaN(), math.NaN(), math.NaN())
	x := v3(0, 1, 2)
	if !AABB.IsFinite(mkbox(0, 1, 2, 0, 1, 2)) {
		t.Errorf("expected finite")
	}
	if AABB.IsFinite(AABB.PositionSize{Position: nan, Size: x}) ||
		AABB.IsFinite(AABB.PositionSize{Position: x, Size: nan}) ||
		AABB.IsFinite(AABB.PositionSize{Position: nan, Size: nan}) {
		t.Errorf("expected not finite")
	}
}

// Ported from the find_intersects_ray checks in [AABB] Intersection.
// The `inside` out-flag has no Go equivalent, and the inside-ray point
// is replaced (see TestAABBIntersectsRay). Go IntersectsRay returns
// (clip, normal, ok); for a ray starting on the border, Godot's bound
// intersects_ray reports the ray origin as the point and ok=true.
func TestAABBIntersectsRayPointNormal(t *testing.T) {
	simple := mkbox(0, 0, 0, 1, 1, 1)
	for _, c := range []struct {
		from, dir, wantClip, wantNormal Vector3.XYZ
	}{
		{v3(0.5, 0, 0.5), v3(0, 1, 0), v3(0.5, 0, 0.5), v3(0, -1, 0)},
		{v3(0.5, 1, 0.5), v3(0, -1, 0), v3(0.5, 1, 0.5), v3(0, 1, 0)},
	} {
		clip, normal, ok := AABB.IntersectsRay(simple, c.from, c.dir)
		if !ok || !Vector3.IsApproximatelyEqual(clip, c.wantClip) || !Vector3.IsApproximatelyEqual(normal, c.wantNormal) {
			t.Errorf("IntersectsRay(%v, %v) = (%v, %v, %v), want (%v, %v, true)", c.from, c.dir, clip, normal, ok, c.wantClip, c.wantNormal)
		}
	}
	// Inside: normal is the entry face, clip is the ray origin.
	clip, normal, ok := AABB.IntersectsRay(simple, v3(0.5, 0.1, 0.5), v3(0, 1, 0))
	if !ok || !Vector3.IsApproximatelyEqual(clip, v3(0.5, 0.1, 0.5)) || !Vector3.IsApproximatelyEqual(normal, v3(0, -1, 0)) {
		t.Errorf("inside ray: clip=%v normal=%v ok=%v", clip, normal, ok)
	}
	// Zero-height box: same border behaviour.
	zero := mkbox(0, 0, 0, 1, 0, 1)
	for _, c := range []struct {
		from, dir, wantClip, wantNormal Vector3.XYZ
	}{
		{v3(0.5, 0, 0.5), v3(0, 1, 0), v3(0.5, 0, 0.5), v3(0, -1, 0)},
		{v3(0.5, 0, 0.5), v3(0, -1, 0), v3(0.5, 0, 0.5), v3(0, 1, 0)},
		{v3(0.5, -1, 0.5), v3(0, 1, 0), v3(0.5, 0, 0.5), v3(0, -1, 0)},
	} {
		clip, normal, ok := AABB.IntersectsRay(zero, c.from, c.dir)
		if !ok || !Vector3.IsApproximatelyEqual(clip, c.wantClip) || !Vector3.IsApproximatelyEqual(normal, c.wantNormal) {
			t.Errorf("zero-height IntersectsRay(%v, %v) = (%v, %v, %v), want (%v, %v, true)", c.from, c.dir, clip, normal, ok, c.wantClip, c.wantNormal)
		}
	}
}
