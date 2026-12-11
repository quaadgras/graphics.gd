//go:build !generate && cgo && !wasm

package gd_test

import (
	"io"
	"slices"
	"testing"
	"unicode/utf16"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb/OS"
	gd "graphics.gd/internal"
	"graphics.gd/internal/ring"
	"graphics.gd/variant"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector2"
)

type unsafeAssociation struct {
	removed bool
}

func (b *unsafeAssociation) Reference(increment bool) bool { return true }
func (b *unsafeAssociation) Removed()                           { b.removed = true }

// TestUnsafeMore covers the parts of gdunsafe that TestUnsafe leaves alone:
// the engine's memory, the other encodings, what a variant can be asked,
// types and the functions looked up for them, shapes, and more of what an
// object and a class can do.
func TestUnsafeMore(t *testing.T) {
	intern := func(s string) gdunsafe.StringName { return gdunsafe.UTF8.DecodeName(s) }
	text := func(s gdunsafe.String) string {
		defer gdunsafe.Free(s)
		return gdunsafe.UTF8.EncodeToString(s)
	}
	integer := func(v gdunsafe.Variant) int64 { return v.To[int64]() }

	t.Run("Version", func(t *testing.T) {
		want := gd.VersionMajor()<<16 | gd.VersionMinor()<<8 | gd.VersionPatch()
		if got := gd.VersionHex(); got != want {
			t.Fatalf("hex %x, want %x", got, want)
		}
		gd.VersionTimestamp() // 0 where the build has none, as an official one does
		if status := text(gd.VersionStatus()); status == "" {
			t.Fatal("no status")
		}
		text(gd.VersionBuild())
		text(gd.VersionHash())
	})

	t.Run("Memory", func(t *testing.T) {
		ptr := gdunsafe.Allocation(16)
		if ptr == 0 {
			t.Fatal("Allocation returned nothing")
		}
		ptr.Clear(16)
		var zero [16]byte
		var got [16]byte
		r := gdunsafe.Pointer(ptr)
		var reader io.Reader = &r
		for _, half := range [][]byte{got[:8], got[8:]} {
			if n, err := reader.Read(half); n != len(half) || err != nil {
				t.Fatalf("Read: %d, %v", n, err)
			}
		}
		if r != gdunsafe.Pointer(ptr)+16 {
			t.Fatalf("Read advanced to %d past the start, want 16", r-gdunsafe.Pointer(ptr))
		}
		if got != zero {
			t.Fatalf("after Clear: %v", got)
		}
		want := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		cursor := ptr
		var w io.Writer = &cursor
		for _, half := range [][]byte{want[:8], want[8:]} {
			if n, err := w.Write(half); n != len(half) || err != nil {
				t.Fatalf("Write: %d, %v", n, err)
			}
		}
		if cursor != ptr+16 {
			t.Fatalf("Write advanced to %d past the start, want 16", cursor-ptr)
		}
		ptr = ptr.Resize(64)
		r = gdunsafe.Pointer(ptr)
		r.Read(got[:])
		if got != want {
			t.Fatalf("after Resize: %v", got)
		}
		words := gdunsafe.MutablePointerTo[uint32](ptr)
		words.AddBytes(8).Set(0xCAFEF00D)
		if got := gdunsafe.PointerTo[uint32](ptr).AddBytes(8).Get(); got != 0xCAFEF00D {
			t.Fatalf("word at 8: %x", got)
		}
		ptr.Free()

		// AudioFrame is two 32-bit floats.
		frame := gdunsafe.TypeByName("AudioFrame")
		defer frame.Free()
		if size := frame.Size(); size != 8 {
			t.Fatalf("sizeof(AudioFrame) = %d", size)
		}
		// The builtin types are as this module lays them out.
		for name, want := range map[string]uintptr{
			"Vector2":          unsafe.Sizeof(Vector2.XY{}),
			"Transform3D":      unsafe.Sizeof(Transform3D.BasisOrigin{}),
			"int":              8,
			"String":           unsafe.Sizeof(gdunsafe.String{}),
			"Callable":         unsafe.Sizeof(gdunsafe.Callable{}),
			"PackedInt32Array": unsafe.Sizeof(gdunsafe.PackedArray[int32]{}),
			"Object":           unsafe.Sizeof(uintptr(0)),
			"Variant":          unsafe.Sizeof(gdunsafe.Variant{}),
		} {
			named := gdunsafe.TypeByName(name)
			size := named.Size()
			named.Free()
			if size != int(want) {
				t.Fatalf("sizeof(%s) = %d, not %d", name, size, want)
			}
		}
	})

	t.Run("Encodings", func(t *testing.T) {
		// An encoding's text is a Go string of its bytes: UTF-16 in the
		// platform's byte order, two bytes to a unit.
		const sample = "héllo, wörld ✓"
		s8 := gdunsafe.UTF8.Decode(sample)
		if got := gdunsafe.UTF8.EncodeToString(s8); got != sample {
			t.Fatalf("UTF-8: %q", got)
		}
		units := utf16.Encode([]rune(sample))
		encoded := gdunsafe.UTF16.EncodeToString(s8)
		if len(encoded) != len(units)*2 {
			t.Fatalf("UTF-16: %d bytes for %d units", len(encoded), len(units))
		}
		for i, unit := range units {
			if got := *(*uint16)(unsafe.Pointer(unsafe.StringData(encoded[i*2:]))); got != unit {
				t.Fatalf("UTF-16: unit %d is %x, want %x", i, got, unit)
			}
		}
		for _, enc := range []gdunsafe.Encoding{gdunsafe.UTF16, gdunsafe.UTF32, gdunsafe.Wide} {
			back := enc.Decode(enc.EncodeToString(s8))
			if got := gdunsafe.UTF8.EncodeToString(back); got != sample {
				t.Fatalf("encoding %d and back: %q", enc, got)
			}
			gdunsafe.Free(back)
		}
		if got := len(gdunsafe.UTF32.EncodeToString(s8)); got != len([]rune(sample))*4 {
			t.Fatalf("UTF-32: %d bytes", got)
		}
		gdunsafe.Free(s8)
		latin := gdunsafe.Latin1.Decode("plain")
		if got := gdunsafe.Latin1.EncodeToString(latin); got != "plain" {
			t.Fatalf("latin1: %q", got)
		}
		gdunsafe.Free(latin)

		s := gdunsafe.UTF8.Decode("añb")
		if got := []rune{s.Index(0), s.Index(1), s.Index(2)}; string(got) != "añb" {
			t.Fatalf("runes %q", string(got))
		}
		if got := rune(s.Pointer().AddBytes(4).Get()); got != 'ñ' {
			t.Fatalf("rune through the pointer: %q", got)
		}
		buf := make([]byte, 2)
		if n := gdunsafe.UTF8.EncodeToBytes(s, buf); n != 4 {
			t.Fatalf("Encode into a short buffer reports %d bytes, want the 4 it needs", n)
		}
		s.Resize(2) // one character and the terminator
		if got := gdunsafe.UTF8.EncodeToString(s); got != "a" {
			t.Fatalf("after Resize: %q", got)
		}
		gdunsafe.Free(s)

		if intern("the_same_name") != intern("the_same_name") {
			t.Fatal("a name interned twice is two names")
		}
		if gdunsafe.Latin1.DecodeName("the_same_name") != intern("the_same_name") {
			t.Fatal("a name interned from Latin-1 is another name")
		}
	})

	t.Run("VariantValues", func(t *testing.T) {
		a, b := gdunsafe.NewVariant(int64(42)), gdunsafe.NewVariant(int64(42))
		if a.Hash(0) != b.Hash(0) || !a.HashCompare(b) {
			t.Fatal("equal integers hash differently")
		}
		if a.HashCompare(gdunsafe.NewVariant(int64(43))) {
			t.Fatal("42 compares equal to 43")
		}
		if a.Type() != variant.TypeInt || !a.Bool() || gdunsafe.NewVariant(int64(0)).Bool() {
			t.Fatal("type or truth of an integer")
		}
		if got := text(a.EngineString()); got != "42" {
			t.Fatalf("42 as text: %q", got)
		}
		if got := integer(a.Copy(false)); got != 42 {
			t.Fatalf("copy: %d", got)
		}
		if got := a.Data[int64]().Get(); got != 42 {
			t.Fatalf("data: %d", got)
		}

		f := gdunsafe.NewVariant(2.5)
		back := f.To[float64]()
		if f.Type() != variant.TypeFloat || back != 2.5 {
			t.Fatalf("float round trip: %v %v", f.Type(), back)
		}

		v := gdunsafe.NewVariant(Vector2.XY{X: 3, Y: 4})
		x, ok := v.Field(intern("x"))
		if !ok || x.To[float64]() != 3 {
			t.Fatal("Vector2.x")
		}
		if _, ok := v.Field(intern("no_such_field")); ok {
			t.Fatal("found a field that does not exist")
		}
		if !v.SetField(intern("y"), gdunsafe.NewVariant(float64(8))) {
			t.Fatal("SetField")
		}
		if got := v.To[Vector2.XY](); got != (Vector2.XY{X: 3, Y: 8}) {
			t.Fatalf("after SetField: %v", got)
		}
		if got, ok, out := v.Index(1); !ok || out || got.To[float64]() != 8 {
			t.Fatal("Vector2[1]")
		}
		if _, _, out := v.Index(5); !out {
			t.Fatal("Vector2[5] is not out of bounds")
		}
		if !v.HasMethod(intern("length")) || v.HasMethod(intern("no_such_method")) {
			t.Fatal("HasMethod")
		}
		if _, err := v.Call(intern("no_such_method")); !err.Failed() {
			t.Fatal("calling a method that does not exist succeeded")
		}
	})

	t.Run("VariantContainers", func(t *testing.T) {
		array, err := gdunsafe.TypeFrom(variant.TypeArray).Construct()
		if err.Failed() {
			t.Fatal(err)
		}
		defer array.Free()
		for i := range int64(4) {
			array.Call(intern("push_back"), gdunsafe.NewVariant(i+1))
		}
		if ok, out := array.SetIndex(0, gdunsafe.NewVariant(int64(10))); !ok || out {
			t.Fatal("SetIndex")
		}
		if _, out := array.SetIndex(9, gdunsafe.NewVariant(int64(1))); !out {
			t.Fatal("array[9] is not out of bounds")
		}
		iter, ok := array.Iterator()
		if !ok {
			t.Fatal("an array cannot be iterated")
		}
		var sum int64
		for more := true; more; more = iter.Next() {
			value, ok := iter.Value()
			if !ok {
				t.Fatal("no value at the iterator")
			}
			sum += integer(value)
		}
		iter.Free()
		if sum != 10+2+3+4 {
			t.Fatalf("sum of the array: %d", sum)
		}
		sum = 0
		for value := range array.Values() {
			sum += integer(value)
		}
		if sum != 10+2+3+4 {
			t.Fatalf("sum of the array's Values: %d", sum)
		}
		var first int64
		for value := range array.Values() {
			first = integer(value)
			break
		}
		if first != 10 {
			t.Fatalf("first of the array's Values: %d", first)
		}
		typedArray := array.To[gdunsafe.Array]()
		sum = 0
		for value := range typedArray.Values() {
			sum += integer(value)
		}
		gdunsafe.Free(typedArray)
		if sum != 10+2+3+4 {
			t.Fatalf("sum of the Array's Values: %d", sum)
		}
		if _, ok := gdunsafe.NewVariant(int64(1)).Field(intern("x")); ok {
			t.Fatal("an integer has a field")
		}

		dict, _ := gdunsafe.TypeFrom(variant.TypeDictionary).Construct()
		defer dict.Free()
		key := gdunsafe.NewVariant(int64(7))
		if !dict.Set(key, gdunsafe.NewVariant(int64(49))) {
			t.Fatal("Set")
		}
		if got, ok := dict.Get(key); !ok || integer(got) != 49 {
			t.Fatal("Get")
		}
		if has, valid := dict.Has(key); !has || !valid {
			t.Fatal("Has")
		}
		if has, _ := dict.Has(gdunsafe.NewVariant(int64(8))); has {
			t.Fatal("has a key that was never set")
		}
		typedDict := dict.To[gdunsafe.Dictionary]()
		typedDict.Insert(gdunsafe.NewVariant(int64(8)), gdunsafe.NewVariant(int64(64)))
		var keys, values []int64
		for k, v := range typedDict.KeyValues() {
			keys, values = append(keys, integer(k)), append(values, integer(v))
		}
		gdunsafe.Free(typedDict)
		if !slices.Equal(keys, []int64{7, 8}) || !slices.Equal(values, []int64{49, 64}) {
			t.Fatalf("the Dictionary's KeyValues: %v, %v", keys, values)
		}
		typed := dict.To[gdunsafe.Dictionary]()
		entries := gdunsafe.KeyerFor[gdunsafe.Dictionary]()
		if !entries.Has(typed, key) {
			t.Fatal("Keyer.Has")
		}
		if got := integer(entries.Get(typed, key)); got != 49 {
			t.Fatalf("Keyer.Get: %d", got)
		}
		other := gdunsafe.NewVariant(int64(9))
		entries.Set(&typed, other, gdunsafe.NewVariant(int64(81)))
		if !entries.Has(typed, other) || integer(entries.Get(typed, other)) != 81 {
			t.Fatal("Keyer.Set")
		}
		gdunsafe.Free(typed)

		// An object's elements by key are its properties.
		node := gdunsafe.New(gdunsafe.Class(intern("Node")))
		properties := gdunsafe.KeyerFor[gdunsafe.Object]()
		nameKey := gdunsafe.NewVariant(intern("name"))
		if !properties.Has(node, nameKey) {
			t.Fatal("a Node has no name")
		}
		properties.Set(&node, nameKey, gdunsafe.NewVariant(intern("Keyed")))
		named := properties.Get(node, nameKey)
		if named.Type() != variant.TypeStringName || named.To[gdunsafe.StringName]() != intern("Keyed") {
			t.Fatal("the Node was not renamed")
		}
		named.Free()
		nameKey.Free()
		node.Free()

		// A type has its shape, and one for objects has their class.
		if got := gdunsafe.TypeFor[Vector2.XY](); got.Variant() != variant.TypeVector2 || got.Shape() != gdunsafe.ShapeVector2 {
			t.Fatalf("TypeFor[Vector2.XY]: %v, shape %v", got.Variant(), got.Shape())
		}
		nodes := gdunsafe.Class(intern("Node")).Type()
		if nodes.Variant() != variant.TypeObject || nodes.Shape() != gdunsafe.ShapeObject || nodes.Class() != gdunsafe.Class(intern("Node")) {
			t.Fatal("the type of a class is not that of its objects")
		}
		na := gdunsafe.ConstructorFor[gdunsafe.Array](0).CallShaped(gdunsafe.ShapeArray, nil)
		na.SetType(nodes)
		nv := gdunsafe.NewVariant(na)
		gdunsafe.Free(na)
		if got, _ := nv.Call(intern("get_typed_class_name")); text(got.To[gdunsafe.String]()) != "Node" {
			t.Fatal("the array is not typed by class")
		}
		nv.Free()

		// An array can be told its type while there is one reference to it.
		ta := gdunsafe.ConstructorFor[gdunsafe.Array](0).CallShaped(gdunsafe.ShapeArray, nil)
		ta.SetType(gdunsafe.TypeFor[int64]())
		tv := gdunsafe.NewVariant(ta)
		defer tv.Free()
		if is, err := tv.Call(intern("is_typed")); err.Failed() || !is.Bool() {
			t.Fatal("the array is not typed")
		}
		if got, _ := tv.Call(intern("get_typed_builtin")); integer(got) != int64(variant.TypeInt) {
			t.Fatalf("typed as %d", integer(got))
		}
		var second gdunsafe.Array
		second.Set(ta)
		sv := gdunsafe.NewVariant(second)
		tv.Call(intern("push_back"), gdunsafe.NewVariant(int64(5)))
		if size, _ := sv.Call(intern("size")); integer(size) != 1 {
			t.Fatal("a reference to the array does not see what is added to it")
		}
		sv.Free()
		gdunsafe.Free(second)
		gdunsafe.Free(ta)
	})

	t.Run("Types", func(t *testing.T) {
		if got := text(gdunsafe.TypeFrom(variant.TypeVector2).Name()); got != "Vector2" {
			t.Fatalf("name of Vector2: %q", got)
		}
		vector2 := gdunsafe.TypeByName("Vector2")
		defer vector2.Free()
		if got := vector2.Variant(); got != variant.TypeVector2 {
			t.Fatalf("Vector2 by name: %v", got)
		}
		vector9 := gdunsafe.TypeByName("Vector9")
		defer vector9.Free()
		if got := vector9.Variant(); got != variant.TypeNil {
			t.Fatalf("a type that does not exist, by name: %v", got)
		}
		if !gdunsafe.TypeFrom(variant.TypeInt).ConvertibleTo(gdunsafe.TypeFrom(variant.TypeFloat), false) {
			t.Fatal("an integer does not convert to a float")
		}
		if gdunsafe.TypeFrom(variant.TypeDictionary).ConvertibleTo(gdunsafe.TypeFrom(variant.TypeVector2), false) {
			t.Fatal("a dictionary converts to a vector")
		}
		if !gdunsafe.TypeFrom(variant.TypeVector2).HasMember(intern("x")) || gdunsafe.TypeFrom(variant.TypeVector2).HasMember(intern("w")) {
			t.Fatal("HasMember")
		}
		one := gdunsafe.TypeFrom(variant.TypeVector2).Constant(intern("ONE"))
		if got := one.To[Vector2.XY](); got != (Vector2.XY{X: 1, Y: 1}) {
			t.Fatalf("Vector2.ONE = %v", got)
		}
		right, err := gdunsafe.TypeFrom(variant.TypeVector2).Call(intern("from_angle"), gdunsafe.NewVariant(float64(0)))
		if err.Failed() || right.To[Vector2.XY]() != (Vector2.XY{X: 1, Y: 0}) {
			t.Fatalf("Vector2.from_angle(0): %v", err)
		}
		made, err := gdunsafe.TypeFrom(variant.TypeVector2).Construct(gdunsafe.NewVariant(float64(5)), gdunsafe.NewVariant(float64(6)))
		if err.Failed() || made.To[Vector2.XY]() != (Vector2.XY{X: 5, Y: 6}) {
			t.Fatalf("Vector2(5, 6): %v", err)
		}
		if _, err := gdunsafe.TypeFrom(variant.TypeVector2).Construct(gdunsafe.NewVariant(int64(1))); !err.Failed() {
			t.Fatal("Vector2(1) was constructed")
		}
		sum, ok := gdunsafe.Evaluate(variant.OpAdd, gdunsafe.NewVariant(int64(2)), gdunsafe.NewVariant(float64(0.5)))
		if !ok || sum.To[float64]() != 2.5 {
			t.Fatal("2 + 0.5")
		}
		if _, ok := gdunsafe.Evaluate(variant.OpAdd, gdunsafe.NewVariant(int64(2)), made); ok {
			t.Fatal("an integer was added to a vector")
		}
	})

	t.Run("BuiltinFunctions", func(t *testing.T) {
		// Vector2(x: float, y: float) is the fourth of its constructors.
		args := struct{ x, y float64 }{3, 4}
		shape := gdunsafe.ShapeVector2.With(gdunsafe.ShapeFloat).With(gdunsafe.ShapeFloat)
		if got := gdunsafe.ConstructorFor[Vector2.XY](3).CallShaped(shape, unsafe.Pointer(&args)); got != (Vector2.XY{X: 3, Y: 4}) {
			t.Fatalf("Vector2(3, 4) = %v", got)
		}
		var made Vector2.XY
		gdunsafe.TypeFrom(variant.TypeVector2).DynamicConstructor(3).CallShaped(shape, unsafe.Pointer(&args), unsafe.Pointer(&made))
		if made != (Vector2.XY{X: 3, Y: 4}) {
			t.Fatalf("Vector2(3, 4) by its type = %v", made)
		}
		// String.length() takes nothing and returns an integer.
		s := gdunsafe.UTF8.Decode("four")
		var length int64
		gdunsafe.TypeFrom(variant.TypeString).MethodByName(intern("length"), 3173160232).CallShaped(unsafe.Pointer(&s), gdunsafe.ShapeInt.With(gdunsafe.ShapeString), nil, unsafe.Pointer(&length))
		gdunsafe.Free(s)
		if length != 4 {
			t.Fatalf("length of \"four\" = %d", length)
		}
		// rid_allocate_id() takes nothing and returns an integer.
		allocate := gdunsafe.UtilityByName(intern("rid_allocate_id"), 701202648)
		var first, second int64
		allocate.CallShaped(gdunsafe.ShapeInt, nil, unsafe.Pointer(&first))
		allocate.CallShaped(gdunsafe.ShapeInt, nil, unsafe.Pointer(&second))
		if first == 0 || second == first {
			t.Fatalf("ids %d and %d", first, second)
		}
	})

	t.Run("Shapes", func(t *testing.T) {
		if gdunsafe.ShapeFor[int64]() != gdunsafe.ShapeInt || gdunsafe.ShapeFor[Vector2.XY]() != gdunsafe.ShapeVector2 || gdunsafe.ShapeFor[struct{}]() != 0 {
			t.Fatal("ShapeOf")
		}
		if gdunsafe.ShapeInt.Size() != 8 || gdunsafe.ShapeBool.Size() != 1 || gdunsafe.ShapeVector2.Size() != int(unsafe.Sizeof(Vector2.XY{})) {
			t.Fatal("Size")
		}
		type arguments struct {
			flag  bool
			count int64
		}
		shape := gdunsafe.ShapeForArguments[arguments](gdunsafe.ShapeFloat)
		if shape != gdunsafe.ShapeFloat.With(gdunsafe.ShapeBool).With(gdunsafe.ShapeInt) {
			t.Fatalf("shape of the arguments: %x", shape)
		}
		if got := shape.SizeArguments(); got != int(unsafe.Sizeof(arguments{})) {
			t.Fatalf("size of the arguments: %d", got)
		}
	})

	t.Run("ObjectCalls", func(t *testing.T) {
		node := gdunsafe.Class(intern("Node"))
		parent, child := gdunsafe.New(node), gdunsafe.New(node)
		defer parent.Free() // frees its children with it
		count := node.MethodByName(intern("get_child_count"), 894402480)
		addChild := node.MethodByName(intern("add_child"), 3863233950)
		if count == (gdunsafe.Method{}) || addChild == (gdunsafe.Method{}) {
			t.Fatal("methods of Node")
		}
		internal := struct{ internal bool }{}
		countShape := gdunsafe.ShapeInt.With(gdunsafe.ShapeBool)
		if got := parent.CallShaped[int64](count, countShape, unsafe.Pointer(&internal)); got != 0 {
			t.Fatalf("children before: %d", got)
		}
		// A call with no result may be held back: one with a result comes
		// after it all the same.
		add := struct {
			node     gdunsafe.Object
			readable bool
			mode     int64
		}{node: child}
		addShape := gdunsafe.Shape(0).With(gdunsafe.ShapeObject).With(gdunsafe.ShapeBool).With(gdunsafe.ShapeInt)
		parent.CallShaped[struct{}](addChild, addShape, unsafe.Pointer(&add))
		if got := parent.CallShaped[int64](count, countShape, unsafe.Pointer(&internal)); got != 1 {
			t.Fatalf("children after: %d", got)
		}
		if got := parent.CallShapedAnywhere[int64](count, countShape, unsafe.Pointer(&internal)); got != 1 {
			t.Fatalf("children, asked at once: %d", got)
		}
		// A release build of the engine does not check a method's arguments.
		if OS.IsDebugBuild() {
			if _, err := parent.Call(count, gdunsafe.NewVariant(false), gdunsafe.NewVariant(false)); !err.Failed() {
				t.Fatal("a call with too many arguments succeeded")
			}
			if _, err := parent.Call(count, gdunsafe.NewVariant(Vector2.XY{})); !err.Failed() {
				t.Fatal("a call with a vector for a boolean succeeded")
			}
		}
		if parent.HasScriptMethod(intern("anything")) {
			t.Fatal("an object with no script has a script method")
		}

		ov := gdunsafe.NewVariant(parent)
		if ov.ObjectID() != parent.ID() {
			t.Fatal("the ID of an object in a variant")
		}
		if ov.To[gdunsafe.Object]() != parent {
			t.Fatal("an object out of a variant")
		}

		engine := gdunsafe.Singleton(intern("Engine"))
		if engine == (gdunsafe.Object{}) {
			t.Fatal("no Engine singleton")
		}
		if gdunsafe.Class(intern("NoSuchClass")).Tag() != (gdunsafe.ClassTag{}) {
			t.Fatal("found a class that does not exist")
		}
	})

	t.Run("Associations", func(t *testing.T) {
		obj := gdunsafe.New(gdunsafe.Class(intern("Node")))
		if obj.Association(false) != nil {
			t.Fatal("a new object has an association")
		}
		association := &unsafeAssociation{}
		obj.SetAssociation(association)
		if obj.Association(false) != gdunsafe.ObjectAssociation(association) {
			t.Fatal("the association that was made is not the one returned")
		}
		obj.Free()
		if !association.removed {
			t.Fatal("the association was not told that its object is gone")
		}
	})

	t.Run("ClassMembers", func(t *testing.T) {
		// The engine takes a class and its members on one thread (since Godot
		// 4.8, which keeps the thread that a class was registered on), its
		// main thread, which the tests are not on.
		var name gdunsafe.Class
		defer func() { ring.Threads.Run(func() { name.Unregister() }) }()
		ring.Threads.Run(func() {
			name = gdunsafe.RegisterClass("GdunsafeMembersTest", &unsafeClass{name: gdunsafe.Class(intern("GdunsafeMembersTest"))})
			name.RegisterConstant(gdunsafe.StringName{}, intern("ANSWER"), 42, false)
			arguments := gdunsafe.NewPropertyList(1)
			arguments.Push(gdunsafe.Property{Type: variant.TypeInt, Name: intern("amount"), ClassName: intern(""), HintString: gdunsafe.UTF8.Decode("")})
			if info := arguments.Info(); info.Type != variant.TypeInt || info.Name != intern("amount") {
				t.Errorf("the property that was pushed reads back as %v", info)
			}
			name.RegisterSignal(intern("changed_by"), arguments)
			arguments.Free()

		})
		class := &unsafeClass{name: name}
		obj := class.Create(false)
		defer obj.Free()
		ov := gdunsafe.NewVariant(obj)
		if has, err := ov.Call(intern("has_signal"), gdunsafe.NewVariant(intern("changed_by"))); err.Failed() || !has.Bool() {
			t.Fatalf("an instance does not have the signal: %v", err)
		}
		if constant, ok := ov.Field(intern("ANSWER")); !ok || integer(constant) != 42 {
			t.Fatal("an instance does not have the constant")
		}
	})

	t.Run("Callables", func(t *testing.T) {
		impl := &unsafeCallable{}
		callable := gdunsafe.NewCallable(impl, 0)
		cv := gdunsafe.NewVariant(callable)
		gdunsafe.Free(callable)
		if count, err := cv.Call(intern("get_argument_count")); err.Failed() || integer(count) != 2 {
			t.Fatalf("argument count %d: %v", integer(count), err)
		}
		if valid, err := cv.Call(intern("is_valid")); err.Failed() || !valid.Bool() {
			t.Fatalf("is_valid: %v", err)
		}
		if custom, err := cv.Call(intern("is_custom")); err.Failed() || !custom.Bool() {
			t.Fatalf("is_custom: %v", err)
		}
		if hash, err := cv.Call(intern("hash")); err.Failed() || integer(hash) != 1 {
			t.Fatalf("hash %d: %v", integer(hash), err)
		}
		again := cv.To[gdunsafe.Callable]()
		if again.Implementation() != gdunsafe.CallableImplementation(impl) {
			t.Fatal("the callable out of the variant is another")
		}
		gdunsafe.Free(again)
		cv.Free()
		if !impl.freed {
			t.Fatal("callable was not freed")
		}
		if (gdunsafe.Callable{}).Implementation() != nil {
			t.Fatal("a null callable has an implementation")
		}
	})

	t.Run("Log", func(t *testing.T) {
		gd.EngineLog(1, "a warning from TestUnsafeMore (expected)", "", "TestUnsafeMore", "gdunsafe_more_test.go", 1, false)
	})
}
