package gdtype

import (
	"fmt"
	"strings"

	"graphics.gd/internal/gdjson"
)

var ClassDB map[string]gdjson.Class

func (s Name) InCore() bool {
	switch s {
	case "Object", "RefCounted":
		return true
	default:
		return false
	}
}

var Builtins = []Name{
	"String", "StringName", "PackedStringArray", "PackedInt32Array", "PackedInt64Array", "PackedFloat32Array",
	"PackedFloat64Array", "PackedVector2Array", "PackedVector3Array", "PackedVector4Array", "PackedColorArray", "PackedByteArray",
	"Vector2", "Vector2i", "Rect2", "Rect2i", "Vector3", "Vector3i", "Transform2D", "Vector4", "Vector4i",
	"Plane", "Quaternion", "AABB", "Basis", "Transform3D", "Projection", "Color", "NodePath", "RID",
	"Callable", "Signal", "Dictionary", "Array",
}

var builtinsMap = make(map[string]struct{})

func init() {
	for _, b := range Builtins {
		builtinsMap[string(b)] = struct{}{}
	}
}

func (s Name) IsBuiltin() bool {
	_, ok := builtinsMap[string(s)]
	return ok
}

type Name string

// packedArrayElem splits a "Packed.Array[ELEM]" type name into its element
// type and the PascalCase title used in the gd.Packed<Title>Array engine type.
func packedArrayElem(name Name) (elem, title string) {
	elem = strings.TrimPrefix(string(name), "Packed.Array[")
	elem = strings.TrimSuffix(elem, "]")
	title, _, _ = strings.Cut(elem, ".")
	title = strings.Title(title)
	return elem, title
}

// enginePointerElem returns the ELEM of an "Engine.Pointer[ELEM]" type name.
func enginePointerElem(name Name) string {
	elem := strings.TrimPrefix(string(name), "Engine.Pointer[")
	return strings.TrimSuffix(elem, "]")
}

func (name Name) Let(ctx string, val string) string {
	prefix := ""
	if strings.HasPrefix(string(name), "gd.") {
		prefix = "gd."
	}
	base := strings.TrimPrefix(string(name), "gd.")
	if after, ok := strings.CutPrefix(base, "ArrayOf"); ok {
		typed := prefix + "TypedArray" + after
		return fmt.Sprintf("%s(mmm.Let["+prefix+"Array](%v.Lifetime, %v.API, %v))", typed, ctx, ctx, val)
	}
	return fmt.Sprintf("mmm.Let[%v](%v.Lifetime, %v.API, %v)", name, ctx, ctx, val)
}

func (name Name) Underlying() string {
	prefix := ""
	if strings.HasPrefix(string(name), "gd.") {
		prefix = "gd."
	}
	base := strings.TrimPrefix(string(name), "gd.")
	if strings.HasPrefix(base, "ArrayOf") {
		return prefix + "Array"
	}
	return string(name)
}

func (name Name) ToUnderlying(val string) string {
	if name == "Basis.XYZ" {
		return fmt.Sprintf("Basis.Transposed(%v)", val)
	}
	if name == "Transform3D.BasisOrigin" {
		return fmt.Sprintf("gd.Transposed(%v)", val)
	}
	if name.Underlying() != string(name) {
		return fmt.Sprintf("%v.%v()", val, strings.TrimPrefix(name.Underlying(), "gd."))
	}
	return val
}

