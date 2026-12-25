package project

import (
	"fmt"
	"os"
	"path/filepath"

	"graphics.gd/cmd/gd/internal/tooling"
	"runtime.link/api/xray"
)

// SetupInsideEditor sets a project up for Go, for an editor that is running
// it already and was not started by gd: dir, the Godot project or the Go
// module that has it in its graphics directory, is made a Go module that
// requires graphics.gd if it is not one, and the Godot project is given the
// go.gdextension that the editor loads its extension from. The rest of
// the project is left as it is, which the editor has open. The extension
// itself is built next (see gd's insideEditor).
func SetupInsideEditor(dir string) error {
	graphics := filepath.Join(dir, "graphics")
	if sharedLayout(dir) {
		graphics = dir
	}
	if _, err := os.Stat(filepath.Join(graphics, "project.godot")); err != nil {
		return fmt.Errorf("gd: %s is not a Godot project (it has no project.godot)", dir)
	}
	module, err := goModule(dir)
	if err != nil {
		return err
	}
	if module == "" {
		module = filepath.Join(dir, "go.mod")
		if err := tooling.Go.Exec("mod", "init", moduleName(filepath.Base(dir))); err != nil {
			return xray.New(err)
		}
	}
	if !usesGraphics(module) {
		if err := tooling.Go.Exec("get", "graphics.gd@release"); err != nil {
			return xray.New(err)
		}
		// gd is a tool of the module, at the version of graphics.gd that it
		// requires: that is the gd that builds the project from now on.
		if err := tooling.Go.Exec("get", "-tool", "graphics.gd/cmd/gd"); err != nil {
			return xray.New(err)
		}
	}
	IncludesGo = true
	Shared = graphics == dir
	Name = filepath.Base(dir)
	ReleasesDirectory = filepath.Join(dir, "releases")
	if err := RefreshScripts(dir); err != nil {
		return xray.New(err)
	}
	if err := SetupFile(true, filepath.Join(graphics, ExtensionFile(graphics)), muslHostLibrary(editorLibraries(library_gdextension, graphics)), versionNumbers(tooling.Godot.Version)); err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(filepath.Join(graphics, ".godot"), 0o755); err != nil {
		return xray.New(err)
	}
	return setupExtensionList(filepath.Join(graphics, ".godot", "extension_list.cfg"))
}

// goModule returns the go.mod of the project in dir, "" if it has none yet: a
// module can have many projects in it, a directory each, that share what it
// requires. One around the project that does not use graphics.gd is something
// else's, which is left alone.
func goModule(dir string) (string, error) {
	above, found := findUp(dir, "go.mod")
	switch module := filepath.Join(above, "go.mod"); {
	case !found:
		return "", nil
	case above != dir && !usesGraphics(module):
		return "", fmt.Errorf("gd: the Godot project in %s is inside the Go module of %s, which does not use graphics.gd: run 'go get graphics.gd@release' there, or move the project out of it", dir, above)
	default:
		return module, nil
	}
}
