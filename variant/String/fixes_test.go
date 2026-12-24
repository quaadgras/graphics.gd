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