func (name Name) ConvertToSimple(val, simple string) string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") || name == "uintptr" {
		return val
	}
	if after, ok := strings.CutPrefix(val, "("); ok {
		val = after
		val = strings.TrimSuffix(val, ")")
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("gd.DictionaryMapFromMap[%v](%v)", name, val)
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return fmt.Sprintf("gd.ArrayFromSlice[%v](%v)", name, val)
	}
	switch simple {
	case "Euler.Degrees", "Euler.Radians":
		return fmt.Sprintf("%v.Vector3()", val)
	}
	switch name {
	case "Array.Any":
		if val == "Array.Nil" {
			return "Array.Nil"
		}
		return fmt.Sprintf("gd.EngineArrayFromSlice(%v)", val)

	case "Dictionary.Any":
		if val == "Dictionary.Nil" {
			return "Dictionary.Nil"
		}
		return fmt.Sprintf("gd.DictionaryFromMap(%v)", val)
	case "String.Readable":
		return fmt.Sprintf("String.From(%v)", val)
	case "Path.ToNode":
		return fmt.Sprintf("Path.ToNode(String.From(%v))", val)
	case "String.Name":
		return fmt.Sprintf("String.Name(String.From(%v))", val)
	case "int64", "float64", "Vector2.XY", "Vector2i.XY", "Rect2.PositionSize", "Rect2i.PositionSize",
		"Vector3.XYZ", "Vector3i.XYZ", "Transform2D.OriginXY", "Quaternion.IJKL",
		"AABB.PositionSize", "Color.RGBA", "Plane.NormalD", "Basis.XYZ", "Transform3D.BasisOrigin",
		"Vector4.XYZW", "Vector4i.XYZW", "RID.Any":
		return fmt.Sprintf("%s(%v)", name, val)
	case "Packed.Bytes":
		return fmt.Sprintf("Packed.BytesFrom(%v...)", val)
	case "Packed.Strings":
		return fmt.Sprintf("Packed.MakeStrings(%v...)", val)
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]", "Packed.Array[float64]":
		return fmt.Sprintf("Packed.New(%v...)", val)
	case "Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		elem, _ := packedArrayElem(name)
		if val == "[1][]Vector2.XY{}[0]" {
			return fmt.Sprintf("Packed.New[%s]()", elem)
		}
		return fmt.Sprintf("Packed.New(%v...)", val)
	case "Callable.Function":
		return fmt.Sprintf("Callable.New(%v)", val)
	case "variant.Any":
		return fmt.Sprintf("variant.New(%v)", val)
	case "Error.Code":
		return fmt.Sprintf("Error.New(%v)", val)
	default:
		return val
	}
}

func (name Name) ConvertToGo(val string, simple string) string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") || name == "uintptr" {
		return val
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("gd.DictionaryAs[%s](%s.Any())", simple, val)
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return fmt.Sprintf("gd.ArrayAs[%s](gd.InternalArray(%s))", simple, val)
	}
	switch simple {
	case "Euler.Radians":
		return fmt.Sprintf("Vector3.EulerRadians(%v)", val)
	case "Euler.Degrees":
		return fmt.Sprintf("Vector3.EulerDegrees(%v)", val)
	}
	switch name {
	case "String.Readable", "Path.ToNode", "String.Name":
		return fmt.Sprintf("%v.String()", val)
	case "Error.Code":
		return fmt.Sprintf("gd.ToError(%v)", val)
	case "int64", "RID.Any":
		return fmt.Sprintf("%s(%v)", simple, val)
	case "float64":
		return fmt.Sprintf("Float.X(%v)", val)
	case "Packed.Bytes":
		return fmt.Sprintf("%v.Bytes()", val)
	case "Packed.Strings":
		return fmt.Sprintf("%v.Strings()", val)
	case "Packed.Array[int32]":
		elem := strings.TrimPrefix(string(simple), "[]")
		if elem == "int32" {
			return fmt.Sprintf("slices.Collect(%v.Values())", val)
		}
		return fmt.Sprintf("gd.IntsCollectAs[%s](%v.Values())", elem, val)
	case "Packed.Array[int64]":
		elem := strings.TrimPrefix(string(simple), "[]")
		if elem == "int64" {
			return fmt.Sprintf("slices.Collect(%v.Values())", val)
		}
		return fmt.Sprintf("gd.IntsCollectAs[%s](%v.Values())", elem, val)
	case "Packed.Array[float32]", "Packed.Array[float64]",
		"Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		return fmt.Sprintf("slices.Collect(%v.Values())", val)
	case "variant.Any":
		return fmt.Sprintf("%v.Interface()", val)
	case "Array.Any":
		return fmt.Sprintf("gd.ArrayAs[%s](gd.InternalArray(%s))", simple, val)
	case "Dictionary.Any":
		return fmt.Sprintf("gd.DictionaryAs[%s](%s)", simple, val)
	case "Callable.Function":
		return fmt.Sprintf("gd.CallableAs[%s](gd.InternalCallable(%s))", simple, val)
	default:
		return val
	}
}

