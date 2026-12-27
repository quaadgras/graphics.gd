package builder

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// Godot builds a project for GOOS=godot, compiler.gd's target for a
// program that has the engine as its system: the Go code is compiled to
// an object of the machine's own instructions (GOARCH=amd64 or arm64),
// with no C of its own and nothing of an operating system in it, which gd
// links with the engine (as a library) and the host that the engine runs
// it by (compiler.gd's misc/godot, compiled here against this module's
// gd.h and gd.c). The result is one executable, as a GOOS=linux build is: the
// engine is the process, and the program is its extension.
//
// The engine that the program is linked with is the one for this machine's
// system: that of GOOS=linux, with the libc of that (see [linuxLibc]).
//
// GOARCH=thasm is for an engine that cannot have code added to it (an iOS
// app): the program is compiled to arm64 instructions and translated
// (compiler.gd's thasm) to a file, go.thasm, that an engine with the
// fork's thasm module runs. The extension's file names it for such an
// engine, and what is exported is the project's pack with it, for an
// engine that is already there.
type Godot struct {
	lib string
	out string

	objects []string // sources linked into out along with the engine.
	strip   bool
}

//go:embed bundled/godot/main.c
var godotMain []byte

//go:embed bundled/godot/thasm.c
var thasmMain []byte

func godotTarget(GOARCH string) (libc linuxLibc, arch string, err error) {
	if runtime.GOOS != "linux" {
		return libc, "", fmt.Errorf("gd: GOOS=godot is built for an engine on linux so far, not on %v", runtime.GOOS)
	}
	switch GOARCH {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "arm64"
	case "thasm":
		return libc, "arm64", nil
	default:
		return libc, "", fmt.Errorf("gd: GOOS=godot has no GOARCH=%v", GOARCH)
	}
	libc, err = linuxLibcFor(GOARCH)
	return libc, arch, err
}

