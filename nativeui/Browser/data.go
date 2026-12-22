package Browser

import (
	"path/filepath"
	"strings"

	"graphics.gd/classdb/ProjectSettings"
)

// SetDataDir sets the folder that holds the pages' data (cookies, storage,
// caches) for all Browsers: a path of Godot's, such as "user://web", or of
// the system's. It's made if missing, and each browser engine keeps its
// own folder in it. Don't give it a folder of the user's own browser's.
//
// Call it before the first Browser enters the tree: later calls do
// nothing, as the engine is already running. It's for Linux, the BSDs and
// Windows; macOS, iOS, Android and the web have their own place for it.
// The package's platform notes say where the data is without SetDataDir.
func SetDataDir(dir string) { dataDir = dir }

var dataDir string

// dataFolder is SetDataDir's folder as an absolute path of the system's,
// or "" if it wasn't set.
func dataFolder() string {
	dir := dataDir
	if dir == "" {
		return ""
	}
	if strings.HasPrefix(dir, "user://") || strings.HasPrefix(dir, "res://") {
		dir = ProjectSettings.GlobalizePath(dir)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return dir
}
