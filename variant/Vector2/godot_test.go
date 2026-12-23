/**************************************************************************/
/*  test_vector2.cpp                                                      */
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

// Ported from Godot 4.8's tests: test_vector2.cpp

package Vector2_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Angle"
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

// [Vector2] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	var vectorEmpty Vector2.XY
	gdtests.That(t, vectorEmpty, Vector2.New(0.0, 0.0))
}

// [Vector2] Angle methods
func TestGodotAngleMethods(t *testing.T) {
	vectorX := Vector2.New(1, 0)
	vectorY := Vector2.New(0, 1)
	approx(t, float64(Vector2.AngleBetween(vectorX, vectorY)), math.Pi/2)
	approx(t, float64(Vector2.AngleBetween(vectorY, vectorX)), -math.Pi/2)
	approx(t, float64(Vector2.AngleToPoint(vectorX, vectorY)), math.Pi*3/4)
	approx(t, float64(Vector2.AngleToPoint(vectorY, vectorX)), -math.Pi/4)
}

// [Vector2] Axis methods
func TestGodotAxisMethods(t *testing.T) {
	vector := Vector2.New(1.2, 3.4)
	gdtests.That(t, Vector2.MaxAxis(vector), Vector2.Y)
	gdtests.That(t, Vector2.MinAxis(vector), Vector2.X)
	gdtests.That(t, Vector2.Index(vector, Vector2.MinAxis(vector)), Float.X(1.2))
	vector.Y = 3.7 // vector[AXIS_Y] = 3.7
	gdtests.That(t, Vector2.Index(vector, Vector2.Y), Float.X(3.7))
}

// [Vector2] Interpolation methods
func TestGodotInterpolationMethods(t *testing.T) {
	vector1 := Vector2.New(1, 2)
	vector2 := Vector2.New(4, 5)
	gdtests.That(t, Vector2.Lerp(vector1, vector2, 0.5), Vector2.New(2.5, 3.5))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Lerp(vector1, vector2, 1.0/3.0), Vector2.New(2, 3)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slerp(Vector2.Normalized(vector1), Vector2.Normalized(vector2), Angle.Radians(0.5)), Vector2.New(0.538953602313995361, 0.84233558177947998)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slerp(Vector2.Normalized(vector1), Vector2.Normalized(vector2), Angle.Radians(1.0/3.0)), Vector2.New(0.508990883827209473, 0.860771894454956055)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slerp(Vector2.New(5, 0), Vector2.New(0, 5), Angle.Radians(0.5)), Vector2.MulX(Vector2.New(5, 5), Float.X(math.Sqrt(0.5)))), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slerp(Vector2.New(1, 1), Vector2.New(2, 2), Angle.Radians(0.5)), Vector2.New(1.5, 1.5)), true)
	gdtests.That(t, Vector2.Slerp(Vector2.XY{}, Vector2.XY{}, Angle.Radians(0.5)), Vector2.XY{})
	gdtests.That(t, Vector2.Slerp(Vector2.XY{}, Vector2.New(1, 1), Angle.Radians(0.5)), Vector2.New(0.5, 0.5))
	gdtests.That(t, Vector2.Slerp(Vector2.New(1, 1), Vector2.XY{}, Angle.Radians(0.5)), Vector2.New(0.5, 0.5))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slerp(Vector2.New(4, 6), Vector2.New(8, 10), Angle.Radians(0.5)), Vector2.New(5.9076470794008017626, 8.07918879020090480697)), true)
	approx(t, float64(Vector2.Length(Vector2.Slerp(vector1, vector2, Angle.Radians(0.5)))), 4.31959610746631919)
	approx(t, float64(Vector2.AngleBetween(vector1, Vector2.Slerp(vector1, vector2, Angle.Radians(0.5))))*2, float64(Vector2.AngleBetween(vector1, vector2)))
	gdtests.That(t, Vector2.CubicInterpolate(vector1, vector2, Vector2.XY{}, Vector2.New(7, 7), 0.5), Vector2.New(2.375, 3.5))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.CubicInterpolate(vector1, vector2, Vector2.XY{}, Vector2.New(7, 7), 1.0/3.0), Vector2.New(1.851851940155029297, 2.962963104248046875)), true)
	gdtests.That(t, Vector2.Move(Vector2.New(1, 0), Vector2.New(10, 0), 3.0), Vector2.New(4, 0))
}

