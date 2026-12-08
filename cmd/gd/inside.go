package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
//
// With play, the editor is about to run the project, and what is built is
// the project itself, as the library that the editor runs it with (see
// builder.ForEditor): the editor has its own loaded already.
func insideEditor(dir string, play bool) error {
	if err := os.Chdir(dir); err != nil {
		return xray.New(err)
	}
	project.Reloads, project.KeepLibraries = true, play
	if err := project.SetupInsideEditor(dir); err != nil {
		return err
	}
	builder.EnableDedup()
	tags := "reloads,editor"
	if play {
		tags = "editor"
	}
	// an editor that gd started has the tags it was built with in its
	// environment, which are not those of what it runs.
	for _, extra := range strings.Split(os.Getenv("GD_EXTRA_TAGS"), ",") {
		if extra != "" && extra != "reloads" && extra != "editor" {
			tags = extra + "," + tags
		}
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
	// built as a library for editors (see builder.ForHost): the libraries
	// of the project's exports are left as they are.
	if play {
		builder.ForEditor = true
		return xray.New(builderFor(runtime.GOOS).Build())
	}
	builder.ForHost = true
	return xray.New(builderFor(runtime.GOOS).Build(hostPackage))
}
