package builder

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

var (
	//go:embed bundled/musl
	musl_sdk embed.FS
)

var built_musl bool

// BuildAgain has the next build of a musl editor be made, although there has
// been one: of something else.
func BuildAgain() { built_musl = false }

// Musl builds a Linux program with the engine linked in: one executable for any
// distribution, whichever libc it has (see [linuxLibc]). It is what a release for
// GOOS=linux is, and the editor of a musl host, which it is named after.
type Musl struct {
	lib string
	out string

	objects []string // sources linked into out along with the engine.

	// strip the symbols and debug information from out, which is a
	// release: tens of megabytes of every export, which nobody runs a
	// debugger on. An editor keeps them.
	strip bool
}

func (musl Musl) Build(args ...string) (err error) {
	goos := os.Getenv("GOOS")
	os.Setenv("GOOS", "linux")
	defer os.Setenv("GOOS", goos)
	defer restoreCC()()
	if built_musl {
		return nil
	}
	defer func() {
		built_musl = true
	}()
	// a Godot project with no Go code of its own is linked with a Go
	// program that only starts the engine up.
	if !project.IncludesGo {
		stub, err := stubModule()
		if err != nil {
			return xray.New(err)
		}
		current, err := os.Getwd()
		if err != nil {
			return xray.New(err)
		}
		if err := os.Chdir(stub); err != nil {
			return xray.New(err)
		}
		defer os.Chdir(current)
		defer stubEnv()()
	}
	work, err := muslWorkDirectory()
	if err != nil {
		return xray.New(err)
	}
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	libc, err := linuxLibcFor(GOARCH)
	if err != nil {
		return xray.New(err)
	}
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return xray.New(err)
	}
	if musl.lib == "" {
		libgodot, err := tooling.LibGodotEditor.LookupPlatform(libc.engine, GOARCH)
		if err != nil {
			return xray.New(err)
		}
		musl.lib = libgodot
	}
	var runsHere bool // out is the engine this gd goes on to run.
	if musl.out == "" {
		musl.out = filepath.Join(work, "musl_"+GOARCH+".editor")
		// This editor is the engine binary on hosts that have no other:
		// musl linux systems, and android (Termux), where it runs headless on
		// the Android kernel.
		hostRunsEditor := runtime.GOOS == "android"
		if runtime.GOOS == "linux" {
			version, _ := tooling.ListDynamicDependencies.CombinedOutput("--version")
			hostRunsEditor = strings.HasPrefix(version, "musl")
		}
		runsHere = hostRunsEditor
	}
	// setting the project up and linking the editor are done one gd at a
	// time in a project; compiling the Go code, which is most of a build and
	// which go itself keeps safe between processes, is not, so any number of
	// runs build side by side and only take turns for a moment each.
	unlock, err := lockBuilds(project.GraphicsDirectory)
	if err != nil {
		return xray.New(err)
	}
	defer func() { unlock() }()
	if err := project.SetupFiles(musl_sdk, "bundled/musl", filepath.Join(gdpaths.Lib, "musl")); err != nil {
		return xray.New(err)
	}
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		return xray.New(err)
	}
	overlay, err := muslOverlay(GOROOT)
	if err != nil {
		return xray.New(err)
	}
	// and CXX, for a package's C++ (cgo compiles it with CXX, which is
	// otherwise the host's, whose libstdc++ the link does not have).
	for name, driver := range map[string]string{"CC": "cc", "CXX": "c++"} {
		if err := os.Setenv(name, tooling.Words(zig, driver, "-target", libc.target)); err != nil {
			return xray.New(err)
		}
	}
	libgo := filepath.Join(work, fmt.Sprintf("musl_%v.a", GOARCH))
	args, tags := userTags(muslTags(), args)
	if !project.IncludesGo {
		tags += ",gdstub" // see startup/graphics_packages_stub.go
	}
	args, err = archiver(args)
	if err != nil {
		return xray.New(err)
	}
	unlock()
	unlock = func() {}
	// the archive is built under a name of this gd's own and takes the
	// shared name only if it differs from what is there.
	built := filepath.Join(work, fmt.Sprintf("musl_%v.%d.a", GOARCH, os.Getpid()))
	defer os.Remove(built)
	defer os.Remove(strings.TrimSuffix(built, ".a") + ".h")
	if err := tooling.Go.Action("build", packageLast(args, "-tags", tags, "-buildmode=c-archive", "-overlay="+overlay, "-o", built)); err != nil {
		return xray.New(err)
	}
	// Forward each linked package's linker flags to the final link (see
	// cgoLinkFlags). -lc++ goes last so libc++ resolves any C++ symbols those
	// archives pull in.
	linkArgs, err := libc.link()
	if err != nil {
		return xray.New(err)
	}
	zigArgs := append([]string{"cc", "-target", libc.target}, linkArgs...)
	zigArgs = append(zigArgs, musl.objects...)
	zigArgs = append(zigArgs, musl.lib, libgo)
	cgoFlags, err := cgoLinkFlags(tags)
	if err != nil {
		return xray.New(err)
	}
	zigArgs = append(zigArgs, cgoFlags...)
	zigArgs = append(zigArgs, tooling.CGOLDFlags()...)
	zigArgs = append(zigArgs, "-lc++")
	if musl.strip {
		zigArgs = append(zigArgs, "-s")
	}
	if unlock, err = lockBuilds(project.GraphicsDirectory); err != nil {
		unlock = func() {}
		return xray.New(err)
	}
	if err := replaceIfChanged(libgo, built); err != nil {
		return xray.New(err)
	}
	if err := linkStatic(musl.out, libgo, zigArgs...); err != nil {
		return xray.New(err)
	}
	if err := libc.check(musl.out); err != nil {
		return err
	}
	if runsHere {
		tooling.Godot.Path = holdExecutable(musl.out)
	}
	return nil
}

