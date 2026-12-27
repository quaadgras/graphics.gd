package String_test

import (
	"testing"

	"graphics.gd/variant/String"
)

func TestToUTF16RoundTrip(t *testing.T) {
	// Godot test_string.cpp "[String] UTF16": utf16 round-trip preserves the string.
	s := "E \u304a\u360f\u3088\u3046\U0001F3A4"
	if got := String.UTF16[[]byte](String.ToUTF16(s)); got != s {
		t.Errorf("UTF16(ToUTF16(%q)) = %q", s, got)
	}
}

func TestFileCompareLeadingUnderscore(t *testing.T) {
	// Godot file_cmp_common only special-cases leading '_' sequences:
	// "_img2.png" sorts after ".img10.png" (period beats underscore at the
	// front), before letters.
	if got := String.ComparisonStrictNaturalPrioritizePeriodsAndUnderscores("_img2.png", ".img10.png"); got <= 0 {
		t.Errorf("filecasecmp _img2.png vs .img10.png = %d, want > 0", got)
	}
	if got := String.ComparisonStrictNaturalPrioritizePeriodsAndUnderscores("_img2.png", "img10.png"); got >= 0 {
		t.Errorf("filecasecmp _img2.png vs img10.png = %d, want < 0", got)
	}
	if got := String.ComparisonNaturalPrioritizePeriodsAndUnderscores("_img2.png", ".img10.png"); got <= 0 {
		t.Errorf("filenocasecmp _img2.png vs .img10.png = %d, want > 0", got)
	}
}

func TestFindEmptyNeedle(t *testing.T) {
	// Godot String::find returns -1 for an empty needle.
	if got := String.FindStrict("", "Pretty Woman"); got != -1 {
		t.Errorf("FindStrict(\"\") = %d, want -1", got)
	}
	if got := String.FindIndex("Pretty Woman", ""); got != -1 {
		t.Errorf("FindIndex(\"\") = %d, want -1", got)
	}
}

func TestFindLastEmptyNeedle(t *testing.T) {
	if got := String.FindLast("Pretty Whale", ""); got != -1 {
		t.Errorf("FindLast(\"\") = %d, want -1", got)
	}
	if got := String.FindLast("Pretty Whale", "WHA"); got != 7 {
		t.Errorf("FindLast(WHA) = %d, want 7 (case-insensitive)", got)
	}
}

func TestDecimalIntegralHasPoint(t *testing.T) {
	// Godot String::num(0) == "0.0": integral values keep a decimal point.
	if got := String.Decimal(0.0); got != "0.0" {
		t.Errorf("Decimal(0) = %q, want \"0.0\"", got)
	}
	if got := String.Decimal(42.0); got != "42.0" {
		t.Errorf("Decimal(42) = %q, want \"42.0\"", got)
	}
}

