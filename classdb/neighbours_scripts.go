package classdb

import (
	"bytes"
	"path"
	"strings"
	"time"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb/DirAccess"
	"graphics.gd/classdb/FileAccess"
	gd "graphics.gd/internal"
	"graphics.gd/internal/pointers"
)

// scripts is how far along the search is for something in the project, other than
// Go, that may ask the engine whether a node is processing, or have it stop. It
// is done a little each frame, in the game itself: that is the only place where
// what is found is sure to be what is there, whether the game was exported, or is
// run from an editor that a script has just been added in.
var scripts struct {
	started, finished bool
	found             string // what there is

	dirs  []string
	files []string

	name string // of the file that is being read
	read int    // how much of it has been
	tail []byte // of what was read last, for what is in between two reads.
}

const (
	scriptsSpend = 500 * time.Microsecond // each frame
	scriptsRead  = 256 << 10
)

// checkForScripts returns true once it's known that there are none. If there
// are, then neighboursAllowed is false from then on. It takes about as long as
// spend, or as one step of the search.
func checkForScripts(spend time.Duration) bool {
	if scripts.finished {
		return true
	}
	// The file is open for no longer than this: what Go has of an object may be
	// freed in between two frames. It is closed rather than left for Go to collect,
	// as nothing can save or remove a file that is open on Windows.
	var file FileAccess.Instance
	closeFile := func() {
		if file != FileAccess.Nil {
			FileAccess.Advanced(file).Close()
			file = FileAccess.Nil
		}
	}
	defer closeFile()
	found := func(what string) bool {
		neighboursAllowed = false
		scripts.dirs, scripts.files = nil, nil
		scripts.name, scripts.read, scripts.tail = "", 0, nil
		scripts.found = what
		logNeighbours("off, as there is " + what)
		return false
	}
	if !scripts.started {
		scripts.started = true
		if gd.UsesGDScript {
			return found("the GDScript package in the program")
		}
		name := gd.NewStringName("CSharpScript")
		dotnet := gdunsafe.Class(pointers.Get(name)).Tag() != (gdunsafe.ClassTag{})
		name.Free()
		if dotnet {
			return found("C# in the engine")
		}
		// extensions other than this one.
		if list := string(FileAccess.GetFileAsBytes("res://.godot/extension_list.cfg")); len(strings.Fields(list)) > 1 {
			return found("another extension in the project")
		}
		scripts.dirs = []string{"res://"}
		// where exported scenes are, which is hidden.
		if DirAccess.DirExistsAbsolute("res://.godot/exported") {
			scripts.dirs = append(scripts.dirs, "res://.godot/exported")
		}
	}
	for start := time.Now(); ; {
		switch {
		case scripts.name != "":
			if file == FileAccess.Nil {
				if file = FileAccess.Open(scripts.name, FileAccess.Read); file == FileAccess.Nil {
					return found("no way to read " + scripts.name)
				}
				if scripts.read > 0 {
					file.SeekTo(scripts.read)
				}
			}
			data := file.GetBuffer(scriptsRead)
			if len(data) == 0 {
				closeFile()
				scripts.name, scripts.read, scripts.tail = "", 0, nil
				break
			}
			if what := scriptIn(append(scripts.tail, data...)); what != "" {
				return found(what + " in " + scripts.name)
			}
			scripts.read += len(data)
			scripts.tail = append([]byte(nil), data[max(0, len(data)-16):]...)
		case len(scripts.files) > 0:
			last := len(scripts.files) - 1
			scripts.name, scripts.files = scripts.files[last], scripts.files[:last]
		case len(scripts.dirs) > 0:
			last := len(scripts.dirs) - 1
			dir := scripts.dirs[last]
			scripts.dirs = scripts.dirs[:last]
			for _, name := range DirAccess.GetDirectoriesAt(dir) {
				if !strings.HasPrefix(name, ".") {
					scripts.dirs = append(scripts.dirs, gdpath(dir, name))
				}
			}
			for _, name := range DirAccess.GetFilesAt(dir) {
				switch path.Ext(strings.TrimSuffix(name, ".remap")) {
				case ".gd", ".gdc", ".cs":
					return found(gdpath(dir, name))
				case ".tscn", ".scn", ".tres", ".res":
					if !strings.HasSuffix(name, ".remap") {
						scripts.files = append(scripts.files, gdpath(dir, name))
					}
				}
			}
		default:
			scripts.finished = true
			logNeighbours("on, as there are no scripts in the project")
			return true
		}
		if time.Since(start) >= spend {
			return false
		}
	}
}

func gdpath(dir, name string) string {
	return strings.TrimSuffix(dir, "/") + "/" + name
}

// scriptIn returns what there is in the data of a scene or resource, that has to
// do with how nodes are processed: a script that is saved in it, or a signal
// that is connected to one of the methods for that. A resource that has been
// compressed is not looked into, so it may have either.
func scriptIn(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("RSCC")):
		return "what may be a script"
	case bytes.Contains(data, []byte("GDScript")):
		return "a script"
	case bytes.Contains(data, []byte("set_process")):
		return "set_process"
	}
	return ""
}
