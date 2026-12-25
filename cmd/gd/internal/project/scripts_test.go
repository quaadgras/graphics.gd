package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

// The scripts of a project are registered, and a main function written, in
// files that are generated outside of the project.
func TestGenerateScripts(t *testing.T) {
	dir := t.TempDir()
	gdpaths.Lib = t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/game\n\nrequire graphics.gd v0.0.0\n")
	write("project.godot", "")
	write("player_ship.go", "package main\n\ntype Helper struct {\n\tNode.Extension[Helper]\n}\n\ntype PlayerShip struct {\n\tNode.Extension[PlayerShip]\n}\n")
	write("class.go", "package main\n\ntype Class struct {\n\tNode.Extension[Class]\n}\n\nfunc init() { classdb.Register[Class]() }\n")
	write("enemies/slime.go", "package enemies\n\ntype Slime struct {\n\tNode.Extension[Slime]\n}\n")
	write("manual/thing.go", "package manual\n\ntype Thing struct {\n\tNode.Extension[Thing]\n}\n\nfunc init() { Script.Register[Thing](\"res://manual/thing.go\") }\n")
	write("addons/other/tool.go", "package other\n\ntype Tool struct {\n\tNode.Extension[Tool]\n}\n")
	write("releases/.gdignore", "")
	write("releases/old.go", "package old\n\ntype Old struct {\n\tNode.Extension[Old]\n}\n")
	Directory, GraphicsDirectory = dir, dir
	replace, err := GenerateScripts()
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		path, ok := replace[filepath.Join(dir, filepath.FromSlash(name), scriptsFile)]
		if !ok {
			t.Fatalf("nothing generated for %q: %v", name, replace)
		}
		if strings.HasPrefix(path, dir) {
			t.Fatalf("%s is generated in the project", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if len(replace) != 2 {
		t.Errorf("generated %d files, want 2: %v", len(replace), replace)
	}
	root := read("")
	for _, want := range []string{
		"package main\n",
		`Script.Register[PlayerShip]("res://player_ship.go")`,
		`_ "example.com/game/enemies"`,
		"func main() {",
	} {
		if !strings.Contains(root, want) {
			t.Errorf("the main package's file is missing %q:\n%s", want, root)
		}
	}
	for _, unwanted := range []string{"Class]", "Helper]", "manual", "addons", "releases"} {
		if strings.Contains(root, unwanted) {
			t.Errorf("the main package's file has %q:\n%s", unwanted, root)
		}
	}
	if enemies := read("enemies"); !strings.Contains(enemies, `Script.Register[Slime]("res://enemies/slime.go")`) || !strings.Contains(enemies, "package enemies\n") {
		t.Errorf("enemies:\n%s", enemies)
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, "*"+scriptsFile)); len(entries) > 0 {
		t.Errorf("generated files in the project: %v", entries)
	}

	// a main function that was written is the project's.
	write("main.go", "package main\n\nfunc main() {}\n")
	replace, err = GenerateScripts()
	if err != nil {
		t.Fatal(err)
	}
	if root := read(""); strings.Contains(root, "func main()") || strings.Contains(root, "graphics.gd/startup") {
		t.Errorf("a second main function was generated:\n%s", root)
	}
}

// A Godot project with Go files of package main that was copied into the
// graphics directory of a module is built as a package the program imports.
func TestGenerateScriptsCopiedProject(t *testing.T) {
	dir := t.TempDir()
	gdpaths.Lib = t.TempDir()
	graphics := filepath.Join(dir, "graphics")
	if err := os.MkdirAll(graphics, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":                 "module example.com/game\n\nrequire graphics.gd v0.0.0\n",
		"graphics/project.godot": "",
		"graphics/player.go":     "// the player\npackage main\n\ntype Player struct {\n\tNode.Extension[Player]\n}\n",
		"graphics/main.go":       "package main\n\nfunc main() {}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Directory, GraphicsDirectory = dir, graphics
	replace, err := GenerateScripts()
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		path, ok := replace[filepath.Join(dir, filepath.FromSlash(name))]
		if !ok {
			t.Fatalf("nothing generated for %q: %v", name, replace)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got, want := read("graphics/player.go"), strings.Replace(files["graphics/player.go"], "package main", "package graphics", 1); got != want {
		t.Errorf("player.go is built as:\n%s", got)
	}
	if got := read("graphics/main.go"); !strings.HasPrefix(got, "package graphics\n") {
		t.Errorf("main.go is built as:\n%s", got)
	}
	if got := read("graphics/" + scriptsFile); !strings.Contains(got, "package graphics\n") || !strings.Contains(got, `Script.Register[Player]("res://player.go")`) {
		t.Errorf("the scripts of graphics:\n%s", got)
	}
	if got := read(scriptsFile); !strings.Contains(got, `_ "example.com/game/graphics"`) || !strings.Contains(got, "func main() {") {
		t.Errorf("the main package:\n%s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(graphics, "player.go")); string(data) != files["graphics/player.go"] {
		t.Error("the project's player.go was changed")
	}
}

// A main.go that does not parse, as it is being written, still has a main
// function as far as gd knows: the compiler is to report what is wrong with
// it, not that a generated one is there too.
func TestGenerateScriptsBrokenMain(t *testing.T) {
	dir := t.TempDir()
	gdpaths.Lib = t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module example.com/game\n\nrequire graphics.gd v0.0.0\n",
		"main.go": "package main\n\nfunc main() {\n\tnope(\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Directory, GraphicsDirectory = dir, filepath.Join(dir, "graphics")
	if err := os.MkdirAll(GraphicsDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	replace, err := GenerateScripts()
	if err != nil {
		t.Fatal(err)
	}
	if len(replace) != 0 {
		t.Errorf("generated %v beside a main.go that does not parse", replace)
	}
}
