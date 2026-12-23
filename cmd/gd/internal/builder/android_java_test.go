package builder

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"
)

const javaKey = "export/android/java_sdk_path"

// javaTestEnv points everything at a temporary home, with the java stub
// written as a build does, and returns GDPATH and the settings path.
func javaTestEnv(t *testing.T) (gdpath, settings string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the paths are those of linux")
	}
	home := t.TempDir()
	gdpath = filepath.Join(home, "gd")
	t.Setenv("HOME", home)
	t.Setenv("GDPATH", gdpath)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	if err := setupHostExportTools(filepath.Join(home, "debug.keystore")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(gdpath, "bin", "java")); err != nil {
		t.Fatalf("no java stub: %v", err)
	}
	settings, ok := gdpaths.EditorSettings(tooling.Godot.Version)
	if !ok || !strings.HasPrefix(settings, home) {
		t.Fatalf("settings path %q is not in the temporary home", settings)
	}
	return gdpath, settings
}

// gd run reaches Godot through exportAndroid, which must set the java path
// first. The unreadable presets stop it before Godot is run.
func TestExportAndroidSetsJava(t *testing.T) {
	gdpath, settings := javaTestEnv(t)
	t.Setenv("PATH", t.TempDir()) // no real Godot to find.
	old := project.GraphicsDirectory
	t.Cleanup(func() { project.GraphicsDirectory = old })
	project.GraphicsDirectory = t.TempDir()
	if err := os.Mkdir(filepath.Join(project.GraphicsDirectory, "export_presets.cfg"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := exportAndroid("--export-debug", "Android"); err == nil {
		t.Fatal("expected the unreadable presets to stop the export")
	}
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("java path not set before the export: %v", err)
	}
	if want := javaKey + ` = "` + gdpath + `"`; !strings.Contains(string(data), want) {
		t.Errorf("settings lack %s:\n%s", want, data)
	}
}

func TestExportEditorSettingsJava(t *testing.T) {
	const head = "[gd_resource type=\"EditorSettings\" format=3]\n\n[resource]\ninterface/theme/preset = \"Custom\"\n"
	for _, c := range []struct {
		name, value     string // value is relative to a temporary folder.
		file, key, keep bool
	}{
		{name: "no file"},
		{name: "key missing", file: true},
		{name: "key empty", file: true, key: true},
		{name: "valid user value", file: true, key: true, value: "jdk", keep: true},
		{name: "no bin/java", file: true, key: true, value: "empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			gdpath, settings := javaTestEnv(t)
			dir := t.TempDir()
			for _, d := range []string{filepath.Join(dir, "jdk", "bin"), filepath.Join(dir, "empty"), filepath.Dir(settings)} {
				if err := os.MkdirAll(d, 0755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "jdk", "bin", "java"), nil, 0755); err != nil {
				t.Fatal(err)
			}
			value := c.value
			if value != "" {
				value = filepath.Join(dir, value)
			}
			before := head
			if c.key {
				before += javaKey + ` = "` + value + "\"\n"
			}
			if c.file {
				if err := os.WriteFile(settings, []byte(before), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := ensureExportEditorSettings(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(settings)
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)
			if c.keep {
				if got != before {
					t.Errorf("the user's settings changed:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, javaKey+` = "`+gdpath+`"`) || strings.Count(got, javaKey) != 1 {
				t.Errorf("java path not set once to %s:\n%s", gdpath, got)
			}
			if c.file && !strings.Contains(got, "interface/theme/preset = \"Custom\"") {
				t.Errorf("other settings were lost:\n%s", got)
			}
		})
	}
}
