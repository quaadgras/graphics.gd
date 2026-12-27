/* dlopen.c - Cosmopolitan-style dlopen port for programs with a musl of their own
 *
 * Supports loading both musl-built and glibc-built shared libraries on Linux.
 * Such a program cannot load the host's libraries directly, as they need the
 * host's C library, so that is started in-process (see guest.c), which hands us
 * its real dlopen/dlsym and a set of its TLS blocks. Every call into a foreign
 * library then switches the CPU TLS register (%fs / tpidr_el0) to one of those
 * for the duration of the call (see foreign_tramp.S).
 *
 * A program normally runs on the host's C library and has no need of this, it
 * does when it runs on the musl that it has along, on a host with a C library
 * that is neither glibc nor musl: gd links the program's calls of dlopen to
 * where that is decided, which is compat.c in cmd/gd.
 *
 * glibc, where the comments below say so, is any C library of the host.
 */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <errno.h>
#include <pthread.h>
#include <setjmp.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

#include "callbacks.h"
#include "guest.h"

#define dlopen gd_foreign_dlopen
#define dlsym gd_foreign_dlsym
#define dlclose gd_foreign_dlclose
#define dlerror gd_foreign_dlerror

/* Uncomment to enable TLS debug tracing */
//#define DLOPEN_DEBUG 0

#define WRITE32LE(p, v) do { \
  uint8_t *_p = (uint8_t *)(p); \
  uint32_t _v = (v); \
  _p[0] = _v; _p[1] = _v >> 8; _p[2] = _v >> 16; _p[3] = _v >> 24; \
} while (0)

#define WRITE64LE(p, v) do { \
  uint8_t *_p = (uint8_t *)(p); \
  uint64_t _v = (v); \
  _p[0] = _v; _p[1] = _v >> 8; _p[2] = _v >> 16; _p[3] = _v >> 24; \
  _p[4] = _v >> 32; _p[5] = _v >> 40; _p[6] = _v >> 48; _p[7] = _v >> 56; \
} while (0)

static _Thread_local char dlerror_buf[128];

/* Shared state, for once the host's C library has started (foreign_ready). */
struct {
  void *native_tls;        /* main thread's musl TLS */
  bool is_supported;
  jmp_buf jb;
  atomic_int next_slot;    /* of guest.tls */
} __foreign;

/* Tell the guest where the calling thread's stack really is, so that a foreign
 * library asking pthread_getattr_np about the thread holding `ftls` (which
 * describes a parked thread) gets this thread's stack instead. Runs on
 * the thread's native TLS, the first time it makes a foreign call. */
static void record_stack(void *ftls) {
  pthread_attr_t a;
  void *addr;
  size_t size;
  if (pthread_getattr_np(pthread_self(), &a) != 0) return;
  int rc = pthread_attr_getstack(&a, &addr, &size);
  pthread_attr_destroy(&a);
  if (rc != 0) return;
  guest_set_stack(ftls, addr, size);
}

/* --- async-signal blocking around the TLS-switched window --------------------
 *
 * While the CPU TLS register points at a glibc TLS block, no Go signal handler
 * may run: every Go handler reads the current goroutine `g` from %fs/tpidr-
 * relative TLS and would dereference garbage. The trampoline (foreign_tramp.S)
 * blocks signals itself on the hot path; the cold C entry points below use these
 * helpers. We block all catchable signals EXCEPT the synchronous faults
 * (SIGSEGV/SIGBUS/SIGFPE/SIGILL/SIGTRAP/SIGABRT) so a genuine fault inside a
 * foreign library still terminates promptly instead of being deferred. */
static void block_foreign_signals(sigset_t *old) {
  sigset_t s;
  sigfillset(&s);
  sigdelset(&s, SIGSEGV);
  sigdelset(&s, SIGBUS);
  sigdelset(&s, SIGFPE);
  sigdelset(&s, SIGILL);
  sigdelset(&s, SIGTRAP);
  sigdelset(&s, SIGABRT);
  pthread_sigmask(SIG_BLOCK, &s, old);
}
static void restore_signals(const sigset_t *old) {
  pthread_sigmask(SIG_SETMASK, old, NULL);
}