func TestToIntSignToggling(t *testing.T) {
	// Godot _to_int: '-' toggles the sign while no digits have been seen.
	for _, c := range []struct {
		in   string
		want int
	}{{"--45", 45}, {"---46", -46}, {"-7-2", -72}, {"- 1123412", -1123412}} {
		if got := String.ToInt(c.in); got != c.want {
			t.Errorf("ToInt(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestHexToIntegerSignAndPrefix(t *testing.T) {
	// Godot hex_to_int handles "-0xf" and rejects trailing junk.
	for _, c := range []struct {
		in   string
		want int
	}{{"-0xf", -15}, {"0XFFAE", 0xFFAE}, {"ff ", 0}, {"+ff", 0}, {"0x", 0}} {
		if got := String.HexToInteger(c.in); got != c.want {
			t.Errorf("HexToInteger(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestBinaryToIntegerStrict(t *testing.T) {
	// Godot bin_to_int: any character other than 0/1 (after sign and an
	// optional 0b prefix) makes the whole string invalid (0).
	for _, c := range []struct {
		in   string
		want int
	}{{"0b", 0}, {"-0b11", -3}, {"0b1010", 10}, {"11 ", 0}, {"b12", 0}, {"0bqwerty", 0}} {
		if got := String.BinaryToInteger(c.in); got != c.want {
			t.Errorf("BinaryToInteger(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestExtractFloatsParsesPrefix(t *testing.T) {
	// Godot split_floats uses to_float, which stops at the first
	// non-number character: "2.3 4.5" contributes 2.3.
	got := String.ExtractFloats(";", "1.2;2.3 4.5")
	if len(got) != 2 || float64(got[1]) < 2.299 || float64(got[1]) > 2.301 {
		t.Errorf("ExtractFloats = %v, want [1.2 2.3]", got)
	}
}

func TestToFloatLeadingSpace(t *testing.T) {
	if got := float64(String.ToFloat(" -0.0001")); got != -0.0001 && got < -0.00011 || got > -0.00009 {
		t.Errorf("ToFloat(\" -0.0001\") = %v, want about -0.0001", got)
	}
}

func TestPadDecimals(t *testing.T) {
	if got := String.PadDecimals("10.10", 4); got != "10.1000" {
		t.Errorf("PadDecimals(10.10, 4) = %q, want \"10.1000\"", got)
	}
	if got := String.PadDecimals("10.10", 1); got != "10.1" {
		t.Errorf("PadDecimals(10.10, 1) = %q, want \"10.1\"", got)
	}
}

func TestCountEmptyNeedle(t *testing.T) {
	if got := String.CountStrict("", "Test"); got != 0 {
		t.Errorf("CountStrict(\"\") = %d, want 0", got)
	}
	if got := String.Count("", "Test"); got != 0 {
		t.Errorf("Count(\"\") = %d, want 0", got)
	}
}

func TestIndentFirstLine(t *testing.T) {
	if got := String.Indent("aaa\nbbb", "\t"); got != "\taaa\n\tbbb" {
		t.Errorf("Indent = %q, want first line prefixed", got)
	}
	if got := String.Indent("empty\n\nline", "\t"); got != "\tempty\n\n\tline" {
		t.Errorf("Indent with empty line = %q, want empty line unprefixed", got)
	}
}

func TestDedentCommonIndent(t *testing.T) {
	if got := String.Dedent("      aaa\n    bbb"); got != "aaa\nbbb" {
		t.Errorf("Dedent = %q, want \"aaa\\nbbb\"", got)
	}
}

func TestSimplifyPath(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`C:\Godot\project\test.tscn`, "C:/Godot/project/test.tscn"},
		{"res://folder/../folder/../texture.png", "res://texture.png"},
		{"res://folder/sub/../../texture.png", "res://texture.png"},
		{"res://../../texture.png", "res://../../texture.png"},
		{"/Godot/project/test.xscn", "/Godot/project/test.xscn"},
		{"../Godot/project/test.scn", "../Godot/project/test.scn"},
	} {
		if got := String.SimplifyPath(c.in); got != c.want {
			t.Errorf("SimplifyPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCaseConversionsCompoundWords(t *testing.T) {
	if got := String.ToCamelCase("2db"); got != "2Db" {
		t.Errorf("ToCamelCase(2db) = %q, want \"2Db\"", got)
	}
	if got := String.ToSnakeCase("_physics_process"); got != "_physics_process" {
		t.Errorf("ToSnakeCase(_physics_process) = %q, want \"_physics_process\"", got)
	}
	if got := String.Capitalize("2D"); got != "2d" {
		t.Errorf("Capitalize(2D) = %q, want \"2d\"", got)
	}
	if got := String.ToPascalCase("Node2DPosition"); got != "Node2dPosition" {
		t.Errorf("ToPascalCase(Node2DPosition) = %q, want \"Node2dPosition\"", got)
	}
}

func TestEncodeURISpace(t *testing.T) {
	if got := String.EncodeURI("Godot Engine:'docs'"); got != "Godot%20Engine%3A%27docs%27" {
		t.Errorf("EncodeURI = %q, want %%20 for space", got)
	}
}

func TestReverseASCII(t *testing.T) {
	if got := String.Reverse("Abcd"); got != "dcbA" {
		t.Errorf("Reverse = %q, want \"dcbA\"", got)
	}
}

func TestIsValidHexNumberFix(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{{"-30", true}, {"1e2", true}, {"1e2e3", true}, {"0xAB", false}, {"AB", true}, {"1E2", true}, {"1E-2", false}} {
		if got := String.IsValidHexNumber(c.in); got != c.want {
			t.Errorf("IsValidHexNumber(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestHumanReadableSizeKiB(t *testing.T) {
	if got := String.HumanReadableSize(1025); got != "1.00 KiB" {
		t.Errorf("HumanReadableSize(1025) = %q, want \"1.00 KiB\"", got)
	}
}

func TestUnescapeXMLEntities(t *testing.T) {
	if got := String.Unescape("&quot;&amp;&apos;&lt;&gt;"); got != `"&'<>` {
		t.Errorf("Unescape entities = %q, want %q", got, `"&'<>`)
	}
	if got := String.Unescape("&#x41;&#66;"); got != "AB" {
		t.Errorf("Unescape numeric entities = %q, want \"AB\"", got)
	}
}
