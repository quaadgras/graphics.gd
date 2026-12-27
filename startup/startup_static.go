//go:build musl || archive

package startup

// #include "libgodot.h"
// #include <signal.h>
// #include <stdlib.h>
//
// GDExtensionBool cgo_extension_init(GDExtensionInterfaceGetProcAddress p_get_proc_address, GDExtensionClassLibraryPtr p_library, GDExtensionInitialization *r_initialization);
//
// extern void go_main();
// extern void go_destroy_engine();
//
// // The engine's crash handler, which an engine built on a glibc system has,
// // takes these signals over from Go, whose own handlers are what makes a nil
// // pointer a panic that can be recovered from: they are put back.
// static GDExtensionObjectPtr create_engine(int argc, char *argv[], GDExtensionInitializationFunction init) {
// #ifdef __linux__
//		static const int signals[] = {SIGSEGV, SIGFPE, SIGILL};
//		struct sigaction handlers[3];
//		for (int i = 0; i < 3; i++) sigaction(signals[i], NULL, &handlers[i]);
// #endif
//		GDExtensionObjectPtr engine = libgodot_create_godot_instance(argc, argv, init);
// #ifdef __linux__
//		for (int i = 0; i < 3; i++) sigaction(signals[i], &handlers[i], NULL);
// #endif
//		return engine;
// }
//
// int main(int argc, char *argv[]) {
//		go_main();
//		go_destroy_engine();
// 		return 0;
// }
import "C"
import (
	"os"

	gdunsafe "graphics.gd"

	"graphics.gd/classdb/Startup"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
)

// The engine is created from go_main rather than here: the Go runtime of
// a static library starts up (and runs every init) on a thread of its own,
// while go_main is called by the C main on the process's main thread, the
// only one AppKit will serve a display from.
func init() {
	createEngine = createStaticEngine
}

func createStaticEngine() {
	var cargs []*C.char
	for _, arg := range os.Args {
		if arg == "--export-release" {
			toolUsed = true
		}
		cargs = append(cargs, C.CString(arg))
	}
	setMainExtension()
	ptr := C.create_engine(C.int(len(os.Args)), &cargs[0], (C.GDExtensionInitializationFunction)(C.cgo_extension_init))
	if ptr == nil {
		os.Exit(0)
		return
	}
	startup = &engineAsStaticLibrary{engineAsLibrary{
		Library: Startup.Instance([1]gdclass.Startup{gdclass.NewStartup(gdreference.RawObject(gdcast.To[gdunsafe.Object](uintptr(ptr))))}),
		destroy: func() { C.libgodot_destroy_godot_instance(ptr) },
	}}
}

type engineAsStaticLibrary struct {
	engineAsLibrary
}

func (engine *engineAsStaticLibrary) Start() {
	if !startingEngine() {
		return
	}
	engine.Library.Start()
}

func (engine *engineAsStaticLibrary) Scene() {
	if fastcbScene(engine) {
		return
	}
	for !engine.Library.Iteration() {
	}
}
