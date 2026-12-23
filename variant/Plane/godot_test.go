/**************************************************************************/
/*  test_plane.cpp                                                        */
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

// Ported from Godot 4.8's tests: test_plane.cpp

package Plane_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Vector3"
)

// [Plane] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	plane := Plane.New(32, 22, 16, 3)
	planeVector := Plane.NormalD{Normal: Vector3.New(32, 22, 16), D: 3} // Plane(Vector3, d)
	planeCopy := plane
	gdtests.That(t, plane, planeVector)
	gdtests.That(t, plane, planeCopy)
}

// [Plane] Basic getters
func TestGodotBasicGetters(t *testing.T) {
	plane := Plane.New(32, 22, 16, 3)
	planeNormalized := Plane.New(32.0/42, 22.0/42, 16.0/42, 3.0/42)
	gdtests.That(t, Vector3.IsApproximatelyEqual(plane.Normal, Vector3.New(32, 22, 16)), true)
	gdtests.That(t, Plane.IsApproximatelyEqual(Plane.Normalized(plane), planeNormalized), true)
}

// [Plane] Basic setters
func TestGodotBasicSetters(t *testing.T) {
	plane := Plane.New(32, 22, 16, 3)
	plane.Normal = Vector3.New(4, 2, 3) // set_normal
	gdtests.That(t, Plane.IsApproximatelyEqual(plane, Plane.New(4, 2, 3, 3)), true)

	plane = Plane.New(32, 22, 16, 3)
	plane = Plane.Normalized(plane) // normalize
	gdtests.That(t, Plane.IsApproximatelyEqual(plane, Plane.New(32.0/42, 22.0/42, 16.0/42, 3.0/42)), true)
}

// [Plane] Plane-point operations
func TestGodotPlanePointOperations(t *testing.T) {
	plane := Plane.New(32, 22, 16, 3)
	yFacingPlane := Plane.New(0, 1, 0, 4)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Plane.Center(plane), Vector3.New(32*3, 22*3, 16*3)), true)
	gdtests.That(t, Plane.IsPointOver(yFacingPlane, Vector3.New(0, 5, 0)), true)
	// Omitted: y_facing_plane.get_any_perpendicular_normal() — no Go equivalent exists.
	// TODO distance_to()
}

// [Plane] Has point
func TestGodotHasPoint(t *testing.T) {
	xFacing := Plane.New(1, 0, 0, 0)
	yFacing := Plane.New(0, 1, 0, 0)
	zFacing := Plane.New(0, 0, 1, 0)
	gdtests.That(t, Plane.HasPoint(Vector3.New(0, 10, 0), xFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(0, 0, 10), xFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(10, 0, 0), yFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(0, 0, 10), yFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(0, 10, 0), zFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(10, 0, 0), zFacing), true)
	gdtests.That(t, Plane.HasPoint(Vector3.New(1, 10, 0), Plane.New(1, 0, 0, 1)), true)
}

// [Plane] Intersection
func TestGodotIntersection(t *testing.T) {
	xFacing := Plane.New(1, 0, 0, 1)
	yFacing := Plane.New(0, 1, 0, 2)
	zFacing := Plane.New(0, 0, 1, 3)
	var vecOut Vector3.XYZ
	var ok bool
	ok = func() bool { vecOut, ok = Plane.Intersect3(xFacing, yFacing, zFacing); return ok }()
	gdtests.That(t, ok, true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(vecOut, Vector3.New(1, 2, 3)), true)
	ok = func() bool {
		vecOut, ok = Plane.IntersectsRay(xFacing, Vector3.New(0, 1, 1), Vector3.New(2, 0, 0))
		return ok
	}()
	gdtests.That(t, ok, true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(vecOut, Vector3.New(1, 1, 1)), true)
	ok = func() bool {
		vecOut, ok = Plane.IntersectsSegment(xFacing, Vector3.New(0, 1, 1), Vector3.New(2, 1, 1))
		return ok
	}()
	gdtests.That(t, ok, true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(vecOut, Vector3.New(1, 1, 1)), true)
}

// [Plane] Finite number checks
func TestGodotFiniteNumberChecks(t *testing.T) {
	x := Vector3.New(0, 1, 2)
	infiniteVec := Vector3.XYZ{Float.X(math.NaN()), Float.X(math.NaN()), Float.X(math.NaN())}
	infiniteY := Float.X(math.NaN())
	gdtests.That(t, Plane.IsFinite(Plane.NormalPoint(x, Vector3.Zero)), true) // Plane(x, 0): D=0
	gdtests.That(t, Plane.IsFinite(Plane.NormalD{Normal: x, D: infiniteY}), false)
	gdtests.That(t, Plane.IsFinite(Plane.NormalD{Normal: infiniteVec, D: 0}), false)
	gdtests.That(t, Plane.IsFinite(Plane.NormalD{Normal: infiniteVec, D: infiniteY}), false)
}
