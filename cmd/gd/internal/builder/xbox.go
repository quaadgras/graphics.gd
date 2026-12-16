package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// Xbox builds a project as a title for the Xbox Series consoles: a
// directory with the program, the project's pack beside it and the file
// that names the program to the system (MicrosoftGame.Config). The Go code
// is compiled as it is for GOOS=godot, to an amd64 object in the way of
// Microsoft's toolchain (-buildmode=msvc: COFF, with its calling
// convention), and linked by zig with the engine for Windows and the two
// hosts.
//
// A title's program is one for Windows, with the console's own libraries
// in the place of some of Windows'. Nothing of the kit for those (the GDK) is
// used here: the engine is the one for Windows, told that it is on the
// console, whose features it then has (xbox and console), and it draws with
// the console's Direct3D 12 by what its driver knows of that itself. The
// shaders are compiled as the pack is exported.
type Xbox struct{}

const xboxTarget = "x86_64-windows-gnu"

func (Xbox) Run(args ...string) error {
	return fmt.Errorf("gd run: a title for the Xbox runs on one, or in an emulator of it: gd build makes it (%s)", filepath.Join("releases", "xbox", "amd64", project.Name))
}

func (Xbox) Test(args ...string) error {
	return fmt.Errorf("gd test: tests cannot be run for the Xbox from here")
}

func (xbox Xbox) Build(args ...string) error { return xbox.BuildMain(args...) }

// BuildMain builds the project's title, into releases/xbox/amd64.
func (Xbox) BuildMain(args ...string) error {
	if !project.IncludesGo {
		return fmt.Errorf("gd: GOOS=xbox is for a project with Go code")
	}
	custom, ok := customEngine()
	if !ok {
		return fmt.Errorf("gd: GOOS=xbox needs an engine to link, set engine/repository or engine/strip_unused_classes in project.godot")
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot", "xbox")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return xray.New(err)
	}
	// (the console's engine is its own build: the editor's is the same for
	// every console.)
	console := custom
	console.Options = append([]string{"xbox=yes", "d3d12=yes"}, custom.Options...)
	library, err := console.windows("amd64")
	if err != nil {
		return xray.New(err)
	}
	object, host, module, err := consoleProgram("xbox", "amd64", dir, append(args, "-buildmode=msvc"))
	if err != nil {
		return err
	}
	// The two hosts: the engine's of the program, with its entry, and the
	// program's of a system.
	source, err := consoleEntry(dir)
	if err != nil {
		return xray.New(err)
	}
	entry := filepath.Join(dir, "godot_main.o")
	if err := tooling.Zig.Exec("cc", "-target", xboxTarget, "-O2", "-w", "-c", "-I", host, "-I", module,
		"-DGD_MAIN_EXTENSION=\"res://"+project.ExtensionFile(project.GraphicsDirectory)+"\"",
		"-o", entry, source); err != nil {
		return xray.New(err)
	}
	system := filepath.Join(dir, "godot_host.o")
	if err := tooling.Zig.Exec("c++", "-target", xboxTarget, "-std=c++17", "-O2", "-w", "-c",
		"-I", host, "-o", system, filepath.Join(host, "gohost.cpp")); err != nil {
		return xray.New(err)
	}
	out := filepath.Join(project.ReleasesDirectory, "xbox", "amd64", project.Name)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return xray.New(err)
	}
	// (the engine finds a pack that is beside the program and named as it.)
	executable := project.Name + ".exe"
	link := []string{"c++", "-target", xboxTarget, "-o", filepath.Join(out, executable),
		filepath.Join(filepath.Dir(library), "godot_res.o"), entry, system, object, library,
		"-L", filepath.Join(gdpaths.Lib, "windows", "toolchain", xboxTarget, "lib")}
	for _, library := range windowsSystemLibraries {
		link = append(link, "-l"+library)
	}
	link = append(link, "-static", "-Wl,--subsystem,console", "-Wl,-e,mainCRTStartup", "-s")
	if err := tooling.Zig.Exec(link...); err != nil {
		return xray.New(err)
	}
	// (what the linker leaves beside a program for others to link with it.)
	os.Remove(filepath.Join(out, project.Name+".pdb"))
	os.Remove(filepath.Join(out, "godot_res.lib"))
	// (the editor compiles the shaders with no GPU, as for the PlayStation 5.)
	if err := consoleExport(custom, "Xbox Series X", filepath.Join(out, project.Name+".pck"), nil,
		"--rendering-driver", "d3d12", "--rendering-method", renderingMethod("xbox")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "MicrosoftGame.Config"), []byte(xboxConfig(project.Name, executable)), 0o644); err != nil {
		return xray.New(err)
	}
	fmt.Println("gd: exported", out)
	return nil
}

// xboxConfig is the file that names a title's program to the system, for
// the Xbox Series consoles. The title has no identity of the store's: its
// name is the project's, and its id is a made-up one.
func xboxConfig(name, executable string) string {
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;").Replace
	identity := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return -1
	}, name)
	if identity == "" {
		identity = "Game"
	}
	return `<?xml version="1.0" encoding="utf-8"?>
<Game configVersion="1">
  <Identity Name="` + identity + `" Publisher="CN=Publisher" Version="1.0.0.0" />
  <TitleId>FFFFFFFF</TitleId>
  <ShellVisuals DefaultDisplayName="` + escape(name) + `" />
  <ExecutableList>
    <Executable Name="` + escape(executable) + `" Id="Game" TargetDeviceFamilyForXboxOne="XboxGen9" />
  </ExecutableList>
</Game>
`
}