// [Vector2] Length methods
func TestGodotLengthMethods(t *testing.T) {
	vector1 := Vector2.New(10, 10)
	vector2 := Vector2.New(20, 30)
	gdtests.That(t, Vector2.LengthSquared(vector1), Float.X(200))
	approx(t, float64(Vector2.Length(vector1)), 10*math.Sqrt2)
	gdtests.That(t, Vector2.LengthSquared(vector2), Float.X(1300))
	approx(t, float64(Vector2.Length(vector2)), 36.05551275463989293119)
	gdtests.That(t, Vector2.DistanceSquared(vector1, vector2), Float.X(500))
	approx(t, float64(Vector2.Distance(vector1, vector2)), 22.36067977499789696409)
}

// [Vector2] Limiting methods
func TestGodotLimitingMethods(t *testing.T) {
	vector := Vector2.New(10, 10)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.LengthLimited(vector, 1.0), Vector2.New(math.Sqrt(0.5), math.Sqrt(0.5))), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.LengthLimited(vector, 5.0), Vector2.MulX(Vector2.New(math.Sqrt(0.5), math.Sqrt(0.5)), 5)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Clamp(Vector2.New(-5, 15), Vector2.XY{}, vector), Vector2.New(0, 10)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Clamp(vector, Vector2.New(0, 15), Vector2.New(5, 20)), Vector2.New(5, 15)), true)
}

// [Vector2] Normalization methods
func TestGodotNormalizationMethods(t *testing.T) {
	gdtests.That(t, Vector2.IsNormalized(Vector2.New(1, 0)), true)
	gdtests.That(t, Vector2.IsNormalized(Vector2.New(1, 1)), false)
	gdtests.That(t, Vector2.Normalized(Vector2.New(1, 0)), Vector2.New(1, 0))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Normalized(Vector2.New(1, 1)), Vector2.New(math.Sqrt(0.5), math.Sqrt(0.5))), true)
	vector := Vector2.Normalized(Vector2.New(3.2, -5.4)) // normalize()
	gdtests.That(t, vector, Vector2.Normalized(Vector2.New(3.2, -5.4)))
	gdtests.That(t, Vector2.IsApproximatelyEqual(vector, Vector2.New(0.509802390301732898898, -0.860291533634174266891)), true)
}

// [Vector2] Operators
func TestGodotOperators(t *testing.T) {
	decimal1 := Vector2.New(2.3, 4.9)
	decimal2 := Vector2.New(1.2, 3.4)
	power1 := Vector2.New(0.75, 1.5)
	power2 := Vector2.New(0.5, 0.125)
	int1 := Vector2.New(4, 5)
	int2 := Vector2.New(1, 2)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Add(decimal1, decimal2), Vector2.New(3.5, 8.3)), true)
	gdtests.That(t, Vector2.Add(power1, power2), Vector2.New(1.25, 1.625))
	gdtests.That(t, Vector2.Add(int1, int2), Vector2.New(5, 7))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Sub(decimal1, decimal2), Vector2.New(1.1, 1.5)), true)
	gdtests.That(t, Vector2.Sub(power1, power2), Vector2.New(0.25, 1.375))
	gdtests.That(t, Vector2.Sub(int1, int2), Vector2.New(3, 3))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Mul(decimal1, decimal2), Vector2.New(2.76, 16.66)), true)
	gdtests.That(t, Vector2.Mul(power1, power2), Vector2.New(0.375, 0.1875))
	gdtests.That(t, Vector2.Mul(int1, int2), Vector2.New(4, 10))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Div(decimal1, decimal2), Vector2.New(1.91666666666666666, 1.44117647058823529)), true)
	gdtests.That(t, Vector2.Div(power1, power2), Vector2.New(1.5, 12.0))
	gdtests.That(t, Vector2.Div(int1, int2), Vector2.New(4, 2.5))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.MulX(decimal1, 2), Vector2.New(4.6, 9.8)), true)
	gdtests.That(t, Vector2.MulX(power1, 2), Vector2.New(1.5, 3))
	gdtests.That(t, Vector2.MulX(int1, 2), Vector2.New(8, 10))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.DivX(decimal1, 2), Vector2.New(1.15, 2.45)), true)
	gdtests.That(t, Vector2.DivX(power1, 2), Vector2.New(0.375, 0.75))
	gdtests.That(t, Vector2.DivX(int1, 2), Vector2.New(2, 2.5))
	gdtests.That(t, Vector2i.From(decimal1), Vector2i.New(2, 4))
	gdtests.That(t, Vector2i.From(decimal2), Vector2i.New(1, 3))
	gdtests.That(t, Vector2.From(Vector2i.New(1, 2)), Vector2.New(1, 2))
	// Omitted: String casts ((String)decimal1 etc., 4 checks incl. PI/TAU) — no Go equivalent for Vector2's String conversion.
}

