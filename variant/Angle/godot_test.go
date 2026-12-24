/**************************************************************************/
/*  test_quaternion.cpp                                                   */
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

// Ported from Godot 4.8's tests: test_math_funcs.cpp

package Angle_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Float"
)

// Angle.Radians is float32, so use the float tolerance (100*FLT_EPSILON).
func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func rad(x float64) Angle.Radians { return Angle.Radians(x) }

func TestGodotSinCosTan(t *testing.T) {
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.0998334166}, {0.1, 0.0998334166}, {0.5, 0.4794255386}, {1.0, 0.8414709848}, {1.5, 0.9974949866}, {450.0, -0.683283725}} {
		approx(t, float64(Angle.Sin(rad(c.x))), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, 0.99500416530}, {0.1, 0.9950041653}, {0.5, 0.8775825619}, {1.0, 0.5403023059}, {1.5, 0.0707372017}, {450.0, -0.7301529642}} {
		approx(t, float64(Angle.Cos(rad(c.x))), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.1003346721}, {0.1, 0.1003346721}, {0.5, 0.5463024898}, {1.0, 1.5574077247}, {1.5, 14.1014199472}, {450.0, 0.9358090134}} {
		approx(t, float64(Angle.Tan(rad(c.x))), c.want)
	}
}

func TestGodotSinhCoshTanh(t *testing.T) {
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.10016675}, {0.1, 0.10016675}, {0.5, 0.5210953055}, {1.0, 1.1752011936}, {1.5, 2.1292794551}} {
		approx(t, float64(Angle.Sinh(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, 1.0050041681}, {0.1, 1.0050041681}, {0.5, 1.1276259652}, {1.0, 1.5430806348}, {1.5, 2.3524096152}} {
		approx(t, float64(Angle.Cosh(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.0996679946}, {0.1, 0.0996679946}, {0.5, 0.4621171573}, {1.0, 0.761594156}, {1.5, 0.9051482536}, {450.0, 1.0}} {
		approx(t, float64(Angle.Tanh(rad(c.x))), c.want)
	}
}

func TestGodotAsinAcosAtan(t *testing.T) {
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.1001674212}, {0.1, 0.1001674212}, {0.5, 0.5235987756}, {1.0, 1.5707963268}, {2.0, 1.5707963268}, {-2.0, -1.5707963268}} {
		approx(t, float64(Angle.Asin(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, 1.670963748}, {0.1, 1.4706289056}, {0.5, 1.0471975512}, {1.0, 0.0}, {2.0, 0.0}, {-2.0, math.Pi}} {
		approx(t, float64(Angle.Acos(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.0996686525}, {0.1, 0.0996686525}, {0.5, 0.463647609}, {1.0, 0.7853981634}, {1.5, 0.9827937232}, {450.0, 1.5685741082}} {
		approx(t, float64(Angle.Atan(c.x)), c.want)
	}
}

func TestGodotAsinhAcoshAtanh(t *testing.T) {
	for _, c := range []struct{ x, want float64 }{{-2.0, -1.4436354751}, {-0.1, -0.0998340788}, {0.1, 0.0998340788}, {0.5, 0.4812118250}, {1.0, 0.8813735870}, {2.0, 1.4436354751}} {
		approx(t, float64(Angle.Asinh(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-2.0, 0.0}, {-0.1, 0.0}, {0.1, 0.0}, {0.5, 0.0}, {1.0, 0.0}, {2.0, 1.3169578969}, {450.0, 6.8023935287}} {
		approx(t, float64(Angle.Acosh(c.x)), c.want)
	}
	for _, c := range []struct{ x, want float64 }{{-0.1, -0.1003353477}, {0.1, 0.1003353477}, {0.5, 0.5493061443}} {
		approx(t, float64(Angle.Atanh(c.x)), c.want)
	}
	for _, x := range []float64{-2.0, -1.0, 1.0, 1.5, 450.0} {
		gdtests.That(t, Float.IsInf(Angle.Atanh(x)), true)
	}
	gdtests.That(t, float64(Angle.Atanh(-2.0)) < 0, true)
	gdtests.That(t, float64(Angle.Atanh(-1.0)) < 0, true)
	gdtests.That(t, float64(Angle.Atanh(1.0)) > 0, true)
	gdtests.That(t, float64(Angle.Atanh(1.5)) > 0, true)
	gdtests.That(t, float64(Angle.Atanh(450.0)) > 0, true)
}

func TestGodotAtan2(t *testing.T) {
	for _, c := range []struct{ y, x, want float64 }{{-0.1, 0.5, -0.1973955598}, {0.1, -0.5, 2.9441970937}, {0.5, 1.5, 0.3217505544}, {1.0, 2.5, 0.3805063771}, {1.5, 1.0, 0.9827937232}, {450.0, 1.0, 1.5685741082}} {
		approx(t, float64(Angle.Atan2(c.y, c.x)), c.want)
	}
	t.Run("omitted: sinc/sincn", func(t *testing.T) {
		t.Skip(`no Angle sinc/sincn equivalent: CHECK(Math::sinc((T)0.5) == doctest::Approx((T)0.9588510772));`)
	})
}

func TestGodotAngleDifference(t *testing.T) {
	for _, c := range []struct{ from, to, want float64 }{
		{0, float64(Angle.Tau), 0}, {math.Pi, -math.Pi, 0}, {0, float64(Angle.Tau) * 4, 0},
		{0, math.Pi, -math.Pi}, {0, -math.Pi, math.Pi}, {math.Pi, 0, math.Pi}, {-math.Pi, 0, -math.Pi},
		{0, 3, 3}, {1, -2, -3}, {-1, 2, 3}, {-2, -4.5, -2.5}, {100, 102.5, 2.5},
	} {
		approx(t, float64(Angle.Difference(rad(c.from), rad(c.to))), c.want)
	}
}

func TestGodotLerpAngle(t *testing.T) {
	tau := float64(Angle.Tau)
	for _, c := range []struct{ from, to, w, want float64 }{
		{0.24 * tau, 0.75 * tau, 0.5, -0.005 * tau}, {0.25 * tau, 0.75 * tau, 0.5, 0}, {0.26 * tau, 0.75 * tau, 0.5, 0.505 * tau},
		{-0.25 * tau, 1.25 * tau, 0.5, -0.5 * tau}, {0.72 * tau, 1.44 * tau, 0.96, 0.4512 * tau}, {0.72 * tau, 1.44 * tau, 1.04, 0.4288 * tau},
		{-4 * tau, 4 * tau, -1, -4 * tau}, {-4 * tau, 4 * tau, 0, -4 * tau}, {-4 * tau, 4 * tau, 0.5, -4 * tau}, {-4 * tau, 4 * tau, 1, -4 * tau}, {-4 * tau, 4 * tau, 500, -4 * tau},
	} {
		approx(t, float64(Angle.Lerp(rad(c.from), rad(c.to), c.w)), c.want)
	}
}

func TestGodotRotateToward(t *testing.T) {
	for _, c := range []struct{ from, to, delta, want float64 }{
		{0, math.Pi * 0.75, 1.5, 1.5}, {-2, 1, 2.5, 0.5}, {-2, math.Pi, math.Pi, -math.Pi}, {1, math.Pi, 20, math.Pi},
		{0, 0, -1.5, -1.5}, {0, 0, -math.Pi, -math.Pi}, {3, math.Pi, -math.Pi, 0}, {2, math.Pi, -1.5, 0.5}, {1, 2, -0.5, 0.5}, {2.5, 2, -0.5, 3}, {-1, 1, -1, -2},
	} {
		approx(t, float64(Angle.RotateToward(rad(c.from), rad(c.to), c.delta)), c.want)
	}
}

func TestGodotDegToRadRadToDeg(t *testing.T) {
	gdtests.That(t, Angle.InRadians(180), Angle.Pi)
	approx(t, float64(Angle.InRadians(-27)), -0.471239)
	approx(t, float64(Angle.InDegrees(Angle.Pi)), 180)
	approx(t, float64(Angle.InDegrees(rad(-1.5))), -85.94366927)
}

func TestGodotCubicInterpolateAngle(t *testing.T) {
	for _, c := range []struct{ w, want float64 }{{0, math.Pi / 6}, {0.25, 0.973566}, {0.5, math.Pi / 2}, {0.75, 2.16803}, {1, math.Pi * 5 / 6}} {
		approx(t, float64(Angle.CubicInterpolate(rad(math.Pi/6), rad(math.Pi*5/6), rad(0), rad(math.Pi), rad(c.w))), c.want)
	}
}

func TestGodotCubicInterpolateAngleInTime(t *testing.T) {
	for _, c := range []struct{ w, want float64 }{{0, 0}, {0.25, 0.494964}, {0.5, 1.27627}, {0.75, 2.07394}, {1, math.Pi * 5 / 6}} {
		approx(t, float64(Angle.CubicInterpolateAngleInTime(rad(math.Pi/6), rad(math.Pi*5/6), rad(0), rad(math.Pi), rad(c.w), rad(0.5), rad(0), rad(1))), c.want)
	}
}
