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

package Int_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Int"
)

func TestGodotMacros(t *testing.T) {
	gdtests.That(t, Int.Min(-2, 2), -2)
	gdtests.That(t, Int.Min(600, 2), 2)
	gdtests.That(t, Int.Max(-2, 2), 2)
	gdtests.That(t, Int.Max(600, 2), 600)
	gdtests.That(t, Int.Clamp(600, -2, 2), 2)
	gdtests.That(t, Int.Clamp(620, 600, 650), 620)
	// max lower than min
	gdtests.That(t, Int.Clamp(620, 600, 50), 50)
	gdtests.That(t, Int.Abs(-5), 5)
	gdtests.That(t, Int.Abs(0), 0)
	gdtests.That(t, Int.Abs(5), 5)
	gdtests.That(t, Int.Sign(-5), -1)
	gdtests.That(t, Int.Sign(0), 0)
	gdtests.That(t, Int.Sign(5), 1)
}

func TestGodotAbs(t *testing.T) {
	gdtests.That(t, Int.Abs(-1), 1)
	gdtests.That(t, Int.Abs(0), 0)
	gdtests.That(t, Int.Abs(1), 1)
}

func TestGodotFloorCeilRound(t *testing.T) {
	gdtests.That(t, Int.Round(1.5), 2)
	gdtests.That(t, Int.Round(1.6), 2)
	gdtests.That(t, Int.Round(-1.5), -2)
	gdtests.That(t, Int.Round(-1.1), -1)
	gdtests.That(t, Int.Floor(1.5), 1)
	gdtests.That(t, Int.Floor(-1.5), -2)
	gdtests.That(t, Int.Ceil(1.5), 2)
	gdtests.That(t, Int.Ceil(-1.9), -1)
}

func TestGodotNearestPowerOfTwo(t *testing.T) {
	// Godot's Math::next_power_of_2 (uint32_t) values.
	for _, c := range []struct{ in, want int }{{0, 0}, {1, 1}, {16, 16}, {17, 32}, {65535, 65536}} {
		gdtests.That(t, Int.NearestPowerOfTwo(c.in), c.want)
	}
	t.Run("omitted: previous_power_of_2/closest_power_of_2/get_shift_from_power_of_2/nearest_shift", func(t *testing.T) {
		t.Skip(`no exported equivalents: static_assert(Math::previous_power_of_2((uint32_t)65535) == 32768);`)
	})
}

func TestGodotPosmod(t *testing.T) {
	for _, c := range []struct{ x, y, want int }{{-20, 3, 1}, {0, 3, 0}, {20, 3, 2}, {-20, -3, -2}, {0, -3, 0}, {20, -3, -1}} {
		gdtests.That(t, Int.Posmod(c.x, c.y), c.want)
	}
}

func TestGodotWrapi(t *testing.T) {
	gdtests.That(t, Int.Wrap(-30, -20, 160), 150)
	gdtests.That(t, Int.Wrap(30, -20, 160), 30)
	gdtests.That(t, Int.Wrap(300, -20, 160), 120)
	gdtests.That(t, Int.Wrap(300000000000, -20, 160), 120)
}

func TestGodotOmitted(t *testing.T) {
	t.Run("omitted: division_round_up", func(t *testing.T) {
		t.Skip(`no Int division_round_up equivalent: static_assert(Math::division_round_up((T)65, (T)64) == 2);`)
	})
	t.Run("omitted: larger_prime", func(t *testing.T) {
		t.Skip(`no Int larger_prime equivalent: CHECK(Math::larger_prime(500) == 769);`)
	})
	t.Run("omitted: division_no_overflow/modulo_no_overflow", func(t *testing.T) {
		t.Skip(`no Go equivalent: static_assert(Math::division_no_overflow(INT32_MIN, -1) == INT32_MIN);`)
	})
}
