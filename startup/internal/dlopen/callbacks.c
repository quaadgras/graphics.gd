/* callbacks.c - functions of this program that the host's libraries call.
 *
 * They are called in the middle of a call of the host's, or by a thread that a
 * library of the host started, so with the TLS of the host's C library. That
 * will not do: errno, a recursive mutex, a thread_local, all of what is kept by
 * thread is then not this thread's, or is not there at all. So they are called
 * through native_tramp, which puts this program's TLS back for as long as they
 * run. For a thread of the host's that is one of a parked thread of ours, which
 * the thread keeps.
 *
 * A pointer to a function is just a number to foreign_tramp, so which of the
 * host's functions take one, and where, has to be known: it is, for those that
 * the engine uses, below. (nativeui's callbacks from GTK are not among them, and
 * keep to what works with any TLS.) A callback that is missed still runs, with
 * the host's TLS, where guest.c has set apart a place for our thread_locals.
 */
#define _GNU_SOURCE
#include <limits.h>
#include <link.h>
#include <pthread.h>
#include <signal.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/syscall.h>
#include <unistd.h>

#include "callbacks.h"

/* --- a TLS for a thread of the host's --------------------------------------- */

/* Only a thread that has our TLS can start a thread, so there is one for it. */
static struct {
  pthread_once_t once;
  int lock;   /* 1 while a thread is asking. */
  int asked, answered;
  void *tls;
} maker = {.once = PTHREAD_ONCE_INIT};

