//go:build !generate

package gd_test

import (
	"testing"
	"unsafe"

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
	if node := gdunsafe.TypeByName("Node"); node.Variant() != variant.TypeObject || node.Class() != gdunsafe.ClassByName("Node") {
		t.Fatal("Node by name is not the type of a Node")
	}
	frame := gdunsafe.TypeByName("AudioFrame")
	name := frame.Name()
	if got := gdunsafe.UTF8.EncodeToString(name); got != "AudioFrame" || frame.Size() != 8 {
		t.Fatalf("AudioFrame by name is %q, of %d bytes", got, frame.Size())
	}
	gdunsafe.Free(name)
	if variantType := gdunsafe.TypeByName("Variant"); variantType.Variant() != variant.TypeNil || variantType.Size() != int(unsafe.Sizeof(gdunsafe.Variant{})) {
		t.Fatal("Variant by name is not nil's type, the size of a variant")
	}
	if gdunsafe.ClassByName("Node") == (gdunsafe.Class{}) {
		t.Fatal("no Node class")
	}
	if gdunsafe.ClassByName("NoSuchClassAnywhere") != (gdunsafe.Class{}) {
		t.Fatal("a class that does not exist was found")
	}
}
