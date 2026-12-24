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

package Float_test

import (
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Float"
)

// approx is doctest::Approx with its default tolerance (relative 1e-6).
func approx(t *testing.T, got, want float64) {
	t.Helper()
	if !(math.Abs(got-want) < 1e-6*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func TestGodotMacros(t *testing.T) {
	gdtests.That(t, Float.Min(-2.0, 2.0), -2.0)
	gdtests.That(t, Float.Min(600.0, 2.0), 2.0)
	gdtests.That(t, Float.Max(-2.0, 2.0), 2.0)
	gdtests.That(t, Float.Max(600.0, 2.0), 600.0)
	gdtests.That(t, Float.Clamp(600.0, -2.0, 2.0), 2.0)
	gdtests.That(t, Float.Clamp(620.0, 600.0, 650.0), 620.0)
	// max lower than min
	gdtests.That(t, Float.Clamp(620.0, 600.0, 50.0), 50.0)
	gdtests.That(t, Float.Abs(-5.0), 5.0)
	gdtests.That(t, Float.Abs(0.0), 0.0)
	gdtests.That(t, Float.Abs(5.0), 5.0)
	gdtests.That(t, Float.Sign(-5.0), -1.0)
	gdtests.That(t, Float.Sign(0.0), 0.0)
	gdtests.That(t, Float.Sign(5.0), 1.0)
	gdtests.That(t, Float.Sign(math.NaN()), 0.0)
}

func TestGodotAbs(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{{-1, 1}, {0, 0}, {1, 1}, {0.1, 0.1}} {
		gdtests.That(t, Float.Abs(c.in), c.want)
	}
}

func TestGodotRoundFloorCeil(t *testing.T) {
	gdtests.That(t, Float.Round(1.5), 2.0)
	gdtests.That(t, Float.Round(1.6), 2.0)
	gdtests.That(t, Float.Round(-1.5), -2.0)
	gdtests.That(t, Float.Round(-1.1), -1.0)
	gdtests.That(t, Float.Floor(1.5), 1.0)
	gdtests.That(t, Float.Floor(-1.5), -2.0)
	gdtests.That(t, Float.Ceil(1.5), 2.0)
	gdtests.That(t, Float.Ceil(-1.9), -1.0)
}

func TestGodotPowLogExpSqrt(t *testing.T) {
	approx(t, float64(Float.Pow(-0.1, 2.0)), 0.01)
	approx(t, float64(Float.Pow(0.1, 2.5)), 0.0031622777)
	approx(t, float64(Float.Pow(0.5, 0.5)), 0.7071067812)
	approx(t, float64(Float.Pow(1.0, 1.0)), 1.0)
	approx(t, float64(Float.Pow(1.5, -1.0)), 0.6666666667)
	approx(t, float64(Float.Pow(450.0, -2.0)), 0.0000049383)
	approx(t, float64(Float.Pow(450.0, 0.0)), 1.0)
	gdtests.That(t, Float.IsNaN(Float.Log(-0.1)), true)
	approx(t, float64(Float.Log(0.1)), -2.302585093)
	approx(t, float64(Float.Log(0.5)), -0.6931471806)
	approx(t, float64(Float.Log(1.0)), 0.0)
	approx(t, float64(Float.Log(1.5)), 0.4054651081)
	approx(t, float64(Float.Log(450.0)), 6.1092475828)
	// log2 has no Go equivalent (no Float.Log2).
	t.Run("omitted: log2", func(t *testing.T) {
		t.Skip(`no Float.Log2 equivalent: CHECK(Math::log2((T)0.1) == doctest::Approx((T)-3.3219280949));`)
	})
	approx(t, float64(Float.Exp(-0.1)), 0.904837418)
	approx(t, float64(Float.Exp(0.1)), 1.1051709181)
	approx(t, float64(Float.Exp(0.5)), 1.6487212707)
	approx(t, float64(Float.Exp(1.0)), 2.7182818285)
	approx(t, float64(Float.Exp(1.5)), 4.4816890703)
	gdtests.That(t, Float.IsNaN(Float.Sqrt(-0.1)), true)
	approx(t, float64(Float.Sqrt(0.1)), 0.316228)
	approx(t, float64(Float.Sqrt(0.5)), 0.707107)
	approx(t, float64(Float.Sqrt(1.0)), 1.0)
	approx(t, float64(Float.Sqrt(1.5)), 1.224745)
}

func TestGodotIsNanInfFinite(t *testing.T) {
	const eps = 1e-5 // CMP_EPSILON
	gdtests.That(t, Float.IsNaN(0.0), false)
	gdtests.That(t, Float.IsNaN(eps), false)
	gdtests.That(t, Float.IsNaN(math.Inf(1)), false)
	gdtests.That(t, Float.IsNaN(math.Inf(-1)), false)
	gdtests.That(t, Float.IsNaN(math.NaN()), true)
	gdtests.That(t, Float.IsInf(0.0), false)
	gdtests.That(t, Float.IsInf(eps), false)
	gdtests.That(t, Float.IsInf(math.Inf(1)), true)
	gdtests.That(t, Float.IsInf(math.Inf(-1)), true)
	gdtests.That(t, Float.IsInf(math.NaN()), false)
	gdtests.That(t, Float.IsFinite(0.0), true)
	gdtests.That(t, Float.IsFinite(eps), true)
	gdtests.That(t, Float.IsFinite(math.Inf(1)), false)
	gdtests.That(t, Float.IsFinite(math.Inf(-1)), false)
	gdtests.That(t, Float.IsFinite(math.NaN()), false)
}

func TestGodotLinearToDecibels(t *testing.T) {
	approx(t, float64(Float.LinearToDecibels(1.0)), 0.0)
	approx(t, float64(Float.LinearToDecibels(20.0)), 26.0206)
	gdtests.That(t, Float.IsInf(Float.LinearToDecibels(0.0)), true)
	gdtests.That(t, Float.IsNaN(Float.LinearToDecibels(-20.0)), true)
}

func TestGodotDecibelsToLinear(t *testing.T) {
	approx(t, float64(Float.DecibelsToLinear(0.0)), 1.0)
	approx(t, float64(Float.DecibelsToLinear(1.0)), 1.122018)
	approx(t, float64(Float.DecibelsToLinear(20.0)), 10.0)
	approx(t, float64(Float.DecibelsToLinear(-20.0)), 0.1)
}

func TestGodotStepDecimals(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want int
	}{{-0.5, 1}, {0, 0}, {1, 0}, {0.1, 1}, {0.01, 2}, {0.001, 3}, {0.0001, 4}, {0.00001, 5}, {0.000001, 6}, {0.0000001, 7}, {0.00000001, 8}, {0.000000001, 9}, {0.0000000001, 0}} {
		gdtests.That(t, Float.StepDecimals(c.in), c.want)
	}
	t.Run("omitted: range_step_decimals", func(t *testing.T) {
		t.Skip(`no Float.RangeStepDecimals equivalent: CHECK(Math::range_step_decimals((T)0.0) == 16);`)
	})
}

func TestGodotIsEqualApprox(t *testing.T) {
	const eps = 1e-5 // CMP_EPSILON
	gdtests.That(t, Float.IsApproximatelyEqual(2.0, 2.0), true)
	gdtests.That(t, Float.IsApproximatelyEqual(2.0, 2.0+eps), true)
	gdtests.That(t, Float.IsApproximatelyEqual(2.0, 2.0+eps+eps), false)
	gdtests.That(t, Float.IsApproximatelyEqual(-2.0, -2.0), true)
	gdtests.That(t, Float.IsApproximatelyEqual(-2.0, -2.0-eps), true)
	gdtests.That(t, Float.IsApproximatelyEqual(-2.0, -2.0-eps-eps), false)
}

func TestGodotIsZeroApprox(t *testing.T) {
	const eps = 1e-5 // CMP_EPSILON
	gdtests.That(t, Float.IsApproximatelyZero(0.0), true)
	gdtests.That(t, Float.IsApproximatelyZero(eps/2), true)
	gdtests.That(t, Float.IsApproximatelyZero(eps), false)
	gdtests.That(t, Float.IsApproximatelyZero(-0.0), true)
	gdtests.That(t, Float.IsApproximatelyZero(-eps/2), true)
	gdtests.That(t, Float.IsApproximatelyZero(-eps), false)
}

func TestGodotLerp(t *testing.T) {
	for _, c := range []struct{ from, to, w, want float64 }{
		{2, 5, -0.1, 1.7}, {2, 5, 0, 2}, {2, 5, 0.1, 2.3}, {2, 5, 1, 5}, {2, 5, 2, 8},
		{-2, -5, -0.1, -1.7}, {-2, -5, 0, -2}, {-2, -5, 0.1, -2.3}, {-2, -5, 1, -5}, {-2, -5, 2, -8},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.Lerp(c.from, c.to, c.w), c.want), true)
	}
}

