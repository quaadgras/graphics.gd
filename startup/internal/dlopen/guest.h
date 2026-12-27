/* guest.h - the host's C library, started inside this program. See guest.c. */
#ifndef GRAPHICS_GD_DLOPEN_GUEST_H
#define GRAPHICS_GD_DLOPEN_GUEST_H

#include <stdbool.h>
#include <stddef.h>

#define GUEST_POOL_SIZE 64

/* guest is what guest_start gets from the host's C library. Its functions are
 * the host's own: they are only to be called with the CPU's TLS register
 * pointing at one of the host's thread control blocks. */
extern struct guest {
  void *(*open)(const char *, int);
  void *(*sym)(void *, const char *);
  int (*close)(void *);
  char *(*error)(void);

  /* Thread control blocks to borrow: of the thread that the guest started on,
   * then of threads that are parked for good. NULL past the last. */
  void *tls[GUEST_POOL_SIZE];
} guest;

/* guest_start starts the host's C library and calls ready, on a stack of the
 * guest's own and with its TLS, which must not return. guest_start does, with
 * why, when the host's C library cannot be started. */
const char *guest_start(void (*ready)(void));

/* guest_new_tls returns the thread control block of one more parked thread, or
 * NULL. It is called with the guest's TLS, by one thread at a time. */
void *guest_new_tls(void);

/* guest_set_stack records where the stack of the thread that borrows tls really
 * is, for the host's libraries to be told when they ask. */
void guest_set_stack(void *tls, void *addr, size_t size);

#endif
