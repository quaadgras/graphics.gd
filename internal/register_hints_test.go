//go:build !generate

package gd_test

import (
	"strings"
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Resource"
	"graphics.gd/classdb/Texture2D"
)

type TestingHintResource struct {
	Resource.Extension[TestingHintResource]
}

type TestingPropertyHints struct {
	Node.Extension[TestingPropertyHints]

	Plain     string   `multiline:""`
	Monospace string   `multiline:"monospace,no_wrap"`
	Lines     []string `multiline:""`

	Names     map[int]string
	Flags     map[bool]float32
	Notes     map[int]string      `multiline:""`
	Lists     map[string][]string `multiline:"no_wrap"`
	Loose     map[string]any
	EnumKey   map[CustomEnum]int
	EnumValue map[string]CustomEnum
	Textures  map[string]Texture2D.Instance
	Resources map[string]*TestingHintResource
	Nodes     map[string]Node.Instance
	Nested    map[string]map[string]int
}

func init() {
	classdb.Register[TestingHintResource]()
	classdb.Register[TestingPropertyHints]()
}

// What the editor shows for a field is up to the hint, which it has from the
// field's type and tags. The numbers are those of Variant.Type and PropertyHint.
func TestPropertyHints(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		var wanted = map[string]struct {
			hint   int
			string string
		}{
			"plain":      {18, ""},
			"monospace":  {18, "monospace,no_wrap"},
			"lines":      {23, "4/18:"},
			"names":      {38, "2/0:;4/0:"},
			"flags":      {38, "1/0:;3/0:"},
			"notes":      {38, "2/0:;4/18:"},
			"lists":      {38, "4/0:;34/23:4/18:no_wrap"},
			"loose":      {38, "4/0:;0/0:"},
			"enum_key":   {38, "2/2:ONE:0,TWO:1,THREE:2;2/0:"},
			"enum_value": {38, "4/0:;2/2:ONE:0,TWO:1,THREE:2"},
			"textures":   {38, "4/0:;24/17:Texture2D"},
			"resources":  {38, "4/0:;24/17:TestingHintResource"},
			"nodes":      {38, "4/0:;24/34:Node"},
			"nested":     {38, "4/0:;27/0:"},
		}
		for _, property := range ClassDB.ClassGetPropertyList("TestingPropertyHints", true) {
			want, ok := wanted[property.Name]
			if !ok {
				continue
			}
			delete(wanted, property.Name)
			// (An empty string of a property list has a NUL, for any class.)
			got := strings.TrimRight(property.HintString, "\x00")
			if int(property.Hint) != want.hint || got != want.string {
				t.Errorf("%s has the hint %d %q, wanted %d %q", property.Name, int(property.Hint), got, want.hint, want.string)
			}
		}
		for name := range wanted {
			t.Errorf("class has no property %q", name)
		}
	})
}
