/**************************************************************************/
/*  test_projection.cpp                                                   */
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
/* permit persons to whom the Software is furnished to do so, subject to   */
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

// Ported from Godot 4.8's tests: test_projection.cpp

package Projection_test

import (
	"math"
	"testing"

	"graphics.gd/variant/AABB"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Rect2"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector4"
)

// approx is doctest::Approx with its default tolerance.
func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func checkColumn(t *testing.T, got Vector4.XYZW, want [4]float64) {
	t.Helper()
	for i, w := range []Float.X{got.X, got.Y, got.Z, got.W} {
		approx(t, float64(w), want[i])
	}
}

func checkExactColumn(t *testing.T, got Vector4.XYZW, want [4]float64) {
	t.Helper()
	if got != (Vector4.XYZW{X: Float.X(want[0]), Y: Float.X(want[1]), Z: Float.X(want[2]), W: Float.X(want[3])}) {
		t.Errorf("expected exactly %v, got %v", want, got)
	}
}

func checkProjectionApprox(t *testing.T, got Projection.XYZW, want [4][4]float64) {
	t.Helper()
	checkColumn(t, got.X, want[0])
	checkColumn(t, got.Y, want[1])
	checkColumn(t, got.Z, want[2])
	checkColumn(t, got.W, want[3])
}

func checkProjectionExact(t *testing.T, got Projection.XYZW, want [4][4]float64) {
	t.Helper()
	checkExactColumn(t, got.X, want[0])
	checkExactColumn(t, got.Y, want[1])
	checkExactColumn(t, got.Z, want[2])
	checkExactColumn(t, got.W, want[3])
}

func projFromColumns(cols [4][4]float64) Projection.XYZW {
	c := func(col, row int) Float.X { return Float.X(cols[col][row]) }
	return Projection.XYZW{
		X: Vector4.XYZW{X: c(0, 0), Y: c(0, 1), Z: c(0, 2), W: c(0, 3)},
		Y: Vector4.XYZW{X: c(1, 0), Y: c(1, 1), Z: c(1, 2), W: c(1, 3)},
		Z: Vector4.XYZW{X: c(2, 0), Y: c(2, 1), Z: c(2, 2), W: c(2, 3)},
		W: Vector4.XYZW{X: c(3, 0), Y: c(3, 1), Z: c(3, 2), W: c(3, 3)},
	}
}

func TestConstruction(t *testing.T) {
	checkProjectionExact(t, Projection.New(), [4][4]float64{
		{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1},
	})
	checkProjectionExact(t, Projection.Zero, [4][4]float64{})
}

func TestDeterminant(t *testing.T) {
	proj := projFromColumns([4][4]float64{
		{1, 5, 9, 13}, {2, 6, 11, 15}, {4, 7, 11, 15}, {4, 8, 12, 16},
	})
	if got := Projection.Determinant(proj); got != -12 {
		t.Errorf("determinant: got %v, want -12", got)
	}
}

