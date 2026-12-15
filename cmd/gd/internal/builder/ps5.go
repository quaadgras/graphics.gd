package builder

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// PS5 builds a project for the PlayStation 5 as a homebrew program: a
// directory with the program (eboot.bin) and the project's pack beside it,
// which is what the console has of a program as /app0. The Go code is
// compiled as it is for GOOS=godot, to an amd64 object, and linked with the
// engine and the two hosts by the OpenOrbis toolchain (which is the
// PlayStation 4's: its headers and libraries, for the clang and LLVM tools
// that are installed), found by OO_PS4_TOOLCHAIN as its own rules find it.
//
// The engine has to be one with a PS5 platform, which Godot's has not: the
// project names it (engine/repository in project.godot's [gd]).
type PS5 struct{}

// ps5Preset is the export preset that the program's pack is made with:
// there is no preset for the console, and this one is for its processor.
const ps5Preset = "Linux x86_64"

// ps5Pack is the name of the project's pack, beside the program.
const ps5Pack = "main.pck"

// openOrbis returns where the OpenOrbis toolchain is, and its tool that
// makes a program the console's.
func openOrbis() (root, fself string, err error) {
	root = os.Getenv("OO_PS4_TOOLCHAIN")
	if root == "" {
		return "", "", fmt.Errorf("gd: GOOS=ps5 needs the OpenOrbis toolchain (https://github.com/OpenOrbis/OpenOrbis-PS4-Toolchain), with OO_PS4_TOOLCHAIN set to where it is")
	}
	if _, err := os.Stat(filepath.Join(root, "link.x")); err != nil {
		return "", "", fmt.Errorf("gd: GOOS=ps5 needs the OpenOrbis toolchain, and %s has no link.x", root)
	}
	host := map[string]string{"linux": "linux", "darwin": "macos", "windows": "windows"}[runtime.GOOS]
	fself = filepath.Join(root, "bin", host, "create-fself")
	if runtime.GOOS == "windows" {
		fself += ".exe"
	}
	if _, err := os.Stat(fself); err != nil {
		return "", "", fmt.Errorf("gd: GOOS=ps5 needs the OpenOrbis toolchain's create-fself, and there is none at %s", fself)
	}
	for _, tool := range []string{"clang", "clang++", "ld.lld", "llvm-objcopy", "llvm-ar"} {
		if _, err := exec.LookPath(tool); err != nil {
			return "", "", fmt.Errorf("gd: GOOS=ps5 needs clang and the LLVM tools installed, and %s was not found", tool)
		}
	}
	return root, fself, nil
}

// ps5Flags is what the toolchain's own rules compile with. The compiler's
// wide characters are of 32 bits and the C library's of 16, so the compiler
// is kept from calling the library's wcslen for a loop of its own.
func ps5Flags(toolchain string) []string {
	return []string{"--target=x86_64-pc-freebsd12-elf", "-fPIC", "-funwind-tables", "-fno-builtin-wcslen",
		"-isysroot", toolchain, "-isystem", filepath.Join(toolchain, "include")}
}

// ps5 returns the engine as a library for the PS5, building it when it has
// not been built.
func (custom engine) ps5() (string, error) {
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(src, "platform", "ps5", "detect.py")); err != nil {
		return "", fmt.Errorf("gd: GOOS=ps5 needs an engine with a PS5 platform, and %s has none (platform/ps5)", custom.source())
	}
	library, err := custom.artifact(src, commit, "ps5", "amd64", false, "libgodot.a")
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
	args := []string{"platform=ps5", "arch=x86_64", "target=" + engineTarget(false), "library_type=static_library"}
	fmt.Printf("gd: building engine %s for the PS5 (%s), this will take a while\n", commit[:12], engineTarget(false))
	if err := custom.scons(src, nil, args...); err != nil {
		return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
	}
	return library, custom.combine(zig, src, library, ".ps5."+engineTarget(false)+".x86_64")
}

func (PS5) Run(args ...string) error {
	return fmt.Errorf("gd run: a program for the PS5 runs on one, or in an emulator of it: gd build makes it (%s)", filepath.Join("releases", "ps5", "amd64", project.Name))
}

func (PS5) Test(args ...string) error {
	return fmt.Errorf("gd test: tests cannot be run for the PS5 from here")
}

func (ps5 PS5) Build(args ...string) error { return ps5.BuildMain(args...) }

