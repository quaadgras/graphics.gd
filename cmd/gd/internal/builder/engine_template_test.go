package builder

import (
	"os"
	"path/filepath"
	"testing"

	"graphics.gd/cmd/gd/internal/project"
)

func TestUseEngineTemplate(t *testing.T) {
	dir := t.TempDir()
	defer func(d, g string) { project.Directory, project.GraphicsDirectory = d, g }(project.Directory, project.GraphicsDirectory)
	project.Directory, project.GraphicsDirectory = dir, dir
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	preset := func(template string) {
		write("export_presets.cfg", "[preset.0]\n\nname=\"Linux x86_64\"\n\n[preset.0.options]\n\ncustom_template/debug=\"\"\ncustom_template/release=\""+template+"\"\n")
	}
	const name, ours = "godot.linux.template_release.x86_64", ".godot/godot.linux.template_release.x86_64"
	built := filepath.Join(t.TempDir(), "godot")
	if err := os.WriteFile(built, []byte("engine"), 0755); err != nil {
		t.Fatal(err)
	}
	builds := 0
	use := func() string {
		t.Helper()
		if err := useEngineTemplate("Linux x86_64", name, func(engine) (string, []string, error) {
			builds++
			return built, nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		template, err := presetOption("Linux x86_64", "custom_template/release")
		if err != nil {
			t.Fatal(err)
		}
		return template
	}
	// no engine: the stock template, or the one the preset names.
	write("project.godot", "[application]\nconfig/name=\"x\"\n")
	preset("")
	if got := use(); got != "" || builds != 0 {
		t.Errorf("without an engine the preset exports with %q after %d builds", got, builds)
	}
	preset("/templates/mine")
	if got := use(); got != "/templates/mine" || builds != 0 {
		t.Errorf("without an engine the preset's own template became %q after %d builds", got, builds)
	}
	preset(ours) // left by an export with an engine.
	if got := use(); got != "" || builds != 0 {
		t.Errorf("without an engine gd's template stayed %q after %d builds", got, builds)
	}
	// an engine: built for the preset, unless it names its own.
	write("project.godot", "[application]\nconfig/name=\"x\"\n\n[gd]\n\nengine/repository=\"../godot\"\n")
	preset("")
	if got := use(); got != ours || builds != 1 {
		t.Errorf("with an engine the preset exports with %q after %d builds", got, builds)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ours))); string(data) != "engine" {
		t.Errorf("the template of the engine is %q", data)
	}
	if got := use(); got != ours || builds != 2 {
		t.Errorf("exported again, the preset exports with %q after %d builds", got, builds)
	}
	preset(".godot/godot.musl.template_release.x86_64") // gd's, of another build.
	if got := use(); got != ours || builds != 3 {
		t.Errorf("another template of gd's became %q after %d builds", got, builds)
	}
	builds = 2
	preset("/templates/mine")
	if got := use(); got != "/templates/mine" || builds != 2 {
		t.Errorf("with an engine the preset's own template became %q after %d builds", got, builds)
	}
}

func TestGDTemplate(t *testing.T) {
	for template, gd := range map[string]bool{
		".godot/godot.linux.template_release.x86_64":                true,
		".godot/godot.windows.template_release.arm64.exe":           true,
		".godot/godot.android.template_debug.apk":                   true,
		".godot/godot.web.template_release.wasm32.zip":              true,
		"res://.godot/godot.macos.template_release.zip":             true,
		".godot/godot.linux.template_release.x86_64.mine":           true, // still under gd's name.
		".godot/mine.x86_64":                                        false,
		"templates/godot.linux.template_release.x86_64":             false,
		"/home/me/godot/bin/godot.linuxbsd.template_release.x86_64": false,
		"C:\\godot\\bin\\godot.windows.template_release.x86_64.exe": false,
	} {
		if gdTemplate.MatchString(template) != gd {
			t.Errorf("%s: gd's is %v, want %v", template, !gd, gd)
		}
	}
}
