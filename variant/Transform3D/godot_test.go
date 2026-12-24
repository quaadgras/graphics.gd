/**************************************************************************/
/*  test_transform_3d.cpp                                                   */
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
// Ported from Godot 4.8's tests: test_transform_3d.cpp

package Transform3D_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector3"
)

func v3(x, y, z float64) Vector3.XYZ { return Vector3.New(x, y, z) }

func checkT(t *testing.T, got, want Transform3D.BasisOrigin) {
	t.Helper()
	if !Transform3D.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func dummy() Transform3D.BasisOrigin {
	return Transform3D.BasisOrigin{
		Basis:  Basis.XYZ{X: v3(1, 2, 3), Y: v3(4, 5, 6), Z: v3(7, 8, 9)},
		Origin: v3(10, 11, 12),
	}
}

// [Transform3D] translation
func TestTransform3DTranslation(t *testing.T) {
	offset := v3(1, 2, 3)
	if Transform3D.Translated(Transform3D.New(), offset) != Transform3D.TranslatedLocal(Transform3D.New(), offset) {
		t.Errorf("identity translated != translated_local")
	}
	orig := dummy()
	T := Transform3D.Translated(Transform3D.New(), offset)
	if Transform3D.Translated(orig, offset) != Transform3D.Mul(T, orig) || Transform3D.TranslatedLocal(orig, offset) != Transform3D.Mul(orig, T) {
		t.Errorf("translation vs multiplication mismatch")
	}
}

// [Transform3D] scaling
func TestTransform3DScaling(t *testing.T) {
	scaling := v3(1, 2, 3)
	if Transform3D.Scaled(Transform3D.New(), scaling) != Transform3D.ScaledLocal(Transform3D.New(), scaling) {
		t.Errorf("identity scaled != scaled_local")
	}
	orig := dummy()
	S := Transform3D.Scaled(Transform3D.New(), scaling)
	if Transform3D.Scaled(orig, scaling) != Transform3D.Mul(S, orig) || Transform3D.ScaledLocal(orig, scaling) != Transform3D.Mul(orig, S) {
		t.Errorf("scaling vs multiplication mismatch")
	}
}

// [Transform3D] rotation
func TestTransform3DRotation(t *testing.T) {
	axis := Vector3.Normalized(v3(1, 2, 3))
	phi := Angle.Radians(1.0)
	if Transform3D.Rotated(Transform3D.New(), axis, phi) != Transform3D.RotatedLocal(Transform3D.New(), axis, phi) {
		t.Errorf("identity rotated != rotated_local")
	}
	orig := dummy()
	R := Transform3D.Rotated(Transform3D.New(), axis, phi)
	if Transform3D.Rotated(orig, axis, phi) != Transform3D.Mul(R, orig) || Transform3D.RotatedLocal(orig, axis, phi) != Transform3D.Mul(orig, R) {
		t.Errorf("rotation vs multiplication mismatch")
	}
}

// [Transform3D] Finite number checks
func TestTransform3DFinite(t *testing.T) {
	y := v3(0, 1, 2)
	nan := v3(math.NaN(), math.NaN(), math.NaN())
	basisX := Basis.XYZ{X: y, Y: y, Z: y}
	basisInf := Basis.XYZ{X: nan, Y: nan, Z: nan}
	if !Transform3D.IsFinite(Transform3D.BasisOrigin{Basis: basisX, Origin: y}) {
		t.Errorf("expected finite")
	}
	if Transform3D.IsFinite(Transform3D.BasisOrigin{Basis: basisX, Origin: nan}) ||
		Transform3D.IsFinite(Transform3D.BasisOrigin{Basis: basisInf, Origin: y}) ||
		Transform3D.IsFinite(Transform3D.BasisOrigin{Basis: basisInf, Origin: nan}) {
		t.Errorf("expected not finite")
	}
}

// [Transform3D] Rotate around global origin
func TestTransform3DRotateGlobal(t *testing.T) {
	transform := Transform3D.New()
	transform.Origin = v3(0, 0, 1)
	expected := Transform3D.New()
	expected.Origin = v3(0, 0, -1)
	expected.Basis.X = v3(-1, 0, 0)
	expected.Basis.Z = v3(0, 0, -1)
	checkT(t, Transform3D.Rotated(transform, v3(0, 1, 0), Angle.Radians(math.Pi)), expected)
}

// [Transform3D] Rotate in-place (local rotation)
func TestTransform3DRotateLocal(t *testing.T) {
	transform := Transform3D.New()
	transform.Origin = v3(1, 2, 3)
	expected := Transform3D.New()
	expected.Origin = v3(1, 2, 3)
	expected.Basis.X = v3(-1, 0, 0)
	expected.Basis.Z = v3(0, 0, -1)
	checkT(t, Transform3D.RotatedLocal(transform, v3(0, 1, 0), Angle.Radians(math.Pi)), expected)
}
