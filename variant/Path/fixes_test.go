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

func TestFileIsAbsolute(t *testing.T) {
	// Godot String::is_absolute_path: first char '/' or '\', or contains
	// ":/" or ":\". ToFile.IsAbsolute's doc comment promises the same.
	for _, c := range []struct {
		path string
		want bool
	}{
		{"res://foo/bar.gd", true}, {"user://save.dat", true}, {`C:\foo\bar`, true},
		{"/foo/bar", true}, {`\foo`, true}, {"foo/bar", false}, {"./foo", false}, {"", false}, {"/", true},
	} {
		if got := Path.AsFile(c.path).IsAbsolute(); got != c.want {
			t.Errorf("IsAbsolute(%q) = %v, want %v", c.path, got, c.want)
		}
		if got := Path.AsFile(c.path).IsRelative(); got == c.want {
			t.Errorf("IsRelative(%q) = %v, want %v", c.path, got, !c.want)
		}
	}
}
