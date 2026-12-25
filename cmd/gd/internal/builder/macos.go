package builder

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	lipo "github.com/konoui/lipo/cmd"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

var (
	// macos_sdk is a manually prepared "MacOS SDK" designed to support cross-compilation of Go code to arm64/amd64 targets using "zig cc".
	// the SDK was constructed by adding each undefined symbol / missing library observed from compilation errors on Linux GOOS=darwin as
	// .tbd files placed in the expected locations.
	//
	//go:embed bundled/macos
	macos_sdk embed.FS
)

type MacOS struct{}

func (MacOS) Build(args ...string) error {
	if err := os.MkdirAll(filepath.Join(project.ReleasesDirectory, "darwin", "universal"), 0755); err != nil {
		return xray.New(err)
	}
	if !project.IncludesGo {
		return nil
	}
	if err := os.Setenv("CGO_ENABLED", "1"); err != nil {
		return xray.New(err)
	}
	if runtime.GOOS == "darwin" && (ForEditor || ForHost) {
		// what an editor on this machine loads is built for this machine.
		return buildLocalDylib("build", args)
	}
	if runtime.GOOS != "darwin" {
		zig, err := tooling.Zig.Lookup()
		if err != nil {
			return xray.New(err)
		}
		project.SetupFiles(macos_sdk, "bundled/macos", filepath.Join(project.ReleasesDirectory, "darwin", "sdk"))
		DARWIN_SDK, err := filepath.Abs(filepath.Join(project.ReleasesDirectory, "darwin", "sdk"))
		if err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "aarch64-macos", "-F", DARWIN_SDK+"/Frameworks", "-L"+DARWIN_SDK+"/lib", "-I"+DARWIN_SDK+"/include")); err != nil {
			return xray.New(err)
		}
	}
	if err := os.Setenv("GOARCH", "arm64"); err != nil {
		return xray.New(err)
	}
	if err := tooling.Go.Action("build", packageLast(args, append(fastcbFlags("macos", ""), "-buildmode=c-shared", "-o", filepath.Join(project.GraphicsDirectory, library("darwin_arm64.dylib")))...)); err != nil {
		return xray.New(err)
	}
	if runtime.GOOS != "darwin" {
		zig, err := tooling.Zig.Lookup()
		if err != nil {
			return xray.New(err)
		}
		DARWIN_SDK, err := filepath.Abs(filepath.Join(project.ReleasesDirectory, "darwin", "sdk"))
		if err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "x86_64-macos", "-F", DARWIN_SDK+"/Frameworks", "-L"+DARWIN_SDK+"/lib", "-I"+DARWIN_SDK+"/include")); err != nil {
			return xray.New(err)
		}
	}
	if err := os.Setenv("GOARCH", "amd64"); err != nil {
		return xray.New(err)
	}
	if err := tooling.Go.Action("build", packageLast(args, append(fastcbFlags("macos", ""), "-buildmode=c-shared", "-o", filepath.Join(project.GraphicsDirectory, library("darwin_amd64.dylib")))...)); err != nil {
		return xray.New(err)
	}
	err := lipo.Execute(os.Stdout, os.Stderr,
		[]string{
			"-create",
			filepath.Join(project.GraphicsDirectory, library("darwin_amd64.dylib")),
			filepath.Join(project.GraphicsDirectory, library("darwin_arm64.dylib")),
			"-output",
			filepath.Join(project.GraphicsDirectory, library("darwin_universal.dylib")),
		},
	)
	if err != 0 {
		return errors.New("lipo execution failed")
	}
	return nil
}

func (macos MacOS) BuildMain(args ...string) error {
	if BuildMode() == "libgodot" {
		return macos.buildMainLibgodot(args...)
	}
	if err := macos.Build(args...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// with the engine that the project configures, if any, for every
	// architecture: the preset says which of them an export is of.
	if err := useEngineTemplate("macOS", "godot.macos.template_release.zip", func(custom engine) (string, []string, error) {
		template, err := custom.macosTemplate(macosSlices)
		return template, nil, err
	}); err != nil {
		return xray.New(err)
	}
	if err := tooling.Godot.Exec("--headless", "--export-release", "macOS"); err != nil {
		return xray.New(err)
	}
	return nil
}

func (macos MacOS) Run(args ...string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("gd run: cannot run darwin/universal executable on %v/%v", runtime.GOOS, runtime.GOARCH)
	}
	ForEditor = true
	build, engine := SplitRunArgs(args)
	if err := buildLocalDylib("build", build); err != nil {
		return err
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return tooling.Godot.Exec(engine...)
}

func (MacOS) Test(args ...string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("gd test: cannot run darwin/universal tests on %v/%v", runtime.GOOS, runtime.GOARCH)
	}
	ForEditor = true
	if err := buildLocalDylib("test", args); err != nil {
		return err
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	args = append(args, "--headless")
	return tooling.Godot.Exec(args...)
}

// buildLocalDylib builds (or, as a test, compiles) the library that the
// engine on this machine loads, of this machine's architecture alone, under
// the name of the universal library that go.gdextension has for macOS.
func buildLocalDylib(action string, args []string) error {
	flags := fastcbFlags("macos", "")
	if action == "test" {
		flags = append(flags, "-c")
	}
	thin := filepath.Join(project.GraphicsDirectory, library("darwin_"+runtime.GOARCH+".dylib"))
	buildArgs := append(flags, "-buildmode=c-shared", "-o", thin)
	if action == "build" {
		buildArgs = packageLast(args, buildArgs...)
		args = nil
	}
	if err := tooling.Go.Action(action, args, buildArgs...); err != nil {
		return xray.New(err)
	}
	// the library is replaced, and not written over: a project that is
	// running has it mapped.
	universal := filepath.Join(project.GraphicsDirectory, library("darwin_universal.dylib"))
	status := lipo.Execute(os.Stdout, os.Stderr, []string{"-create", thin, "-output", universal + ".new"})
	os.Remove(thin)
	if status != 0 {
		return errors.New("lipo execution failed")
	}
	return xray.New(os.Rename(universal+".new", universal))
}
