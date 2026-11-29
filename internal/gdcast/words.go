package gdcast

import gdunsafe "graphics.gd"

// Class is the engine class with the name.
func Class(s gdunsafe.StringName) gdunsafe.Class { return To[gdunsafe.Class](s) }
