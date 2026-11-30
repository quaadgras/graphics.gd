package variant

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"unsafe"

	"graphics.gd/variant/AABB"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Path"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Quaternion"
	"graphics.gd/variant/RID"
	"graphics.gd/variant/Rect2"
	"graphics.gd/variant/Rect2i"
	"graphics.gd/variant/String"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector3i"
	"graphics.gd/variant/Vector4"
	"graphics.gd/variant/Vector4i"
)

// The engine's binary serialization of a variant (its var_to_bytes) is a
// 32-bit header, the type in its low byte and flags from bit 16, followed by
// the value. Everything is little-endian and padded to four bytes.
const (
	// encodeFlag64 marks an integer or a float that takes eight bytes, and a
	// value whose reals are 64-bit floats.
	encodeFlag64 = 1 << 16
	// encodeFlagObjectAsID marks an object that is encoded as its instance ID.
	encodeFlagObjectAsID = 1 << 16

	// A typed array says what its elements are in two bits from bit 16, and
	// a typed dictionary what its keys and values are in two bits each, from
	// bits 16 and 18.
	containerKindMask      = 0b11
	containerKindBuiltin   = 1 // followed by a variant type
	containerKindClassName = 2 // followed by a class name
	containerKindScript    = 3 // followed by the path of a script

	// nodePathNames is set in the first word of a node path, with the number
	// of names it has.
	nodePathNames = 1 << 31
	// sharedContainer is set in the length of an array or a dictionary that
	// is shared (which no longer means anything).
	sharedContainer = 1 << 31
)

// realFlag is the flag in the header of a value that is made of reals, which
// are 64-bit floats with precision_double.
const realFlag = uint32(unsafe.Sizeof(Float.X(0))/8) * encodeFlag64

// Marshal encodes a value the way the engine serializes a variant, so that
// its bytes_to_var decodes it. Integers and floats of any size are accepted,
// as are strings, the vector and matrix types, colors, node paths, RIDs,
// []any for an array, map[any]any for a dictionary, and slices of bytes,
// int32, int64, float32, float64, strings, vectors and colors for the packed
// arrays. Objects, callables and signals are not.
func Marshal(value any) ([]byte, error) { //gd:var_to_bytes var_to_bytes_with_objects
	return appendVariant(nil, value)
}

func appendHeader(buf []byte, vtype Type, flags uint32) []byte {
	return binary.LittleEndian.AppendUint32(buf, uint32(vtype)|flags)
}

// appendInt appends an integer, in four bytes if it fits.
func appendInt(buf []byte, value int64) []byte {
	if value < math.MinInt32 || value > math.MaxInt32 {
		buf = appendHeader(buf, TypeInt, encodeFlag64)
		return binary.LittleEndian.AppendUint64(buf, uint64(value))
	}
	buf = appendHeader(buf, TypeInt, 0)
	return binary.LittleEndian.AppendUint32(buf, uint32(int32(value)))
}

// appendFloat appends a float, in four bytes if that loses nothing.
func appendFloat(buf []byte, value float64) []byte {
	if float64(float32(value)) != value {
		buf = appendHeader(buf, TypeFloat, encodeFlag64)
		return binary.LittleEndian.AppendUint64(buf, math.Float64bits(value))
	}
	buf = appendHeader(buf, TypeFloat, 0)
	return binary.LittleEndian.AppendUint32(buf, math.Float32bits(float32(value)))
}

// appendPadding pads to a multiple of four bytes, after length of them.
func appendPadding(buf []byte, length int) []byte {
	for ; length%4 != 0; length++ {
		buf = append(buf, 0)
	}
	return buf
}

// appendString appends a string: its length, its bytes and padding.
func appendString(buf []byte, s string) []byte {
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(s)))
	buf = append(buf, s...)
	return appendPadding(buf, len(s))
}

// appendMemory appends size bytes of a value that is laid out in memory as it
// is encoded: reals, 32-bit floats or integers, one after another.
func appendMemory(buf []byte, ptr unsafe.Pointer, size uintptr) []byte {
	if size == 0 {
		return buf
	}
	return append(buf, unsafe.Slice((*byte)(ptr), size)...)
}

// appendValue appends a header and a value that is laid out in memory as it
// is encoded.
func appendValue[T any](buf []byte, vtype Type, flags uint32, value T) []byte {
	buf = appendHeader(buf, vtype, flags)
	return appendMemory(buf, unsafe.Pointer(&value), unsafe.Sizeof(value))
}

// appendPacked appends a header, a length and elements that are laid out in
// memory as they are encoded.
func appendPacked[T any](buf []byte, vtype Type, flags uint32, values []T) []byte {
	buf = appendHeader(buf, vtype, flags)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(values)))
	return appendMemory(buf, unsafe.Pointer(unsafe.SliceData(values)), uintptr(len(values))*unsafe.Sizeof([1]T{}[0]))
}

// appendNodePath appends a node path: how many names and subnames it has,
// whether it is absolute, and each name and subname as a string.
func appendNodePath(buf []byte, path string) []byte {
	var flags uint32
	if strings.HasPrefix(path, "/") {
		flags = 1 // absolute
		path = path[1:]
	}
	path, properties, _ := strings.Cut(path, ":")
	var names, subnames []string
	if path != "" {
		names = strings.Split(path, "/")
	}
	if properties != "" {
		subnames = strings.Split(properties, ":")
	}
	buf = appendHeader(buf, TypeNodePath, 0)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(names))|nodePathNames)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(subnames)))
	buf = binary.LittleEndian.AppendUint32(buf, flags)
	for _, name := range names {
		buf = appendString(buf, name)
	}
	for _, name := range subnames {
		buf = appendString(buf, name)
	}
	return buf
}