func TestGodotInverseLerp(t *testing.T) {
	for _, c := range []struct{ from, to, v, want float64 }{
		{2, 5, 1.7, -0.1}, {2, 5, 2, 0}, {2, 5, 2.3, 0.1}, {2, 5, 5, 1}, {2, 5, 8, 2},
		{-2, -5, -1.7, -0.1}, {-2, -5, -2, 0}, {-2, -5, -2.3, 0.1}, {-2, -5, -5, 1}, {-2, -5, -8, 2},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.InverseLerp(c.from, c.to, c.v), c.want), true)
	}
}

func TestGodotRemap(t *testing.T) {
	for _, c := range []struct{ v, istart, istop, ostart, ostop, want float64 }{
		{50, 100, 200, 0, 1000, -500}, {100, 100, 200, 0, 1000, 0}, {200, 100, 200, 0, 1000, 1000}, {250, 100, 200, 0, 1000, 1500},
		{-50, -100, -200, 0, 1000, -500}, {-100, -100, -200, 0, 1000, 0}, {-200, -100, -200, 0, 1000, 1000}, {-250, -100, -200, 0, 1000, 1500},
		{-50, -100, -200, 0, -1000, 500}, {-100, -100, -200, 0, -1000, 0}, {-200, -100, -200, 0, -1000, -1000}, {-250, -100, -200, 0, -1000, -1500},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.Remap(c.v, c.istart, c.istop, c.ostart, c.ostop), c.want), true)
	}
}

