package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"

	"golang.org/x/mod/modfile"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/tooling"
)

// A project builds with the gd command of the graphics.gd that its go.mod
// requires, whichever gd was run: gd is a tool of the module (a tool line in
// go.mod, see go help tool), and a gd of another version runs that one with
// go tool, which builds it on first use. A project is then built the same way
// on every machine, and updating graphics.gd in go.mod updates gd with it.
//
// GD_NO_TOOL=1 has the gd that was run do the work.

const (
	toolPackage = "graphics.gd/cmd/gd"

	// toolEnv is set for the gd that go tool runs, to what was taken out of
	// the environment of go tool itself, and so is not there for it.
	toolEnv = "GD_TOOL_ENV"
)

// toolBuildEnv is what a cross-compiling gd is run with (GOOS=android gd
// build), which go tool would take for how to build gd itself. GOOS is not
// even one of go's for some of what gd builds (musl, macos, web).
var toolBuildEnv = []string{"GOOS", "GOARCH", "GOARM", "GOARM64", "GOAMD64", "CGO_ENABLED", "CC", "CXX", "GOFLAGS", "GOEXPERIMENT"}

// runProjectTool runs the gd of the project in place of this one, and
// exits with it, unless this is the gd for the project (or there is none).
func runProjectTool() {
	if kept, ok := os.LookupEnv(toolEnv); ok {
		// this is the gd that go tool ran: it has the environment gd was
		// run with, and whatever it runs is not told that it is one.
		os.Unsetenv(toolEnv)
		var env map[string]string
		if json.Unmarshal([]byte(kept), &env) == nil {
			for name, value := range env {
				os.Setenv(name, value)
			}
		}
		return
	}
	if os.Getenv("GD_NO_TOOL") != "" {
		return
	}
	wd, err := os.Getwd()
	if err != nil {
		return
	}
	dir, required, replaced, hasTool := projectTool(wd)
	if required == "" {
		return // not a module that requires graphics.gd.
	}
	version := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		version = info.Main.Version
	}
	if version == required && !replaced && hasTool {
		return
	}
	goPath, err := tooling.Go.Lookup()
	if err != nil {
		return // gd reports what it needs go for.
	}
	env := os.Environ()
	kept := make(map[string]string)
	for _, name := range toolBuildEnv {
		if value, ok := os.LookupEnv(name); ok {
			kept[name] = value
		}
	}
	isBuildEnv := func(entry string) bool {
		for _, name := range toolBuildEnv {
			if len(entry) > len(name) && entry[:len(name)] == name && entry[len(name)] == '=' {
				return true
			}
		}
		return false
	}
	var toolEnviron []string
	for _, entry := range env {
		if !isBuildEnv(entry) {
			toolEnviron = append(toolEnviron, entry)
		}
	}
	if !hasTool {
		get := exec.Command(goPath, "get", "-tool", toolPackage)
		get.Dir = dir
		get.Env = toolEnviron
		get.Stdout, get.Stderr = os.Stderr, os.Stderr
		if err := get.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "gd: cannot add gd to the tools of %s, running gd %s instead of the project's (%s)\n", filepath.Join(dir, "go.mod"), version, required)
			return
		}
		// with what gd needs of the module's requirements (see deps.go).
		tidy := exec.Command(goPath, "mod", "tidy")
		tidy.Dir = dir
		tidy.Env = toolEnviron
		tidy.Stdout, tidy.Stderr = os.Stderr, os.Stderr
		tidy.Run()
		if version == required && !replaced {
			return // which this is.
		}
	}
	blob, err := json.Marshal(kept)
	if err != nil {
		return
	}
	cmd := exec.Command(goPath, append([]string{"tool", toolPackage}, os.Args[1:]...)...)
	cmd.Env = append(toolEnviron, toolEnv+"="+string(blob))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// go says nothing as it builds that gd, which it does the first time.
	built := filepath.Join(gdpaths.Lib, "tool", required)
	if _, err := os.Stat(built); err != nil {
		fmt.Fprintf(os.Stderr, "gd: this project uses gd %s, which is built the first time that it is run\n", required)
		if os.MkdirAll(filepath.Dir(built), 0o755) == nil {
			os.WriteFile(built, nil, 0o644)
		}
	}
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "gd:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// projectTool finds the go.mod of the directory, and returns where it is,
// the version of graphics.gd that it requires (empty if it does not, or is
// graphics.gd itself), whether that is replaced with a copy somewhere else
// and whether gd is one of the module's tools.
func projectTool(wd string) (dir, required string, replaced, hasTool bool) {
	for last := ""; last != wd; last, wd = wd, filepath.Dir(wd) {
		path := filepath.Join(wd, "go.mod")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		mod, err := modfile.Parse(path, data, nil)
		if err != nil {
			return wd, "", false, false
		}
		for _, req := range mod.Require {
			if req.Mod.Path == "graphics.gd" {
				required = req.Mod.Version
			}
		}
		for _, rep := range mod.Replace {
			if rep.Old.Path == "graphics.gd" {
				replaced = true
			}
		}
		for _, tool := range mod.Tool {
			if tool.Path == toolPackage {
				hasTool = true
			}
		}
		return wd, required, replaced, hasTool
	}
	return "", "", false, false
}
