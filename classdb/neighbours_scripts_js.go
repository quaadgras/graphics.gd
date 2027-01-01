package classdb

import (
	"path"
	"strings"
	"time"

	"graphics.gd/classdb/DirAccess"
	gd "graphics.gd/internal"
)

// folders are those of the project that [scriptsNamed] has yet to look in. None of
// it changes as the program runs: what is loaded from elsewhere, or from another pack,
// is taken to have scripts as it is (see [gd.Loads]).
var folders = []string{"res://"}

// scriptsNamed looks for the names of scripts in the project, for no longer than it
// may spend, or one folder. It doesn't read any of the files.
func scriptsNamed(spend time.Duration) (what string, done bool) {
	for start := time.Now(); len(folders) > 0; {
		last := len(folders) - 1
		folder := folders[last]
		folders = folders[:last]
		for _, name := range DirAccess.GetFilesAt(folder) {
			// an exported script has another name, and a .remap with its own.
			switch strings.ToLower(path.Ext(strings.TrimSuffix(name, ".remap"))) {
			case ".gd", ".gdc", ".cs":
				folders = nil
				return strings.TrimSuffix(folder, "/") + "/" + name, true
			}
		}
		for _, name := range DirAccess.GetDirectoriesAt(folder) {
			folders = append(folders, strings.TrimSuffix(folder, "/")+"/"+name)
		}
		if time.Since(start) > spend {
			break
		}
	}
	return "", len(folders) == 0
}

func init() {
	gd.NodeProcessing.Named = func(within string) string {
		folders = []string{within}
		for {
			if what, done := scriptsNamed(0); done {
				return what
			}
		}
	}
}
