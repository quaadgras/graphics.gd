package builder

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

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
// gd.h and gd.c). The result is one executable, as a musl build is: the
// engine is the process, and the program is its extension.
//
// The engine that the program is linked with is the one for this machine's
// system (linux, against musl). GOARCH=thasm, a program that an engine
// loads from a file, is not built by gd yet.
type Godot struct {
	lib string
	out string

	objects []string // sources linked into out along with the engine.
	strip   bool
}

//go:embed bundled/godot/main.c
var godotMain []byte

func godotTarget(GOARCH string) (triple, arch string, err error) {
	if runtime.GOOS != "linux" {
		return "", "", fmt.Errorf("gd: GOOS=godot is built for an engine on linux so far, not on %v", runtime.GOOS)
	}
	switch GOARCH {
	case "amd64":
		return "x86_64-linux-musl", "x86_64", nil
	case "arm64":
		return "aarch64-linux-musl", "arm64", nil
	case "thasm":
		return "", "", fmt.Errorf("gd: GOOS=godot GOARCH=thasm (a program that the engine loads from a file) is not built by gd yet")
	default:
		return "", "", fmt.Errorf("gd: GOOS=godot has no GOARCH=%v", GOARCH)
	}
}

func (godot Godot) Build(args ...string) error {
	if !project.IncludesGo {
		return fmt.Errorf("gd: GOOS=godot is for a project with Go code")
	}
	GOARCH := runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	triple, _, err := godotTarget(GOARCH)
	if err != nil {
		return err
	}
	// The host is the Go distribution's, which has to be compiler.gd.
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		return xray.New(err)
	}
	host := filepath.Join(strings.TrimSpace(GOROOT), "misc", "godot")
	if _, err := os.Stat(filepath.Join(host, "gdhost.c")); err != nil {
		return fmt.Errorf("gd: GOOS=godot needs compiler.gd's go command (https://compiler.gd), and %s has no host for the engine (misc/godot)", strings.TrimSpace(GOROOT))
	}
	module, err := tooling.Go.Output("list", "-m", "-f", "{{.Dir}}", "graphics.gd")
	if err != nil {
		return xray.New(err)
	}
	module = strings.TrimSpace(module)
	work := project.GraphicsDirectory
	if godot.lib == "" {
		if godot.lib, err = tooling.LibGodotEditor.LookupPlatform("musl", GOARCH); err != nil {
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
	os.Setenv("GOFLAGS", strings.Join(slices.DeleteFunc(strings.Fields(os.Getenv("GOFLAGS")), func(flag string) bool {
		return strings.HasPrefix(flag, "-toolexec=")
	}), " "))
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
	if err := tooling.Go.Action("build", args, "-o", built); err != nil {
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
	zigArgs := append([]string{"c++", "-target", triple, "-static"}, godot.objects...)
	zigArgs = append(zigArgs, hostObject, object, godot.lib, "-lpthread", "-lm")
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
	if err := linkStatic(godot.out, object, zigArgs...); err != nil {
		return xray.New(err)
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
	_, arch, err := godotTarget(GOARCH)
	if err != nil {
		return err
	}
	const template = "custom_template/release"
	name := "godot.godot.template_release." + arch
	godot.out = filepath.Join(project.GraphicsDirectory, ".godot", name)
	if custom, ok := customEngine(); ok {
		godot.lib, err = custom.linux(GOARCH)
	} else {
		godot.lib, err = tooling.LibGodot.LookupPlatform("musl", GOARCH)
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
	// The export is the musl preset's (the same engine, for the same
	// system), with this executable as its template for the length of it.
	preset := "Musl " + arch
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
	defer setPresetOption(preset, template, was)
	restoreExtensions, err := ignoreEnabledExtensions(true)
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

func (godot Godot) Run(args ...string) error {
	GOARCH := runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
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