func (godot Godot) Build(args ...string) error {
	if !project.IncludesGo {
		return fmt.Errorf("gd: GOOS=godot is for a project with Go code")
	}
	GOARCH := runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if GOARCH == "thasm" {
		return godot.translate(args...)
	}
	libc, _, err := godotTarget(GOARCH)
	if err != nil {
		return err
	}
	triple := libc.target
	// The host is the Go distribution's, which has to be compiler.gd.
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		return xray.New(err)
	}
	host := filepath.Join(strings.TrimSpace(GOROOT), "misc", "godot")
	if _, err := os.Stat(filepath.Join(host, "gohost.cpp")); err != nil {
		return fmt.Errorf("gd: GOOS=godot needs compiler.gd's go command (https://compiler.gd), and %s has no host for the engine (misc/godot)", strings.TrimSpace(GOROOT))
	}
	module, err := tooling.Go.Output("list", "-m", "-f", "{{.Dir}}", "graphics.gd")
	if err != nil {
		return xray.New(err)
	}
	module = strings.TrimSpace(module)
	work := project.GraphicsDirectory
	if godot.lib == "" {
		if godot.lib, err = tooling.LibGodotEditor.LookupPlatform(libc.engine, GOARCH); err != nil {
			return xray.New(err)
		}
	}
	runsHere := godot.out == ""
	if runsHere {
		godot.out = filepath.Join(work, "godot_"+GOARCH+".editor")
	}
	defer restoreEnv("GOOS", "CGO_ENABLED", "GOFLAGS")()
	os.Setenv("GOOS", "godot")
	os.Setenv("CGO_ENABLED", "0")
	// (The compiler that gd builds for other targets is of the stock Go.)
	os.Setenv("GOFLAGS", tooling.Words(slices.DeleteFunc(tooling.SplitWords(os.Getenv("GOFLAGS")), func(flag string) bool {
		return strings.HasPrefix(flag, "-toolexec=")
	})...))
	args, tags := userTags(mergeTags("godot", ""), args)
	// a c-archive's flags, which an object has no use for.
	args = slices.DeleteFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-ldflags") })
	if !slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-gcflags=all=") }) {
		// compiler.gd checks pointer conversions by default, which the
		// module's own tables of the engine's classes do not pass.
		args = append(args, "-gcflags=all=-d=checkptr=0")
	}
	unlock, err := lockBuilds(project.GraphicsDirectory)
	if err != nil {
		return xray.New(err)
	}
	defer func() { unlock() }()
	unlock()
	unlock = func() {}
	object := filepath.Join(work, fmt.Sprintf("godot_%v.o", GOARCH))
	built := filepath.Join(work, fmt.Sprintf("godot_%v.%d.o", GOARCH, os.Getpid()))
	defer os.Remove(built)
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	if err := tooling.Go.Action("build", packageLast(args, "-o", built)); err != nil {
		return xray.New(err)
	}
	// The host, with the engine's entry for it.
	dir := filepath.Join(project.GraphicsDirectory, ".godot")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return xray.New(err)
	}
	source := filepath.Join(dir, "godot_main.c")
	if was, err := os.ReadFile(source); err != nil || string(was) != string(godotMain) {
		if err := os.WriteFile(source, godotMain, 0o644); err != nil {
			return xray.New(err)
		}
	}
	hostObject := filepath.Join(dir, fmt.Sprintf("godot_main_%v.o", GOARCH))
	hostBuilt := filepath.Join(dir, fmt.Sprintf("godot_main_%v.%d.o", GOARCH, os.Getpid()))
	defer os.Remove(hostBuilt)
	if err := tooling.Zig.Exec("cc", "-target", triple, "-O2", "-w", "-c",
		"-I", host, "-I", module,
		"-DGD_MAIN_EXTENSION=\"res://"+project.ExtensionFile(project.GraphicsDirectory)+"\"",
		"-o", hostBuilt, source); err != nil {
		return xray.New(err)
	}
	// What the program has of a system (compiler.gd's gohost.h), which is
	// the C and C++ standards' and nothing of linux's.
	systemObject := filepath.Join(dir, fmt.Sprintf("godot_host_%v.o", GOARCH))
	systemBuilt := filepath.Join(dir, fmt.Sprintf("godot_host_%v.%d.o", GOARCH, os.Getpid()))
	defer os.Remove(systemBuilt)
	if err := tooling.Zig.Exec("c++", "-target", triple, "-std=c++17", "-O2", "-w", "-c",
		"-I", host, "-o", systemBuilt, filepath.Join(host, "gohost.cpp")); err != nil {
		return xray.New(err)
	}
	linkArgs, err := libc.link()
	if err != nil {
		return xray.New(err)
	}
	loader, err := libc.borrow(module, dir)
	if err != nil {
		return err
	}
	zigArgs := append([]string{"c++", "-target", triple}, linkArgs...)
	zigArgs = append(append(zigArgs, loader...), godot.objects...)
	zigArgs = append(zigArgs, hostObject, systemObject, object, godot.lib, "-lpthread", "-lm")
	if godot.strip {
		zigArgs = append(zigArgs, "-s")
	}
	if unlock, err = lockBuilds(project.GraphicsDirectory); err != nil {
		unlock = func() {}
		return xray.New(err)
	}
	if err := replaceIfChanged(object, built); err != nil {
		return xray.New(err)
	}
	if err := replaceIfChanged(hostObject, hostBuilt); err != nil {
		return xray.New(err)
	}
	if err := replaceIfChanged(systemObject, systemBuilt); err != nil {
		return xray.New(err)
	}
	if err := linkStatic(godot.out, object, zigArgs...); err != nil {
		return xray.New(err)
	}
	if err := libc.check(godot.out); err != nil {
		return err
	}
	if runsHere {
		tooling.Godot.Path = holdExecutable(godot.out)
	}
	return nil
}

