// The 'gd' command is designed as a drop-in replacement of the 'go' command when working
// with Godot-based projects. It will automatically download and install the supported
// version of Godot and ensure all go commands behave as expected (go build, go run, etc).
//
// The 'gd' command assumes that the Go module lives at the root of the project, an empty
// godot project will be created under a 'graphics' directory, this is where the user can
// keep the graphical representation of their project and manage their assets. Running the
// command without any command line arguments will launch the Godot editor for managing
// the assets in this directory.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"graphics.gd/cmd/gd/internal/builder"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/shim"
	"graphics.gd/cmd/gd/internal/tooling"

	"graphics.gd/cmd/gd/internal/libdocs"

	"runtime.link/api/xray"
)

func main() {
	// clang builds for Apple platforms against whatever SDKROOT names, on
	// any other host that can only be some other platform's SDK (Swift's
	// Windows toolchain sets it machine-wide), never the one gd bundles.
	if runtime.GOOS != "darwin" {
		os.Unsetenv("SDKROOT")
	}
	shim.Run() // gd doubles as the compilers of the SDKs an engine build expects.
	trimTarget()
	runProjectTool() // the version of gd that the project asks for, if this is not it.
	if err := gd(os.Args[1:]...); err != nil {
		var failed tooling.Failed
		if errors.As(err, &failed) {
			os.Exit(failed.Status.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		var none project.NoProject
		if errors.As(err, &none) {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "\nis this error unexpected? open an issue! https://github.com/quaadgras/graphics.gd/issues/new/choose")
		os.Exit(1)
	}
}

// endedByProject reports whether err, of an editor that was open for that long,
// is that the project's own code ended it: with a panic, or log.Fatal.
func endedByProject(err error, after time.Duration) bool {
	// In an editor that the project is linked into (on musl), a panic aborts
	// the process, which a crash of the engine does too: it is the project's
	// only while that is starting.
	var status *exec.ExitError
	if errors.As(err, &status) && strings.HasPrefix(status.Error(), "signal: aborted") {
		return after < 30*time.Second
	}
	var failed tooling.Failed
	if !errors.As(err, &failed) || after > 2*time.Minute {
		return false
	}
	code := failed.Status.ExitCode()
	return code == 1 || code == 2
}

// rootCause returns what err wraps, without the trace of where that was.
func rootCause(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// trimTarget takes the space off the end of what gd is to build for, which cmd
// puts there: "set GOOS=web && gd run" sets it to "web ".
func trimTarget() {
	for _, env := range []string{"GOOS", "GOARCH"} {
		if value := os.Getenv(env); value != strings.TrimSpace(value) {
			os.Setenv(env, strings.TrimSpace(value))
		}
	}
}

// setupDeterministicCGO disables floating-point contraction for every
// C compiler gd drives. A fused multiply-add rounds once where separate
// mul+add round twice, so two machines whose compilers fuse differently
// (a -march=native distro, a stock mingw on Windows, arm64 where fmadd
// is baseline) compute different floats from identical source — which
// silently breaks games that rely on cross-machine deterministic
// simulation. gcc, clang, zig cc, mingw and emscripten all accept the
// flag. Users keep the last word: flags they set in CGO_CFLAGS are
// preserved, including their own -ffp-contract choice. Restates Go's
// built-in "-g -O2" default because setting CGO_CFLAGS replaces it.
func setupDeterministicCGO() error {
	for _, env := range []string{"CGO_CFLAGS", "CGO_CXXFLAGS"} {
		flags := os.Getenv(env)
		switch {
		case flags == "":
			flags = "-g -O2 -ffp-contract=off"
		case strings.Contains(flags, "-ffp-contract"):
			continue
		default:
			flags += " -ffp-contract=off"
		}
		if err := os.Setenv(env, flags); err != nil {
			return err
		}
	}
	return nil
}

type Builder interface {
	Run(...string) error       // go run
	Build(...string) error     // go build -buildmode=c-shared
	BuildMain(...string) error // go build
	Test(...string) error      // go test
}

// builderFor returns what builds for the given GOOS: a release (gd build and gd
// install), or what is run on this system.
func builderFor(goos string, release bool) Builder {
	switch goos {
	case "linux":
		if release {
			return builder.Musl{} // one executable, for any distribution.
		}
		return builder.Linux{}
	case "glibc":
		// Linux, with the engine's own executable, which is for glibc, and the
		// Go code in a library beside it: it can load other GDExtensions.
		return builder.Linux{}
	case "musl":
		// (gd's own name for what a musl host runs, see [resolveLinux] for the
		// GOOS: the project with the engine linked in.)
		return builder.Musl{}
	case "windows", "win":
		os.Setenv("GOOS", "windows")
		return builder.Windows{}
	case "darwin", "macos":
		os.Setenv("GOOS", "darwin")
		return builder.MacOS{}
	case "ios", "iphone":
		os.Setenv("GOOS", "ios")
		if os.Getenv("GOARCH") == "" {
			os.Setenv("GOARCH", "arm64")
		}
		return builder.IOS{}
	case "android":
		os.Setenv("GOOS", "android")
		if os.Getenv("GOARCH") == "" {
			os.Setenv("GOARCH", "arm64")
		}
		return builder.Android{}
	case "metaquest", "quest", "meta":
		// Pseudo-GOOS: builds an android/arm64 APK, then post-
		// processes it to inject the Khronos OpenXR Android loader
		// and the GodotVR Meta vendor plugin (both Apache-2.0,
		// fetched from Maven Central at build time). No gradle, no
		// Android SDK required beyond what graphics.gd already
		// manages.
		os.Setenv("GOOS", "android")
		os.Setenv("GOARCH", "arm64")
		return builder.MetaQuest{}
	case "browser", "js", "web", "wasm":
		os.Setenv("GOOS", "js")
		return builder.Browser{}
	case "godot":
		// compiler.gd's target: the engine is the program's system.
		return builder.Godot{}
	case "xbox":
		// a title for the Xbox Series consoles, of compiler.gd's GOOS=godot.
		os.Setenv("GOARCH", "amd64")
		return builder.Xbox{}
	case "ps5":
		// a homebrew program for the PS5, of compiler.gd's GOOS=godot.
		os.Setenv("GOARCH", "amd64")
		return builder.PS5{}
	case "switch":
		// a homebrew program for the Switch, of compiler.gd's GOOS=godot.
		os.Setenv("GOARCH", "arm64")
		return builder.Switch{}
	default:
		fmt.Fprint(os.Stderr, "gd: unsupported GOOS '"+goos+"', gd builds for: windows, linux, glibc, macos, android, ios, web, metaquest, godot, xbox, ps5, switch\n")
		os.Exit(1)
		return nil
	}
}

// opensEditor reports whether gd, run with the arguments, opens an editor to
// work in: it does with none, and with flags for the editor, except for those
// that have it do one thing and exit, which nothing is reloaded in.
func opensEditor(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if !strings.HasPrefix(args[0], "-") {
		return false
	}
	return !slices.ContainsFunc(args, func(arg string) bool {
		for _, once := range []string{"--export", "--import", "--install", "--build", "--script", "--check-only", "--doctool", "--gdextension", "--dump", "--convert", "--validate", "--quit", "--version", "--help", "--test"} {
			if strings.HasPrefix(arg, once) {
				return true
			}
		}
		return arg == "-s" || arg == "-h"
	})
}

func testArgs(args ...string) []string {
	converted := []string{}
	var benchmark bool
	for _, arg := range args {
		switch arg {
		case "-bench":
			benchmark = true
			fallthrough
		case "-benchmem", "-benchtime", "blockprofile",
			"-blockprofilerate", "-count", "-coverprofile", "-cpu",
			"-cpuprofile", "-failfast", "-fullpath", "-fuzz", "-fuzzcachedir",
			"-fuzzminimizetime", "-fuzztime", "-fuzzworker", "-gocoverdir",
			"-list", "-memprofile", "-memprofilerate", "-mutexprofile",
			"-mutexprofilefraction", "-outputdir", "-paniconexit0",
			"-parallel", "-run", "-short", "-shuffle", "-skip", "-testlogfile",
			"-timeout", "-trace", "-v":
			converted = append(converted, "-test."+strings.TrimPrefix(arg, "-"))
		default:
			converted = append(converted, arg)
		}
	}
	if !benchmark {
		converted = append([]string{"-gcflags=graphics.gd/classdb/...=-N -l"}, converted...)
	}
	return converted
}

// resolveLinux returns the GOOS that the given one stands for on a host, with the
// gd command: "musl", which had a release of its own once, is "linux". That is a
// target for a release; what runs on this system does so as it does with no GOOS.
func resolveLinux(host, goos, command string) string {
	if goos == "musl" {
		goos = "linux"
	}
	release := command == "build" || command == "install"
	if goos == "linux" && ((host == "linux" && !release) || (host == "android" && command == "test")) {
		return ""
	}
	return goos
}

func gd(args ...string) error {
	if goos := os.Getenv("GOOS"); goos != "" {
		var command string
		if len(args) > 0 {
			command = args[0]
		}
		if goos = resolveLinux(runtime.GOOS, goos, command); goos == "" {
			os.Unsetenv("GOOS")
		} else {
			os.Setenv("GOOS", goos)
		}
	}
	// An ordinary Go module (one that does not use graphics.gd) is built,
	// run and tested as go would, with gd's compiler.
	kind := project.Nothing
	var projectDir string
	if len(args) == 0 || args[0] == "build" || args[0] == "run" || args[0] == "test" || args[0] == "install" || strings.HasPrefix(args[0], "-") {
		if wd, err := os.Getwd(); err == nil {
			kind, projectDir = project.Detect(wd, args)
		}
	}
	if kind == project.Go {
		return plainGo(args...)
	}
	// before project.Setup, which on musl hosts runs the tests as it sets up.
	if kind == project.Godot && len(args) > 0 && args[0] == "test" {
		return errors.New("cannot run 'gd test' on a project that does not include Go code")
	}
	// Names of Linux, which is what go knows them as. That it was glibc decides
	// what is built, see builderFor.
	var glibc bool
	switch os.Getenv("GOOS") {
	case "glibc":
		glibc = true
		fallthrough
	case "ubuntu", "arch", "debian", "nix":
		os.Setenv("GOOS", "linux")
	}
	if err := setupDeterministicCGO(); err != nil {
		return xray.New(err)
	}
	// Pass through go commands that don't need project setup.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "version":
			version := "(devel)"
			if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
				version = info.Main.Version
			}
			fmt.Println("gd version", version)
			return tooling.Go.Exec(args...)
		case "doc":
			return doc(args[1:]...)
		case "go":
			// a go command, run as gd runs go for the project: with what
			// registers the project's scripts, which is generated and not
			// stored in the project (a script may be new), and with gd's
			// compiler. The editor's extension builds the project again
			// with it as the source changes (see startup's reloadsGo).
			if wd, err := os.Getwd(); err == nil {
				builder.EnableDedup()
				project.RefreshScripts(wd)
			}
			return tooling.Go.Exec(args[1:]...)
		case "overlay":
			// what registers the scripts of the project is generated again:
			// the editor asks for it before it builds what was saved (see
			// startup's reloadsBuildGuest), as a script may be new.
			wd, err := os.Getwd()
			if err != nil {
				return xray.New(err)
			}
			return project.RefreshScripts(wd)
		case "build", "run", "test":
		case "install":
			// go install of a package (gd install ./cmd/foo, pkg@version),
			// or outside of a project: there is no release to install.
			if kind == project.Nothing || hasPackageArgs(args[1:]) {
				return tooling.Go.Exec(args...)
			}
		default:
			return tooling.Go.Exec(args...)
		}
	}
	// On-device (Termux) there is no /tmp; the engine and other tooling honor
	// TMPDIR, which Termux sets in its own sessions but which may be missing
	// in stripped-down environments (ssh with a bare command, cron).
	if runtime.GOOS == "android" && os.Getenv("TMPDIR") == "" {
		tmp := "/data/data/com.termux/files/usr/tmp"
		if prefix := os.Getenv("PREFIX"); prefix != "" {
			tmp = filepath.Join(prefix, "tmp")
		}
		if err := os.MkdirAll(tmp, 0755); err == nil {
			os.Setenv("TMPDIR", tmp)
		}
	}
	var GOARCH = runtime.GOARCH
	var GOOS = runtime.GOOS
	if goos := os.Getenv("GOOS"); goos != "" {
		GOOS = goos
	}
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	// (386 is the 32-bit x86 that the engine has for Windows and Linux.)
	if GOARCH != "amd64" && GOARCH != "arm64" && GOARCH != "wasm" && !((GOOS == "godot" || GOOS == "ios") && GOARCH == "thasm") && !((GOOS == "windows" || GOOS == "linux") && GOARCH == "386") {
		return errors.New("gd requires an amd64, wasm, or arm64 GOARCH (or 386, for windows and linux)")
	}
	// Compile with a copy of the Go compiler that shares generic
	// instantiations between packages (see builder/dedup.go).
	if GOOS == "godot" {
		// which compiler.gd compiles, not the stock Go.
		if err := tooling.UseCompiler(); err != nil {
			return err
		}
	} else {
		builder.EnableDedup()
		// which a new project, that is not a Go module until it is set up,
		// has yet to have: its first build would be with the stock compiler,
		// and the next one would compile everything again.
		project.ModuleCreated = builder.EnableDedup
	}
	// Hot reloading is the default development experience: the editor
	// flow (plain `gd`, or with flags for the editor) builds the project with the
	// reloads tag, so code changes swap in live. This covers the
	// engine-as-library startup path (musl hosts run the
	// statically-linked editor binary directly) and the c-shared path
	// (the extension loaded into a godot editor process). Set
	// GD_NO_RELOAD=1 to opt out, and GD_RELOAD=1 to force it on even when
	// a dependency needs cgo. Cross-compile targets keep their
	// native builds (mergeTags ignores GD_EXTRA_TAGS off the allowed
	// list, and the env is only set for the local development flow).
	// No reload mode on-device (Termux): the reloads host rebuilds the guest
	// with the Go toolchain, which the Godot Android Editor app that loads
	// the extension does not have.
	reloadMode := kind == project.Graphics && opensEditor(args) && os.Getenv("GD_NO_RELOAD") == "" && os.Getenv("GOOS") == "" && runtime.GOOS != "android"
	if reloadMode && os.Getenv("GD_RELOAD") == "" && projectDir != "" {
		// The guest is compiled with CGO_ENABLED=0, where a dependency with
		// cgo files keeps only its non-cgo ones: go-sqlite3's is a stub that
		// fails at runtime ("Binary was compiled with 'CGO_ENABLED=0'...").
		// Such a project builds the extension natively instead, which has
		// cgo. Detection is best-effort: a go list it cannot run keeps hot
		// reloading.
		if cgo, err := builder.CgoPackages(projectDir); err == nil && len(cgo) > 0 {
			reloadMode = false
			fmt.Fprintf(os.Stderr, "gd: %s needs cgo, which the hot-reload guest is built without, so the extension is built natively instead (no hot reload)\n", cgo[0])
			fmt.Fprintln(os.Stderr, "gd: set GD_RELOAD=1 to hot reload anyway")
		}
	}
	project.Reloads = reloadMode
	project.KeepLibraries = len(args) > 0 && !strings.HasPrefix(args[0], "-")
	if len(args) == 0 && os.Getenv("RUNNING_INSIDE_GODOT") == "play" {
		// An editor is about to run the project, which it runs as a
		// library of its own (see project.editorLibraries): that is built,
		// and nothing else is done.
		dir := projectDir
		if dir == "" {
			wd, err := os.Getwd()
			if err != nil {
				return xray.New(err)
			}
			dir = wd
		}
		return insideEditor(dir, true)
	}
	if len(args) == 0 && os.Getenv("RUNNING_INSIDE_GODOT") != "" && (reloadMode || kind == project.Godot) {
		// An editor that was not started by gd has the project open, and is
		// asking for the project's Go code (the graphics.gd addon runs gd
		// so): it loads an extension that reloads the code, which has
		// nothing of the project in it, in place of being started. A
		// project that cannot be reloaded is built as it is below, for the
		// editor to load that.
		dir := projectDir
		if dir == "" {
			wd, err := os.Getwd()
			if err != nil {
				return xray.New(err)
			}
			dir = wd
		}
		return insideEditor(dir, false)
	}
	if len(args) == 0 {
		// The editor flow builds the project with the editor tag: what a
		// project has for the editor alone (graphics.gd's own is what it
		// tells the editor of a Go script as it is written: completion,
		// errors, documentation) is not in what gd builds to run or export.
		if extra := os.Getenv("GD_EXTRA_TAGS"); extra != "" {
			os.Setenv("GD_EXTRA_TAGS", extra+",editor")
		} else {
			os.Setenv("GD_EXTRA_TAGS", "editor")
		}
	}
	if reloadMode {
		if self, err := os.Executable(); err == nil {
			os.Setenv("GD_COMMAND", self) // see "overlay" above.
		}
		// The reloads host is the project built with the reloads tag; on
		// musl hosts the build happens inside project.Setup via the musl
		// builder, which merges GD_EXTRA_TAGS into its tag set.
		if extra := os.Getenv("GD_EXTRA_TAGS"); extra != "" {
			os.Setenv("GD_EXTRA_TAGS", extra+",reloads")
		} else {
			os.Setenv("GD_EXTRA_TAGS", "reloads")
		}
	}
	var build_godot = func() error { return nil }
	var muslHost bool
	if runtime.GOOS == "linux" {
		version, err := tooling.ListDynamicDependencies.CombinedOutput("--version")
		muslHost = strings.HasPrefix(version, "musl")
		if !muslHost && err != nil {
			return xray.New(err)
		}
	} else if runtime.GOOS == "android" && len(args) > 0 {
		// On-device (Termux) there is no godot binary for android hosts, but
		// the arm64 editor with the engine linked in runs on the Android kernel,
		// so it stands in as the engine tooling: `gd test` runs the suite in
		// it headless (the musl-host flow) and `gd build` uses it for the
		// headless android export while the project itself is compiled for
		// android. The plain `gd` editor flow keeps using the Godot Android
		// Editor app: the static editor cannot load the device's bionic GPU
		// drivers, so it is headless-only.
		target := os.Getenv("GOOS")
		muslHost = (args[0] == "test" && target == "") ||
			((args[0] == "build" || args[0] == "run") && (target == "" || target == "android" || target == "ios")) ||
			(args[0] == "build" && target == "linux" && !glibc) ||
			(args[0] == "install" && (target == "" || target == "android"))
	}
	if muslHost {
		if len(args) > 0 && args[0] == "test" {
			build_godot = func() error {
				// The host editor must be built for the host arch even when
				// the test target is a cross arch (e.g. android/arm64);
				// otherwise Musl.Test refuses to "run linux/arm64 on amd64".
				targetARCH := os.Getenv("GOARCH")
				os.Setenv("GOARCH", runtime.GOARCH)
				defer os.Setenv("GOARCH", targetARCH)
				musl_args := args
				current, err := os.Getwd()
				if err != nil {
					return xray.New(err)
				}
				os.Chdir(project.Directory)
				defer os.Chdir(current)
				var faster_compile = []string{"-gcflags=graphics.gd/classdb/...=-N -l"}
				if slices.Contains(musl_args, "-bench") {
					faster_compile = nil
				}
				if GOOS != "musl" && GOOS != "" {
					musl_args = []string{"test", "-test.skip", "."}
				}
				return builder.Musl{}.Test(append(faster_compile, testArgs(musl_args[1:]...)...)...)
			}
		} else {
			hostBuildArgs := []string{"-gcflags=graphics.gd/classdb/...=-N -l"}
			// `gd run` on a musl host runs the project in the editor built
			// here, so this is the build its go flags are for (by the time
			// Musl.Run gets them there is nothing left to build). A run that
			// targets something else only uses the editor as tooling.
			if target := os.Getenv("GOOS"); len(args) > 0 && runtime.GOOS == "linux" && (target == "" || target == "linux") {
				if args[0] == "run" {
					build, _ := builder.SplitRunArgs(args[1:])
					hostBuildArgs = append(hostBuildArgs, build...)
				} else if args[0] == "build" {
					// The editor built here is a c-archive, which needs a
					// main package: the one named, not the module root's.
					if pkg := builder.MainPackage(args[1:]); pkg != "" {
						hostBuildArgs = append(hostBuildArgs, pkg)
					}
				}
			}
			build_godot = func() error {
				GOARCH := os.Getenv("GOARCH")
				os.Setenv("GOARCH", runtime.GOARCH)
				defer os.Setenv("GOARCH", GOARCH)
				current, err := os.Getwd()
				if err != nil {
					return xray.New(err)
				}
				os.Chdir(project.Directory)
				defer os.Chdir(current)
				if os.Getenv("GOOS") == "godot" {
					// the engine that the project is in is its own tooling:
					// one compiler (compiler.gd) builds everything.
					return builder.Godot{}.Build()
				}
				return builder.Musl{}.Build(hostBuildArgs...)
			}
		}
		if os.Getenv("GOOS") == "" {
			GOOS = "musl"
			if len(args) > 0 && (args[0] == "build" || args[0] == "install") {
				GOOS = "linux" // a release is the same one on any host.
			}
			if runtime.GOOS == "android" && len(args) > 0 && (args[0] == "build" || args[0] == "run" || args[0] == "install") {
				// The default on-device build/run target is android; musl is
				// only the tooling that performs the headless export.
				GOOS = "android"
			}
		}
	}
	if glibc {
		GOOS = "glibc"
	}
	var platform = builderFor(GOOS, len(args) > 0 && (args[0] == "build" || args[0] == "install"))
	if goos := os.Getenv("GOOS"); goos != "" && !glibc {
		GOOS = goos
	}
	if arch := os.Getenv("GOARCH"); arch != "" {
		GOARCH = arch
	}
	if GOOS != "js" && GOOS != "godot" {
		if err := os.Setenv("CGO_ENABLED", "1"); err != nil {
			return xray.New(err)
		}
	}
	if zig, _ := exec.LookPath("zig"); zig != "" && os.Getenv("CC") == "" && GOOS != "windows" {
		// On darwin and android the native clang is the working
		// compiler: zig can't find bionic's libc on-device (Termux)
		// and fails with LibCRuntimeNotFound.
		cc := "zig cc"
		if runtime.GOOS == "darwin" || runtime.GOOS == "android" {
			cc = "clang"
		}
		if err := os.Setenv("CC", cc); err != nil {
			return xray.New(err)
		}
	} else if (GOOS == runtime.GOOS || (glibc && runtime.GOOS == "linux")) && GOARCH == runtime.GOARCH && kind == project.Graphics {
		// (what is built for any other target has compilers of its own.)
		if err := tooling.SetupCompiler(); err != nil {
			return xray.New(err)
		}
	} else if GOOS == "windows" && os.Getenv("CC") == "" {
		zig, err := tooling.Zig.Lookup()
		if err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CC", tooling.Words(zig, "cc")); err != nil {
			return xray.New(err)
		}
	}
	if len(args) > 0 && (args[0] == "build" || args[0] == "run") {
		// Absolute, so the package still names itself after the chdir to
		// the project root that the build and the run both make.
		args = append([]string{args[0]}, builder.AbsolutizePackage(args[1:])...)
		project.MainDirectory = builder.MainPackage(args[1:])
	}
	where, err := os.Getwd()
	if err != nil {
		return xray.New(err)
	}
	// set when the editor has nothing of the project in it (see hostPackage).
	var hosted bool
	if err := project.Setup(build_godot); err != nil {
		// The editor of a musl host is built, and imports the assets, as the
		// project is set up. In reload mode it opens all the same when the
		// project does not compile, or panics as it starts, as it does
		// elsewhere (see below).
		if !reloadMode || !muslHost || project.GraphicsDirectory == "" {
			return err
		}
		fmt.Fprintf(os.Stderr, "gd: the project does not compile or start yet (see above, %v): the editor opens without its classes, and loads them once the code is fixed and saved\n", rootCause(err))
		if err := os.Chdir(where); err != nil {
			return xray.New(err)
		}
		hosted = true
		if err := project.Setup(func() error {
			if err := os.Chdir(project.Directory); err != nil {
				return xray.New(err)
			}
			defer os.Chdir(where)
			builder.BuildAgain()
			return builder.Musl{}.Build(hostPackage)
		}); err != nil {
			return err
		}
	}
	var editorArgs []string
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		editorArgs = args
		args = nil
	}
	switch len(args) {
	case 0:
		if err := os.Chdir(project.Directory); err != nil {
			return xray.New(err)
		}
		// what the editor loads, not what is exported: the project, or the
		// library that reloads it.
		builder.ForEditor, builder.ForHost = !reloadMode, reloadMode
		if err := platform.Build("-gcflags=graphics.gd/classdb/...=-N -l"); err != nil {
			if !reloadMode {
				return xray.New(err)
			}
			// The editor opens all the same, with an extension that has
			// nothing of the project in it and so always builds: it has the
			// project's code as soon as that compiles, and shows what the
			// compiler says until then.
			fmt.Fprintln(os.Stderr, "gd: the project does not compile yet (see above): the editor opens without its classes, and loads them once the code is fixed and saved")
			if err := platform.Build(hostPackage); err != nil {
				fmt.Fprintln(os.Stderr, "gd: launching with the previous build, if any:", err)
			}
		} else if project.IncludesGo && !hosted {
			// The editor alone reads it (see classdb's registration). It is
			// of the types of what was just built, with the flags that it was
			// built with: with any other, go compiles every package again.
			if err := libdocs.Process(project.Directory, project.GraphicsDirectory, tooling.Built); err != nil {
				fmt.Fprintln(os.Stderr, "gd: the editor has no documentation of the project's classes:", err)
			}
		}
		if err := os.Chdir(project.GraphicsDirectory); err != nil {
			return xray.New(err)
		}
		if os.Getenv("RUNNING_INSIDE_GODOT") != "" {
			return nil
		}
		if runtime.GOOS == "android" {
			return openAndroidEditorApp(editorArgs)
		}
		if project.MakeWayForEditor(".") {
			fmt.Fprintln(os.Stderr, "gd: this project is already open in another editor")
		}
		opened := time.Now()
		err := tooling.Godot.Exec(append([]string{"-e"}, editorArgs...)...)
		if !reloadMode || hosted || !endedByProject(err, time.Since(opened)) {
			return err
		}
		// What the editor loads has the project in it, and runs its main
		// until that has the engine started: a program that panics before
		// then takes the editor with it, which is where it would be fixed.
		// The extension with nothing of the project in it runs that apart
		// from the editor, as each reload does.
		fmt.Fprintln(os.Stderr, "gd: the project ended as it started (see above), and the editor with it: the editor opens again without the project's classes, and loads them once the code is fixed and saved")
		if err := os.Chdir(project.Directory); err != nil {
			return xray.New(err)
		}
		builder.BuildAgain()
		if err := platform.Build(hostPackage); err != nil {
			return xray.New(err)
		}
		if err := os.Chdir(project.GraphicsDirectory); err != nil {
			return xray.New(err)
		}
		return tooling.Godot.Exec(append([]string{"-e"}, editorArgs...)...)
	default:
		// On-device (Termux) these all need godot to run headless (--import,
		// --export-*), and the Godot Android Editor app strips command-line
		// arguments from external intents by design — so that
		// editor stands in as the engine tooling: `gd test` runs the suite in
		// it (GOOS "musl") while `gd build` and `gd run` use it to export the
		// android project (run then installs the APK through the system
		// package installer and launches it) or the ios one (run serves the
		// IPA to SideStore over the local network). Anything else cannot run
		// on-device.
		if runtime.GOOS == "android" && GOOS != "musl" && !(GOOS == "linux" && args[0] == "build") &&
			!((GOOS == "android" || GOOS == "ios") && (args[0] == "build" || args[0] == "run")) &&
			!(GOOS == "android" && args[0] == "install") {
			return fmt.Errorf("gd %[1]s is not supported for GOOS=%[2]s on android (Termux).\nOn-device, gd build and gd run support the android and ios targets (GOOS=ios gd %[1]s), gd install installs the android app, and `gd test` runs the suite in an editor built for it.\nRun 'gd' to open the project in the editor app, or use a desktop for other targets", args[0], GOOS)
		}
		switch args[0] {
		case "build":
			path, unknown := builder.ReleasePath(GOOS, GOARCH)
			if err := release(platform, GOOS, GOARCH, args[1:]...); err != nil {
				return err
			}
			if unknown == nil {
				fmt.Fprint(os.Stderr, built(path))
			}
			return nil
		case "install":
			if err := builder.CanInstall(GOOS, GOARCH); err != nil {
				return err
			}
			if GOOS == "android" { // on-device (Termux).
				if err := prepareRelease(GOOS, GOARCH); err != nil {
					return err
				}
				return builder.Android{}.InstallOnDevice(append([]string{"-ldflags=-s -w"}, args[1:]...)...)
			}
			path, err := builder.ReleasePath(GOOS, GOARCH)
			if err != nil {
				return err
			}
			if err := release(platform, GOOS, GOARCH, args[1:]...); err != nil {
				return err
			}
			return builder.Install(GOOS, path)
		case "run":
			if err := os.Chdir(project.Directory); err != nil {
				return xray.New(err)
			}
			// android/ios run as an exported app, which needs the export
			// template installed (like `gd build` does).
			if GOOS == "android" || GOOS == "ios" {
				if err := AssertExportTemplates(tooling.Godot.InstalledVersion(), GOOS); err != nil {
					return xray.New(err)
				}
				if err := project.RequireETC2ASTC(); err != nil {
					return xray.New(err)
				}
			}
			return platform.Run(append([]string{"-gcflags=graphics.gd/classdb/...=-N -l"}, args[1:]...)...)
		case "test":
			if !project.IncludesGo {
				return errors.New("cannot run 'gd test' on a project that does not include Go code")
			}
			// android/ios run the suite as an exported app on a device,
			// emulator or simulator, so they need the export template installed
			// (like `gd build` does).
			if GOOS == "android" || GOOS == "ios" {
				if err := AssertExportTemplates(tooling.Godot.InstalledVersion(), GOOS); err != nil {
					return xray.New(err)
				}
			}
			return platform.Test(testArgs(args[1:]...)...)
		}
	}
	return nil
}

