/**************************************************************************/
/*  test_rect2.cpp                                                   */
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

// Ported from Godot 4.8's tests: test_rect2.cpp

package Rect2_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Float"
	"graphics.gd/variant/Rect2"
	"graphics.gd/variant/Vector2"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func checkRect(t *testing.T, got, want Rect2.PositionSize) {
	t.Helper()
	if !Rect2.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func checkVec(t *testing.T, got, want Vector2.XY) {
	t.Helper()
	if !Vector2.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func rect(x, y, w, h float64) Rect2.PositionSize { return Rect2.New(x, y, w, h) }
func vec(x, y float64) Vector2.XY                { return Vector2.New(x, y) }

// [Rect2] Constructor methods
func TestRect2Constructor(t *testing.T) {
	r := rect(0, 100, 1280, 720)
	if r != (Rect2.PositionSize{Position: vec(0, 100), Size: vec(1280, 720)}) {
		t.Errorf("constructor mismatch: %v", r)
	}
	// Omitted: Rect2(Rect2i) and String(Rect2) -- no Go equivalents.
}

// [Rect2] Basic getters
func TestRect2Getters(t *testing.T) {
	r := rect(0, 100, 1280, 720)
	checkVec(t, r.Position, vec(0, 100))
	checkVec(t, r.Size, vec(1280, 720))
	checkVec(t, Rect2.End(r), vec(1280, 820))
	checkVec(t, Rect2.Center(r), vec(640, 460))
	checkVec(t, Rect2.Center(rect(0, 100, 1281, 721)), vec(640.5, 460.5))
}

// [Rect2] Basic setters -- Go uses direct field assignment; set_end is
// Position + Size = end, so Size = end - Position.
func TestRect2Setters(t *testing.T) {
	r := rect(0, 100, 1280, 720)
	r.Size = Vector2.Sub(vec(4000, 4000), r.Position)
	checkRect(t, r, rect(0, 100, 4000, 3900))
	r = rect(0, 100, 1280, 720)
	r.Position = vec(4000, 4000)
	checkRect(t, r, rect(4000, 4000, 1280, 720))
	r = rect(0, 100, 1280, 720)
	r.Size = vec(4000, 4000)
	checkRect(t, r, rect(0, 100, 4000, 4000))
}

// [Rect2] Area getters
func TestRect2Area(t *testing.T) {
	approx(t, float64(Rect2.Area(rect(0, 100, 1280, 720))), 921600)
	approx(t, float64(Rect2.Area(rect(0, 100, -1280, -720))), 921600)
	approx(t, float64(Rect2.Area(rect(0, 100, 1280, -720))), -921600)
	approx(t, float64(Rect2.Area(rect(0, 100, -1280, 720))), -921600)
	if !Float.IsApproximatelyEqual(Rect2.Area(rect(0, 100, 0, 720)), Float.X(0)) {
		t.Errorf("expected zero area")
	}
	if !Rect2.HasArea(rect(0, 100, 1280, 720)) {
		t.Errorf("expected has_area")
	}
	if Rect2.HasArea(rect(0, 100, 0, 500)) || Rect2.HasArea(rect(0, 100, 500, 0)) || Rect2.HasArea(rect(0, 100, 0, 0)) {
		t.Errorf("expected no area")
	}
}

// [Rect2] Absolute coordinates
func TestRect2Abs(t *testing.T) {
	checkRect(t, Rect2.Abs(rect(0, 100, 1280, 720)), rect(0, 100, 1280, 720))
	checkRect(t, Rect2.Abs(rect(0, -100, 1280, 720)), rect(0, -100, 1280, 720))
	checkRect(t, Rect2.Abs(rect(0, -100, -1280, -720)), rect(-1280, -820, 1280, 720))
	checkRect(t, Rect2.Abs(rect(0, 100, -1280, 720)), rect(-1280, 100, 1280, 720))
}

// [Rect2] Intersection
func TestRect2Intersection(t *testing.T) {
	checkRect(t, Rect2.Intersection(rect(0, 100, 1280, 720), rect(0, 300, 100, 100)), rect(0, 300, 100, 100))
	checkRect(t, Rect2.Intersection(rect(0, 100, 1280, 720), rect(1200, 700, 100, 100)), rect(1200, 700, 80, 100))
	checkRect(t, Rect2.Intersection(rect(0, 100, 1280, 720), rect(-4000, -4000, 100, 100)), Rect2.PositionSize{})
}

// Omitted: [Rect2] Intersection with the transformed rect (intersection_transformed
// and Transform2D * Rect2 have no Go equivalents).

// [Rect2] Enclosing
func TestRect2Encloses(t *testing.T) {
	if !Rect2.Inside(rect(0, 100, 1280, 720), rect(0, 300, 100, 100)) {
		t.Errorf("expected encloses")
	}
	if Rect2.Inside(rect(0, 100, 1280, 720), rect(1200, 700, 100, 100)) {
		t.Errorf("expected not encloses")
	}
	if Rect2.Inside(rect(0, 100, 1280, 720), rect(-4000, -4000, 100, 100)) {
		t.Errorf("expected not encloses")
	}
}

// [Rect2] Expanding
func TestRect2ExpandTo(t *testing.T) {
	checkRect(t, Rect2.ExpandTo(vec(500, 600), rect(0, 100, 1280, 720)), rect(0, 100, 1280, 720))
	checkRect(t, Rect2.ExpandTo(vec(0, 0), rect(0, 100, 1280, 720)), rect(0, 0, 1280, 820))
}

// [Rect2] Get support
func TestRect2Support(t *testing.T) {
	r := Rect2.PositionSize{Position: vec(-1.5, 2), Size: vec(4, 5)}
	if Rect2.SupportPoint(r, vec(1, 0)) != vec(2.5, 2) {
		t.Errorf("support (1,0): %v", Rect2.SupportPoint(r, vec(1, 0)))
	}
	if Rect2.SupportPoint(r, vec(0.5, 1)) != vec(2.5, 7) {
		t.Errorf("support (0.5,1): %v", Rect2.SupportPoint(r, vec(0.5, 1)))
	}
	if Rect2.SupportPoint(r, vec(0, -1)) != vec(-1.5, 2) {
		t.Errorf("support (0,-1)")
	}
	if Rect2.SupportPoint(r, vec(0, -0.1)) != vec(-1.5, 2) {
		t.Errorf("support (0,-0.1)")
	}
	if Rect2.SupportPoint(r, vec(0, 0)) != vec(-1.5, 2) {
		t.Errorf("support zero")
	}
}

// [Rect2] Growing
func TestRect2Grow(t *testing.T) {
	checkRect(t, Rect2.Expand(rect(0, 100, 1280, 720), 100), rect(-100, 0, 1480, 920))
	checkRect(t, Rect2.Expand(rect(0, 100, 1280, 720), -100), rect(100, 200, 1080, 520))
	checkRect(t, Rect2.Expand(rect(0, 100, 1280, 720), -4000), rect(4000, 4100, -6720, -7280))
	checkRect(t, Rect2.ExpandSides(rect(0, 100, 1280, 720), 100, 200, 300, 400), rect(-100, -100, 1680, 1320))
	checkRect(t, Rect2.ExpandSides(rect(0, 100, 1280, 720), -100, 200, 300, -400), rect(100, -100, 1480, 520))
	checkRect(t, Rect2.ExpandSide(rect(0, 100, 1280, 720), Rect2.SideTop, 500), rect(0, -400, 1280, 1220))
	checkRect(t, Rect2.ExpandSide(rect(0, 100, 1280, 720), Rect2.SideTop, -500), rect(0, 600, 1280, 220))
}

// [Rect2] Has point
func TestRect2HasPoint(t *testing.T) {
	r := rect(0, 100, 1280, 720)
	cases := []struct {
		p    Vector2.XY
		want bool
	}{
		{vec(500, 600), true}, {vec(0, 0), false},
		{r.Position, true}, {Vector2.Add(r.Position, vec(1, 1)), true},
		{Vector2.Add(r.Position, vec(1, -1)), false},
		{Vector2.Add(r.Position, r.Size), false},
		{Vector2.Add(Vector2.Add(r.Position, r.Size), vec(1, 1)), false},
		{Vector2.Add(Vector2.Add(r.Position, r.Size), vec(-1, -1)), true},
		{Vector2.Add(Vector2.Add(r.Position, r.Size), vec(-1, 1)), false},
		{Vector2.Add(r.Position, vec(0, 10)), true},
		{Vector2.Add(r.Position, Vector2.New(r.Size.X, 10)), false},
		{Vector2.Add(r.Position, vec(10, 0)), true},
		{Vector2.Add(r.Position, Vector2.New(10, r.Size.Y)), false},
	}
	for _, c := range cases {
		if Rect2.HasPoint(r, c.p) != c.want {
			t.Errorf("has_point(%v) = %v, want %v", c.p, Rect2.HasPoint(r, c.p), c.want)
		}
	}
	r2 := rect(-4000, -200, 1280, 720)
	if !Rect2.HasPoint(r2, Vector2.Add(r2.Position, vec(0, 10))) {
		t.Errorf("negative pos left edge")
	}
	if Rect2.HasPoint(r2, Vector2.Add(r2.Position, Vector2.New(r2.Size.X, 10))) {
		t.Errorf("negative pos right edge")
	}
	if !Rect2.HasPoint(r2, Vector2.Add(r2.Position, vec(10, 0))) {
		t.Errorf("negative pos top edge")
	}
	if Rect2.HasPoint(r2, Vector2.Add(r2.Position, Vector2.New(10, r2.Size.Y))) {
		t.Errorf("negative pos bottom edge")
	}
	// Negative-size has_point checks are commented out in the C++ test too (GH-37617).
}

// [Rect2] Intersection (intersects)
func TestRect2Intersects(t *testing.T) {
	if !Rect2.Overlaps(rect(0, 100, 1280, 720), rect(0, 300, 100, 100)) {
		t.Errorf("expected intersects")
	}
	if !Rect2.Overlaps(rect(0, 100, 1280, 720), rect(1200, 700, 100, 100)) {
		t.Errorf("expected intersects")
	}
	if Rect2.Overlaps(rect(0, 100, 1280, 720), rect(-4000, -4000, 100, 100)) {
		t.Errorf("expected not intersects")
	}
}

// [Rect2] Merging
func TestRect2Merge(t *testing.T) {
	checkRect(t, Rect2.Merge(rect(0, 100, 1280, 720), rect(0, 300, 100, 100)), rect(0, 100, 1280, 720))
	checkRect(t, Rect2.Merge(rect(0, 100, 1280, 720), rect(1200, 700, 100, 100)), rect(0, 100, 1300, 720))
	checkRect(t, Rect2.Merge(rect(0, 100, 1280, 720), rect(-4000, -4000, 100, 100)), rect(-4000, -4000, 5280, 4820))
}

// [Rect2] Finite number checks
func TestRect2Finite(t *testing.T) {
	nan := Vector2.New(math.NaN(), math.NaN())
	x := vec(0, 1)
	if !Rect2.IsFinite(Rect2.PositionSize{Position: x, Size: x}) {
		t.Errorf("expected finite")
	}
	if Rect2.IsFinite(Rect2.PositionSize{Position: nan, Size: x}) {
		t.Errorf("expected not finite (position)")
	}
	if Rect2.IsFinite(Rect2.PositionSize{Position: x, Size: nan}) {
		t.Errorf("expected not finite (size)")
	}
	if Rect2.IsFinite(Rect2.PositionSize{Position: nan, Size: nan}) {
		t.Errorf("expected not finite (both)")
	}
}
