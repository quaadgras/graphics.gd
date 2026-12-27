/* compat.c is linked into a Linux program along with start.c.
 *
 * It decides which dlopen the program's is: gd links it with --wrap, so that
 * every call that it has of dlopen comes here (and none that the host's
 * libraries have). That is the libc's, except for a program that runs on its own
 * musl, on a host with another libc: startup/internal/dlopen loads the host's
 * libraries then, for which it starts the host's libc beside musl.
 *
 * It also has what the engine uses of glibc that musl has nothing for, without which
 * musl's loader would refuse to start the program: the engine's crash handler
 * is there in an engine that was built on a glibc system. With glibc these do
 * what glibc's do. They are weak, for a program with its own (libexecinfo), and
 * hidden, as glibc's own libraries would otherwise take them for theirs.
 */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <link.h>
#include <ctype.h>
#include <dirent.h>
#include <locale.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

extern int gd_start_embedded __attribute__((visibility("hidden")));

void *__real_dlopen(const char *path, int mode);
void *__real_dlsym(void *handle, const char *name);
int __real_dlclose(void *handle);
char *__real_dlerror(void);

/* of startup/internal/dlopen. */
void *gd_foreign_dlopen(const char *path, int mode);
void *gd_foreign_dlsym(void *handle, const char *name);
int gd_foreign_dlclose(void *handle);
char *gd_foreign_dlerror(void);

/* of the thread's last error. */
static __thread int foreign_error;

/* NixOS has no directory of libraries: each package is a directory of its own in
 * the store, named <hash>-<package>-<version>, and what is built there is told
 * where its libraries are. This program was not, so it looks for the one it wants
 * by the package that has it. There can be several, of other releases and
 * architectures: the first that loads is taken. */
#define NIX_STORE "/nix/store/"

static const struct { const char *library, *package; } nix_packages[] = {
	{"libGL", "libglvnd"}, {"libEGL", "libglvnd"}, {"libOpenGL", "libglvnd"}, {"libvulkan", "vulkan-loader"},
	{"libwayland-", "wayland"}, {"libdecor-", "libdecor"}, {"libasound", "alsa-lib"}, {"libpulse", "pulseaudio"},
	{"libdbus-", "dbus"}, {"libudev", "systemd"}, {"libspeechd", "speech-dispatcher"},
};

static void *nix_dlopen(const char *name, int mode) {
	static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
	static char *store; /* the names in it, each ends with a 0 and the last with two. */
	char package[64], path[1024];
	void *library = 0;
	if (strchr(name, '/') || strncmp(name, "lib", 3) || (access("/run/current-system", F_OK) && access("/etc/NIXOS", F_OK))) return 0;

	static const char *const system[] = {"/run/opengl-driver/lib", "/run/current-system/sw/lib"};
	for (int i = 0; i < 2 && !library; i++)
		if (snprintf(path, sizeof path, "%s/%s", system[i], name) < sizeof path && !access(path, F_OK)) library = __real_dlopen(path, mode);
	if (library) return library;

	/* libXcursor.so.1 is in libxcursor (once libXcursor), if it is not listed. */
	size_t length = strcspn(name + 3, ".");
	if (!length || length >= sizeof package) return 0;
	memcpy(package, name + 3, length);
	package[length] = 0;
	for (int i = 0; i < sizeof nix_packages / sizeof *nix_packages; i++)
		if (!strncmp(name, nix_packages[i].library, strlen(nix_packages[i].library))) strcpy(package, nix_packages[i].package);

	pthread_mutex_lock(&lock);
	if (!store) {
		size_t used = 0, size = 1 << 16;
		DIR *directory = opendir(NIX_STORE);
		store = malloc(size);
		for (struct dirent *entry; store && directory && (entry = readdir(directory));) {
			size_t n = strlen(entry->d_name) + 1;
			if (entry->d_type == DT_REG || (n > 5 && !strcmp(entry->d_name + n - 5, "-dev"))) continue;
			if (used + n + 1 > size) {
				char *larger = realloc(store, size *= 2);
				if (!larger) break;
				store = larger;
			}
			memcpy(store + used, entry->d_name, n);
			used += n;
		}
		if (store) store[used] = 0;
		if (directory) closedir(directory);
	}
	const char *names = store;
	pthread_mutex_unlock(&lock);

	for (const char *entry = names; entry && *entry && !library; entry += strlen(entry) + 1)
		if (strcasestr(entry, package) && snprintf(path, sizeof path, NIX_STORE "%s/lib/%s", entry, name) < sizeof path && !access(path, F_OK))
			library = __real_dlopen(path, mode);
	return library;
}

