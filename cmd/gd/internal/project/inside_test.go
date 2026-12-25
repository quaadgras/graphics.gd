package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoModule(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("none/project.godot", "")
	write("samples/go.mod", "module samples\n\nrequire graphics.gd v0.0.0\n")
	write("samples/2d/pong/graphics/project.godot", "")
	write("other/go.mod", "module other\n")
	write("other/game/project.godot", "")

	for _, test := range []struct {
		dir, want string
		fails     bool
	}{
		{dir: "none"},
		{dir: "samples", want: "samples/go.mod"},
		{dir: "samples/2d/pong", want: "samples/go.mod"},
		{dir: "other", want: "other/go.mod"},
		{dir: "other/game", fails: true},
	} {
		got, err := goModule(filepath.Join(root, test.dir))
		if test.want != "" {
			test.want = filepath.Join(root, test.want)
		}
		if got != test.want || (err != nil) != test.fails {
			t.Errorf("goModule(%s) = %q, %v", test.dir, got, err)
		}
	}
}
