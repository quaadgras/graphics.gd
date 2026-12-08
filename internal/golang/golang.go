// Package golang is the Go script language: a .go file in the project is a
// script resource, that is attached to nodes as any script is, and runs the
// Go class that was registered for its path with classdb/Script.Register.
//
// The language is only made known to the engine by a program that registers
// a script.
package golang

import (
	"fmt"
	gdunsafe "graphics.gd"
	"os"

	"graphics.gd/classdb"
	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/FileAccess"
	"graphics.gd/classdb/MainLoop"
	"graphics.gd/classdb/Resource"
	"graphics.gd/classdb/ResourceFormatLoader"
	"graphics.gd/classdb/ResourceFormatSaver"
	"graphics.gd/classdb/ResourceLoader"
	"graphics.gd/classdb/ResourceSaver"
	"graphics.gd/classdb/ScriptLanguage"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Object"
)

var (
	loaded    = make(map[string]*GoScript) // by the path of the script
	language  ScriptLanguage.Instance      // the engine's object for [Language]
	taken     ScriptLanguage.ID            // the language, when another build registered it
	activated bool
)

func init() {
	gdclass.OnRegisterScript = activate
	if len(gdclass.Scripts) > 0 {
		activate()
	}
}

// activate registers the language with the engine, the first time it is
// called: now, or as the engine starts up if it has yet to.
func activate() {
	if activated {
		return
	}
	activated = true
	classdb.Register[Language]()
	classdb.Register[GoScript]()
	classdb.Register[loader]()
	classdb.Register[saver]()
	registerEditor() // the syntax highlighter and the plugin that has it, in a build for the editor.
	start := func() {
		// A build that is taking over from another (see graphics.gd/startup,
		// with -tags reloads) finds the language as that one registered it,
		// with its loader and saver: the objects are this program's now.
		for i := range Engine.GetScriptLanguageCount() {
			existing := Engine.GetScriptLanguage(i)
			class := gdunsafe.StringName(raw(existing.AsObject()).Class())
			if pointers.Raw[gd.StringName](class).String() == "GoLanguage" {
				taken = existing.ID()
				gd.ScriptInstanceAdopt = adopt
				return
			}
		}
		// An editor that is running already (it has its main loop) has
		// made itself for the script languages it started with, and has
		// crashed for one that came later (on Play, in the engine's own
		// code): the extension was loaded into it as it ran, which the
		// editor does for one it finds new in the project. Go scripts are
		// scripts of the editor when it next starts.
		if Engine.IsEditorHint() && Engine.GetMainLoop() != MainLoop.Nil {
			fmt.Fprintln(os.Stderr, "graphics.gd: restart the editor for it to load Go scripts")
			return
		}
		language = new(Language).AsScriptLanguage()
		Engine.RegisterScriptLanguage(language)
		loading, saving := new(loader).AsResourceFormatLoader(), new(saver).AsResourceFormatSaver()
		ResourceLoader.AddResourceFormatLoader(loading, false)
		ResourceSaver.AddResourceFormatSaver(saving, false)
		gd.ScriptInstanceAdopt = adopt
		gd.RegisterCleanup(func() {
			// the engine is given back what it was given, or it keeps the
			// loader and the saver, and the language is nobody's to free.
			clear(loaded)
			ResourceLoader.RemoveResourceFormatLoader(loading)
			ResourceSaver.RemoveResourceFormatSaver(saving)
			Engine.UnregisterScriptLanguage(language)
			gd.ObjectFree(language.AsObject()[0])
			language = ScriptLanguage.Nil
		})
	}
	// not in a reloads host, where the classes are the guest's to register.
	classdb.ReloadsDefer(func() {
		if gd.Linked {
			start()
		} else {
			gd.StartupFunctions = append(gd.StartupFunctions, start)
		}
	})
}

// adopt attaches the class of a script to an object that the script is
// attached to already, by a build that this one is taking over from.
func adopt(script, owner gdunsafe.Object) {
	s, ok := Object.As[*GoScript](Object.Instance{gdreference.RawObject(script)})
	if !ok || s.resolved().rtype == nil {
		return
	}
	gdclass.ScriptAttach(s.rtype, owner, script, raw(current().AsObject()))
}

// current returns the engine's object for the language. The one of another
// build is the engine's, and is looked up each time: what Go has of such an
// object is not kept from one frame to the next.
func current() ScriptLanguage.Instance {
	if taken != 0 {
		existing, _ := taken.Instance()
		return existing
	}
	return language
}

func raw(obj Object.Instance) gdunsafe.Object { return gdreference.GetObject(obj[0]) }

// loader loads a .go file as a [GoScript].
type loader struct {
	ResourceFormatLoader.Extension[loader] `gd:"GoScriptLoader"`

	classdb.Tool // scripts are loaded in the editor too.
}

func (*loader) GetRecognizedExtensions() []string { return []string{"go"} }
func (*loader) HandlesType(atype string) bool {
	return atype == "Script" || atype == "GoScript"
}
func (*loader) GetResourceType(path string) string {
	if len(path) > 3 && path[len(path)-3:] == ".go" {
		return "GoScript"
	}
	return ""
}
func (*loader) Load(path string, original_path string, use_sub_threads bool, cache_mode int) any {
	return scriptFor(path).AsScript()
}

// saver writes the source of a [GoScript] to its .go file.
type saver struct {
	ResourceFormatSaver.Extension[saver] `gd:"GoScriptSaver"`

	classdb.Tool // scripts are loaded in the editor too.
}

func (*saver) Recognize(resource Resource.Instance) bool {
	_, ok := Object.As[*GoScript](resource)
	return ok
}
func (*saver) GetRecognizedExtensions(resource Resource.Instance) []string { return []string{"go"} }
func (*saver) Save(resource Resource.Instance, path string, flags int) error {
	script, ok := Object.As[*GoScript](resource)
	if !ok {
		return nil
	}
	file := FileAccess.Open(path, FileAccess.Write)
	if file == FileAccess.Nil {
		return FileAccess.GetOpenError()
	}
	file.StoreString(script.resolved().source)
	file.Close()
	return nil
}