func TestInverse(t *testing.T) {
	proj := projFromColumns([4][4]float64{
		{1, 5, 9, 13}, {2, 6, 11, 15}, {4, 7, 11, 15}, {4, 8, 12, 16},
	})
	want := [4][4]float64{
		{-4.0 / 12, 0, 1, -8.0 / 12},
		{8.0 / 12, -1, -1, 16.0 / 12},
		{-20.0 / 12, 2, -1, 5.0 / 12},
		{1, -1, 1, -0.75},
	}
	checkProjectionApprox(t, Projection.Inverse(proj), want)

	// Orthogonal: inverse * p == identity.
	p := Projection.Orthogonal(-125.0, 125.0, -125.0, 125.0, 0.01, 25.0)
	if got := Projection.Mul(Projection.Inverse(p), p); !Vector4.IsApproximatelyEqual(got.X, Vector4.XYZW{1, 0, 0, 0}) ||
		!Vector4.IsApproximatelyEqual(got.Y, Vector4.XYZW{0, 1, 0, 0}) ||
		!Vector4.IsApproximatelyEqual(got.Z, Vector4.XYZW{0, 0, 1, 0}) ||
		!Vector4.IsApproximatelyEqual(got.W, Vector4.XYZW{0, 0, 0, 1}) {
		t.Errorf("orthogonal inverse * p: got %v, want identity", got)
	}

	// Perspective: inverse * p == identity.
	p = Projection.Perspective(Angle.Degrees(90.0), 1.77777, 0.05, 4000, false)
	if got := Projection.Mul(Projection.Inverse(p), p); !Vector4.IsApproximatelyEqual(got.X, Vector4.XYZW{1, 0, 0, 0}) ||
		!Vector4.IsApproximatelyEqual(got.Y, Vector4.XYZW{0, 1, 0, 0}) ||
		!Vector4.IsApproximatelyEqual(got.Z, Vector4.XYZW{0, 0, 1, 0}) ||
		!Vector4.IsApproximatelyEqual(got.W, Vector4.XYZW{0, 0, 0, 1}) {
		t.Errorf("perspective inverse * p: got %v, want identity", got)
	}
}

func TestMatrixProduct(t *testing.T) {
	proj1 := projFromColumns([4][4]float64{
		{1, 5, 9, 13}, {2, 6, 11, 15}, {4, 7, 11, 15}, {4, 8, 12, 16},
	})
	proj2 := projFromColumns([4][4]float64{
		{0, 1, 2, 3}, {10, 11, 12, 13}, {20, 21, 22, 23}, {30, 31, 32, 33},
	})
	checkProjectionApprox(t, Projection.Mul(proj1, proj2), [4][4]float64{
		{22, 44, 69, 93}, {132, 304, 499, 683}, {242, 564, 929, 1273}, {352, 824, 1359, 1863},
	})
}

func TestVectorTransformation(t *testing.T) {
	proj := projFromColumns([4][4]float64{
		{1, 5, 9, 13}, {2, 6, 11, 15}, {4, 7, 11, 15}, {4, 8, 12, 16},
	})
	if got := Projection.Transform(Vector4.XYZW{1, 2, 3, 4}, proj); !Vector4.IsApproximatelyEqual(got, Vector4.XYZW{33, 70, 112, 152}) {
		t.Errorf("xform: got %v, want (33, 70, 112, 152)", got)
	}
}

func TestFlippedY(t *testing.T) {
	proj := projFromColumns([4][4]float64{
		{0, 1, 2, 3}, {10, 11, 12, 13}, {20, 21, 22, 23}, {30, 31, 32, 33},
	})
	flipped := Projection.FlippedY(proj)
	checkProjectionExact(t, flipped, [4][4]float64{
		{0, 1, 2, 3}, {-10, -11, -12, -13}, {20, 21, 22, 23}, {30, 31, 32, 33},
	})
}

func TestJitterOffset(t *testing.T) {
	proj := projFromColumns([4][4]float64{
		{0, 1, 2, 3}, {10, 11, 12, 13}, {20, 21, 22, 23}, {30, 31, 32, 33},
	})
	checkProjectionExact(t, Projection.JitterOffseted(proj, Vector2.XY{X: 1, Y: 2}), [4][4]float64{
		{0, 1, 2, 3}, {10, 11, 12, 13}, {20, 21, 22, 23}, {31, 33, 32, 33},
	})
}

func TestAdjustZnear(t *testing.T) {
	persp := Projection.Perspective(Angle.Degrees(90.0), 0.5, 1, 50, false)
	adjusted := Projection.PerspectiveAdjustedNearZ(persp, 2)
	if adjusted.X != persp.X || adjusted.Y != persp.Y {
		t.Errorf("adjusted X/Y changed: got %v, want %v", adjusted, persp)
	}
	checkColumn(t, adjusted.Z, [4]float64{float64(persp.Z.X), float64(persp.Z.Y), -1.083333, float64(persp.Z.W)})
	checkColumn(t, adjusted.W, [4]float64{float64(persp.W.X), float64(persp.W.Y), -4.166666, float64(persp.W.W)})
}

