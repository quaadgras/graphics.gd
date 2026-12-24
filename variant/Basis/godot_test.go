/**************************************************************************/
/*  test_basis.cpp                                                   */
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
// Ported from Godot 4.8's tests: test_basis.cpp

package Basis_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Euler"
	"graphics.gd/variant/Vector3"
)

func eulerDeg(x, y, z float64) Euler.Radians {
	return Euler.Radians{
		X: Angle.InRadians(Angle.Degrees(x)),
		Y: Angle.InRadians(Angle.Degrees(y)),
		Z: Angle.InRadians(Angle.Degrees(z)),
	}
}

func v3(x, y, z float64) Vector3.XYZ { return Vector3.New(x, y, z) }

// basis9 is the Go spelling of the C++ Basis(a,b,c, d,e,f, g,h,i) constructor,
// which takes rows in order; Go XYZ fields are columns.
func basis9(a, b, c, d, e, f, g, h, i float64) Basis.XYZ {
	return Basis.XYZ{X: v3(a, d, g), Y: v3(b, e, h), Z: v3(c, f, i)}
}

func checkColumnsNear(t *testing.T, got Basis.XYZ, msg string) {
	t.Helper()
	if float64(Vector3.Length(Vector3.Sub(got.X, v3(1, 0, 0)))) > 0.001 {
		t.Errorf("%s: X column %v, want (1, 0, 0)", msg, got.X)
	}
	if float64(Vector3.Length(Vector3.Sub(got.Y, v3(0, 1, 0)))) > 0.001 {
		t.Errorf("%s: Y column %v, want (0, 1, 0)", msg, got.Y)
	}
	if float64(Vector3.Length(Vector3.Sub(got.Z, v3(0, 0, 1)))) > 0.001 {
		t.Errorf("%s: Z column %v, want (0, 0, 1)", msg, got.Z)
	}
}

func testRotation(t *testing.T, deg Vector3.XYZ, order Angle.Order) {
	t.Helper()
	original := Euler.Radians{
		X: Angle.InRadians(Angle.Degrees(deg.X)),
		Y: Angle.InRadians(Angle.Degrees(deg.Y)),
		Z: Angle.InRadians(Angle.Degrees(deg.Z)),
	}
	toRotation := Basis.FromEuler(original, order)
	res := Basis.Mul(Basis.Inverse(toRotation), Basis.FromEuler(Basis.AsEulerAngles(toRotation, order), order))
	checkColumnsNear(t, res, "euler roundtrip")
	res = Basis.Mul(Basis.Inverse(toRotation), Basis.FromEuler(Basis.AsEulerAngles(toRotation, Angle.OrderXYZ), Angle.OrderXYZ))
	checkColumnsNear(t, res, "euler roundtrip XYZ")
}

// [Basis] Euler conversions
func TestBasisEulerConversions(t *testing.T) {
	orders := []Angle.Order{Angle.OrderXYZ, Angle.OrderXZY, Angle.OrderYZX, Angle.OrderYXZ, Angle.OrderZXY, Angle.OrderZYX}
	vectors := [][3]float64{
		{0, 0, 0}, {0.5, 0.5, 0.5}, {-0.5, -0.5, -0.5}, {40, 40, 40}, {-40, -40, -40},
		{0, 0, -90}, {0, -90, 0}, {-90, 0, 0}, {0, 0, 90}, {0, 90, 0}, {90, 0, 0},
		{0, 0, -30}, {0, -30, 0}, {-30, 0, 0}, {0, 0, 30}, {0, 30, 0}, {30, 0, 0},
		{0.5, 50, 20}, {-0.5, -50, -20}, {0.5, 0, 90}, {0.5, 0, -90},
		{360, 360, 360}, {-360, -360, -360}, {-90, 60, -90}, {90, 60, -90}, {90, -60, -90},
		{-90, -60, -90}, {-90, 60, 90}, {90, 60, 90}, {90, -60, 90}, {-90, -60, 90},
		{60, 90, -40}, {60, -90, -40}, {-60, -90, -40}, {-60, 90, 40}, {60, 90, 40},
		{60, -90, 40}, {-60, -90, 40}, {-90, 90, -90}, {90, 90, -90}, {90, -90, -90},
		{-90, -90, -90}, {-90, 90, 90}, {90, 90, 90}, {90, -90, 90},
		{20, 150, 30}, {20, -150, 30}, {-120, -150, 30}, {-120, -150, -130}, {120, -150, -130},
		{120, 150, -130}, {120, 150, 130}, {89.9, 0, 0}, {-89.9, 0, 0}, {0, 89.9, 0},
		{0, -89.9, 0}, {0, 0, 89.9}, {0, 0, -89.9},
	}
	for _, o := range orders {
		for _, v := range vectors {
			t.Run("", func(t *testing.T) { testRotation(t, v3(v[0], v[1], v[2]), o) })
			_ = v
		}
	}
}

