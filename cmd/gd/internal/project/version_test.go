package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupVersion(t *testing.T) {
	defer func(dir, version string) { GraphicsDirectory, Version = dir, version }(GraphicsDirectory, Version)
	for _, end := range []string{"\n", "\r\n"} {
		GraphicsDirectory = t.TempDir()
		text := "[application]" + end + end + `config/version="1.2.3"` + end + `config/name="game"` + end
		if err := os.WriteFile(filepath.Join(GraphicsDirectory, "project.godot"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if SetupVersion(); Version != "1.2.3" {
			t.Errorf("lines that end in %q: version %q", end, Version)
		}
	}
}
