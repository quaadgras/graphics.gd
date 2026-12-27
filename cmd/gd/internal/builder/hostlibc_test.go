package builder

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

func TestLinuxLibc(t *testing.T) {
	for goarch, target := range map[string]string{
		"amd64": "x86_64-linux-gnu.2.17",
		"arm64": "aarch64-linux-gnu.2.17",
	} {
		libc, err := linuxLibcFor(goarch)
		if err != nil {
			t.Fatal(err)
		}
		if libc.target != target || libc.engine != "glibc" {
			t.Errorf("%s: got %+v", goarch, libc)
		}
	}
	if _, err := linuxLibcFor("386"); err == nil {
		t.Error("386 was accepted")
	}
}

// TestEmbeddedLibc checks that the musl along with a Linux program is
// one that start.c can map: a loader (which depends on nothing) for the
// architecture that it is named after.
func TestEmbeddedLibc(t *testing.T) {
	for name, machine := range map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64} {
		file, err := os.Open("bundled/hostlibc/libc." + name + ".so")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		libc, err := elf.NewFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if libc.Machine != machine || libc.Type != elf.ET_DYN || libc.Entry == 0 {
			t.Errorf("libc.%s.so is a %v %v with entry %#x", name, libc.Machine, libc.Type, libc.Entry)
		}
		if needs, err := libc.ImportedLibraries(); err != nil || len(needs) > 0 {
			t.Errorf("libc.%s.so depends on %v (%v)", name, needs, err)
		}
		symbols, err := libc.DynamicSymbols()
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"__libc_start_main", "dlopen", "pthread_create", "memcpy", "strlen", "sin"} {
			if !slices.ContainsFunc(symbols, func(s elf.Symbol) bool { return s.Name == want }) {
				t.Errorf("libc.%s.so has no %s", name, want)
			}
		}
	}
}

