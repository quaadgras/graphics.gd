/**************************************************************************/
/*  test_vector3.cpp                                                      */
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

// Ported from Godot 4.8's tests: test_vector3.cpp

package Vector3_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Float"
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

// [Vector3] Constructor methods
func TestGodotConstructorMethods(t *testing.T) {
	var vectorEmpty Vector3.XYZ
	gdtests.That(t, vectorEmpty, Vector3.New(0.0, 0.0, 0.0))
}

// [Vector3] Angle methods
func TestGodotAngleMethods(t *testing.T) {
	vectorX := Vector3.New(1, 0, 0)
	vectorY := Vector3.New(0, 1, 0)
	vectorYZ := Vector3.New(0, 1, 1)
	approx(t, float64(Vector3.AngleBetween(vectorX, vectorY)), math.Pi/2)
	approx(t, float64(Vector3.AngleBetween(vectorX, vectorYZ)), math.Pi/2)
	approx(t, float64(Vector3.AngleBetween(vectorYZ, vectorX)), math.Pi/2)
	approx(t, float64(Vector3.AngleBetween(vectorY, vectorYZ)), math.Pi/4)
	approx(t, float64(Vector3.SignedAngle(vectorX, vectorY, vectorY)), math.Pi/2)
	approx(t, float64(Vector3.SignedAngle(vectorX, vectorYZ, vectorY)), -math.Pi/2)
	approx(t, float64(Vector3.SignedAngle(vectorYZ, vectorX, vectorY)), math.Pi/2)
}

// [Vector3] Axis methods
func TestGodotAxisMethods(t *testing.T) {
	vector := Vector3.New(1.2, 3.4, 5.6)
	gdtests.That(t, Vector3.MaxAxis(vector), Vector3.Z)
	gdtests.That(t, Vector3.MinAxis(vector), Vector3.X)
	gdtests.That(t, Vector3.Index(vector, Vector3.MaxAxis(vector)), Float.X(5.6))
	gdtests.That(t, Vector3.Index(vector, Vector3.MinAxis(vector)), Float.X(1.2))
	vector.Y = 3.7 // vector[AXIS_Y] = 3.7
	gdtests.That(t, Vector3.Index(vector, Vector3.Y), Float.X(3.7))
}

// [Vector3] Interpolation methods
func TestGodotInterpolationMethods(t *testing.T) {
	vector1 := Vector3.New(1, 2, 3)
	vector2 := Vector3.New(4, 5, 6)
	gdtests.That(t, Vector3.Lerp(vector1, vector2, 0.5), Vector3.New(2.5, 3.5, 4.5))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Lerp(vector1, vector2, 1.0/3.0), Vector3.New(2, 3, 4)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slerp(Vector3.Normalized(vector1), Vector3.Normalized(vector2), 0.5), Vector3.New(0.363866806030273438, 0.555698215961456299, 0.747529566287994385)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slerp(Vector3.Normalized(vector1), Vector3.Normalized(vector2), 1.0/3.0), Vector3.New(0.332119762897491455, 0.549413740634918213, 0.766707837581634521)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slerp(Vector3.New(5, 0, 0), Vector3.New(0, 3, 4), 0.5), Vector3.New(3.535533905029296875, 2.121320486068725586, 2.828427314758300781)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slerp(Vector3.New(1, 1, 1), Vector3.New(2, 2, 2), 0.5), Vector3.New(1.5, 1.5, 1.5)), true)
	gdtests.That(t, Vector3.Slerp(Vector3.XYZ{}, Vector3.XYZ{}, 0.5), Vector3.XYZ{})
	gdtests.That(t, Vector3.Slerp(Vector3.XYZ{}, Vector3.New(1, 1, 1), 0.5), Vector3.New(0.5, 0.5, 0.5))
	gdtests.That(t, Vector3.Slerp(Vector3.New(1, 1, 1), Vector3.XYZ{}, 0.5), Vector3.New(0.5, 0.5, 0.5))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slerp(Vector3.New(4, 6, 2), Vector3.New(8, 10, 3), 0.5), Vector3.New(5.90194219811429941053, 8.06758688849378394534, 2.558307894718317120038)), true)
	approx(t, float64(Vector3.Length(Vector3.Slerp(vector1, vector2, 0.5))), 6.25831088708303172)
	approx(t, float64(Vector3.AngleBetween(vector1, Vector3.Slerp(vector1, vector2, 0.5)))*2, float64(Vector3.AngleBetween(vector1, vector2)))
	gdtests.That(t, Vector3.CubicInterpolate(vector1, vector2, Vector3.XYZ{}, Vector3.New(7, 7, 7), 0.5), Vector3.New(2.375, 3.5, 4.625))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.CubicInterpolate(vector1, vector2, Vector3.XYZ{}, Vector3.New(7, 7, 7), 1.0/3.0), Vector3.New(1.851851940155029297, 2.962963104248046875, 4.074074268341064453)), true)
	gdtests.That(t, Vector3.Move(Vector3.New(1, 0, 0), Vector3.New(10, 0, 0), 3.0), Vector3.New(4, 0, 0))
}

