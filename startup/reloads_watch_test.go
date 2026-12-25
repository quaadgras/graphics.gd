//go:build reloads && !wasip1

package startup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReloadsSourceStamp(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct {
		file    string
		changes bool
	}{
		{"main.go", true},
		{"go.mod", true},
		{"enemies/bat.go", true},
		{"graphics/player.go", true}, // a script.
		{"graphics/scenes/door.go", true},
		{"graphics/graphics.gen.go", false},
		{"graphics/player.png", false},
		{"graphics/.godot/cache.go", false},
		{".git/hook.go", false},
	} {
		before := reloadsSourceStamp(dir)
		path := filepath.Join(dir, test.file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if changed := reloadsSourceStamp(dir) != before; changed != test.changes {
			t.Errorf("%s: the source is changed: %v", test.file, changed)
		}
	}
}