func TestDepthCorrection(t *testing.T) {
	checkProjectionExact(t, Projection.DepthCorrection(true), [4][4]float64{
		{1, 0, 0, 0}, {0, -1, 0, 0}, {0, 0, -0.5, 0}, {0, 0, 0.5, 1},
	})
	checkProjectionExact(t, Projection.DepthCorrection(false), [4][4]float64{
		{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -0.5, 0}, {0, 0, 0.5, 1},
	})
}

func TestLightAtlasRect(t *testing.T) {
	checkProjectionExact(t, Projection.IntoRect2(Rect2.New(1, 2, 30, 40)), [4][4]float64{
		{30, 0, 0, 0}, {0, 40, 0, 0}, {0, 0, 1, 0}, {1, 2, 0, 1},
	})
}

func TestFitAABB(t *testing.T) {
	fit := Projection.FitAABB(AABB.PositionSize{
		Position: Vector3.XYZ{}, Size: Vector3.XYZ{X: 0.1, Y: 0.2, Z: 0.4},
	})
	checkProjectionExact(t, fit, [4][4]float64{
		{20, 0, 0, 0}, {0, 10, 0, 0}, {0, 0, 5, 0}, {-1, -1, -1, 1},
	})
}

func TestPerspective(t *testing.T) {
	checkProjectionApprox(t, Projection.Perspective(Angle.Degrees(90.0), 0.5, 5, 15, false), [4][4]float64{
		{2, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -2, -1}, {0, 0, -15, 0},
	})
}

func TestFrustum(t *testing.T) {
	checkProjectionApprox(t, Projection.Frustum(15.0, 20.0, 10.0, 12.0, 5.0, 15.0), [4][4]float64{
		{2, 0, 0, 0}, {0, 5, 0, 0}, {7, 11, -2, -1}, {0, 0, -15, 0},
	})
}

func TestOrtho(t *testing.T) {
	checkProjectionApprox(t, Projection.Orthogonal(15.0, 20.0, 10.0, 12.0, 5.0, 15.0), [4][4]float64{
		{0.4, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, -0.2, 0}, {-7, -11, -2, 1},
	})
}

func TestGetFovy(t *testing.T) {
	approx(t, float64(Projection.Fovy(Angle.Degrees(90), 0.5)), 53.1301)
}

func checkValuesExtraction(t *testing.T, p Projection.XYZW, znear, zfar, aspect, fov float64) {
	t.Helper()
	approx(t, float64(Projection.NearZ(p)), znear)
	approx(t, float64(Projection.FarZ(p)), zfar)
	approx(t, float64(Projection.AspectRatio(p)), aspect)
	approx(t, float64(Projection.FieldOfView(p)), fov)
}

func TestPerspectiveValuesExtraction(t *testing.T) {
	persp := Projection.Perspective(Angle.Degrees(90.0), 0.5, 1, 50, true)
	checkValuesExtraction(t, persp, 1, 50, 0.5, 90)

	persp = Projection.Perspective(Angle.Degrees(38.0), 1.3, 0.2, 8, false)
	checkValuesExtraction(t, persp, 0.2, 8, 1.3, float64(Projection.Fovy(Angle.Degrees(38), 1.3)))

	persp = Projection.Perspective(Angle.Degrees(47.0), 2.5, 0.9, 14, true)
	checkValuesExtraction(t, persp, 0.9, 14, 2.5, 47)
}

