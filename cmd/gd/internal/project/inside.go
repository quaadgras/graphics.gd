package project

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"graphics.gd/cmd/gd/internal/tooling"
	"runtime.link/api/xray"
)

// SetupInsideEditor sets a project up for Go, for an editor that is running
// it already and was not started by gd: dir, the Godot project or the Go
// module that has it in its graphics directory, is made a Go module that
// requires graphics.gd if it is not one, and the Godot project is given the
// library.gdextension that the editor loads its extension from. The rest of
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
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		if above, found := findUp(dir, "go.mod"); found {
			return fmt.Errorf("gd: the Godot project in %s is inside the Go module of %s, which does not use graphics.gd", dir, above)
		}
		if err := tooling.Go.Exec("mod", "init", filepath.Base(dir)); err != nil {
			return xray.New(err)
		}
	}
	if !usesGraphics(filepath.Join(dir, "go.mod")) {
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
	if err := SetupFile(true, filepath.Join(graphics, "library.gdextension"), libraryExtension(true), versionNumbers(tooling.Godot.Version)); err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(filepath.Join(graphics, ".godot"), 0o755); err != nil {
		return xray.New(err)
	}
	return setupExtensionList(filepath.Join(graphics, ".godot", "extension_list.cfg"))
}

// EditorLibrary returns the library that an editor on this machine loads in
// place of the project's own, when the project has one (see gd's insideEditor): the
// key it has in library.gdextension, its file, and the file that the
// platform's builder writes, which is the project's own library otherwise.
// The engine loads the entry that has the most of its features, and editor
// is a feature of every editor (and of a project that one runs), so the key
// has one more than the project's own library does.
func EditorLibrary() (key, name, built string) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH]
	switch runtime.GOOS {
	case "windows":
		return "windows.editor." + arch, "windows_" + runtime.GOARCH + ".editor.dll", "windows_" + runtime.GOARCH + ".dll"
	case "darwin":
		return "macos.editor.debug", "darwin_universal.editor.dylib", "darwin_universal.dylib"
	default:
		return "linux.editor." + arch, "linux_" + runtime.GOARCH + ".editor.so", "linux_" + runtime.GOARCH + ".so"
	}
}

// libraryExtension returns what library.gdextension is to say (with the
// engine's version yet to be put in it): the libraries of the project for
// each platform, and the editor's library of this machine, either because
// it is about to be built or, for a project that has one already, when the
// editor is to reload the project's Go code, which is what that library is
// for.
func libraryExtension(attaching bool) string {
	library := muslHostLibrary(library_gdextension)
	key, name, _ := EditorLibrary()
	if !attaching {
		if _, err := os.Stat(filepath.Join(GraphicsDirectory, name)); err != nil || !strings.Contains(os.Getenv("GD_EXTRA_TAGS"), "reloads") {
			return library
		}
	}
	return strings.TrimRight(library, "\n") + fmt.Sprintf("\n%s = %q\n", key, name)
}
