// Package gdunsafe is the engine's C interface (gd.h) in Go, with nothing
// added to make it safe: values are freed by hand, a value used after it is
// freed is used after it is freed, and nothing checks which thread it is on.
//
// The package draws one line. Whatever the engine itself keeps consistent is
// reached through ordinary types: a [String] is a string and cannot be passed
// where an [Object] is wanted. Whatever depends on the layout of memory that
// only the caller knows (a block of packed arguments, a place for a result, a
// copy between Go memory and the engine's) takes an [unsafe.Pointer], so that
// a program has to import unsafe to do it.
//
// Ownership follows gd.h: arguments are borrowed, results are owned by the
// caller and are released with [Free] or [Variant.Free].
package gdunsafe

import (
	"reflect"
	"structs"
	"unsafe"

	"graphics.gd/internal/threadsafe"
	"graphics.gd/variant"
	"graphics.gd/variant/AABB"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Quaternion"
	"graphics.gd/variant/RID"
	"graphics.gd/variant/Rect2"
	"graphics.gd/variant/Rect2i"
	"graphics.gd/variant/Transform2D"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector3i"
	"graphics.gd/variant/Vector4"
	"graphics.gd/variant/Vector4i"
)

type (
	// String is a reference to a copy-on-write UTF-32 string.
	String struct {
		_   [0]*String
		raw word
	}
	// StringName is a reference to an interned string.
	StringName struct {
		_   [0]*StringName
		raw word
	}
	// NodePath is a reference to a parsed path to a node.
	NodePath struct {
		_   [0]*NodePath
		raw word
	}
	// Array is a reference to a shared array of variants.
	Array struct {
		_   [0]*Array
		raw word
	}
	// Dictionary is a reference to a shared map of variants to variants.
	Dictionary struct {
		_   [0]*Dictionary
		raw word
	}
	// Callable is a reference to something that can be called.
	Callable struct {
		_   [0]*Callable
		raw [2]uint64
	}
	// Signal identifies a signal of an object.
	Signal struct {
		_   [0]*Signal
		raw [2]uint64
	}
	// Object points to an instance of an engine class. The zero Object is
	// null. Nothing here counts references to it.
	Object struct {
		_   [0]*Object
		raw word
	}
	// PackedArray is a reference to a copy-on-write array of T.
	PackedArray[T Packable] struct {
		_   [0]*T
		raw packed
	}

	// Class is the name of an engine class.
	Class StringName
	// ClassTag identifies an engine class, for [Object.Cast].
	ClassTag struct {
		_   [0]*ClassTag
		raw word
	}
	// Method is a method of an engine class, found with [Class.Method].
	Method struct {
		_   [0]*Method
		raw word
	}
	// ScriptInstance is the engine's handle on a script instance.
	ScriptInstance struct {
		_   [0]*ScriptInstance
		raw word
	}
	// PropertyList is a list of property descriptions under construction.
	PropertyList struct {
		_   [0]*PropertyList
		raw word
	}
	// MethodList is a list of method descriptions under construction.
	MethodList struct {
		_   [0]*MethodList
		raw word
	}

	// ObjectID is the instance ID of an object, which stays unique after
	// the object is gone.
	ObjectID uint64
)

// Pointer is an address in the engine's memory, for reading. It is not a Go
// pointer: where the engine has its own address space, Go cannot follow it.
type Pointer word

// MutablePointer is an address in the engine's memory, for writing.
type MutablePointer word

// PointerTo is a [Pointer] to a T in the engine's memory.
type PointerTo[T Addressable] Pointer

// MutablePointerTo is a [MutablePointer] to a T in the engine's memory.
type MutablePointerTo[T Addressable] MutablePointer

// Any is any type a [Variant] can hold.
type Any interface {
	bool | int64 | float64 |
		String | StringName | NodePath |
		Vector2.XY | Vector2i.XY | Rect2.PositionSize | Rect2i.PositionSize |
		Vector3.XYZ | Vector3i.XYZ | Transform2D.OriginXY |
		Vector4.XYZW | Vector4i.XYZW | Plane.NormalD | Quaternion.IJKX |
		AABB.PositionSize | Basis.XYZ | Transform3D.BasisOrigin | Projection.XYZW |
		Color.RGBA | RID.Any | Object | Callable | Signal | Dictionary | Array |
		PackedArray[byte] | PackedArray[int32] | PackedArray[int64] |
		PackedArray[float32] | PackedArray[float64] | PackedArray[String] |
		PackedArray[Vector2.XY] | PackedArray[Vector3.XYZ] |
		PackedArray[Color.RGBA] | PackedArray[Vector4.XYZW]
}