// muslWorkDirectory returns the directory that the archive and the editor of
// a musl build go in: the graphics directory of a graphics.gd project, where
// its .gitignore names them, and the .godot directory (which is never
// committed) of a Godot project, which is the user's own.
func muslWorkDirectory() (string, error) {
	if project.IncludesGo {
		return project.GraphicsDirectory, nil
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot", "gd")
	return dir, os.MkdirAll(dir, 0o755)
}

// restoreCC returns a func that restores CC and CXX to their values at the time of the
// call. The musl builder points CC at zig targeting musl for its own compile;
// when it runs as tooling for another target (the on-device android extension
// build relies on the ambient CC) that must not leak out.
func restoreCC() func() { return restoreEnv("CC", "CXX") }

// restoreEnv returns a func that restores the named environment variables to
// their values (or absence) at the time of the call.
func restoreEnv(names ...string) func() {
	values := make(map[string]string)
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			values[name] = value
		}
	}
	return func() {
		for _, name := range names {
			if value, ok := values[name]; ok {
				os.Setenv(name, value)
			} else {
				os.Unsetenv(name)
			}
		}
	}
}

// ignoreEnabledExtensions disables every GDExtension for the duration of an export with
// the engine linked in, which is not known to be able to load one (on some hosts it
// borrows the host's dynamic loader, for a second libc), so any extension required at runtime must instead be statically
// linked and self-registered — e.g. GDExtensionManager.load_extension_from_function. We
// rename the project's *.gdextension files aside so Godot's import scan finds none: it then
// drops extension_list.cfg and the export bundles no extension loaders. The returned func
// restores everything for the editor and other-platform builds, so callers MUST defer it.
//
// With keepLinked, graphics.gd's own go.gdextension stays where it is: its code is
// linked into the program, which registers it under that path (LIBGODOT_MAIN_EXTENSION) so
// that the engine does not load it again, and the export leaves it out (see
// [excludeFromExport]). An editor open on the project never sees it go.
//
// What the export goes without is said, with the given advice on what to do for it.
func ignoreEnabledExtensions(keepLinked bool, advice string) (restore func(), err error) {
	dir := project.GraphicsDirectory
	var found []string
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".godot" { // huge import cache, never holds .gdextension files
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".gdextension") && !(keepLinked && project.IncludesGo && (path == filepath.Join(dir, project.ExtensionName) || path == filepath.Join(dir, project.LegacyExtensionName))) {
			found = append(found, path)
		}
		return nil
	}); err != nil {
		return func() {}, xray.New(err)
	}
	if lacking := foreignExtensions(dir, found); len(lacking) > 0 {
		fmt.Fprintln(os.Stderr, strings.TrimSpace(fmt.Sprintf("gd: warning: this release is one executable, which does not load GDExtensions: it goes without %s (other than what is linked into the Go program). %s", strings.Join(lacking, ", "), advice)))
	}
	var disabled []string
	restore = func() {
		for _, path := range disabled {
			os.Rename(path+".disabled", path)
		}
	}
	for _, path := range found {
		if err := os.Rename(path, path+".disabled"); err != nil {
			restore()
			return func() {}, xray.New(err)
		}
		disabled = append(disabled, path)
	}
	if len(disabled) == 0 {
		return restore, nil
	}
	// Godot regenerates extension_list.cfg from the (now-absent) .gdextension files — i.e.
	// removes it; keep the original so the editor's loaded-extension list survives the build.
	extList := filepath.Join(dir, ".godot", "extension_list.cfg")
	if saved, e := os.ReadFile(extList); e == nil {
		os.Remove(extList)
		inner := restore
		restore = func() {
			inner()
			os.WriteFile(extList, saved, 0644)
		}
	}
	return restore, nil
}