// [Vector2] Other methods
func TestGodotOtherMethods(t *testing.T) {
	vector := Vector2.New(1.2, 3.4)
	approx(t, float64(Vector2.Aspect(vector)), 1.2/3.4)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Direction(vector, Vector2.XY{}), Vector2.Neg(Vector2.Normalized(vector))), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Direction(Vector2.New(1, 1), Vector2.New(2, 2)), Vector2.New(math.Sqrt(0.5), math.Sqrt(0.5))), true)
	// Omitted: vector.inverse() — no Go equivalent in variant/Vector2.
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Posmod(vector, 2.0), Vector2.New(1.2, 1.4)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Posmod(Vector2.Neg(vector), 2.0), Vector2.New(0.8, 0.6)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.PosmodVector(vector, Vector2.New(1, 2)), Vector2.New(0.2, 1.4)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.PosmodVector(Vector2.Neg(vector), Vector2.New(2, 3)), Vector2.New(0.8, 2.6)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Rotated(vector, Angle.Radians(2*math.Pi)), vector), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Rotated(vector, Angle.Radians(math.Pi/2)), Vector2.New(-3.4, 1.2)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Rotated(vector, Angle.Radians(2*math.Pi/3)), Vector2.New(-3.544486372867091398996, -0.660769515458673623883)), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Rotated(vector, Angle.Radians(math.Pi)), Vector2.Rotated(vector, Angle.Radians(-math.Pi))), true)
	gdtests.That(t, Vector2.Snapped(vector, Vector2.New(1, 1)), Vector2.New(1, 3))
	gdtests.That(t, Vector2.Snapped(Vector2.New(3.4, 5.6), Vector2.New(1, 1)), Vector2.New(3, 6))
	gdtests.That(t, Vector2.Snapped(vector, Vector2.New(0.25, 0.25)), Vector2.New(1.25, 3.5))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.New(1.2, 2.5), Vector2.Min(vector, Vector2.New(3.0, 2.5))), true)
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.New(5.3, 3.4), Vector2.Max(vector, Vector2.New(5.3, 2.0))), true)
}