// Packable is any type a [PackedArray] can hold.
type Packable interface {
	byte | int32 | int64 | float32 | float64 | Color.RGBA | Vector2.XY | Vector3.XYZ | Vector4.XYZW | String
}

// Addressable is any type a [PointerTo] can point to.
type Addressable interface {
	Any | Variant | Pointer | PointerTo[Variant] | byte | uint16 | uint32 | uint64 | int32 | float32 | Error | struct{}
}

// Returnable is any type an engine function can return: an [Any], a
// [Variant], or struct{} for nothing.
type Returnable interface {
	Any | Variant | struct{}
}

// Shape describes the layout of a result and of up to 15 packed arguments,
// four bits each: see gd_shape in gd.h. The lowest four bits are the result.
// If the function takes a self pointer the next four describe what it
// points to. The arguments follow.
type Shape uint64

const (
	empty    Shape = iota // nothing
	bytes1                // 1 byte
	bytes2                // 2 bytes
	bytes4                // 4 bytes
	bytes8                // 8 bytes
	bytes4x2              // two 4-byte values
	bytes4x3              // three 4-byte values
	bytes8x2              // two 8-byte values
	bytes4x4              // four 4-byte values
	bytes8x3              // three 8-byte values
)

// wide is 1 where a pointer is 8 bytes, 0 where it is 4.
const wide = Shape(unsafe.Sizeof(word(0)) / 8)

const (
	ShapeEmpty    Shape = empty    // shape of nothing
	ShapeBool     Shape = bytes1   // shape of a bool
	ShapeInt      Shape = bytes8   // shape of an int64
	ShapeFloat    Shape = bytes8   // shape of a float64
	ShapeVector2i Shape = bytes4x2 // shape of a [Vector2i.XY]
	ShapeVector3i Shape = bytes4x3 // shape of a [Vector3i.XYZ]
	ShapeVector4i Shape = bytes4x4 // shape of a [Vector4i.XYZW]
	ShapeRect2i   Shape = bytes4x4 // shape of a [Rect2i.PositionSize]
	ShapeColor    Shape = bytes4x4 // shape of a [Color.RGBA]
	ShapeRID      Shape = bytes8   // shape of an [RID.Any]
	ShapeCallable Shape = bytes8x2 // shape of a [Callable]
	ShapeSignal   Shape = bytes8x2 // shape of a [Signal]

	ShapePointer     Shape = bytes4 + wide     // shape of a pointer
	ShapePackedArray Shape = bytes4x2 + 2*wide // shape of a [PackedArray]
	ShapeString      Shape = ShapePointer      // shape of a [String]
	ShapeStringName  Shape = ShapePointer      // shape of a [StringName]
	ShapeNodePath    Shape = ShapePointer      // shape of a [NodePath]
	ShapeObject      Shape = ShapePointer      // shape of an [Object]
	ShapeArray       Shape = ShapePointer      // shape of an [Array]
	ShapeDictionary  Shape = ShapePointer      // shape of a [Dictionary]
)

// Size returns the size in bytes of the result a shape describes.
func (shape Shape) Size() int { return int(shapeSizes[shape&0xF]) }

// SizeArguments returns the size in bytes of the packed arguments a shape
// describes: everything after the result, each at its alignment.
func (shape Shape) SizeArguments() (size int) {
	for s := shape >> 4; s != 0; s >>= 4 {
		align := int(shapeAligns[s&0xF])
		size = (size + align - 1) &^ (align - 1)
		size += int(shapeSizes[s&0xF])
	}
	return size
}

// With returns the shape with one more argument (or, first, the self) of
// the given shape after those it has.
func (shape Shape) With(arg Shape) Shape {
	shift := 4
	for s := shape >> 4; s != 0; s >>= 4 {
		shift += 4
	}
	return shape | arg&0xF<<shift
}

