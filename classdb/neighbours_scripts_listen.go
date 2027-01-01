//go:build !js

package classdb

import (
	"path"
	"strings"
	"time"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/ResourceFormatLoader"
	"graphics.gd/classdb/ResourceLoader"
	gd "graphics.gd/internal"
	"graphics.gd/internal/pointers"
)

// loadListener is the loader that is for none of the files.
type loadListener struct {
	ResourceFormatLoader.Extension[loadListener] `gd:"GoLoadListener"`
}

func (*loadListener) RecognizePath(name string, atype string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".gd", ".gdc", ".cs", ".gdextension":
		if gd.ScriptHeard.CompareAndSwap(0, 1) {
			scriptFile.Store(&name)
			gd.ScriptHeard.Store(2)
			scriptHeard()
		}
	}
	return false
}

func init() {
	if !neighboursAllowed {
		return
	}
	start := func() {
		name := gd.NewStringName("GoLoadListener")
		another := gdunsafe.Class(pointers.Get(name)).Tag() != (gdunsafe.ClassTag{})
		name.Free()
		// The nodes of an editor aren't processed from a list, nor are those of a
		// program that isn't the only one of its kind here.
		if another || Engine.IsEditorHint() {
			neighboursAllowed = false
			return
		}
		Register[loadListener]()
		listener := new(loadListener).AsResourceFormatLoader()
		ResourceLoader.AddResourceFormatLoader(listener, true)
		gd.RegisterCleanup(func() { ResourceLoader.RemoveResourceFormatLoader(listener) })
	}
	// not in a reloads host, where the classes are the guest's to register.
	ReloadsDefer(func() {
		if gd.Linked {
			start()
		} else {
			gd.StartupFunctions = append(gd.StartupFunctions, start)
		}
	})
}

// scriptsNamed has nothing to look for, as the scripts are heard of once loaded.
func scriptsNamed(time.Duration) (what string, done bool) { return "", true }
