package builder

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	lipo "github.com/konoui/lipo/cmd"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/shim"
	"graphics.gd/cmd/gd/internal/tooling"
)

// An export in the default build mode (see [BuildMode]) is the engine as
// an executable (an export template) that loads the Go code as an
// extension. The engine a project configures is built as that executable
// here, for the export presets to name as their custom template, the
// same way it is built as a library for the Go program to link in the
// libgodot mode.

// templateSuffix is the extra_suffix that an engine is built as an
// executable with, which keeps every file of that build apart from those
// of the library build of the same source: they differ in ways that the
// build system would not notice (the C library on linux, the definitions
// of a library build).
const templateSuffix = "template"

// hostSuffix is the extra_suffix of an engine built as an executable with
// the host's compiler (see [engine.hostBuild]), whose files are kept
// apart from those of the build with zig in turn.
const hostSuffix = templateSuffix + ".host"

// isTemplateBuild reports whether the path is a file of the engine's
// build as an executable, which a library is not to be combined from.
func isTemplateBuild(path string) bool {
	return strings.Contains(filepath.Base(path), "."+templateSuffix+".")
}

// built returns the one file that an engine build left in the bin
// directory of src matching the pattern.
func built(src, pattern string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(src, "bin", pattern))
	if len(matches) != 1 {
		return "", fmt.Errorf("gd: the engine's build left %d files matching %s in %s", len(matches), pattern, filepath.Join(src, "bin"))
	}
	return matches[0], nil
}

// hostBuild reports whether an engine for the given platform is to be
// built with what its own build finds on the host, instead of with the
// toolchain gd downloads (zig): when downloads are turned off (see
// [tooling.Local]) and the platform is the host's. The engine returned
// has the compilers that CC and CXX name (as they do for cgo) ahead of
// its options, and the commit names the kind of build, which keeps it
// apart from a build of the same engine with zig.
//
// Only an executable is built this way: an engine that the Go program is
// linked with has to be built as that program is.
func (custom engine) hostBuild(GOOS, GOARCH, commit string) (engine, string, bool) {
	if !tooling.Local() || GOOS != runtime.GOOS {
		return custom, commit, false
	}
	if GOARCH != runtime.GOARCH && GOOS != "darwin" { // Apple's compilers build for either.
		return custom, commit, false
	}
	var compilers []string
	for _, name := range []string{"CC", "CXX"} {
		if value := os.Getenv(name); value != "" {
			compilers = append(compilers, name+"="+value)
		}
	}
	if cc := strings.Fields(os.Getenv("CC")); GOOS == "windows" && len(cc) > 0 {
		// the engine's build prefers Microsoft's compiler to any other.
		name := strings.TrimSuffix(strings.ToLower(filepath.Base(cc[0])), ".exe")
		if name != "cl" && name != "clang-cl" {
			compilers = append(compilers, "use_mingw=yes")
			if strings.Contains(name, "clang") {
				compilers = append(compilers, "use_llvm=yes")
			}
			if path, err := exec.LookPath(cc[0]); err == nil && filepath.Base(filepath.Dir(path)) == "bin" {
				compilers = append(compilers, "mingw_prefix="+filepath.Dir(filepath.Dir(path)))
			}
		}
	}
	custom.Options = append(compilers, custom.Options...)
	return custom, commit + "+host", true
}