// Omitted: [Basis] Set axis angle (get_axis_angle) -- no Go equivalent.
// Omitted: [Basis] Is rotation checks (is_rotation) and [Basis] Is orthogonal
// checks (is_orthogonal) -- no Go equivalents.

// [Basis] Finite number checks
func TestBasisFinite(t *testing.T) {
	x := v3(0, 1, 2)
	nan := v3(math.NaN(), math.NaN(), math.NaN())
	if !Basis.IsFinite(Basis.XYZ{x, x, x}) {
		t.Errorf("expected finite")
	}
	for _, b := range []Basis.XYZ{
		{nan, x, x}, {x, nan, x}, {x, x, nan},
		{nan, nan, x}, {nan, x, nan}, {x, nan, nan}, {nan, nan, nan},
	} {
		if Basis.IsFinite(b) {
			t.Errorf("expected not finite: %v", b)
		}
	}
}

// [Basis] Is conformal checks
func TestBasisIsConformal(t *testing.T) {
	if !Basis.IsConformal(Basis.New()) {
		t.Errorf("identity should be conformal")
	}
	if !Basis.IsConformal(Basis.FromEuler(Euler.Radians{X: Angle.Radians(1.2), Y: Angle.Radians(3.4), Z: Angle.Radians(5.6)}, Angle.OrderYXZ)) {
		t.Errorf("pure rotation should be conformal")
	}
	if !Basis.IsConformal(Basis.Scales(v3(-1, -1, -1))) {
		t.Errorf("flip should be conformal")
	}
	if !Basis.IsConformal(Basis.Scales(v3(1.2, 1.2, 1.2))) {
		t.Errorf("uniform scale should be conformal")
	}
	if !Basis.IsConformal(Basis.XYZ{X: v3(3, 4, 0), Y: v3(4, -3, 0), Z: v3(0, 0, 5)}) {
		t.Errorf("flip+rotation+uniform scale should be conformal")
	}
	if Basis.IsConformal(Basis.Scales(v3(1.2, 3.4, 5.6))) {
		t.Errorf("non-uniform scale should not be conformal")
	}
	sq := math.Sqrt(0.5)
	if Basis.IsConformal(Basis.XYZ{X: v3(sq, sq, 0), Y: v3(0, 1, 0), Z: v3(0, 0, 1)}) {
		t.Errorf("skewed should not be conformal")
	}
	if !Basis.IsConformal(basis9(0, 0, 0, 0, 0, 0, 0, 0, 0)) {
		t.Errorf("zero basis should be conformal")
	}
}

// [Basis] Is orthonormal checks
func TestBasisIsOrthonormal(t *testing.T) {
	if !Basis.IsOrthonormal(Basis.New()) {
		t.Errorf("identity should be orthonormal")
	}
	if !Basis.IsOrthonormal(Basis.FromEuler(Euler.Radians{X: Angle.Radians(1.2), Y: Angle.Radians(3.4), Z: Angle.Radians(5.6)}, Angle.OrderYXZ)) {
		t.Errorf("pure rotation should be orthonormal")
	}
	if !Basis.IsOrthonormal(Basis.Scales(v3(-1, -1, -1))) {
		t.Errorf("flip should be orthonormal")
	}
	if Basis.IsOrthonormal(Basis.Scales(v3(1.2, 3.4, 5.6))) ||
		Basis.IsOrthonormal(Basis.XYZ{X: v3(3, 4, 0), Y: v3(4, -3, 0), Z: v3(0, 0, 5)}) {
		t.Errorf("scaled should not be orthonormal")
	}
	sq := math.Sqrt(0.5)
	if Basis.IsOrthonormal(Basis.XYZ{X: v3(sq, sq, 0), Y: v3(0, 1, 0), Z: v3(0, 0, 1)}) {
		t.Errorf("skewed should not be orthonormal")
	}
	if Basis.IsOrthonormal(basis9(0, 0, 0, 0, 0, 0, 0, 0, 0)) {
		t.Errorf("zero basis should not be orthonormal")
	}
}
