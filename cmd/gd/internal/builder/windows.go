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

type Windows struct{}

func (Windows) Build(args ...string) error {
	if !project.IncludesGo {
		return nil
	}
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != GOARCH {
		if err := windowsCompilers(GOARCH); err != nil {
			return err
		}
	}
	return tooling.Go.Action("build", packageLast(args, append(fastcbFlags("windows", ""), "-ldflags=-w -s", "-buildmode=c-shared", "-o", filepath.Join(project.GraphicsDirectory, library("windows_"+GOARCH+".dll")))...))
}

func (windows Windows) BuildMain(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if BuildMode() == "libgodot" {
		return windows.buildMainLibgodot(GOARCH, args...)
	}
	if err := windows.Build(args...); err != nil {
		return xray.New(err)
	}
	var export []string
	switch GOARCH {
	case "amd64":
		export = []string{"--headless", "--export-release", "Windows x86_64"}
	case "arm64":
		export = []string{"--headless", "--export-release", "Windows arm64"}
	case "386":
		export = []string{"--headless", "--export-release", "Windows x86_32"}
	default:
		return fmt.Errorf("gd export: cannot export windows %v", GOARCH)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// presets from before gd's own said x86_64 for the arm64 one.
	if GOARCH == "arm64" {
		if err := setPresetOption("Windows arm64", "binary_format/architecture", "arm64"); err != nil {
			return xray.New(err)
		}
	}
	// with the engine that the project configures, if any: the name is
	// the one a libgodot export (see buildMainLibgodot) leaves in the
	// preset, which is taken back here when there is no engine to build.
	if err := useEngineTemplate(export[2], "godot.windows.template_release."+strings.TrimPrefix(export[2], "Windows ")+".exe", func(custom engine) (string, []string, error) {
		template, err := custom.windowsTemplate(GOARCH)
		return template, []string{filepath.Join(filepath.Dir(template), "godot_console.exe")}, err
	}); err != nil {
		return xray.New(err)
	}
	if err := tooling.Godot.Exec(export...); err != nil {
		return xray.New(err)
	}
	return nil
}

func (windows Windows) Run(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != GOARCH {
		return fmt.Errorf("gd test: cannot run windows/%v executable on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	ForEditor = true
	build, engine := SplitRunArgs(args)
	if err := windows.Build(build...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return tooling.Godot.Exec(engine...)
}

func (Windows) Test(args ...string) error {
	var GOARCH = runtime.GOARCH
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	// (the tests are built for any Windows that the host can build for, and
	// left in the project for a machine that can run them.)
	cross := runtime.GOOS != "windows" || runtime.GOARCH != GOARCH
	if cross {
		if err := windowsCompilers(GOARCH); err != nil {
			return err
		}
	}
	ForEditor = true
	if err := tooling.Go.Action("test", args, append(fastcbFlags("windows", ""), "-c", "-buildmode=c-shared", "-o", filepath.Join(project.GraphicsDirectory, library("windows_"+GOARCH+".dll")))...); err != nil {
		return xray.New(err)
	}
	if cross {
		return fmt.Errorf("gd test: cannot run windows/%v tests on %v/%v", GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	args = append(args, "--headless")
	return tooling.Godot.Exec(args...)
}

// windowsCompilers has CC and CXX be zig's for Windows on the architecture,
// for a build on a host that is not it.
func windowsCompilers(GOARCH string) error {
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return xray.New(err)
	}
	switch GOARCH {
	case "amd64":
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "x86_64-windows-gnu")); err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CXX", tooling.Words(zig, "c++", "-target", "x86_64-windows-gnu")); err != nil { // a package's C++ too
			return xray.New(err)
		}
	case "arm64":
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "aarch64-windows-gnu")); err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CXX", tooling.Words(zig, "c++", "-target", "aarch64-windows-gnu")); err != nil { // a package's C++ too
			return xray.New(err)
		}
	case "386":
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "x86-windows-gnu")); err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("CXX", tooling.Words(zig, "c++", "-target", "x86-windows-gnu")); err != nil { // a package's C++ too
			return xray.New(err)
		}
	default:
		return fmt.Errorf("gd build: cannot cross-compile windows %v on %v", GOARCH, runtime.GOOS)
	}
	return nil
}