func appendVariant(buf []byte, value any) ([]byte, error) {
	switch value := value.(type) {
	case nil:
		return appendHeader(buf, TypeNil, 0), nil
	case Any:
		return appendVariant(buf, value.Interface())
	case bool:
		buf = appendHeader(buf, TypeBool, 0)
		if value {
			return binary.LittleEndian.AppendUint32(buf, 1), nil
		}
		return binary.LittleEndian.AppendUint32(buf, 0), nil
	case int8:
		return appendInt(buf, int64(value)), nil
	case int16:
		return appendInt(buf, int64(value)), nil
	case int32:
		return appendInt(buf, int64(value)), nil
	case int64:
		return appendInt(buf, value), nil
	case int:
		return appendInt(buf, int64(value)), nil
	case uint8:
		return appendInt(buf, int64(value)), nil
	case uint16:
		return appendInt(buf, int64(value)), nil
	case uint32:
		return appendInt(buf, int64(value)), nil
	case uint64:
		return appendInt(buf, int64(value)), nil
	case uint:
		return appendInt(buf, int64(value)), nil
	case float32:
		return appendFloat(buf, float64(value)), nil
	case float64:
		return appendFloat(buf, value), nil
	case string:
		return appendString(appendHeader(buf, TypeString, 0), value), nil
	case String.Readable:
		return appendString(appendHeader(buf, TypeString, 0), value.String()), nil
	case String.Name:
		return appendString(appendHeader(buf, TypeStringName, 0), value.String()), nil
	case Path.ToNode:
		return appendNodePath(buf, value.String()), nil
	case Vector2.XY:
		return appendValue(buf, TypeVector2, realFlag, value), nil
	case Vector2i.XY:
		return appendValue(buf, TypeVector2i, 0, value), nil
	case Rect2.PositionSize:
		return appendValue(buf, TypeRect2, realFlag, value), nil
	case Rect2i.PositionSize:
		return appendValue(buf, TypeRect2i, 0, value), nil
	case Vector3.XYZ:
		return appendValue(buf, TypeVector3, realFlag, value), nil
	case Vector3i.XYZ:
		return appendValue(buf, TypeVector3i, 0, value), nil
	case Transform2D.OriginXY:
		return appendValue(buf, TypeTransform2D, realFlag, value), nil
	case Vector4.XYZW:
		return appendValue(buf, TypeVector4, realFlag, value), nil
	case Vector4i.XYZW:
		return appendValue(buf, TypeVector4i, 0, value), nil
	case Plane.NormalD:
		return appendValue(buf, TypePlane, realFlag, value), nil
	case Quaternion.IJKX:
		return appendValue(buf, TypeQuaternion, realFlag, value), nil
	case AABB.PositionSize:
		return appendValue(buf, TypeAABB, realFlag, value), nil
	case Basis.XYZ:
		// a basis is encoded by row, and held here by column.
		return appendValue(buf, TypeBasis, realFlag, Basis.Transposed(value)), nil
	case Transform3D.BasisOrigin:
		value.Basis = Basis.Transposed(value.Basis)
		return appendValue(buf, TypeTransform3D, realFlag, value), nil
	case Projection.XYZW:
		return appendValue(buf, TypeProjection, realFlag, value), nil
	case Color.RGBA:
		return appendValue(buf, TypeColor, 0, value), nil // 32-bit floats, whatever the precision
	case RID.Any:
		return binary.LittleEndian.AppendUint64(appendHeader(buf, TypeRID, 0), uint64(value)), nil
	case map[any]any:
		buf = appendHeader(buf, TypeDictionary, 0)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(value)))
		for key, val := range value {
			var err error
			if buf, err = appendVariant(buf, key); err != nil {
				return nil, err
			}
			if buf, err = appendVariant(buf, val); err != nil {
				return nil, err
			}
		}
		return buf, nil
	case []any:
		buf = appendHeader(buf, TypeArray, 0)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(value)))
		for _, val := range value {
			var err error
			if buf, err = appendVariant(buf, val); err != nil {
				return nil, err
			}
		}
		return buf, nil
	case []byte:
		buf = appendPacked(buf, TypePackedByteArray, 0, value)
		return appendPadding(buf, len(value)), nil
	case []int32:
		return appendPacked(buf, TypePackedInt32Array, 0, value), nil
	case []int64:
		return appendPacked(buf, TypePackedInt64Array, 0, value), nil
	case []float32:
		return appendPacked(buf, TypePackedFloat32Array, 0, value), nil
	case []float64:
		return appendPacked(buf, TypePackedFloat64Array, 0, value), nil
	case []string:
		buf = appendHeader(buf, TypePackedStringArray, 0)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(len(value)))
		for _, s := range value {
			// each with its terminator, which its length counts.
			buf = binary.LittleEndian.AppendUint32(buf, uint32(len(s)+1))
			buf = append(buf, s...)
			buf = append(buf, 0)
			buf = appendPadding(buf, len(s)+1)
		}
		return buf, nil
	case []Vector2.XY:
		return appendPacked(buf, TypePackedVector2Array, realFlag, value), nil
	case []Vector3.XYZ:
		return appendPacked(buf, TypePackedVector3Array, realFlag, value), nil
	case []Color.RGBA:
		return appendPacked(buf, TypePackedColorArray, 0, value), nil
	case []Vector4.XYZW:
		return appendPacked(buf, TypePackedVector4Array, realFlag, value), nil
	default:
		return nil, fmt.Errorf("variant.Marshal: unsupported type %T", value)
	}
}