/* Map a CPU TLS pointer -> this thread's assigned glibc TLS pointer.
 *
 * Keyed by the value of the CPU TLS register (%fs / tpidr_el0), which the
 * trampoline already reads on entry and passes in -- so the lookup needs no
 * syscall (the previous design did a gettid() per foreign call). It is correct
 * regardless of which TLS is active: an OUTER call enters on the thread's native
 * (musl) TLS, a NESTED call (foreign lib -> callback -> wrapped fn) enters on the
 * thread's foreign (glibc) TLS, so we insert BOTH `native -> foreign` and
 * `foreign -> foreign`; either key resolves to the same foreign TLS. Both also
 * have the native one, for callbacks (get_thread_native_tls).
 *
 * Each thread only ever reads its own two entries (no other thread looks up its
 * unique TLS pointers), so `ftls` needs no cross-thread synchronisation -- only
 * the `key` CAS is atomic. Threads beyond the pre-spawned pool get a freshly
 * created glibc TCB on demand (create_donated_tls), so there is no fixed cap.
 * Entries are never removed (donated glibc threads parked at exit are leaked) --
 * bounded for engine thread pools; thread-exit cleanup is a later refinement. */
#define FTLS_TABLE_SIZE 1024
static struct ftls_ent {
  _Atomic(uintptr_t) key;   /* CPU TLS pointer (0 = empty) */
  void *ftls;
  void *native;             /* NULL if not known (yet) */
} ftls_table[FTLS_TABLE_SIZE];

/* Defined later; needed by create_donated_tls below. */
static void *get_current_tls(void);
static void set_current_tls(void *tls);

static void ftls_abort(const char *msg) {
  write(2, msg, strlen(msg));
  abort();
}

/* Create a fresh, dedicated glibc TLS for a thread beyond the pre-spawned pool.
 * We ask the guest to spawn a parked glibc thread and donate
 * its TCB. That factory call must run under a valid glibc TLS, so we briefly
 * switch to the main thread's foreign TLS -- serialized by the lock, and that
 * TLS is otherwise unused (slot 0 is never handed out). The result is a glibc
 * TCB owned 1:1 by this thread (no borrowing/sharing, no cap). */
static pthread_mutex_t tcb_create_lock = PTHREAD_MUTEX_INITIALIZER;
static void *create_donated_tls(void) {
  pthread_mutex_lock(&tcb_create_lock);
  void *saved = get_current_tls();
  set_current_tls(guest.tls[0]);
  void *tcb = guest_new_tls();
  set_current_tls(saved);
  pthread_mutex_unlock(&tcb_create_lock);
  if (!tcb)
    ftls_abort("graphics.gd dlopen: no more threads can be started; aborting\n");
  return tcb;
}

/* Insert key -> ftls (linear probe; idempotent on the same key). Only the owning
 * thread inserts its own keys, so the ftls store needs no publish barrier. */
static void ftls_insert(uintptr_t key, void *ftls, void *native) {
  unsigned start = (unsigned)((key >> 4) * 2654435761u) % FTLS_TABLE_SIZE;
  for (unsigned i = 0; i < FTLS_TABLE_SIZE; i++) {
    struct ftls_ent *e = &ftls_table[(start + i) % FTLS_TABLE_SIZE];
    uintptr_t expected = 0;
    if (atomic_compare_exchange_strong_explicit(
            &e->key, &expected, key, memory_order_acq_rel, memory_order_acquire)) {
      e->ftls = ftls;
      e->native = native;
      return;
    }
    if (expected == key) return;  /* already present */
  }
  ftls_abort("graphics.gd dlopen: foreign TLS table full; aborting\n");
}

static struct ftls_ent *ftls_find(uintptr_t key) {
  unsigned start = (unsigned)((key >> 4) * 2654435761u) % FTLS_TABLE_SIZE;
  for (unsigned i = 0; i < FTLS_TABLE_SIZE; i++) {
    struct ftls_ent *e = &ftls_table[(start + i) % FTLS_TABLE_SIZE];
    uintptr_t k = atomic_load_explicit(&e->key, memory_order_acquire);
    if (k == key) return e;
    if (k == 0) break;  /* no tombstones, so an empty slot ends the chain */
  }
  return NULL;
}

/* Resolve (and lazily assign) the current thread's glibc TLS pointer, keyed on
 * `entry_tls` (the CPU TLS pointer active on entry, passed by foreign_tramp.S).
 * Non-static: the trampoline calls it by name. No syscall on the hot path. */
