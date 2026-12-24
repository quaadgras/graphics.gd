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
	"math"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Float"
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

func TestGodotFindCaseInsensitive(t *testing.T) {
	s := "Pretty Whale Whale"
	gdtests.That(t, String.FindIndex(s, "WHA"), 7)
	gdtests.That(t, String.FindIndex(s, "Revenge of the Monster SawFish"), -1)
	gdtests.That(t, String.FindIndex(s, ""), -1)
	gdtests.That(t, String.FindIndex(s, "wha"), 7)
	gdtests.That(t, String.FindIndex(s, "Wha"), 7)
	gdtests.That(t, String.FindLast(s, "WHA"), 13)
	gdtests.That(t, String.FindLast(s, ""), -1)
	gdtests.That(t, String.FindLast(s, "wha"), 13)
}

func TestGodotFindAndReplace(t *testing.T) {
	gdtests.That(t, String.ReplaceStrict("Happy Birthday, Anna!", "Birthday", "Halloween"), "Happy Halloween, Anna!")
	gdtests.That(t, String.Replace("HappY BirthdaY, Anna!", "Y", "Y"), "HappY BirthdaY, Anna!")
}

func TestGodotReplaceChar(t *testing.T) {
	gdtests.That(t, String.ReplaceRune("Banana", 'n', 'x'), "Baxaxa")
	gdtests.That(t, String.ReplaceRune("Banana", 0, 'x'), "Banana")
}

func TestGodotReplaceChars(t *testing.T) {
	gdtests.That(t, String.ReplaceRunes("Banana", "Bn", 'x'), "xaxaxa")
	gdtests.That(t, String.ReplaceRunes("Banana", "", 'x'), "Banana")
}

func TestGodotInsertion(t *testing.T) {
	gdtests.That(t, String.Insert(" Chopin", "Who is Frederic?", 15), "Who is Frederic Chopin?")
	gdtests.That(t, String.Insert("X", "foobar", 0), "Xfoobar")
	gdtests.That(t, String.Insert("X", "foobar", 6), "foobarX")
	gdtests.That(t, String.Insert("abc", "", 0), "abc")
	gdtests.That(t, String.Insert("", "foobar", 2), "foobar")
}

func TestGodotRemoveChar(t *testing.T) {
	gdtests.That(t, String.RemoveRune("Banana", 'a'), "Bnn")
	gdtests.That(t, String.RemoveRune("Banana", 'x'), "Banana")
}

func TestGodotRemoveChars(t *testing.T) {
	gdtests.That(t, String.RemoveRunes("Banana", "Ba"), "nn")
	gdtests.That(t, String.RemoveRunes("Banana", ""), "Banana")
	gdtests.That(t, String.RemoveRunes("Banana", "xy"), "Banana")
}

func TestGodotNumberToString(t *testing.T) {
	gdtests.That(t, String.Decimal(0.0), "0.0")
	gdtests.That(t, String.Decimal(3.141593), "3.141593")
	gdtests.That(t, String.Decimal(42.100023), "42.100023")
	gdtests.That(t, String.Integer(3141593), "3141593")
	gdtests.That(t, String.Integer(-3141593), "-3141593")
	gdtests.That(t, String.Natural(uint64(4294967295)), "4294967295")
}

func TestGodotStringToInteger(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{{"1237461283", 1237461283}, {"- 22", -22}, {"0", 0}, {" - 1123412", -1123412}, {"", 0}, {"10_000_000", 10000000}, {"-1_2_3_4", -1234}, {"10__000", 10000}, {"  1  2  34 ", 1234}, {"-0", 0}, {"007", 7}, {"--45", 45}, {"---46", -46}, {"-7-2", -72}, {"0b1011", 1011}, {"0x1012", 1012}} {
		gdtests.That(t, String.ToInt(c.in), c.want)
	}
}

func TestGodotHexToInteger(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{{"0xFFAE", 0xFFAE}, {"22", 0x22}, {"0", 0}, {"AADDAD", 0xAADDAD}, {"-0xf", -0xf}, {"", 0}, {"000", 0}, {"000f", 0xf}, {"0xaA", 0xaa}, {"-ff", -0xff}, {"-", 0}, {"0XFFAE", 0xFFAE}} {
		gdtests.That(t, String.HexToInteger(c.in), c.want)
	}
	for _, in := range []string{"qwerty", "0xqwerty", "0x00qwerty", "qwerty00", "0x", "0x__", "__", "x12", "+", " ff", "ff ", "f f", "+ff", "--0x78"} {
		gdtests.That(t, String.HexToInteger(in), 0)
	}
}

func TestGodotBinToInteger(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{{"", 0}, {"0", 0}, {"0b0", 0}, {"0b1", 1}, {"0b", 0}, {"1", 1}, {"0b1010", 10}, {"-0b11", -3}, {"-1010", -10}, {"0B1010", 10}} {
		gdtests.That(t, String.BinaryToInteger(c.in), c.want)
	}
	for _, in := range []string{"qwerty", "0bqwerty", "0b00qwerty", "qwerty00", "0x__", "0b__", "__", "b12", "+", "-", "0x12ab", " 11", "11 ", "1 1", "--0b11"} {
		gdtests.That(t, String.BinaryToInteger(in), 0)
	}
}

