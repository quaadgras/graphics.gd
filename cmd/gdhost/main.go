// Command gdhost is the extension that an editor loads to run a project's
// Go code without having been started by gd (which, run by such an editor,
// builds this in place of the project): it is built
// with the reloads tag, and has nothing of the project in it. What it does
// is build the project for wasm and run that, again whenever the source
// changes, as the editor that gd starts does with a build of the project
// itself (see the startup package).
package main

import "graphics.gd/startup"

func main() {
	startup.Scene()
}
