package variant

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"reflect"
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

var errShort = errors.New("variant.Unmarshal: unexpected end of data")

// decoder reads the engine's binary serialization of a variant (see
// encode.go) from the front of data.
type decoder struct {
	data []byte
	read int // bytes read so far
	err  error
}

// take returns the next n bytes, nil if there are not that many.
func (d *decoder) take(n int) []byte {
	if d.err != nil {
		return nil
	}
	if n < 0 || n > len(d.data) {
		d.err = errShort
		return nil
	}
	taken := d.data[:n]
	d.data = d.data[n:]
	d.read += n
	return taken
}

func (d *decoder) uint32() uint32 {
	if b := d.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (d *decoder) uint64() uint64 {
	if b := d.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// padding skips to a multiple of four bytes, after length of them.
func (d *decoder) padding(length int) {
	if length%4 != 0 {
		d.take(4 - length%4)
	}
}

// string reads a string: its length, its bytes and padding.
func (d *decoder) string() string {
	length := int(d.uint32())
	s := string(d.take(length))
	d.padding(length)
	return s
}

// length reads a number of elements, each of which takes at least size
// bytes of what is left: a length that the data cannot hold is an error,
// before anything is allocated for it.
func (d *decoder) length(size int) int {
	length := int(d.uint32() &^ sharedContainer)
	if d.err == nil && length > len(d.data)/size {
		d.err = errShort
		return 0
	}
	return length
}

// memory reads a T that is laid out in memory as it is encoded.
func memory[T any](d *decoder) (value T) {
	if b := d.take(int(unsafe.Sizeof(value))); b != nil && len(b) > 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&value)), len(b)), b)
	}
	return value
}

// reals reads a T that is made of reals, which are 64-bit floats in the
// data if the flags say so and 32-bit floats otherwise: either way they are
// converted to the precision that this program has.
func reals[T any](d *decoder, flags uint32) (value T) {
	if (flags&encodeFlag64 != 0) == (unsafe.Sizeof(Float.X(0)) == 8) {
		return memory[T](d)
	}
	into := unsafe.Slice((*Float.X)(unsafe.Pointer(&value)), unsafe.Sizeof(value)/unsafe.Sizeof(Float.X(0)))
	for i := range into {
		if flags&encodeFlag64 != 0 {
			into[i] = Float.X(math.Float64frombits(d.uint64()))
		} else {
			into[i] = Float.X(math.Float32frombits(d.uint32()))
		}
	}
	return value
}

// packed reads a length and that many Ts, each laid out in memory as it is
// encoded.
func packed[T any](d *decoder) []T {
	values := make([]T, d.length(int(unsafe.Sizeof([1]T{}[0]))))
	if size := len(values) * int(unsafe.Sizeof([1]T{}[0])); size > 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(values))), size), d.take(size))
	}
	return values
}

// packedReals reads a length and that many Ts, each made of reals.
func packedReals[T any](d *decoder, flags uint32) []T {
	if (flags&encodeFlag64 != 0) == (unsafe.Sizeof(Float.X(0)) == 8) {
		return packed[T](d)
	}
	count := int(unsafe.Sizeof([1]T{}[0]) / unsafe.Sizeof(Float.X(0)))
	width := 4
	if flags&encodeFlag64 != 0 {
		width = 8
	}
	values := make([]T, d.length(count*width))
	for i := range values {
		values[i] = reals[T](d, flags)
	}
	return values
}

// containerType skips what a typed array or dictionary says its elements
// are, which nothing here keeps.
func (d *decoder) containerType(kind uint32) {
	switch kind & containerKindMask {
	case containerKindBuiltin:
		d.uint32()
	case containerKindClassName, containerKindScript:
		d.string()
	}
}

func (d *decoder) nodePath() Path.ToNode {
	first := d.uint32()
	if first&nodePathNames == 0 {
		// the old format: the path as a string, of this length.
		s := string(d.take(int(first)))
		d.padding(int(first))
		return Path.ToNode(String.New(s))
	}
	names := int(first &^ nodePathNames)
	subnames := int(d.uint32())
	absolute := d.uint32()&1 != 0
	var path strings.Builder
	if absolute {
		path.WriteByte('/')
	}
	for i := 0; i < names && d.err == nil; i++ {
		if i > 0 {
			path.WriteByte('/')
		}
		path.WriteString(d.string())
	}
	for i := 0; i < subnames && d.err == nil; i++ {
		path.WriteByte(':')
		path.WriteString(d.string())
	}
	return Path.ToNode(String.New(path.String()))
}

