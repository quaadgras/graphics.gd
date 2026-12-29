//go:build !generate

package gd_test

import (
	"testing"

	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/GDScript"
	"graphics.gd/classdb/Node"
	"graphics.gd/variant"
	"graphics.gd/variant/Object"
)

// An empty string stays an empty string, in the fields of a struct that the
// engine's dictionary becomes, and as a variant that is passed to the engine.
func TestEmptyString(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		var found bool
		for _, property := range ClassDB.ClassGetPropertyList("Node", true) {
			if property.Name != "name" {
				continue
			}
			found = true
			if property.ClassName != "" || property.HintString != "" {
				t.Errorf("name has the class %q and the hint %q, wanted both empty", property.ClassName, property.HintString)
			}
		}
		if !found {
			t.Error("Node has no property name")
		}

		node := Node.New()
		defer Object.Free(node)
		script := GDScript.New().AsScript()
		script.SetSourceCode("extends Node\nfunc type_name(value): return type_string(typeof(value))")
		if err := script.Reload(); err != nil {
			t.Fatal(err)
		}
		Object.Instance(node.AsObject()).SetScript(script)
		for _, empty := range []any{"", variant.New("")} {
			if got := Object.Call(node, "type_name", empty); got != "String" {
				t.Errorf("an empty %T is a %v in the engine, wanted a String", empty, got)
			}
		}
	})
}