func TestGodotMoveToward(t *testing.T) {
	for _, c := range []struct{ from, to, delta, want float64 }{
		{2, 5, -1, 1}, {2, 5, 2.5, 4.5}, {2, 5, 4, 5}, {-2, -5, -1, -1}, {-2, -5, 2.5, -4.5}, {-2, -5, 4, -5},
	} {
		approx(t, float64(Float.MoveToward(c.from, c.to, c.delta)), c.want)
	}
}

func TestGodotSmoothstep(t *testing.T) {
	for _, c := range []struct{ from, to, x, want float64 }{{0, 2, -5, 0}, {0, 2, 0.5, 0.15625}, {0, 2, 1, 0.5}, {0, 2, 2, 1}} {
		approx(t, float64(Float.Smoothstep(c.from, c.to, c.x)), c.want)
	}
}

func TestGodotEase(t *testing.T) {
	for _, c := range []struct{ x, curve, want float64 }{
		{0.1, 1, 0.1}, {0.1, 2, 0.01}, {0.1, 0.5, 0.19}, {0.1, 0, 0}, {0.1, -0.5, 0.2236067977}, {0.1, -1, 0.1}, {0.1, -2, 0.02},
		{-1, 1, 0}, {-1, 2, 0}, {-1, 0.5, 0}, {-1, 0, 0}, {-1, -0.5, 0}, {-1, -1, 0}, {-1, -2, 0},
	} {
		approx(t, float64(Float.Ease(c.x, c.curve)), c.want)
	}
}

func TestGodotSnapped(t *testing.T) {
	for _, c := range []struct{ x, step, want float64 }{
		{0.5, 0.04, 0.52}, {-0.5, 0.04, -0.48}, {0, 0.04, 0}, {128000.025, 0.04, 128000.04},
		{0.5, 400, 0}, {-0.5, 400, 0}, {0, 400, 0}, {128000.025, 400, 128000},
		{0.5, 0, 0.5}, {-0.5, 0, -0.5}, {0, 0, 0}, {128000.025, 0, 128000},
		{0.5, -1, 0}, {-0.5, -1, -1}, {0, -1, 0}, {128000.025, -1, 128000},
	} {
		approx(t, float64(Float.Snapped(c.x, c.step)), c.want)
	}
}

func TestGodotFmod(t *testing.T) {
	for _, c := range []struct{ x, y, want float64 }{{-2, 0.3, -0.2}, {0, 0.3, 0}, {2, 0.3, 0.2}, {-2, -0.3, -0.2}, {0, -0.3, 0}, {2, -0.3, 0.2}} {
		approx(t, float64(Float.Mod(c.x, c.y)), c.want)
	}
}

func TestGodotFposmod(t *testing.T) {
	for _, c := range []struct{ x, y, want float64 }{{-2, 0.3, 0.1}, {0, 0.3, 0}, {2, 0.3, 0.2}, {-2, -0.3, -0.2}, {0, -0.3, 0}, {2, -0.3, -0.1}} {
		approx(t, float64(Float.Posmod(c.x, c.y)), c.want)
	}
	t.Run("omitted: fposmodp", func(t *testing.T) {
		t.Skip(`Float.Posmod is fposmod, not fposmodp; no Float.Fposmodp equivalent: CHECK(Math::fposmodp((T)-2.0, (T)-0.3) == doctest::Approx((T)-0.5));`)
	})
}

