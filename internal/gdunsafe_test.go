//go:build !generate && cgo && !wasm

package gd_test

import (
	"strings"
	"testing"
	"unsafe"

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/variant"
	"graphics.gd/variant/Vector2"
)

// TestUnsafe exercises the gdunsafe package against the running engine,
// attached alongside the implementation the rest of these tests use.
func TestUnsafe(t *testing.T) {
	intern := func(s string) gdunsafe.StringName { return gdunsafe.UTF8.DecodeName(s) }
	text := func(s gdunsafe.String) string {
		defer gdunsafe.Free(s)
		return gdunsafe.UTF8.EncodeToString(s)
	}

	t.Run("Version", func(t *testing.T) {
		if gd.VersionMajor() != 4 {
			t.Fatalf("major version %d", gd.VersionMajor())
		}
		if v := text(gd.Version()); !strings.Contains(v, "Godot") {
			t.Fatalf("version %q", v)
		}
		if got, want := gdunsafe.OnTheMainThread(), gdunsafe.OnTheMainThread(); got != want {
			t.Fatalf("IsMainThread() = %v, the other implementation says %v", got, want)
		}
	})

	t.Run("Strings", func(t *testing.T) {
		s := gdunsafe.UTF8.Decode("héllo")
		if got := s.Index(1); got != 'é' {
			t.Fatalf("Index(1) = %q", got)
		}
		if got := s.Pointer().AddBytes(4 * 4).Get(); got != 'o' {
			t.Fatalf("Pointer()[4] = %q", got)
		}
		tail := gdunsafe.UTF8.Decode(", world")
		s.Append(tail)
		gdunsafe.Free(tail)
		s.AppendRune('!')
		s.Mutate(0).Set('H')
		if got := text(s); got != "Héllo, world!" {
			t.Fatalf("got %q", got)
		}
		buf := make([]byte, 3)
		wide := gdunsafe.Latin1.Decode("abcdef")
		if n := gdunsafe.Latin1.EncodeToBytes(wide, buf); n != 6 || string(buf) != "abc" {
			t.Fatalf("Encode = %d %q", n, buf)
		}
		gdunsafe.Free(wide)
	})

	t.Run("Variants", func(t *testing.T) {
		v := gdunsafe.NewVariant(int64(42))
		if v.Type() != variant.TypeInt || v.To[int64]() != 42 || !v.Bool() {
			t.Fatal("int round trip")
		}
		if got := text(v.EngineString()); got != "42" {
			t.Fatalf("EngineString: %q", got)
		}
		if got := v.String(); got != "42" {
			t.Fatalf("text %q", got)
		}
		sum, ok := gdunsafe.Evaluate(variant.OpAdd, v, gdunsafe.NewVariant(int64(8)))
		if !ok || sum.To[int64]() != 50 {
			t.Fatal("42 + 8")
		}
		if gdunsafe.Nil().Type() != variant.TypeNil {
			t.Fatal("nil")
		}

		s := gdunsafe.UTF8.Decode("shared")
		sv := gdunsafe.NewVariant(s)
		gdunsafe.Free(s) // the variant has its own reference
		cp := sv.Copy(false)
		sv.Free()
		if got := text(cp.To[gdunsafe.String]()); got != "shared" {
			t.Fatalf("string through a variant: %q", got)
		}
		length, err := cp.Call(intern("length"))
		if err.Failed() || length.To[int64]() != 6 {
			t.Fatalf("length: %v", err)
		}
		if _, err := cp.Call(intern("no_such_method")); !err.Failed() {
			t.Fatal("calling a missing method did not fail")
		}
		if !cp.HasMethod(intern("to_upper")) {
			t.Fatal("HasMethod")
		}
		cp.Free()

		if got := text(gdunsafe.TypeFrom(variant.TypeVector2).Name()); got != "Vector2" {
			t.Fatalf("TypeName %q", got)
		}
		vector2 := gdunsafe.TypeByName("Vector2")
		defer vector2.Free()
		if vector2.Variant() != variant.TypeVector2 {
			t.Fatal("TypeByName")
		}
		one := gdunsafe.TypeFrom(variant.TypeVector2).Constant(intern("ONE"))
		if got := one.To[Vector2.XY](); got != (Vector2.XY{X: 1, Y: 1}) {
			t.Fatalf("Vector2.ONE = %v", got)
		}
	})

	t.Run("Builtins", func(t *testing.T) {
		add := gdunsafe.OperatorFor[int64, int64, int64](variant.OpAdd)
		if got := add.Call(2, 3); got != 5 {
			t.Fatalf("2 + 3 = %d", got)
		}
		negate := gdunsafe.OperatorFor[int64, struct{}, int64](variant.OpNegate)
		if got := negate.Call(7, struct{}{}); got != -7 {
			t.Fatalf("-7 = %d", got)
		}
		v := Vector2.XY{X: 3, Y: 4}
		if got := gdunsafe.GetterFor[Vector2.XY, float64](intern("y")).Call(v); got != 4 {
			t.Fatalf("y = %v", got)
		}
		gdunsafe.SetterFor[Vector2.XY, float64](intern("x")).Call(&v, 9)
		if v.X != 9 {
			t.Fatalf("x = %v", v.X)
		}
		components := gdunsafe.IndexerFor[Vector2.XY, float64]()
		if got := components.Get(v, 1); got != 4 {
			t.Fatalf("v[1] = %v", got)
		}
		components.Set(&v, 0, 7)
		if v.X != 7 {
			t.Fatalf("v[0] = %v", v.X)
		}
		// Vector2.length() takes no arguments and returns a float.
		var length float64
		method := gdunsafe.BuiltinMethodFor[Vector2.XY](intern("length"), 466405837)
		v = Vector2.XY{X: 3, Y: 4}
		method.CallShaped(&v, gdunsafe.ShapeFloat.With(gdunsafe.ShapeVector2), nil, unsafe.Pointer(&length))
		if length != 5 {
			t.Fatalf("length = %v", length)
		}
	})

	t.Run("Collections", func(t *testing.T) {
		av, err := gdunsafe.TypeFrom(variant.TypeArray).Construct()
		if err.Failed() {
			t.Fatal(err)
		}
		if _, err := av.Call(intern("push_back"), gdunsafe.NewVariant(int64(1))); err.Failed() {
			t.Fatal(err)
		}
		array := av.To[gdunsafe.Array]()
		array.SetIndex(0, gdunsafe.NewVariant(int64(7)))
		if got := array.Index(0).To[int64](); got != 7 {
			t.Fatalf("array[0] = %d", got)
		}
		// An array's elements are variants, by the engine's own indexing too.
		element := gdunsafe.IndexerFor[gdunsafe.Array, gdunsafe.Variant]().Get(array, 0)
		if got := element.To[int64](); got != 7 {
			t.Fatalf("Index(array, 0) = %d", got)
		}
		element.Free()
		gdunsafe.Free(array)
		av.Free()

		dv, _ := gdunsafe.TypeFrom(variant.TypeDictionary).Construct()
		dict := dv.To[gdunsafe.Dictionary]()
		key := gdunsafe.NewVariant(int64(1))
		dict.Insert(key, gdunsafe.NewVariant(int64(2)))
		if got, ok := dict.Lookup(key); !ok || got.To[int64]() != 2 {
			t.Fatal("dict[1]")
		}
		if _, ok := dict.Lookup(gdunsafe.NewVariant(int64(9))); ok {
			t.Fatal("dict[9] found")
		}
		gdunsafe.Free(dict)
		dv.Free()

		pv, _ := gdunsafe.TypeFrom(variant.TypePackedInt32Array).Construct()
		pv.Call(intern("push_back"), gdunsafe.NewVariant(int64(5)))
		pv.Call(intern("push_back"), gdunsafe.NewVariant(int64(6)))
		packed := pv.To[gdunsafe.PackedArray[int32]]()
		if packed.Index(1) != 6 {
			t.Fatalf("packed[1] = %d", packed.Index(1))
		}
		packed.Mutate(0).Set(50)
		if packed.Index(0) != 50 {
			t.Fatalf("packed[0] = %d", packed.Index(0))
		}
		// The engine indexes a packed array of int32 with int64s.
		ints := gdunsafe.IndexerFor[gdunsafe.PackedArray[int32], int64]()
		ints.Set(&packed, 1, 60)
		if got := ints.Get(packed, 1); got != 60 || packed.Index(1) != 60 {
			t.Fatalf("packed[1] = %d", got)
		}
		gdunsafe.Free(packed)
		pv.Free()
	})

	t.Run("Indexers", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("an indexer of Vector2.XY for String was made")
			}
		}()
		gdunsafe.IndexerFor[Vector2.XY, gdunsafe.String]()
	})

	t.Run("Objects", func(t *testing.T) {
		node := gdunsafe.Class(intern("Node"))
		obj := gdunsafe.New(node)
		if obj == (gdunsafe.Object{}) {
			t.Fatal("New(Node) is null")
		}
		class := obj.Class()
		if got := gdunsafe.UTF8.EncodeToString(text0(gdunsafe.StringName(class))); got != "Node" {
			t.Fatalf("class %q", got)
		}
		gdunsafe.Free(gdunsafe.StringName(class))
		if obj.Cast(node.Tag()) != obj {
			t.Fatal("Node is not a Node")
		}
		if obj.Cast(gdunsafe.Class(intern("Node2D")).Tag()) != (gdunsafe.Object{}) {
			t.Fatal("Node is a Node2D")
		}
		if obj.ID().Object() != obj {
			t.Fatal("lookup by ID")
		}
		// Node.get_child_count(include_internal bool) int
		count := node.MethodByName(intern("get_child_count"), 894402480)
		if count == (gdunsafe.Method{}) {
			t.Fatal("no Node.get_child_count")
		}
		var args struct{ internal bool }
		children := obj.CallShaped[int64](count, gdunsafe.ShapeInt.With(gdunsafe.ShapeBool), unsafe.Pointer(&args))
		if children != 0 {
			t.Fatalf("children = %d", children)
		}
		result, err := obj.Call(count, gdunsafe.NewVariant(false))
		if err.Failed() || result.To[int64]() != 0 {
			t.Fatalf("variant call: %v", err)
		}
		if node.MethodByName(intern("no_such_method"), 1) != (gdunsafe.Method{}) {
			t.Fatal("found a method that does not exist")
		}
		id := obj.ID()
		obj.Free()
		if id.Object() != (gdunsafe.Object{}) {
			t.Fatal("object still exists after Free")
		}
	})

	t.Run("Callables", func(t *testing.T) {
		impl := &unsafeCallable{}
		callable := gdunsafe.NewCallable(impl, 0)
		if callable.Implementation() != gdunsafe.CallableImplementation(impl) {
			t.Fatal("Extension")
		}
		cv := gdunsafe.NewVariant(callable)
		gdunsafe.Free(callable)
		result, err := cv.Call(intern("call"), gdunsafe.NewVariant(int64(20)), gdunsafe.NewVariant(int64(22)))
		if err.Failed() || result.To[int64]() != 42 {
			t.Fatalf("callable result: %v", err)
		}
		cv.Free()
		if !impl.freed {
			t.Fatal("callable was not freed")
		}

		// A callable called directly, whose Go code moves the stack of the
		// goroutine that called it before it answers.
		growing := &unsafeCallable{grow: true}
		direct := gdunsafe.NewCallable(growing, 0)
		for range 3 {
			result, err := direct.Call(gdunsafe.NewVariant(int64(40)), gdunsafe.NewVariant(int64(2)))
			if err.Failed() || result.To[int64]() != 42 {
				t.Fatalf("Callable.Call: %v, %d", err, result.To[int64]())
			}
		}
		if _, err := direct.Call(gdunsafe.NewVariant(int64(1))); !err.Failed() {
			t.Fatal("Callable.Call with too few arguments did not fail")
		}
		gdunsafe.Free(direct)
	})

	t.Run("Classes", func(t *testing.T) {
		name := gdunsafe.RegisterClass("GdunsafeTestNode", &unsafeClass{name: gdunsafe.Class(intern("GdunsafeTestNode"))})
		defer name.Unregister()
		methods := gdunsafe.NewMethodList(1)
		result := gdunsafe.NewPropertyList(1)
		result.Push(gdunsafe.Property{Type: variant.TypeInt, Name: intern(""), ClassName: intern(""), HintString: gdunsafe.UTF8.Decode("")})
		methods.Push(intern("answer"), unsafeAnswer{}, 1, result, gdunsafe.PropertyList{})
		name.RegisterMethods(methods)
		methods.Free()
		result.Free()

		// The engine will not instantiate by name a class registered once it
		// has reached the editor level (the tests run in an editor build), so
		// the instance is made the way the class itself makes one.
		class := &unsafeClass{name: name}
		obj := class.Create(false)
		if obj == (gdunsafe.Object{}) {
			t.Fatal("GdunsafeTestNode instance is null")
		}
		if obj.Cast(gdunsafe.Class(intern("Node")).Tag()) != obj {
			t.Fatal("GdunsafeTestNode is not a Node")
		}
		ov := gdunsafe.NewVariant(obj)
		answer, err := ov.Call(intern("answer"))
		if err.Failed() || answer.To[int64]() != 42 {
			t.Fatalf("answer: %v", err)
		}
		instance := lastUnsafeInstance
		obj.Free()
		if instance == nil || !instance.freed {
			t.Fatal("instance was not freed")
		}
	})
}

