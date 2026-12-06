package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"graphics.gd/cmd/gd/internal/builder"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"
	"runtime.link/api/xray"
)

// hostPackage is the extension that an editor loads for any project (see
// its documentation).
const hostPackage = "graphics.gd/cmd/gdhost"

// insideEditor is gd run by an editor that has the project open and was not
// started by gd (RUNNING_INSIDE_GODOT is set, as the graphics.gd addon sets
// it): where gd otherwise builds the project and starts an editor with it,
// this leaves the editor that is running to load the extension, and builds
// it with nothing of the project in it. What is built is the host of the
// project's Go code (the project is built for wasm, by the host, and again
// as its source changes), at the version of graphics.gd that the project
// requires: it is the same for every project of that version, and stays
// loaded for as long as the editor runs. dir is the project's Go module, or
// the Godot project that is to be one.
func insideEditor(dir string) error {
	if err := os.Chdir(dir); err != nil {
		return xray.New(err)
	}
	if err := project.SetupInsideEditor(dir); err != nil {
		return err
	}
	builder.EnableDedup()
	tags := "reloads,editor"
	if extra := os.Getenv("GD_EXTRA_TAGS"); extra != "" {
		tags = extra + "," + tags
	}
	for name, value := range map[string]string{"GD_EXTRA_TAGS": tags, "CGO_ENABLED": "1"} {
		if err := os.Setenv(name, value); err != nil {
			return xray.New(err)
		}
	}
	// The extension is linked by a C compiler: the system's when it has one,
	// and otherwise zig, which gd installs for itself.
	if os.Getenv("CC") == "" {
		_, missing := exec.LookPath("cc")
		switch {
		case runtime.GOOS == "darwin":
			os.Setenv("CC", "clang")
		case runtime.GOOS == "windows" || missing != nil:
			zig, err := tooling.Zig.Lookup()
			if err != nil {
				return xray.New(err)
			}
			cc := zig + " cc"
			if runtime.GOOS == "linux" {
				cc += map[string]string{"amd64": " -target x86_64-linux-gnu", "arm64": " -target aarch64-linux-gnu"}[runtime.GOARCH]
			}
			os.Setenv("CC", cc)
		}
	}
	// Some builders make the directory of the project's releases, which
	// is not left behind in a project that had none (it is empty).
	if _, err := os.Stat(project.ReleasesDirectory); os.IsNotExist(err) {
		defer func() {
			for _, dir := range []string{
				filepath.Join(project.ReleasesDirectory, "darwin", "universal"),
				filepath.Join(project.ReleasesDirectory, "darwin"),
				project.ReleasesDirectory,
			} {
				os.Remove(dir) // fails, as it should, if anything is in it.
			}
		}()
	}
	// The builder writes the libraries of the project, which this is to
	// leave as they are: what the project has of them is set aside, and
	// the host is kept under the name of the editor's library.
	_, name, built := project.EditorLibrary()
	outputs, err := filepath.Glob(filepath.Join(project.GraphicsDirectory, built[:strings.Index(built, "_")]+"_*"+filepath.Ext(built)))
	if err != nil {
		return xray.New(err)
	}
	outputs = slices.DeleteFunc(outputs, func(path string) bool { return strings.Contains(filepath.Base(path), ".editor.") })
	for _, path := range outputs {
		if err := os.Rename(path, path+".kept"); err != nil {
			return xray.New(err)
		}
	}
	defer func() {
		// the builder's other libraries (one for each architecture, on a
		// Mac) are not the project's either.
		made, _ := filepath.Glob(filepath.Join(project.GraphicsDirectory, built[:strings.Index(built, "_")]+"_*"+filepath.Ext(built)))
		for _, path := range made {
			if !strings.Contains(filepath.Base(path), ".editor.") {
				os.Remove(path)
			}
		}
		for _, path := range outputs {
			os.Rename(path+".kept", path)
		}
	}()
	if err := builderFor(runtime.GOOS).Build(hostPackage); err != nil {
		return xray.New(err)
	}
	return xray.New(os.Rename(filepath.Join(project.GraphicsDirectory, built), filepath.Join(project.GraphicsDirectory, name)))
}
