package classdb

import (
	"fmt"
	"reflect"
	"strings"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/variant"

	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/threadsafe"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Dictionary"
	"graphics.gd/variant/Packed"
	"graphics.gd/variant/Path"
	"graphics.gd/variant/RID"
	"graphics.gd/variant/String"

	"graphics.gd/classdb/Engine"
)

var methods threadsafe.Handles[*methodImplementation, uintptr]

func registerMethods(class gd.StringName, super string, rtype reflect.Type, renames map[uintptr]string) {
	classTypePtr := reflect.PointerTo(rtype)
	var elligible []reflect.Method
	for method := range classTypePtr.Methods() {
		if !method.IsExported() || method.Type.NumIn() < 1 {
			continue
		}
		if strings.HasPrefix(method.Name, "As") || method.Name == "Super" || method.Name == "UnsafePointer" || method.Name == "Virtual" {
			continue
		}
		_, inherits := rtype.FieldByName("ExtensionInherits")
		parent, ok := rtype.FieldByName("Class")
		if !ok && !inherits {
			panic(fmt.Sprintf("gdextension: %v does not have an embedded Class field", rtype))
		} else if ok {
			if _, ok := reflect.PointerTo(parent.Type).MethodByName(method.Name); ok {
				continue
			}
		}
		if method.Name == "OnRegister" {
			continue
		}
		// the implementation of a virtual method that deals in what only
		// the engine has a use for (the uintptr of a script instance) is
		// not also a method that scripts can call.
		if !methodIsCallable(method) && reflect.New(rtype).Interface().(gdclass.Interface).Virtual("_"+String.ToSnakeCase(method.Name)).IsValid() {
			continue
		}
		if name, ok := renames[method.Func.Pointer()]; ok {
			method.Name = name
		} else {
			method.Name = String.ToSnakeCase(method.Name)
		}
		// the name is an ancestor's (Ready is a Node's signal 'ready'),
		// which the engine refuses since Godot 4.8.
		if inheritedMember(super, method.Name) {
			continue
		}
		elligible = append(elligible, method)
	}
	var minfo = gdunsafe.NewMethodList(len(elligible))
	for _, method := range elligible {
		var offset = 0
		var arguments = gdunsafe.NewPropertyList(method.Type.NumIn() - 1 - offset)
		for i := 1 + offset; i < method.Type.NumIn(); i++ {
			if !propertyOf(class, reflect.StructField{Name: "arg" + fmt.Sprint(i), Type: method.Type.In(i)}, arguments) {
				panic(fmt.Sprintf("gdextension: method %s has an argument of unsupported type %v", method.Name, method.Type.In(i)))
			}
		}
		var returns = gdunsafe.NewPropertyList(method.Type.NumOut())
		if method.Type.NumOut() > 0 {
			if !propertyOf(class, reflect.StructField{Name: "result", Type: method.Type.Out(0)}, returns) {
				panic(fmt.Sprintf("gdextension: method %s has a return value of unsupported type %v", method.Name, method.Type.Out(0)))
			}
		}
		call := variantCall(method)
		minfo.Push(pointers.Get(gd.NewStringName(method.Name)),
			methodByID(methods.New(&methodImplementation{
				arg_count: method.Type.NumIn(),
				dynamic:   call,
				checked: func(instance *instanceImplementation, args, ret gdunsafe.Pointer) {
					extensionInstance, ok := instance.Interface()
					if !ok {
						return
					}
					slowCall(false, reflect.ValueOf(extensionInstance).Method(method.Index), args, ret)
				},
				variant: func(instance any, v ...gd.Variant) gd.Variant {
					result, _ := call(instance, v...)
					return result
				},
			}))<<1,
			gdunsafe.MethodFlags(0), returns, arguments)
		defer arguments.Free()
		defer returns.Free()
	}
	gdcast.Class(pointers.Get(class)).RegisterMethods(minfo)
	minfo.Free()
}

