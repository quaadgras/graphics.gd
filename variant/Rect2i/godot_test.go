/**************************************************************************/
/*  test_rect2i.cpp                                                   */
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
// Ported from Godot 4.8's tests: test_rect2i.cpp

package Rect2i_test

import (
	"testing"

	"graphics.gd/variant/Rect2i"
	"graphics.gd/variant/Vector2i"
)

func ri(x, y, w, h int) Rect2i.PositionSize { return Rect2i.New(x, y, w, h) }
func vi(x, y int) Vector2i.XY               { return Vector2i.New(x, y) }

func check(t *testing.T, got, want Rect2i.PositionSize) {
	t.Helper()
	if got != want {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// [Rect2i] Constructor methods
func TestRect2iConstructor(t *testing.T) {
	if ri(0, 100, 1280, 720) != (Rect2i.PositionSize{Position: vi(0, 100), Size: vi(1280, 720)}) {
		t.Errorf("constructor mismatch")
	}
	// Omitted: Rect2i(Rect2) and String(Rect2i) -- no Go equivalents.
}

// [Rect2i] Basic getters
func TestRect2iGetters(t *testing.T) {
	r := ri(0, 100, 1280, 720)
	if r.Position != vi(0, 100) || r.Size != vi(1280, 720) {
		t.Errorf("position/size: %v", r)
	}
	if Rect2i.End(r) != vi(1280, 820) {
		t.Errorf("end: %v", Rect2i.End(r))
	}
	if Rect2i.Center(r) != vi(640, 460) {
		t.Errorf("center: %v", Rect2i.Center(r))
	}
	if Rect2i.Center(ri(0, 100, 1281, 721)) != vi(640, 460) {
		t.Errorf("center odd: %v", Rect2i.Center(ri(0, 100, 1281, 721)))
	}
}

// [Rect2i] Basic setters -- Go uses direct field assignment.
func TestRect2iSetters(t *testing.T) {
	r := ri(0, 100, 1280, 720)
	r.Size = Vector2i.Sub(vi(4000, 4000), r.Position)
	check(t, r, ri(0, 100, 4000, 3900))
	r = ri(0, 100, 1280, 720)
	r.Position = vi(4000, 4000)
	check(t, r, ri(4000, 4000, 1280, 720))
	r = ri(0, 100, 1280, 720)
	r.Size = vi(4000, 4000)
	check(t, r, ri(0, 100, 4000, 4000))
}

// [Rect2i] Area getters
func TestRect2iArea(t *testing.T) {
	for _, c := range []struct {
		r    Rect2i.PositionSize
		want int
	}{
		{ri(0, 100, 1280, 720), 921600}, {ri(0, 100, -1280, -720), 921600},
		{ri(0, 100, 1280, -720), -921600}, {ri(0, 100, -1280, 720), -921600},
		{ri(0, 100, 0, 720), 0},
	} {
		if Rect2i.Area(c.r) != c.want {
			t.Errorf("area %v = %d, want %d", c.r, Rect2i.Area(c.r), c.want)
		}
	}
	if !Rect2i.HasArea(ri(0, 100, 1280, 720)) {
		t.Errorf("expected has_area")
	}
	if Rect2i.HasArea(ri(0, 100, 0, 500)) || Rect2i.HasArea(ri(0, 100, 500, 0)) || Rect2i.HasArea(ri(0, 100, 0, 0)) {
		t.Errorf("expected no area")
	}
}

// [Rect2i] Absolute coordinates
func TestRect2iAbs(t *testing.T) {
	check(t, Rect2i.Abs(ri(0, 100, 1280, 720)), ri(0, 100, 1280, 720))
	check(t, Rect2i.Abs(ri(0, -100, 1280, 720)), ri(0, -100, 1280, 720))
	check(t, Rect2i.Abs(ri(0, -100, -1280, -720)), ri(-1280, -820, 1280, 720))
	check(t, Rect2i.Abs(ri(0, 100, -1280, 720)), ri(-1280, 100, 1280, 720))
}

// [Rect2i] Intersection
func TestRect2iIntersection(t *testing.T) {
	check(t, Rect2i.Intersection(ri(0, 100, 1280, 720), ri(0, 300, 100, 100)), ri(0, 300, 100, 100))
	check(t, Rect2i.Intersection(ri(0, 100, 1280, 720), ri(1200, 700, 100, 100)), ri(1200, 700, 80, 100))
	check(t, Rect2i.Intersection(ri(0, 100, 1280, 720), ri(-4000, -4000, 100, 100)), Rect2i.PositionSize{})
}

// [Rect2i] Enclosing
func TestRect2iEncloses(t *testing.T) {
	if !Rect2i.Inside(ri(0, 100, 1280, 720), ri(0, 300, 100, 100)) {
		t.Errorf("expected encloses")
	}
	if Rect2i.Inside(ri(0, 100, 1280, 720), ri(1200, 700, 100, 100)) || Rect2i.Inside(ri(0, 100, 1280, 720), ri(-4000, -4000, 100, 100)) {
		t.Errorf("expected not encloses")
	}
	if !Rect2i.Inside(ri(0, 100, 1280, 720), ri(0, 100, 1280, 720)) {
		t.Errorf("expected encloses identical")
	}
}

// [Rect2i] Expanding
func TestRect2iExpandTo(t *testing.T) {
	check(t, Rect2i.ExpandTo(vi(500, 600), ri(0, 100, 1280, 720)), ri(0, 100, 1280, 720))
	check(t, Rect2i.ExpandTo(vi(0, 0), ri(0, 100, 1280, 720)), ri(0, 0, 1280, 820))
}

// [Rect2i] Growing
func TestRect2iGrow(t *testing.T) {
	check(t, Rect2i.Expand(ri(0, 100, 1280, 720), 100), ri(-100, 0, 1480, 920))
	check(t, Rect2i.Expand(ri(0, 100, 1280, 720), -100), ri(100, 200, 1080, 520))
	check(t, Rect2i.Expand(ri(0, 100, 1280, 720), -4000), ri(4000, 4100, -6720, -7280))
	check(t, Rect2i.ExpandSides(ri(0, 100, 1280, 720), 100, 200, 300, 400), ri(-100, -100, 1680, 1320))
	check(t, Rect2i.ExpandSides(ri(0, 100, 1280, 720), -100, 200, 300, -400), ri(100, -100, 1480, 520))
	check(t, Rect2i.ExpandSide(ri(0, 100, 1280, 720), Rect2i.SideTop, 500), ri(0, -400, 1280, 1220))
	check(t, Rect2i.ExpandSide(ri(0, 100, 1280, 720), Rect2i.SideTop, -500), ri(0, 600, 1280, 220))
}

// [Rect2i] Has point
func TestRect2iHasPoint(t *testing.T) {
	r := ri(0, 100, 1280, 720)
	cases := []struct {
		p    Vector2i.XY
		want bool
	}{
		{vi(500, 600), true}, {vi(0, 0), false},
		{r.Position, true}, {Vector2i.Add(r.Position, vi(1, 1)), true},
		{Vector2i.Add(r.Position, vi(1, -1)), false},
		{Vector2i.Add(r.Position, r.Size), false},
		{Vector2i.Add(Vector2i.Add(r.Position, r.Size), vi(1, 1)), false},
		{Vector2i.Add(Vector2i.Add(r.Position, r.Size), vi(-1, -1)), true},
		{Vector2i.Add(Vector2i.Add(r.Position, r.Size), vi(-1, 1)), false},
		{Vector2i.Add(r.Position, vi(0, 10)), true},
		{Vector2i.Add(r.Position, Vector2i.New(r.Size.X, 10)), false},
		{Vector2i.Add(r.Position, vi(10, 0)), true},
		{Vector2i.Add(r.Position, Vector2i.New(10, r.Size.Y)), false},
	}
	for _, c := range cases {
		if Rect2i.HasPoint(r, c.p) != c.want {
			t.Errorf("has_point(%v) = %v, want %v", c.p, Rect2i.HasPoint(r, c.p), c.want)
		}
	}
	r2 := ri(-4000, -200, 1280, 720)
	if !Rect2i.HasPoint(r2, Vector2i.Add(r2.Position, vi(0, 10))) ||
		Rect2i.HasPoint(r2, Vector2i.Add(r2.Position, Vector2i.New(r2.Size.X, 10))) ||
		!Rect2i.HasPoint(r2, Vector2i.Add(r2.Position, vi(10, 0))) ||
		Rect2i.HasPoint(r2, Vector2i.Add(r2.Position, Vector2i.New(10, r2.Size.Y))) {
		t.Errorf("negative position edge checks failed")
	}
	// Negative-size has_point checks are commented out in the C++ test too (GH-37617).
}

// [Rect2i] Intersection (intersects)
func TestRect2iIntersects(t *testing.T) {
	if !Rect2i.Overlaps(ri(0, 100, 1280, 720), ri(0, 300, 100, 100)) ||
		!Rect2i.Overlaps(ri(0, 100, 1280, 720), ri(1200, 700, 100, 100)) {
		t.Errorf("expected intersects")
	}
	if Rect2i.Overlaps(ri(0, 100, 1280, 720), ri(-4000, -4000, 100, 100)) {
		t.Errorf("expected not intersects")
	}
	if Rect2i.Overlaps(ri(0, 0, 2, 2), ri(2, 2, 2, 2)) {
		t.Errorf("expected adjacent not intersects")
	}
}

// [Rect2i] Merging
func TestRect2iMerge(t *testing.T) {
	check(t, Rect2i.Merge(ri(0, 100, 1280, 720), ri(0, 300, 100, 100)), ri(0, 100, 1280, 720))
	check(t, Rect2i.Merge(ri(0, 100, 1280, 720), ri(1200, 700, 100, 100)), ri(0, 100, 1300, 720))
	check(t, Rect2i.Merge(ri(0, 100, 1280, 720), ri(-4000, -4000, 100, 100)), ri(-4000, -4000, 5280, 4820))
}
