package Path_test

import (
	"testing"

	"graphics.gd/variant/Path"
)

func TestElementOutOfRange(t *testing.T) {
	// Godot NodePath::get_name returns "" for an invalid index.
	p := Path.AsNode("A/B:prop:sub")
	if got := p.Element(2).String(); got != "" {
		t.Errorf("Element(2) = %q, want \"\"", got)
	}
	if got := p.Element(-1).String(); got != "" {
		t.Errorf("Element(-1) = %q, want \"\"", got)
	}
}

func TestNameOutOfRange(t *testing.T) {
	// Godot NodePath::get_subname returns "" for an invalid index.
	p := Path.AsNode("A/B:prop:sub")
	if got := p.Name(2).String(); got != "" {
		t.Errorf("Name(2) = %q, want \"\"", got)
	}
	if got := p.Name(-1).String(); got != "" {
		t.Errorf("Name(-1) = %q, want \"\"", got)
	}
}

func TestPrefixedWithSelectorAbsoluteAndEmpty(t *testing.T) {
	// Godot get_as_property_path: "/root/Sprite2D" -> ":root/Sprite2D"
	// (leading slash dropped), and an empty path stays empty.
	if got := Path.AsNode("/root/Sprite2D").PrefixedWithSelector().String(); got != ":root/Sprite2D" {
		t.Errorf("PrefixedWithSelector(/root/Sprite2D) = %q, want \":root/Sprite2D\"", got)
	}
	if got := Path.AsNode("").PrefixedWithSelector().String(); got != "" {
		t.Errorf("PrefixedWithSelector(\"\") = %q, want \"\"", got)
	}
	if got := Path.AsNode("A/B:prop").PrefixedWithSelector().String(); got != ":A/B:prop" {
		t.Errorf("PrefixedWithSelector(A/B:prop) = %q, want \":A/B:prop\"", got)
	}
}
