/**************************************************************************/
/*  test_color.cpp                                                   */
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
// Ported from Godot 4.8's tests: test_color.cpp

package Color_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Color"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	const epsilon = 1.1920929e-07 * 100
	if !(math.Abs(got-want) < epsilon*(1+math.Max(math.Abs(got), math.Abs(want)))) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

func col(r, g, b, a float32) Color.RGBA { return Color.RGBA{R: r, G: g, B: b, A: a} }

func check(t *testing.T, got, want Color.RGBA) {
	t.Helper()
	if !Color.IsApproximatelyEqual(got, want) {
		t.Errorf("expected about %v, got %v", want, got)
	}
}

// [Color] Constructor methods
func TestColorConstructor(t *testing.T) {
	blue := col(0.25098, 0.376471, 1, 0.501961)
	check(t, Color.Hex("#4060ff80"), blue)
	check(t, Color.Uint32(0x4060ff80), blue)
	check(t, Color.Uint64(int64(0x40406060ffff8080)), blue)
	// Godot returns Color() (opaque black, alpha 1) for invalid HTML;
	// Go Hex returns the zero RGBA (alpha 0), per its docs.
	check(t, Color.Hex("invalid"), Color.RGBA{})
	check(t, Color.HSVA(120.0/360.0, 1, 1, 0.25), col(0, 1, 0, 0.25))
}

// [Color] Operators
func TestColorOperators(t *testing.T) {
	blue := col(0.2, 0.2, 1, 1)
	darkRed := col(0.3, 0.1, 0.1, 1)
	check(t, Color.Add(blue, darkRed), col(0.5, 0.3, 1.1, 2))
	check(t, Color.Sub(blue, darkRed), col(-0.1, 0.1, 0.9, 0))
	check(t, Color.MulX(blue, 2), col(0.4, 0.4, 2, 2))
	check(t, Color.DivX(blue, 2), col(0.1, 0.1, 0.5, 0.5))
	check(t, Color.Mul(blue, darkRed), col(0.06, 0.02, 0.1, 1))
	check(t, Color.Div(blue, darkRed), col(0.666667, 2, 10, 1))
	check(t, Color.Neg(blue), col(0.8, 0.8, 0, 0))
}

// Omitted: [Color] Hash (Color.hash has no Go equivalent).
// Omitted: [Color] Reading methods get_h/get_s/get_v (no Go equivalents).

// [Color] Conversion methods
func TestColorConversion(t *testing.T) {
	cyan := col(0, 1, 1, 1)
	cyanTransparent := col(0, 1, 1, 0)
	if Color.AsHex(cyan) != "00ffffff" {
		t.Errorf("to_html: %q", Color.AsHex(cyan))
	}
	if Color.AsHex(cyanTransparent) != "00ffff00" {
		t.Errorf("to_html transparent: %q", Color.AsHex(cyanTransparent))
	}
	if Color.AsARGB32(cyan) != 0xff00ffff {
		t.Errorf("argb32: %#x", Color.AsARGB32(cyan))
	}
	if Color.AsABGR32(cyan) != 0xffffff00 {
		t.Errorf("abgr32: %#x", Color.AsABGR32(cyan))
	}
	if Color.AsRGBA32(cyan) != 0x00ffffff {
		t.Errorf("rgba32: %#x", Color.AsRGBA32(cyan))
	}
	if Color.AsARGB64(cyan) != 0xffff0000ffffffff {
		t.Errorf("argb64: %#x", Color.AsARGB64(cyan))
	}
	if Color.AsABGR64(cyan) != 0xffffffffffff0000 {
		// Godot: 0xffff'ffff'ffff'0000
		t.Errorf("abgr64: %#x", Color.AsABGR64(cyan))
	}
	if Color.AsRGBA64(cyan) != int64(0x0000ffffffffffff) {
		t.Errorf("rgba64: %#x", Color.AsRGBA64(cyan))
	}
	// Omitted: String(cyan) -- no Go string conversion.
}

// [Color] Linear <-> sRGB conversion
func TestColorLinearSRGB(t *testing.T) {
	c := col(0.35, 0.5, 0.6, 0.7)
	check(t, Color.ToLinear(c), col(0.100481, 0.214041, 0.318547, 0.7))
	check(t, Color.ToSRGB(c), col(0.62621, 0.735357, 0.797738, 0.7))
	check(t, Color.ToSRGB(Color.ToLinear(c)), c)
	check(t, Color.ToLinear(Color.ToSRGB(c)), c)
	if Color.ToLinear(col(1, 1, 1, 1)) != col(1, 1, 1, 1) {
		t.Errorf("white srgb->linear changed")
	}
	if Color.ToSRGB(col(1, 1, 1, 1)) != col(1, 1, 1, 1) {
		t.Errorf("white linear->srgb changed")
	}
}

// [Color] Named colors -- via Color.String (from_string), the Go equivalent path.
func TestColorNamed(t *testing.T) {
	check(t, Color.String("red"), Color.Uint32(0xFF0000FF))
	check(t, Color.String("white_smoke"), Color.Uint32(0xF5F5F5FF))
	check(t, Color.String("Slate Blue"), Color.Uint32(0x6A5ACDFF))
	// As above: Godot named() returns Color() (alpha 1); Go String returns Transparent (zero RGBA).
	check(t, Color.String("doesn't exist"), Color.RGBA{})
}

// [Color] Validation methods
func TestColorHTMLValid(t *testing.T) {
	if !Color.ValidHex("#4080ff") || !Color.ValidHex("4080ff") {
		t.Errorf("expected valid")
	}
	if Color.ValidHex("12345") || Color.ValidHex("#fuf") {
		t.Errorf("expected invalid")
	}
}

// [Color] Manipulation methods
func TestColorManipulation(t *testing.T) {
	check(t, Color.Inverted(col(0, 0, 1, 0.4)), col(1, 1, 0, 0.4))
	purple := col(0.5, 0.2, 0.5, 0.25)
	check(t, Color.Lightened(purple, 0.2), col(0.6, 0.36, 0.6, 0.25))
	check(t, Color.Darkened(purple, 0.2), col(0.4, 0.16, 0.4, 0.25))
	check(t, Color.Lerp(col(1, 0, 0, 0.2), col(1, 1, 0, 0.8), 0.5), col(1, 0.5, 0, 0.5))
}
