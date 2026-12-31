package tooling

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The engine's documentation cache is gone before an import or an export, and
// left alone by everything else that the engine is run for.
func TestClearDocCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LocalAppData", filepath.Join(home, "local"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "xdg"))
	shared := map[string]string{
		"windows": filepath.Join(home, "local", "Godot"),
		"darwin":  filepath.Join(home, "Library", "Caches", "Godot"),
	}[runtime.GOOS]
	if shared == "" {
		shared = filepath.Join(home, "xdg", "godot")
	}
	installed, contained := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(contained, "._sc_"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	engine := toolchain{Name: "godot", Version: "4.8"}
	for _, at := range []struct{ editor, caches string }{
		{filepath.Join(installed, "godot"), shared},
		{filepath.Join(contained, "godot"), filepath.Join(contained, "editor_data", "cache")},
	} {
		if err := os.MkdirAll(at.caches, 0o755); err != nil {
			t.Fatal(err)
		}
		cache, other := filepath.Join(at.caches, "editor_doc_cache-4.8.res"), filepath.Join(at.caches, "editor_doc_cache-4.7.res")
		for _, run := range []struct {
			exe    toolchain
			args   []string
			clears bool
		}{
			{engine, []string{"--import", "--headless"}, true},
			{engine, []string{"--headless", "--export-release", "Linux x86_64", "a.pck"}, true},
			{engine, []string{"--headless", "--export-pack", "iOS", "a.pck"}, true},
			{engine, []string{"-e"}, false},
			{engine, []string{"--headless"}, false},
			{toolchain{Name: "go", Version: "4.8"}, []string{"--import"}, false},
		} {
			for _, file := range []string{cache, other} {
				if err := os.WriteFile(file, []byte("cache"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			run.exe.clearDocCache(at.editor, run.args)
			if _, err := os.Stat(cache); os.IsNotExist(err) != run.clears {
				t.Errorf("%v %v with %v: cleared = %v, want %v", run.exe.Name, run.args, cache, os.IsNotExist(err), run.clears)
			}
			if _, err := os.Stat(other); err != nil {
				t.Errorf("%v %v removed another version's cache: %v", run.exe.Name, run.args, err)
			}
		}
	}
}
