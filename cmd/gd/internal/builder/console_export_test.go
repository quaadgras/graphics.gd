package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/project"
)

func TestConsolePreset(t *testing.T) {
	was := project.GraphicsDirectory
	defer func() { project.GraphicsDirectory = was }()
	project.GraphicsDirectory = t.TempDir()
	path := filepath.Join(project.GraphicsDirectory, "export_presets.cfg")

	// no presets at all: the file is gone again afterwards.
	name, restore, err := consolePreset("PlayStation 5")
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "[preset.0]") || !strings.Contains(string(data), `platform="PlayStation 5"`) {
		t.Fatalf("no preset was added: %s", data)
	}
	if _, err := presetSet(name, true, "shader_baker/emulator", "true"); err != nil {
		t.Fatal(err)
	}
	restore()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the presets that were added are still there")
	}

	// presets for others: one is added after them, and they are as they were.
	const others = "[preset.0]\n\nname=\"Linux\"\nplatform=\"Linux\"\n\n[preset.0.options]\n\na=1\n\n[preset.3]\n\nname=\"Web\"\nplatform=\"Web\"\n"
	if err := os.WriteFile(path, []byte(others), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, restore, err = consolePreset("PlayStation 5"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.HasPrefix(string(data), others) || !strings.Contains(string(data), "[preset.4.options]") {
		t.Fatalf("the preset was not added after the others: %s", data)
	}
	restore()
	if data, _ := os.ReadFile(path); string(data) != others {
		t.Fatalf("the presets are not what they were: %s", data)
	}

	// the project's own is used, and nothing is written.
	const own = others + "\n[preset.4]\n\nname=\"My console\"\nplatform=\"PlayStation 5\"\n"
	if err := os.WriteFile(path, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if name, _, err = consolePreset("PlayStation 5"); err != nil || name != "My console" {
		t.Fatalf("got preset %q, %v", name, err)
	}
	if data, _ := os.ReadFile(path); string(data) != own {
		t.Fatal("the presets were written")
	}
}

func TestRenderingMethod(t *testing.T) {
	was := project.GraphicsDirectory
	defer func() { project.GraphicsDirectory = was }()
	project.GraphicsDirectory = t.TempDir()
	for settings, want := range map[string]string{
		"":                                       "forward_plus",
		"renderer/rendering_method=\"mobile\"\n": "mobile",
		"renderer/rendering_method=\"gl_compatibility\"\nrenderer/rendering_method.ps5=\"mobile\"\n": "mobile",
	} {
		if err := os.WriteFile(filepath.Join(project.GraphicsDirectory, "project.godot"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := renderingMethod("ps5"); got != want {
			t.Errorf("%q: got %q, want %q", settings, got, want)
		}
	}
}