/* not syscall, which sets errno. */
static long system_call(long number, long a, long b, long c) {
#if defined(__x86_64__)
  long result;
  register long r10 __asm__("r10") = 0;
  __asm__ volatile("syscall" : "=a"(result) : "a"(number), "D"(a), "S"(b), "d"(c), "r"(r10) : "rcx", "r11", "memory");
  return result;
#else
  register long x8 __asm__("x8") = number;
  register long x0 __asm__("x0") = a;
  register long x1 __asm__("x1") = b;
  register long x2 __asm__("x2") = c;
  register long x3 __asm__("x3") = 0;
  __asm__ volatile("svc 0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3) : "memory", "cc");
  return x0;
#endif
}

static void futex(int *word, int operation, int value) { system_call(SYS_futex, (long)word, operation, value); }

static void wait_while(int *word, int value) {
  while (__atomic_load_n(word, __ATOMIC_ACQUIRE) == value) futex(word, 128 /* FUTEX_WAIT_PRIVATE */, value);
}

static void add_and_wake(int *word) {
  __atomic_fetch_add(word, 1, __ATOMIC_ACQ_REL);
  futex(word, 129 /* FUTEX_WAKE_PRIVATE */, INT_MAX);
}

static void *parked_thread(void *unused) {
  static int never;
  void *tls;
  (void)unused;
#if defined(__x86_64__)
  __asm__ volatile("mov %%fs:0, %0" : "=r"(tls));
#else
  __asm__ volatile("mrs %0, tpidr_el0" : "=r"(tls));
#endif
  maker.tls = tls;
  add_and_wake(&maker.answered);
  for (;;) wait_while(&never, 0);
}

static bool start_thread(void *(*run)(void *)) {
  pthread_attr_t attr;
  pthread_t thread;
  sigset_t all, old;
  if (pthread_attr_init(&attr) != 0) return false;
  pthread_attr_setdetachstate(&attr, PTHREAD_CREATE_DETACHED);
  pthread_attr_setstacksize(&attr, 64 << 10);
  sigfillset(&all); /* they are no threads to run a signal handler of Go's on. */
  pthread_sigmask(SIG_BLOCK, &all, &old);
  bool started = pthread_create(&thread, &attr, run, NULL) == 0;
  pthread_sigmask(SIG_SETMASK, &old, NULL);
  pthread_attr_destroy(&attr);
  return started;
}

static void *maker_thread(void *unused) {
  (void)unused;
  for (int served = 0;; served++) {
    wait_while(&maker.asked, served);
    maker.tls = NULL;
    if (!start_thread(parked_thread)) add_and_wake(&maker.answered);
  }
}

static long maker_process; /* a fork of it does not have the thread. */
static void start_maker(void) {
  if (start_thread(maker_thread)) maker_process = getpid();
}

void *callbacks_new_tls(void) {
  if (system_call(SYS_getpid, 0, 0, 0) != maker_process) return NULL;
  while (__atomic_exchange_n(&maker.lock, 1, __ATOMIC_ACQUIRE)) futex(&maker.lock, 128, 1);
  int before = __atomic_load_n(&maker.answered, __ATOMIC_ACQUIRE);
  add_and_wake(&maker.asked);
  wait_while(&maker.answered, before);
  void *tls = maker.tls;
  __atomic_store_n(&maker.lock, 0, __ATOMIC_RELEASE);
  futex(&maker.lock, 129, 1);
  return tls;
}

/* --- wrapping them ---------------------------------------------------------- */

static struct { uintptr_t start, end; } code[8]; /* this program's */

static int find_code(struct dl_phdr_info *info, size_t size, void *data) {
  int count = 0;
  (void)size, (void)data;
  for (int i = 0; i < info->dlpi_phnum && count < 8; i++) {
    const ElfW(Phdr) *p = &info->dlpi_phdr[i];
    if (p->p_type != PT_LOAD || !(p->p_flags & PF_X)) continue;
    code[count].start = info->dlpi_addr + p->p_vaddr;
    code[count++].end = info->dlpi_addr + p->p_vaddr + p->p_memsz;
  }
  return 1; /* the program is the first. */
}

static bool is_ours(uintptr_t address) {
  for (int i = 0; i < 8 && code[i].end; i++)
    if (address >= code[i].start && address < code[i].end) return true;
  return false;
}

/* What was made of what, for good: a callback can be registered any number of
 * times, and nothing tells when it no longer is. */
struct made {
  struct made *next;
  const void *from;
  void *to;
};
static struct made *stubs, *tables;
static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;

static struct made *find(struct made *list, const void *from) {
  while (list && list->from != from) list = list->next;
  return list;
}

static bool add(struct made **list, const void *from, void *to) {
  struct made *made = malloc(sizeof *made);
  if (!made) return false;
  *made = (struct made){*list, from, to};
  *list = made;
  return true;
}

/* wrap wraps the values of those that are pointers to functions of ours. One
 * that cannot be wrapped (out of memory) stays as it is. */
static void wrap(uintptr_t *values, int count) {
  for (int i = 0; i < count; i++) {
    if (!is_ours(values[i])) continue;
    pthread_mutex_lock(&lock);
    struct made *stub = find(stubs, (void *)values[i]);
    void *function = stub ? stub->to : foreign_stub((void *)values[i], native_tramp);
    if (!stub && function) add(&stubs, (void *)values[i], function);
    pthread_mutex_unlock(&lock);
    if (function) values[i] = (uintptr_t)function;
  }
}

/* wrap_table returns a copy of a table of functions, which the library keeps a
 * pointer to and which can be constant. */
static void *wrap_table(const void *table, int count) {
  if (!table || count <= 0) return (void *)table;
  pthread_mutex_lock(&lock);
  struct made *made = find(tables, table);
  pthread_mutex_unlock(&lock);
  if (made) return made->to; /* a table does not change. */
  uintptr_t *copy = malloc(count * sizeof *copy);
  if (!copy) return (void *)table;
  memcpy(copy, table, count * sizeof *copy);
  wrap(copy, count);
  pthread_mutex_lock(&lock);
  add(&tables, table, copy); /* it is just not found again if this fails. */
  pthread_mutex_unlock(&lock);
  return copy;
}

/* foreign_tramp_register calls this with the arguments of the function. */
void callbacks_wrap_arguments(uintptr_t *arguments);
void callbacks_wrap_arguments(uintptr_t *arguments) {
#if defined(__x86_64__)
  wrap(arguments, 6);
#else
  wrap(arguments, 8);
#endif
}

/* Those that take a pointer to a function, among arguments that cannot be taken
 * for one: this program's code is at addresses that are small enough to be, say,
 * the id of an X window. */
static bool takes_functions(const char *name) {
  static const char *const names[] = {
      "XSetErrorHandler", "XSetIOErrorHandler", "XIfEvent", "XCheckIfEvent", "XPeekIfEvent",
      "XRegisterIMInstantiateCallback", "XUnregisterIMInstantiateCallback",
      "eglSetBlobCacheFuncsANDROID",
      "glDebugMessageCallback", "glDebugMessageCallbackARB", "glDebugMessageCallbackKHR",
  };
  if (!strncmp(name, "pa_", 3)) return true; /* PulseAudio, nearly all of it. */
  for (size_t i = 0; i < sizeof names / sizeof *names; i++)
    if (!strcmp(name, names[i])) return true;
  return false;
}

/* Those that take a pointer to where the pointers are. */

static int (*wl_proxy_add_listener)(void *, void *, void *);
static int add_listener(void *proxy, void *listener, void *data) {
  /* it has as many functions as the object has events, which is in its
   * wl_interface: that is what a wl_proxy starts with. */
  struct interface {
    const char *name;
    int version, method_count;
    const void *methods;
    int event_count;
  } *interface = proxy ? *(struct interface **)proxy : NULL;
  if (interface) listener = wrap_table(listener, interface->event_count);
  return wl_proxy_add_listener(proxy, listener, data);
}

static void *(*libdecor_new)(void *, void *);
static void *new_libdecor(void *display, void *interface) {
  return libdecor_new(display, wrap_table(interface, 11));
}

static void *(*libdecor_decorate)(void *, void *, void *, void *);
static void *decorate(void *context, void *surface, void *interface, void *data) {
  return libdecor_decorate(context, surface, wrap_table(interface, 14), data);
}

/* An XIMCallback is {data, function}, one is among the values of attributes. */
static void wrap_xim(uintptr_t name, uintptr_t value) {
  size_t length = strlen((char *)name);
  if (value && length > 8 && !strcmp((char *)name + length - 8, "Callback")) wrap((uintptr_t *)value + 1, 1);
}

enum { XIM_MAX = 16 };
#define XIM_ARGUMENTS(last)                                            \
  uintptr_t a[XIM_MAX + 2] = {0};                                      \
  va_list list;                                                        \
  va_start(list, last);                                                \
  for (int i = 0; i < XIM_MAX; i += 2) {                               \
    if (!(a[i] = va_arg(list, uintptr_t))) break;                      \
    a[i + 1] = va_arg(list, uintptr_t);                                \
    wrap_xim(a[i], a[i + 1]);                                          \
  }                                                                    \
  va_end(list)
/* which is fewer than foreign_tramp passes on. */
#define XIM_PASS a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7], a[8], a[9], a[10], a[11], a[12], a[13], a[14], a[15], (void *)0

static void *(*XVaCreateNestedList)(int, ...);
static void *create_nested_list(int unused, ...) {
  XIM_ARGUMENTS(unused);
  return XVaCreateNestedList(unused, XIM_PASS);
}

static char *(*XSetIMValues)(void *, ...);
static char *set_im_values(void *im, ...) {
  XIM_ARGUMENTS(im);
  return XSetIMValues(im, XIM_PASS);
}

/* An SPDConnection starts with six callbacks, that a program sets and then
 * asks to be called. */
static int (*spd_set_notification_on)(void *, int);
static int set_notification_on(void *connection, int which) {
  if (connection) wrap(connection, 6);
  return spd_set_notification_on(connection, which);
}

/* Vulkan's are in the structures that create what calls them. */
struct vk_structure {
  int type;
  struct vk_structure *next;
  uintptr_t rest[3];
};

static void wrap_vk(struct vk_structure *info) {
  for (; info; info = info->next) {
    if (info->type == 1000011000 /* DEBUG_REPORT_CALLBACK_CREATE_INFO_EXT */) wrap(&info->rest[1], 1);
    if (info->type == 1000128004 /* DEBUG_UTILS_MESSENGER_CREATE_INFO_EXT */) wrap(&info->rest[2], 1);
  }
}

static int (*vkCreateInstance)(void *, void *, void *);
static int create_instance(void *info, void *allocator, void *instance) {
  wrap_vk(info);
  return vkCreateInstance(info, allocator, instance);
}

static int (*vkCreateDebugReportCallbackEXT)(void *, void *, void *, void *);
static int create_debug_report(void *instance, void *info, void *allocator, void *callback) {
  wrap_vk(info);
  return vkCreateDebugReportCallbackEXT(instance, info, allocator, callback);
}

static int (*vkCreateDebugUtilsMessengerEXT)(void *, void *, void *, void *);
static int create_debug_messenger(void *instance, void *info, void *allocator, void *messenger) {
  wrap_vk(info);
  return vkCreateDebugUtilsMessengerEXT(instance, info, allocator, messenger);
}

static const struct {
  const char *name;
  void *real, *ours; /* where the first goes, and what is called instead. */
} takes_tables[] = {
    {"wl_proxy_add_listener", &wl_proxy_add_listener, add_listener},
    {"libdecor_new", &libdecor_new, new_libdecor},
    {"libdecor_decorate", &libdecor_decorate, decorate},
    {"XVaCreateNestedList", &XVaCreateNestedList, create_nested_list},
    {"XSetIMValues", &XSetIMValues, set_im_values},
    {"spd_set_notification_on", &spd_set_notification_on, set_notification_on},
    {"vkCreateInstance", &vkCreateInstance, create_instance},
    {"vkCreateDebugReportCallbackEXT", &vkCreateDebugReportCallbackEXT, create_debug_report},
    {"vkCreateDebugUtilsMessengerEXT", &vkCreateDebugUtilsMessengerEXT, create_debug_messenger},
};

static void start(void) {
  dl_iterate_phdr(find_code, NULL);
  start_maker();
}

void *callbacks_wrap(const char *name, void *function) {
  bool functions = takes_functions(name);
  void *result = NULL;
  for (size_t i = 0; i < sizeof takes_tables / sizeof *takes_tables; i++) {
    if (strcmp(name, takes_tables[i].name)) continue;
    void *real = foreign_stub(function, foreign_tramp);
    if (!real) return NULL;
    __atomic_store_n((void **)takes_tables[i].real, real, __ATOMIC_RELEASE);
    result = takes_tables[i].ours;
  }
  if (!functions && !result) return NULL;
  pthread_once(&maker.once, start);
  return functions ? foreign_stub(function, foreign_tramp_register) : result;
}