// linuxTemplate builds the engine as an executable for linux, against
// glibc (the C library that the Go code it loads is built against), or
// with the host's compiler against its C library (see [engine.hostBuild]).
func (custom engine) linuxTemplate(GOARCH string) (string, error) {
	var arch, triple string
	switch GOARCH {
	case "amd64":
		arch, triple = "x86_64", "x86_64-linux-gnu"
	case "arm64":
		arch, triple = "arm64", "aarch64-linux-gnu"
	default:
		return "", fmt.Errorf("gd: a custom engine cannot be built for linux/%s yet", GOARCH)
	}
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	custom, commit, host := custom.hostBuild("linux", GOARCH, commit)
	template, err := custom.artifact(src, commit, "linux", GOARCH, false, "godot")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(template); err == nil {
		return template, nil
	}
	warnEngineVersion(src)
	if host {
		fmt.Printf("gd: building engine %s for linux/%s (%s, as an export template, with the host's compiler), this will take a while\n", commit[:12], GOARCH, engineTarget(false))
		if err := custom.scons(src, nil,
			"platform=linuxbsd", "arch="+arch, "target="+engineTarget(false), "extra_suffix="+hostSuffix,
		); err != nil {
			return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
		}
		executable, err := built(src, "godot.linuxbsd."+engineTarget(false)+"."+arch+".*"+hostSuffix)
		if err != nil {
			return "", err
		}
		return template, copyFile(executable, template)
	}
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return "", err
	}
	bin := filepath.Join(gdpaths.Lib, "linux", "toolchain", triple)
	// A build with clang links libatomic, which zig has no need of (the
	// atomics are in its compiler runtime): an empty one satisfies the link.
	lib := filepath.Join(bin, "lib")
	if _, err := os.Stat(filepath.Join(lib, "libatomic.a")); err != nil {
		if err := archive(zig, filepath.Join(lib, "libatomic.a"), nil); err != nil {
			return "", err
		}
	}
	config := shim.Config{
		Zig:     zig,
		Cache:   filepath.Join(gdpaths.Lib, "linux", "cache"),
		Default: triple,
		Targets: map[string]shim.Target{triple: {Lib: lib}},
	}
	if err := shim.Install(bin, config, "clang", "clang++", "ar", "ranlib"); err != nil {
		return "", err
	}
	fmt.Printf("gd: building engine %s for linux/%s (%s, as an export template), this will take a while\n", commit[:12], GOARCH, engineTarget(false))
	if err := custom.scons(src, []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")},
		"platform=linuxbsd", "arch="+arch, "target="+engineTarget(false), "extra_suffix="+templateSuffix,
		"use_llvm=yes", "use_static_cpp=yes",
	); err != nil {
		return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
	}
	executable, err := built(src, "godot.linuxbsd."+engineTarget(false)+"."+arch+".*"+templateSuffix)
	if err != nil {
		return "", err
	}
	return template, copyFile(executable, template)
}

// windowsTemplate builds the engine as an executable for windows, along
// with the console wrapper that an export may ask for, which is left
// beside it by the name Godot looks for (godot_console.exe).
func (custom engine) windowsTemplate(GOARCH string) (string, error) {
	var arch, triple, prefix string
	switch GOARCH {
	case "amd64":
		arch, triple, prefix = "x86_64", "x86_64-windows-gnu", "x86_64-w64-mingw32-"
	case "arm64":
		arch, triple, prefix = "arm64", "aarch64-windows-gnu", "aarch64-w64-mingw32-"
	default:
		return "", fmt.Errorf("gd: a custom engine cannot be built for windows/%s yet", GOARCH)
	}
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	custom, commit, host := custom.hostBuild("windows", GOARCH, commit)
	template, err := custom.artifact(src, commit, "windows", GOARCH, false, "godot.exe")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(template); err == nil {
		return template, nil
	}
	warnEngineVersion(src)
	if host {
		fmt.Printf("gd: building engine %s for windows/%s (%s, as an export template, with the host's compiler), this will take a while\n", commit[:12], GOARCH, engineTarget(false))
		if err := custom.scons(src, nil,
			"platform=windows", "arch="+arch, "target="+engineTarget(false), "extra_suffix="+hostSuffix,
		); err != nil {
			return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
		}
	} else {
		_, bin, err := windowsToolchain(triple, prefix, GOARCH)
		if err != nil {
			return "", err
		}
		fmt.Printf("gd: building engine %s for windows/%s (%s, as an export template), this will take a while\n", commit[:12], GOARCH, engineTarget(false))
		if err := custom.scons(src, []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")},
			"platform=windows", "arch="+arch, "target="+engineTarget(false), "extra_suffix="+templateSuffix,
			"use_mingw=yes", "use_llvm=yes", "use_static_cpp=yes", "d3d12=no",
		); err != nil {
			return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
		}
	}
	infix := "godot.windows." + engineTarget(false) + "." + arch + ".*" + templateSuffix
	if host {
		infix = "godot.windows." + engineTarget(false) + "." + arch + ".*" + hostSuffix
	}
	console, err := built(src, infix+".console.exe")
	if err != nil {
		return "", err
	}
	if err := copyFile(console, filepath.Join(filepath.Dir(template), "godot_console.exe")); err != nil {
		return "", err
	}
	executable, err := built(src, infix+".exe")
	if err != nil {
		return "", err
	}
	return template, copyFile(executable, template) // last, it is what says that the build is there.
}

// gdTemplate matches the export templates that gd puts in the .godot
// directory of a project (in any build mode, for any platform), which
// are the only ones it writes into an export preset.
var gdTemplate = regexp.MustCompile(`^(res://)?\.godot/godot\.[a-z0-9_]+\.template_(release|debug)(\.[A-Za-z0-9_.]+)?$`)