// ShapeOf returns the shape of T as a result.
func ShapeOf[T Returnable]() Shape { return shapeOf(reflect.TypeFor[T]()) }

// ShapeOfArguments returns result with one argument for each field of the
// struct Args, which is how arguments are packed.
func ShapeOfArguments[Args any](result Shape) Shape {
	shape, shift := result&0xF, 4
	rtype := reflect.TypeFor[Args]()
	for i := range rtype.NumField() {
		shape |= shapeOf(rtype.Field(i).Type) << shift
		shift += 4
	}
	return shape
}

// Error reports why a call that takes variants could not be made. The zero
// Error is no error.
type Error struct {
	_ structs.HostLayout

	code     errorCode
	argument int32
	expected int32
}

type errorCode uint32

const (
	errorNone errorCode = iota
	errorInvalidMethod
	errorInvalidArgument
	errorTooManyArguments
	errorTooFewArguments
	errorInstanceIsNull
	errorMethodNotConst
)

// Error implements the error interface.
func (err Error) Error() string {
	switch err.code {
	case errorNone:
		return "no error"
	case errorInvalidMethod:
		return "invalid method"
	case errorInvalidArgument:
		return "invalid argument"
	case errorTooManyArguments:
		return "too many arguments"
	case errorTooFewArguments:
		return "too few arguments"
	case errorInstanceIsNull:
		return "instance is null"
	case errorMethodNotConst:
		return "method is not const"
	default:
		return "unknown call error"
	}
}

// Failed reports whether the error is one.
func (err Error) Failed() bool { return err.code != errorNone }

// Argument returns the index of the argument an invalid-argument error is
// about, and the type that was expected there.
func (err Error) Argument() (index int, expected variant.Type) {
	return int(err.argument), variant.Type(err.expected)
}

// InvalidMethod is the [Error] for a method that does not exist.
func InvalidMethod() Error { return Error{code: errorInvalidMethod} }

// InstanceIsNull is the [Error] for a call on a null instance.
func InstanceIsNull() Error { return Error{code: errorInstanceIsNull} }

// Variants are the arguments of a call that takes variants, as the engine
// passes them: they are only valid during the call they arrive in.
type Variants struct {
	first PointerTo[PointerTo[Variant]]
	count int
}

// Len returns the number of arguments.
func (args Variants) Len() int { return args.count }

// Index returns the i-th argument, which still belongs to the engine.
func (args Variants) Index(i int) Variant {
	if i < 0 || i >= args.count {
		panic("gdunsafe: argument index out of range")
	}
	return args.first.Add(uintptr(i) * unsafe.Sizeof(Pointer(0))).Get().Get()
}

// ExpectedLen returns an error unless there are exactly n arguments.
func (args Variants) ExpectedLen(n int) Error {
	switch {
	case args.count > n:
		return Error{code: errorTooManyArguments, expected: int32(n)}
	case args.count < n:
		return Error{code: errorTooFewArguments, expected: int32(n)}
	}
	return Error{}
}

// ExpectedArg returns the i-th argument, and an error unless it is of the
// given type.
func (args Variants) ExpectedArg(i int, vtype variant.Type) (Variant, Error) {
	arg := args.Index(i)
	if arg.Type() != vtype {
		return arg, Error{code: errorInvalidArgument, argument: int32(i), expected: int32(vtype)}
	}
	return arg, Error{}
}

// Property describes a property, an argument or a result.
type Property struct {
	Type       variant.Type // type of the value
	Name       StringName   // name
	ClassName  StringName   // class, for an object
	Hint       uint32       // PropertyHint
	HintString String       // what the hint needs to know
	Usage      uint32       // PropertyUsageFlags
	Meta       uint32       // GDExtensionClassMethodArgumentMetadata, for an argument or result
}

// ExtensionClass is implemented to add a class to the engine: see
// [RegisterClass].
type ExtensionClass interface {
	// Parent returns the engine class (or extension class) this one inherits.
	Parent() Class
	// Create returns a new instance: an object of the parent class made
	// with [New], on which [Object.SetInstance] has been called. With
	// notifyPostInitialize the object is sent NOTIFICATION_POSTINITIALIZE
	// before it is returned.
	Create(notifyPostInitialize bool) Object
	// Recreate returns a new instance for an object that already exists,
	// nil if that is not supported. The engine asks when it reloads the
	// extension while objects of the class are alive.
	Recreate(Object) ExtensionInstance
	// Virtual returns the function that overrides the named virtual method
	// of a parent class, nil if the class does not override it.
	Virtual(name StringName, hash uint32) ExtensionFunction

	IsVirtual() bool  // has methods for scripts to override
	IsAbstract() bool // cannot be instantiated
	IsExposed() bool  // visible to scripts and the editor
	IsRuntime() bool  // does not run in the editor

	// Icon returns the path of the class's editor icon, or an empty string.
	Icon() String
}

