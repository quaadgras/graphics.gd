/**************************************************************************/
/*  test_vector4i.cpp                                                     */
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

// Ported from Godot 4.8's tests: test_vector4i.cpp

package Vector4i_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Vector4"
	"graphics.gd/variant/Vector4i"
)

// approx is doctest::Approx with its default tolerance:
// |got-want| < 100*FLT_EPSILON * (1 + max(|got|, |want|)).
func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

// [Vector4i] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	var vectorEmpty Vector4i.XYZW
	gdtests.That(t, vectorEmpty, Vector4i.New(0, 0, 0, 0))
}

// [Vector4i] Axis methods
func TestGodotAxisMethods(t *testing.T) {
	vector := Vector4i.New(1, 2, 3, 4)
	gdtests.That(t, Vector4i.MaxAxis(vector), Vector4i.W)
	gdtests.That(t, Vector4i.MinAxis(vector), Vector4i.X)
	gdtests.That(t, Vector4i.Index(vector, Vector4i.MaxAxis(vector)), 4)
	gdtests.That(t, Vector4i.Index(vector, Vector4i.MinAxis(vector)), 1)
	vector.Y = 5 // vector[AXIS_Y] = 5
	gdtests.That(t, Vector4i.Index(vector, Vector4i.Y), 5)
}

// [Vector4i] Clamp method
func TestGodotClampMethod(t *testing.T) {
	vector := Vector4i.New(10, 10, 10, 10)
	gdtests.That(t, Vector4i.Clamp(Vector4i.New(-5, 5, 15, math.MaxInt32), Vector4i.XYZW{}, vector), Vector4i.New(0, 5, 10, 10))
	gdtests.That(t, Vector4i.Clamp(vector, Vector4i.New(0, 10, 15, -10), Vector4i.New(5, 10, 20, -5)), Vector4i.New(5, 10, 15, -5))
}

// [Vector4i] Length methods
func TestGodotLengthMethods(t *testing.T) {
	vector1 := Vector4i.New(10, 10, 10, 10)
	vector2 := Vector4i.New(20, 30, 40, 50)
	gdtests.That(t, Vector4i.LengthSquared(vector1), 400)
	approx(t, float64(Vector4i.Length(vector1)), 20)
	gdtests.That(t, Vector4i.LengthSquared(vector2), 5400)
	approx(t, float64(Vector4i.Length(vector2)), 73.4846922835)
	gdtests.That(t, Vector4i.DistanceSquared(vector1, vector2), 3000)
	approx(t, float64(Vector4i.Distance(vector1, vector2)), 54.772255750517)
}

// [Vector4i] Operators
func TestGodotOperators(t *testing.T) {
	vector1 := Vector4i.New(4, 5, 9, 2)
	vector2 := Vector4i.New(1, 2, 3, 4)
	gdtests.That(t, Vector4i.Neg(vector1), Vector4i.New(-4, -5, -9, -2))
	gdtests.That(t, Vector4i.Add(vector1, vector2), Vector4i.New(5, 7, 12, 6))
	gdtests.That(t, Vector4i.Sub(vector1, vector2), Vector4i.New(3, 3, 6, -2))
	gdtests.That(t, Vector4i.Mul(vector1, vector2), Vector4i.New(4, 10, 27, 8))
	gdtests.That(t, Vector4i.Div(vector1, vector2), Vector4i.New(4, 2, 3, 0))
	gdtests.That(t, Vector4i.MulX(vector1, 2), Vector4i.New(8, 10, 18, 4))
	gdtests.That(t, Vector4i.DivX(vector1, 2), Vector4i.New(2, 2, 4, 1))
	gdtests.That(t, Vector4.From(vector1), Vector4.New(4, 5, 9, 2))
	gdtests.That(t, Vector4.From(vector2), Vector4.New(1, 2, 3, 4))
	gdtests.That(t, Vector4i.From(Vector4.New(1.1, 2.9, 3.9, 100.5)), Vector4i.New(1, 2, 3, 100))
}

// [Vector3i] Other methods (sic: the C++ file names this case for Vector3i)
func TestGodotOtherMethods(t *testing.T) {
	vector := Vector4i.New(1, 3, -7, 13)
	gdtests.That(t, Vector4i.Min(vector, Vector4i.New(3, 2, 5, 8)), Vector4i.New(1, 2, -7, 8))
	gdtests.That(t, Vector4i.Max(vector, Vector4i.New(5, 2, 4, 8)), Vector4i.New(5, 3, 4, 13))
	gdtests.That(t, Vector4i.Snapped(vector, Vector4i.New(4, 2, 5, 8)), Vector4i.New(0, 4, -5, 16))
}

// [Vector4i] Abs and sign methods
func TestGodotAbsAndSignMethods(t *testing.T) {
	vector1 := Vector4i.New(1, 3, 5, 7)
	vector2 := Vector4i.New(1, -3, -5, 7)
	gdtests.That(t, Vector4i.Abs(vector1), vector1)
	gdtests.That(t, Vector4i.Abs(vector2), vector1)
	gdtests.That(t, Vector4i.Sign(vector1), Vector4i.New(1, 1, 1, 1))
	gdtests.That(t, Vector4i.Sign(vector2), Vector4i.New(1, -1, -1, 1))
}

// [Vector4i] Division and modulo by -1
func TestGodotDivisionAndModuloByMinusOne(t *testing.T) {
	overflowing := Vector4i.New(math.MinInt32, 0, 0, 0)
	minusOneV := Vector4i.New(-1, 1, 1, 1)
	gdtests.That(t, Vector4i.Div(overflowing, minusOneV), Vector4i.New(math.MinInt32, 0, 0, 0))
	gdtests.That(t, Vector4i.DivX(overflowing, -1), Vector4i.New(math.MinInt32, 0, 0, 0))
	gdtests.That(t, Vector4i.Mod(overflowing, minusOneV), Vector4i.New(0, 0, 0, 0))
	gdtests.That(t, Vector4i.ModX(overflowing, -1), Vector4i.New(0, 0, 0, 0))
	assigned := Vector4i.DivX(overflowing, -1) // assigned /= -1
	gdtests.That(t, assigned, Vector4i.New(math.MinInt32, 0, 0, 0))
	assigned = Vector4i.ModX(overflowing, -1) // assigned %= -1
	gdtests.That(t, assigned, Vector4i.New(0, 0, 0, 0))
	ordinary := Vector4i.New(10, -20, 30, -40)
	gdtests.That(t, Vector4i.DivX(ordinary, -1), Vector4i.New(-10, 20, -30, 40))
	gdtests.That(t, Vector4i.ModX(ordinary, -1), Vector4i.New(0, 0, 0, 0))
}