// [Vector3] Length methods
func TestGodotLengthMethods(t *testing.T) {
	vector1 := Vector3.New(10, 10, 10)
	vector2 := Vector3.New(20, 30, 40)
	gdtests.That(t, Vector3.LengthSquared(vector1), Float.X(300))
	approx(t, float64(Vector3.Length(vector1)), 10*math.Sqrt(3))
	gdtests.That(t, Vector3.LengthSquared(vector2), Float.X(2900))
	approx(t, float64(Vector3.Length(vector2)), 53.8516480713450403125)
	gdtests.That(t, Vector3.DistanceSquared(vector1, vector2), Float.X(1400))
	approx(t, float64(Vector3.Distance(vector1, vector2)), 37.41657386773941385584)
}

// [Vector3] Limiting methods
func TestGodotLimitingMethods(t *testing.T) {
	vector := Vector3.New(10, 10, 10)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.LengthLimited(vector, 1.0), Vector3.New(1/math.Sqrt(3), 1/math.Sqrt(3), 1/math.Sqrt(3))), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.LengthLimited(vector, 5.0), Vector3.MulX(Vector3.New(1/math.Sqrt(3), 1/math.Sqrt(3), 1/math.Sqrt(3)), 5)), true)
	gdtests.That(t, Vector3.Clamp(Vector3.New(-5, 5, 15), Vector3.XYZ{}, vector), Vector3.New(0, 5, 10))
	gdtests.That(t, Vector3.Clamp(vector, Vector3.New(0, 10, 15), Vector3.New(5, 10, 20)), Vector3.New(5, 10, 15))
}

// [Vector3] Normalization methods
func TestGodotNormalizationMethods(t *testing.T) {
	gdtests.That(t, Vector3.IsNormalized(Vector3.New(1, 0, 0)), true)
	gdtests.That(t, Vector3.IsNormalized(Vector3.New(1, 1, 1)), false)
	gdtests.That(t, Vector3.Normalized(Vector3.New(1, 0, 0)), Vector3.New(1, 0, 0))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Normalized(Vector3.New(1, 1, 0)), Vector3.New(math.Sqrt(0.5), math.Sqrt(0.5), 0)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Normalized(Vector3.New(1, 1, 1)), Vector3.New(1/math.Sqrt(3), 1/math.Sqrt(3), 1/math.Sqrt(3))), true)
	vector := Vector3.Normalized(Vector3.New(3.2, -5.4, 6)) // normalize()
	gdtests.That(t, vector, Vector3.Normalized(Vector3.New(3.2, -5.4, 6)))
	gdtests.That(t, Vector3.IsApproximatelyEqual(vector, Vector3.New(0.368522751763902980457, -0.621882143601586279522, 0.6909801595573180883585)), true)
}

// [Vector3] Operators
func TestGodotOperators(t *testing.T) {
	decimal1 := Vector3.New(2.3, 4.9, 7.8)
	decimal2 := Vector3.New(1.2, 3.4, 5.6)
	power1 := Vector3.New(0.75, 1.5, 0.625)
	power2 := Vector3.New(0.5, 0.125, 0.25)
	int1 := Vector3.New(4, 5, 9)
	int2 := Vector3.New(1, 2, 3)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Add(decimal1, decimal2), Vector3.New(3.5, 8.3, 13.4)), true)
	gdtests.That(t, Vector3.Add(power1, power2), Vector3.New(1.25, 1.625, 0.875))
	gdtests.That(t, Vector3.Add(int1, int2), Vector3.New(5, 7, 12))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Sub(decimal1, decimal2), Vector3.New(1.1, 1.5, 2.2)), true)
	gdtests.That(t, Vector3.Sub(power1, power2), Vector3.New(0.25, 1.375, 0.375))
	gdtests.That(t, Vector3.Sub(int1, int2), Vector3.New(3, 3, 6))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Mul(decimal1, decimal2), Vector3.New(2.76, 16.66, 43.68)), true)
	gdtests.That(t, Vector3.Mul(power1, power2), Vector3.New(0.375, 0.1875, 0.15625))
	gdtests.That(t, Vector3.Mul(int1, int2), Vector3.New(4, 10, 27))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Div(decimal1, decimal2), Vector3.New(1.91666666666666666, 1.44117647058823529, 1.39285714285714286)), true)
	gdtests.That(t, Vector3.Div(power1, power2), Vector3.New(1.5, 12.0, 2.5))
	gdtests.That(t, Vector3.Div(int1, int2), Vector3.New(4, 2.5, 3))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.MulX(decimal1, 2), Vector3.New(4.6, 9.8, 15.6)), true)
	gdtests.That(t, Vector3.MulX(power1, 2), Vector3.New(1.5, 3, 1.25))
	gdtests.That(t, Vector3.MulX(int1, 2), Vector3.New(8, 10, 18))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.DivX(decimal1, 2), Vector3.New(1.15, 2.45, 3.9)), true)
	gdtests.That(t, Vector3.DivX(power1, 2), Vector3.New(0.375, 0.75, 0.3125))
	gdtests.That(t, Vector3.DivX(int1, 2), Vector3.New(2, 2.5, 4.5))
	gdtests.That(t, Vector3i.From(decimal1), Vector3i.New(2, 4, 7))
	gdtests.That(t, Vector3i.From(decimal2), Vector3i.New(1, 3, 5))
	gdtests.That(t, Vector3.From(Vector3i.New(1, 2, 3)), Vector3.New(1, 2, 3))
	// Omitted: String casts ((String)decimal1 == "(2.3, 4.9, 7.8)" etc., 4 check sites incl. E/SQRT2/SQRT3 float+double branches) — no Go equivalent for Vector3's String conversion.
}

