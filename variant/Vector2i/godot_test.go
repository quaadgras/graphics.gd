/**************************************************************************/
/*  test_vector2i.cpp                                                     */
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

// Ported from Godot 4.8's tests: test_vector2i.cpp

package Vector2i_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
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

// [Vector2i] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	var vectorEmpty Vector2i.XY
	gdtests.That(t, vectorEmpty, Vector2i.New(0, 0))
}

// [Vector2i] Axis methods
func TestGodotAxisMethods(t *testing.T) {
	vector := Vector2i.New(2, 3)
	gdtests.That(t, Vector2i.MaxAxis(vector), Vector2i.Y)
	gdtests.That(t, Vector2i.MinAxis(vector), Vector2i.X)
	gdtests.That(t, Vector2i.Index(vector, Vector2i.MinAxis(vector)), 2)
	vector.Y = 5 // vector[AXIS_Y] = 5
	gdtests.That(t, Vector2i.Index(vector, Vector2i.Y), 5)
}

// [Vector2i] Clamp method
func TestGodotClampMethod(t *testing.T) {
	vector := Vector2i.New(10, 10)
	gdtests.That(t, Vector2i.Clamp(Vector2i.New(-5, 15), Vector2i.XY{}, vector), Vector2i.New(0, 10))
	gdtests.That(t, Vector2i.Clamp(vector, Vector2i.New(0, 15), Vector2i.New(5, 20)), Vector2i.New(5, 15))
}

// [Vector2i] Length methods
func TestGodotLengthMethods(t *testing.T) {
	vector1 := Vector2i.New(10, 10)
	vector2 := Vector2i.New(20, 30)
	gdtests.That(t, Vector2i.LengthSquared(vector1), Float.X(200))
	approx(t, float64(Vector2i.Length(vector1)), 10*math.Sqrt2)
	gdtests.That(t, Vector2i.LengthSquared(vector2), Float.X(1300))
	approx(t, float64(Vector2i.Length(vector2)), 36.05551275463989293119)
	gdtests.That(t, Vector2i.DistanceSquared(vector1, vector2), 500)
	approx(t, float64(Vector2i.Distance(vector1, vector2)), 22.36067977499789696409)
}

// [Vector2i] Operators
func TestGodotOperators(t *testing.T) {
	vector1 := Vector2i.New(5, 9)
	vector2 := Vector2i.New(2, 3)
	gdtests.That(t, Vector2i.Add(vector1, vector2), Vector2i.New(7, 12))
	gdtests.That(t, Vector2i.Sub(vector1, vector2), Vector2i.New(3, 6))
	gdtests.That(t, Vector2i.Mul(vector1, vector2), Vector2i.New(10, 27))
	gdtests.That(t, Vector2i.Div(vector1, vector2), Vector2i.New(2, 3))
	gdtests.That(t, Vector2i.MulX(vector1, 2), Vector2i.New(10, 18))
	gdtests.That(t, Vector2i.DivX(vector1, 2), Vector2i.New(2, 4))
	gdtests.That(t, Vector2.From(vector1), Vector2.New(5, 9))
	gdtests.That(t, Vector2.From(vector2), Vector2.New(2, 3))
	gdtests.That(t, Vector2i.From(Vector2.New(1.1, 2.9)), Vector2i.New(1, 2))
}

// [Vector2i] Other methods
func TestGodotOtherMethods(t *testing.T) {
	vector := Vector2i.New(1, 3)
	approx(t, float64(Vector2i.Aspect(vector)), 1.0/3.0)
	gdtests.That(t, Vector2i.Min(vector, Vector2i.New(3, 2)), Vector2i.New(1, 2))
	gdtests.That(t, Vector2i.Max(vector, Vector2i.New(5, 2)), Vector2i.New(5, 3))
	gdtests.That(t, Vector2i.Snapped(vector, Vector2i.New(4, 2)), Vector2i.New(0, 4))
}

// [Vector2i] Abs and sign methods
func TestGodotAbsAndSignMethods(t *testing.T) {
	vector1 := Vector2i.New(1, 3)
	vector2 := Vector2i.New(1, -3)
	gdtests.That(t, Vector2i.Abs(vector1), vector1)
	gdtests.That(t, Vector2i.Abs(vector2), vector1)
	gdtests.That(t, Vector2i.Sign(vector1), Vector2i.New(1, 1))
	gdtests.That(t, Vector2i.Sign(vector2), Vector2i.New(1, -1))
}

// [Vector2i] Division and modulo by -1
func TestGodotDivisionAndModuloByMinusOne(t *testing.T) {
	overflowing := Vector2i.New(math.MinInt32, 0)
	minusOneV := Vector2i.New(-1, 1)
	gdtests.That(t, Vector2i.Div(overflowing, minusOneV), Vector2i.New(math.MinInt32, 0))
	gdtests.That(t, Vector2i.DivX(overflowing, -1), Vector2i.New(math.MinInt32, 0))
	gdtests.That(t, Vector2i.Mod(overflowing, minusOneV), Vector2i.New(0, 0))
	gdtests.That(t, Vector2i.ModX(overflowing, -1), Vector2i.New(0, 0))
	assigned := Vector2i.DivX(overflowing, -1) // assigned /= -1
	gdtests.That(t, assigned, Vector2i.New(math.MinInt32, 0))
	assigned = Vector2i.ModX(overflowing, -1) // assigned %= -1
	gdtests.That(t, assigned, Vector2i.New(0, 0))
	ordinary := Vector2i.New(10, -20)
	gdtests.That(t, Vector2i.DivX(ordinary, -1), Vector2i.New(-10, 20))
	gdtests.That(t, Vector2i.ModX(ordinary, -1), Vector2i.New(0, 0))
}
