package startup

import "os"

// setMainExtension tells an engine that is created by this program (libgodot)
// that the project's go.gdextension is this program's own extension, so
// that the engine registers it under that path, instead of libgodot://main,
// and does not load it a second time from the file's libraries (which a static
// program could not load anyway). The engine unsets it once read, and an engine
// that does not know of it loads the file's libraries as it always has.
func setMainExtension() {
	if isStub {
		return // a Godot project: it has no go.gdextension.
	}
	// a project that an earlier gd set up, run where its files are, has
	// the file under the name it had then.
	if _, err := os.Stat("go.gdextension"); err != nil {
		if _, err := os.Stat("library.gdextension"); err == nil {
			os.Setenv("LIBGODOT_MAIN_EXTENSION", "res://library.gdextension")
			return
		}
	}
	os.Setenv("LIBGODOT_MAIN_EXTENSION", "res://go.gdextension")
}
