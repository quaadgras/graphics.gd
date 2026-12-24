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

// Ported from Godot 4.8's tests: test_string.cpp

package String_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/String"
)

func TestGodotAssign(t *testing.T) {
	gdtests.That(t, String.From("Hello").String(), "Hello")
	gdtests.That(t, String.From("Dolly").String(), "Dolly")
	gdtests.That(t, String.From("Sheep").String(), "Sheep")
	gdtests.That(t, String.From("Give me").String(), "Give me")
	gdtests.That(t, String.From("Wool").String(), "Wool")
}

func TestGodotUTF8(t *testing.T) {
	// U"Give me \u304a\u360f\u3088\u3046\U0001F3A4"
	s := "E \u304a\u360f\u3088\u3046\U0001F3A4"
	gdtests.That(t, String.UTF8[[]byte](String.ToUTF8(s)), s)
}

func TestGodotUTF16(t *testing.T) {
	s := "E \u304a\u360f\u3088\u3046\U0001F3A4"
	gdtests.That(t, String.UTF16[[]byte](String.ToUTF16(s)), s)
}

func TestGodotASCII(t *testing.T) {
	gdtests.That(t, String.ASCII(String.ToASCII("Primero Leche")), "Primero Leche")
}

func TestGodotComparisons(t *testing.T) {
	gdtests.That(t, "Test Compare" == "Test Compare", true)
	gdtests.That(t, "Test Compare" != "Peanut", true)
	gdtests.That(t, "Bees" < "Elephant", true)
	gdtests.That(t, "Bees" < "Amber", false)
	gdtests.That(t, "Bees" < "Beatrix", false)
}

func TestGodotConcatenation(t *testing.T) {
	s := String.Append("", "Have")
	s = String.Append(s, " ")
	s = String.Append(s, "a")
	s = String.Append(s, " ")
	s = String.Append(s, "Nice")
	s = String.Append(s, " ")
	s = String.Append(s, "Day")
	gdtests.That(t, s, "Have a Nice Day")
}

func TestGodotSizeAndLength(t *testing.T) {
	gdtests.That(t, String.Length("Mellon"), 6)
	gdtests.That(t, String.Length("Mellon1"), 7)
	gdtests.That(t, String.Length("Mellon2"), 7)
	gdtests.That(t, String.Length("Mellon3"), 7)
}

func TestGodotIsEmpty(t *testing.T) {
	gdtests.That(t, String.IsEmpty("Mellon"), false)
	gdtests.That(t, String.IsEmpty(""), true)
}

