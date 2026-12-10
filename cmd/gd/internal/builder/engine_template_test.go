package builder

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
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

func TestHostBuild(t *testing.T) {
	other := "arm64"
	if runtime.GOARCH == other {
		other = "amd64"
	}
	custom := engine{Options: []string{"lto=full"}}

	t.Setenv("GOTOOLCHAIN", "")
	t.Setenv("GDTOOLCHAIN", "")
	t.Setenv("CC", "")
	t.Setenv("CXX", "")
	if _, commit, host := custom.hostBuild(runtime.GOOS, runtime.GOARCH, "abc"); host || commit != "abc" {
		t.Fatalf("with downloads on, the host's compiler is not what builds: host=%v commit=%q", host, commit)
	}

	t.Setenv("GDTOOLCHAIN", "local")
	built, commit, host := custom.hostBuild(runtime.GOOS, runtime.GOARCH, "abc")
	if !host || commit != "abc+host" {
		t.Fatalf("with downloads off, the host's compiler builds for the host: host=%v commit=%q", host, commit)
	}
	if !slices.Equal(built.Options, custom.Options) {
		t.Fatalf("no compiler is named, options are as they were: %q", built.Options)
	}
	foreign := "windows"
	if runtime.GOOS == foreign {
		foreign = "linux"
	}
	if _, _, host := custom.hostBuild(foreign, runtime.GOARCH, "abc"); host {
		t.Fatal("another platform is not built with the host's compiler")
	}
	if _, _, host := custom.hostBuild(runtime.GOOS, other, "abc"); host != (runtime.GOOS == "darwin") {
		t.Fatalf("another architecture is built with the host's compiler on macOS alone: host=%v", host)
	}

	if runtime.GOOS != "windows" {
		t.Setenv("CC", "clang")
		t.Setenv("CXX", "clang++")
		built, _, _ = custom.hostBuild(runtime.GOOS, runtime.GOARCH, "abc")
		if want := []string{"CC=clang", "CXX=clang++", "lto=full"}; !slices.Equal(built.Options, want) {
			t.Fatalf("options are %q, want %q", built.Options, want)
		}
		if len(custom.Options) != 1 {
			t.Fatalf("the engine's own options changed: %q", custom.Options)
		}
	}
}
