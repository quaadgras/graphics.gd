package builder

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

func TestUncommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repository, dir := filepath.Join(t.TempDir(), "godot"), filepath.Join(t.TempDir(), "checkout")
	git := func(in string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", in, "-c", "user.name=gd", "-c", "user.email=gd@localhost", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(root, name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return "<missing>"
		}
		return string(data)
	}
	if err := os.MkdirAll(repository, 0755); err != nil {
		t.Fatal(err)
	}
	git(repository, "init", "-q")
	write(repository, "core/a.cpp", "a")
	write(repository, "core/b.cpp", "b")
	write(repository, "core/c.cpp", "c")
	write(repository, ".gitignore", "bin/\n")
	git(repository, "add", "-A")
	git(repository, "commit", "-q", "-m", "first")
	commit := git(repository, "rev-parse", "HEAD")
	git(filepath.Dir(dir), "clone", "-q", repository, dir)

	var custom engine
	suffix, err := custom.uncommitted(repository, dir, commit)
	if err != nil || suffix != "" {
		t.Fatalf("a clean repository has changes %q: %v", suffix, err)
	}
	write(repository, "core/a.cpp", "changed")         // modified
	write(repository, "core/new.cpp", "untracked")     // untracked
	write(repository, "core/staged.cpp", "staged")     // added
	write(repository, "bin/godot", "ignored")          // ignored
	os.Remove(filepath.Join(repository, "core/b.cpp")) // deleted
	git(repository, "add", "core/staged.cpp")
	first, err := custom.uncommitted(repository, dir, commit)
	if err != nil || !strings.HasPrefix(first, "+") {
		t.Fatalf("changes %q: %v", first, err)
	}
	for name, want := range map[string]string{
		"core/a.cpp": "changed", "core/new.cpp": "untracked", "core/staged.cpp": "staged",
		"core/b.cpp": "<missing>", "core/c.cpp": "c", "bin/godot": "<missing>",
	} {
		if got := read(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	if again, _ := custom.uncommitted(repository, dir, commit); again != first {
		t.Errorf("the same changes are identified as %q then %q", first, again)
	}
	write(repository, "core/a.cpp", "changed again")
	if second, _ := custom.uncommitted(repository, dir, commit); second == first || second == "" {
		t.Errorf("other changes are identified as %q, as were the first", second)
	}
	// the changes go, gd's checkout is reset by the caller (git checkout -f)
	// and what was added to it is removed here.
	git(repository, "reset", "-q", "--hard")
	git(repository, "clean", "-q", "-fd")
	git(dir, "checkout", "-q", "-f", "HEAD")
	if suffix, err := custom.uncommitted(repository, dir, commit); err != nil || suffix != "" {
		t.Fatalf("a repository that is clean again has changes %q: %v", suffix, err)
	}
	for name, want := range map[string]string{"core/a.cpp": "a", "core/b.cpp": "b", "core/new.cpp": "<missing>", "core/staged.cpp": "<missing>"} {
		if got := read(name); got != want {
			t.Errorf("after the changes went, %s is %q, want %q", name, got, want)
		}
	}
	// the whole of a checkout: gd's own clone of the directory, with the
	// changes of its working tree, identified along with the commit.
	defer func(lib string) { gdpaths.Lib = lib }(gdpaths.Lib)
	gdpaths.Lib = filepath.Join(t.TempDir(), "lib")
	custom.Repository = repository
	write(repository, "core/a.cpp", "built as it stands")
	src, built, err := custom.checkoutRef()
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(src, "core", "a.cpp")); string(data) != "built as it stands" || !strings.HasPrefix(built, commit+"+") {
		t.Errorf("checked out %q as %s (of %s)", data, built, commit)
	}
	git(repository, "checkout", "-q", "core/a.cpp")
	if _, built, err = custom.checkoutRef(); err != nil || built != commit {
		t.Errorf("checked out %s without changes, want %s: %v", built, commit, err)
	}
	if data, _ := os.ReadFile(filepath.Join(src, "core", "a.cpp")); string(data) != "a" {
		t.Errorf("the change that was reverted is still checked out: %q", data)
	}
	// another commit than the one checked out there: not its changes.
	write(repository, "core/a.cpp", "changed")
	if suffix, _ := custom.uncommitted(repository, dir, strings.Repeat("0", 40)); suffix != "" {
		t.Errorf("changes to another commit were applied: %q", suffix)
	}
}