// BuildMain builds the project's program, into releases/ps5/amd64.
func (PS5) BuildMain(args ...string) error {
	if !project.IncludesGo {
		return fmt.Errorf("gd: GOOS=ps5 is for a project with Go code")
	}
	toolchain, fself, err := openOrbis()
	if err != nil {
		return err
	}
	custom, ok := customEngine()
	if !ok || custom.Repository == "" {
		return fmt.Errorf("gd: GOOS=ps5 needs the project's engine to be one with a PS5 platform (engine/repository in the [gd] section of project.godot)")
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot", "ps5")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return xray.New(err)
	}
	library, err := custom.ps5()
	if err != nil {
		return xray.New(err)
	}
	object, host, module, err := consoleProgram("ps5", "amd64", dir, args)
	if err != nil {
		return err
	}
	root := toolchain
	tool := func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		// (create-fself finds the toolchain by it.)
		cmd.Env = append(os.Environ(), "OO_PS4_TOOLCHAIN="+root)
		return cmd.Run()
	}
	// The system's graphics libraries are not the toolchain's to have.
	root, err = ps5Toolchain(toolchain, dir, tool)
	if err != nil {
		return err
	}
	// The two hosts: the engine's of the program, with its entry, and the
	// program's of a system.
	source, err := consoleEntry(dir)
	if err != nil {
		return xray.New(err)
	}
	flags := ps5Flags(toolchain)
	entry := filepath.Join(dir, "godot_main.o")
	if err := tool("clang", append(flags, "-O2", "-w", "-c", "-I", host, "-I", module,
		"-DGD_MAIN_EXTENSION=\"res://"+project.ExtensionFile(project.GraphicsDirectory)+"\"",
		"-DGD_MAIN_PACK=\"/app0/"+ps5Pack+"\"",
		"-o", entry, source)...); err != nil {
		return xray.New(err)
	}
	system := filepath.Join(dir, "godot_host.o")
	if err := tool("clang++", append(ps5Flags(toolchain), "-isystem", filepath.Join(toolchain, "include", "c++", "v1"),
		"-O2", "-w", "-c", "-I", host, "-o", system, filepath.Join(host, "gohost.cpp"))...); err != nil {
		return xray.New(err)
	}
	// The toolchain's tool sizes a program's data by its .bss section alone,
	// and the Go program has a second of the kind.
	program := filepath.Join(dir, "program.ps5.o")
	if err := tool("llvm-objcopy", "--rename-section", ".noptrbss=.bss", object, program); err != nil {
		return xray.New(err)
	}
	// (a weak symbol that nothing defines is nothing, not one for the
	// system to find, which the tool has no library for.)
	elf := filepath.Join(dir, "program.elf")
	if err := tool("ld.lld", entry, system, program, library, "-o", elf,
		"-m", "elf_x86_64", "-pie", "--script", filepath.Join(toolchain, "link.x"), "--eh-frame-hdr",
		"--gc-sections", "-z", "nodynamic-undefined-weak",
		"-L"+filepath.Join(root, "lib"), "-lc", "-lkernel", "-lc++", "-lSceRandom", "-lSceNet", "-lScePad", "-lSceAudioOut", "-lSceUserService",
		"--as-needed", "-lSceAgc", "-lSceAgcDriver", "-lSceVideoOut", "--no-as-needed",
		filepath.Join(toolchain, "lib", "crt1.o")); err != nil {
		return xray.New(err)
	}
	out := filepath.Join(project.ReleasesDirectory, "ps5", "amd64", project.Name)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return xray.New(err)
	}
	// The tool makes the system's two forms of the program: the one that a
	// console loads, and the one that it is made of, which the console's
	// emulators load.
	oelf := filepath.Join(dir, "program.oelf")
	if err := tool(fself, "-in="+elf, "-out="+oelf, "--eboot", filepath.Join(out, "eboot.fself"), "--paid", "0x3800000000000011"); err != nil {
		return xray.New(err)
	}
	// The toolchain is the PlayStation 4's, and marks a program as one for
	// it: a byte of the header (the version of the system's ABI) is what
	// tells one for the PlayStation 5.
	data, err := os.ReadFile(oelf)
	if err != nil {
		return xray.New(err)
	}
	if len(data) < 16 || string(data[:4]) != "\x7fELF" {
		return fmt.Errorf("gd: %s is not the program that create-fself was to make", oelf)
	}
	data[8] = 2
	if err := ps5Identify(data); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "eboot.bin"), data, 0o644); err != nil {
		return xray.New(err)
	}
	// What the system reads of a title before it starts it: the memory that
	// the program's allocations are from is of the size here (it is 448 MiB
	// for a title that does not say, which an engine with a renderer and a
	// Go program's heap do not fit in).
	if err := os.MkdirAll(filepath.Join(out, "sce_sys"), 0o755); err != nil {
		return xray.New(err)
	}
	if err := os.WriteFile(filepath.Join(out, "sce_sys", "param.json"), []byte(ps5Parameters), 0o644); err != nil {
		return xray.New(err)
	}
	if err := ps5Export(custom, filepath.Join(out, ps5Pack)); err != nil {
		return err
	}
	fmt.Println("gd: exported", out)
	return nil
}

// ps5Parameters is the sce_sys/param.json of a title.
const ps5Parameters = `{
	"titleId": "GDGD00001",
	"contentId": "IV0000-GDGD00001_00-0000000000000000",
	"contentVersion": "01.000.000",
	"kernel": {
		"flexibleMemorySize": 2147483648
	}
}
`
