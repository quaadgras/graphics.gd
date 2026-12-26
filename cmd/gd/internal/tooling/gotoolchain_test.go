package tooling

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

// A machine with an earlier go has gd use the version that go downloads, and
// not from the module cache, where go build has no overlays.
func TestNewerGo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the go commands here are shell scripts")
	}
	was := gdpaths.Lib
	defer func() { gdpaths.Lib = was }()
	for _, test := range []struct{ setting, want string }{
		{"auto", "found"},
		{"go1.26.0+auto", "found"},
		{"path", ""},
		{"go1.26.0", ""},
	} {
		dir, PATH := t.TempDir(), t.TempDir()
		gdpaths.Lib = filepath.Join(dir, "gd", "lib")
		root := filepath.Join(dir, "mod", "golang.org", "toolchain@v0.0.1-go1.27.0")
		script := `#!/bin/sh
case "$1 $2" in
"version ") case "$GOTOOLCHAIN" in go1.27.*+auto) echo go version go1.27.0 ;; *) echo go version go1.26.5 ;; esac ;;
"env GOTOOLCHAIN") echo ` + test.setting + ` ;;
"env -json") echo '{"GOROOT": "` + root + `", "GOMODCACHE": "` + filepath.Join(dir, "mod") + `", "GOVERSION": "go1.27.0"}' ;;
esac
`
		for _, path := range []string{filepath.Join(PATH, "go"), filepath.Join(root, "bin", "go")} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("GDPATH", filepath.Join(dir, "gd"))
		t.Setenv("PATH", PATH+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
		t.Setenv("GOTOOLCHAIN", "")
		t.Setenv("GDTOOLCHAIN", "")
		t.Setenv("GOROOT", "")
		tool := Go
		tool.Path = ""
		path, err := tool.Lookup()
		if test.want == "" {
			if err == nil {
				t.Errorf("GOTOOLCHAIN=%s: found %s", test.setting, path)
			} else if !strings.Contains(err.Error(), "go1.26.5") || !strings.Contains(err.Error(), "GOTOOLCHAIN") {
				t.Errorf("GOTOOLCHAIN=%s: does not say why: %v", test.setting, err)
			}
			if os.Getenv("GOTOOLCHAIN") != "" {
				t.Errorf("GOTOOLCHAIN=%s: left as %s", test.setting, os.Getenv("GOTOOLCHAIN"))
			}
			continue
		}
		if err != nil {
			t.Errorf("GOTOOLCHAIN=%s: %v", test.setting, err)
			continue
		}
		if !strings.HasPrefix(path, gdpaths.Lib) || os.Getenv("GOROOT") != filepath.Dir(filepath.Dir(path)) {
			t.Errorf("GOTOOLCHAIN=%s: %s, of GOROOT=%s", test.setting, path, os.Getenv("GOROOT"))
		}
	}
}