func TestGodotContains(t *testing.T) {
	s := `C:\Godot\project\string_test.tscn`
	gdtests.That(t, String.ContainsStrict(`:\`, s), true)
	gdtests.That(t, String.ContainsStrict("Godot", s), true)
	gdtests.That(t, String.ContainsStrict(`project\string_test`, s), true)
	gdtests.That(t, String.ContainsStrict(`\string_test.tscn`, s), true)
	gdtests.That(t, String.ContainsStrict("://", s), false)
	gdtests.That(t, String.ContainsStrict("Godoh", s), false)
	gdtests.That(t, String.ContainsStrict(`project\string test`, s), false)
	gdtests.That(t, String.ContainsStrict(`\char_test.tscn`, s), false)
}

func TestGodotContainsCaseInsensitive(t *testing.T) {
	s := `C:\Godot\project\string_test.tscn`
	gdtests.That(t, String.Contains("Godot", s), true)
	gdtests.That(t, String.Contains("godot", s), true)
	gdtests.That(t, String.Contains(`Project\string_test`, s), true)
	gdtests.That(t, String.Contains(`\string_Test.tscn`, s), true)
	gdtests.That(t, String.Contains("Godoh", s), false)
	gdtests.That(t, String.Contains("godoh", s), false)
	gdtests.That(t, String.Contains(`project\string test`, s), false)
	gdtests.That(t, String.Contains(`\char_test.tscn`, s), false)
}

func TestGodotChr(t *testing.T) {
	gdtests.That(t, String.Character('H'), "H")
	gdtests.That(t, String.Character(0x3012), "\u3012")
	gdtests.That(t, String.Character(0xd812), "\ufffd")
	gdtests.That(t, String.Character(0x20d812), "\ufffd")
}

func TestGodotOperatorIndex(t *testing.T) {
	a := "Kugar Sane"
	gdtests.That(t, String.Index(a, 1), byte('u'))
	gdtests.That(t, String.UnicodeAt(a, 1), String.Rune('u'))
}

func TestGodotCaseFunctions(t *testing.T) {
	gdtests.That(t, String.ToUpper("MoMoNgA"), "MOMONGA")
	gdtests.That(t, String.ToLower("MoMoNgA"), "momonga")
}

func TestGodotCaseCompare(t *testing.T) {
	gdtests.That(t, String.Comparison("MoMoNgA", "momonga") != 0, true)
	gdtests.That(t, String.ComparisonIgnoreCasing("MoMoNgA", "momonga"), 0)
}

func TestGodotNaturalCompare(t *testing.T) {
	gdtests.That(t, String.ComparisonIgnoreCasing("img2.png", "img10.png") > 0, true)
	gdtests.That(t, String.ComparisonStrictNatural("img2.png", "img10.png") < 0, true)
}

func TestGodotFileCompare(t *testing.T) {
	gdtests.That(t, String.ComparisonIgnoreCasing("_img2.png", "img10.png") > 0, true)
	gdtests.That(t, String.ComparisonStrictNaturalPrioritizePeriodsAndUnderscores("_img2.png", "img10.png") < 0, true)
	gdtests.That(t, String.ComparisonStrictNaturalPrioritizePeriodsAndUnderscores("_img2.png", ".img10.png") > 0, true)
	gdtests.That(t, String.ComparisonStrictNaturalPrioritizePeriodsAndUnderscores("img2.png", "img3.png") < 0, true)
}

func TestGodotHexEncodeBuffer(t *testing.T) {
	gdtests.That(t, String.EncodeHex[string](string([]byte{0x45, 0xE3, 0x81, 0x8A, 0x8F, 0xE3})), "45e3818a8fe3")
}

func TestGodotSubstr(t *testing.T) {
	gdtests.That(t, String.StartingFrom("Killer Baby", 3), "ler Baby")
	gdtests.That(t, String.Slice("Killer Baby", 3, 7), "ler ")
}

func TestGodotFind(t *testing.T) {
	s := "Pretty Woman Woman"
	gdtests.That(t, String.FindStrict("tty", s), 3)
	gdtests.That(t, String.FindStrict("Revenge of the Monster Truck", s), -1)
	gdtests.That(t, String.FindStrict("", s), -1)
	gdtests.That(t, String.FindStrict("Pretty Woman Woman", s), 0)
	gdtests.That(t, String.FindStrict("WOMAN", s), -1)
	gdtests.That(t, String.FindLastStrict(s, ""), -1)
	gdtests.That(t, String.FindLastStrict(s, "foo"), -1)
	gdtests.That(t, String.FindLastStrict(s, "Pretty Woman Woman"), 0)
	gdtests.That(t, String.FindLastStrict(s, "man"), 15)
	gdtests.That(t, String.FindLastStrict(s, "WOMAN"), -1)
}

func TestGodotPart1Omitted(t *testing.T) {
	t.Run("omitted: latin1/wchar/char32 assignment", func(t *testing.T) {
		t.Skip(`Go strings are UTF-8; String::latin1/wchar_t construction has no equivalent: String::latin1(Span("Sheep", 3))`)
	})
	t.Run("omitted: append_utf8/append_utf16 error returns", func(t *testing.T) {
		t.Skip(`String.UTF8/UTF16 return no Error and do not report invalid data: CHECK(err == ERR_INVALID_DATA)`)
	})
	t.Run("omitted: size() includes NUL", func(t *testing.T) {
		t.Skip(`String.Size returns byte length without the terminating NUL: CHECK(String("Mellon").size() == 7)`)
	})
	t.Run("omitted: operator[] assignment", func(t *testing.T) {
		t.Skip(`Go strings are immutable: a[0] = 'S'`)
	})
	t.Run("omitted: find/rfind from parameter", func(t *testing.T) {
		t.Skip(`FindStrict/FindLastStrict have no from parameter: MULTICHECK_STRING_INT_EQ(s, find, "Wo", 9, 13)`)
	})
}
