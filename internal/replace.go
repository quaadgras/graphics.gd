package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdextension"
)

// UnsafeReplaceArray writes value into the Array slot pointed to by frame
// after destroying the Array that Godot pre-allocated there. Use this for
// ptrcall return slots typed Array (godotengine/godot#119440).
func UnsafeReplaceArray(frame gdextension.Pointer, value gdunsafe.Array) {
	ptr := (*gdunsafe.Array)(*(*unsafe.Pointer)(unsafe.Pointer(&frame)))
	free(*ptr)
	*ptr = value
}

// UnsafeReplaceDictionary writes value into the Dictionary slot pointed to
// by frame after destroying the Dictionary that Godot pre-allocated there.
// Use this for ptrcall return slots typed Dictionary
// (godotengine/godot#119440).
func UnsafeReplaceDictionary(frame gdextension.Pointer, value gdextension.Dictionary) {
	ptr := (*gdextension.Dictionary)(*(*unsafe.Pointer)(unsafe.Pointer(&frame)))
	freeValue(gdextension.TypeDictionary, ptr)
	*ptr = value
}
