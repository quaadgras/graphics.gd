package project

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestEditorIsOpen has a program run from each of the names that the copy of the
// library has that an editor has loaded, and then has it left there.
func TestEditorIsOpen(t *testing.T) {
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
	for _, name := range []string{"~windows_amd64.host.dll", "~windows_amd64.host.dll~RF1d38a1de.TMP"} {
		dir := t.TempDir()
		if EditorIsOpen(dir) {
			t.Fatal("an empty directory is open in an editor")
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, blob, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := &exec.Cmd{Path: path, Args: []string{path, "-test.run=^TestEditorIsOpen$"}, Env: append(os.Environ(), "GD_TEST_HOLD=1")}
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		open := EditorIsOpen(dir)
		if !MakeWayForEditor(dir) {
			t.Errorf("%s is loaded, and the next editor is not told", name)
		}
		// the next editor writes its own, and closes.
		own := filepath.Join(dir, "~windows_amd64.host.dll")
		if _, err := os.Stat(own); !os.IsNotExist(err) {
			t.Errorf("%s is in the way of the next editor: %v", name, err)
		}
		if err := os.WriteFile(own, blob, 0o755); err != nil {
			t.Error(err)
		}
		if !EditorIsOpen(dir) {
			t.Errorf("%s is loaded, and the editor is not seen once its library is renamed", name)
		}
		stdin.Close()
		cmd.Wait()
		if !open {
			t.Errorf("%s is loaded, and the editor is not seen", name)
			continue
		}
		if EditorIsOpen(dir) {
			t.Errorf("%s is left of an editor that is closed, and it is said to be open", name)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s was not deleted: %v", name, left)
		}
	}
}