/* A NULL path is the program itself, which only its own libc knows. */
void *__wrap_dlopen(const char *path, int mode) {
	foreign_error = gd_start_embedded && path;
	if (foreign_error) return gd_foreign_dlopen(path, mode);
	void *library = __real_dlopen(path, mode);
	return library || !path ? library : nix_dlopen(path, mode);
}

/* RTLD_DEFAULT, RTLD_NEXT and what dlopen(NULL) returned are the program. */
void *__wrap_dlsym(void *handle, const char *name) {
	static void *program;
	if (gd_start_embedded && !program) program = __real_dlopen(0, RTLD_LAZY);
	foreign_error = gd_start_embedded && handle != RTLD_DEFAULT && handle != RTLD_NEXT && handle != program;
	return foreign_error ? gd_foreign_dlsym(handle, name) : __real_dlsym(handle, name);
}

int __wrap_dlclose(void *handle) {
	foreign_error = gd_start_embedded && handle != __real_dlopen(0, RTLD_LAZY);
	return foreign_error ? gd_foreign_dlclose(handle) : __real_dlclose(handle);
}

char *__wrap_dlerror(void) { return foreign_error ? gd_foreign_dlerror() : __real_dlerror(); }

__attribute__((weak, visibility("hidden"))) int backtrace(void **addresses, int size) {
	int (*libc)(void **, int) = (int (*)(void **, int))__real_dlsym(RTLD_NEXT, "backtrace");
	if (libc) return libc(addresses, size);
	if (size < 1) return 0;
	addresses[0] = __builtin_return_address(0); /* callers look at the last. */
	return 1;
}

__attribute__((weak, visibility("hidden"))) char **backtrace_symbols(void *const *addresses, int size) {
	char **(*libc)(void *const *, int) = (char **(*)(void *const *, int))__real_dlsym(RTLD_NEXT, "backtrace_symbols");
	return libc ? libc(addresses, size) : 0;
}

/* libc++, when built for glibc, takes the tables of the C locale's characters from
 * inside of glibc's locale_t, where musl's (smaller) has nothing: any C++ stream
 * that reads a number would then read them from a stray pointer. So that a
 * locale of musl's has them too, it is one of ours, that starts as musl's does.
 * musl takes it for one that it allocated itself. */
locale_t __real_newlocale(int mask, const char *name, locale_t base);
void __real_freelocale(locale_t locale);

static int is_glibc(void) {
	static int known; /* 1 for no, 2 for yes. */
	int is = __atomic_load_n(&known, __ATOMIC_RELAXED);
	if (!is) {
		is = __real_dlsym(RTLD_DEFAULT, "gnu_get_libc_version") ? 2 : 1;
		__atomic_store_n(&known, is, __ATOMIC_RELAXED);
	}
	return is == 2;
}

enum { musl_locale_size = 6 * sizeof(void *) }; /* struct __locale_struct { const struct __locale_map *cat[6]; } */

locale_t __wrap_newlocale(int mask, const char *name, locale_t base) {
	locale_t locale = __real_newlocale(mask, name, base);
	if (!locale || is_glibc() || locale == base) return locale; /* (a base is one of ours, changed in place.) */
	locale_t ours = calloc(1, sizeof *ours);
	if (ours) {
		memcpy(ours, locale, musl_locale_size);
		ours->__ctype_b = *__ctype_b_loc();
		ours->__ctype_tolower = *__ctype_tolower_loc();
		ours->__ctype_toupper = *__ctype_toupper_loc();
	}
	__real_freelocale(locale);
	return ours;
}

void __wrap_freelocale(locale_t locale) {
	if (is_glibc()) __real_freelocale(locale);
	else free(locale);
}

/* What start.c hid from musl, before anything else of the program can look. */
__attribute__((constructor(101))) static void restore_environment(void) {
	for (char **env = environ; gd_start_embedded && env && *env; env++)
		if (!strncmp(*env, "lD_PRELOAD=", 11) || !strncmp(*env, "lD_LIBRARY_PATH=", 16)) **env = 'L';
}

/* Where the loader says what it has loaded: both keep one, that the program's
 * DT_DEBUG points to, and only glibc's has a name. (Were this one not hidden,
 * glibc before 2.35 would keep it here, and find this copy inconsistent.) */
__attribute__((weak, visibility("hidden"))) struct r_debug _r_debug;

extern ElfW(Dyn) _DYNAMIC[] __attribute__((visibility("hidden")));

__attribute__((constructor)) static void find_debug(void) {
	for (ElfW(Dyn) *d = _DYNAMIC; d->d_tag != DT_NULL; d++)
		if (d->d_tag == DT_DEBUG && d->d_un.d_ptr) _r_debug = *(struct r_debug *)d->d_un.d_ptr;
}
