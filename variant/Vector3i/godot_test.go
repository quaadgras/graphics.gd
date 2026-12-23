/**************************************************************************/
/*  test_vector3i.cpp                                                     */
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

// Ported from Godot 4.8's tests: test_vector3i.cpp

package Vector3i_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector3i"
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

// [Vector3i] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	var vectorEmpty Vector3i.XYZ
	gdtests.That(t, vectorEmpty, Vector3i.New(0, 0, 0))
}

// [Vector3i] Axis methods
func TestGodotAxisMethods(t *testing.T) {
	vector := Vector3i.New(1, 2, 3)
	gdtests.That(t, Vector3i.MaxAxis(vector), Vector3i.Z)
	gdtests.That(t, Vector3i.MinAxis(vector), Vector3i.X)
	gdtests.That(t, Vector3i.Index(vector, Vector3i.MaxAxis(vector)), 3)
	gdtests.That(t, Vector3i.Index(vector, Vector3i.MinAxis(vector)), 1)
	vector.Y = 5 // vector[AXIS_Y] = 5
	gdtests.That(t, Vector3i.Index(vector, Vector3i.Y), 5)
}

// [Vector3i] Clamp method
func TestGodotClampMethod(t *testing.T) {
	vector := Vector3i.New(10, 10, 10)
	gdtests.That(t, Vector3i.Clamp(Vector3i.New(-5, 5, 15), Vector3i.XYZ{}, vector), Vector3i.New(0, 5, 10))
	gdtests.That(t, Vector3i.Clamp(vector, Vector3i.New(0, 10, 15), Vector3i.New(5, 10, 20)), Vector3i.New(5, 10, 15))
}

// [Vector3i] Length methods
func TestGodotLengthMethods(t *testing.T) {
	vector1 := Vector3i.New(10, 10, 10)
	vector2 := Vector3i.New(20, 30, 40)
	gdtests.That(t, Vector3i.LengthSquared(vector1), 300)
	approx(t, float64(Vector3i.Length(vector1)), 10*math.Sqrt(3))
	gdtests.That(t, Vector3i.LengthSquared(vector2), 2900)
	approx(t, float64(Vector3i.Length(vector2)), 53.8516480713450403125)
	gdtests.That(t, Vector3i.DistanceSquared(vector1, vector2), 1400)
	approx(t, float64(Vector3i.Distance(vector1, vector2)), 37.41657386773941385584)
}

// [Vector3i] Operators
func TestGodotOperators(t *testing.T) {
	vector1 := Vector3i.New(4, 5, 9)
	vector2 := Vector3i.New(1, 2, 3)
	gdtests.That(t, Vector3i.Add(vector1, vector2), Vector3i.New(5, 7, 12))
	gdtests.That(t, Vector3i.Sub(vector1, vector2), Vector3i.New(3, 3, 6))
	gdtests.That(t, Vector3i.Mul(vector1, vector2), Vector3i.New(4, 10, 27))
	gdtests.That(t, Vector3i.Div(vector1, vector2), Vector3i.New(4, 2, 3))
	gdtests.That(t, Vector3i.MulX(vector1, 2), Vector3i.New(8, 10, 18))
	gdtests.That(t, Vector3i.DivX(vector1, 2), Vector3i.New(2, 2, 4))
	gdtests.That(t, Vector3.From(vector1), Vector3.New(4, 5, 9))
	gdtests.That(t, Vector3.From(vector2), Vector3.New(1, 2, 3))
	gdtests.That(t, Vector3i.From(Vector3.New(1.1, 2.9, 3.9)), Vector3i.New(1, 2, 3))
}

// [Vector3i] Other methods
func TestGodotOtherMethods(t *testing.T) {
	vector := Vector3i.New(1, 3, -7)
	gdtests.That(t, Vector3i.Min(vector, Vector3i.New(3, 2, 5)), Vector3i.New(1, 2, -7))
	gdtests.That(t, Vector3i.Max(vector, Vector3i.New(5, 2, 4)), Vector3i.New(5, 3, 4))
	gdtests.That(t, Vector3i.Snapped(vector, Vector3i.New(4, 2, 5)), Vector3i.New(0, 4, -5))
}

// [Vector3i] Abs and sign methods
func TestGodotAbsAndSignMethods(t *testing.T) {
	vector1 := Vector3i.New(1, 3, 5)
	vector2 := Vector3i.New(1, -3, -5)
	gdtests.That(t, Vector3i.Abs(vector1), vector1)
	gdtests.That(t, Vector3i.Abs(vector2), vector1)
	gdtests.That(t, Vector3i.Sign(vector1), Vector3i.New(1, 1, 1))
	gdtests.That(t, Vector3i.Sign(vector2), Vector3i.New(1, -1, -1))
}

// [Vector3i] Division and modulo by -1
func TestGodotDivisionAndModuloByMinusOne(t *testing.T) {
	overflowing := Vector3i.New(math.MinInt32, 0, 0)
	minusOneV := Vector3i.New(-1, 1, 1)
	gdtests.That(t, Vector3i.Div(overflowing, minusOneV), Vector3i.New(math.MinInt32, 0, 0))
	gdtests.That(t, Vector3i.DivX(overflowing, -1), Vector3i.New(math.MinInt32, 0, 0))
	gdtests.That(t, Vector3i.Mod(overflowing, minusOneV), Vector3i.New(0, 0, 0))
	gdtests.That(t, Vector3i.ModX(overflowing, -1), Vector3i.New(0, 0, 0))
	assigned := Vector3i.DivX(overflowing, -1) // assigned /= -1
	gdtests.That(t, assigned, Vector3i.New(math.MinInt32, 0, 0))
	assigned = Vector3i.ModX(overflowing, -1) // assigned %= -1
	gdtests.That(t, assigned, Vector3i.New(0, 0, 0))
	ordinary := Vector3i.New(10, -20, 30)
	gdtests.That(t, Vector3i.DivX(ordinary, -1), Vector3i.New(-10, 20, -30))
	gdtests.That(t, Vector3i.ModX(ordinary, -1), Vector3i.New(0, 0, 0))
}
