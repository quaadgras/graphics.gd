// The executable that gd run starts for a GOOS=godot GOARCH=thasm program
// on linux (gd's godot builder): the project's engine as a library
// (libgodot), which has the module that loads such a program from the
// project (modules/thasm). Nothing of the program is in here: the engine
// finds it by the project's entry for it (its .gdextension file).
#include <stdint.h>

typedef void *(*get_proc)(const char *name);
struct initialization {
	int minimum_initialization_level;
	void *userdata;
	void (*initialize)(void *userdata, int level);
	void (*deinitialize)(void *userdata, int level);
};

void *libgodot_create_godot_instance(int argc, char *argv[], uint8_t (*init)(get_proc, void *, struct initialization *));
void libgodot_destroy_godot_instance(void *instance);

static void (*string_name_new)(void *dest, const char *text, uint8_t is_static);
static void *(*get_method_bind)(const void *class, const void *method, int64_t hash);
static void (*ptrcall)(void *bind, void *instance, const void *const *args, void *ret);

static void level(void *userdata, int level) {}

// (the engine has a host's extension, which this one needs nothing of.)
static uint8_t init(get_proc get, void *library, struct initialization *r) {
	string_name_new = get("string_name_new_with_latin1_chars");
	get_method_bind = get("classdb_get_method_bind");
	ptrcall = get("object_method_bind_ptrcall");
	r->minimum_initialization_level = 3;
	r->initialize = level, r->deinitialize = level;
	return 1;
}

static void *instance_method(const char *method) {
	void *class, *name;
	string_name_new(&class, "GodotInstance", 1);
	string_name_new(&name, method, 1);
	return get_method_bind(&class, &name, 2240911060);
}

int main(int argc, char *argv[]) {
	void *instance = libgodot_create_godot_instance(argc, argv, init);
	if (!instance) return 1;
	uint8_t started = 0;
	ptrcall(instance_method("start"), instance, 0, &started);
	if (!started) {
		libgodot_destroy_godot_instance(instance);
		return 1;
	}
	void *iteration = instance_method("iteration");
	for (;;) {
		uint8_t quit = 0;
		ptrcall(iteration, instance, 0, &quit);
		if (quit) break;
	}
	libgodot_destroy_godot_instance(instance);
	return 0;
}