// foreignExtensions returns those of the .gdextension files at the given paths that
// are not gd's own, relative to dir.
func foreignExtensions(dir string, paths []string) []string {
	var foreign []string
	for _, path := range paths {
		name, err := filepath.Rel(dir, path)
		if err != nil {
			name = path
		}
		if project.IncludesGo && (name == project.ExtensionName || name == project.LegacyExtensionName) {
			continue
		}
		foreign = append(foreign, filepath.ToSlash(name))
	}
	return foreign
}

func (musl Musl) BuildMain(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	var arch string
	switch GOARCH {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "arm64"
	default:
		return fmt.Errorf("gd build: cannot build a linux/%v executable with the engine linked in, GOOS=glibc gd build exports one with the engine's own executable", GOARCH)
	}
	preset, template := "Linux "+arch, "godot.linux_libgodot.template_release."+arch
	libc, err := linuxLibcFor(GOARCH)
	if err != nil {
		return xray.New(err)
	}
	musl.out = filepath.Join(project.GraphicsDirectory, ".godot", template)
	// asked before anything is built, which may be for nothing. The preset
	// is what a GOOS=glibc release and the editor export with too, so it
	// has the template for as long as this takes.
	const option = "custom_template/release"
	was, err := presetOption(preset, option)
	if err != nil {
		return xray.New(err)
	}
	if set, err := presetTemplate(preset, option, ".godot/"+template, ""); err != nil {
		return xray.New(err)
	} else if !set {
		return fmt.Errorf("gd: the export preset %q has a template of its own (%s=%q), which GOOS=linux cannot export with: the Go program is the executable, with the engine in it. GOOS=glibc gd build exports with it, or clear it", preset, option, was)
	}
	if gdTemplate.MatchString(was) {
		was = "" // of an export that did not get to put it back.
	}
	defer setPresetOption(preset, option, was)
	if custom, ok := customEngine(); ok {
		musl.lib, err = custom.linux(GOARCH, libc)
	} else {
		musl.lib, err = tooling.LibGodot.LookupPlatform(libc.engine, GOARCH)
	}
	if err != nil {
		return xray.New(err)
	}
	pck, err := pckSection()
	if err != nil {
		return xray.New(err)
	}
	musl.objects = append(musl.objects, pck)
	musl.strip = true
	built_musl = false
	if err := musl.Build(args...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	restoreExtensions, err := ignoreEnabledExtensions(true, "GOOS=glibc gd build makes a release that loads them.")
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	if project.IncludesGo {
		// the export template is the Go program, which has graphics.gd's
		// extension linked in: the export goes without its libraries.
		restorePreset, err := excludeFromExport(preset, project.ExtensionFile(project.GraphicsDirectory))
		if err != nil {
			return xray.New(err)
		}
		defer restorePreset()
	}
	// Godot exits 0 when an export fails, so the result is checked for.
	exportPath, err := presetExportPath(preset)
	if err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		return xray.New(err)
	}
	os.Remove(exportPath)
	// and what gd exported beside it when a release for Linux was the engine's
	// own executable, which this one does not need.
	os.Remove(filepath.Join(filepath.Dir(exportPath), "linux_"+GOARCH+".so"))
	if err := tooling.Godot.Exec("--headless", "--export-release", preset, exportPath); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", preset, exportPath)
	}
	fmt.Println("gd: exported", exportPath)
	return nil
}