// value reads one variant.
func (d *decoder) value() any {
	header := d.uint32()
	if d.err != nil {
		return nil
	}
	flags := header &^ 0xFFFF
	switch vtype := Type(header & 0xFF); vtype {
	case TypeNil:
		return nil
	case TypeBool:
		return d.uint32() != 0
	case TypeInt:
		if flags&encodeFlag64 != 0 {
			return int64(d.uint64())
		}
		return int64(int32(d.uint32()))
	case TypeFloat:
		if flags&encodeFlag64 != 0 {
			return math.Float64frombits(d.uint64())
		}
		return float64(math.Float32frombits(d.uint32()))
	case TypeString:
		return d.string()
	case TypeVector2:
		return reals[Vector2.XY](d, flags)
	case TypeVector2i:
		return memory[Vector2i.XY](d)
	case TypeRect2:
		return reals[Rect2.PositionSize](d, flags)
	case TypeRect2i:
		return memory[Rect2i.PositionSize](d)
	case TypeVector3:
		return reals[Vector3.XYZ](d, flags)
	case TypeVector3i:
		return memory[Vector3i.XYZ](d)
	case TypeTransform2D:
		return reals[Transform2D.OriginXY](d, flags)
	case TypeVector4:
		return reals[Vector4.XYZW](d, flags)
	case TypeVector4i:
		return memory[Vector4i.XYZW](d)
	case TypePlane:
		return reals[Plane.NormalD](d, flags)
	case TypeQuaternion:
		return reals[Quaternion.IJKX](d, flags)
	case TypeAABB:
		return reals[AABB.PositionSize](d, flags)
	case TypeBasis:
		// a basis is encoded by row, and held here by column.
		return Basis.Transposed(reals[Basis.XYZ](d, flags))
	case TypeTransform3D:
		transform := reals[Transform3D.BasisOrigin](d, flags)
		transform.Basis = Basis.Transposed(transform.Basis)
		return transform
	case TypeProjection:
		return reals[Projection.XYZW](d, flags)
	case TypeColor:
		return memory[Color.RGBA](d) // 32-bit floats, whatever the precision
	case TypeStringName:
		return String.Name(String.New(d.string()))
	case TypeNodePath:
		return d.nodePath()
	case TypeRID:
		return RID.Any(d.uint64())
	case TypeObject:
		// an object cannot be made here: what was encoded of it is skipped.
		if flags&encodeFlagObjectAsID != 0 {
			d.uint64()
			return nil
		}
		if class := d.string(); class == "" {
			return nil
		}
		for range d.length(8) {
			d.string()
			d.value()
		}
		return nil
	case TypeCallable:
		return nil // nothing is encoded of a callable
	case TypeSignal:
		d.string()
		d.uint64()
		return nil
	case TypeDictionary:
		d.containerType(flags >> 16)
		d.containerType(flags >> 18)
		length := d.length(8)
		dictionary := make(map[any]any, length)
		for i := 0; i < length && d.err == nil; i++ {
			key := d.value()
			if key != nil && !reflect.TypeOf(key).Comparable() {
				d.err = fmt.Errorf("variant.Unmarshal: a %T cannot be the key of a map", key)
				return nil
			}
			dictionary[key] = d.value()
		}
		return dictionary
	case TypeArray:
		d.containerType(flags >> 16)
		array := make([]any, d.length(4))
		for i := 0; i < len(array) && d.err == nil; i++ {
			array[i] = d.value()
		}
		return array
	case TypePackedByteArray:
		bytes := packed[byte](d)
		d.padding(len(bytes))
		return bytes
	case TypePackedInt32Array:
		return packed[int32](d)
	case TypePackedInt64Array:
		return packed[int64](d)
	case TypePackedFloat32Array:
		return packed[float32](d)
	case TypePackedFloat64Array:
		return packed[float64](d)
	case TypePackedStringArray:
		strs := make([]string, d.length(4))
		for i := 0; i < len(strs) && d.err == nil; i++ {
			// each with its terminator, which its length counts.
			strs[i], _, _ = strings.Cut(d.string(), "\x00")
		}
		return strs
	case TypePackedVector2Array:
		return packedReals[Vector2.XY](d, flags)
	case TypePackedVector3Array:
		return packedReals[Vector3.XYZ](d, flags)
	case TypePackedColorArray:
		return packed[Color.RGBA](d)
	case TypePackedVector4Array:
		return packedReals[Vector4.XYZW](d, flags)
	default:
		d.err = fmt.Errorf("variant.Unmarshal: unknown type %d", vtype)
		return nil
	}
}

// UnmarshalAny decodes a value from the engine's serialization of a variant,
// what its var_to_bytes returns and [Marshal] does. Integers are int64 and
// floats float64, an array is a []any, a dictionary a map[any]any and a
// packed array a slice. Objects, callables and signals decode as nil.
func UnmarshalAny(data []byte) (any, error) { //gd:bytes_to_var bytes_to_var_with_objects
	d := decoder{data: data}
	value := d.value()
	if d.err != nil {
		return nil, d.err
	}
	return value, nil
}

// UnmarshalSize returns the number of bytes that the value encoded at the
// start of data takes.
func UnmarshalSize(data []byte) (uintptr, error) {
	d := decoder{data: data}
	d.value()
	if d.err != nil {
		return 0, d.err
	}
	return uintptr(d.read), nil
}
