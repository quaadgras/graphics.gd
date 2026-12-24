/**************************************************************************/
/*  test_transform_2d.cpp                                                   */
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
// Ported from Godot 4.8's tests: test_transform_2d.cpp

package Transform2D_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Vector2"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func v2(x, y float64) Vector2.XY { return Vector2.New(x, y) }

func tm(x, y Vector2.XY, o Vector2.XY) Transform2D.OriginXY {
	return Transform2D.OriginXY{X: x, Y: y, Origin: o}
}

func checkT(t *testing.T, got, want Transform2D.OriginXY) {
	t.Helper()
	if !Transform2D.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func dummy() Transform2D.OriginXY { return tm(v2(1, 2), v2(3, 4), v2(5, 6)) }

func identity() Transform2D.OriginXY { return Transform2D.New() }

// [Transform2D] Default constructor
func TestTransform2DDefault(t *testing.T) {
	if Transform2D.New() != tm(v2(1, 0), v2(0, 1), v2(0, 0)) {
		t.Errorf("default constructor = %v", Transform2D.New())
	}
	// Omitted: copy constructor (Go value semantics).
}

// [Transform2D] Constructor from angle and position
func TestTransform2DAnglePosition(t *testing.T) {
	// Transform2D(rot, pos) is RotationScaleSkewPosition(rot, One, 0, pos).
	if got := Transform2D.RotationScaleSkewPosition(Angle.Radians(math.Pi/4), Vector2.One, 0, v2(20, -20)); got != Transform2D.Translated(Transform2D.Rotated(Transform2D.New(), Angle.Radians(math.Pi/4)), v2(20, -20)) {
		t.Errorf("angle/position constructor = %v", got)
	}
}

// [Transform2D] Constructor from angle, scale, skew and position
func TestTransform2DRotationScaleSkew(t *testing.T) {
	r := Angle.Radians(math.Pi / 2)
	k := Angle.Radians(math.Pi / 4)
	s := v2(2, 0.5)
	got := Transform2D.RotationScaleSkewPosition(r, s, k, v2(30, 0))
	// Expected columns from Godot's Transform2D(rot, scale, skew, pos):
	// columns[0] = (cos(rot)*sx, sin(rot)*sx), columns[1] = (-sin(rot+skew)*sy, cos(rot+skew)*sy).
	want := tm(
		v2(math.Cos(math.Pi/2)*2, math.Sin(math.Pi/2)*2),
		v2(-math.Sin(math.Pi/2+math.Pi/4)*0.5, math.Cos(math.Pi/2+math.Pi/4)*0.5),
		v2(30, 0))
	checkT(t, got, want)
	// Omitted: the expected-via set_skew() construction (no Go equivalent).
}

// [Transform2D] Constructor from raw values
func TestTransform2DRawValues(t *testing.T) {
	if tm(v2(1, 2), v2(3, 4), v2(5, 6)) != dummy() {
		t.Errorf("raw values mismatch")
	}
}

// [Transform2D] xform
func TestTransform2DXform(t *testing.T) {
	if got := Transform2D.Vector(v2(2, 3), dummy()); got != v2(1*2+3*3+5, 2*2+4*3+6) {
		t.Errorf("xform = %v", got)
	}
}

// [Transform2D] Basis xform
func TestTransform2DBasisXform(t *testing.T) {
	t1 := tm(v2(1, 2), v2(3, 4), v2(0, 0))
	if Transform2D.BasisTransform(t1, v2(2, 2)) != Transform2D.Vector(v2(2, 2), t1) {
		t.Errorf("basis_xform != xform with zero origin")
	}
	t2 := dummy()
	if Transform2D.BasisTransform(t2, v2(2, 2)) == Transform2D.Vector(v2(2, 2), t2) {
		t.Errorf("basis_xform == xform with non-zero origin")
	}
}

// [Transform2D] Affine inverse
func TestTransform2DAffineInverse(t *testing.T) {
	orig := dummy()
	if got := Transform2D.AffineInverse(Transform2D.AffineInverse(orig)); got != orig {
		t.Errorf("double affine_inverse = %v, want %v", got, orig)
	}
}

// [Transform2D] Orthonormalized
func TestTransform2DOrthonormalized(t *testing.T) {
	ortho := Transform2D.Orthonormalized(dummy())
	if !Float.IsApproximatelyEqual(Vector2.LengthSquared(ortho.X), Float.X(1)) ||
		!Float.IsApproximatelyEqual(Vector2.LengthSquared(ortho.Y), Float.X(1)) {
		t.Errorf("orthonormalized lengths: %v %v", ortho.X, ortho.Y)
	}
	vx := Vector2.New(ortho.X.X, ortho.Y.X)
	vy := Vector2.New(ortho.X.Y, ortho.Y.Y)
	// tdotx/tdoty are the components of BasisTransform.
	if !Float.IsApproximatelyEqual(Transform2D.BasisTransform(ortho, vx).X, Float.X(1)) ||
		!Float.IsApproximatelyEqual(Transform2D.BasisTransform(ortho, vy).X, Float.X(0)) ||
		!Float.IsApproximatelyEqual(Transform2D.BasisTransform(ortho, vx).Y, Float.X(0)) ||
		!Float.IsApproximatelyEqual(Transform2D.BasisTransform(ortho, vy).Y, Float.X(1)) {
		t.Errorf("orthonormalized not orthogonal: %v", ortho)
	}
}

// [Transform2D] translation
func TestTransform2DTranslation(t *testing.T) {
	offset := v2(1, 2)
	if Transform2D.Translated(identity(), offset) != Transform2D.TranslatedLocal(identity(), offset) {
		t.Errorf("identity translated != translated_local")
	}
	orig := dummy()
	T := Transform2D.Translated(identity(), offset)
	if Transform2D.Translated(orig, offset) != Transform2D.Mul(T, orig) || Transform2D.TranslatedLocal(orig, offset) != Transform2D.Mul(orig, T) {
		t.Errorf("translation vs multiplication mismatch")
	}
}

// [Transform2D] scaling
func TestTransform2DScaling(t *testing.T) {
	scaling := v2(1, 2)
	if Transform2D.Scaled(identity(), scaling) != Transform2D.ScaledLocal(identity(), scaling) {
		t.Errorf("identity scaled != scaled_local")
	}
	orig := dummy()
	S := Transform2D.Scaled(identity(), scaling)
	if Transform2D.Scaled(orig, scaling) != Transform2D.Mul(S, orig) || Transform2D.ScaledLocal(orig, scaling) != Transform2D.Mul(orig, S) {
		t.Errorf("scaling vs multiplication mismatch")
	}
}

// [Transform2D] rotation
func TestTransform2DRotation(t *testing.T) {
	phi := Angle.Radians(1.0)
	if Transform2D.Rotated(identity(), phi) != Transform2D.RotatedLocal(identity(), phi) {
		t.Errorf("identity rotated != rotated_local")
	}
	orig := dummy()
	R := Transform2D.Rotated(identity(), phi)
	if Transform2D.Rotated(orig, phi) != Transform2D.Mul(R, orig) || Transform2D.RotatedLocal(orig, phi) != Transform2D.Mul(orig, R) {
		t.Errorf("rotation vs multiplication mismatch")
	}
}

// [Transform2D] Interpolation
func TestTransform2DInterpolation(t *testing.T) {
	target := Transform2D.RotationScaleSkewPosition(
		Angle.InRadians(Angle.Degrees(170)), v2(3.6, 8.0), Angle.InRadians(Angle.Degrees(20)), v2(2.4, 6.8))
	halfway := Transform2D.RotationScaleSkewPosition(
		Angle.InRadians(Angle.Degrees(85)), v2(2.3, 4.5), Angle.InRadians(Angle.Degrees(10)), v2(1.2, 3.4))
	interpolated := Transform2D.Lerp(Transform2D.New(), target, 0.5)
	if !Vector2.IsApproximatelyEqual(Transform2D.Origin(interpolated), Transform2D.Origin(halfway)) {
		t.Errorf("interpolated origin: %v", interpolated)
	}
	approx(t, float64(Transform2D.Rotation(interpolated)), float64(Transform2D.Rotation(halfway)))
	if !Vector2.IsApproximatelyEqual(Transform2D.Scale(interpolated), Transform2D.Scale(halfway)) {
		t.Errorf("interpolated scale: %v", interpolated)
	}
	approx(t, float64(Transform2D.Skew(interpolated)), float64(Transform2D.Skew(halfway)))
	checkT(t, interpolated, halfway)
	checkT(t, Transform2D.Lerp(target, Transform2D.New(), 0.5), halfway)
}

// [Transform2D] Finite number checks
func TestTransform2DFinite(t *testing.T) {
	x := v2(0, 1)
	nan := v2(math.NaN(), math.NaN())
	if !Transform2D.IsFinite(tm(x, x, x)) {
		t.Errorf("expected finite")
	}
	for _, tr := range []Transform2D.OriginXY{
		{nan, x, x}, {x, nan, x}, {x, x, nan},
		{nan, nan, x}, {nan, x, nan}, {x, nan, nan}, {nan, nan, nan},
	} {
		if Transform2D.IsFinite(tr) {
			t.Errorf("expected not finite: %v", tr)
		}
	}
}

// [Transform2D] Is conformal checks
func TestTransform2DIsConformal(t *testing.T) {
	if !Transform2D.IsConformal(Transform2D.New()) ||
		!Transform2D.IsConformal(Transform2D.RotationScaleSkewPosition(1.2, Vector2.One, 0, Vector2.Zero)) ||
		!Transform2D.IsConformal(tm(v2(1, 0), v2(0, -1), Vector2.Zero)) ||
		!Transform2D.IsConformal(tm(v2(1.2, 0), v2(0, 1.2), Vector2.Zero)) ||
		!Transform2D.IsConformal(tm(v2(1.2, 3.4), v2(3.4, -1.2), Vector2.Zero)) {
		t.Errorf("expected conformal")
	}
	sq := math.Sqrt(0.5)
	if Transform2D.IsConformal(tm(v2(1.2, 0), v2(0, 3.4), Vector2.Zero)) ||
		Transform2D.IsConformal(tm(v2(sq, sq), v2(0, 1), Vector2.Zero)) {
		t.Errorf("expected not conformal")
	}
}
