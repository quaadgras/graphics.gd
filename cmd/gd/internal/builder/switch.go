package builder

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// Switch builds a project for the Nintendo Switch as a homebrew program
// (an .nro, which the console's homebrew loader and its emulators run).
// The Go code is compiled as it is for GOOS=godot, to an arm64 object with
// nothing of a system in it, and linked with the engine and the two hosts
// by devkitPro's toolchain (devkitA64, with libnx), which is found by
// DEVKITPRO as its own build rules find it. The project's pack is in the
// program, as its packed files.
//
// The engine has to be one with a Switch platform, which Godot's has not:
// the project names it (engine/repository in project.godot's [gd]).
type Switch struct{}

// switchArch is what devkitPro's rules compile everything for the console
// with.
var switchArch = []string{"-march=armv8-a+crc+crypto", "-mtune=cortex-a57", "-mtp=soft", "-fPIE"}

// switchPreset is the export preset that the program's pack is made with:
// there is no preset for the console, and this one is for its processor.
const switchPreset = "Linux arm64"

// devkitPro returns where devkitPro is installed.
func devkitPro() (string, error) {
	root := os.Getenv("DEVKITPRO")
	if root == "" {
		return "", fmt.Errorf("gd: GOOS=switch needs devkitPro's toolchain for the Switch (https://devkitpro.org/wiki/Getting_Started), with DEVKITPRO set to where it is")
	}
	for _, needs := range []string{"devkitA64/bin/aarch64-none-elf-g++", "libnx/switch.specs", "tools/bin/elf2nro"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(needs))); err != nil {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(needs)) + ".exe"); err != nil {
				return "", fmt.Errorf("gd: GOOS=switch needs devkitPro's switch-dev packages, and %s has no %s", root, needs)
			}
		}
	}
	return root, nil
}

// nx returns the engine as a library for the Switch, building it when it
// has not been built.
func (custom engine) nx() (string, error) {
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(src, "platform", "switch", "detect.py")); err != nil {
		return "", fmt.Errorf("gd: GOOS=switch needs an engine with a Switch platform, and %s has none (platform/switch)", custom.source())
	}
	library, err := custom.artifact(src, commit, "switch", "arm64", false, "libgodot.a")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(library); err == nil {
		return library, nil
	}
	warnEngineVersion(src)
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return "", err
	}
	args := []string{"platform=switch", "arch=arm64", "target=" + engineTarget(false), "library_type=static_library"}
	fmt.Printf("gd: building engine %s for the Switch (%s), this will take a while\n", commit[:12], engineTarget(false))
	if err := custom.scons(src, nil, args...); err != nil {
		return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
	}
	return library, custom.combine(zig, src, library, ".switch."+engineTarget(false)+".arm64")
}

func (Switch) Run(args ...string) error {
	return fmt.Errorf("gd run: a program for the Switch runs on one, or in an emulator of it: gd build makes it (%s)", filepath.Join("releases", "switch", "arm64", project.Name+".nro"))
}

func (Switch) Test(args ...string) error {
	return fmt.Errorf("gd test: tests cannot be run for the Switch from here")
}

func (nx Switch) Build(args ...string) error { return nx.BuildMain(args...) }

// BuildMain builds the project's .nro, into releases/switch/arm64.
func (Switch) BuildMain(args ...string) error {
	if !project.IncludesGo {
		return fmt.Errorf("gd: GOOS=switch is for a project with Go code")
	}
	devkitpro, err := devkitPro()
	if err != nil {
		return err
	}
	custom, ok := customEngine()
	if !ok || custom.Repository == "" {
		return fmt.Errorf("gd: GOOS=switch needs the project's engine to be one with a Switch platform (engine/repository in the [gd] section of project.godot)")
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot", "switch")
	if err := os.MkdirAll(filepath.Join(dir, "romfs"), 0o755); err != nil {
		return xray.New(err)
	}
	library, err := custom.nx()
	if err != nil {
		return xray.New(err)
	}
	object, host, module, err := consoleProgram("switch", "arm64", dir, args)
	if err != nil {
		return err
	}
	// The two hosts: the engine's of the program, with its entry, and the
	// program's of a system.
	tool := func(name string, args ...string) error {
		cmd := exec.Command(filepath.Join(devkitpro, filepath.FromSlash(name)), args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	source, err := consoleEntry(dir)
	if err != nil {
		return xray.New(err)
	}
	const gcc, gxx = "devkitA64/bin/aarch64-none-elf-gcc", "devkitA64/bin/aarch64-none-elf-g++"
	entry := filepath.Join(dir, "godot_main.o")
	if err := tool(gcc, append(slices.Clone(switchArch), "-O2", "-w", "-c", "-I", host, "-I", module,
		"-DGD_MAIN_EXTENSION=\"res://"+project.ExtensionFile(project.GraphicsDirectory)+"\"",
		"-DGD_MAIN_PACK=\"romfs:/"+switchPack+"\"",
		"-o", entry, source)...); err != nil {
		return xray.New(err)
	}
	system := filepath.Join(dir, "godot_host.o")
	if err := tool(gxx, append(slices.Clone(switchArch), "-std=c++17", "-O2", "-w", "-c",
		"-I", host, "-o", system, filepath.Join(host, "gohost.cpp"))...); err != nil {
		return xray.New(err)
	}
	elf := filepath.Join(dir, "program.elf")
	if err := tool(gxx, append(slices.Clone(switchArch), "-specs="+filepath.Join(devkitpro, "libnx", "switch.specs"),
		"-Wl,--gc-sections", "-o", elf, entry, system, object, library,
		"-L"+filepath.Join(devkitpro, "portlibs", "switch", "lib"), "-L"+filepath.Join(devkitpro, "libnx", "lib"),
		"-lEGL", "-lGLESv2", "-lglapi", "-ldrm_nouveau", "-lnx", "-lm")...); err != nil {
		return xray.New(err)
	}
	if err := consolePack(switchPreset, filepath.Join(dir, "romfs", switchPack)); err != nil {
		return err
	}
	nacp := filepath.Join(dir, "program.nacp")
	if err := tool("tools/bin/nacptool", "--create", project.Name, "graphics.gd", "1.0.0", nacp); err != nil {
		return xray.New(err)
	}
	out := filepath.Join(project.ReleasesDirectory, "switch", "arm64", project.Name+".nro")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return xray.New(err)
	}
	os.Remove(out)
	if err := tool("tools/bin/elf2nro", elf, out, "--nacp="+nacp, "--romfsdir="+filepath.Join(dir, "romfs")); err != nil {
		return xray.New(err)
	}
	fmt.Println("gd: exported", out)
	return nil
}

// switchPack is the name of the project's pack in the program's files.
const switchPack = "main.pck"