// ExtensionInstance is implemented by the instances of an [ExtensionClass]
// and by script instances. If it has a Free() method, that is called when
// the engine is done with the instance.
type ExtensionInstance interface {
	// Set sets a property that has no registered setter. It reports whether
	// the instance has that property.
	Set(property StringName, value Variant) bool
	// Get gets a property that has no registered getter.
	Get(property StringName) (Variant, bool)
	// PropertyList returns the instance's own properties, on top of those
	// registered for its class. The engine frees the list.
	PropertyList() PropertyList
	// HasDefault reports whether a property can be reverted to a default.
	HasDefault(property StringName) bool
	// GetDefault returns the default a property reverts to.
	GetDefault(property StringName) (Variant, bool)
	// ValidateProperty may change how a property is presented. It reports
	// whether it changed anything.
	ValidateProperty(*Property) bool
	// Notification delivers a notification, in reverse order if reversed.
	Notification(what int32, reversed bool)
	// UnsafeString returns the instance as text, which the engine frees.
	// The zero String leaves it to the engine.
	UnsafeString() String
	// Reference is called when the reference count of a RefCounted instance
	// goes up (increment) or down.
	Reference(increment bool)
}

// ExtensionFunction is implemented by the methods of an extension class.
type ExtensionFunction interface {
	// PointerCall is called with one pointer per argument, each to a value
	// of the argument's own type, and a place for the result.
	PointerCall(instance ExtensionInstance, args PointerTo[Pointer], result MutablePointer)
	// DynamicCall is called with variants that have not been checked. The
	// result is handed to the engine.
	DynamicCall(instance ExtensionInstance, args Variants) (Variant, Error)
}

// ExtensionCallable is implemented to make a [Callable]: see [NewCallable].
// If it has a Free() method, that is called when the engine has dropped its
// last reference to the callable.
type ExtensionCallable interface {
	// Call calls the callable. The result is handed to the engine.
	Call(Variants) (Variant, Error)
	// IsValid reports whether the callable can still be called.
	IsValid() bool
	// Hash returns a hash that is equal for equal callables.
	Hash() uint32
	// Compare orders two callables: negative, zero or positive.
	Compare(ExtensionCallable) int
	// UnsafeString returns the callable as text, which the engine frees.
	UnsafeString() String
	// ArgumentCount returns how many arguments the callable takes, -1 if
	// that is not known.
	ArgumentCount() int
}

// ExtensionScript is implemented by script instances: see
// [NewScriptInstance].
type ExtensionScript interface {
	ExtensionInstance

	// Owner returns the object the instance is attached to.
	Owner() Object
	// Script returns the Script object the instance is an instance of.
	Script() Object
	// Language returns the script's ScriptLanguage object.
	Language() Object
	// IsPlaceholder reports whether the instance only stores property
	// values and runs no code.
	IsPlaceholder() bool
	// IsCategory reports whether a property is the category heading for
	// the script's own properties, which it may fill in.
	IsCategory(*Property) bool
	// PropertyType returns the type of one of the script's properties.
	PropertyType(property StringName) (variant.Type, bool)
	// PropertyState calls yield for each property and its value.
	PropertyState(yield func(property StringName, value Variant) bool)
	// SetFallback keeps a property the script does not declare.
	SetFallback(property StringName, value Variant) bool
	// GetFallback returns a property kept by SetFallback.
	GetFallback(property StringName) (Variant, bool)
	// MethodList returns the script's methods. The engine frees the list.
	MethodList() MethodList
	// HasMethod reports whether the script defines a method.
	HasMethod(method StringName) bool
	// MethodArgumentCount returns how many arguments a method takes.
	MethodArgumentCount(method StringName) int
	// Call calls one of the script's methods.
	Call(method StringName, args Variants) (Variant, Error)
	// ReferenceCount is called when the reference count of the owner goes
	// up (increment) or down. Going down, it reports whether the owner may
	// be destroyed at zero.
	ReferenceCount(increment bool) bool
}