// LoadFromRawPointerValue emits the expression that wraps a raw engine
// pointer value into the corresponding high-level Go type. Used for both
// return values (consumed on the calling thread) and callback arguments.
func (name Name) LoadFromRawPointerValue(val string) string {
	return name.loadFromRawPointerValue(val, false)
}

// LoadFromRawPointerValuePinned is like [LoadFromRawPointerValue] but the
// underlying managed pointer is pinned with pointers.Pin, so the
// main-thread per-frame Cycle cannot reclaim it while the value is live.
// Use this for Godot→Go callback arguments, which are borrowed for the
// duration of the callback and released with EndPointer on return: the
// callback may run off the main thread (and may block), so an unpinned
// handle could be freed mid-call by a concurrent Cycle. EndPointer still
// frees the pinned handle (End ignores the pin bit), so there is no leak.
func (name Name) LoadFromRawPointerValuePinned(val string) string {
	return name.loadFromRawPointerValue(val, true)
}

func (name Name) loadFromRawPointerValue(val string, pin bool) string {
	// newFunc emits the managed-pointer constructor for the element type.
	// For callback arguments we wrap it in pointers.Pin so a concurrent
	// main-thread Cycle can't free the handle mid-call; everything else
	// uses the plain Cycle-managed New.
	newFunc := func(elem, arg string) string {
		if pin {
			return fmt.Sprintf("pointers.Pin(pointers.New[%s](%s))", elem, arg)
		}
		return fmt.Sprintf("pointers.New[%s](%s)", elem, arg)
	}
	if strings.HasPrefix(string(name), "Engine.Pointer[") {
		elem := enginePointerElem(name)
		return fmt.Sprintf("gdmemory.WrapPointer[%s](%s)", elem, val)
	}
	if name == "uintptr" {
		return fmt.Sprintf("gd.AddressOf(%s)", val)
	}
	// The gd.Wrap* helpers pack tracked frame-temporary state on the main
	// thread and anchored GC-managed state off it, so that goroutine-held
	// convenience values are not freed underneath their holder by the main
	// thread's per-frame pointers.Cycle. Pinned callback arguments pass
	// through the helpers unchanged.
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("Dictionary.Through(gd.WrapDictionary[%s](%s))", strings.TrimSuffix(strings.TrimPrefix(string(name), "Dictionary.Map["), "]"), newFunc("gd.Dictionary", val))
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		_, elem, _ := strings.Cut(string(name), "Array.Contains[")
		elem = strings.TrimSuffix(elem, "]")
		return fmt.Sprintf("Array.Through(gd.WrapArray[%s](%s))", elem, newFunc("gd.Array", val))
	}
	switch name {
	case "Signal.Any":
		return fmt.Sprintf("Signal.Via(gd.WrapSignal(%s))", newFunc("gd.Signal", val))
	case "Array.Any":
		return fmt.Sprintf("Array.Through(gd.WrapArray[variant.Any](%s))", newFunc("gd.Array", val))
	case "String.Readable":
		return fmt.Sprintf("String.Via(gd.WrapString(%s))", newFunc("gd.String", val))
	case "Dictionary.Any":
		return fmt.Sprintf("Dictionary.Through(gd.WrapDictionary[variant.Any,variant.Any](%s))", newFunc("gd.Dictionary", val))
	case "[1]gdreference.Object":
		return fmt.Sprintf("[1]gdreference.Object{gdreference.OwnObject(%s, gd.Free)}", val)
	case "Callable.Function":
		return fmt.Sprintf("Callable.Through(gd.WrapCallable(%s))", newFunc("gd.Callable", val))
	case "Path.ToNode":
		return fmt.Sprintf("Path.ToNode(String.Via(gd.WrapNodePath(%s)))", newFunc("gd.NodePath", val))
	case "String.Name":
		return fmt.Sprintf("String.Name(String.Via(gd.WrapStringName(%s)))", newFunc("gd.StringName", val))
	case "Packed.Bytes":
		return fmt.Sprintf("Packed.Bytes{Array: Packed.Array[byte](Array.Through(gd.WrapPacked[gd.PackedByteArray, byte](pointers.Let[gd.PackedByteArray](%s))))}", val)
	case "Packed.Strings":
		return fmt.Sprintf("Packed.Strings(Array.Through(gd.WrapPackedStrings(pointers.Let[gd.PackedStringArray](%s))))", val)
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]", "Packed.Array[float64]",
		"Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		elem, title := packedArrayElem(name)
		return fmt.Sprintf("Packed.Array[%s](Array.Through(gd.WrapPacked[gd.Packed%sArray, %s](pointers.Let[gd.Packed%sArray](%s))))",
			elem, title, elem, title, val)
	case "variant.Any":
		return fmt.Sprintf("variant.Implementation(gd.WrapVariant(%s))", newFunc("gd.Variant", val))
	case "Error.Code":
		return fmt.Sprintf("Error.Code(%s)", val)
	case "Basis.XYZ":
		return fmt.Sprintf("Basis.Transposed(%v)", val)
	case "Transform3D.BasisOrigin":
		return fmt.Sprintf("gd.Transposed(%v)", val)
	default:
		_, argIsPtr := name.IsPointer()
		if name == "Object" {
			return fmt.Sprintf("[1]gdreference.Object{gdreference.OwnObject(%v, gd.Free)}\n", val)
		}
		class_name := strings.TrimPrefix(string(name), "[1]gdclass.")
		_, ok := ClassDB[class_name]
		if ok && argIsPtr {
			return fmt.Sprintf("%s{gdclass.New%s(gdreference.OwnObject(%v, gd.Free))}\n", name, class_name, val)
		}
		if argIsPtr {
			return newFunc(string(name), val)
		} else {
			return fmt.Sprintf("%v", val)
		}
	}
}