func TestGodotWrapf(t *testing.T) {
	approx(t, float64(Float.Wrap(-30.0, -20.0, 160.0)), 150.0)
	approx(t, float64(Float.Wrap(30.0, -2.0, 160.0)), 30.0)
	approx(t, float64(Float.Wrap(300.0, -20.0, 160.0)), 120.0)
	approx(t, float64(Float.Wrap(300000000000.0, -20.0, 160.0)), 120.0)
	approx(t, float64(Float.Wrap(float32(15000000.0), float32(-20.0), float32(160.0))), 60.0)
}

func TestGodotPingPong(t *testing.T) {
	for _, c := range []struct{ v, length, want float64 }{{0, 0, 0}, {1, 1, 1}, {0.5, 2, 0.5}, {3.5, 2, 0.5}, {11.5, 2, 0.5}, {-2.5, 2, 1.5}} {
		approx(t, float64(Float.PingPong(c.v, c.length)), c.want)
	}
}

func TestGodotCubicInterpolate(t *testing.T) {
	for _, c := range []struct{ from, to, pre, post, w, want float64 }{
		{0.2, 0.8, 0, 1, 0, 0.2}, {0.2, 0.8, 0, 1, 0.25, 0.33125}, {0.2, 0.8, 0, 1, 0.5, 0.5}, {0.2, 0.8, 0, 1, 0.75, 0.66875}, {0.2, 0.8, 0, 1, 1, 0.8},
		{20.2, 30.1, -100, 32, -50, -6662732.3}, {20.2, 30.1, -100, 32, -5, -9356.3}, {20.2, 30.1, -100, 32, 0, 20.2}, {20.2, 30.1, -100, 32, 1, 30.1}, {20.2, 30.1, -100, 32, 4, 1853.2},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.CubicInterpolate(c.from, c.to, c.pre, c.post, c.w), c.want), true)
	}
}

func TestGodotCubicInterpolateInTime(t *testing.T) {
	for _, c := range []struct{ from, to, pre, post, w, to_t, pre_t, post_t, want float64 }{
		{0.2, 0.8, 0, 1, 0, 0.5, 0, 1, 0}, {0.2, 0.8, 0, 1, 0.25, 0.5, 0, 1, 0.1625}, {0.2, 0.8, 0, 1, 0.5, 0.5, 0, 1, 0.4}, {0.2, 0.8, 0, 1, 0.75, 0.5, 0, 1, 0.6375}, {0.2, 0.8, 0, 1, 1, 0.5, 0, 1, 0.8},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.CubicInterpolateInTime(c.from, c.to, c.pre, c.post, c.w, c.to_t, c.pre_t, c.post_t), c.want), true)
	}
}

func TestGodotBezierInterpolate(t *testing.T) {
	for _, c := range []struct{ start, c1, c2, end, t, want float64 }{
		{0, 0.2, 0.8, 1, 0, 0}, {0, 0.2, 0.8, 1, 0.25, 0.2125}, {0, 0.2, 0.8, 1, 0.5, 0.5}, {0, 0.2, 0.8, 1, 0.75, 0.7875}, {0, 0.2, 0.8, 1, 1, 1},
	} {
		gdtests.That(t, Float.IsApproximatelyEqual(Float.BezierInterpolate(c.start, c.c1, c.c2, c.end, c.t), c.want), true)
	}
}

func TestGodotOmitted(t *testing.T) {
	t.Run("omitted: power of two", func(t *testing.T) {
		t.Skip(`no exported equivalents except Int.NearestPowerOfTwo: static_assert(Math::next_power_of_2((uint32_t)17) == 32);`)
	})
	t.Run("omitted: division_round_up", func(t *testing.T) {
		t.Skip(`no Float/Int division_round_up equivalent: static_assert(Math::division_round_up((T)65, (T)64) == 2);`)
	})
	t.Run("omitted: larger_prime", func(t *testing.T) {
		t.Skip(`no Float/Int larger_prime equivalent: CHECK(Math::larger_prime(500) == 769);`)
	})
	t.Run("omitted: division_no_overflow/modulo_no_overflow", func(t *testing.T) {
		t.Skip(`no Go equivalent; Go integer division panics on overflow traps differently: static_assert(Math::division_no_overflow(INT32_MIN, -1) == INT32_MIN);`)
	})
	t.Run("omitted: fract", func(t *testing.T) {
		t.Skip(`Float.fract is unexported: CHECK(Math::fract((T)-10.1) == doctest::Approx((T)0.9));`)
	})
	t.Run("omitted: sinc/sincn", func(t *testing.T) {
		t.Skip(`no Float sinc/sincn equivalent: CHECK(Math::sinc((T)0.5) == doctest::Approx((T)0.9588510772));`)
	})
}