// ExtensionBinding is what the extension keeps alongside an engine object
// it holds on to: see [Object.SetBinding].
type ExtensionBinding interface {
	// Removed is called as the object is destroyed, or the binding freed.
	Removed()
	// ReferenceCount is called when the reference count of a RefCounted
	// object goes up (increment) or down. It reports whether the object
	// may be destroyed when the count reaches zero.
	ReferenceCount(increment bool) bool
}

var (
	classes   threadsafe.Handles[ExtensionClass, word]
	instances threadsafe.Handles[ExtensionInstance, word]
	functions threadsafe.Handles[ExtensionFunction, word]
	callables threadsafe.Handles[ExtensionCallable, word]
	bindings  threadsafe.Handles[ExtensionBinding, word]
	tasks     threadsafe.Handles[*task, word]

	// virtuals remembers the function handed out for each virtual method of
	// each class: the engine asks again for every object.
	virtuals threadsafe.Map[virtualKey, word]
)

type virtualKey struct {
	class word
	name  word
	hash  uint32
}

// ExtensionInstances is an iterator over every live [ExtensionInstance].
func ExtensionInstances(yield func(ExtensionInstance) bool) {
	instances.All(func(instance ExtensionInstance) bool {
		return instance == nil || yield(instance)
	})
}

// InitializationLevel is a stage of the engine's start-up.
type InitializationLevel uint32

const (
	InitializationLevelCore    InitializationLevel = 0
	InitializationLevelServers InitializationLevel = 1
	InitializationLevelScene   InitializationLevel = 2
	InitializationLevelEditor  InitializationLevel = 3
)

var (
	onEngineInit []func(InitializationLevel)
	onEngineExit []func(InitializationLevel)
	onFirstFrame []func()
	onEveryFrame []func()
	onFinalFrame []func()

	onBindingCreated    func(Object) ExtensionBinding
	onEditorClassesUsed []func(classes *PackedArray[String])
)

// OnEngineInit adds a function to call as the engine reaches each level of
// its start-up. Call it from an init function.
func OnEngineInit(fn func(InitializationLevel)) { onEngineInit = append(onEngineInit, fn) }

// OnEngineExit adds a function to call as the engine leaves each level.
// Call it from an init function.
func OnEngineExit(fn func(InitializationLevel)) { onEngineExit = append(onEngineExit, fn) }

// OnFirstFrame adds a function to call once, before the first frame.
func OnFirstFrame(fn func()) { onFirstFrame = append(onFirstFrame, fn) }

// OnEveryFrame adds a function to call once a frame, after the scene has
// processed. It cannot be removed.
func OnEveryFrame(fn func()) { onEveryFrame = append(onEveryFrame, fn) }

// OnFinalFrame adds a function to call once, after the last frame.
func OnFinalFrame(fn func()) { onFinalFrame = append(onFinalFrame, fn) }

// OnBindingCreated sets the function that supplies a binding for an object
// that has none, when [Object.Binding] is asked to create one.
func OnBindingCreated(fn func(Object) ExtensionBinding) { onBindingCreated = fn }

// OnEditorClassesUsed adds a function that appends the names of the engine
// classes the program uses to a packed array of strings, which the editor
// asks for when it works out what an export can leave out.
func OnEditorClassesUsed(fn func(classes *PackedArray[String])) {
	onEditorClassesUsed = append(onEditorClassesUsed, fn)
}

// TypeOf returns the [variant.Type] of T.
func TypeOf[T Any]() variant.Type { return typeOf(reflect.TypeFor[T]()) }

type typeInfo struct {
	vtype variant.Type
	shape Shape
}

