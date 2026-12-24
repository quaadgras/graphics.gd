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