// BuildMain exports the project as one executable, into releases/godot.
func (godot Godot) BuildMain(args ...string) error {
	GOARCH := runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if GOARCH == "thasm" {
		return godot.pack(args...)
	}
	libc, arch, err := godotTarget(GOARCH)
	if err != nil {
		return err
	}
	const template = "custom_template/release"
	name := "godot.godot.template_release." + arch
	godot.out = filepath.Join(project.GraphicsDirectory, ".godot", name)
	if custom, ok := customEngine(); ok {
		godot.lib, err = custom.linux(GOARCH, libc)
	} else {
		godot.lib, err = tooling.LibGodot.LookupPlatform(libc.engine, GOARCH)
	}
	if err != nil {
		return xray.New(err)
	}
	pck, err := pckSection()
	if err != nil {
		return xray.New(err)
	}
	godot.objects = append(godot.objects, pck)
	godot.strip = true
	if err := godot.Build(args...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// The export is the Linux preset's (the same engine, for the same
	// system), with this executable as its template for the length of it.
	preset := "Linux " + arch
	was, err := presetOption(preset, template)
	if err != nil {
		return xray.New(err)
	}
	set, err := presetTemplate(preset, template, ".godot/"+name, "which GOOS=godot cannot be exported with")
	if err != nil {
		return xray.New(err)
	}
	if !set {
		return fmt.Errorf("gd: the export preset %q has a template of its own", preset)
	}
	if gdTemplate.MatchString(was) {
		was = "" // of an export that did not get to put it back.
	}
	defer setPresetOption(preset, template, was)
	restoreExtensions, err := ignoreEnabledExtensions(true, "")
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	// the program is in the executable: the export goes without the
	// extension's libraries.
	restorePreset, err := excludeFromExport(preset, project.ExtensionFile(project.GraphicsDirectory))
	if err != nil {
		return xray.New(err)
	}
	defer restorePreset()
	exportPath := filepath.Join(project.ReleasesDirectory, "godot", GOARCH, project.Name)
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		return xray.New(err)
	}
	os.Remove(exportPath)
	if err := tooling.Godot.Exec("--headless", "--export-release", preset, exportPath); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", preset, exportPath)
	}
	fmt.Println("gd: exported", exportPath)
	return nil
}

// ThasmLibrary is the project's program for GOARCH=thasm, beside the
// extension's file, which has an entry for it.
const ThasmLibrary = "go.thasm"

// thasmPreset is the export preset whose resources a pack for a thasm
// engine has: the engine is an iOS app's.
const thasmPreset = "iOS"

// translate builds the project's go.thasm.
func (godot Godot) translate(args ...string) error {
	work := project.GraphicsDirectory
	defer restoreEnv("GOOS", "GOARCH", "GOARM64", "CGO_ENABLED", "GOFLAGS")()
	os.Setenv("GOOS", "godot")
	os.Setenv("GOARCH", "thasm")
	os.Setenv("GOARM64", "v8.1") // atomics are instructions, not calls.
	os.Setenv("CGO_ENABLED", "0")
	os.Setenv("GOFLAGS", tooling.Words(slices.DeleteFunc(tooling.SplitWords(os.Getenv("GOFLAGS")), func(flag string) bool {
		return strings.HasPrefix(flag, "-toolexec=")
	})...))
	args, tags := userTags(mergeTags("godot", ""), args)
	args = slices.DeleteFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-ldflags") })
	if !slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-gcflags=all=") }) {
		args = append(args, "-gcflags=all=-d=checkptr=0")
	}
	// (Linked to be anywhere: an engine has the program where it finds
	// room, which differs by the system and is little on some.)
	args = append(args, "-buildmode=pie")
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	unlock, err := lockBuilds(project.GraphicsDirectory)
	if err != nil {
		return xray.New(err)
	}
	defer unlock()
	program := filepath.Join(work, fmt.Sprintf("godot_thasm.%d.elf", os.Getpid()))
	built := filepath.Join(work, fmt.Sprintf("godot_thasm.%d.thasm", os.Getpid()))
	defer os.Remove(program)
	defer os.Remove(built)
	// (compiler.gd, whatever compiles the rest of the project: an app for
	// iOS has its other code compiled by the stock Go.)
	if _, err := tooling.Compiler.Lookup(); err != nil {
		return xray.New(err)
	}
	if err := tooling.Compiler.Action("build", packageLast(args, "-o", program)); err != nil {
		return xray.New(err)
	}
	// compiler.gd's translator, with the set of gadgets that an engine of
	// its version has.
	if err := tooling.Compiler.Exec("tool", "thasm", program, built); err != nil {
		return fmt.Errorf("gd: translating the program for GOARCH=thasm: %w", err)
	}
	return xray.New(replaceIfChanged(filepath.Join(work, ThasmLibrary), built))
}

