package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuilt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.exe")
	if got := built(path); got != "" {
		t.Errorf("a game that is not there was built: %q", got)
	}
	os.WriteFile(path, nil, 0o755)
	if got := built(path); !strings.Contains(got, path) || strings.Contains(got, "beside") {
		t.Errorf("one file: %q", got)
	}
	os.WriteFile(filepath.Join(filepath.Dir(path), "windows_amd64.dll"), nil, 0o644)
	if got := built(path); !strings.Contains(got, path) || !strings.Contains(got, "beside") {
		t.Errorf("a file beside it: %q", got)
	}
}
