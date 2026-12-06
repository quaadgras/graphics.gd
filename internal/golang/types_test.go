//go:build editor

package golang

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const typed = `package main

import (
	"fmt"
	"strings"
)

type Thing struct {
	Inner
	Count int
	name  string
}

type Inner struct{ Deep bool }

func (t *Thing) Grow(by int) int { return t.Count + by }

func helper(t Thing) {
	label := strings.ToUpper(t.name)
	fmt.Println(label)
}
`

// project writes a package to check, with the export data of what it
// imports listed as gd lists it.
func project(t *testing.T) string {
	dir := t.TempDir()
	list, err := exec.Command("go", "list", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}}={{.Export}}{{end}}", "fmt", "strings").Output()
	if err != nil {
		t.Skip(err)
	}
	os.WriteFile(filepath.Join(dir, "library.wasm.exports"), list, 0o644)
	os.WriteFile(filepath.Join(dir, "other.go"), []byte("package main\n\nfunc other() Thing { return Thing{} }\n"), 0o644)
	return filepath.Join(dir, "thing.go")
}

func TestTypeErrors(t *testing.T) {
	name := project(t)
	if problems, ok := typeErrors(name, typed); !ok || len(problems) != 0 {
		t.Fatal(ok, problems)
	}
	broken := strings.Replace(typed, "t.Count + by", "t.Count + t.name", 1)
	problems, ok := typeErrors(name, broken)
	if !ok || len(problems) != 1 || problems[0].line != 16 || !strings.Contains(problems[0].message, "mismatched types") {
		t.Fatal(ok, problems)
	}
	// a package that the project has not been built with is no error.
	unbuilt := strings.Replace(typed, `"fmt"`, "\"fmt\"\n\t\"net/http\"", 1) + "\nvar _ = http.StatusOK\n"
	if problems, ok := typeErrors(name, unbuilt); !ok || len(problems) != 0 {
		t.Fatal(ok, problems)
	}
}

func TestTypeComplete(t *testing.T) {
	name := project(t)
	complete := func(old, new string) (string, string) {
		before, after, _ := strings.Cut(strings.Replace(typed, old, new, 1), cursor)
		candidates, hint, ok := typeComplete(name, before, after)
		if !ok {
			t.Fatal(new)
		}
		var names []string
		for _, candidate := range candidates {
			names = append(names, candidate.name)
		}
		return " " + strings.Join(names, " ") + " ", hint
	}
	for _, check := range []struct{ old, new, want, hint string }{
		{"fmt.Println(label)", "t." + cursor, " Inner Count name Deep Grow ", ""},
		{"fmt.Println(label)", "other().Gr" + cursor, " Inner Count name Deep Grow ", ""},
		{"fmt.Println(label)", "fmt.Println(strings.Rep" + cursor + ")", " Repeat ", "Println(a ...any) (n int, err error)"},
		{"fmt.Println(label)", "t.Grow(" + cursor + ")", " label t helper other Thing fmt len ", "Grow(by int) int"},
	} {
		names, hint := complete(check.old, check.new)
		for _, want := range strings.Fields(check.want) {
			if !strings.Contains(names, " "+want+" ") {
				t.Fatalf("%q: missing %q in %q", check.new, want, names)
			}
		}
		if hint != check.hint {
			t.Fatalf("%q: hint %q", check.new, hint)
		}
	}
	if names, _ := complete("label := strings", cursor+"\n\tlabel := strings"); strings.Contains(names, " label ") {
		t.Fatal(names) // it is declared further on.
	}
}

func TestTypeLookup(t *testing.T) {
	name := project(t)
	at := func(text string) int { return strings.Index(typed, text) + 1 }
	if def, ok := typeLookup(name, typed, at("Count + by")); !ok || !def.Local || def.Line != 10 || def.File != name {
		t.Fatalf("%+v", def)
	}
	if def, ok := typeLookup(name, typed, at("ToUpper")); !ok || def.Local || def.Package != "strings" || def.Name != "ToUpper" || !def.Func {
		t.Fatalf("%+v", def)
	}
	if def, ok := typeLookup(name, typed, at("strings.ToUpper")); !ok || def.Package != "strings" || def.Name != "" {
		t.Fatalf("%+v", def)
	}
}