// TestHostLibcProgram builds a program that starts with start.c and runs it on
// the host's libc and on the one that it has along, beside which it then has to
// start the host's (startup/internal/dlopen) to load one of the host's libraries.
func TestHostLibcProgram(t *testing.T) {
	zig := filepath.Join(gdpaths.Bin, "zig")
	if _, err := os.Stat(zig); err != nil || runtime.GOOS != "linux" {
		t.Skip("needs linux, and the zig that gd installs")
	}
	libc, err := linuxLibcFor(runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	link, err := libc.link()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source, program := filepath.Join(dir, "main.c"), filepath.Join(dir, "program")
	if err := os.WriteFile(source, []byte(`
#define _GNU_SOURCE
#include <dlfcn.h>
#include <errno.h>
#include <execinfo.h>
#include <link.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/stat.h>
static __thread int local = 40;
static int (*host_strcmp)(const char *, const char *);
static void *(*host_malloc)(size_t);
static void (*host_free)(void *), (*host_qsort)(void *, size_t, size_t, int (*)(const void *, const void *));
/* a callback, which writes a thread_local of the program's. */
static __thread char scratch[4096];
static int compare(const void *a, const void *b) {
	for (int i = 0; i < sizeof scratch; i++) scratch[i]++;
	return *(const int *)a - *(const int *)b;
}
/* callbacks that need this thread to be known to this program's libc. The library
 * calls them from the thread that asks for it and from one of its own. */
static pthread_mutex_t mutex;
static pthread_t caller;
static int elsewhere(void *data) {
	int before = errno; /* the library's own, if they have a libc in common. */
	int bad = pthread_mutex_lock(&mutex) || pthread_mutex_lock(&mutex);
	errno = 7, scratch[0]++;
	(*(int *)data)++;
	bad |= pthread_mutex_unlock(&mutex) || pthread_mutex_unlock(&mutex) || errno != 7;
	errno = before;
	return bad;
}
static int here(void *data) { return elsewhere(data) || !pthread_equal(caller, pthread_self()) || local != 40; }
static void *borrow(void *arg) {
	for (int i = 0; i < 100; i++) {
		int numbers[] = {3, 1, 2, 5, 4};
		void *mine = malloc(5000), *theirs = host_malloc(5000 + i * 1000);
		host_qsort(numbers, 5, sizeof *numbers, compare);
		if (!mine || !theirs || numbers[0] != 1 || numbers[4] != 5 || host_strcmp("a", "a")) return 0;
		host_free(theirs);
		free(mine);
	}
	return arg;
}
static void *thread(void *arg) { local++; errno = 7; return (void *)(long)local; }
int main(int argc, char **argv) {
	pthread_t id;
	void *result;
	void *addresses[8];
	struct stat info;
	if (backtrace(addresses, 8) < 1 || !_r_debug.r_map || stat64("/", (void *)&info)) return 2;
	errno = 0;
	if (pthread_create(&id, 0, thread, 0) || pthread_join(id, &result) || errno) return 1;
	void *libc = dlopen("libc.so.6", RTLD_NOW);
	if (!libc && !(libc = dlopen("libc.so", RTLD_NOW))) return puts(dlerror()), 3;
	host_strcmp = dlsym(libc, "strcmp"), host_malloc = dlsym(libc, "malloc");
	host_free = dlsym(libc, "free"), host_qsort = dlsym(libc, "qsort");
	if (dlopen("libmissing.so", RTLD_NOW) || !dlerror()) return 4;
	pthread_t ids[100]; /* more than the host's libc has ready. */
	for (int i = 0; i < 100; i++) if (pthread_create(&ids[i], 0, borrow, &local)) return 5;
	for (int i = 0; i < 100; i++) if (pthread_join(ids[i], &result) || !result) return 6;
	if (pthread_create(&id, 0, thread, 0) || pthread_join(id, &result)) return 7;
	pthread_mutexattr_t attr;
	pthread_mutexattr_init(&attr);
	pthread_mutexattr_settype(&attr, PTHREAD_MUTEX_RECURSIVE);
	pthread_mutex_init(&mutex, &attr);
	void *library = dlopen(getenv("GD_TEST_LIBRARY"), RTLD_NOW);
	if (!library) return puts(dlerror()), 8;
	int (*call)(int (*)(void *), void *) = dlsym(library, "pa_test_call");
	int (*call_from_threads)(int (*)(void *), void *) = dlsym(library, "pa_test_call_from_threads");
	int calls = 0;
	caller = pthread_self();
	if (call(here, &calls) || calls != 1) return 9;
	if (call_from_threads(elsewhere, &calls) || calls != 1601) return 10;
	if (call(here, &calls) || calls != 1602) return 11;
	const char *(*version)(void) = (const char *(*)(void))dlsym(RTLD_DEFAULT, "gnu_get_libc_version");
	printf("%s %d %s %s %ld\n", version ? "glibc" : "musl", argc, argv[1], getenv("GD_TEST_HOSTLIBC"), (long)result);
	return 0;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append(append([]string{"cc", "-target", libc.target}, link...), source, "-o", program, "-fno-stack-protector")
	for _, name := range []string{"dlopen.c", "guest.c", "callbacks.c", "foreign_tramp.S"} {
		args = append(args, filepath.Join("..", "..", "..", "..", "startup", "internal", "dlopen", name))
	}
	if out, err := exec.Command(zig, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// a library of the host's, by the name of which it takes callbacks (callbacks.c).
	library := filepath.Join(dir, "library.so")
	if err := os.WriteFile(library+".c", []byte(`
#include <errno.h>
#include <pthread.h>
struct work { int (*callback)(void *); void *data; };
static void *run(void *arg) {
	struct work *work = arg;
	long bad = 0;
	for (int i = 0; i < 100; i++) {
		errno = 3;
		bad += work->callback(work->data) || errno != 3;
	}
	return (void *)bad;
}
int pa_test_call(int (*callback)(void *), void *data) { errno = 3; return callback(data) || errno != 3; }
int pa_test_call_from_threads(int (*callback)(void *), void *data) {
	struct work work = {callback, data};
	long bad = 0;
	for (int round = 0; round < 2; round++) {
		pthread_t threads[8];
		void *result;
		for (int i = 0; i < 8; i++) if (pthread_create(&threads[i], 0, run, &work)) return 1;
		for (int i = 0; i < 8; i++) pthread_join(threads[i], &result), bad += (long)result;
	}
	return bad != 0;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(zig, "cc", "-target", libc.target, "-shared", "-fPIC", library+".c", "-o", library).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if missing, err := libc.missingFromMusl(program); err != nil || len(missing) > 0 {
		t.Errorf("the program needs %v of glibc (%v)", missing, err)
	}
	for _, loader := range []string{"", "embedded"} {
		cmd := exec.Command(program, "argument")
		cmd.Env = append(os.Environ(), "GD_TEST_HOSTLIBC=environment", "GD_TEST_LIBRARY="+library, "GRAPHICS_GD_LOADER="+loader)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("loader %q: %v: %s", loader, err, out)
			continue
		}
		if name, rest, _ := strings.Cut(string(out), " "); rest != "2 argument environment 41\n" || (loader == "embedded" && name != "musl") {
			t.Errorf("loader %q: %s", loader, out)
		}
	}
}

func TestMissingFromMusl(t *testing.T) {
	zig := filepath.Join(gdpaths.Bin, "zig")
	if _, err := os.Stat(zig); err != nil {
		t.Skip("needs the zig that gd installs")
	}
	dir := t.TempDir()
	source, program := filepath.Join(dir, "main.c"), filepath.Join(dir, "program")
	if err := os.WriteFile(source, []byte("#include <malloc.h>\n#include <stdio.h>\nint main() { return malloc_trim(0) + (fopen64(\"/\", \"r\") != 0); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(zig, "cc", "-target", "x86_64-linux-gnu."+hostGlibc, "-D_GNU_SOURCE", source, "-o", program).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	missing, err := linuxLibc{goarch: "amd64"}.missingFromMusl(program)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(missing, []string{"malloc_trim"}) {
		t.Errorf("got %v, want [malloc_trim]", missing)
	}
}

// libc++ takes the C locale's tables from inside of glibc's locale_t (as every
// stream that reads a number does), see compat.c.
func TestHostLibcStreams(t *testing.T) {
	zig := filepath.Join(gdpaths.Bin, "zig")
	if _, err := os.Stat(zig); err != nil || runtime.GOOS != "linux" {
		t.Skip("needs linux, and the zig that gd installs")
	}
	libc, err := linuxLibcFor(runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	link, err := libc.link()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source, program := filepath.Join(dir, "main.cpp"), filepath.Join(dir, "program")
	if err := os.WriteFile(source, []byte(`
#include <cctype>
#include <cstdlib>
#include <execinfo.h>
#include <iostream>
#include <link.h>
#include <locale>
#include <locale.h>
#include <sstream>
extern "C" {
void *gd_foreign_dlopen(const char *, int) { return 0; }
void *gd_foreign_dlsym(void *, const char *) { return 0; }
int gd_foreign_dlclose(void *) { return 0; }
char *gd_foreign_dlerror(void) { return 0; }
}
int main() {
	void *addresses[8];
	if (backtrace(addresses, 8) < 1 || !backtrace_symbols || !_r_debug.r_map) return 4;
	double number = 0;
	std::string word;
	std::istringstream stream("  0.25\t Word");
	stream.imbue(std::locale::classic());
	stream >> number >> word;
	locale_t c = newlocale(LC_ALL_MASK, "C", 0);
	for (int i = 0; i < 256; i++)
		if (c->__ctype_b[i] != (*__ctype_b_loc())[i] || (i < 128 && (c->__ctype_tolower[i] != tolower(i) || c->__ctype_toupper[i] != toupper(i)))) return 2;
	locale_t before = uselocale(c);
	c = newlocale(LC_NUMERIC_MASK, "C", c);
	uselocale(before);
	if (!c || !isalpha_l('a', c)) return 3;
	freelocale(c);
	const char *preload = getenv("LD_PRELOAD"), *want = getenv("GD_TEST_PRELOAD");
	if (want && (!preload || std::string(preload) != want)) return 5;
	std::cout << number << " " << word << std::endl;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append(append([]string{"c++", "-target", libc.target}, link...), source, "-o", program)
	if out, err := exec.Command(zig, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// What the program has in place of glibc's own must not be seen by glibc:
	// before 2.35 its loader aborts if there is another _r_debug.
	file, err := elf.Open(program)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	symbols, err := file.DynamicSymbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		if symbol.Section != elf.SHN_UNDEF {
			t.Errorf("the program exports %v", symbol.Name)
		}
	}
	// A library for the host's libc, that musl cannot load.
	preload := filepath.Join(dir, "preload.so")
	if err := os.WriteFile(preload+".c", []byte("int gd_missing(void); int (*missing)(void) = gd_missing;"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(zig, "cc", "-target", libc.target, "-shared", "-fPIC", "-Wl,-z,undefs", preload+".c", "-o", preload).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, loader := range []string{"", "embedded"} {
		cmd := exec.Command(program)
		cmd.Env = append(os.Environ(), "GRAPHICS_GD_LOADER="+loader)
		if loader == "embedded" {
			cmd.Env = append(cmd.Env, "LD_PRELOAD="+preload, "GD_TEST_PRELOAD="+preload)
		}
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "0.25 Word\n" {
			t.Errorf("with loader %q: %v, %q", loader, err, out)
		}
	}
}
