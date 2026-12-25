//go:build reloads && !wasip1

package startup

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReloadsTrimCache(t *testing.T) {
	dir := t.TempDir()
	for i := range 10 {
		path := filepath.Join(dir, fmt.Sprintf("wazero-v%d", i%2), fmt.Sprint(i))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-time.Duration(i) * time.Hour)
		os.Chtimes(path, when, when)
	}
	reloadsTrimCache(dir, 3)
	reloadsTrimCache(filepath.Join(dir, "none"), 3)
	left, _ := filepath.Glob(filepath.Join(dir, "*", "*"))
	if len(left) != 3 {
		t.Fatal("left: ", left)
	}
	for i := range 3 {
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("wazero-v%d", i%2), fmt.Sprint(i))); err != nil {
			t.Error(err)
		}
	}
}
