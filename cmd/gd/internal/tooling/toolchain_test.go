package tooling

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDottedVersionPrefix(t *testing.T) {
	for reported, expect := range map[string]string{
		"4.8.stable.official.6b1d9928d":     "4.8",
		"4.7.2.stable.official.ed1daf0bf":   "4.7.2",
		"4.7.stable.official.abcdef123\n":   "4.7",
		"4.7.stable.custom_build.4923e4443": "4.7",
		"4.8.dev.custom_build":              "4.8",
		"":                                  "",
		"unknown":                           "",
	} {
		if got := dottedVersionPrefix(reported); got != expect {
			t.Errorf("dottedVersionPrefix(%q) = %q, want %q", reported, got, expect)
		}
	}
}

// A tool with the name of another (Alias) is installed under its own name
// from the one file of its archive, and the other tool in $PATH is not
// taken for it.
func TestAlias(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the tool here is a shell script")
	}
	script := func(version string) []byte {
		return []byte("#!/bin/sh\necho \"tool version " + version + " $TOOL_ENV\"\n")
	}
	var archive bytes.Buffer
	zipped := gzip.NewWriter(&archive)
	files := tar.NewWriter(zipped)
	data := script("d1.2")
	if err := files.WriteHeader(&tar.Header{Name: "tool", Mode: 0o755, Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	files.Write(data)
	files.Close()
	zipped.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(archive.Bytes())
	}))
	defer server.Close()

	GDPATH, PATH := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(PATH, "tool"), script("1.2"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GDPATH", GDPATH)
	t.Setenv("PATH", PATH+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOTOOLCHAIN", "")
	t.Setenv("GDTOOLCHAIN", "")
	tool := toolchain{
		Name:          "dtool",
		Alias:         "tool",
		Version:       "1.2",
		VersionFlags:  []string{"version"},
		VersionPrefix: "tool version d1.",
		DownloadURL:   server.URL + "/tool.tar.gz",
		Env:           []string{"TOOL_ENV=set"},
	}
	path, err := tool.Lookup()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(GDPATH, "bin", "dtool"); path != want {
		t.Fatalf("installed at %s, want %s", path, want)
	}
	if left, _ := os.ReadDir(filepath.Join(GDPATH, "bin")); len(left) != 1 {
		t.Fatalf("left behind: %v", left)
	}
	if out, err := tool.Output("version"); err != nil || out != "tool version d1.2 set" {
		t.Fatalf("output %q, %v", out, err)
	}
	// found there by another lookup, with nothing to download.
	server.Close()
	again := tool
	again.Path = ""
	if path2, err := again.Lookup(); err != nil || path2 != path {
		t.Fatalf("second lookup: %s, %v", path2, err)
	}
	// and with downloads off, the other tool of its name is not it.
	t.Setenv("GDPATH", t.TempDir())
	t.Setenv("GDTOOLCHAIN", "local")
	other := tool
	other.Path = ""
	if path, err := other.Lookup(); err == nil {
		t.Fatalf("took %s for the aliased tool", path)
	}
}

// A tool that has something to say on stderr before its version, as Godot does
// on a machine without fontconfig, is still the version that it is: it is not
// downloaded again, and keeps its export templates.
func TestVersionAfterWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the tool here is a shell script")
	}
	GDPATH := t.TempDir()
	bin := filepath.Join(GDPATH, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho 'libfontconfig.so.1: cannot open shared object file' >&2\necho 4.8.1.stable.official.6b1d9928d\n"
	if err := os.WriteFile(filepath.Join(bin, "engine"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GDPATH", GDPATH)
	t.Setenv("GOTOOLCHAIN", "")
	t.Setenv("GDTOOLCHAIN", "")
	tool := toolchain{
		Name:          "engine",
		Version:       "4.8",
		VersionFlags:  []string{"--version"},
		VersionPrefix: "4.8.",
	}
	path, err := tool.Lookup()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(bin, "engine"); path != want {
		t.Errorf("found %s, want %s", path, want)
	}
	if got := tool.InstalledVersion(); got != "4.8.1" {
		t.Errorf("installed version is %q, want 4.8.1", got)
	}
}

// Code that does not compile is not a failure of gd, which a crash may be.
func TestFailed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the tools here are shell scripts")
	}
	for script, want := range map[string]bool{"exit 1": true, "exit 3": true, "kill -SEGV $$": false} {
		path := filepath.Join(t.TempDir(), "go")
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := toolchain{Name: "go", Path: path}.Exec("build")
		var failed Failed
		if err == nil || errors.As(err, &failed) != want {
			t.Errorf("%q: %#v, want Failed: %v", script, err, want)
		}
	}
}