// EndResult is [Name.EndPointer] for the result of a function that the
// engine called, which it keeps: a string that is one of Go's constants is
// copied for it (see gd.EndString).
func (name Name) EndResult(val string) string {
	switch name {
	case "String.Readable":
		return fmt.Sprintf("gd.EndString(gd.InternalString(%v))", val)
	case "String.Name":
		return fmt.Sprintf("gd.EndStringName(gd.InternalStringName(%v))", val)
	}
	// an object that Go has only borrowed is a result all the same.
	return strings.Replace(name.EndPointer(val), "gdreference.EndObject(", "gdreference.ResultObject(", 1)
}

func (name Name) EndPointer(val string) string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") {
		return "gdmemory.Barrier()"
	}
	if name == "uintptr" {
		return fmt.Sprintf("func(v uintptr)(uintptr,bool){return v,true}(%s)", val)
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("pointers.End(gd.InternalDictionary(%v))", val)
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return fmt.Sprintf("pointers.End(gd.InternalArray(%v))", val)
	}
	switch name {
	case "Signal.Any":
		return fmt.Sprintf("pointers.End(gd.InternalSignal(%v))", val)
	case "Array.Any":
		return fmt.Sprintf("pointers.End(gd.InternalArray(%v))", val)
	case "String.Readable":
		return fmt.Sprintf("pointers.End(gd.InternalString(%v))", val)
	case "Dictionary.Any":
		return fmt.Sprintf("pointers.End(gd.InternalDictionary(%v))", val)
	case "Callable.Function":
		return fmt.Sprintf("pointers.End(gd.InternalCallable(%v))", val)
	case "Path.ToNode":
		return fmt.Sprintf("pointers.End(gd.InternalNodePath(%v))", val)
	case "String.Name":
		return fmt.Sprintf("pointers.End(gd.InternalStringName(%v))", val)
	case "Packed.Bytes":
		return fmt.Sprintf("pointers.End(gd.InternalPacked[gd.PackedByteArray,byte](Packed.Array[byte](%v.Array)))", val)
	case "Packed.Strings":
		return fmt.Sprintf("pointers.End(gd.InternalPackedStrings(%v))", val)
	case "variant.Any":
		return fmt.Sprintf("pointers.End(gd.InternalVariant(%v))", val)
	case "Error.Code":
		return fmt.Sprintf("func(e Error.Code)(int64,bool){return int64(e),true}(%s)", val)
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]", "Packed.Array[float64]",
		"Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		elem, title := packedArrayElem(name)
		return fmt.Sprintf("pointers.End(gd.InternalPacked[gd.Packed%sArray,%s](%v))", title, elem, val)
	default:
		name := strings.TrimPrefix(string(name), "classdb.")
		name = strings.TrimPrefix(name, "[1]gdclass.")
		if name == "[1]gdreference.Object" {
			return fmt.Sprintf("gdreference.EndObject(%v[0])", val)
		}
		class, ok := ClassDB[strings.TrimPrefix(name, "[1]gdclass.")]
		if ok {
			return fmt.Sprintf("gdreference.EndObject(gdclass.Get%v(%v[0])[0])", class.Name, val)
		}
		return fmt.Sprintf("pointers.End(%v)", val)
	}
}