func TestGodotStringToFloat(t *testing.T) {
	for _, c := range []struct {
		in   string
		want float64
	}{{"-12348298412.2", -12348298412.2}, {"0.05", 0.05}, {"2.0002", 2.0002}, {" -0.0001", -0.0001}, {"0", 0}, {"000", 0}, {"123", 123}, {"0.0", 0}, {"000.000", 0}, {"000.007", 0.007}, {"234__", 234}, {"3..14", 3}} {
		got := float64(String.ToFloat(c.in))
		gdtests.That(t, got-c.want < 0.00001*(1+math.Abs(c.want)) && c.want-got < 0.00001*(1+math.Abs(c.want)), true)
	}
	for _, in := range []string{"qwerty", "qwerty123", "0xffff", "0b1010", "--3.13", "__345"} {
		gdtests.That(t, float64(String.ToFloat(in)), 0.0)
	}
	t.Run("omitted: 1e308", func(t *testing.T) {
		t.Skip(`ToFloat returns Float.X (float32), which overflows to +Inf for 1e308: CHECK(String("1e308").to_float() == 1e308)`)
	})
	gdtests.That(t, Float.IsInf(String.ToFloat("1e309")), true)
	gdtests.That(t, Float.IsInf(String.ToFloat("-1e309")), true)
}

func TestGodotSlicing(t *testing.T) {
	s := "Mars,Jupiter,Saturn,Uranus"
	gdtests.That(t, String.Extract(s, ",", 0), "Mars")
	gdtests.That(t, String.Extract(s, ",", 1), "Jupiter")
	gdtests.That(t, String.Extract(s, ",", 2), "Saturn")
	gdtests.That(t, String.Extract(s, ",", 3), "Uranus")
}

func TestGodotBeginsWith(t *testing.T) {
	gdtests.That(t, String.HasPrefix("res://foobar", "res://"), true)
	gdtests.That(t, String.HasPrefix("abc", "abc"), true)
	gdtests.That(t, String.HasPrefix("abc", ""), true)
	gdtests.That(t, String.HasPrefix("", ""), true)
	gdtests.That(t, String.HasPrefix("res", "res://"), false)
	gdtests.That(t, String.HasPrefix("abcdef", "foo"), false)
	gdtests.That(t, String.HasPrefix("abc", "ax"), false)
	gdtests.That(t, String.HasPrefix("", "abc"), false)
}

func TestGodotEndsWith(t *testing.T) {
	gdtests.That(t, String.HasSuffix("res://foobar", "foobar"), true)
	gdtests.That(t, String.HasSuffix("abc", "abc"), true)
	gdtests.That(t, String.HasSuffix("abc", ""), true)
	gdtests.That(t, String.HasSuffix("", ""), true)
	gdtests.That(t, String.HasSuffix("res", "res://"), false)
	gdtests.That(t, String.HasSuffix("abcdef", "foo"), false)
	gdtests.That(t, String.HasSuffix("abc", "ax"), false)
	gdtests.That(t, String.HasSuffix("", "abc"), false)
}

func TestGodotSplitting(t *testing.T) {
	var parts []string
	for p := range String.Splits("test", "") {
		parts = append(parts, p)
	}
	gdtests.That(t, parts, []string{"t", "e", "s", "t"})
	parts = nil
	for p := range String.Splits("Mars,Jupiter,Saturn,Uranus", ",") {
		parts = append(parts, p)
	}
	gdtests.That(t, parts, []string{"Mars", "Jupiter", "Saturn", "Uranus"})
	gdtests.That(t, String.ExtractFloats(";", "1.2;2.3 4.5"), []Float.X{1.2, 2.3})
}

func TestGodotPart2Omitted(t *testing.T) {
	t.Run("omitted: find_char/rfind_char", func(t *testing.T) {
		t.Skip(`no FindChar/FindLastChar equivalent: CHECK_EQ(s.find_char('r'), 0)`)
	})
	t.Run("omitted: findmk", func(t *testing.T) {
		t.Skip(`no findmk equivalent: CHECK(s.findmk(keys, 0, &key) == 3)`)
	})
	t.Run("omitted: replace_first", func(t *testing.T) {
		t.Skip(`ReplaceStrict replaces all occurrences only: MULTICHECK_STRING_STRING_EQ(s, replace_first, "y", "Y", ...)`)
	})
	t.Run("omitted: insert out of range", func(t *testing.T) {
		t.Skip(`Go Insert panics on out-of-range positions; Godot clamps/errors: CHECK(s.insert(-100, "X") == "foobar")`)
	})
	t.Run("omitted: erase with count", func(t *testing.T) {
		t.Skip(`Go Erase removes a single character at position, not a count: s.erase(s.find("cute "), String("cute ").length())`)
	})
	t.Run("omitted: num with decimals/base, num_scientific, num_real", func(t *testing.T) {
		t.Skip(`Decimal/Integer/Natural/Scientific take no decimals or base parameters: CHECK(String::num(3.141593, 3) == "3.142")`)
	})
	t.Run("omitted: split max_parts/rsplit/split_spaces/split_ints/split_floats_mk", func(t *testing.T) {
		t.Skip(`Splits has no max_parts parameter and there is no ReverseSplit/SplitSpaces equivalent: MULTICHECK_SPLIT(s, split, ",", true, 2, ...)`)
	})
	t.Run("omitted: format with Dictionary", func(t *testing.T) {
		t.Skip(`Format takes variadic args, not a Dictionary with a placeholder: value_format.format(value_dictionary, "$_")`)
	})
	t.Run("omitted: to_int overflow clamping", func(t *testing.T) {
		t.Skip(`ToInt returns 0 on overflow via strconv.Atoi, Godot clamps to INT64_MAX: CHECK(String("999...").to_int() == INT64_MAX)`)
	})
}

func TestGodotPart3Omitted(t *testing.T) {
	t.Run("omitted: sprintf", func(t *testing.T) {
		t.Skip(`no sprintf equivalent; Format uses {placeholder} syntax, not percent-d/percent-f/percent-s: CHECK(output == String("fish 5 frog"))`)
	})
	t.Run("omitted: is_numeric", func(t *testing.T) {
		t.Skip(`no IsNumeric equivalent: CHECK(String("1.2").is_numeric())`)
	})
}