void *get_thread_foreign_tls(void *entry_tls) {
  /* Fast path: this TLS pointer is already mapped (outer: native; nested: foreign). */
  struct ftls_ent *e = ftls_find((uintptr_t)entry_tls);
  if (e) return e->ftls;
  /* Miss: first foreign call by this thread (entry_tls is its native TLS).
   * Assign a glibc TLS from the pool, or create a dedicated one on demand. */
  int slot = atomic_fetch_add(&__foreign.next_slot, 1);
  void *ftls = slot < GUEST_POOL_SIZE ? guest.tls[slot] : NULL;
  if (!ftls) ftls = create_donated_tls();
  /* Map both the native key and the foreign TLS itself, so a later nested call
   * (which enters on the foreign TLS) also hits the fast path above. */
  ftls_insert((uintptr_t)entry_tls, ftls, entry_tls);
  ftls_insert((uintptr_t)ftls, ftls, entry_tls);
  record_stack(ftls);
  return ftls;
}

/* The same, for a call of a function that takes callbacks. */
void callbacks_wrap_arguments(uintptr_t *arguments);
void *get_thread_foreign_tls_register(void *entry_tls, uintptr_t *arguments) {
  callbacks_wrap_arguments(arguments);
  return get_thread_foreign_tls(entry_tls);
}

/* The other way around, for a callback: the TLS of the thread's own. A thread
 * that a foreign library started has none until it first calls back, and calls
 * from there into foreign libraries keep the TLS that it came with. This runs
 * with the foreign TLS, so it calls nothing that needs the native one. */
void *get_thread_native_tls(void *entry_tls) {
  struct ftls_ent *e = ftls_find((uintptr_t)entry_tls);
  if (e && e->native) return e->native;
  void *native = callbacks_new_tls();
  if (!native) return entry_tls;  /* no more threads: it is called regardless. */
  void *ftls = e ? e->ftls : entry_tls;
  if (e) e->native = native;
  else ftls_insert((uintptr_t)entry_tls, ftls, native);
  ftls_insert((uintptr_t)native, ftls, native);
  return native;
}

/* Get current TLS pointer */
static void *get_current_tls(void) {
#ifdef __x86_64__
  void *tls;
  asm volatile ("mov %%fs:0, %0" : "=r"(tls));
  return tls;
#elif defined(__aarch64__)
  void *tls;
  asm volatile ("mrs %0, tpidr_el0" : "=r"(tls));
  return tls;
#else
#error "unsupported architecture"
#endif
}

/* Set current TLS pointer */
static void set_current_tls(void *tls) {
#ifdef DLOPEN_DEBUG
  void *old = get_current_tls();
  const char *from = (old == __foreign.native_tls) ? "native" :
                     (old == guest.tls[0]) ? "foreign" : "unknown";
  const char *to = (tls == __foreign.native_tls) ? "native" :
                   (tls == guest.tls[0]) ? "foreign" : "unknown";
  fprintf(stderr, "[TLS] %s -> %s (from %p to %p)\n", from, to, old, tls);
#endif
#ifdef __x86_64__
  asm volatile (
    "mov $0x1002, %%edi\n"  /* ARCH_SET_FS */
    "mov %0, %%rsi\n"
    "mov $158, %%eax\n"     /* __NR_arch_prctl */
    "syscall"
    : : "r"(tls) : "rdi", "rsi", "rax", "rcx", "r11", "memory"
  );
#elif defined(__aarch64__)
  asm volatile ("msr tpidr_el0, %0" : : "r"(tls) : "memory");
#else
#error "unsupported architecture"
#endif
}

static size_t my_strlcpy(char *dst, const char *src, size_t siz) {
  size_t len = strlen(src);
  if (siz) {
    size_t n = len < siz - 1 ? len : siz - 1;
    memcpy(dst, src, n);
    dst[n] = '\0';
  }
  return len;
}

/* The guest has started, on a stack of its own: go back to where it was asked
 * to, see foreign_setup. */
static void foreign_ready(void) {
  set_current_tls(__foreign.native_tls);
  atomic_store(&__foreign.next_slot, 1); /* the first is kept, to start more. */
  longjmp(__foreign.jb, 1);
}

static char *dlerror_set(const char *s) {
  my_strlcpy(dlerror_buf, s ? s : "Unknown error", sizeof(dlerror_buf));
  return dlerror_buf;
}

/* Allocate a writable buffer to assemble a JIT stub into. The buffer is mapped
 * read/write only (never RWX), preserving W^X so this works on hardened kernels
 * (SELinux execmem, PaX MPROTECT, prctl PR_SET_MDWE). Each stub gets its own
 * page-aligned mapping; stubs are few, so the per-page slack is negligible.
 * Call foreign_seal() once the stub bytes are written to make it executable. */
