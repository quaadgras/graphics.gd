// The executable of a GOOS=godot program of the machine's own instructions
// (gd's godot builder): the engine as a library (libgodot), the host of the
// program in it (compiler.gd's misc/godot/gdhost.c, which is graphics.gd's
// gd.c and what the program has of a system), and the program's object,
// which the host starts as the engine reaches its scene level. The engine
// is the process here, and the program is its extension.
#include "gdhost.c"
#include "startup/libgodot.h"

#include <stdlib.h>

static GDExtensionMethodBindPtr instance_method(const char *method) {
	gd_string_name class = gd_string_name_static("GodotInstance");
	gd_string_name name = gd_string_name_static(method);
	return gde_classdb_get_method_bind((GDExtensionConstStringNamePtr)&class, (GDExtensionConstStringNamePtr)&name, 2240911060);
}

int main(int argc, char *argv[]) {
#ifdef GD_MAIN_EXTENSION
	// The project's own entry for the extension (its .gdextension file) is
	// this executable: the engine has it registered by that name, and does
	// not look for a library of it.
#ifdef _WIN32
	_putenv_s("LIBGODOT_MAIN_EXTENSION", GD_MAIN_EXTENSION);
#else
	setenv("LIBGODOT_MAIN_EXTENSION", GD_MAIN_EXTENSION, 1);
#endif
#endif
#if defined(GD_MAIN_PACK) || defined(GD_MAIN_HEADLESS)
	// (a system that starts the program with no arguments: what the engine
	// is to be told is the build's to say. The project's pack is named
	// where the program's files are in a place of their own, and the engine
	// is headless where there is nothing that it can draw to yet.)
	char *named[5];
	int count = 0;
	named[count++] = argc > 0 ? argv[0] : "godot";
#ifdef GD_MAIN_HEADLESS
	named[count++] = "--headless";
#endif
#ifdef GD_MAIN_PACK
	named[count++] = "--main-pack";
	named[count++] = GD_MAIN_PACK;
#endif
	named[count] = NULL;
	argc = count;
	argv = named;
#endif
	GDExtensionObjectPtr instance = libgodot_create_godot_instance(argc, argv, (GDExtensionInitializationFunction)gdhost_extension_init);
	if (!instance) return 1;
	uint8_t started = 0;
	gde_object_method_bind_ptrcall(instance_method("start"), instance, NULL, &started);
	if (!started) {
		libgodot_destroy_godot_instance(instance);
		return 1;
	}
	GDExtensionMethodBindPtr iteration = instance_method("iteration");
	for (;;) {
		uint8_t quit = 0;
		gde_object_method_bind_ptrcall(iteration, instance, NULL, &quit);
		if (quit) break;
	}
	libgodot_destroy_godot_instance(instance);
	return 0;
}