// presetTemplate sets the template (custom_template/release or debug) that
// the named export preset exports with, when that is gd's to set: a preset
// with no template, or with one that gd put there before (see [gdTemplate]).
// Any other template is one the project chose for the preset, which is
// left as it is and reported (set is false), with a notice of what the
// export then lacks. An empty template takes gd's back out of the preset.
func presetTemplate(presetName, option, template, lacking string) (set bool, err error) {
	current, err := presetOption(presetName, option)
	if err != nil {
		return false, err
	}
	if current != "" && !gdTemplate.MatchString(current) {
		if lacking != "" {
			fmt.Printf("gd: the export preset %q has a template of its own (%s=%q), which is exported with as it is, %s\n", presetName, option, current, lacking)
		}
		return false, nil
	}
	return true, setPresetOption(presetName, option, template)
}

// engineNotice is what an export with a preset's own template lacks,
// when the project configures an engine.
const engineNotice = "instead of the engine that project.godot configures"

// useEngineTemplate has the named export preset export with the engine
// that the project configures, built (as necessary) by the given func,
// which returns the template along with the files to keep beside it.
// The template is copied to the given name in the .godot directory of
// the project, for the preset to refer to.
//
// A template that the preset names by itself is left alone and exported
// with as it is: the engine a project configures is then not built.
func useEngineTemplate(presetName, name string, build func(custom engine) (template string, beside []string, err error)) error {
	const option = "custom_template/release"
	custom, ok := customEngine()
	if !ok {
		// the preset may have last been exported with an engine (or in the
		// libgodot mode), the stock template is what it exports with now.
		_, err := presetTemplate(presetName, option, "", "")
		return err
	}
	// asked before anything is built, which may be for nothing.
	if set, err := presetTemplate(presetName, option, ".godot/"+name, engineNotice); err != nil || !set {
		return err
	}
	template, beside, err := build(custom)
	if err != nil {
		return err
	}
	dir := filepath.Join(project.GraphicsDirectory, ".godot")
	for _, file := range beside {
		if err := copyChanged(file, filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name))+strings.TrimPrefix(filepath.Base(file), "godot"))); err != nil {
			return err
		}
	}
	return copyChanged(template, filepath.Join(dir, name))
}

// copyChanged is [copyFile], unless dst is the same as src already.
func copyChanged(src, dst string) error {
	if from, err := os.Stat(src); err == nil {
		if to, err := os.Stat(dst); err == nil && from.Size() == to.Size() {
			a, errA := os.ReadFile(src)
			b, errB := os.ReadFile(dst)
			if errA == nil && errB == nil && bytes.Equal(a, b) {
				return nil
			}
		}
	}
	return copyFile(src, dst)
}

// macosTemplate builds the engine as the executable of a macOS app, for
// the given architectures, and returns the stock export template (a zip
// of an app) with its release executable replaced by it.
func (custom engine) macosTemplate(targets []macosSlice) (string, error) {
	var executables []string
	variant := "universal"
	if len(targets) == 1 {
		variant = targets[0].GOARCH
	}
	for _, slice := range targets {
		executable, err := custom.macosExecutable(slice)
		if err != nil {
			return "", err
		}
		executables = append(executables, executable)
	}
	// every slice is of the same checkout, whose build is what the
	// template is kept with.
	template := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(executables[0]))), variant, engineTarget(false), "macos.zip")
	if _, err := os.Stat(template); err == nil {
		return template, nil
	}
	templates, ok := gdpaths.ExportTemplates(tooling.Godot.InstalledVersion())
	if !ok {
		return "", fmt.Errorf("gd: no export templates on %s", runtime.GOOS)
	}
	if err := os.MkdirAll(filepath.Dir(template), 0755); err != nil {
		return "", err
	}
	executable := executables[0]
	if len(executables) > 1 {
		executable = filepath.Join(filepath.Dir(template), "godot")
		if lipo.Execute(os.Stdout, os.Stderr, append(append([]string{"-create"}, executables...), "-output", executable)) != 0 {
			return "", errors.New("lipo execution failed")
		}
	}
	// only the engine is replaced (as in the android template), the rest
	// of the app is Godot's own. The export looks for the executable by
	// the architecture of its preset.
	const binaries = "macos_template.app/Contents/MacOS/"
	if err := replaceInZip(filepath.Join(templates, "macos.zip"), template, map[string]string{
		binaries + "godot_macos_release.universal": executable,
	}, binaries+"godot_macos_debug.universal"); err != nil {
		return "", err
	}
	return template, nil
}