// release exports a release build of the project for GOOS/GOARCH into the
// releases directory.
func release(platform Builder, GOOS, GOARCH string, args ...string) error {
	if err := prepareRelease(GOOS, GOARCH); err != nil {
		return err
	}
	if (runtime.GOOS == "windows" || runtime.GOOS == "darwin") && project.IncludesGo {
		// the library for this machine's editor is built by gd run and gd,
		// and the export has no use of it, but the engine looks for it.
		if built, _ := filepath.Glob(filepath.Join(project.GraphicsDirectory, "*.editor.*")); len(built) == 0 {
			fmt.Fprintln(os.Stderr, "gd: errors here about the GDExtension dynamic library of go.gdextension do not matter, the export does not load it")
		}
	}
	return platform.BuildMain(append([]string{"-ldflags=-s -w"}, args...)...)
}

// built says where the release at path is, and that it is more than one file, if
// it is there.
func built(path string) string {
	entries, err := os.ReadDir(filepath.Dir(path))
	if _, missing := os.Stat(path); err != nil || missing != nil {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if len(entries) > 1 {
		return fmt.Sprintf("gd: built %s, which needs the files beside it\n", path)
	}
	return fmt.Sprintf("gd: built %s\n", path)
}

// prepareRelease checks for what a release build for GOOS/GOARCH needs.
func prepareRelease(GOOS, GOARCH string) error {
	if err := os.Chdir(project.Directory); err != nil {
		return xray.New(err)
	}
	// we need to make sure export templates are installed before building.
	if err := AssertExportTemplates(tooling.Godot.InstalledVersion(), GOOS); err != nil {
		return xray.New(err)
	}
	if GOOS == "android" || GOOS == "ios" {
		if err := project.RequireETC2ASTC(); err != nil {
			return xray.New(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(project.ReleasesDirectory, GOOS, GOARCH), 0755); err != nil {
		return xray.New(err)
	}
	project.BeforeExport()
	return nil
}

// hasPackageArgs reports whether go install arguments name packages to
// install, rather than being only build flags.
func hasPackageArgs(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			return true
		}
		if strings.Contains(arg, "=") {
			continue
		}
		switch strings.TrimLeft(arg, "-") {
		case "C", "p", "o", "tags", "ldflags", "gcflags", "asmflags", "gccgoflags",
			"mod", "modfile", "overlay", "pkgdir", "buildmode", "compiler",
			"installsuffix", "toolexec", "pgo", "covermode", "coverpkg":
			i++ // its value.
		}
	}
	return false
}

// plainGo runs the go command for an ordinary Go module, one that does not
// use graphics.gd, with the compiler that shares generic instantiations
// between packages (see builder/dedup.go). The target names that gd knows
// beyond go's own (GOOS=macos, win, web...) work here too.
func plainGo(args ...string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(os.Stderr, "gd: this is a Go module that does not use graphics.gd, so there is no Godot project to open.\ngd build, gd run and gd test build it the way go would.")
		os.Exit(2)
	}
	switch os.Getenv("GOOS") {
	case "macos":
		os.Setenv("GOOS", "darwin")
	case "win":
		os.Setenv("GOOS", "windows")
	case "ubuntu", "arch", "debian", "nix":
		os.Setenv("GOOS", "linux")
	case "iphone", "ios":
		os.Setenv("GOOS", "ios")
		if os.Getenv("GOARCH") == "" {
			os.Setenv("GOARCH", "arm64")
		}
	case "browser", "web", "wasm":
		os.Setenv("GOOS", "js")
		os.Setenv("GOARCH", "wasm")
	case "glibc":
		return errors.New("gd: GOOS=glibc is for graphics.gd projects; a Go module that does not use graphics.gd builds for GOOS=linux (with CGO_ENABLED=0 for a static executable)")
	}
	builder.EnableDedup()
	return tooling.Go.Exec(args...)
}