static void *foreign_alloc(size_t n) {
  long pagesz = sysconf(_SC_PAGESIZE);
  if (pagesz <= 0) pagesz = 4096;
  size_t len = (n + (size_t)pagesz - 1) & ~((size_t)pagesz - 1);
  void *p = mmap(NULL, len, PROT_READ | PROT_WRITE,
                 MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (p == MAP_FAILED) {
    dlerror_set("dlopen: failed to allocate JIT stub memory");
    return NULL;
  }
  return p;
}

/* Make a freshly-written stub executable: drop write, add execute (W^X) and
 * flush the instruction cache (required on aarch64, harmless on x86_64).
 * Returns false and leaves a dlerror if the kernel refuses PROT_EXEC, which
 * is then surfaced to the caller as a NULL function pointer rather than a
 * crash through unwritable/unexecutable memory. */
static bool foreign_seal(void *p, size_t n) {
  if (!p) return false;
  long pagesz = sysconf(_SC_PAGESIZE);
  if (pagesz <= 0) pagesz = 4096;
  uintptr_t start = (uintptr_t)p & ~((uintptr_t)pagesz - 1);
  size_t len = ((uintptr_t)p + n - start + (size_t)pagesz - 1) & ~((size_t)pagesz - 1);
  if (mprotect((void *)start, len, PROT_READ | PROT_EXEC) != 0) {
    dlerror_set("dlopen: kernel denied executable JIT memory (hardened W^X policy?)");
    return false;
  }
  __builtin___clear_cache((char *)p, (char *)p + n);
  return true;
}

/* Generate a tiny stub for a wrapped function.
 *
 * The stub does nothing but hand control to one of the shared trampolines with
 * the real function pointer in a scratch register; the trampoline resolves the
 * TLS that the function is to run with, saves all argument/return registers
 * around the switch, calls the real function, and restores the caller's TLS.
 * All argument registers, the variadic count (%al / none on aarch64) and the
 * struct-return pointer flow through untouched. */
void *foreign_stub(void *real_func, void (*trampoline)(void)) {
  if (!real_func) return NULL;

#ifdef __x86_64__
  /* movabs $real_func,%r11 ; movabs $trampoline,%r10 ; jmp *%r10
   * r10/r11 are caller-saved and not argument registers, so %rax (the variadic
   * vector count), all integer/SSE args and the return address are preserved. */
  unsigned char *stub = foreign_alloc(32);
  if (!stub) return NULL;
  int i = 0;
  stub[i++] = 0x49; stub[i++] = 0xbb;                 /* movabs imm64, %r11 */
  WRITE64LE(stub + i, (uintptr_t)real_func); i += 8;
  stub[i++] = 0x49; stub[i++] = 0xba;                 /* movabs imm64, %r10 */
  WRITE64LE(stub + i, (uintptr_t)trampoline); i += 8;
  stub[i++] = 0x41; stub[i++] = 0xff; stub[i++] = 0xe2; /* jmp *%r10 */
  if (!foreign_seal(stub, i)) return NULL;
  return stub;

#elif defined(__aarch64__)
  /* ldr x9,real_func ; ldr x16,trampoline ; br x16
   * x9/x16 are caller-saved temporaries; x0-x7, v0-v7 and x8 (indirect result)
   * are untouched. Literals are 8-byte aligned. */
  unsigned char *stub = foreign_alloc(32);
  if (!stub) return NULL;
  WRITE32LE(stub + 0,  0x58000089);  /* ldr x9,  [pc, #16] -> real_func @16 */
  WRITE32LE(stub + 4,  0x580000b0);  /* ldr x16, [pc, #20] -> trampoline @24 */
  WRITE32LE(stub + 8,  0xd61f0200);  /* br x16 */
  WRITE32LE(stub + 12, 0xd503201f);  /* nop (pad literals to 8-byte alignment) */
  WRITE64LE(stub + 16, (uintptr_t)real_func);
  WRITE64LE(stub + 24, (uintptr_t)trampoline);
  if (!foreign_seal(stub, 32)) return NULL;
  return stub;
#else
#error "unsupported architecture"
#endif
}

/* Wrap the foreign function of that name. */
static void *foreign_wrap(const char *name, void *real_func) {
  void *wrapped = callbacks_wrap(name, real_func);
  return wrapped ? wrapped : foreign_stub(real_func, foreign_tramp);
}

/* --- proc-addr getter interposition -------------------------------------------
 *
 * Loaders like Vulkan and GLX hand out further entry points through their own
 * getter functions (vkGetInstanceProcAddr, vkGetDeviceProcAddr,
 * glXGetProcAddress, eglGetProcAddress). Those pointers cross the musl<->glibc
 * boundary as plain data, so dlsym's trampoline wrapping never sees them and
 * the caller ends up invoking raw glibc code under the musl TLS register. The
 * first TLS-dependent thing that code touches then reads a bogus TCB - e.g.
 * glibc's __ctype_tolower_loc() returning a junk locale table inside the
 * Vulkan loader's strcasecmp, crashing on a NULL-based table index.
 *
 * Fix: when dlsym is asked for one of these getters, hand back a native shim
 * instead. The shim calls the real getter through its foreign trampoline (so
 * the lookup itself runs under glibc TLS) and passes every function pointer it
 * returns through foreign_wrap before it re-enters native code. Self
 * references (asking a getter for itself, or for the device-level getter) are
 * answered with the shims again so no raw getter ever escapes. */

static void *(*vk_gipa_real)(void *instance, const char *name); /* trampolined */
static void *(*vk_gdpa_real)(void *device, const char *name);   /* trampolined */
static void *(*gl_gpa_real)(const char *name);                  /* trampolined */

static void *gd_vkGetDeviceProcAddr(void *device, const char *name);

static void *gd_vkGetInstanceProcAddr(void *instance, const char *name) {
  if (!vk_gipa_real || !name) return NULL;
  if (!strcmp(name, "vkGetInstanceProcAddr"))
    return (void *)gd_vkGetInstanceProcAddr;
  void *raw = vk_gipa_real(instance, name);
  if (!raw) return NULL;
  if (!strcmp(name, "vkGetDeviceProcAddr")) {
    if (!vk_gdpa_real)
      vk_gdpa_real = (void *(*)(void *, const char *))foreign_wrap(name, raw);
    return (void *)gd_vkGetDeviceProcAddr;
  }
  return foreign_wrap(name, raw);
}

static void *gd_vkGetDeviceProcAddr(void *device, const char *name) {
  if (!vk_gdpa_real || !name) return NULL;
  if (!strcmp(name, "vkGetDeviceProcAddr"))
    return (void *)gd_vkGetDeviceProcAddr;
  void *raw = vk_gdpa_real(device, name);
  if (!raw) return NULL;
  return foreign_wrap(name, raw);
}

static void *gd_glGetProcAddress(const char *name) {
  if (!gl_gpa_real || !name) return NULL;
  /* Asking the getter for a getter (glad reloads the whole GLX symbol set
   * through it, glXGetProcAddressARB included) must hand the shims back:
   * wrapping the raw getter with a plain trampoline would make its RETURNED
   * pointers escape unwrapped, and the first GL call under the native TLS
   * register faults in libGLdispatch's TLS access. */
  if (!strcmp(name, "glXGetProcAddress") ||
      !strcmp(name, "glXGetProcAddressARB") ||
      !strcmp(name, "eglGetProcAddress") ||
      !strcmp(name, "wlEglGetProcAddress") ||
      !strcmp(name, "SDL_GL_GetProcAddress"))
    return (void *)gd_glGetProcAddress;
  if (!strcmp(name, "vkGetInstanceProcAddr") && vk_gipa_real)
    return (void *)gd_vkGetInstanceProcAddr;
  void *raw = gl_gpa_real(name);
  if (!raw) return NULL;
  return foreign_wrap(name, raw);
}

/* Called from dlsym with the requested symbol name and its already-wrapped
 * trampoline. Returns the shim to hand out instead, or NULL to let dlsym
 * return `wrapped` unchanged. */
static void *interpose_proc_getter(const char *name, void *wrapped) {
  if (!name) return NULL;
  if (!strcmp(name, "vkGetInstanceProcAddr")) {
    vk_gipa_real = (void *(*)(void *, const char *))wrapped;
    return (void *)gd_vkGetInstanceProcAddr;
  }
  if (!strcmp(name, "vkGetDeviceProcAddr")) {
    vk_gdpa_real = (void *(*)(void *, const char *))wrapped;
    return (void *)gd_vkGetDeviceProcAddr;
  }
  if (!strcmp(name, "glXGetProcAddress") ||
      !strcmp(name, "glXGetProcAddressARB") ||
      !strcmp(name, "eglGetProcAddress") ||
      !strcmp(name, "wlEglGetProcAddress") ||
      !strcmp(name, "SDL_GL_GetProcAddress")) {
    gl_gpa_real = (void *(*)(const char *))wrapped;
    return (void *)gd_glGetProcAddress;
  }
  return NULL;
}

/* Mask saved across the start of the guest. File scope, not a foreign_setup
 * local, because the guest returns via longjmp: a non-volatile local written
 * between setjmp and longjmp is indeterminate afterwards, and the restore must
 * run in the success branch (longjmp does not restore the signal mask). Setup
 * runs once under pthread_once, so a single static is safe. */
static sigset_t foreign_setup_mask;

static void foreign_setup(void) {
  /* Save our native TLS before starting the guest (it will change TLS). */
  __foreign.native_tls = get_current_tls();

  if (setjmp(__foreign.jb) != 0) {
    /* It has started (foreign_ready). Restore the signal mask, which longjmp
     * does not. */
    restore_signals(&foreign_setup_mask);
    if (!guest.open)
      dlerror_set("dlopen: this system's C library has no dlopen");
    else if (!guest.tls[0])
      dlerror_set("dlopen: this system's C library has no thread-local storage");
    else
      __foreign.is_supported = true;
    return;
  }

  /* Starting the guest runs the host's loader and C library in-process under
   * foreign TLS, and any async signal whose Go handler runs during that window
   * reads a bogus g. Block them for the whole (cold, one-time) setup. */
  block_foreign_signals(&foreign_setup_mask);
  const char *problem = guest_start(foreign_ready);
  restore_signals(&foreign_setup_mask);
  dlerror_set(problem);
}

static pthread_once_t foreign_once_control = PTHREAD_ONCE_INIT;
static void foreign_once(void) { foreign_setup(); }

static bool foreign_init(void) {
  pthread_once(&foreign_once_control, foreign_once);
  return __foreign.is_supported;
}

/* Public dlfcn API
 *
 * These functions run entirely under the calling thread's glibc TLS. They save
 * and restore the current TLS (rather than unconditionally switching to native
 * at exit) so that if a foreign function calls back into code that calls
 * dlsym(), the outer foreign TLS context is preserved. Async signals are blocked
 * across the switched window so no Go signal handler runs under foreign TLS. */
__attribute__((noinline))
void *dlopen(const char *path, int mode) {
  if (!foreign_init()) return NULL;
  sigset_t old;
  block_foreign_signals(&old);
  void *saved_tls = get_current_tls();
  set_current_tls(get_thread_foreign_tls(saved_tls));
  void *result = guest.open(path, mode);
  set_current_tls(saved_tls);
  restore_signals(&old);
  return result;
}

__attribute__((noinline))
void *dlsym(void *handle, const char *name) {
  if (!foreign_init()) return NULL;
  sigset_t old;
  block_foreign_signals(&old);
  void *saved_tls = get_current_tls();
  set_current_tls(get_thread_foreign_tls(saved_tls));
  void *real_func = guest.sym(handle, name);
  set_current_tls(saved_tls);
  restore_signals(&old);
#ifdef DLOPEN_DEBUG
  fprintf(stderr, "[DLSYM] %s -> %p\n", name, real_func);
#endif
  if (!real_func) return NULL;

  /* Wrap the function pointer so calling it from native (musl) code switches to
   * this thread's glibc TLS for the duration of the call. */
  void *wrapped = foreign_wrap(name, real_func);
  if (!wrapped) return NULL;

  /* Proc-addr getters need deeper treatment: the pointers THEY return must be
   * wrapped too, so hand out an interposing shim instead of the getter. */
  void *shim = interpose_proc_getter(name, wrapped);
  return shim ? shim : wrapped;
}

int dlclose(void *handle) {
  if (!foreign_init()) return -1;
  sigset_t old;
  block_foreign_signals(&old);
  void *saved_tls = get_current_tls();
  set_current_tls(get_thread_foreign_tls(saved_tls));
  int result = guest.close(handle);
  set_current_tls(saved_tls);
  restore_signals(&old);
  return result;
}

char *dlerror(void) {
  if (!foreign_init()) return dlerror_buf;
  sigset_t old;
  block_foreign_signals(&old);
  void *saved_tls = get_current_tls();
  set_current_tls(get_thread_foreign_tls(saved_tls));
  char *e = guest.error();
  set_current_tls(saved_tls);
  restore_signals(&old);
  return e ? dlerror_set(e) : NULL;
}