// [Vector3] Other methods
func TestGodotOtherMethods(t *testing.T) {
	vector := Vector3.New(1.2, 3.4, 5.6)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Direction(vector, Vector3.XYZ{}), Vector3.Neg(Vector3.Normalized(vector))), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Direction(Vector3.New(1, 1, 1), Vector3.New(2, 2, 2)), Vector3.New(1/math.Sqrt(3), 1/math.Sqrt(3), 1/math.Sqrt(3))), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Inverse(vector), Vector3.New(1/1.2, 1/3.4, 1/5.6)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Posmodf(vector, 2.0), Vector3.New(1.2, 1.4, 1.6)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Posmodf(Vector3.Neg(vector), 2.0), Vector3.New(0.8, 0.6, 0.4)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Posmod(vector, Vector3.New(1, 2, 3)), Vector3.New(0.2, 1.4, 2.6)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Posmod(Vector3.Neg(vector), Vector3.New(2, 3, 4)), Vector3.New(0.8, 2.6, 2.4)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Rotated(vector, Vector3.New(0, 1, 0), Angle.Radians(2*math.Pi)), vector), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Rotated(vector, Vector3.New(0, 1, 0), Angle.Radians(math.Pi/2)), Vector3.New(5.6, 3.4, -1.2)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Rotated(vector, Vector3.New(1, 0, 0), Angle.Radians(2*math.Pi/3)), Vector3.New(1.2, -6.54974226119285642, 0.1444863728670914)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Rotated(vector, Vector3.New(0, 0, 1), Angle.Radians(math.Pi)), Vector3.Rotated(vector, Vector3.New(0, 0, 1), Angle.Radians(-math.Pi))), true)
	gdtests.That(t, Vector3.Snapped(vector, Vector3.New(1, 1, 1)), Vector3.New(1, 3, 6))
	gdtests.That(t, Vector3.Snapped(vector, Vector3.New(0.25, 0.25, 0.25)), Vector3.New(1.25, 3.5, 5.5))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.New(1.2, 2.5, 2.0), Vector3.Min(vector, Vector3.New(3.0, 2.5, 2.0))), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.New(5.3, 3.4, 5.6), Vector3.Max(vector, Vector3.New(5.3, 2.0, 3.0))), true)
}

// [Vector3] Plane methods
func TestGodotPlaneMethods(t *testing.T) {
	vector := Vector3.New(1.2, 3.4, 5.6)
	vectorY := Vector3.New(0, 1, 0)
	vectorNormal := Vector3.New(0.88763458893247992491, 0.26300284116517923701, 0.37806658417494515320)
	gdtests.That(t, Vector3.Bounce(vector, vectorY), Vector3.New(1.2, -3.4, 5.6))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Bounce(vector, vectorNormal), Vector3.New(-6.0369629829775736287, 1.25571467171034855444, 2.517589840583626047)), true)
	gdtests.That(t, Vector3.Reflect(vector, vectorY), Vector3.New(-1.2, 3.4, -5.6))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Reflect(vector, vectorNormal), Vector3.New(6.0369629829775736287, -1.25571467171034855444, -2.517589840583626047)), true)
	gdtests.That(t, Vector3.Project(vector, vectorY), Vector3.New(0, 3.4, 0))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Project(vector, vectorNormal), Vector3.New(3.61848149148878681437, 1.0721426641448257227776, 1.54120507970818697649)), true)
	gdtests.That(t, Vector3.Slide(vector, vectorY), Vector3.New(1.2, 0, 5.6))
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Slide(vector, vectorNormal), Vector3.New(-2.41848149148878681437, 2.32785733585517427722237, 4.0587949202918130235)), true)
	// Omitted: MATH_CHECKS-only bounce/reflect/slide with non-normalized normal (5.4, 1.6, 2.3), expecting Vector3() — Go has no such engine guard (3 checks).
}