func TestFrustumValuesExtraction(t *testing.T) {
	frustum := Projection.FrustumAspectRatio(1.0, 4.0/3.0, Vector2.XY{X: 0.5, Y: -0.25}, 0.5, 50, true)
	checkValuesExtraction(t, frustum, 0.5, 50, 4.0/3.0, float64(Angle.InDegrees(Angle.Atan(Float.X(2.0)))))

	frustum = Projection.FrustumAspectRatio(2.0, 1.5, Vector2.XY{X: -0.5, Y: 2}, 2, 12, false)
	checkValuesExtraction(t, frustum, 2, 12, 1.5, float64(Angle.InDegrees(Angle.Atan(Float.X(1.0))+Angle.Atan(Float.X(0.5)))))
}

func TestOrthographicValuesExtraction(t *testing.T) {
	ortho := Projection.Orthogonal(-2.0, 3.0, -0.5, 1.5, 1.2, 15.0)
	approx(t, float64(Projection.NearZ(ortho)), 1.2)
	approx(t, float64(Projection.FarZ(ortho)), 15)
	approx(t, float64(Projection.AspectRatio(ortho)), 2.5)

	ortho = Projection.Orthogonal(-7.0, 2.0, 2.5, 5.5, 0.5, 6.0)
	approx(t, float64(Projection.NearZ(ortho)), 0.5)
	approx(t, float64(Projection.FarZ(ortho)), 6)
	approx(t, float64(Projection.AspectRatio(ortho)), 3)
}

func TestOrthographicCheck(t *testing.T) {
	if Projection.IsOrthogonal(Projection.Perspective(Angle.Degrees(90.0), 0.5, 1, 50, false)) {
		t.Error("perspective should not be orthogonal")
	}
	if !Projection.IsOrthogonal(Projection.Orthogonal(15.0, 20.0, 10.0, 12.0, 5.0, 15.0)) {
		t.Error("orthogonal should be orthogonal")
	}
}

func TestPlanesExtraction(t *testing.T) {
	persp := Projection.Perspective(Angle.Degrees(90.0), 1.0, 1.0, 40.0, false)
	want := []struct {
		plane Projection.ClippingPlane
		n     Vector3.XYZ
		d     float64
	}{
		{Projection.PlaneNear, Vector3.XYZ{Z: 1}, -1},
		{Projection.PlaneFar, Vector3.XYZ{Z: -1}, 40},
		{Projection.PlaneLeft, Vector3.XYZ{X: -0.707107, Z: 0.707107}, 0},
		{Projection.PlaneTop, Vector3.XYZ{Y: 0.707107, Z: 0.707107}, 0},
		{Projection.PlaneRight, Vector3.XYZ{X: 0.707107, Z: 0.707107}, 0},
		{Projection.PlaneBottom, Vector3.XYZ{Y: -0.707107, Z: 0.707107}, 0},
	}
	for _, w := range want {
		got := w.plane.For(persp)
		if !Plane.IsApproximatelyEqual(got, Plane.NormalD{Normal: w.n, D: Float.X(w.d)}) {
			t.Errorf("plane %v: got %v, want %v (d=%v)", w.plane, got, w.n, w.d)
		}
	}
}

func checkHalfExtents(t *testing.T, p Projection.XYZW, near, far Vector2.XY) {
	t.Helper()
	gotNear := Projection.ViewportHalfExtents(p)
	gotFar := Projection.FarPlaneHalfExtents(p)
	if math.Abs(float64(gotNear.X-near.X)) > 1e-4 || math.Abs(float64(gotNear.Y-near.Y)) > 1e-4 {
		t.Errorf("viewport half extents: got %v, want %v", gotNear, near)
	}
	if math.Abs(float64(gotFar.X-far.X)) > 1e-4 || math.Abs(float64(gotFar.Y-far.Y)) > 1e-4 {
		t.Errorf("far plane half extents: got %v, want %v", gotFar, far)
	}
}

