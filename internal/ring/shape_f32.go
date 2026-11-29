//go:build !precision_double

package ring

// The sizes and alignments of the shapes' values, by their code.
var (
	shapeSizes  = [16]uint8{0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 24, 36, 48, 64, 0, 0}
	shapeAligns = [16]uint8{1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 4, 1, 1}
)