// [Vector3] Rounding methods
func TestGodotRoundingMethods(t *testing.T) {
	vector1 := Vector3.New(1.2, 3.4, 5.6)
	vector2 := Vector3.New(1.2, -3.4, -5.6)
	gdtests.That(t, Vector3.Abs(vector1), vector1)
	gdtests.That(t, Vector3.Abs(vector2), vector1)
	gdtests.That(t, Vector3.Ceil(vector1), Vector3.New(2, 4, 6))
	gdtests.That(t, Vector3.Ceil(vector2), Vector3.New(2, -3, -5))
	gdtests.That(t, Vector3.Floor(vector1), Vector3.New(1, 3, 5))
	gdtests.That(t, Vector3.Floor(vector2), Vector3.New(1, -4, -6))
	gdtests.That(t, Vector3.Round(vector1), Vector3.New(1, 3, 6))
	gdtests.That(t, Vector3.Round(vector2), Vector3.New(1, -3, -6))
	gdtests.That(t, Vector3.Sign(vector1), Vector3.New(1, 1, 1))
	gdtests.That(t, Vector3.Sign(vector2), Vector3.New(1, -1, -1))
}

// [Vector3] Linear algebra methods
func TestGodotLinearAlgebraMethods(t *testing.T) {
	vectorX := Vector3.New(1, 0, 0)
	vectorY := Vector3.New(0, 1, 0)
	vectorZ := Vector3.New(0, 0, 1)
	a := Vector3.New(3.5, 8.5, 2.3)
	b := Vector3.New(5.2, 4.6, 7.8)
	gdtests.That(t, Vector3.Cross(vectorX, vectorY), vectorZ)
	gdtests.That(t, Vector3.Cross(vectorY, vectorX), Vector3.Neg(vectorZ))
	gdtests.That(t, Vector3.Cross(vectorY, vectorZ), vectorX)
	gdtests.That(t, Vector3.Cross(vectorZ, vectorX), vectorY)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Cross(a, b), Vector3.New(55.72, -15.34, -28.1)), true)
	gdtests.That(t, Vector3.IsApproximatelyEqual(Vector3.Cross(Vector3.New(-a.X, a.Y, -a.Z), Vector3.New(b.X, -b.Y, b.Z)), Vector3.New(55.72, 15.34, -28.1)), true)
	gdtests.That(t, Vector3.Dot(vectorX, vectorY), Float.X(0))
	gdtests.That(t, Vector3.Dot(vectorX, vectorX), Float.X(1))
	gdtests.That(t, Vector3.Dot(Vector3.MulX(vectorX, 10), Vector3.MulX(vectorX, 10)), Float.X(100))
	approx(t, float64(Vector3.Dot(a, b)), 75.24)
	approx(t, float64(Vector3.Dot(Vector3.New(-a.X, a.Y, -a.Z), Vector3.New(b.X, -b.Y, b.Z))), -75.24)
}

// [Vector3] Finite number checks
func TestGodotFiniteNumberChecks(t *testing.T) {
	gdtests.That(t, Vector3.IsFinite(Vector3.New(0, 1, 2)), true)
	vals := []Float.X{Float.X(math.NaN()), Float.Inf, Float.X(math.Inf(-1))}
	for _, x := range vals {
		gdtests.That(t, Vector3.IsFinite(Vector3.New(x, 1, 2)), false)
		gdtests.That(t, Vector3.IsFinite(Vector3.New(0, x, 2)), false)
		gdtests.That(t, Vector3.IsFinite(Vector3.New(0, 1, x)), false)
	}
	for _, x := range vals {
		for _, y := range vals {
			gdtests.That(t, Vector3.IsFinite(Vector3.New(x, y, 2)), false)
			gdtests.That(t, Vector3.IsFinite(Vector3.New(x, 1, y)), false)
			gdtests.That(t, Vector3.IsFinite(Vector3.New(0, x, y)), false)
		}
	}
	for _, x := range vals {
		for _, y := range vals {
			for _, z := range vals {
				gdtests.That(t, Vector3.IsFinite(Vector3.New(x, y, z)), false)
			}
		}
	}
}
