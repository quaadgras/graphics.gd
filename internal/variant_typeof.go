package gd

import (
	"reflect"
	"unsafe"

	"graphics.gd/internal/gdreference"
	VariantPkg "graphics.gd/variant"
	ArrayType "graphics.gd/variant/Array"
	CallableType "graphics.gd/variant/Callable"
	DictionaryType "graphics.gd/variant/Dictionary"
	FloatType "graphics.gd/variant/Float"
	PackedType "graphics.gd/variant/Packed"
	"graphics.gd/variant/Path"
	SignalType "graphics.gd/variant/Signal"
	StringType "graphics.gd/variant/String"
)

func ConvieniantGoTypeOf(vtype VariantPkg.Type) reflect.Type {
	switch vtype {
	case VariantPkg.TypeNil:
		return reflect.TypeFor[any]()
	case VariantPkg.TypeBool:
		return reflect.TypeFor[bool]()
	case VariantPkg.TypeInt:
		return reflect.TypeFor[int]()
	case VariantPkg.TypeFloat:
		return reflect.TypeFor[FloatType.X]()
	case VariantPkg.TypeString:
		return reflect.TypeFor[string]()
	case VariantPkg.TypeVector2:
		return reflect.TypeFor[Vector2]()
	case VariantPkg.TypeVector2i:
		return reflect.TypeFor[Vector2i]()
	case VariantPkg.TypeRect2:
		return reflect.TypeFor[Rect2]()
	case VariantPkg.TypeRect2i:
		return reflect.TypeFor[Rect2i]()
	case VariantPkg.TypeVector3:
		return reflect.TypeFor[Vector3]()
	case VariantPkg.TypeVector3i:
		return reflect.TypeFor[Vector3i]()
	case VariantPkg.TypeTransform2D:
		return reflect.TypeFor[Transform2D]()
	case VariantPkg.TypeVector4:
		return reflect.TypeFor[Vector4]()
	case VariantPkg.TypeVector4i:
		return reflect.TypeFor[Vector4i]()
	case VariantPkg.TypePlane:
		return reflect.TypeFor[Plane]()
	case VariantPkg.TypeQuaternion:
		return reflect.TypeFor[Quaternion]()
	case VariantPkg.TypeAABB:
		return reflect.TypeFor[AABB]()
	case VariantPkg.TypeBasis:
		return reflect.TypeFor[Basis]()
	case VariantPkg.TypeTransform3D:
		return reflect.TypeFor[Transform3D]()
	case VariantPkg.TypeProjection:
		return reflect.TypeFor[Projection]()
	case VariantPkg.TypeColor:
		return reflect.TypeFor[Color]()
	case VariantPkg.TypeStringName:
		return reflect.TypeFor[string]()
	case VariantPkg.TypeNodePath:
		return reflect.TypeFor[Path.ToNode]()
	case VariantPkg.TypeRID:
		return reflect.TypeFor[RID]()
	case VariantPkg.TypeObject:
		return reflect.TypeFor[gdreference.Object]()
	case VariantPkg.TypeCallable:
		return reflect.TypeFor[CallableType.Function]()
	case VariantPkg.TypeSignal:
		return reflect.TypeFor[SignalType.Any]()
	case VariantPkg.TypeDictionary:
		return reflect.TypeFor[DictionaryType.Any]()
	case VariantPkg.TypeArray:
		return reflect.TypeFor[ArrayType.Any]()
	case VariantPkg.TypePackedByteArray:
		return reflect.TypeFor[PackedType.Bytes]()
	case VariantPkg.TypePackedInt32Array:
		return reflect.TypeFor[PackedType.Array[int32]]()
	case VariantPkg.TypePackedInt64Array:
		return reflect.TypeFor[PackedType.Array[int64]]()
	case VariantPkg.TypePackedFloat32Array:
		return reflect.TypeFor[PackedType.Array[float32]]()
	case VariantPkg.TypePackedFloat64Array:
		return reflect.TypeFor[PackedType.Array[float64]]()
	case VariantPkg.TypePackedStringArray:
		return reflect.TypeFor[PackedType.Strings]()
	case VariantPkg.TypePackedVector2Array:
		return reflect.TypeFor[PackedType.Array[Vector2]]()
	case VariantPkg.TypePackedVector3Array:
		return reflect.TypeFor[PackedType.Array[Vector3]]()
	case VariantPkg.TypePackedColorArray:
		return reflect.TypeFor[PackedType.Array[Color]]()
	case VariantPkg.TypePackedVector4Array:
		return reflect.TypeFor[PackedType.Array[Vector4]]()
	default:
		return nil
	}
}