func registerStaticMethod(class gd.StringName, name string, fn reflect.Value) {
	ftype := fn.Type()
	var arguments = gdunsafe.NewPropertyList(ftype.NumIn())
	for i := 0; i < ftype.NumIn(); i++ {
		if !propertyOf(class, reflect.StructField{Name: "arg" + fmt.Sprint(i), Type: ftype.In(i)}, arguments) {
			panic(fmt.Sprintf("gdextension: method %s has an argument of unsupported type %v", name, ftype.In(i)))
		}
	}
	var returns = gdunsafe.NewPropertyList(ftype.NumOut())
	if ftype.NumOut() > 0 {
		if !propertyOf(class, reflect.StructField{Name: "result", Type: ftype.Out(0)}, returns) {
			panic(fmt.Sprintf("gdextension: method %s has a return value of unsupported type %v", name, ftype.Out(0)))
		}
	}
	var method = gdunsafe.NewMethodList(1)
	var call = variantCallStatic(fn)
	method.Push(pointers.Get(gd.NewStringName(name)),
		methodByID(methods.New(&methodImplementation{
			arg_count: ftype.NumIn(),
			dynamic:   call,
			checked: func(instance *instanceImplementation, args, ret gdunsafe.Pointer) {
				slowCall(false, fn, args, ret)
			},
			variant: func(instance any, v ...gd.Variant) gd.Variant {
				result, _ := call(instance, v...)
				return result
			},
		}))<<1,
		gdunsafe.MethodStatic, returns, arguments)
	gdcast.Class(pointers.Get(class)).RegisterMethods(method)
	method.Free()
	arguments.Free()
	returns.Free()
}

type methodImplementation struct {
	arg_count int

	dynamic func(instance any, v ...gd.Variant) (gd.Variant, error)
	checked func(instance *instanceImplementation, args, ret gdunsafe.Pointer)
	variant func(instance any, v ...gd.Variant) gd.Variant
}

func variantCallStatic(fn reflect.Value) func(instance any, v ...gd.Variant) (gd.Variant, error) {
	return func(instance any, v ...gd.Variant) (result gd.Variant, err error) {
		var args = make([]reflect.Value, len(v))
		for i := 0; i < fn.Type().NumIn()-1; i++ {
			args[i], err = gd.ConvertToDesiredGoType(v[i], fn.Type().In(i+1))
			if err != nil {
				Engine.Raise(err)
				return gd.Variant{}, err
			}
		}
		rets := fn.Call(args)
		if len(rets) > 0 {
			return gd.NewVariant(rets[0].Interface()), nil
		}
		return gd.Variant{}, nil
	}
}

func variantCall(method reflect.Method) func(instance any, v ...gd.Variant) (gd.Variant, error) {
	return func(instance any, v ...gd.Variant) (result gd.Variant, err error) {
		var args = make([]reflect.Value, len(v))
		for i := 0; i < method.Type.NumIn()-1; i++ {
			args[i], err = gd.ConvertToDesiredGoType(v[i], method.Type.In(i+1))
			if err != nil {
				Engine.Raise(err)
				return gd.Variant{}, err
			}
		}
		extensionInstance, ok := instance.(*instanceImplementation).Interface()
		if !ok {
			return gd.Variant{}, nil
		}
		rets := reflect.ValueOf(extensionInstance).Method(method.Index).Call(args)
		if len(rets) > 0 {
			return gd.NewVariant(rets[0].Interface()), nil
		}
		return gd.Variant{}, nil
	}
}