var typeInfos = map[reflect.Type]typeInfo{
	reflect.TypeFor[struct{}]():                  {variant.TypeNil, empty},
	reflect.TypeFor[bool]():                      {variant.TypeBool, ShapeBool},
	reflect.TypeFor[int64]():                     {variant.TypeInt, ShapeInt},
	reflect.TypeFor[float64]():                   {variant.TypeFloat, ShapeFloat},
	reflect.TypeFor[String]():                    {variant.TypeString, ShapeString},
	reflect.TypeFor[Vector2.XY]():                {variant.TypeVector2, ShapeVector2},
	reflect.TypeFor[Vector2i.XY]():               {variant.TypeVector2i, ShapeVector2i},
	reflect.TypeFor[Rect2.PositionSize]():        {variant.TypeRect2, ShapeRect2},
	reflect.TypeFor[Rect2i.PositionSize]():       {variant.TypeRect2i, ShapeRect2i},
	reflect.TypeFor[Vector3.XYZ]():               {variant.TypeVector3, ShapeVector3},
	reflect.TypeFor[Vector3i.XYZ]():              {variant.TypeVector3i, ShapeVector3i},
	reflect.TypeFor[Transform2D.OriginXY]():      {variant.TypeTransform2D, ShapeTransform2D},
	reflect.TypeFor[Vector4.XYZW]():              {variant.TypeVector4, ShapeVector4},
	reflect.TypeFor[Vector4i.XYZW]():             {variant.TypeVector4i, ShapeVector4i},
	reflect.TypeFor[Plane.NormalD]():             {variant.TypePlane, ShapePlane},
	reflect.TypeFor[Quaternion.IJKX]():           {variant.TypeQuaternion, ShapeQuaternion},
	reflect.TypeFor[AABB.PositionSize]():         {variant.TypeAABB, ShapeAABB},
	reflect.TypeFor[Basis.XYZ]():                 {variant.TypeBasis, ShapeBasis},
	reflect.TypeFor[Transform3D.BasisOrigin]():   {variant.TypeTransform3D, ShapeTransform3D},
	reflect.TypeFor[Projection.XYZW]():           {variant.TypeProjection, ShapeProjection},
	reflect.TypeFor[Color.RGBA]():                {variant.TypeColor, ShapeColor},
	reflect.TypeFor[StringName]():                {variant.TypeStringName, ShapeStringName},
	reflect.TypeFor[NodePath]():                  {variant.TypeNodePath, ShapeNodePath},
	reflect.TypeFor[RID.Any]():                   {variant.TypeRID, ShapeRID},
	reflect.TypeFor[Object]():                    {variant.TypeObject, ShapeObject},
	reflect.TypeFor[Callable]():                  {variant.TypeCallable, ShapeCallable},
	reflect.TypeFor[Signal]():                    {variant.TypeSignal, ShapeSignal},
	reflect.TypeFor[Dictionary]():                {variant.TypeDictionary, ShapeDictionary},
	reflect.TypeFor[Array]():                     {variant.TypeArray, ShapeArray},
	reflect.TypeFor[PackedArray[byte]]():         {variant.TypePackedByteArray, ShapePackedArray},
	reflect.TypeFor[PackedArray[int32]]():        {variant.TypePackedInt32Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[int64]]():        {variant.TypePackedInt64Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[float32]]():      {variant.TypePackedFloat32Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[float64]]():      {variant.TypePackedFloat64Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[String]]():       {variant.TypePackedStringArray, ShapePackedArray},
	reflect.TypeFor[PackedArray[Vector2.XY]]():   {variant.TypePackedVector2Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[Vector3.XYZ]]():  {variant.TypePackedVector3Array, ShapePackedArray},
	reflect.TypeFor[PackedArray[Color.RGBA]]():   {variant.TypePackedColorArray, ShapePackedArray},
	reflect.TypeFor[PackedArray[Vector4.XYZW]](): {variant.TypePackedVector4Array, ShapePackedArray},
}

func typeOf(rtype reflect.Type) variant.Type {
	info, ok := typeInfos[rtype]
	if !ok {
		panic("gdunsafe: " + rtype.String() + " is not a variant type")
	}
	return info.vtype
}

func shapeOf(rtype reflect.Type) Shape {
	if rtype == reflect.TypeFor[Variant]() {
		return ShapeVariant
	}
	info, ok := typeInfos[rtype]
	if !ok {
		panic("gdunsafe: " + rtype.String() + " has no shape")
	}
	return info.shape
}

// packedType returns the variant type of a packed array of T.
func packedType[T Packable]() variant.Type {
	return typeOf(reflect.TypeFor[PackedArray[T]]())
}
