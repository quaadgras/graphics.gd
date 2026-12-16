package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// A console's program is compiler.gd's GOOS=godot: the Go code as an object
// with nothing of a system in it, which the console's own toolchain links
// with the engine (as a library, with a platform for the console) and the
// two hosts, the engine's of the program and the program's of a system.

// consoleProgram compiles the project's Go code for a console into dir,
// and returns the object with where the hosts' sources are: compiler.gd's
// misc/godot, and this module (for gd.h).
func consoleProgram(GOOS, GOARCH, dir string, args []string) (object, host, module string, err error) {
	// compiler.gd compiles the program, whatever compiles the rest of the
	// project (the editor's own library of it is the stock Go's), and the
	// host is its distribution's.
	if _, err := tooling.Compiler.Lookup(); err != nil {
		return "", "", "", xray.New(err)
	}
	GOROOT, err := tooling.Compiler.Output("env", "GOROOT")
	if err != nil {
		return "", "", "", xray.New(err)
	}
	host = filepath.Join(strings.TrimSpace(GOROOT), "misc", "godot")
	if _, err := os.Stat(filepath.Join(host, "gohost.cpp")); err != nil {
		return "", "", "", fmt.Errorf("gd: GOOS=%s needs compiler.gd's go command (https://compiler.gd), and %s has no host for the engine (misc/godot)", GOOS, strings.TrimSpace(GOROOT))
	}
	module, err = tooling.Go.Output("list", "-m", "-f", "{{.Dir}}", "graphics.gd")
	if err != nil {
		return "", "", "", xray.New(err)
	}
	module = strings.TrimSpace(module)
	defer restoreEnv("GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS")()
	os.Setenv("GOOS", "godot")
	os.Setenv("GOARCH", GOARCH)
	os.Setenv("CGO_ENABLED", "0")
	os.Setenv("GOFLAGS", strings.Join(slices.DeleteFunc(strings.Fields(os.Getenv("GOFLAGS")), func(flag string) bool {
		return strings.HasPrefix(flag, "-toolexec=")
	}), " "))
	args, tags := userTags(mergeTags("godot", ""), args)
	args = slices.DeleteFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-ldflags") })
	if !slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-gcflags=all=") }) {
		args = append(args, "-gcflags=all=-d=checkptr=0")
	}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	object = filepath.Join(dir, "program.o")
	if err := tooling.Compiler.Action("build", args, "-o", object); err != nil {
		return "", "", "", xray.New(err)
	}
	return object, host, module, nil
}

// consoleEntry writes the engine's host of the program, with its entry,
// into dir and returns its path.
func consoleEntry(dir string) (string, error) {
	source := filepath.Join(dir, "godot_main.c")
	return source, os.WriteFile(source, godotMain, 0o644)
}

// consolePack exports the project's pack with the given preset of a desktop,
// for a console whose engine is that desktop's (the others have a platform of
// their own, see [consoleExport]). It goes without the extension's libraries,
// as the program is in the executable.
func consolePack(preset, pack string) error {
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	restoreExtensions, err := ignoreEnabledExtensions(true)
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	restorePreset, err := excludeFromExport(preset, project.ExtensionFile(project.GraphicsDirectory))
	if err != nil {
		return xray.New(err)
	}
	defer restorePreset()
	os.Remove(pack)
	if err := tooling.Godot.Exec("--headless", "--export-pack", preset, pack); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(pack); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", preset, pack)
	}
	return nil
}