func slowCall(hasContext bool, method reflect.Value, p_args, p_ret gdunsafe.Pointer) {
	var (
		args = make([]reflect.Value, method.Type().NumIn())
	)
	var err error
	var offset = 0
	for i := offset; i < method.Type().NumIn(); i++ {
		rtype := method.Type().In(i)
		vtype, ok := gd.VariantTypeOf(rtype)
		if ok {
			var value any
			switch vtype {
			case variant.TypeBool:
				value = gd.UnsafeGet[bool](p_args, i-offset)
			case variant.TypeInt:
				value = gd.UnsafeGet[int64](p_args, i-offset)
			case variant.TypeFloat:
				value = gd.UnsafeGet[float64](p_args, i-offset)
			case variant.TypeString:
				ptr := gd.UnsafeGet[gdunsafe.String](p_args, i-offset)
				val := pointers.Let[gd.String](ptr)
				value = val
			case variant.TypeVector2:
				value = gd.UnsafeGet[gd.Vector2](p_args, i-offset)
			case variant.TypeVector2i:
				value = gd.UnsafeGet[gd.Vector2i](p_args, i-offset)
			case variant.TypeRect2:
				value = gd.UnsafeGet[gd.Rect2](p_args, i-offset)
			case variant.TypeRect2i:
				value = gd.UnsafeGet[gd.Rect2i](p_args, i-offset)
			case variant.TypeVector3:
				value = gd.UnsafeGet[gd.Vector3](p_args, i-offset)
			case variant.TypeVector3i:
				value = gd.UnsafeGet[gd.Vector3i](p_args, i-offset)
			case variant.TypeTransform2D:
				value = gd.UnsafeGet[gd.Transform2D](p_args, i-offset)
			case variant.TypeVector4:
				value = gd.UnsafeGet[gd.Vector4](p_args, i-offset)
			case variant.TypeVector4i:
				value = gd.UnsafeGet[gd.Vector4i](p_args, i-offset)
			case variant.TypePlane:
				value = gd.UnsafeGet[gd.Plane](p_args, i-offset)
			case variant.TypeQuaternion:
				value = gd.UnsafeGet[gd.Quaternion](p_args, i-offset)
			case variant.TypeAABB:
				value = gd.UnsafeGet[gd.AABB](p_args, i-offset)
			case variant.TypeBasis:
				value = gd.UnsafeGet[gd.Basis](p_args, i-offset)
			case variant.TypeTransform3D:
				value = gd.UnsafeGet[gd.Transform3D](p_args, i-offset)
			case variant.TypeProjection:
				value = gd.UnsafeGet[gd.Projection](p_args, i-offset)
			case variant.TypeColor:
				value = gd.UnsafeGet[gd.Color](p_args, i-offset)
			case variant.TypeStringName:
				ptr := gd.UnsafeGet[gdunsafe.StringName](p_args, i-offset)
				val := pointers.Let[gd.StringName](ptr)
				value = val
			case variant.TypeNodePath:
				ptr := gd.UnsafeGet[gdunsafe.NodePath](p_args, i-offset)
				val := pointers.Let[gd.NodePath](ptr)
				value = val
			case variant.TypeRID:
				value = gd.UnsafeGet[gd.RID](p_args, i-offset)
			case variant.TypeObject:
				ptr := gd.UnsafeGet[gd.EnginePointer](p_args, i-offset)
				val := [1]gdreference.Object{gdreference.LetObject(gdcast.To[gdunsafe.Object](ptr))}
				value = val
			case variant.TypeCallable:
				ptr := gd.UnsafeGet[gdunsafe.Callable](p_args, i-offset)
				val := pointers.Let[gd.Callable](ptr)
				defer val.Free()
				value = val
			case variant.TypeSignal:
				ptr := gd.UnsafeGet[gdunsafe.Signal](p_args, i-offset)
				val := pointers.Let[gd.Signal](ptr)
				value = val
			case variant.TypeDictionary:
				ptr := gd.UnsafeGet[gdunsafe.Dictionary](p_args, i-offset)
				val := pointers.Let[gd.Dictionary](ptr)
				value = val
			case variant.TypeArray:
				ptr := gd.UnsafeGet[gdunsafe.Array](p_args, i-offset)
				val := pointers.Let[gd.Array](ptr)
				value = val
			case variant.TypePackedByteArray:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[byte]](p_args, i-offset)
				val := pointers.Let[gd.PackedByteArray](ptr)
				value = Packed.Bytes{Array: Packed.Array[byte](Array.Through(gd.WrapPacked[gd.PackedByteArray, byte](val)))}
			case variant.TypePackedInt32Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[int32]](p_args, i-offset)
				val := pointers.Let[gd.PackedInt32Array](ptr)
				value = Packed.Array[int32](Array.Through(gd.WrapPacked[gd.PackedInt32Array, int32](val)))
			case variant.TypePackedInt64Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[int64]](p_args, i-offset)
				val := pointers.Let[gd.PackedInt64Array](ptr)
				value = Packed.Array[int64](Array.Through(gd.WrapPacked[gd.PackedInt64Array, int64](val)))
			case variant.TypePackedFloat32Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[float32]](p_args, i-offset)
				val := pointers.Let[gd.PackedFloat32Array](ptr)
				value = Packed.Array[float32](Array.Through(gd.WrapPacked[gd.PackedFloat32Array, float32](val)))
			case variant.TypePackedFloat64Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[float64]](p_args, i-offset)
				val := pointers.Let[gd.PackedFloat64Array](ptr)
				value = Packed.Array[float64](Array.Through(gd.WrapPacked[gd.PackedFloat64Array, float64](val)))
			case variant.TypePackedStringArray:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[gdunsafe.String]](p_args, i-offset)
				val := pointers.Let[gd.PackedStringArray](ptr)
				value = Packed.Strings(Array.Through(gd.WrapPackedStrings(val)))
			case variant.TypePackedVector2Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[gd.Vector2]](p_args, i-offset)
				val := pointers.Let[gd.PackedVector2Array](ptr)
				value = Packed.Array[gd.Vector2](Array.Through(gd.WrapPacked[gd.PackedVector2Array, gd.Vector2](val)))
			case variant.TypePackedVector3Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[gd.Vector3]](p_args, i-offset)
				val := pointers.Let[gd.PackedVector3Array](ptr)
				value = Packed.Array[gd.Vector3](Array.Through(gd.WrapPacked[gd.PackedVector3Array, gd.Vector3](val)))
			case variant.TypePackedColorArray:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[gd.Color]](p_args, i-offset)
				val := pointers.Let[gd.PackedColorArray](ptr)
				value = Packed.Array[gd.Color](Array.Through(gd.WrapPacked[gd.PackedColorArray, gd.Color](val)))
			case variant.TypePackedVector4Array:
				ptr := gd.UnsafeGet[gdunsafe.PackedArray[gd.Vector4]](p_args, i-offset)
				val := pointers.Let[gd.PackedVector4Array](ptr)
				value = Packed.Array[gd.Vector4](Array.Through(gd.WrapPacked[gd.PackedVector4Array, gd.Vector4](val)))
			case variant.TypeNil:
				value = nil
			default:
				panic(fmt.Sprintf("gdextension: unsupported Godot -> Go variant type %v", vtype))
			}
			args[i], err = gd.ConvertToDesiredGoType(value, rtype)
			if err != nil {
				fmt.Println(err)
				panic(err)
			}
		}
	}
	rrets := method.Call(args)
	if len(rrets) > 0 {
		result := rrets[0]
		vtype, ok := gd.VariantTypeOf(result.Type())
		if !ok {
			panic(fmt.Sprintf("gdextension: unsupported Go -> Godot type %v", result.Type()))
		}
		converted := false
		ivalue := result.Interface()
	retry:
		switch val := ivalue.(type) {
		case bool:
			gd.UnsafeSet[bool](p_ret, val)
		case gd.Int:
			gd.UnsafeSet[gd.Int](p_ret, val)
		case gd.Float:
			gd.UnsafeSet[gd.Float](p_ret, val)
		case gd.String:
			gd.UnsafeSet[gdunsafe.String](p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.Vector2:
			gd.UnsafeSet[gd.Vector2](p_ret, val)
		case gd.Vector2i:
			gd.UnsafeSet[gd.Vector2i](p_ret, val)
		case gd.Rect2:
			gd.UnsafeSet[gd.Rect2](p_ret, val)
		case gd.Rect2i:
			gd.UnsafeSet[gd.Rect2i](p_ret, val)
		case gd.Vector3:
			gd.UnsafeSet[gd.Vector3](p_ret, val)
		case gd.Vector3i:
			gd.UnsafeSet[gd.Vector3i](p_ret, val)
		case gd.Transform2D:
			gd.UnsafeSet[gd.Transform2D](p_ret, val)
		case gd.Vector4:
			gd.UnsafeSet[gd.Vector4](p_ret, val)
		case gd.Vector4i:
			gd.UnsafeSet[gd.Vector4i](p_ret, val)
		case gd.Plane:
			gd.UnsafeSet[gd.Plane](p_ret, val)
		case gd.Quaternion:
			gd.UnsafeSet[gd.Quaternion](p_ret, val)
		case gd.AABB:
			gd.UnsafeSet[gd.AABB](p_ret, val)
		case gd.Basis:
			gd.UnsafeSet[gd.Basis](p_ret, val)
		case gd.Transform3D:
			gd.UnsafeSet[gd.Transform3D](p_ret, val)
		case gd.Projection:
			gd.UnsafeSet[gd.Projection](p_ret, val)
		case gd.Color:
			gd.UnsafeSet[gd.Color](p_ret, val)
		case gd.StringName:
			gd.UnsafeSet[gdunsafe.StringName](p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.NodePath:
			gd.UnsafeSet[gdunsafe.NodePath](p_ret, pointers.Get(val))
			pointers.End(val)
		case gdreference.Object:
			gd.UnsafeSet(p_ret, gd.PointerWithOwnershipTransferredToGodot(val))
		case [1]gdreference.Object:
			gd.UnsafeSet(p_ret, gd.PointerWithOwnershipTransferredToGodot(val[0]))
		case gd.Callable:
			gd.UnsafeSet(p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.Signal:
			gd.UnsafeSet(p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.Dictionary:
			gd.UnsafeReplaceDictionary(p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.Array:
			gd.UnsafeReplaceArray(p_ret, pointers.Get(val))
			pointers.End(val)
		case gd.PackedByteArray:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedInt32Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedInt64Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedFloat32Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedFloat64Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedStringArray:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedVector2Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedVector3Array:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case gd.PackedColorArray:
			gd.UnsafeSet(p_ret, pointers.Get(val))
		case String.Unicode:
			in := gd.InternalString(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet[gdunsafe.String](p_ret, raw)
			} else {
				gd.UnsafeSet[gdunsafe.String](p_ret, pointers.Get(in))
			}
		case String.Name:
			in := gd.InternalStringName(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet[gdunsafe.StringName](p_ret, raw)
			} else {
				gd.UnsafeSet[gdunsafe.StringName](p_ret, pointers.Get(in))
			}
		case Path.ToNode:
			in := gd.InternalNodePath(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet[gdunsafe.NodePath](p_ret, raw)
			} else {
				gd.UnsafeSet[gdunsafe.NodePath](p_ret, pointers.Get(in))
			}
		case Callable.Function:
			in := gd.InternalCallable(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Dictionary.Any:
			in := gd.InternalDictionary(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeReplaceDictionary(p_ret, raw)
			} else {
				gd.UnsafeReplaceDictionary(p_ret, pointers.Get(in))
			}
		case Array.Any:
			in := gd.InternalArray(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeReplaceArray(p_ret, raw)
			} else {
				gd.UnsafeReplaceArray(p_ret, pointers.Get(in))
			}
		case Packed.Bytes:
			in := gd.InternalPacked[gd.PackedByteArray, byte](Packed.Array[byte](val.Array))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case RID.Any:
			gd.UnsafeSet[RID.Any](p_ret, val)
		case Packed.Array[int32]:
			in := gd.InternalPacked[gd.PackedInt32Array, int32](Packed.Array[int32](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[int64]:
			in := gd.InternalPacked[gd.PackedInt64Array, int64](Packed.Array[int64](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[float32]:
			in := gd.InternalPacked[gd.PackedFloat32Array, float32](Packed.Array[float32](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[float64]:
			in := gd.InternalPacked[gd.PackedFloat64Array, float64](Packed.Array[float64](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Strings:
			in := gd.InternalPackedStrings(val)
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[gd.Vector2]:
			in := gd.InternalPacked[gd.PackedVector2Array, gd.Vector2](Packed.Array[gd.Vector2](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[gd.Vector3]:
			in := gd.InternalPacked[gd.PackedVector3Array, gd.Vector3](Packed.Array[gd.Vector3](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[gd.Color]:
			in := gd.InternalPacked[gd.PackedColorArray, gd.Color](Packed.Array[gd.Color](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		case Packed.Array[gd.Vector4]:
			in := gd.InternalPacked[gd.PackedVector4Array, gd.Vector4](Packed.Array[gd.Vector4](val))
			raw, ok := pointers.End(in)
			if ok {
				gd.UnsafeSet(p_ret, raw)
			} else {
				gd.UnsafeSet(p_ret, pointers.Get(in))
			}
		default:
			if !converted {
				vvalue := gd.NewVariant(result.Interface())
				if vvalue.Type() != vtype {
					panic(fmt.Sprintf("gdextension: expected %v, got %v (%s)", vtype, vvalue.Type(), result.Type()))
				}
				ivalue = vvalue.Interface()
				converted = true
				goto retry
			}
			panic(fmt.Sprintf("gdextension: unsupported Go -> Godot type %v", reflect.TypeOf(val)))
		}
	}
}

// methodIsCallable reports whether every argument and result of the method
// is of a type that a variant can hold.
func methodIsCallable(method reflect.Method) bool {
	for i := 1; i < method.Type.NumIn(); i++ {
		if _, ok := gd.VariantTypeOf(method.Type.In(i)); !ok {
			return false
		}
	}
	for i := 0; i < method.Type.NumOut(); i++ {
		if _, ok := gd.VariantTypeOf(method.Type.Out(i)); !ok {
			return false
		}
	}
	return true
}
