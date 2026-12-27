/* guest.c - starts the host's C library inside this program.
 *
 * A program that has a C library of its own (musl) cannot load the libraries of
 * a host that has another: they need the host's. That only comes to life the
 * way it does in any program of the host, by having the host's dynamic loader
 * start one, so this makes one up. It is never a file: it is an ELF image in
 * memory (struct image), that has no code and nothing but what a loader reads,
 *
 *   - the name of the host's C library, which the loader then loads,
 *   - imports, a table of functions that the loader fills in from there,
 *   - an export, pthread_getattr_np, which takes the place of the C library's,
 *   - thread-local storage of the size that this program has. A program's own is
 *     at a fixed distance of the thread pointer, before any library's, so that
 *     sets the place aside in every thread of the guest: a callback from one of
 *     the host's libraries runs our code with the guest's TLS, and would write
 *     its thread_locals over those of the host's C library otherwise. (It has
 *     them as they are in a new thread, not as they are in the one it is on.)
 *   - an entry point, which is guest_entry below: compiled into this program,
 *     as all of what the made up one does is.
 *
 * So nothing here is particular to a C library. For one that is not glibc or
 * musl, its loader and its name are what /bin/sh says that it uses.
 *
 * Whatever runs with the guest's TLS (all that guest_entry leads to, and
 * guest_getattr_np) must not call this program's own C library, but for what
 * uses no TLS, and so no errno: hence the system calls.
 */
#define _GNU_SOURCE
#include <elf.h>
#include <fcntl.h>
#include <limits.h>
#include <link.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/auxv.h>
#include <sys/mman.h>
#include <unistd.h>

#include "guest.h"

struct guest guest;

#if defined(__x86_64__)
#define MACHINE EM_X86_64
#define RELOC_IMPORT R_X86_64_GLOB_DAT
#define GLIBC_LOADER "/lib64/ld-linux-x86-64.so.2"
#define GLIBC_TRIPLE "x86_64-linux-gnu"
#define MUSL_LOADER "/lib/ld-musl-x86_64.so.1"
#define SYS_FUTEX 202

static long syscall4(long n, long a, long b, long c, long d) {
  long result;
  register long r10 __asm__("r10") = d;
  __asm__ volatile("syscall" : "=a"(result) : "a"(n), "D"(a), "S"(b), "d"(c), "r"(r10) : "rcx", "r11", "memory");
  return result;
}

static void *tls_register(void) {
  void *tls;
  __asm__ volatile("mov %%fs:0, %0" : "=r"(tls));
  return tls;
}

/* The loader enters a program with a function to call at exit in rdx. */
__asm__(
    ".text\n.hidden guest_entry\n.globl guest_entry\n.type guest_entry,@function\nguest_entry:\n"
    "	xor %ebp, %ebp\n"
    "	mov %rsp, %rdi\n"
    "	mov %rdx, %rsi\n"
    "	and $-16, %rsp\n"
    "	call guest_entered\n"
    "	hlt\n"
    ".size guest_entry, .-guest_entry\n");
#elif defined(__aarch64__)
#define MACHINE EM_AARCH64
#define RELOC_IMPORT R_AARCH64_GLOB_DAT
#define GLIBC_LOADER "/lib/ld-linux-aarch64.so.1"
#define GLIBC_TRIPLE "aarch64-linux-gnu"
#define MUSL_LOADER "/lib/ld-musl-aarch64.so.1"
#define SYS_FUTEX 98