// SetRefCountedResult returns the statement that writes val to a pointer
// call's result p_back, for a result whose type is a RefCounted class: the
// result is the engine's Ref<T>, which takes its own reference (see
// gd.UnsafeSetRefCounted), as godot-cpp writes one. prefix is how the
// generated file names graphics.gd/internal.
func (name Name) SetRefCountedResult(prefix, val string) (string, bool) {
	class, ok := ClassDB[strings.TrimPrefix(strings.TrimPrefix(string(name), "classdb."), "[1]gdclass.")]
	if !ok || !class.IsRefcounted {
		return "", false
	}
	return fmt.Sprintf("%sUnsafeSetRefCounted(p_back, gdreference.GetObject(gdclass.Get%v(%v[0])[0]))", prefix, class.Name, val), true
}

func (name Name) LoadOntoCallFrame(val string) string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") {
		elem := enginePointerElem(name)
		return fmt.Sprintf("\tcallframe.Arg(frame, gdmemory.UnwrapPointer[%s](%s))\n", elem, val)
	}
	if name == "uintptr" {
		return fmt.Sprintf("\tcallframe.Arg(frame, gd.PointerOf(%s))\n", val)
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalDictionary(%v)))\n", val)
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalArray(%v)))\n", val)
	}
	switch name {
	case "variant.Any":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalVariant(%v)))\n", val)
	case "Error.Code":
		return fmt.Sprintf("\tcallframe.Arg(frame, int64(%v))\n", val)
	case "Basis.XYZ":
		return fmt.Sprintf("\tcallframe.Arg(frame, Basis.Transposed(%v))\n", val)
	case "Transform3D.BasisOrigin":
		return fmt.Sprintf("\tcallframe.Arg(frame, gd.Transposed(%v))\n", val)
	case "Signal.Any":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalSignal(%v)))\n", val)
	case "Array.Any":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalArray(%v)))\n", val)
	case "String.Readable":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalString(%v)))\n", val)
	case "Dictionary.Any":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalDictionary(%v)))\n", val)
	case "Callable.Function":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalCallable(%v)))\n", val)
	case "Path.ToNode":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalNodePath(%v)))\n", val)
	case "String.Name":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalStringName(%v)))\n", val)
	case "Packed.Bytes":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalPacked[gd.PackedByteArray,byte](Packed.Array[byte](%v.Array))))\n", val)
	case "Packed.Strings":
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalPackedStrings(%v)))\n", val)
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]", "Packed.Array[float64]",
		"Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		elem, title := packedArrayElem(name)
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(gd.InternalPacked[gd.Packed%sArray, %s](%v)))\n", title, elem, val)
	}
	_, argIsPtr := name.IsPointer()
	if argIsPtr {
		return fmt.Sprintf("\tcallframe.Arg(frame, pointers.Get(%v))\n", val)
	} else {
		return fmt.Sprintf("\tcallframe.Arg(frame, %v)\n", val)
	}
}