// pack exports the project's pack for an engine that runs go.thasm.
func (godot Godot) pack(args ...string) error {
	if err := godot.translate(args...); err != nil {
		return err
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// The program is a file of the project's, which only resources are
	// exported of otherwise.
	restore, err := presetFilter(thasmPreset, "include_filter", ThasmLibrary)
	if err != nil {
		return xray.New(err)
	}
	defer restore()
	exportPath := filepath.Join(project.ReleasesDirectory, "godot", "thasm", project.Name+".pck")
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		return xray.New(err)
	}
	os.Remove(exportPath)
	if err := tooling.Godot.Exec("--headless", "--export-pack", thasmPreset, exportPath); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", thasmPreset, exportPath)
	}
	fmt.Println("gd: exported", exportPath)
	return nil
}

// runThasm runs the project as a thasm program, in the project's engine
// (one with the thasm module, see [thasmSet]) built for this machine: the
// engine's executable is put beside the pack, which is how it finds it.
func (godot Godot) runThasm(args ...string) error {
	if runtime.GOARCH != "arm64" || (runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "android") {
		return fmt.Errorf("gd run: a GOARCH=thasm program runs in an arm64 engine for macOS, iOS or linux, not on %s/%s (gd build makes its pack here)", runtime.GOOS, runtime.GOARCH)
	}
	custom, ok := customEngine()
	if !ok || custom.Repository == "" {
		return fmt.Errorf("gd run: GOARCH=thasm needs the project's engine to be one with the thasm module (engine/repository in the [gd] section of project.godot)")
	}
	build, engineArgs := SplitRunArgs(args)
	engine := filepath.Join(project.ReleasesDirectory, "godot", "thasm", project.Name)
	if runtime.GOOS == "darwin" {
		executable, err := custom.macosExecutable(macosSlices[0])
		if err != nil {
			return xray.New(err)
		}
		if err := copyFile(executable, engine); err != nil {
			return xray.New(err)
		}
	} else if err := thasmEngine(custom, engine); err != nil {
		return xray.New(err)
	}
	if err := os.Chmod(engine, 0o755); err != nil {
		return xray.New(err)
	}
	if err := godot.pack(build...); err != nil {
		return err
	}
	cmd := exec.Command(engine, engineArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// thasmEngine links the project's engine for linux/arm64 (a static
// library) as an executable of its own.
func thasmEngine(custom engine, out string) error {
	libc, err := linuxLibcFor("arm64")
	if err != nil {
		return err
	}
	library, err := custom.linux("arm64", libc)
	if err != nil {
		return err
	}
	module, err := tooling.Go.Output("list", "-m", "-f", "{{.Dir}}", "graphics.gd")
	if err != nil {
		return xray.New(err)
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	source := filepath.Join(dir, "godot_thasm.c")
	if was, err := os.ReadFile(source); err != nil || string(was) != string(thasmMain) {
		if err := os.WriteFile(source, thasmMain, 0o644); err != nil {
			return err
		}
	}
	object := filepath.Join(dir, "godot_thasm.o")
	if err := tooling.Zig.Exec("cc", "-target", libc.target, "-O2", "-w", "-c", "-o", object, source); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	link, err := libc.link()
	if err != nil {
		return err
	}
	loader, err := libc.borrow(strings.TrimSpace(module), dir)
	if err != nil {
		return err
	}
	link = append(append([]string{"c++", "-target", libc.target, "-s"}, link...), loader...)
	if err := linkStatic(out, library, append(link, object, library, "-lpthread", "-lm")...); err != nil {
		return err
	}
	return libc.check(out)
}

// thasmModule reports whether an engine (its source) built for platform
// and arch, as scons names them, has the thasm module: the one that loads
// a GOARCH=thasm program, which is built with a set of gadgets.
func thasmModule(src, platform, arch string) bool {
	if arch != "arm64" || !slices.Contains([]string{"macos", "ios", "linuxbsd"}, platform) {
		return false
	}
	_, err := os.Stat(filepath.Join(src, "modules", "thasm", "config.py"))
	return err == nil
}

// thasmStandardSet is the set of gadgets that compiler.gd translates a
// program with ([Godot.translate]) as assembly, and what it is identified
// by: an engine with the thasm module is built with it, and loads no
// program of another set. It takes a while to make, so it is kept for the
// compiler that made it.
var thasmStandardSet = sync.OnceValues(func() (found thasmGadgets, err error) {
	set, sum, err := makeThasmSet()
	return thasmGadgets{set, sum}, err
})

// thasmGadgets is a set's file and the hash of it.
type thasmGadgets struct{ file, sum string }

func makeThasmSet() (set, sum string, err error) {
	compiler, err := tooling.Compiler.Lookup()
	if err != nil {
		return "", "", err
	}
	if resolved, err := exec.LookPath(compiler); err == nil {
		compiler = resolved
	}
	info, err := os.Stat(compiler)
	if err != nil {
		return "", "", err
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%s %d %d", compiler, info.Size(), info.ModTime().UnixNano()))
	dir := filepath.Join(gdpaths.Lib, "thasm")
	set = filepath.Join(dir, hex.EncodeToString(key[:8])+".S")
	if _, err := os.Stat(set); err != nil {
		fmt.Println("gd: making the engine's set of gadgets for thasm programs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", "", err
		}
		// (one is kept, they are large.)
		if old, err := filepath.Glob(filepath.Join(dir, "*.S")); err == nil {
			for _, name := range old {
				os.Remove(name)
			}
		}
		tmp := filepath.Join(dir, fmt.Sprintf("tmp%d", os.Getpid()))
		defer os.Remove(tmp + ".set")
		defer os.Remove(tmp + ".S")
		if err := tooling.Compiler.Exec("tool", "thasm", "-set", tmp); err != nil {
			return "", "", fmt.Errorf("gd: making the set of gadgets for the engine's thasm module: %w", err)
		}
		if err := os.Rename(tmp+".S", set); err != nil {
			return "", "", err
		}
	}
	sum, err = hashFile(set)
	return set, sum, err
}

// thasmSet puts the set of gadgets in the source of an engine that is
// about to be built with the thasm module (scons's args), where it is not
// kept, for its size.
func thasmSet(src string, args []string) error {
	var platform, arch string
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, "platform="); ok {
			platform = value
		}
		if value, ok := strings.CutPrefix(arg, "arch="); ok {
			arch = value
		}
	}
	if !thasmModule(src, platform, arch) {
		return nil
	}
	set, err := thasmStandardSet()
	if err != nil {
		return err
	}
	name := filepath.Join(src, "modules", "thasm", "thimble_set.S")
	if was, err := hashFile(name); err == nil && was == set.sum {
		return nil
	}
	return copyFile(set.file, name)
}

// presetFilter adds entry to a filter of the export preset (include_filter
// or exclude_filter), and returns what puts the filter back as it was.
func presetFilter(presetName, key, entry string) (restore func(), err error) {
	path := filepath.Join(project.GraphicsDirectory, "export_presets.cfg")
	set := func(update func(was string) string) (was string, err error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		lines := strings.Split(string(data), "\n")
		inPreset := false
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(trimmed, "["):
				inPreset = false
			case trimmed == "name="+strconv.Quote(presetName):
				inPreset = true
			case inPreset && strings.HasPrefix(trimmed, key+"="):
				was, err := strconv.Unquote(strings.TrimPrefix(trimmed, key+"="))
				if err != nil {
					return "", fmt.Errorf("%s of preset %q: %w", key, presetName, err)
				}
				now := update(was)
				if now == was {
					return was, nil
				}
				lines[i] = key + "=" + strconv.Quote(now)
				return was, os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
			}
		}
		return "", fmt.Errorf("no %s for preset %q in %s", key, presetName, path)
	}
	was, err := set(func(was string) string {
		for _, filter := range strings.Split(was, ",") {
			if strings.TrimSpace(filter) == entry {
				return was
			}
		}
		if strings.TrimSpace(was) == "" {
			return entry
		}
		return was + "," + entry
	})
	if err != nil {
		return func() {}, err
	}
	return func() { set(func(string) string { return was }) }, nil
}

func (godot Godot) Run(args ...string) error {
	GOARCH := runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if GOARCH == "thasm" {
		return godot.runThasm(args...)
	}
	if runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd run: cannot run a %v executable on %v", GOARCH, runtime.GOARCH)
	}
	build, engine := SplitRunArgs(args)
	if err := godot.Build(build...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return tooling.Godot.Exec(engine...)
}

func (Godot) Test(args ...string) error {
	return fmt.Errorf("gd test: GOOS=godot has no test builds yet")
}
