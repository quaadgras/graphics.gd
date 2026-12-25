package project

import (
	"debug/buildinfo"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BeforeExport is called before the engine exports the project, which it does
// as an editor: it loads the library that is there for one. The one that gd
// test leaves is the project's tests, which do not run in an export (their
// program refuses its arguments, and ends the engine), so that is removed.
//
// A project is exported just as well without one, as when nothing but gd build
// is ever run, with errors that there is none.
func BeforeExport() {
	there := false
	for _, ext := range []string{"so", "dll", "dylib"} {
		libraries, _ := filepath.Glob(filepath.Join(GraphicsDirectory, "*.editor."+ext))
		for _, library := range libraries {
			if isTestLibrary(library) {
				os.Remove(library)
				continue
			}
			there = true
		}
	}
	if IncludesGo && !there {
		fmt.Fprintln(os.Stderr, "gd: exporting the project: errors here about its library, its classes or scripts do not matter")
	}
}

func isTestLibrary(path string) bool {
	info, err := buildinfo.ReadFile(path)
	return err == nil && strings.HasSuffix(info.Path, ".test")
}