// text0 returns the text of a string name, as a String the caller owns.
func text0(name gdunsafe.StringName) gdunsafe.String {
	return gdunsafe.NewVariant(name).To[gdunsafe.String]()
}

type unsafeCallable struct {
	freed bool
	grow  bool // grow the goroutine's stack (which moves it) before answering
}

// deep recurses through n frames of about a kilobyte each.
//
//go:noinline
func deep(n int) int {
	var frame [1024]byte
	frame[n%len(frame)] = byte(n)
	if n == 0 {
		return int(frame[0])
	}
	return deep(n-1) + int(frame[n%len(frame)]) - int(byte(n))
}

func (c *unsafeCallable) Call(args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	if c.grow {
		deep(4096)
	}
	if err := args.ExpectedLen(2); err.Failed() {
		return gdunsafe.Nil(), err
	}
	a, err := args.ExpectedArg(0, variant.TypeInt)
	if err.Failed() {
		return gdunsafe.Nil(), err
	}
	b := args.Index(1)
	return gdunsafe.NewVariant(a.To[int64]() + b.To[int64]()), gdunsafe.Error{}
}
func (c *unsafeCallable) IsValid() bool                               { return true }
func (c *unsafeCallable) Hash() uint32                                { return 1 }
func (c *unsafeCallable) Compare(gdunsafe.CallableImplementation) int { return 0 }
func (c *unsafeCallable) EngineString() gdunsafe.String {
	return gdunsafe.UTF8.Decode(c.String())
}
func (c *unsafeCallable) String() string     { return "unsafeCallable" }
func (c *unsafeCallable) ArgumentCount() int { return 2 }
func (c *unsafeCallable) Free()              { c.freed = true }

