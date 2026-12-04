//go:build cpp

package gdmemory

import gdunsafe "graphics.gd"

func addressOf(ptr gdunsafe.Pointer) uintptr { return uintptr(ptrconv(ptr)) }