func (musl Musl) Run(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd run: cannot run linux/%v executable on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	build, engine := SplitRunArgs(args)
	if err := musl.Build(build...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return tooling.Godot.Exec(engine...)
}

func (musl Musl) Test(args ...string) error {
	if built_musl {
		return nil
	}
	defer func() {
		built_musl = true
	}()
	if !project.IncludesGo {
		return errors.New("cannot run 'gd test' on a project that does not include Go code")
	}
	goos := os.Getenv("GOOS")
	os.Setenv("GOOS", "linux")
	defer os.Setenv("GOOS", goos)
	defer restoreCC()()
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	// The program also runs on the Android kernel (Termux), headless.
	if (runtime.GOOS != "linux" && runtime.GOOS != "android") || runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd test: cannot run linux/%v tests on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	libc, err := linuxLibcFor(GOARCH)
	if err != nil {
		return xray.New(err)
	}
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return xray.New(err)
	}
	if err := project.SetupFiles(musl_sdk, "bundled/musl", filepath.Join(gdpaths.Lib, "musl")); err != nil {
		return xray.New(err)
	}
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		return xray.New(err)
	}
	overlay, err := muslOverlay(GOROOT)
	if err != nil {
		return xray.New(err)
	}
	if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", libc.target)); err != nil {
		return xray.New(err)
	}
	libgo := filepath.Join(project.GraphicsDirectory, fmt.Sprintf("musl_%v.a", GOARCH))
	// the tests are built into the archive and the editor that a run of the
	// project builds, so they take their turn with it (see [Musl.Build]).
	unlock, err := lockBuilds(project.GraphicsDirectory)
	if err != nil {
		return xray.New(err)
	}
	defer func() { unlock() }()
	// args go on to the test binary, the archiver's flag stays with go.
	ar, err := archiver(nil)
	if err != nil {
		return xray.New(err)
	}
	args, tags := userTags(muslTags(), args)
	if err := tooling.Go.Action("test", args, append(ar, "-c", "-tags", tags, "-buildmode=c-archive", "-overlay="+overlay, "-o", libgo)...); err != nil {
		return xray.New(err)
	}
	libgodot, err := tooling.LibGodotEditor.LookupPlatform(libc.engine, GOARCH)
	if err != nil {
		return xray.New(err)
	}
	editor := filepath.Join(project.GraphicsDirectory, "musl_"+GOARCH+".editor")
	linkArgs, err := libc.link()
	if err != nil {
		return xray.New(err)
	}
	if err := linkStatic(editor, libgo, append(append([]string{"c++", "-target", libc.target}, linkArgs...), libgo, libgodot)...); err != nil {
		return xray.New(err)
	}
	if err := libc.check(editor); err != nil {
		return err
	}
	tooling.Godot.Path = holdExecutable(editor)
	unlock()
	unlock = func() {}

	// project.Setup imports the graphics directory after this callback returns,
	// which is too late for the suite we are about to run — now that there is an
	// editor to do it with, import anything still waiting for it.
	if err := project.Import(); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	args = append(args, "--headless")
	return tooling.Godot.Exec(args...)
}

// muslOverlay writes the GOROOT runtime-overlay file for musl builds and
// returns its path. The fastcb resident-callback cgocall.go replacement
// (bundled, see fastcb.go) is merged in by default, composing with the standard
// musl runtime1.go/os_linux.go overlays.
func muslOverlay(GOROOT string) (string, error) {
	replace := map[string]string{
		filepath.Join(GOROOT, "src", "runtime", "runtime1.go"): filepath.Join(gdpaths.Lib, "musl", "runtime1.go.overlay"),
		filepath.Join(GOROOT, "src", "runtime", "os_linux.go"): filepath.Join(gdpaths.Lib, "musl", "os_linux.go.overlay"),
	}
	if p := fastcbCgocall("musl"); p != "" {
		// The bundled cgocall.go needs the rest of them, so it is all or nothing.
		companions, err := fastcbFiles(strings.TrimSpace(GOROOT))
		if err != nil {
			fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: %v\n", err)
			return writeOverlay("musl.json", replace)
		}
		replace[filepath.Join(GOROOT, "src", "runtime", "cgocall.go")] = p
		for name, path := range companions {
			replace[filepath.Join(GOROOT, "src", "runtime", name)] = path
		}
	}
	return writeOverlay("musl.json", replace)
}

// muslTags returns the build-tag list for musl builds; GD_EXTRA_TAGS appends
// additional tags (comma-separated), e.g. fastcboverlay.
func muslTags() string { return mergeTags("musl", "musl") }