static long syscall4(long n, long a, long b, long c, long d) {
  register long x8 __asm__("x8") = n;
  register long x0 __asm__("x0") = a;
  register long x1 __asm__("x1") = b;
  register long x2 __asm__("x2") = c;
  register long x3 __asm__("x3") = d;
  __asm__ volatile("svc 0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3) : "memory", "cc");
  return x0;
}

static void *tls_register(void) {
  void *tls;
  __asm__ volatile("mrs %0, tpidr_el0" : "=r"(tls));
  return tls;
}

/* The loader enters a program with a function to call at exit in x0. */
__asm__(
    ".text\n.hidden guest_entry\n.globl guest_entry\n.type guest_entry,%function\nguest_entry:\n"
    "	mov x29, #0\n"
    "	mov x30, #0\n"
    "	mov x1, x0\n"
    "	mov x0, sp\n"
    "	bl guest_entered\n"
    "	brk #0\n"
    ".size guest_entry, .-guest_entry\n");
#else
#error "unsupported architecture"
#endif

extern char guest_entry[] __attribute__((visibility("hidden")));

/* --- the made up program --------------------------------------------------- */

/* What it imports, all of it weakly: a loader ends the process over a symbol
 * that it does not find, unless that is weak, which is then NULL. */
#define IMPORTS(X)                                                             \
  X(void *, dlopen, (const char *, int))                                       \
  X(void *, dlsym, (void *, const char *))                                     \
  X(int, dlclose, (void *))                                                    \
  X(char *, dlerror, (void))                                                   \
  X(int, pthread_create, (void *, void *, void *(*)(void *), void *))          \
  X(int, pthread_attr_init, (void *))                                          \
  X(int, pthread_attr_destroy, (void *))                                       \
  X(int, pthread_attr_setstacksize, (void *, size_t))                          \
  X(int, pthread_attr_setstack, (void *, void *, size_t))                      \
  X(int, pthread_attr_setdetachstate, (void *, int))                           \
  X(uintptr_t, pthread_self, (void))                                           \
  X(int, __libc_start_main,                                                    \
    (int (*)(int, char **, char **), int, char **, void *, void *, void *, void *))

struct imports {
#define X(result, name, args) result(*name) args;
  IMPORTS(X)
#undef X
};

static const char *const import_names[] = {
#define X(result, name, args) #name,
    IMPORTS(X)
#undef X
};

enum {
  IMPORT_COUNT = sizeof import_names / sizeof *import_names,
  MAX_LIBRARIES = 3,
  EXPORT = IMPORT_COUNT + 1, /* the index of its symbol, 0 is none. */
  SYMBOL_COUNT = IMPORT_COUNT + 2,
};

struct image {
  Elf64_Ehdr header;
  Elf64_Phdr segments[6];
  Elf64_Sym symbols[SYMBOL_COUNT];
  uint32_t hash[2 + 1 + SYMBOL_COUNT];
  Elf64_Rela relocations[IMPORT_COUNT];
  Elf64_Dyn dynamic[MAX_LIBRARIES + 12];
  struct imports imports;
  char loader[PATH_MAX];
  char strings[1024 + MAX_LIBRARIES * NAME_MAX];
  size_t strings_size;
};

static struct imports *host; /* of the image. */

static char libraries[MAX_LIBRARIES][NAME_MAX]; /* that it depends on. */
static int library_count;

static size_t add_string(struct image *image, const char *text) {
  size_t at = image->strings_size, size = strlen(text) + 1;
  memcpy(image->strings + at, text, size);
  image->strings_size += size;
  return at;
}

static int guest_getattr_np(uintptr_t thread, void *attr);

static Elf64_Phdr own_tls; /* this program's PT_TLS, at its address in memory. */

static int find_own_tls(struct dl_phdr_info *info, size_t size, void *data) {
  (void)size, (void)data;
  for (int i = 0; i < info->dlpi_phnum; i++) {
    if (info->dlpi_phdr[i].p_type != PT_TLS) continue;
    own_tls = info->dlpi_phdr[i];
    own_tls.p_vaddr += info->dlpi_addr;
  }
  return 1; /* the program is the first, and libraries have theirs elsewhere. */
}

static struct image *make_image(const char *loader, long page) {
  size_t size = (sizeof(struct image) + page - 1) & -page;
  struct image *image = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (image == MAP_FAILED) return NULL;
  strcpy(image->loader, loader);
  image->strings_size = 1; /* the empty string. */

#define AT(field) offsetof(struct image, field)
  Elf64_Ehdr *h = &image->header;
  memcpy(h->e_ident, ELFMAG, SELFMAG);
  h->e_ident[EI_CLASS] = ELFCLASS64;
  h->e_ident[EI_DATA] = ELFDATA2LSB;
  h->e_ident[EI_VERSION] = EV_CURRENT;
  h->e_type = ET_DYN;
  h->e_machine = MACHINE;
  h->e_version = EV_CURRENT;
  /* Code is outside of the image: an address in it is the distance to there,
   * which is negative as often as not, and comes out right as addresses wrap. */
  h->e_entry = (uintptr_t)guest_entry - (uintptr_t)image;
  h->e_phoff = AT(segments);
  h->e_ehsize = sizeof *h;
  h->e_phentsize = sizeof(Elf64_Phdr);
  h->e_phnum = 6;

#define SEGMENT(i, type, at, size, align) \
  image->segments[i] = (Elf64_Phdr){type, PF_R | PF_W, at, at, at, size, size, align}
  SEGMENT(0, PT_PHDR, AT(segments), sizeof image->segments, 8);
  SEGMENT(1, PT_INTERP, AT(loader), strlen(loader) + 1, 1);
  SEGMENT(2, PT_LOAD, 0, size, page);
  SEGMENT(3, PT_DYNAMIC, AT(dynamic), sizeof image->dynamic, 8);
  SEGMENT(4, PT_GNU_STACK, 0, 0, 16); /* or glibc makes stacks executable. */
  image->segments[5].p_type = PT_NULL;
  if (own_tls.p_memsz) {
    image->segments[5] = own_tls;
    image->segments[5].p_vaddr = image->segments[5].p_paddr = own_tls.p_vaddr - (uintptr_t)image;
  }

  for (int i = 0; i < IMPORT_COUNT; i++) {
    image->symbols[i + 1].st_name = add_string(image, import_names[i]);
    image->symbols[i + 1].st_info = ELF64_ST_INFO(STB_WEAK, STT_FUNC);
    image->relocations[i].r_offset = AT(imports) + i * sizeof(void *);
    image->relocations[i].r_info = ELF64_R_INFO((uint64_t)(i + 1), RELOC_IMPORT);
  }
  Elf64_Sym *export = &image->symbols[EXPORT];
  export->st_name = add_string(image, "pthread_getattr_np");
  export->st_info = ELF64_ST_INFO(STB_GLOBAL, STT_FUNC);
  export->st_shndx = 1; /* any that is defined, and not SHN_ABS. */
  export->st_value = (uintptr_t)guest_getattr_np - (uintptr_t)image;
  export->st_size = 1;
  /* one bucket, with the one symbol that can be looked up. */
  image->hash[0] = 1;
  image->hash[1] = SYMBOL_COUNT;
  image->hash[2] = EXPORT;

  Elf64_Dyn *d = image->dynamic;
  for (int i = 0; i < library_count; i++)
    *d++ = (Elf64_Dyn){DT_NEEDED, {add_string(image, libraries[i])}};
  *d++ = (Elf64_Dyn){DT_HASH, {AT(hash)}};
  *d++ = (Elf64_Dyn){DT_STRTAB, {AT(strings)}};
  *d++ = (Elf64_Dyn){DT_SYMTAB, {AT(symbols)}};
  *d++ = (Elf64_Dyn){DT_STRSZ, {image->strings_size}};
  *d++ = (Elf64_Dyn){DT_SYMENT, {sizeof(Elf64_Sym)}};
  *d++ = (Elf64_Dyn){DT_RELA, {AT(relocations)}};
  *d++ = (Elf64_Dyn){DT_RELASZ, {sizeof image->relocations}};
  *d++ = (Elf64_Dyn){DT_RELAENT, {sizeof(Elf64_Rela)}};
  *d++ = (Elf64_Dyn){DT_FLAGS, {DF_BIND_NOW}};
  *d++ = (Elf64_Dyn){DT_DEBUG, {0}};
  *d++ = (Elf64_Dyn){DT_NULL, {0}};
#undef AT
  return image;
}

/* --- what it does, with the guest's TLS ------------------------------------ */

static void (*when_ready)(void);
static int parked; /* counts the threads that have said what their TLS is. */
static void *new_tls;
static int (*real_getattr_np)(uintptr_t, void *);

static void wait_while(int *word, int value) {
  while (__atomic_load_n(word, __ATOMIC_ACQUIRE) == value)
    syscall4(SYS_FUTEX, (long)word, 128 /* FUTEX_WAIT_PRIVATE */, value, 0);
}

static void *parked_thread(void *tls) {
  static int never;
  *(void **)tls = tls_register();
  __atomic_fetch_add(&parked, 1, __ATOMIC_ACQ_REL);
  syscall4(SYS_FUTEX, (long)&parked, 129 /* FUTEX_WAKE_PRIVATE */, INT_MAX, 0);
  for (;;) wait_while(&never, 0);
}

/* park_thread starts a thread that puts its TLS in *tls and does nothing else.
 * Its stack is for the C library to start it on, which takes more of it on some
 * CPUs and systems than on others, and puts the thread's TLS on it too; what is
 * not used of it is not allocated. */
static bool park_thread(void **tls) {
  /* larger than that of any C library, which are all of about 64 bytes. */
  union { char bytes[512]; long double align; } attr;
  uintptr_t thread[8];
  int before = __atomic_load_n(&parked, __ATOMIC_ACQUIRE);
  *tls = NULL;
  if (host->pthread_attr_init(&attr) != 0) return false;
  host->pthread_attr_setstacksize(&attr, ((256 << 10) + own_tls.p_memsz + 65535) & ~(size_t)65535);
  host->pthread_attr_setdetachstate(&attr, 1 /* PTHREAD_CREATE_DETACHED */);
  int failed = host->pthread_create(thread, &attr, parked_thread, tls);
  host->pthread_attr_destroy(&attr);
  if (failed) return false;
  wait_while(&parked, before);
  return true;
}

void *guest_new_tls(void) { return park_thread(&new_tls) ? new_tls : NULL; }

/* Where the stacks of the threads that borrow a TLS are, by that TLS. Entries
 * are only added. */
#define STACK_COUNT 1024
static struct {
  void *tls, *addr;
  size_t size;
} stacks[STACK_COUNT];

static unsigned stack_index(void *tls) { return (unsigned)(((uintptr_t)tls >> 4) * 2654435761u) % STACK_COUNT; }

void guest_set_stack(void *tls, void *addr, size_t size) {
  /* Only the thread that borrows tls looks for it, so between claiming an entry
   * and filling it in nobody reads it. */
  for (unsigned i = 0, at = stack_index(tls); i < STACK_COUNT; i++, at = (at + 1) % STACK_COUNT) {
    void *none = NULL;
    if (!__atomic_compare_exchange_n(&stacks[at].tls, &none, tls, false, __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE)) {
      if (none == tls) return;
      continue;
    }
    stacks[at].addr = addr;
    stacks[at].size = size;
    return;
  }
}

/* guest_getattr_np is pthread_getattr_np to every library of the host. Without
 * it a thread that borrows a TLS is told of the parked thread's stack, and a
 * library that scans or clears its own (JavaScriptCore's garbage collector)
 * runs off the end of the real one. */
static int guest_getattr_np(uintptr_t thread, void *attr) {
  if (!real_getattr_np) return 38; /* ENOSYS */
  int result = real_getattr_np(thread, attr);
  if (result != 0 || !host->pthread_self || thread != host->pthread_self()) return result;
  void *tls = tls_register();
  for (unsigned i = 0, at = stack_index(tls); i < STACK_COUNT; i++, at = (at + 1) % STACK_COUNT) {
    void *found = __atomic_load_n(&stacks[at].tls, __ATOMIC_ACQUIRE);
    if (!found) break;
    if (found != tls) continue;
    if (stacks[at].addr) host->pthread_attr_setstack(attr, stacks[at].addr, stacks[at].size);
    break;
  }
  return result;
}

/* guest_main is the made up program's main. */
static int guest_main(int argc, char **argv, char **envp) {
  (void)argc, (void)argv, (void)envp;
  if (host->dlopen && host->dlsym && host->dlclose && host->dlerror) {
    guest.open = host->dlopen;
    guest.sym = host->dlsym;
    guest.close = host->dlclose;
    guest.error = host->dlerror;
    /* (RTLD_NEXT is for code that the loader knows, which this is not.) */
    for (int i = 0; i < library_count && !real_getattr_np; i++) {
      void *library = host->dlopen(libraries[i], 1 /* RTLD_LAZY */);
      if (library) *(void **)&real_getattr_np = host->dlsym(library, "pthread_getattr_np");
    }
  }
  guest.tls[0] = tls_register();
  /* A thread that cannot be had now (RLIMIT_NPROC, in a container) is asked
   * for again when it is needed. */
  if (host->pthread_create && host->pthread_attr_init && host->pthread_attr_destroy &&
      host->pthread_attr_setstacksize && host->pthread_attr_setdetachstate && host->pthread_attr_setstack)
    for (int i = 1; i < GUEST_POOL_SIZE; i++)
      if (!park_thread(&guest.tls[i])) break;
  when_ready();
  return 127;
}

/* guest_entered has the C library set itself up as it does for a program that
 * was compiled for it. One that has no __libc_start_main has done so by now. */
__attribute__((used, visibility("hidden"), noreturn)) void guest_entered(long *stack, void *at_exit) {
  int argc = (int)stack[0];
  char **argv = (char **)(stack + 1);
  if (host->__libc_start_main) host->__libc_start_main(guest_main, argc, argv, NULL, NULL, at_exit, stack);
  guest_main(argc, argv, argv + argc + 1);
  for (;;) syscall4(
#if defined(__x86_64__)
      231,
#else
      94,
#endif
      127, 0, 0, 0); /* exit_group */
}

/* --- finding and mapping the host's loader --------------------------------- */

struct elf {
  int fd;
  Elf64_Ehdr header;
  Elf64_Phdr segments[32];
};

static bool open_elf(struct elf *elf, const char *path) {
  elf->fd = open(path, O_RDONLY | O_CLOEXEC);
  if (elf->fd < 0) return false;
  Elf64_Ehdr *h = &elf->header;
  if (pread(elf->fd, h, sizeof *h, 0) == sizeof *h && !memcmp(h->e_ident, ELFMAG, SELFMAG) &&
      h->e_ident[EI_CLASS] == ELFCLASS64 && h->e_machine == MACHINE && h->e_phentsize == sizeof(Elf64_Phdr) &&
      h->e_phnum <= sizeof elf->segments / sizeof *elf->segments) {
    ssize_t size = h->e_phnum * sizeof(Elf64_Phdr);
    if (pread(elf->fd, elf->segments, size, h->e_phoff) == size) return true;
  }
  close(elf->fd);
  return false;
}

/* read_text reads a string of up to size bytes, its end included. */
static bool read_text(int fd, char *into, size_t size, off_t offset) {
  ssize_t n = pread(fd, into, size, offset);
  return n > 0 && memchr(into, 0, n);
}

/* read_shell finds out which loader and C library /bin/sh uses. */
static bool read_shell(char loader[PATH_MAX], char libc[NAME_MAX]) {
  struct elf sh;
  *loader = *libc = 0;
  if (!open_elf(&sh, "/bin/sh")) return false;
  Elf64_Dyn dynamic[128] = {0};
  for (int i = 0; i < sh.header.e_phnum; i++) {
    Elf64_Phdr *p = &sh.segments[i];
    if (p->p_type == PT_INTERP && !read_text(sh.fd, loader, PATH_MAX, p->p_offset)) *loader = 0;
    if (p->p_type == PT_DYNAMIC && p->p_filesz < sizeof dynamic &&
        pread(sh.fd, dynamic, p->p_filesz, p->p_offset) != (ssize_t)p->p_filesz) memset(dynamic, 0, sizeof dynamic);
  }
  off_t strings = -1;
  for (Elf64_Dyn *d = dynamic; d->d_tag != DT_NULL; d++) {
    if (d->d_tag != DT_STRTAB) continue;
    for (int i = 0; i < sh.header.e_phnum; i++) {
      Elf64_Phdr *p = &sh.segments[i];
      if (p->p_type == PT_LOAD && d->d_un.d_ptr >= p->p_vaddr && d->d_un.d_ptr - p->p_vaddr < p->p_filesz)
        strings = d->d_un.d_ptr - p->p_vaddr + p->p_offset;
    }
  }
  for (Elf64_Dyn *d = dynamic; strings >= 0 && d->d_tag != DT_NULL; d++) {
    char name[NAME_MAX];
    if (d->d_tag == DT_NEEDED && read_text(sh.fd, name, sizeof name, strings + d->d_un.d_val) && !strncmp(name, "libc.", 5))
      strcpy(libc, name);
  }
  close(sh.fd);
  return *loader == '/';
}

static const char *base_name(const char *path) {
  const char *slash = strrchr(path, '/');
  return slash ? slash + 1 : path;
}

/* has_library reports whether the loader is going to find the library: a real
 * loader has its C library beside it. */
static bool has_library(const char *loader, const char *name) {
  char path[PATH_MAX + NAME_MAX];
  if (realpath(loader, path)) {
    strcpy((char *)base_name(path), name);
    if (access(path, F_OK) == 0) return true;
  }
  static const char *const directories[] = {
      "/lib/" GLIBC_TRIPLE, "/usr/lib/" GLIBC_TRIPLE, "/lib64", "/usr/lib64", "/lib", "/usr/lib",
  };
  for (size_t i = 0; i < sizeof directories / sizeof *directories; i++) {
    snprintf(path, sizeof path, "%s/%s", directories[i], name);
    if (access(path, F_OK) == 0) return true;
  }
  return false;
}

/* find_loader chooses the host's loader, and which libraries to have it load:
 * only ones that are there, as it ends the process over one that is not. */
static const char *find_loader(char loader[PATH_MAX]) {
  char libc[NAME_MAX];
  bool shell = read_shell(loader, libc);
  /* nix-ld (NixOS's own way to run programs that were built elsewhere) is a
   * loader at the usual path, that hands over to the real one and has it look
   * in NIX_LD_LIBRARY_PATH, without which that finds no libraries. */
  bool nix = getenv("NIX_LD_LIBRARY_PATH") && access(GLIBC_LOADER, F_OK) == 0;
  const char *asked = secure_getenv("GRAPHICS_GD_GUEST_LOADER"); /* for testing. */
  if (asked && *asked == '/' && strlen(asked) < PATH_MAX) {
    strcpy(loader, asked);
  } else if (nix || !shell || access(loader, F_OK) != 0) {
    if (access(GLIBC_LOADER, F_OK) == 0) strcpy(loader, GLIBC_LOADER);
    else if (access(MUSL_LOADER, F_OK) == 0) strcpy(loader, MUSL_LOADER);
    else return "dlopen: this system has no dynamic loader";
  }
  const char *name = base_name(loader);
  /* Android's libraries keep a stack of return addresses in x18, which nothing
   * of ours leaves alone. */
  if (!strncmp(name, "linker", 6)) return "dlopen: Android's libraries cannot be loaded yet";
  library_count = 0;
  if (!strncmp(name, "ld-musl", 7)) {
    strcpy(libraries[library_count++], "libc.so"); /* what it calls itself. */
    return NULL;
  }
  if (!strncmp(name, "ld-linux", 8)) strcpy(libc, "libc.so.6");
  if (!*libc) return "dlopen: cannot tell which C library this system has";
  if (!nix && !has_library(loader, libc)) return "dlopen: this system's C library is not where its loader would find it";
  strcpy(libraries[library_count++], libc);
  /* dlopen and pthread_create were not always in the C library itself. Where
   * they are the others are left out or empty. */
  const char *version = strcmp(libc, "libc.so.6") ? strstr(libc, ".so") : NULL;
  char other[NAME_MAX + 16];
  snprintf(other, sizeof other, "libdl%s", version ? version : ".so.2");
  if (has_library(loader, other)) strcpy(libraries[library_count++], other);
  snprintf(other, sizeof other, "libpthread%s", version ? version : ".so.0");
  if (has_library(loader, other)) strcpy(libraries[library_count++], other);
  return NULL;
}

static int protection(unsigned flags) {
  return (flags & PF_R ? PROT_READ : 0) | (flags & PF_W ? PROT_WRITE : 0) | (flags & PF_X ? PROT_EXEC : 0);
}

/* map_elf maps the segments of elf and returns where, or NULL. */
static char *map_elf(struct elf *elf, long page) {
  uintptr_t low = UINTPTR_MAX, high = 0;
  for (int i = 0; i < elf->header.e_phnum; i++) {
    Elf64_Phdr *p = &elf->segments[i];
    if (p->p_type != PT_LOAD) continue;
    if (p->p_vaddr < low) low = p->p_vaddr;
    if (p->p_vaddr + p->p_memsz > high) high = p->p_vaddr + p->p_memsz;
  }
  if (elf->header.e_type != ET_DYN || low >= high) return NULL;
  low &= -page;
  high = (high + page - 1) & -page;
  char *map = mmap(NULL, high - low, PROT_NONE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (map == MAP_FAILED) return NULL;
  char *base = map - low;
  for (int i = 0; i < elf->header.e_phnum; i++) {
    Elf64_Phdr *p = &elf->segments[i];
    if (p->p_type != PT_LOAD) continue;
    int prot = protection(p->p_flags);
    char *start = base + (p->p_vaddr & -page), *file_end = base + p->p_vaddr + p->p_filesz;
    char *file_pages = (char *)(((uintptr_t)file_end + page - 1) & -page);
    char *end = (char *)(((uintptr_t)base + p->p_vaddr + p->p_memsz + page - 1) & -page);
    if (!p->p_filesz) {
      file_pages = start;
    } else {
      if (mmap(start, file_pages - start, prot, MAP_PRIVATE | MAP_FIXED, elf->fd, p->p_offset & -page) == MAP_FAILED) goto failed;
      if (prot & PROT_WRITE) memset(file_end, 0, file_pages - file_end);
    }
    if (end > file_pages && mprotect(file_pages, end - file_pages, prot) != 0) goto failed;
  }
  return base;
failed:
  munmap(map, high - low);
  return NULL;
}

const char *guest_start(void (*ready)(void)) {
  static char loader[PATH_MAX], self[PATH_MAX];
  const char *problem = find_loader(loader);
  if (problem) return problem;

  long page = sysconf(_SC_PAGESIZE);
  if (page <= 0) page = 4096;
  struct elf elf;
  if (!open_elf(&elf, loader)) return "dlopen: cannot read this system's dynamic loader";
  char *base = map_elf(&elf, page);
  close(elf.fd);
  if (!base) return "dlopen: cannot map this system's dynamic loader";
  dl_iterate_phdr(find_own_tls, NULL);
  struct image *image = make_image(loader, page);
  const size_t stack_size = 256 << 10;
  char *stack = mmap(NULL, stack_size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (!image || stack == MAP_FAILED) return "dlopen: out of memory";
  host = &image->imports;
  when_ready = ready;

  ssize_t length = readlink("/proc/self/exe", self, sizeof self - 1);
  if (length <= 0) strcpy(self, "graphics.gd");

  /* The stack is as the kernel makes it for a program: argc, argv, NULL, envp,
   * NULL and the auxiliary vector. It has room for all but an environment that
   * would not fit the stack, which is cut short. */
  size_t count = 0, most = (stack_size / 2) / sizeof(long);
  while (environ && environ[count] && count < most) count++;
  long *top = (long *)(stack + stack_size), *at = top - (count + 64);
  at = (long *)((uintptr_t)at & -16);
  long *sp = at;
  *at++ = 1;
  *at++ = (long)self;
  *at++ = 0;
  for (size_t i = 0; i < count; i++) {
    /* not the ones that have the loader load libraries of its own choosing: one
     * that is made for a whole process of the host's (Steam's overlay, which
     * takes the place of dlsym and of GL's and X11's functions) faults in this
     * one, where the host is a guest. */
    if (!strncmp(environ[i], "LD_PRELOAD=", 11) || !strncmp(environ[i], "LD_AUDIT=", 9)) continue;
    *at++ = (long)environ[i];
  }
  *at++ = 0;
#define AUX(key, value) (*at++ = (key), *at++ = (long)(value))
  AUX(AT_PHDR, image->segments);
  AUX(AT_PHENT, sizeof(Elf64_Phdr));
  AUX(AT_PHNUM, image->header.e_phnum);
  AUX(AT_ENTRY, guest_entry);
  AUX(AT_BASE, base);
  AUX(AT_FLAGS, 0);
  AUX(AT_PAGESZ, page);
  AUX(AT_UID, getuid());
  AUX(AT_EUID, geteuid());
  AUX(AT_GID, getgid());
  AUX(AT_EGID, getegid());
  AUX(AT_CLKTCK, 100);
  AUX(AT_SECURE, 0);
  /* what C libraries derive stack canaries from, and must have. */
  static char random[16] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
  AUX(AT_RANDOM, getauxval(AT_RANDOM) ? getauxval(AT_RANDOM) : (unsigned long)random);
  /* and what the kernel says of itself and the CPU, where it does. */
  static const int same[] = {33 /* AT_SYSINFO_EHDR */, 16 /* AT_HWCAP */, 26 /* AT_HWCAP2 */,
                             15 /* AT_PLATFORM */, 31 /* AT_EXECFN */, 51 /* AT_MINSIGSTKSZ */};
  for (size_t i = 0; i < sizeof same / sizeof *same; i++)
    if (getauxval(same[i])) AUX(same[i], getauxval(same[i]));
  AUX(AT_NULL, 0);
#undef AUX

  char *entry = base + elf.header.e_entry;
#if defined(__x86_64__)
  __asm__ volatile("mov %0, %%rsp\n\txor %%edx, %%edx\n\txor %%ebp, %%ebp\n\tjmp *%1" : : "r"(sp), "r"(entry) : "rdx", "memory");
#else
  register char *x16 __asm__("x16") = entry;
  __asm__ volatile("mov sp, %0\n\tmov x0, #0\n\tbr %1" : : "r"(sp), "r"(x16) : "x0", "memory");
#endif
  __builtin_unreachable();
}
