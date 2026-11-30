//go:build !precision_double && !cpp

package gdunsafe

// Variant can hold a value of any type in [Any]. It is released with
// [Variant.Free].
type Variant struct {
	_   [0]distinct[Variant]
	raw [3]uint64
}

const (
	bytes4x6  Shape = 10 + iota // six 4-byte values
	bytes4x9                    // nine 4-byte values
	bytes4x12                   // twelve 4-byte values
	bytes4x16                   // sixteen 4-byte values
)

const (
	ShapeVariant     Shape = bytes8x3  // shape of a [Variant]
	ShapeVector2     Shape = bytes4x2  // shape of a [Vector2.XY]
	ShapeVector3     Shape = bytes4x3  // shape of a [Vector3.XYZ]
	ShapeVector4     Shape = bytes4x4  // shape of a [Vector4.XYZW]
	ShapeRect2       Shape = bytes4x4  // shape of a [Rect2.PositionSize]
	ShapeTransform2D Shape = bytes4x6  // shape of a [Transform2D.OriginXY]
	ShapePlane       Shape = bytes4x4  // shape of a [Plane.NormalD]
	ShapeQuaternion  Shape = bytes4x4  // shape of a [Quaternion.IJKX]
	ShapeAABB        Shape = bytes4x6  // shape of an [AABB.PositionSize]
	ShapeBasis       Shape = bytes4x9  // shape of a [Basis.XYZ]
	ShapeTransform3D Shape = bytes4x12 // shape of a [Transform3D.BasisOrigin]
	ShapeProjection  Shape = bytes4x16 // shape of a [Projection.XYZW]
)

// maxResult is the size of the largest result: a [Projection.XYZW].
const maxResult = 64

// the size and alignment of each shape code, as in gd.h.
var (
	shapeSizes  = [16]uint8{0, 1, 2, 4, 8, 8, 12, 16, 16, 24, 24, 36, 48, 64, 0, 0}
	shapeAligns = [16]uint8{1, 1, 2, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 4, 1, 1}
)
