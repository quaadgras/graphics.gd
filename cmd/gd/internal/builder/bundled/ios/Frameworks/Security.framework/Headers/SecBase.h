// Security's result codes for graphics.gd's iOS and macOS SDKs.
//
// Written from the public documentation of the API, covering what Godot
// makes use of. Not derived from Apple's SDK headers.
#ifndef GD_SECURITY_SECBASE_H
#define GD_SECURITY_SECBASE_H

enum {
	errSecSuccess = 0,
	errSecUnimplemented = -4,
	errSecParam = -50,
	errSecAllocate = -108,
};

#endif
