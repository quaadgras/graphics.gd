//go:build !generate

package gd

import (
	"fmt"
	"reflect"
	"time"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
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
	var ret gdunsafe.Variant
	if enum, ok := v.(Enum.Any); ok {
		v = enum.Int()
	}
	rtype := reflect.TypeOf(v)
	value := reflect.ValueOf(v)
	switch rtype.Kind() {
	case reflect.Bool:
		ret = gdunsafe.NewVariant(value.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		ret = gdunsafe.NewVariant(Int(value.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		ret = gdunsafe.NewVariant(Int(value.Uint()))
	case reflect.Uint64:
		if instance := value.MethodByName("Instance"); instance.IsValid() && instance.Type().NumOut() == 2 && instance.Type().NumIn() == 0 {
			result := instance.Call(nil)
			if !result[1].Bool() {
				return Variant{}
			}
			obj := result[0].Interface().(IsClass).AsObject()
			if gdreference.GetObject(gdreference.Object(obj[0])) == (gdunsafe.Object{}) {
				return Variant{}
			}
			var arg = gdreference.CutObject(gdreference.Object(obj[0]), cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			ret = gdunsafe.NewVariant(arg)
		} else {
			ret = gdunsafe.NewVariant(RID(value.Uint()))
		}
	case reflect.Float32, reflect.Float64:
		ret = gdunsafe.NewVariant(Float(value.Float()))
	case reflect.Complex64, reflect.Complex128:
		var arg = Vector2{
			X: FloatType.X(real(value.Complex())),
			Y: FloatType.X(imag(value.Complex())),
		}
		ret = gdunsafe.NewVariant(arg)
	case reflect.Pointer:
		if value.IsNil() {
			return Variant{}
		}
		if rtype.Implements(reflect.TypeFor[[0]IsClass]().Elem()) {
			obj := value.Interface().(IsClass).AsObject()
			if gdreference.GetObject(obj[0]) == (gdunsafe.Object{}) {
				return Variant{}
			}
			var arg = gdreference.GetObject(obj[0])
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			ret = gdunsafe.NewVariant(arg)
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
			if gdreference.GetObject(obj[0]) == (gdunsafe.Object{}) {
				return Variant{}
			}
			var arg = gdreference.CutObject(obj[0], cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			ret = gdunsafe.NewVariant(arg)
		} else {
			ret = gdunsafe.NewVariant(pointers.Cut(newArray(value), cut))
		}
	case reflect.Slice:
		switch value := value.Interface().(type) {
		case []byte:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedByteSlice(value), cut))
		case []int32:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedInt32Slice(value), cut))
		case []int64:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedInt64Slice(value), cut))
		case []float32:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedFloat32Slice(value), cut))
		case []float64:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedFloat64Slice(value), cut))
		case []string:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedStringSlice(value), cut))
		case []StringType.Unicode:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedReadableStringSlice(value), cut))
		case []Vector2:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedVector2Slice(value), cut))
		case []Vector3:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedVector3Slice(value), cut))
		case []Color:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedColorSlice(value), cut))
		case []Vector4:
			ret = gdunsafe.NewVariant(pointers.Cut(NewPackedVector4Slice(value), cut))
		default:
			ret = gdunsafe.NewVariant(pointers.Cut(newArray(reflect.ValueOf(value)), cut))
		}
	case reflect.Func:
		if value.IsNil() {
			return Variant{}
		}
		ret = gdunsafe.NewVariant(pointers.Get(NewCallable(value)))
	case reflect.Map:
		if value.IsNil() {
			return Variant{}
		}
		ret = gdunsafe.NewVariant(pointers.Cut(newDictionary(value), cut))
	case reflect.String:
		switch rtype {
		case reflect.TypeFor[Path.ToNode]():
			var s = NewString(value.String()).NodePath()
			ret = gdunsafe.NewVariant(pointers.Cut(s, true))
		case reflect.TypeFor[StringType.Name]():
			var s = NewStringName(value.String())
			ret = gdunsafe.NewVariant(pointers.Cut(s, true))
		case reflect.TypeFor[StringType.Unicode]():
			var s = NewString(value.String())
			ret = gdunsafe.NewVariant(pointers.Cut(s, true))
		default:
			var s = NewString(value.String())
			ret = gdunsafe.NewVariant(pointers.Cut(s, cut))
		}
	case reflect.Struct:
		switch val := v.(type) {
		case PackedType.Bytes:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedByteArray, byte](PackedType.Array[byte](val.Array)), cut))
		case PackedType.Array[byte]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedByteArray, byte](val), cut))
		case PackedType.Array[int32]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedInt32Array, int32](val), cut))
		case PackedType.Array[int64]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedInt64Array, int64](val), cut))
		case PackedType.Array[float32]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedFloat32Array, float32](val), cut))
		case PackedType.Array[float64]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedFloat64Array, float64](val), cut))
		case PackedType.Strings:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPackedStrings(val), cut))
		case PackedType.Array[Vector2]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedVector2Array, Vector2](val), cut))
		case PackedType.Array[Vector3]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedVector3Array, Vector3](val), cut))
		case PackedType.Array[Color]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedColorArray, Color](val), cut))
		case PackedType.Array[Vector4]:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalPacked[PackedVector4Array, Vector4](val), cut))
		case ArrayType.Any:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalArray(val), cut))
		case ArrayType.Interface:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalArray(val.Any()), cut))
		case DictionaryType.Any:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalDictionary(val), cut))
		case DictionaryType.Interface:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalDictionary(val.Any()), cut))
		case StringType.Unicode:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalString(val), cut))
		case Path.ToNode:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalNodePath(val), cut))
		case StringType.Name:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalStringName(val), cut))
		case CallableType.Function:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalCallable(val), cut))
		case SignalType.Any:
			ret = gdunsafe.NewVariant(pointers.Cut(InternalSignal(val), cut))
		case Variant:
			return val
		case VariantPkg.Any:
			// Prefer the value's Go representation so local Anys (and proxy-backed
			// ones after Interface/ConvenientInterface) rebuild a fresh engine
			// variant. Extracting a shared proxy handle and Copy/End-ing it has
			// caused wasm memory corruption when the same handle was still live.
			return CutVariant(val.Interface(), cut)
		case Vector2:
			ret = gdunsafe.NewVariant(val)
		case Vector2i:
			ret = gdunsafe.NewVariant(val)
		case Rect2:
			ret = gdunsafe.NewVariant(val)
		case Rect2i:
			ret = gdunsafe.NewVariant(val)
		case Vector3:
			ret = gdunsafe.NewVariant(val)
		case Euler.Radians:
			ret = gdunsafe.NewVariant(Vector3{X: FloatType.X(val.X), Y: FloatType.X(val.Y), Z: FloatType.X(val.Z)})
		case Euler.Degrees:
			ret = gdunsafe.NewVariant(Vector3{X: FloatType.X(val.X), Y: FloatType.X(val.Y), Z: FloatType.X(val.Z)})
		case Vector3i:
			ret = gdunsafe.NewVariant(val)
		case Transform2D:
			ret = gdunsafe.NewVariant(val)
		case Vector4:
			ret = gdunsafe.NewVariant(val)
		case Vector4i:
			ret = gdunsafe.NewVariant(val)
		case Plane:
			ret = gdunsafe.NewVariant(val)
		case Quaternion:
			ret = gdunsafe.NewVariant(val)
		case AABB:
			ret = gdunsafe.NewVariant(val)
		case Basis:
			ret = gdunsafe.NewVariant(BasisType.Transposed(val))
		case Transform3D:
			ret = gdunsafe.NewVariant(Transposed(val))
		case Projection:
			ret = gdunsafe.NewVariant(val)
		case Color:
			ret = gdunsafe.NewVariant(val)
		case String:
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case StringName:
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case NodePath:
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case gdreference.Object:
			var arg = gdreference.CutObject(val, cut)
			if cut {
				ExtensionInstanceGoOnly(arg, false)
			}
			ret = gdunsafe.NewVariant(arg)
		case Callable:
			if pointers.Get(val) == (gdunsafe.Callable{}) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case Signal:
			if pointers.Get(val) == (gdunsafe.Signal{}) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case Dictionary:
			if pointers.Get(val) == (gdunsafe.Dictionary{}) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case Array:
			if pointers.Get(val) == (gdunsafe.Array{}) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedByteArray:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedInt32Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedInt64Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedFloat32Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedFloat64Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedStringArray:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedVector2Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedVector3Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedVector4Array:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case PackedColorArray:
			if isZero(pointers.Get(val)) {
				return Variant{}
			}
			ret = gdunsafe.NewVariant(pointers.Cut(val, cut))
		case time.Time:
			ret = gdunsafe.NewVariant(val.UnixNano())
		default:
			ret = gdunsafe.NewVariant(pointers.Cut(newDictionary(value), cut))
		}

	default:
		panic("gd.Variant: unsupported type " + reflect.TypeOf(v).String())
	}
	if cut {
		return pointers.Let[Variant](ret)
	} else {
		return pointers.New[Variant](ret)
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
			if field.Type == reflect.TypeFor[reflect.Type]() {
				// the type of a property or an argument (Object.PropertyInfo)
				// is to the engine the number of a variant type, with zero for
				// any.
				vtype := VariantPkg.Type(0)
				if rtype, _ := rvalue.Interface().(reflect.Type); rtype != nil {
					vtype, _ = VariantTypeOf(rtype)
				}
				dict.SetIndex(NewVariant(name), NewVariant(int(vtype)))
				continue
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
	pointers.Get(array).SetType(gdunsafe.TypeFrom(VariantPkg.Type(vtype)))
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
	case VariantPkg.TypeNil:
		return nil
	case VariantPkg.TypeBool:
		return variantAsValueType[bool](variant)
	case VariantPkg.TypeInt:
		return variantAsValueType[Int](variant)
	case VariantPkg.TypeFloat:
		return variantAsValueType[Float](variant)
	case VariantPkg.TypeString:
		s := variantAsPointerType[String](variant)
		return StringType.Via(WrapString(s))
	case VariantPkg.TypeVector2:
		return variantAsValueType[Vector2](variant)
	case VariantPkg.TypeVector2i:
		return variantAsValueType[Vector2i](variant)
	case VariantPkg.TypeRect2:
		return variantAsValueType[Rect2](variant)
	case VariantPkg.TypeRect2i:
		return variantAsValueType[Rect2i](variant)
	case VariantPkg.TypeVector3:
		return variantAsValueType[Vector3](variant)
	case VariantPkg.TypeVector3i:
		return variantAsValueType[Vector3i](variant)
	case VariantPkg.TypeTransform2D:
		return variantAsValueType[Transform2D](variant)
	case VariantPkg.TypeVector4:
		return variantAsValueType[Vector4](variant)
	case VariantPkg.TypeVector4i:
		return variantAsValueType[Vector4i](variant)
	case VariantPkg.TypePlane:
		return variantAsValueType[Plane](variant)
	case VariantPkg.TypeQuaternion:
		return variantAsValueType[Quaternion](variant)
	case VariantPkg.TypeAABB:
		return variantAsValueType[AABB](variant)
	case VariantPkg.TypeBasis:
		return BasisType.Transposed(variantAsValueType[Basis](variant))
	case VariantPkg.TypeTransform3D:
		return Transposed(variantAsValueType[Transform3D](variant))
	case VariantPkg.TypeProjection:
		return variantAsValueType[Projection](variant)
	case VariantPkg.TypeColor:
		return variantAsValueType[Color](variant)
	case VariantPkg.TypeStringName:
		s := variantAsPointerType[StringName](variant)
		return StringType.Name(StringType.Via(WrapStringName(s)))
	case VariantPkg.TypeNodePath:
		s := variantAsPointerType[NodePath](variant)
		return Path.ToNode(StringType.Via(WrapNodePath(s)))
	case VariantPkg.TypeRID:
		return variantAsValueType[RID](variant)
	case VariantPkg.TypeObject:
		var obj = VariantAsObject(variant)
		if gdreference.BadObject(obj) {
			return nil
		}
		return ObjectAs(ObjectGetClass(obj).String(), obj)
	case VariantPkg.TypeCallable:
		callable := variantAsPointerType[Callable](variant)
		return CallableType.Through(WrapCallable(callable))
	case VariantPkg.TypeSignal:
		signal := variantAsPointerType[Signal](variant)
		return SignalType.Via(WrapSignal(signal))
	case VariantPkg.TypeDictionary:
		dict := variantAsPointerType[Dictionary](variant)
		return DictionaryType.Through(WrapDictionary[VariantPkg.Any, VariantPkg.Any](dict))
	case VariantPkg.TypeArray:
		array := variantAsPointerType[Array](variant)
		return ArrayType.Through(WrapArray[VariantPkg.Any](array))
	case VariantPkg.TypePackedByteArray:
		array := variantAsPointerType[PackedByteArray](variant)
		return PackedType.Bytes{Array: PackedType.Array[byte](ArrayType.Through(WrapPacked[PackedByteArray, byte](array)))}
	case VariantPkg.TypePackedInt32Array:
		array := variantAsPointerType[PackedInt32Array](variant)
		return PackedType.Array[int32](ArrayType.Through(WrapPacked[PackedInt32Array, int32](array)))
	case VariantPkg.TypePackedInt64Array:
		array := variantAsPointerType[PackedInt64Array](variant)
		return PackedType.Array[int64](ArrayType.Through(WrapPacked[PackedInt64Array, int64](array)))
	case VariantPkg.TypePackedFloat32Array:
		array := variantAsPointerType[PackedFloat32Array](variant)
		return PackedType.Array[float32](ArrayType.Through(WrapPacked[PackedFloat32Array, float32](array)))
	case VariantPkg.TypePackedFloat64Array:
		array := variantAsPointerType[PackedFloat64Array](variant)
		return PackedType.Array[float64](ArrayType.Through(WrapPacked[PackedFloat64Array, float64](array)))
	case VariantPkg.TypePackedStringArray:
		array := variantAsPointerType[PackedStringArray](variant)
		return PackedType.Strings(ArrayType.Through(WrapPackedStrings(array)))
	case VariantPkg.TypePackedVector2Array:
		array := variantAsPointerType[PackedVector2Array](variant)
		return PackedType.Array[Vector2](ArrayType.Through(WrapPacked[PackedVector2Array, Vector2](array)))
	case VariantPkg.TypePackedVector3Array:
		array := variantAsPointerType[PackedVector3Array](variant)
		return PackedType.Array[Vector3](ArrayType.Through(WrapPacked[PackedVector3Array, Vector3](array)))
	case VariantPkg.TypePackedVector4Array:
		array := variantAsPointerType[PackedVector4Array](variant)
		return PackedType.Array[Vector4](ArrayType.Through(WrapPacked[PackedVector4Array, Vector4](array)))
	case VariantPkg.TypePackedColorArray:
		array := variantAsPointerType[PackedColorArray](variant)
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
	case VariantPkg.TypeNil:
		return nil
	case VariantPkg.TypeInt:
		return int(variantAsValueType[Int](variant))
	case VariantPkg.TypeString:
		return variantAsPointerType[String](variant).String()
	case VariantPkg.TypeStringName:
		return variantAsPointerType[StringName](variant).String()
	case VariantPkg.TypeNodePath:
		return variantAsPointerType[NodePath](variant).String()
	case VariantPkg.TypeDictionary:
		dictionary := variantAsPointerType[Dictionary](variant)
		// Array.Get / Dictionaries.Get return shallow variant headers (memcpy of
		// the engine's in-place element, no refcount bump — see gd_array_get).
		// Convert through Raw so we never Free a shallow header and never call
		// Variants.Copy on one (that combination has corrupted wasm under load).
		keys := dictionary.Keys()
		n := int(keys.Size())
		converted := make(map[any]any, n)
		for i := 0; i < n; i++ {
			keyRaw := pointers.Get(keys).Index(i)
			key := pointers.Raw[Variant](keyRaw)
			index := key.ConvenientInterface()
			if index != nil && !reflect.TypeOf(index).Comparable() {
				index = key.Interface()
			}
			valRaw, _ := pointers.Get(dictionary).Lookup(keyRaw)
			converted[index] = pointers.Raw[Variant](valRaw).ConvenientInterface()
			valRaw.Free()
			keyRaw.Free()
		}
		return converted
	case VariantPkg.TypeArray:
		array := variantAsPointerType[Array](variant)
		n := int(array.Size())
		converted := make([]any, n)
		for i := 0; i < n; i++ {
			raw := pointers.Get(array).Index(i)
			converted[i] = pointers.Raw[Variant](raw).ConvenientInterface()
			raw.Free()
		}
		return converted
	case VariantPkg.TypePackedByteArray:
		tmp := variantAsPointerType[PackedByteArray](variant)
		out := tmp.Bytes()
		tmp.Free()
		return out
	case VariantPkg.TypePackedInt32Array:
		tmp := variantAsPointerType[PackedInt32Array](variant)
		out := append([]int32(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedInt64Array:
		tmp := variantAsPointerType[PackedInt64Array](variant)
		out := append([]int64(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedFloat32Array:
		tmp := variantAsPointerType[PackedFloat32Array](variant)
		out := append([]float32(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedFloat64Array:
		tmp := variantAsPointerType[PackedFloat64Array](variant)
		out := append([]float64(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedStringArray:
		tmp := variantAsPointerType[PackedStringArray](variant)
		out := tmp.Strings()
		tmp.Free()
		return out
	case VariantPkg.TypePackedVector2Array:
		tmp := variantAsPointerType[PackedVector2Array](variant)
		out := append([]Vector2(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedVector3Array:
		tmp := variantAsPointerType[PackedVector3Array](variant)
		out := append([]Vector3(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedVector4Array:
		tmp := variantAsPointerType[PackedVector4Array](variant)
		out := append([]Vector4(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	case VariantPkg.TypePackedColorArray:
		tmp := variantAsPointerType[PackedColorArray](variant)
		out := append([]Color(nil), tmp.AsSlice()...)
		tmp.Free()
		return out
	default:
		return variant.Interface()
	}
}

func variantAsValueType[T gdunsafe.Any](variant Variant) T {
	return pointers.Get(variant).To[T]()
}

func variantAsPointerType[T pointers.Generic[T, Size], Size interface {
	gdunsafe.Any
	comparable
}](variant Variant) T {
	return pointers.New[T](pointers.Get(variant).To[Size]())
}

func VariantAsObject(variant Variant) gdreference.Object {
	return gdreference.LetObject(pointers.Get(variant).To[gdunsafe.Object]())
}

func LetVariantAsPointerType[T pointers.Generic[T, Size], Size interface {
	gdunsafe.Any
	comparable
}](variant Variant) T {
	return pointers.Let[T](pointers.Get(variant).To[Size]())
}

var ObjectAs = func(name string, ptr gdreference.Object) any {
	return ptr
}
