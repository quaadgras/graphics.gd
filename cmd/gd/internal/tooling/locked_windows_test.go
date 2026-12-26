package tooling

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestFreeOutput has a program run from the name that go moves a locked
// library to, as a game does that was open for the last two builds.
func TestFreeOutput(t *testing.T) {
	if os.Getenv("GD_TEST_HOLD") != "" {
		io.Copy(io.Discard, os.Stdin)
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	blob, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "library.dll")
	hold := func() (release func()) {
		if err := os.WriteFile(path+"~", blob, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := &exec.Cmd{Path: path + "~", Args: []string{path + "~", "-test.run=^TestFreeOutput$"}, Env: append(os.Environ(), "GD_TEST_HOLD=1")}
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return func() { stdin.Close(); cmd.Wait() }
	}
	for range 3 {
		release := hold()
		defer release()
		if err := os.Remove(path + "~"); err == nil {
			t.Fatal("a program that runs was deleted, so this tests nothing")
		}
		freeOutput(path)
		if _, err := os.Stat(path + "~"); !os.IsNotExist(err) {
			t.Fatalf("%s~ is still in the way: %v", path, err)
		}
	}
}
