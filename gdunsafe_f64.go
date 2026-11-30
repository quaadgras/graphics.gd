//go:build precision_double

package gdunsafe

// Variant can hold a value of any type in [Any]. It is released with
// [Variant.Free].
type Variant struct {
	_   [0]distinct[Variant]
	raw [5]uint64
}

const (
	bytes8x4  Shape = 10 + iota // four 8-byte values
	bytes8x5                    // five 8-byte values
	bytes8x6                    // six 8-byte values
	bytes8x9                    // nine 8-byte values
	bytes8x12                   // twelve 8-byte values
	bytes8x16                   // sixteen 8-byte values
)

const (
	ShapeVariant     Shape = bytes8x5  // shape of a [Variant]
	ShapeVector2     Shape = bytes8x2  // shape of a [Vector2.XY]
	ShapeVector3     Shape = bytes8x3  // shape of a [Vector3.XYZ]
	ShapeVector4     Shape = bytes8x4  // shape of a [Vector4.XYZW]
	ShapeRect2       Shape = bytes8x4  // shape of a [Rect2.PositionSize]
	ShapeTransform2D Shape = bytes8x6  // shape of a [Transform2D.OriginXY]
	ShapePlane       Shape = bytes8x4  // shape of a [Plane.NormalD]
	ShapeQuaternion  Shape = bytes8x4  // shape of a [Quaternion.IJKX]
	ShapeAABB        Shape = bytes8x6  // shape of an [AABB.PositionSize]
	ShapeBasis       Shape = bytes8x9  // shape of a [Basis.XYZ]
	ShapeTransform3D Shape = bytes8x12 // shape of a [Transform3D.BasisOrigin]
	ShapeProjection  Shape = bytes8x16 // shape of a [Projection.XYZW]
)

// maxResult is the size of the largest result: a [Projection.XYZW].
const maxResult = 128

// the size and alignment of each shape code, as in gd.h.
var (
	shapeSizes  = [16]uint8{0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 32, 40, 48, 72, 96, 128}
	shapeAligns = [16]uint8{1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 8, 8, 8, 8, 8, 8}
)
