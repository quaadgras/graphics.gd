package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBeforeExport(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	defer func(was string) { GraphicsDirectory = was }(GraphicsDirectory)
	GraphicsDirectory = dir
	for name, text := range map[string]string{
		"go.mod":       "module game\n",
		"main.go":      "package main\n\nfunc main() {}\n",
		"main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestGame(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project := filepath.Join(dir, "linux_arm64.editor.so")
	tests := filepath.Join(dir, "linux_amd64.editor.so")
	for _, args := range [][]string{{"build", "-o", project}, {"test", "-c", "-o", tests}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	BeforeExport()
	if _, err := os.Stat(project); err != nil {
		t.Error("the project's library is gone: ", err)
	}
	if _, err := os.Stat(tests); err == nil {
		t.Error("the library of the project's tests is still there")
	}
}