var lastUnsafeInstance *unsafeInstance

type unsafeClass struct{ name gdunsafe.Class }

func (c *unsafeClass) Parent() gdunsafe.Class {
	return gdunsafe.Class(gdunsafe.UTF8.DecodeName("Node"))
}
func (c *unsafeClass) Create(bool) gdunsafe.Object {
	obj := gdunsafe.New(c.Parent())
	lastUnsafeInstance = &unsafeInstance{}
	obj.SetInstance(c.name, lastUnsafeInstance)
	return obj
}
func (c *unsafeClass) Recreate(gdunsafe.Object) gdunsafe.InstanceImplementation { return nil }
func (c *unsafeClass) Virtual(gdunsafe.StringName, uint32) gdunsafe.MethodImplementation {
	return nil
}
func (c *unsafeClass) IsVirtual() bool       { return false }
func (c *unsafeClass) IsAbstract() bool      { return false }
func (c *unsafeClass) IsExposed() bool       { return true }
func (c *unsafeClass) IsRuntime() bool       { return false }
func (c *unsafeClass) Icon() gdunsafe.String { return gdunsafe.UTF8.Decode("") }

type unsafeInstance struct{ freed bool }

func (i *unsafeInstance) Set(gdunsafe.StringName, gdunsafe.Variant) bool { return false }
func (i *unsafeInstance) Get(gdunsafe.StringName) (gdunsafe.Variant, bool) {
	return gdunsafe.Variant{}, false
}
func (i *unsafeInstance) PropertyList() gdunsafe.PropertyList { return gdunsafe.PropertyList{} }
func (i *unsafeInstance) HasDefault(gdunsafe.StringName) bool { return false }
func (i *unsafeInstance) GetDefault(gdunsafe.StringName) (gdunsafe.Variant, bool) {
	return gdunsafe.Variant{}, false
}
func (i *unsafeInstance) ValidateProperty(*gdunsafe.Property) bool { return false }
func (i *unsafeInstance) Notification(int32, bool)                 {}
func (i *unsafeInstance) EngineString() gdunsafe.String            { return gdunsafe.String{} }
func (i *unsafeInstance) String() string                           { return "" }
func (i *unsafeInstance) Reference(bool) bool                      { return true }
func (i *unsafeInstance) Free()                                    { i.freed = true }

type unsafeAnswer struct{}

func (unsafeAnswer) PointerCall(_ gdunsafe.InstanceImplementation, _ gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	gdunsafe.MutablePointerTo[int64](result).Set(42)
}
func (unsafeAnswer) DynamicCall(gdunsafe.InstanceImplementation, gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	return gdunsafe.NewVariant(int64(42)), gdunsafe.Error{}
}