// [Vector2] Plane methods
func TestGodotPlaneMethods(t *testing.T) {
	vector := Vector2.New(1.2, 3.4)
	vectorY := Vector2.New(0, 1)
	vectorNormal := Vector2.New(0.95879811270838721622267, 0.2840883296913739899919)
	gdtests.That(t, Vector2.Bounce(vector, vectorY), Vector2.New(1.2, -3.4))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Bounce(vector, vectorNormal), Vector2.New(-2.85851197982345523329, 2.197477931904161412358)), true)
	gdtests.That(t, Vector2.Reflect(vector, vectorY), Vector2.New(-1.2, 3.4))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Reflect(vector, vectorNormal), Vector2.New(2.85851197982345523329, -2.197477931904161412358)), true)
	gdtests.That(t, Vector2.Project(vector, vectorY), Vector2.New(0, 3.4))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Project(vector, vectorNormal), Vector2.New(2.0292559899117276166, 0.60126103404791929382)), true)
	// Omitted: vector_normal.plane_project(99.1, vector) — no Go equivalent.
	gdtests.That(t, Vector2.Slide(vector, vectorY), Vector2.New(1.2, 0))
	gdtests.That(t, Vector2.IsApproximatelyEqual(Vector2.Slide(vector, vectorNormal), Vector2.New(-0.8292559899117276166456, 2.798738965952080706179)), true)
	// Omitted: MATH_CHECKS-only bounce/reflect/slide with non-normalized normal (3 checks) — Go has no such engine guard.
}

// [Vector2] Rounding methods
func TestGodotRoundingMethods(t *testing.T) {
	vector1 := Vector2.New(1.2, 5.6)
	vector2 := Vector2.New(1.2, -5.6)
	gdtests.That(t, Vector2.Abs(vector1), vector1)
	gdtests.That(t, Vector2.Abs(vector2), vector1)
	gdtests.That(t, Vector2.Ceil(vector1), Vector2.New(2, 6))
	gdtests.That(t, Vector2.Ceil(vector2), Vector2.New(2, -5))
	gdtests.That(t, Vector2.Floor(vector1), Vector2.New(1, 5))
	gdtests.That(t, Vector2.Floor(vector2), Vector2.New(1, -6))
	gdtests.That(t, Vector2.Round(vector1), Vector2.New(1, 6))
	gdtests.That(t, Vector2.Round(vector2), Vector2.New(1, -6))
	gdtests.That(t, Vector2.Sign(vector1), Vector2.New(1, 1))
	gdtests.That(t, Vector2.Sign(vector2), Vector2.New(1, -1))
}

// [Vector2] Linear algebra methods
func TestGodotLinearAlgebraMethods(t *testing.T) {
	vectorX := Vector2.New(1, 0)
	vectorY := Vector2.New(0, 1)
	a := Vector2.New(3.5, 8.5)
	b := Vector2.New(5.2, 4.6)
	gdtests.That(t, Vector2.Cross(vectorX, vectorY), Float.X(1))
	gdtests.That(t, Vector2.Cross(vectorY, vectorX), Float.X(-1))
	approx(t, float64(Vector2.Cross(a, b)), -28.1)
	approx(t, float64(Vector2.Cross(Vector2.New(-a.X, a.Y), Vector2.New(b.X, -b.Y))), -28.1)
	gdtests.That(t, Vector2.Dot(vectorX, vectorY), Float.X(0))
	gdtests.That(t, Vector2.Dot(vectorX, vectorX), Float.X(1))
	gdtests.That(t, Vector2.Dot(Vector2.MulX(vectorX, 10), Vector2.MulX(vectorX, 10)), Float.X(100))
	approx(t, float64(Vector2.Dot(a, b)), 57.3)
	approx(t, float64(Vector2.Dot(Vector2.New(-a.X, a.Y), Vector2.New(b.X, -b.Y))), -57.3)
}

// [Vector2] Finite number checks
func TestGodotFiniteNumberChecks(t *testing.T) {
	gdtests.That(t, Vector2.IsFinite(Vector2.New(0, 1)), true)
	for _, x := range []Float.X{Float.X(math.NaN()), Float.Inf, Float.X(math.Inf(-1))} {
		gdtests.That(t, Vector2.IsFinite(Vector2.New(x, 1)), false)
		gdtests.That(t, Vector2.IsFinite(Vector2.New(0, x)), false)
	}
	for _, x := range []Float.X{Float.X(math.NaN()), Float.Inf, Float.X(math.Inf(-1))} {
		for _, y := range []Float.X{Float.X(math.NaN()), Float.Inf, Float.X(math.Inf(-1))} {
			gdtests.That(t, Vector2.IsFinite(Vector2.New(x, y)), false)
		}
	}
}
