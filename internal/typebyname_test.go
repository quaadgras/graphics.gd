//go:build !generate

package gd_test

import (
	"testing"

	gdunsafe "graphics.gd"
	"graphics.gd/variant"
)

// TestTypeByName looks types and classes up by name, which the web does its
// own way.
func TestTypeByName(t *testing.T) {
	for name, want := range map[string]variant.Type{
		"bool":               variant.TypeBool,
		"Vector2":            variant.TypeVector2,
		"PackedVector4Array": variant.TypePackedVector4Array,
		"Vector9":            variant.TypeNil,
	} {
		if got := gdunsafe.TypeByName(name).Variant(); got != want {
			t.Fatalf("TypeByName(%q) = %v, not %v", name, got, want)
		}
	}
	if gdunsafe.ClassByName("Node") == (gdunsafe.Class{}) {
		t.Fatal("no Node class")
	}
	if gdunsafe.ClassByName("NoSuchClassAnywhere") != (gdunsafe.Class{}) {
		t.Fatal("a class that does not exist was found")
	}
}