func TestPerspectiveHalfExtents(t *testing.T) {
	const sqrt3 = 1.7320508
	checkHalfExtents(t, Projection.Perspective(Angle.Degrees(90.0), 1.0, 1.0, 40.0, false),
		Vector2.XY{X: 1, Y: 1}, Vector2.XY{X: 40, Y: 40})
	checkHalfExtents(t, Projection.Perspective(Angle.Degrees(120.0), sqrt3, 0.8, 10, true),
		Vector2.XY{X: sqrt3 * 0.8, Y: 0.8}, Vector2.XY{X: sqrt3 * 10, Y: 10})
	checkHalfExtents(t, Projection.Perspective(Angle.Degrees(60.0), 1.2, 0.5, 15, false),
		Vector2.XY{X: sqrt3 / 3 * 1.2 * 0.5, Y: sqrt3 / 3 * 0.5}, Vector2.XY{X: sqrt3 / 3 * 1.2 * 15, Y: sqrt3 / 3 * 15})
}

func TestOrthographicHalfExtents(t *testing.T) {
	checkHalfExtents(t, Projection.Orthogonal(-3.0, 3.0, -1.5, 1.5, 1.2, 15.0),
		Vector2.XY{X: 3, Y: 1.5}, Vector2.XY{X: 3, Y: 1.5})
	checkHalfExtents(t, Projection.Orthogonal(-7.0, 7.0, -2.5, 2.5, 0.5, 6.0),
		Vector2.XY{X: 7, Y: 2.5}, Vector2.XY{X: 7, Y: 2.5})
}

func TestLODMultiplier(t *testing.T) {
	sqrt3 := 1.7320508
	cases := []struct {
		proj Projection.XYZW
		want float64
	}{
		{Projection.Perspective(Angle.Degrees(60.0), 1.0, 1.0, 40.0, false), 2 * sqrt3 / 3},
		{Projection.Perspective(Angle.Degrees(120.0), 1.5, 0.5, 20, false), 3 * sqrt3},
		{Projection.Orthogonal(15.0, 20.0, 10.0, 12.0, 5.0, 15.0), 5},
		{Projection.Orthogonal(-5.0, 15.0, -8.0, 10.0, 1.5, 10.0), 20},
		{Projection.FrustumAspectRatio(1.0, 4.0/3.0, Vector2.XY{X: 0.5, Y: -0.25}, 0.5, 50, false), 8.0 / 3.0},
		{Projection.FrustumAspectRatio(2.0, 1.2, Vector2.XY{X: -0.1, Y: 0.8}, 1, 10, true), 2},
	}
	for _, c := range cases {
		approx(t, float64(Projection.LevelOfDetailMultiplier(c.proj)), c.want)
	}
}

func TestPixelsPerMeter(t *testing.T) {
	sqrt3 := 1.7320508
	cases := []struct {
		proj        Projection.XYZW
		pixel_width int
		want        int
	}{
		{Projection.Perspective(Angle.Degrees(60.0), 1.0, 1.0, 40.0, false), 1024, int(1536.0 / float64(sqrt3))},
		{Projection.Perspective(Angle.Degrees(120.0), 1.5, 0.5, 20, false), 1200, int(800.0 / float64(sqrt3))},
		{Projection.Orthogonal(15.0, 20.0, 10.0, 12.0, 5.0, 15.0), 500, 100},
		{Projection.Orthogonal(-5.0, 15.0, -8.0, 10.0, 1.5, 10.0), 640, 32},
		{Projection.FrustumAspectRatio(1.0, 4.0/3.0, Vector2.XY{X: 0.5, Y: -0.25}, 0.5, 50, false), 2048, 1536},
		{Projection.FrustumAspectRatio(2.0, 1.2, Vector2.XY{X: -0.1, Y: 0.8}, 1, 10, true), 800, 400},
	}
	for _, c := range cases {
		if got := Projection.PixelsPerMeter(c.proj, c.pixel_width); got != c.want {
			t.Errorf("pixels per meter (width %d): got %d, want %d", c.pixel_width, got, c.want)
		}
	}
}
