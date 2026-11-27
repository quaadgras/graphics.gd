//go:build !generate

package gd

import (
	"fmt"
	"reflect"
	"time"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/noescape"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant"
	VariantPkg "graphics.gd/variant"
	ArrayType "graphics.gd/variant/Array"
	BasisType "graphics.gd/variant/Basis"
	CallableType "graphics.gd/variant/Callable"
	DictionaryType "graphics.gd/variant/Dictionary"
	"graphics.gd/variant/Enum"
	"graphics.gd/variant/Euler"
	FloatType "graphics.gd/variant/Float"
	PackedType "graphics.gd/variant/Packed"
	"graphics.gd/variant/Path"
	SignalType "graphics.gd/variant/Signal"
	StringType "graphics.gd/variant/String"
)

// Variant returns a variant from the given value, which must be one of the
// basic godot types defined in the gd package.
func NewVariant(v any) Variant {
	return CutVariant(v, false)
}

// CutVariant is like NewVariant but when cut is true, releases the ownership
// of the given value. Use it on return values passed back to the engine.
//
// used to fix cases of https://github.com/quaadgras/graphics.gd/issues/147
func CutVariant(v any, cut bool) Variant {
	if v == nil {
		return Variant{}
	}
	var ret gdextension.Variant
	if enum, ok := v.(Enum.Any); ok {
		v = enum.Int()
	}
	rtype := reflect.TypeOf(v)
	value := reflect.ValueOf(v)
	switch rtype.Kind() {
	case reflect.Bool:
		var arg = value.Bool()
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeBool, gdextension.SizeBool, unsafe.Pointer(&arg))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var arg = Int(value.Int())
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeInt, gdextension.SizeInt, unsafe.Pointer(&arg))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		var arg = Int(value.Uint())
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeInt, gdextension.SizeInt, unsafe.Pointer(&arg))
	case reflect.Uint64:
		if instance := value.MethodByName("Instance"); instance.IsValid() && instance.Type().NumOut() == 2 && instance.Type().NumIn() == 0 {
			result := instance.Call(nil)
			if !result[1].Bool() {
				return Variant{}
			}
			obj := result[0].Interface().(IsClass).AsObject()
			if gdreference.GetObject(gdreference.Object(obj[0])) == 0 {
				return Variant{}
			}
			var arg = gdreference.CutObject(gdreference.Object(obj[0]), cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeObject, gdextension.SizeObject, unsafe.Pointer(&arg))
		} else {
			var arg = RID(value.Uint())
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeRID, gdextension.SizeRID, unsafe.Pointer(&arg))
		}
	case reflect.Float32, reflect.Float64:
		var arg = Float(value.Float())
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeFloat, gdextension.SizeFloat, unsafe.Pointer(&arg))
	case reflect.Complex64, reflect.Complex128:
		var arg = Vector2{
			X: FloatType.X(real(value.Complex())),
			Y: FloatType.X(imag(value.Complex())),
		}
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector2, gdextension.SizeVector2, unsafe.Pointer(&arg))
	case reflect.Pointer:
		if value.IsNil() {
			return Variant{}
		}
		if rtype.Implements(reflect.TypeFor[[0]IsClass]().Elem()) {
			obj := value.Interface().(IsClass).AsObject()
			if gdreference.GetObject(obj[0]) == 0 {
				return Variant{}
			}
			var arg = gdreference.GetObject(obj[0])
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeObject, gdextension.SizeObject, unsafe.Pointer(&arg))
		} else {
			return NewVariant(value.Elem().Interface())
		}
	case reflect.Array:
		if rtype.Elem().Implements(reflect.TypeFor[ObjectAny]()) {
			rtype = rtype.Elem()
			value = value.Index(0)
		}
		if rtype.Implements(reflect.TypeFor[ObjectAny]()) {
			anyobj, _ := reflect.TypeAssert[ObjectAny](value)
			obj := anyobj.AsObject()
			if gdreference.GetObject(obj[0]) == 0 {
				return Variant{}
			}
			var arg = gdreference.CutObject(obj[0], cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeObject, gdextension.SizeObject, unsafe.Pointer(&arg))
		} else {
			var arg = pointers.Cut(newArray(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeArray, gdextension.SizeArray, unsafe.Pointer(&arg))
		}
	case reflect.Slice:
		switch value := value.Interface().(type) {
		case []byte:
			var arg = pointers.Cut(NewPackedByteSlice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedByteArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []int32:
			var arg = pointers.Cut(NewPackedInt32Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []int64:
			var arg = pointers.Cut(NewPackedInt64Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []float32:
			var arg = pointers.Cut(NewPackedFloat32Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []float64:
			var arg = pointers.Cut(NewPackedFloat64Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []string:
			var arg = pointers.Cut(NewPackedStringSlice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedStringArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []StringType.Unicode:
			var arg = pointers.Cut(NewPackedReadableStringSlice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedStringArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []Vector2:
			var arg = pointers.Cut(NewPackedVector2Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector2Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []Vector3:
			var arg = pointers.Cut(NewPackedVector3Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector3Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []Color:
			var arg = pointers.Cut(NewPackedColorSlice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedColorArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case []Vector4:
			var arg = pointers.Cut(NewPackedVector4Slice(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector4Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		default:
			var arg = pointers.Cut(newArray(reflect.ValueOf(value)), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeArray, gdextension.SizeArray, unsafe.Pointer(&arg))
		}
	case reflect.Func:
		if value.IsNil() {
			return Variant{}
		}
		var arg = gdextension.Callable(pointers.Get(NewCallable(value)))
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeCallable, gdextension.SizeCallable, unsafe.Pointer(&arg))
	case reflect.Map:
		if value.IsNil() {
			return Variant{}
		}
		var arg = pointers.Cut(newDictionary(value), cut)
		((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeDictionary, gdextension.SizeDictionary, unsafe.Pointer(&arg))
	case reflect.String:
		switch rtype {
		case reflect.TypeFor[Path.ToNode]():
			var s = NewString(value.String()).NodePath()
			var arg = pointers.Cut(s, true)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeNodePath, gdextension.SizeNodePath, unsafe.Pointer(&arg))
		case reflect.TypeFor[StringType.Name]():
			var s = NewStringName(value.String())
			var arg = pointers.Cut(s, true)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeStringName, gdextension.SizeStringName, unsafe.Pointer(&arg))
		case reflect.TypeFor[StringType.Unicode]():
			var s = NewString(value.String())
			var arg = pointers.Cut(s, true)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeString, gdextension.SizeString, unsafe.Pointer(&arg))
		default:
			var s = NewString(value.String())
			var arg = pointers.Cut(s, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeString, gdextension.SizeString, unsafe.Pointer(&arg))
		}
	case reflect.Struct:
		switch val := v.(type) {
		case PackedType.Bytes:
			var arg = pointers.Cut(InternalPacked[PackedByteArray, byte](PackedType.Array[byte](val.Array)), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedByteArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[byte]:
			var arg = pointers.Cut(InternalPacked[PackedByteArray, byte](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedByteArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[int32]:
			var arg = pointers.Cut(InternalPacked[PackedInt32Array, int32](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[int64]:
			var arg = pointers.Cut(InternalPacked[PackedInt64Array, int64](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[float32]:
			var arg = pointers.Cut(InternalPacked[PackedFloat32Array, float32](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[float64]:
			var arg = pointers.Cut(InternalPacked[PackedFloat64Array, float64](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Strings:
			var arg = pointers.Cut(InternalPackedStrings(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedStringArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[Vector2]:
			var arg = pointers.Cut(InternalPacked[PackedVector2Array, Vector2](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector2Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[Vector3]:
			var arg = pointers.Cut(InternalPacked[PackedVector3Array, Vector3](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector3Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[Color]:
			var arg = pointers.Cut(InternalPacked[PackedColorArray, Color](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedColorArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedType.Array[Vector4]:
			var arg = pointers.Cut(InternalPacked[PackedVector4Array, Vector4](val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector4Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case ArrayType.Any:
			var arg = pointers.Cut(InternalArray(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeArray, gdextension.SizeArray, unsafe.Pointer(&arg))
		case ArrayType.Interface:
			var arg = pointers.Cut(InternalArray(val.Any()), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeArray, gdextension.SizeArray, unsafe.Pointer(&arg))
		case DictionaryType.Any:
			var arg = pointers.Cut(InternalDictionary(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeDictionary, gdextension.SizeDictionary, unsafe.Pointer(&arg))
		case DictionaryType.Interface:
			var arg = pointers.Cut(InternalDictionary(val.Any()), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeDictionary, gdextension.SizeDictionary, unsafe.Pointer(&arg))
		case StringType.Unicode:
			var arg = pointers.Cut(InternalString(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeString, gdextension.SizeString, unsafe.Pointer(&arg))
		case Path.ToNode:
			var arg = pointers.Cut(InternalNodePath(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeNodePath, gdextension.SizeNodePath, unsafe.Pointer(&arg))
		case StringType.Name:
			var arg = pointers.Cut(InternalStringName(val), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeStringName, gdextension.SizeStringName, unsafe.Pointer(&arg))
		case CallableType.Function:
			var arg = gdextension.Callable(pointers.Cut(InternalCallable(val), cut))
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeCallable, gdextension.SizeCallable, unsafe.Pointer(&arg))
		case SignalType.Any:
			var arg = gdextension.Signal(pointers.Cut(InternalSignal(val), cut))
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeSignal, gdextension.SizeSignal, unsafe.Pointer(&arg))
		case Variant:
			return val
		case VariantPkg.Any:
			// Prefer the value's Go representation so local Anys (and proxy-backed
			// ones after Interface/ConvenientInterface) rebuild a fresh engine
			// variant. Extracting a shared proxy handle and Copy/End-ing it has
			// caused wasm memory corruption when the same handle was still live.
			return CutVariant(val.Interface(), cut)
		case Vector2:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector2, gdextension.SizeVector2, unsafe.Pointer(&arg))
		case Vector2i:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector2i, gdextension.SizeVector2i, unsafe.Pointer(&arg))
		case Rect2:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeRect2, gdextension.SizeRect2, unsafe.Pointer(&arg))
		case Rect2i:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeRect2i, gdextension.SizeRect2i, unsafe.Pointer(&arg))
		case Vector3:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector3, gdextension.SizeVector3, unsafe.Pointer(&arg))
		case Euler.Radians:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector3, gdextension.SizeVector3, unsafe.Pointer(&arg))
		case Euler.Degrees:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector3, gdextension.SizeVector3, unsafe.Pointer(&arg))
		case Vector3i:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector3i, gdextension.SizeVector3i, unsafe.Pointer(&arg))
		case Transform2D:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeTransform2D, gdextension.SizeTransform2D, unsafe.Pointer(&arg))
		case Vector4:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector4, gdextension.SizeVector4, unsafe.Pointer(&arg))
		case Vector4i:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeVector4i, gdextension.SizeVector4i, unsafe.Pointer(&arg))
		case Plane:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePlane, gdextension.SizePlane, unsafe.Pointer(&arg))
		case Quaternion:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeQuaternion, gdextension.SizeQuaternion, unsafe.Pointer(&arg))
		case AABB:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeAABB, gdextension.SizeAABB, unsafe.Pointer(&arg))
		case Basis:
			var arg = BasisType.Transposed(val)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeBasis, gdextension.SizeBasis, unsafe.Pointer(&arg))
		case Transform3D:
			var arg = Transposed(val)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeTransform3D, gdextension.SizeTransform3D, unsafe.Pointer(&arg))
		case Projection:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeProjection, gdextension.SizeProjection, unsafe.Pointer(&arg))
		case Color:
			var arg = val
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeColor, gdextension.SizeColor, unsafe.Pointer(&arg))
		case String:
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeString, gdextension.SizeString, unsafe.Pointer(&arg))
		case StringName:
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeStringName, gdextension.SizeStringName, unsafe.Pointer(&arg))
		case NodePath:
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeNodePath, gdextension.SizeNodePath, unsafe.Pointer(&arg))
		case gdreference.Object:
			var arg = gdreference.CutObject(val, cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeObject, gdextension.SizeObject, unsafe.Pointer(&arg))
		case Callable:
			if pointers.Get(val) == ([2]uint64{}) {
				return Variant{}
			}
			var arg = gdextension.Callable(pointers.Cut(val, cut))
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeCallable, gdextension.SizeCallable, unsafe.Pointer(&arg))
		case Signal:
			if pointers.Get(val) == ([2]uint64{}) {
				return Variant{}
			}
			var arg = gdextension.Signal(pointers.Cut(val, cut))
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeSignal, gdextension.SizeSignal, unsafe.Pointer(&arg))
		case Dictionary:
			if pointers.Get(val) == (gdextension.Dictionary{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeDictionary, gdextension.SizeDictionary, unsafe.Pointer(&arg))
		case Array:
			if pointers.Get(val) == (gdextension.Array{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeArray, gdextension.SizeArray, unsafe.Pointer(&arg))
		case PackedByteArray:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedByteArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedInt32Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedInt64Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedInt64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedFloat32Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat32Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedFloat64Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedFloat64Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedStringArray:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedStringArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedVector2Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector2Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedVector3Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector3Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedVector4Array:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedVector4Array, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case PackedColorArray:
			if pointers.Get(val) == (PackedPointers{}) {
				return Variant{}
			}
			var arg = pointers.Cut(val, cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypePackedColorArray, gdextension.SizePackedArray, unsafe.Pointer(&arg))
		case time.Time:
			var arg = val.UnixNano()
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeInt, gdextension.SizeInt, unsafe.Pointer(&arg))
		default:
			var arg = pointers.Cut(newDictionary(value), cut)
			((*noescape.Variant)(&ret)).LoadNative(gdextension.TypeDictionary, gdextension.SizeDictionary, unsafe.Pointer(&arg))
		}

	default:
		panic("gd.Variant: unsupported type " + reflect.TypeOf(v).String())
	}
	if cut {
		return pointers.Let[Variant]([3]uint64(ret))
	} else {
		return pointers.New[Variant]([3]uint64(ret))
	}
}

func newDictionary(val reflect.Value) Dictionary {
	var dict = NewDictionary()
	switch val.Kind() {
	case reflect.Map:
		for _, key := range val.MapKeys() {
			dict.SetIndex(NewVariant(key.Interface()), NewVariant(val.MapIndex(key).Interface()))
		}
	case reflect.Struct:
		for field, rvalue := range val.Fields() {
			if !field.IsExported() {
				continue
			}
			name := field.Name
			if tag := field.Tag.Get("gd"); tag != "" {
				name = tag
			}
			dict.SetIndex(NewVariant(name), NewVariant(rvalue.Interface()))
		}
	}
	return dict
}

func newArray(val reflect.Value) Array {
	vtype, ok := VariantTypeOf(val.Type().Elem())
	if !ok {
		panic("gd.Variant: unsupported array element type " + val.Type().Elem().String())
	}
	var array = NewArray()
	gdcast.Array(pointers.Get(array)).SetTyped(variant.Type(vtype), gdunsafe.StringName{}, gdunsafe.Variant{})
	array.Resize(Int(val.Len()))
	for i := 0; i < val.Len(); i++ {
		array.SetIndex(Int(i), NewVariant(val.Index(i).Interface()))
	}
	return array
}

// Interface returns the variant's value as one of the the native Godot values
// (as defined) in the gd package.
func (variant Variant) Interface() any {
	switch vtype := variant.Type(); vtype {
	case gdextension.TypeNil:
		return nil
	case gdextension.TypeBool:
		return variantAsValueType[bool](variant, vtype)
	case gdextension.TypeInt:
		return variantAsValueType[Int](variant, vtype)
	case gdextension.TypeFloat:
		return variantAsValueType[Float](variant, vtype)
	case gdextension.TypeString:
		s := variantAsPointerType[String](variant, vtype)
		return StringType.Via(WrapString(s))
	case gdextension.TypeVector2:
		return variantAsValueType[Vector2](variant, vtype)
	case gdextension.TypeVector2i:
		return variantAsValueType[Vector2i](variant, vtype)
	case gdextension.TypeRect2:
		return variantAsValueType[Rect2](variant, vtype)
	case gdextension.TypeRect2i:
		return variantAsValueType[Rect2i](variant, vtype)
	case gdextension.TypeVector3:
		return variantAsValueType[Vector3](variant, vtype)
	case gdextension.TypeVector3i:
		return variantAsValueType[Vector3i](variant, vtype)
	case gdextension.TypeTransform2D:
		return variantAsValueType[Transform2D](variant, vtype)
	case gdextension.TypeVector4:
		return variantAsValueType[Vector4](variant, vtype)
	case gdextension.TypeVector4i:
		return variantAsValueType[Vector4i](variant, vtype)
	case gdextension.TypePlane:
		return variantAsValueType[Plane](variant, vtype)
	case gdextension.TypeQuaternion:
		return variantAsValueType[Quaternion](variant, vtype)
	case gdextension.TypeAABB:
		return variantAsValueType[AABB](variant, vtype)
	case gdextension.TypeBasis:
		return BasisType.Transposed(variantAsValueType[Basis](variant, vtype))
	case gdextension.TypeTransform3D:
		return Transposed(variantAsValueType[Transform3D](variant, vtype))
	case gdextension.TypeProjection:
		return variantAsValueType[Projection](variant, vtype)
	case gdextension.TypeColor:
		return variantAsValueType[Color](variant, vtype)
	case gdextension.TypeStringName:
		s := variantAsPointerType[StringName](variant, vtype)
		return StringType.Name(StringType.Via(WrapStringName(s)))
	case gdextension.TypeNodePath:
		s := variantAsPointerType[NodePath](variant, vtype)
		return Path.ToNode(StringType.Via(WrapNodePath(s)))
	case gdextension.TypeRID:
		return variantAsValueType[RID](variant, vtype)
	case gdextension.TypeObject:
		var obj = VariantAsObject(variant)
		if gdreference.BadObject(obj) {
			return nil
		}
		return ObjectAs(ObjectGetClass(obj).String(), obj)
	case gdextension.TypeCallable:
		callable := variantAsPointerType[Callable](variant, vtype)
		return CallableType.Through(WrapCallable(callable))
	case gdextension.TypeSignal:
		signal := variantAsPointerType[Signal](variant, vtype)
		return SignalType.Via(WrapSignal(signal))
	case gdextension.TypeDictionary:
		dict := variantAsPointerType[Dictionary](variant, vtype)
		return DictionaryType.Through(WrapDictionary[VariantPkg.Any, VariantPkg.Any](dict))
	case gdextension.TypeArray:
		array := variantAsPointerType[Array](variant, vtype)
		return ArrayType.Through(WrapArray[VariantPkg.Any](array))
	case gdextension.TypePackedByteArray:
		array := variantAsPointerType[PackedByteArray](variant, vtype)
		return PackedType.Bytes{Array: PackedType.Array[byte](ArrayType.Through(WrapPacked[PackedByteArray, byte](array)))}
	case gdextension.TypePackedInt32Array:
		array := variantAsPointerType[PackedInt32Array](variant, vtype)
		return PackedType.Array[int32](ArrayType.Through(WrapPacked[PackedInt32Array, int32](array)))
	case gdextension.TypePackedInt64Array:
		array := variantAsPointerType[PackedInt64Array](variant, vtype)
		return PackedType.Array[int64](ArrayType.Through(WrapPacked[PackedInt64Array, int64](array)))
	case gdextension.TypePackedFloat32Array:
		array := variantAsPointerType[PackedFloat32Array](variant, vtype)
		return PackedType.Array[float32](ArrayType.Through(WrapPacked[PackedFloat32Array, float32](array)))
	case gdextension.TypePackedFloat64Array:
		array := variantAsPointerType[PackedFloat64Array](variant, vtype)
		return PackedType.Array[float64](ArrayType.Through(WrapPacked[PackedFloat64Array, float64](array)))
	case gdextension.TypePackedStringArray:
		array := variantAsPointerType[PackedStringArray](variant, vtype)
		return PackedType.Strings(ArrayType.Through(WrapPackedStrings(array)))
	case gdextension.TypePackedVector2Array:
		array := variantAsPointerType[PackedVector2Array](variant, vtype)
		return PackedType.Array[Vector2](ArrayType.Through(WrapPacked[PackedVector2Array, Vector2](array)))
	case gdextension.TypePackedVector3Array:
		array := variantAsPointerType[PackedVector3Array](variant, vtype)
		return PackedType.Array[Vector3](ArrayType.Through(WrapPacked[PackedVector3Array, Vector3](array)))
	case gdextension.TypePackedVector4Array:
		array := variantAsPointerType[PackedVector4Array](variant, vtype)
		return PackedType.Array[Vector4](ArrayType.Through(WrapPacked[PackedVector4Array, Vector4](array)))
	case gdextension.TypePackedColorArray:
		array := variantAsPointerType[PackedColorArray](variant, vtype)
		return PackedType.Array[Color](ArrayType.Through(WrapPacked[PackedColorArray, Color](array)))
	default:
		panic("gd.Variant.Interface: invalid variant type " + fmt.Sprint(uint32(vtype)))
	}
}

// ConvenientInterface returns the variant's value as the equivalent convenience
// type, such that values passed into a convenience function will round-trip back
// out as convenience types: strings (String, StringName and NodePath) are
// returned as [string], integers as [int], arrays as []any, dictionaries as
// map[any]any and packed arrays as their equivalent Go slices. Types without a
// specific convenience representation are returned as their [Interface] value.
func (variant Variant) ConvenientInterface() any {
	switch vtype := variant.Type(); vtype {
	case gdextension.TypeNil:
		return nil
	case gdextension.TypeInt:
		return int(variantAsValueType[Int](variant, vtype))
	case gdextension.TypeString:
		return variantAsPointerType[String](variant, vtype).String()
	case gdextension.TypeStringName:
		return variantAsPointerType[StringName](variant, vtype).String()
	case gdextension.TypeNodePath:
		return variantAsPointerType[NodePath](variant, vtype).String()
	case gdextension.TypeDictionary:
		dictionary := variantAsPointerType[Dictionary](variant, vtype)
		// Array.Get / Dictionaries.Get return shallow variant headers (memcpy of
		// the engine's in-place element, no refcount bump — see gd_array_get).
		// Convert through Raw so we never Free a shallow header and never call
		// Variants.Copy on one (that combination has corrupted wasm under load).
		keys := dictionary.Keys()
		n := int(keys.Size())
		converted := make(map[any]any, n)
		for i := 0; i < n; i++ {
			keyRaw := gdcast.Array(pointers.Get(keys)).Index(i)
			key := pointers.Raw[Variant]([3]uint64(keyRaw))
			index := key.ConvenientInterface()
			if index != nil && !reflect.TypeOf(index).Comparable() {
				index = key.Interface()
			}
			valRaw, _ := gdcast.Dictionary(pointers.Get(dictionary)).Lookup(keyRaw)
			converted[index] = pointers.Raw[Variant]([3]uint64(valRaw)).ConvenientInterface()
			valRaw.Free()
			keyRaw.Free()
		}
		return converted
	case gdextension.TypeArray:
		array := variantAsPointerType[Array](variant, vtype)
		n := int(array.Size())
		converted := make([]any, n)
		for i := 0; i < n; i++ {
			raw := gdcast.Array(pointers.Get(array)).Index(i)
			converted[i] = pointers.Raw[Variant]([3]uint64(raw)).ConvenientInterface()
			raw.Free()
		}
		return converted
	case gdextension.TypePackedByteArray:
		tmp := variantAsPointerType[PackedByteArray](variant, vtype)
		out := tmp.Bytes()
		tmp.Free()
		return out
	case gdextension.TypePackedInt32Array:
		tmp := variantAsPointerType[PackedInt32Array](variant, vtype)
		out := append([]int32(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedInt64Array:
		tmp := variantAsPointerType[PackedInt64Array](variant, vtype)
		out := append([]int64(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedFloat32Array:
		tmp := variantAsPointerType[PackedFloat32Array](variant, vtype)
		out := append([]float32(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedFloat64Array:
		tmp := variantAsPointerType[PackedFloat64Array](variant, vtype)
		out := append([]float64(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedStringArray:
		tmp := variantAsPointerType[PackedStringArray](variant, vtype)
		out := tmp.Strings()
		tmp.Free()
		return out
	case gdextension.TypePackedVector2Array:
		tmp := variantAsPointerType[PackedVector2Array](variant, vtype)
		out := append([]Vector2(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedVector3Array:
		tmp := variantAsPointerType[PackedVector3Array](variant, vtype)
		out := append([]Vector3(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedVector4Array:
		tmp := variantAsPointerType[PackedVector4Array](variant, vtype)
		out := append([]Vector4(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case gdextension.TypePackedColorArray:
		tmp := variantAsPointerType[PackedColorArray](variant, vtype)
		out := append([]Color(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	default:
		return variant.Interface()
	}
}

func variantAsValueType[T gdextension.AnyVariant](variant Variant, vtype gdextension.VariantType) T {
	return noescape.LoadNative[T](vtype, gdextension.Variant(pointers.Get(variant)))
}

func variantAsPointerType[T pointers.Generic[T, Size], Size gdextension.AnyPointer](variant Variant, vtype gdextension.VariantType) T {
	return pointers.New[T](noescape.LoadNative[Size](vtype, gdextension.Variant(pointers.Get(variant))))
}

func VariantAsObject(variant Variant) gdreference.Object {
	return gdreference.LetObject(noescape.LoadNative[gdextension.Object](gdextension.TypeObject, pointers.Get(variant)))
}

func LetVariantAsPointerType[T pointers.Generic[T, Size], Size gdextension.AnyPointer](variant Variant, vtype gdextension.VariantType) T {
	return pointers.Let[T](noescape.LoadNative[Size](vtype, gdextension.Variant(pointers.Get(variant))))
}

var ObjectAs = func(name string, ptr gdreference.Object) any {
	return ptr
}
