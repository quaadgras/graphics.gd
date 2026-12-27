/* callbacks.h - functions of this program that the host's libraries call. */
#ifndef GRAPHICS_GD_DLOPEN_CALLBACKS_H
#define GRAPHICS_GD_DLOPEN_CALLBACKS_H

#include <stdbool.h>

/* callbacks_wrap returns what a function of the host's library that takes
 * callbacks is to be called through, so that they are called with this program's
 * TLS, or NULL if the function of that name is not known to take any. */
void *callbacks_wrap(const char *name, void *function);

/* callbacks_new_tls returns the TLS of one more parked thread of this program's
 * C library, or NULL. It can be called by any thread, with any TLS. */
void *callbacks_new_tls(void);

/* foreign_stub returns a function that calls the given one through one of the
 * trampolines in foreign_tramp.S, or NULL. */
void *foreign_stub(void *function, void (*trampoline)(void));

void foreign_tramp(void);          /* of a function of the host's */
void foreign_tramp_register(void); /* of one that takes callbacks */
void native_tramp(void);           /* of a function of this program's */

#endif
