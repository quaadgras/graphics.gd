package project

import (
	"os"
	"path/filepath"
	"testing"
)

// A project that was built and then lost its .godot has its extension listed
// before it is imported again, and one that was never built is left alone.
func TestListExtensionBeforeImport(t *testing.T) {
	built, fresh := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(built, ExtensionName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{built, fresh} {
		if err := listExtensionBeforeImport(dir); err != nil {
			t.Fatal(err)
		}
	}
	list, err := os.ReadFile(filepath.Join(built, ".godot", "extension_list.cfg"))
	if err != nil || string(list) != "res://"+ExtensionName+"\n" {
		t.Errorf("a built project lists %q (%v)", list, err)
	}
	if _, err := os.Stat(filepath.Join(fresh, ".godot")); !os.IsNotExist(err) {
		t.Errorf("a project that was never built was given a .godot: %v", err)
	}
}
