package tooling

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	for _, words := range [][]string{
		{"gcc"},
		{"/home/user/gd/bin/zig", "cc", "-target", "x86_64-linux-gnu"},
		{`C:\Users\Jane Doe\gd\bin\zig.exe`, "cc", "-I/a b/include"},
		{"/home/Zoë/gd/bin/zig", "cc"},
		{"/home/o'neil/gd/bin/zig", "cc"},
		{"-toolexec=" + Words("/home/Jane Doe/gd/lib/compile"), "-overlay=/home/Jane Doe/a.json"},
	} {
		if got := SplitWords(Words(words...)); !slices.Equal(got, words) {
			t.Errorf("%q became %q", words, got)
		}
	}
}

// go has to read the flags that gd adds for a user whose name has a space.
func TestAddGoFlag(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Jane Doe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, []byte(`{"Replace":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFLAGS", "-buildvcs=false")
	AddGoFlag("-overlay=" + overlay)
	if out, err := Go.Output("list", "fmt"); err != nil || out != "fmt" {
		t.Errorf("go list with GOFLAGS=%s: %q, %v", os.Getenv("GOFLAGS"), out, err)
	}
}

// A machine that has none of the C compilers builds with zig.
func TestSetupCompiler(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the compilers here are shell scripts")
	}
	GDPATH, PATH := filepath.Join(t.TempDir(), "Jane Doe"), t.TempDir()
	goPath, err := Go.Lookup()
	if err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(goPath, filepath.Join(PATH, "go")); err != nil {
		t.Fatal(err)
	}
	zig := filepath.Join(GDPATH, "bin", "zig")
	if err := os.MkdirAll(filepath.Dir(zig), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zig, []byte("#!/bin/sh\necho "+Zig.Version+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(path string) { Zig.Path = path }(Zig.Path)
	Zig.Path = ""
	t.Setenv("GDPATH", GDPATH)
	t.Setenv("PATH", PATH)
	t.Setenv("CC", "")
	t.Setenv("CXX", "")
	if err := SetupCompiler(); err != nil {
		t.Fatal(err)
	}
	if words := SplitWords(os.Getenv("CC")); len(words) < 2 || words[0] != zig || words[1] != "cc" {
		t.Errorf("CC is %s, want %s cc", os.Getenv("CC"), zig)
	}
	// and one that has clang, that.
	if err := os.WriteFile(filepath.Join(PATH, "clang"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CC", "")
	if err := SetupCompiler(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("CC"); got != "clang" {
		t.Errorf("CC is %s, want clang", got)
	}
}
