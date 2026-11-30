//go:build wasm

package startup

import gdunsafe "graphics.gd"

// The engine is set up before a wasm program starts, so the program's
// extension is given to gdunsafe as the program starts, with none of the
// engine's pointers. This file's name is after lifecycle_gdunsafe.go's, so
// that extension is set by then.
func init() { gdunsafe.Init(extension, nil, nil, nil) }
