package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectTool(t *testing.T) {
	for _, test := range []struct {
		name, mod         string
		required          string
		replaced, hasTool bool
	}{
		{"requires graphics.gd", "module game\n\nrequire graphics.gd v0.1.0\n", "v0.1.0", false, false},
		{"with the tool", "module game\n\nrequire graphics.gd v0.1.0\n\ntool graphics.gd/cmd/gd\n", "v0.1.0", false, true},
		{"replaced", "module game\n\nrequire graphics.gd v0.0.0\n\nreplace graphics.gd => ../graphics.gd\n", "v0.0.0", true, false},
		{"another tool", "module game\n\nrequire graphics.gd v0.1.0\n\ntool example.com/cmd/gd\n", "v0.1.0", false, false},
		{"plain module", "module plain\n", "", false, false},
		{"graphics.gd itself", "module graphics.gd\n\ntool graphics.gd/cmd/gd\n", "", false, true},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(test.mod), 0o644); err != nil {
			t.Fatal(err)
		}
		below := filepath.Join(dir, "scenes")
		if err := os.Mkdir(below, 0o755); err != nil {
			t.Fatal(err)
		}
		found, required, replaced, hasTool := projectTool(below)
		if found != dir || required != test.required || replaced != test.replaced || hasTool != test.hasTool {
			t.Errorf("%s: projectTool = %q, %q, %v, %v", test.name, found, required, replaced, hasTool)
		}
	}
}
