//go:build editor

package golang

import (
	"strings"
	"testing"

	"graphics.gd/internal/gdclass"
	"graphics.gd/variant/Object"
)

const orbit = `package main

import (
	"fmt"

	"graphics.gd/classdb/Sprite2D"
)

type Orbit struct {
	Sprite2D.Extension[Orbit]

	Radius float64
	speed  float64
}

func (o *Orbit) Ready() {
	fmt.Println(o.Radius)
}

func helper() {}
`

func TestValidate(t *testing.T) {
	var l Language
	if v := l.Validate(orbit, "orbit.go", true, true, true, true); !v.Valid || len(v.Errors) != 0 || strings.Join(v.Functions, " ") != "Ready:16 helper:20" {
		t.Fatalf("%+v", v)
	}
	broken := strings.Replace(orbit, "Ready() {", "Ready( {", 1)
	if v := l.Validate(broken, "orbit.go", true, true, true, true); v.Valid || len(v.Errors) == 0 || v.Errors[0].Line != 16 {
		t.Fatalf("%+v", v)
	}
}

func TestFunctions(t *testing.T) {
	var l Language
	if line := l.FindFunction("_ready", orbit); line != 16 {
		t.Fatal(line)
	}
	if line := l.FindFunction("_on_button_pressed", orbit); line != -1 {
		t.Fatal(line)
	}
	got := l.MakeFunction("", "_on_button_pressed", []string{"count:int", "ratio:float", "name:String", "extra_arg_0:Vector2", "type:bool"})
	want := "func (self *Orbit) OnButtonPressed(count int, ratio float64, name string, extra_arg_0 Vector2.XY, arg4 bool) {\n}\n"
	if got != want {
		t.Fatalf("%q", got)
	}
	if line := l.FindFunction("_on_button_pressed", orbit+"\n"+got); line != 22 {
		t.Fatal(line)
	}
}

func TestValidatePath(t *testing.T) {
	var l Language
	for path, ok := range map[string]bool{"res://orbit.go": true, "res://orbit_test.go": false, "res://_orbit.go": false} {
		if (l.ValidatePath(path) == "") != ok {
			t.Fatal(path)
		}
	}
}

func TestAutoIndent(t *testing.T) {
	var l Language
	messy := "package main\n\nfunc f() {\nif true {\n        g()\n}\n}\n"
	want := "package main\n\nfunc f() {\n\tif true {\n\t\tg()\n\t}\n}\n"
	if got := l.AutoIndentCode(messy, 0, 6); got != want {
		t.Fatalf("%q", got)
	}
	// only the lines asked for.
	if got := l.AutoIndentCode(messy, 3, 3); got != "package main\n\nfunc f() {\n\tif true {\n        g()\n}\n}\n" {
		t.Fatalf("%q", got)
	}
	// code that does not parse is indented by its brackets, with as many lines.
	broken := "package main\n\nfunc f() {\nswitch x {\ncase 1:\ng(\n1,\n)\n}\nvar =\n}\n"
	want = "package main\n\nfunc f() {\n\tswitch x {\n\tcase 1:\n\t\tg(\n\t\t\t1,\n\t\t)\n\t}\n\tvar =\n}\n"
	if got := l.AutoIndentCode(broken, 0, 10); got != want {
		t.Fatalf("%q", got)
	}
}

func TestComplete(t *testing.T) {
	var l Language
	names := func(code string) string {
		var all []string
		for _, option := range l.CompleteCode(code, "orbit.go", Object.Nil).Options {
			all = append(all, option.Display)
		}
		return " " + strings.Join(all, " ") + " "
	}
	anywhere := names(strings.Replace(orbit, "fmt.Println(o.Radius)", "he"+cursor, 1))
	for _, want := range []string{" helper ", " Orbit ", " fmt ", " Sprite2D ", " o ", " return ", " string ", " len "} {
		if !strings.Contains(anywhere, want) {
			t.Fatalf("missing %q in %q", want, anywhere)
		}
	}
	if strings.Contains(anywhere, " Println ") || strings.Contains(anywhere, " Radius ") || strings.Contains(anywhere, " Ready ") || strings.Contains(anywhere, " main ") || strings.Contains(anywhere, " he_ ") {
		t.Fatal(anywhere)
	}
}

func TestDocumentation(t *testing.T) {
	code := strings.Replace(orbit, "type Orbit struct", "// Orbit moves its sprite in a circle,\n// around where the scene put it.\n//\n// See [Sprite2D].\ntype Orbit struct", 1)
	code = strings.Replace(code, "Radius float64", "Radius float64 // of the circle", 1)
	code = strings.Replace(code, "func (o *Orbit) Ready()", "// Ready notes where the sprite is.\nfunc (o *Orbit) Ready()", 1)
	code += "\n// Reset puts the sprite back.\nfunc (o *Orbit) Reset(at Vector2.XY, by *Orbit) bool { return true }\n"
	docs := documentation("res://orbit.go", code, gdclass.ScriptInfo{})
	if len(docs) != 1 {
		t.Fatal(docs)
	}
	doc := docs[0]
	if doc.Name != "Orbit" || doc.Inherits != "Sprite2D" || !doc.IsScriptDoc || doc.BriefDescription != "Orbit moves its sprite in a circle, around where the scene put it." || doc.Description != "See [lb]Sprite2D]." {
		t.Fatalf("%+v", doc)
	}
	if len(doc.Properties) != 1 || doc.Properties[0].Name != "radius" || doc.Properties[0].Type != "float" || doc.Properties[0].Description != "of the circle" {
		t.Fatalf("%+v", doc.Properties)
	}
	if len(doc.Methods) != 2 || doc.Methods[0].Name != "_ready" || doc.Methods[0].Description != "Ready notes where the sprite is." ||
		doc.Methods[1].Name != "reset" || doc.Methods[1].ReturnType != "bool" || len(doc.Methods[1].Arguments) != 2 || doc.Methods[1].Arguments[0].Type != "Vector2" {
		t.Fatalf("%+v", doc.Methods)
	}
}
