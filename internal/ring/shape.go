package ring

// sizeArguments returns the size in bytes of the packed arguments that a
// shape describes (see gd_shape in gd.h): everything after the result, each
// at its alignment, as graphics.gd's Shape.SizeArguments does.
func sizeArguments(shape uint64) (size int) {
	for s := shape >> 4; s != 0; s >>= 4 {
		align := int(shapeAligns[s&0xF])
		size = (size + align - 1) &^ (align - 1)
		size += int(shapeSizes[s&0xF])
	}
	return size
}
