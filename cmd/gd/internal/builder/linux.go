package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// Linux builds the Go code as a library that the engine's own executable loads, as
// a GDExtension like any other. It is what a project is run, tested and edited with,
// on a glibc host, and what a release for GOOS=glibc is: that has the files of an
// ordinary Godot export, and loads the project's other GDExtensions.
type Linux struct {
	release bool // the engine's executable is Godot's export template, for glibc.
}

func (linux Linux) Build(args ...string) error {
	if !project.IncludesGo {
		return nil
	}
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	var glibc, fix32 bool
	if runtime.GOOS != "linux" || runtime.GOARCH != GOARCH || (linux.release && muslHost()) {
		zig, err := tooling.Zig.Lookup()
		if err != nil {
			return xray.New(err)
		}
		switch GOARCH {
		case "amd64":
			if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "x86_64-linux-gnu")); err != nil {
				return xray.New(err)
			}
		case "arm64":
			if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "aarch64-linux-gnu")); err != nil {
				return xray.New(err)
			}
		case "386":
			if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "x86-linux-gnu")); err != nil {
				return xray.New(err)
			}
			// zig's linker leaves the places where the Go program finds its
			// thread-local storage wrong, see fixThreadLocals32.
			fix32 = true
		default:
			return fmt.Errorf("gd build: cannot cross-compile linux %v on %v", GOARCH, runtime.GOOS)
		}
		glibc = true // cross-compiles always target *-linux-gnu above
	} else {
		// Native build: the target libc is the host libc. ldd reports "musl ..." on
		// musl systems and "ldd (GNU libc) ..." on glibc ones.
		glibc = !muslHost()
	}
	if glibc {
		if err := setGlibcLinkFlags(); err != nil {
			return err
		}
	}
	output := filepath.Join(project.GraphicsDirectory, library("linux_"+GOARCH+".so"))
	if err := tooling.Go.Action("build", packageLast(args, append(fastcbFlags("linux", ""), "-buildmode=c-shared", "-o", output)...)); err != nil {
		return err
	}
	if fix32 {
		if err := fixThreadLocals32(output); err != nil {
			return xray.New(err)
		}
	}
	return nil
}

// setGlibcLinkFlags adds what a c-shared library for glibc is linked with.
func setGlibcLinkFlags() error {
	// The c-shared library references the libgcc unwinder (_Unwind_GetIP and the rest of
	// the _Unwind_* family, pulled in by cgo / Go's C objects), but the default external
	// link can record no DT_NEEDED for libgcc_s.so.1 — it then relies on those symbols
	// already being in the global scope when the host engine dlopen()s the extension. That
	// holds where libgcc_s.so.1 is loaded eagerly, but on glibc >= 2.34 (Fedora/Nobara,
	// etc.) it is only loaded lazily on demand, so the extension fails to relocate with
	// "undefined symbol: _Unwind_GetIP". Force a recorded dependency so the loader pulls
	// libgcc_s.so.1 in for us: --no-as-needed defeats the linker's as-needed pruning (which
	// drops the library when no pending undefined reference is visible as it is processed),
	// then --as-needed restores the default for the libraries that follow. (musl builds
	// link the unwinder in statically and must not get -lgcc_s; this is gated to glibc.
	// The zig toolchain links its own unwinder in too, so there the flags are a harmless
	// no-op — but it rejects -Wl,--push-state, so we use the as-needed pair, not push/pop.)
	const forceUnwinder = "-Wl,--no-as-needed -lgcc_s -Wl,--as-needed"
	// Pin the stack non-executable regardless of the input objects. A single
	// assembly object without a .note.GNU-stack section (an empty cgo .s
	// file is enough — see issue #318 and discussion #310) makes GNU ld on
	// distros without the non-exec default (openSUSE, Arch) mark the whole
	// .so RWE, and glibc >= 2.41 then refuses to dlopen the extension:
	// "cannot enable executable stack as shared object requires". The
	// in-tree assembly carries the note now, but this keeps a stray
	// noteless object in a user's own cgo code from re-breaking every
	// build. lld (zig cross-compiles) already defaults to noexecstack, so
	// there the flag is a no-op.
	const noExecstack = "-Wl,-z,noexecstack"
	ldflags := strings.TrimSpace(os.Getenv("CGO_LDFLAGS") + " " + forceUnwinder + " " + noExecstack)
	if err := os.Setenv("CGO_LDFLAGS", ldflags); err != nil {
		return xray.New(err)
	}
	return nil
}

func (linux Linux) BuildMain(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	linux.release = true
	if err := linux.Build(args...); err != nil {
		return xray.New(err)
	}
	var export []string
	switch GOARCH {
	case "amd64":
		export = []string{"--headless", "--export-release", "Linux x86_64"}
	case "arm64":
		export = []string{"--headless", "--export-release", "Linux arm64"}
	case "386":
		export = []string{"--headless", "--export-release", "Linux x86_32"}
	default:
		return fmt.Errorf("gd export: cannot export linux %v", GOARCH)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// with the engine that the project configures, if any.
	if err := useEngineTemplate(export[2], "godot.linux.template_release."+strings.TrimPrefix(export[2], "Linux "), func(custom engine) (string, []string, error) {
		template, err := custom.linuxTemplate(GOARCH)
		return template, nil, err
	}); err != nil {
		return xray.New(err)
	}
	// The preset's own path is for GOOS=linux, which is one executable.
	exportPath := glibcReleasePath(GOARCH)
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		return xray.New(err)
	}
	os.Remove(exportPath)
	if err := tooling.Godot.Exec(append(export, exportPath)...); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", export[2], exportPath)
	}
	return nil
}

// glibcReleasePath is where a release for GOOS=glibc goes. One for GOOS=linux
// goes where its export preset says.
func glibcReleasePath(GOARCH string) string {
	return filepath.Join(project.ReleasesDirectory, "glibc", GOARCH, project.Name)
}

// muslHost reports whether this is a Linux system with musl for its libc.
func muslHost() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	// ldd reports "musl ..." on musl systems and "ldd (GNU libc) ..." on glibc ones.
	version, _ := tooling.ListDynamicDependencies.CombinedOutput("--version")
	return strings.HasPrefix(strings.TrimSpace(version), "musl")
}

func (linux Linux) Run(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd run: cannot run linux/%v executable on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	ForEditor = true
	build, engine := SplitRunArgs(args)
	if err := linux.Build(build...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return tooling.Godot.Exec(engine...)
}

func (Linux) Test(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd test: cannot run linux/%v tests on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	ForEditor = true
	if !muslHost() {
		if err := setGlibcLinkFlags(); err != nil {
			return err
		}
	}
	if err := tooling.Go.Action("test", args, append(fastcbFlags("linux", ""), "-c", "-buildmode=c-shared", "-o", filepath.Join(project.GraphicsDirectory, library("linux_"+GOARCH+".so")))...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	args = append(args, "--headless")
	return tooling.Godot.Exec(args...)
}
