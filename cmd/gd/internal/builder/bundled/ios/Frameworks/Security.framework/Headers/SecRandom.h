// Security's random numbers for graphics.gd's iOS and macOS SDKs.
//
// Written from the public documentation of the API, covering what Godot
// makes use of. Not derived from Apple's SDK headers.
#ifndef GD_SECURITY_SECRANDOM_H
#define GD_SECURITY_SECRANDOM_H

#include <CoreFoundation/CoreFoundation.h>
#include <Security/SecBase.h>
#include <stddef.h>

CF_EXTERN_C_BEGIN

typedef const struct __SecRandom *SecRandomRef;

CF_EXPORT const SecRandomRef kSecRandomDefault;

CF_EXPORT int SecRandomCopyBytes(SecRandomRef rnd, size_t count, void *bytes);

CF_EXTERN_C_END

#endif