func VariantTypeOf(rtype reflect.Type) (vtype VariantPkg.Type, ok bool) {
	if rtype == reflect.TypeFor[error]() {
		return VariantPkg.TypeInt, true
	}
	switch rtype.Kind() {
	case reflect.Bool:
		return VariantPkg.TypeBool, true
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint:
		return VariantPkg.TypeInt, true
	case reflect.Uint64:
		return VariantPkg.TypeRID, true
	case reflect.Float32, reflect.Float64:
		return VariantPkg.TypeFloat, true
	case reflect.Complex64, reflect.Complex128:
		return VariantPkg.TypeVector2, true
	case reflect.Pointer:
		if rtype.Implements(reflect.TypeFor[IsClass]()) {
			return VariantPkg.TypeObject, true
		}
		return VariantTypeOf(rtype.Elem())
	case reflect.Func:
		return VariantPkg.TypeCallable, true
	case reflect.Array:
		if rtype.Implements(reflect.TypeFor[IsClass]()) {
			return VariantPkg.TypeObject, true
		}
		return VariantPkg.TypeArray, true
	case reflect.String:
		if rtype == reflect.TypeFor[Path.ToNode]() {
			return VariantPkg.TypeNodePath, true
		}
		return VariantPkg.TypeString, true
	case reflect.Slice:
		switch rtype.Elem().Kind() {
		case reflect.Uint8:
			return VariantPkg.TypePackedByteArray, true
		case reflect.Int32:
			return VariantPkg.TypePackedInt32Array, true
		case reflect.Int64:
			return VariantPkg.TypePackedInt64Array, true
		case reflect.Float32:
			return VariantPkg.TypePackedFloat32Array, true
		case reflect.Float64:
			return VariantPkg.TypePackedFloat64Array, true
		case reflect.String:
			return VariantPkg.TypePackedStringArray, true
		default:
			switch rtype.Elem() {
			case reflect.TypeFor[Vector2]():
				return VariantPkg.TypePackedVector2Array, true
			case reflect.TypeFor[Vector3]():
				return VariantPkg.TypePackedVector3Array, true
			case reflect.TypeFor[Color]():
				return VariantPkg.TypePackedColorArray, true
			case reflect.TypeFor[Vector4]():
				return VariantPkg.TypePackedVector4Array, true
			default:
				return VariantPkg.TypeArray, true
			}
		}
	case reflect.Map:
		return VariantPkg.TypeDictionary, true
	case reflect.Interface:
		if rtype == reflect.TypeFor[any]() {
			return VariantPkg.TypeNil, true
		}
		return VariantPkg.TypeNil, false
	case reflect.Struct:
		switch rtype {
		case reflect.TypeFor[VariantPkg.Any]():
			return VariantPkg.TypeNil, true
		case reflect.TypeFor[PackedType.Bytes]():
			return VariantPkg.TypePackedByteArray, true
		case reflect.TypeFor[PackedType.Array[int32]]():
			return VariantPkg.TypePackedInt32Array, true
		case reflect.TypeFor[PackedType.Array[int64]]():
			return VariantPkg.TypePackedInt64Array, true
		case reflect.TypeFor[PackedType.Array[float32]]():
			return VariantPkg.TypePackedFloat32Array, true
		case reflect.TypeFor[PackedType.Array[float64]]():
			return VariantPkg.TypePackedFloat64Array, true
		case reflect.TypeFor[PackedType.Strings]():
			return VariantPkg.TypePackedStringArray, true
		case reflect.TypeFor[PackedType.Array[Vector2]]():
			return VariantPkg.TypePackedVector2Array, true
		case reflect.TypeFor[PackedType.Array[Vector3]]():
			return VariantPkg.TypePackedVector3Array, true
		case reflect.TypeFor[PackedType.Array[Color]]():
			return VariantPkg.TypePackedColorArray, true
		case reflect.TypeFor[PackedType.Array[Vector4]]():
			return VariantPkg.TypePackedVector4Array, true
		case reflect.TypeFor[ArrayType.Any]():
			return VariantPkg.TypeArray, true
		case reflect.TypeFor[StringType.Unicode]():
			return VariantPkg.TypeString, true
		case reflect.TypeFor[Path.ToNode]():
			return VariantPkg.TypeNodePath, true
		case reflect.TypeFor[StringType.Name]():
			return VariantPkg.TypeStringName, true
		case reflect.TypeFor[DictionaryType.Any]():
			return VariantPkg.TypeDictionary, true
		case reflect.TypeFor[SignalType.Any]():
			return VariantPkg.TypeSignal, true
		case reflect.TypeFor[[0]Variant]().Elem():
			vtype = VariantPkg.TypeNil
		case reflect.TypeFor[[0]bool]().Elem():
			vtype = VariantPkg.TypeBool
		case reflect.TypeFor[[0]Int]().Elem():
			vtype = VariantPkg.TypeInt
		case reflect.TypeFor[[0]Float]().Elem():
			vtype = VariantPkg.TypeFloat
		case reflect.TypeFor[[0]String]().Elem():
			vtype = VariantPkg.TypeString
		case reflect.TypeFor[[0]Vector2]().Elem():
			vtype = VariantPkg.TypeVector2
		case reflect.TypeFor[[0]Vector2i]().Elem():
			vtype = VariantPkg.TypeVector2i
		case reflect.TypeFor[[0]Rect2]().Elem():
			vtype = VariantPkg.TypeRect2
		case reflect.TypeFor[[0]Rect2i]().Elem():
			vtype = VariantPkg.TypeRect2i
		case reflect.TypeFor[[0]Vector3]().Elem():
			vtype = VariantPkg.TypeVector3
		case reflect.TypeFor[[0]Vector3i]().Elem():
			vtype = VariantPkg.TypeVector3i
		case reflect.TypeFor[[0]Transform2D]().Elem():
			vtype = VariantPkg.TypeTransform2D
		case reflect.TypeFor[[0]Vector4]().Elem():
			vtype = VariantPkg.TypeVector4
		case reflect.TypeFor[[0]Vector4i]().Elem():
			vtype = VariantPkg.TypeVector4i
		case reflect.TypeFor[[0]Plane]().Elem():
			vtype = VariantPkg.TypePlane
		case reflect.TypeFor[[0]Quaternion]().Elem():
			vtype = VariantPkg.TypeQuaternion
		case reflect.TypeFor[[0]AABB]().Elem():
			vtype = VariantPkg.TypeAABB
		case reflect.TypeFor[[0]Basis]().Elem():
			vtype = VariantPkg.TypeBasis
		case reflect.TypeFor[[0]Transform3D]().Elem():
			vtype = VariantPkg.TypeTransform3D
		case reflect.TypeFor[[0]Projection]().Elem():
			vtype = VariantPkg.TypeProjection
		case reflect.TypeFor[[0]Color]().Elem():
			vtype = VariantPkg.TypeColor
		case reflect.TypeFor[[0]StringName]().Elem():
			vtype = VariantPkg.TypeStringName
		case reflect.TypeFor[[0]NodePath]().Elem():
			vtype = VariantPkg.TypeNodePath
		case reflect.TypeFor[[0]RID]().Elem():
			vtype = VariantPkg.TypeRID
		case reflect.TypeFor[[0]gdreference.Object]().Elem():
			vtype = VariantPkg.TypeObject
		case reflect.TypeFor[Callable](), reflect.TypeFor[CallableType.Function]():
			vtype = VariantPkg.TypeCallable
		case reflect.TypeFor[[0]Dictionary]().Elem():
			vtype = VariantPkg.TypeDictionary
		case reflect.TypeFor[[0]Array]().Elem():
			vtype = VariantPkg.TypeArray
		case reflect.TypeFor[[0]PackedByteArray]().Elem():
			vtype = VariantPkg.TypePackedByteArray
		case reflect.TypeFor[[0]PackedInt32Array]().Elem():
			vtype = VariantPkg.TypePackedInt32Array
		case reflect.TypeFor[[0]PackedInt64Array]().Elem():
			vtype = VariantPkg.TypePackedInt64Array
		case reflect.TypeFor[[0]PackedFloat32Array]().Elem():
			vtype = VariantPkg.TypePackedFloat32Array
		case reflect.TypeFor[[0]PackedFloat64Array]().Elem():
			vtype = VariantPkg.TypePackedFloat64Array
		case reflect.TypeFor[[0]PackedStringArray]().Elem():
			vtype = VariantPkg.TypePackedStringArray
		case reflect.TypeFor[[0]PackedVector2Array]().Elem():
			vtype = VariantPkg.TypePackedVector2Array
		case reflect.TypeFor[[0]PackedVector3Array]().Elem():
			vtype = VariantPkg.TypePackedVector3Array
		case reflect.TypeFor[[0]PackedColorArray]().Elem():
			vtype = VariantPkg.TypePackedColorArray
		case reflect.TypeFor[VariantPkg.Any]():
			vtype = VariantPkg.TypeNil
		case reflect.TypeFor[[0]unsafe.Pointer]().Elem():
			vtype = VariantPkg.TypeNil
		case reflect.TypeFor[[0]*ScriptLanguageExtensionProfilingInfo]().Elem():
			vtype = VariantPkg.TypeNil
		default:
			switch {
			case rtype.Implements(reflect.TypeFor[[0]IsClass]().Elem()):
				vtype = VariantPkg.TypeObject
			case reflect.PointerTo(rtype).Implements(reflect.TypeFor[SignalType.Pointer]()):
				vtype = VariantPkg.TypeSignal
			case rtype.Implements(reflect.TypeFor[ArrayType.Interface]()):
				vtype = VariantPkg.TypeArray
			case rtype.Implements(reflect.TypeFor[DictionaryType.Interface]()):
				vtype = VariantPkg.TypeDictionary
			default:
				vtype = VariantPkg.TypeDictionary
			}
		}
		return vtype, true
	default:
		return VariantPkg.TypeNil, false
	}
}