// openAndroidEditorApp opens the staged project in the Godot Android Editor
// app (the Termux flow, where there is no godot binary to exec). Arbitrary
// engine arguments cannot be passed: the editor strips the command-line extra
// from intents sent by other apps, but its exported ProjectManager activity
// accepts an ACTION_VIEW intent on a project.godot file and opens that project
// in the editor.
func openAndroidEditorApp(editorArgs []string) error {
	if len(editorArgs) > 0 {
		fmt.Fprintln(os.Stderr, "gd: ignoring", strings.Join(editorArgs, " "), "— the Godot editor app does not accept command-line arguments from other apps")
	}
	am, err := exec.LookPath("am")
	if err != nil {
		am = "/system/bin/am"
	}
	component := os.Getenv("GD_ANDROID_EDITOR")
	if component == "" {
		component = "org.godotengine.editor.v4/org.godotengine.editor.ProjectManager"
	}
	uri := "file://" + filepath.Join(project.GraphicsDirectory, "project.godot")
	out, err := exec.Command(am, "start", "-a", "android.intent.action.VIEW", "-n", component, "-d", uri).CombinedOutput()
	os.Stdout.Write(out)
	// `am start` reports failures like a missing activity on stdout with a
	// zero exit status, so scan the output as well.
	if err != nil || strings.Contains(string(out), "Error") {
		fmt.Fprintln(os.Stderr, "gd: could not open the Godot editor app.")
		fmt.Fprintln(os.Stderr, "	1. install the Godot Editor 4.x app: https://godotengine.org/download/android/")
		fmt.Fprintln(os.Stderr, "	2. grant it 'All files access' so it can open "+project.GraphicsDirectory)
		fmt.Fprintln(os.Stderr, "	(installed under a different package name? set GD_ANDROID_EDITOR=<package>/<activity>)")
		if err == nil {
			err = errors.New(strings.TrimSpace(string(out)))
		}
		return err
	}
	fmt.Println("gd: project synced with", project.GraphicsDirectory)
	return nil
}
