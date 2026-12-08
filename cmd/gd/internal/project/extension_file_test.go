package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorLibraries(t *testing.T) {
	defer func(reloads, keep bool) { Reloads, KeepLibraries = reloads, keep }(Reloads, KeepLibraries)
	const host, native = `linux.editor.x86_64.editor_hint`, `linux.editor.x86_64   = "linux_amd64.editor.so"`
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what string, wantHint, wantNative, wantHost bool) {
		t.Helper()
		text := editorLibraries(library_gdextension, dir)
		if got := strings.Contains(text, host); got != wantHint {
			t.Errorf("%s: editor_hint entry = %v, want %v", what, got, wantHint)
		}
		if got := strings.Contains(text, native); got != wantNative {
			t.Errorf("%s: project's editor entry = %v, want %v", what, got, wantNative)
		}
		if got := strings.Contains(text, `"linux_amd64.host.so"`); got != wantHost {
			t.Errorf("%s: host library = %v, want %v", what, got, wantHost)
		}
		if !strings.Contains(text, `linux.x86_64   = "linux_amd64.so"`) {
			t.Errorf("%s: the export's entry is gone", what)
		}
	}
	write("project.godot", "[application]\n")
	Reloads, KeepLibraries = false, false
	check("nothing reloads", false, true, false)
	Reloads = true
	check("the editor reloads", true, true, true)
	write("project.godot", "[gd]\n\nrun/hot_reload=true\n")
	check("the project reloads as it runs", false, false, true)
	if text := editorLibraries(library_gdextension, dir); !strings.Contains(text, `linux.editor.x86_64   = "linux_amd64.host.so"`) {
		t.Errorf("the one library is not the editor's entry:\n%s", text)
	}
	// what the file says is kept, whatever gd is doing.
	write("project.godot", "[application]\n")
	Reloads, KeepLibraries = true, false
	write(ExtensionName, editorLibraries(library_gdextension, dir))
	Reloads, KeepLibraries = false, true
	check("kept", true, true, true)
}