func (name Name) IsPointer() (string, bool) {
	t := string(name)
	t = strings.TrimPrefix(t, "[1]")
	t = strings.TrimPrefix(t, "gd.")
	t = strings.TrimPrefix(t, "gdclass.")
	t = strings.TrimPrefix(t, "[1]gdclass.")
	if strings.HasPrefix(t, "Engine.Pointer[") {
		return "gdunsafe.Pointer", true
	}
	if t == "uintptr" {
		return "gdunsafe.Pointer", true
	}
	if strings.HasPrefix(t, "Dictionary.Map[") {
		return "gdunsafe.Dictionary", true
	}
	if strings.HasPrefix(t, "Array.Contains[") {
		return "gdunsafe.Array", true
	}
	switch t {
	case "String":
		return "gdunsafe.String", true
	case "StringName":
		return "gdunsafe.StringName", true
	case "NodePath":
		return "gdunsafe.NodePath", true
	case "Array.Any":
		return "gdunsafe.Array", true
	case "String.Readable":
		return "gdunsafe.String", true
	case "Path.ToNode":
		return "gdunsafe.NodePath", true
	case "String.Name":
		return "gdunsafe.StringName", true
	case "Dictionary.Any":
		return "gdunsafe.Dictionary", true
	case "Signal", "Signal.Any":
		return "gdunsafe.Signal", true
	case "Callable":
		return "gdunsafe.Callable", true
	case "Callable.Function":
		return "gdunsafe.Callable", true
	case "Packed.Bytes":
		return "gdunsafe.PackedArray[byte]", true
	case "Packed.Strings":
		return "gdunsafe.PackedArray[gdunsafe.String]", true
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]",
		"Packed.Array[float64]", "Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]",
		"Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		return "gdunsafe.Packed" + strings.TrimPrefix(t, "Packed."), true
	case "Variant", "variant.Any":
		return "gdunsafe.Variant", true
	case "gdreference.Object":
		return "gdunsafe.Object", true
	case "Error.Code":
		return "int64", true
	default:
		if entry, ok := ClassDB[t]; ok && !entry.IsEnum {
			return "gdunsafe.Object", true
		}
		return "", false
	}
}

func (name Name) CallframeType() string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") {
		return "gdunsafe.Pointer"
	}
	if name == "uintptr" {
		return "gdunsafe.Pointer"
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return "gdunsafe.Dictionary"
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return "gdunsafe.Array"
	}
	switch name {
	case "variant.Any":
		return "gdunsafe.Variant"
	case "Error.Code":
		return "int64"
	case "Basis.XYZ":
		return "Basis.XYZ"
	case "Transform3D.BasisOrigin":
		return "Transform3D.BasisOrigin"
	case "Signal.Any":
		return "gdunsafe.Signal"
	case "Array.Any":
		return "gdunsafe.Array"
	case "String.Readable":
		return "gdunsafe.String"
	case "Dictionary.Any":
		return "gdunsafe.Dictionary"
	case "Callable.Function":
		return "gdunsafe.Callable"
	case "Path.ToNode":
		return "gdunsafe.NodePath"
	case "String.Name":
		return "gdunsafe.StringName"
	case "Packed.Bytes":
		return "gdunsafe.PackedArray[byte]"
	case "Packed.Strings":
		return "gdunsafe.PackedArray[gdunsafe.String]"
	case "Packed.Array[int32]":
		return "gdunsafe.PackedArray[int32]"
	case "Packed.Array[int64]":
		return "gdunsafe.PackedArray[int64]"
	case "Packed.Array[float32]":
		return "gdunsafe.PackedArray[float32]"
	case "Packed.Array[float64]":
		return "gdunsafe.PackedArray[float64]"
	case "Packed.Array[Vector2.XY]":
		return "gdunsafe.PackedArray[Vector2.XY]"
	case "Packed.Array[Vector3.XYZ]":
		return "gdunsafe.PackedArray[Vector3.XYZ]"
	case "Packed.Array[Vector4.XYZW]":
		return "gdunsafe.PackedArray[Vector4.XYZW]"
	case "Packed.Array[Color.RGBA]":
		return "gdunsafe.PackedArray[Color.RGBA]"
	}
	_, argIsPtr := name.IsPointer()
	if argIsPtr {
		return "gdunsafe.Object"
	} else {
		if entry, ok := ClassDB[string(name)]; ok && entry.IsEnum {
			return "int64"
		}
		return string(name)
	}
}

