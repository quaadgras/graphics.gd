package Image

import (
	_ "unsafe"

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
)

// ByteAt returns the byte at offset of the image's pixels, without a copy of
// them being made (see [Instance.GetData] for one).
func (self Instance) ByteAt(offset int) byte {
	return imageByte(gdcast.To[uintptr](gd.ObjectChecked(self.AsObject())), offset)
}

// UnsafeData returns the address of the image's pixels in the engine's
// memory, for reading. It is valid until the image is next changed or freed.
func (self Instance) UnsafeData() gdunsafe.PointerTo[byte] {
	return gdcast.To[gdunsafe.PointerTo[byte]](imageData(gdcast.To[uintptr](gd.ObjectChecked(self.AsObject()))))
}

// UnsafeMutate returns the address of the image's pixels in the engine's
// memory, for writing. It is valid until the image is next resized,
// converted or freed.
func (self Instance) UnsafeMutate() gdunsafe.MutablePointerTo[byte] {
	return gdcast.To[gdunsafe.MutablePointerTo[byte]](imageEdit(gdcast.To[uintptr](gd.ObjectChecked(self.AsObject()))))
}

// These are the engine's, by way of graphics.gd, which has no reason to
// export what is about this class alone.

//go:linkname imageByte graphics%2egd.imageByte
func imageByte(image uintptr, offset int) byte

//go:linkname imageData graphics%2egd.imageData
func imageData(image uintptr) uintptr

//go:linkname imageEdit graphics%2egd.imageEdit
func imageEdit(image uintptr) uintptr