// macosExecutable builds the engine as an executable for one of the
// architectures of macOS. The engine's build compiles it, and is given
// tools that record what it would link (see [shim.Config.Manifest]):
// the link is gd's, with the linker and against the SDK that it links
// every other executable for macOS with (see [MacOS.linkLibgodot]).
func (custom engine) macosExecutable(slice macosSlice) (string, error) {
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	custom, commit, host := custom.hostBuild("darwin", slice.GOARCH, commit)
	executable, err := custom.artifact(src, commit, "darwin", slice.GOARCH, false, "godot")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(executable); err == nil {
		return executable, nil
	}
	warnEngineVersion(src)
	if host {
		// the engine's build links it too, against the SDK it finds.
		fmt.Printf("gd: building engine %s for macos/%s (%s, as an export template, with the host's compiler), this will take a while\n", commit[:12], slice.GOARCH, engineTarget(false))
		if err := custom.scons(src, nil,
			"platform=macos", "arch="+slice.arch, "target="+engineTarget(false), "extra_suffix="+hostSuffix,
		); err != nil {
			return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
		}
		linked, err := built(src, "godot.macos."+engineTarget(false)+"."+slice.arch+".*"+hostSuffix)
		if err != nil {
			return "", err
		}
		return executable, copyFile(linked, executable)
	}
	root, _, err := macosToolchain(slice.target, slice.arch+"-apple-darwin16-", true)
	if err != nil {
		return "", err
	}
	sdk := filepath.Join(gdpaths.Lib, "macos", "sdk") // set up with the toolchain.
	fmt.Printf("gd: building engine %s for macos/%s (%s, as an export template), this will take a while\n", commit[:12], slice.GOARCH, engineTarget(false))
	if err := custom.scons(src, []string{"OSXCROSS_ROOT=" + root},
		"platform=macos", "arch="+slice.arch, "target="+engineTarget(false), "extra_suffix="+templateSuffix, "osxcross_sdk=darwin16", "vulkan=no",
	); err != nil {
		return "", fmt.Errorf("gd: failed to build the custom engine: %w", err)
	}
	manifest, err := built(src, "godot.macos."+engineTarget(false)+"."+slice.arch+".*"+templateSuffix)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "", err
	}
	var asked []string
	if err := json.Unmarshal(data, &asked); err != nil {
		return "", fmt.Errorf("gd: the engine's build linked %s itself, where gd was to: %w", manifest, err)
	}
	// @available checks, see linkLibgodot.
	versions := filepath.Join(filepath.Dir(executable), "platform_version.c")
	if err := os.MkdirAll(filepath.Dir(versions), 0755); err != nil {
		return "", err
	}
	if err := os.WriteFile(versions, []byte(platformVersionStub), 0o644); err != nil {
		return "", err
	}
	versionsObj := strings.TrimSuffix(versions, ".c") + ".o"
	if err := tooling.Zig.Exec("cc", "-target", slice.target, "-O2", "-c", versions, "-o", versionsObj); err != nil {
		return "", err
	}
	tmp := executable + ".tmp"
	defer os.Remove(tmp)
	link := []string{
		"-arch", slice.arch,
		"-platform_version", "macos", slice.minimum, slice.sdk,
		"-adhoc_codesign", "-S", "-x", "--error-limit=0",
		"-syslibroot", "/dev/null",
		"-o", tmp, versionsObj,
	}
	frameworks := slices.Clone(macosFrameworks)
	asked = ld64Flags(asked)
	for i := 0; i < len(asked); i++ {
		switch arg := asked[i]; {
		case arg == "-o":
			i++
		case arg == "-framework":
			// those of the SDK's that the build asks for: the ones it
			// has none of are not needed for any symbol of theirs.
			if i++; i < len(asked) && !slices.Contains(frameworks, asked[i]) {
				if _, err := os.Stat(filepath.Join(sdk, "System", "Library", "Frameworks", asked[i]+".framework")); err == nil {
					frameworks = append(frameworks, asked[i])
				}
			}
		case arg == "-lpthread" || arg == "-lz" || arg == "-ld_classic":
			// in libSystem, built into the engine, and Apple's linker.
		case strings.HasPrefix(arg, "-") || filepath.IsAbs(arg):
			link = append(link, arg)
		case i > 0 && (asked[i-1] == "-rpath" || asked[i-1] == "-stack_size"):
			link = append(link, arg)
		default:
			link = append(link, filepath.Join(src, arg)) // an object or library of the build.
		}
	}
	link = append(link, "-F", filepath.Join(sdk, "System", "Library", "Frameworks"), "-L", filepath.Join(sdk, "usr", "lib"),
		"-lSystem", "-lobjc", "-lc++", "-lc++abi", "-lresolv")
	for _, framework := range frameworks {
		link = append(link, "-framework", framework)
	}
	if err := ld64(link...); err != nil {
		return "", fmt.Errorf("gd: failed to link the custom engine: %w", err)
	}
	return executable, os.Rename(tmp, executable)
}