func (name Name) CallframeValue(val string) string {
	if strings.HasPrefix(string(name), "Engine.Pointer[") {
		elem := enginePointerElem(name)
		return fmt.Sprintf("gdmemory.UnwrapPointer[%s](%s)", elem, val)
	}
	if name == "uintptr" {
		return fmt.Sprintf("gd.PointerOf(%s)", val)
	}
	if strings.HasPrefix(string(name), "Dictionary.Map[") {
		return fmt.Sprintf("pointers.Get(gd.InternalDictionary(%v))", val)
	}
	if strings.HasPrefix(string(name), "Array.Contains[") {
		return fmt.Sprintf("pointers.Get(gd.InternalArray(%v))", val)
	}
	switch name {
	case "variant.Any":
		return fmt.Sprintf("pointers.Get(gd.InternalVariant(%v))", val)
	case "Error.Code":
		return fmt.Sprintf("int64(%v)", val)
	case "Basis.XYZ":
		return fmt.Sprintf("Basis.Transposed(%v)", val)
	case "Transform3D.BasisOrigin":
		return fmt.Sprintf("gd.Transposed(%v)", val)
	case "Signal.Any":
		return fmt.Sprintf("pointers.Get(gd.InternalSignal(%v))", val)
	case "Array.Any":
		return fmt.Sprintf("pointers.Get(gd.InternalArray(%v))", val)
	case "String.Readable":
		return fmt.Sprintf("pointers.Get(gd.InternalString(%v))", val)
	case "Dictionary.Any":
		return fmt.Sprintf("pointers.Get(gd.InternalDictionary(%v))", val)
	case "Callable.Function":
		return fmt.Sprintf("pointers.Get(gd.InternalCallable(%v))", val)
	case "Path.ToNode":
		return fmt.Sprintf("pointers.Get(gd.InternalNodePath(%v))", val)
	case "String.Name":
		return fmt.Sprintf("pointers.Get(gd.InternalStringName(%v))", val)
	case "Packed.Bytes":
		return fmt.Sprintf("pointers.Get(gd.InternalPacked[gd.PackedByteArray,byte](Packed.Array[byte](%v.Array)))", val)
	case "Packed.Strings":
		return fmt.Sprintf("pointers.Get(gd.InternalPackedStrings(%v))", val)
	case "Packed.Array[int32]", "Packed.Array[int64]", "Packed.Array[float32]", "Packed.Array[float64]",
		"Packed.Array[Vector2.XY]", "Packed.Array[Vector3.XYZ]", "Packed.Array[Vector4.XYZW]", "Packed.Array[Color.RGBA]":
		elem, title := packedArrayElem(name)
		return fmt.Sprintf("pointers.Get(gd.InternalPacked[gd.Packed%sArray, %s](%v))", title, elem, val)
	}
	_, argIsPtr := name.IsPointer()
	if argIsPtr {
		return fmt.Sprintf("%v", val)
	} else {
		if entry, ok := ClassDB[string(name)]; ok && entry.IsEnum {
			return fmt.Sprintf("int64(%v)", val)
		}
		return fmt.Sprintf("%v", val)
	}
}
