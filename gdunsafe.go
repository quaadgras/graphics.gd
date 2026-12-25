// Package gdunsafe provides direct access to the engine's gd extension API.
//
// Arguments are borrowed, results are owned by the caller and are released
// with [Free] or [Variant.Free].
package gdunsafe

import (
	"iter"
	"reflect"
	"structs"
	"sync"
	"sync/atomic"
	"unsafe"

	_ "graphics.gd/internal/bakedenv" // variables gd run baked in on-device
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

// distinct keeps each handle a type of its own, so that none converts to
// another, without changing its layout from that of the word it holds,
// which is the engine's (a pointer here would align a handle to eight bytes
// on the web, where the engine's are four).
type distinct[T any] struct{}

type (
	// String is a reference to a copy-on-write UTF-32 string.
	String struct {
		_   [0]distinct[String]
		raw word
	}
	// StringName is a reference to an interned string.
	StringName struct {
		_   [0]distinct[StringName]
		raw word
	}
	// NodePath is a reference to a parsed path to a node.
	NodePath struct {
		_   [0]distinct[NodePath]
		raw word
	}
	// Array is a reference to a shared array of variants.
	Array struct {
		_   [0]distinct[Array]
		raw word
	}
	// Dictionary is a reference to a shared map of variants to variants.
	Dictionary struct {
		_   [0]distinct[Dictionary]
		raw word
	}
	// Callable is a reference to something that can be called.
	Callable struct {
		_   [0]distinct[Callable]
		raw callableWords
	}
	// Signal identifies a signal of an object.
	Signal struct {
		_   [0]distinct[Signal]
		raw signalWords
	}
	// Object points to an instance of an engine class. The zero Object is
	// null. Nothing here counts references to it.
	Object struct {
		_   [0]distinct[Object]
		raw word
	}
	// PackedArray is a reference to a copy-on-write array of T.
	PackedArray[T Packable] struct {
		_   [0]distinct[T]
		raw packed
	}

	// Class is the name of an engine class.
	Class StringName
	// ClassTag identifies an engine class, for [Object.Cast].
	ClassTag struct {
		_   [0]distinct[ClassTag]
		raw word
	}
	// Method is a method of an engine class, found with [Class.MethodByName].
	Method struct {
		_   [0]distinct[Method]
		raw word
	}
	// ScriptInstance is the engine's handle on a script instance.
	ScriptInstance struct {
		_   [0]distinct[ScriptInstance]
		raw word
	}
	// PropertyList is a list of property descriptions under construction.
	PropertyList struct {
		_   [0]distinct[PropertyList]
		raw word
	}
	// MethodList is a list of method descriptions under construction.
	MethodList struct {
		_   [0]distinct[MethodList]
		raw word
	}

	// ObjectID is the instance ID of an object, which stays unique after
	// the object is gone.
	ObjectID uint64
)

// Pointer is an address in the engine's memory, for reading. It is not a Go
// pointer: where the engine has its own address space, Go cannot follow it.
type Pointer address

// Read copies from the engine's memory at the address into p, as an
// [io.Reader], and advances the address past it, so that the next Read
// follows on. It fills all of p.
func (ptr *Pointer) Read(p []byte) (int, error) {
	if len(p) > 0 {
		ptr.read(unsafe.Pointer(unsafe.SliceData(p)), uintptr(len(p)))
		*ptr = advance(*ptr, uintptr(len(p)))
	}
	return len(p), nil
}

// MutablePointer is an address in the engine's memory, for writing.
type MutablePointer address

// Write copies p to the engine's memory at the address, as an [io.Writer],
// and advances the address past it, so that the next Write follows on.
// It writes all of p.
func (ptr *MutablePointer) Write(p []byte) (int, error) {
	if len(p) > 0 {
		ptr.write(unsafe.Pointer(unsafe.SliceData(p)), uintptr(len(p)))
		*ptr = advance(*ptr, uintptr(len(p)))
	}
	return len(p), nil
}

// Add returns the address offset bytes further on.
func (ptr Pointer) Add(offset uintptr) Pointer { return advance(ptr, offset) }

// Add returns the address offset bytes further on.
func (ptr MutablePointer) Add(offset uintptr) MutablePointer { return advance(ptr, offset) }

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

// Indexable is the types whose elements can be got and set by index (see
// [IndexerFor]): the vectors, by component, the matrices, by row or column, a
// String, by character, and the arrays.
type Indexable interface {
	String | Vector2.XY | Vector2i.XY | Vector3.XYZ | Vector3i.XYZ |
		Transform2D.OriginXY | Vector4.XYZW | Vector4i.XYZW | Quaternion.IJKX |
		Basis.XYZ | Projection.XYZW | Color.RGBA | Array |
		PackedArray[byte] | PackedArray[int32] | PackedArray[int64] | PackedArray[float32] |
		PackedArray[float64] | PackedArray[String] | PackedArray[Vector2.XY] |
		PackedArray[Vector3.XYZ] | PackedArray[Color.RGBA] | PackedArray[Vector4.XYZW]
}

// Keyed is the types whose elements can be got and set by key (see
// [KeyerFor]).
type Keyed interface {
	Dictionary | Object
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
	ShapeCallable Shape = bytesCallable // shape of a [Callable]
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

// Alignment returns the alignment in bytes of the result a shape describes,
// which is where a value of it starts among packed arguments.
func (shape Shape) Alignment() int { return min(int(shapeAligns[shape&0xF]), alignLimit) }

// alignLimit is the most that a packed argument is aligned to, which is what
// Go aligns an int64 to: 4 bytes on a 32-bit machine, 8 elsewhere and on the
// web (see GD_ALIGN_LIMIT in gd.c).
const alignLimit = int(unsafe.Alignof(int64(0)))

// SizeArguments returns the size in bytes of the packed arguments a shape
// describes: everything after the result, each at its alignment.
func (shape Shape) SizeArguments() (size int) {
	for s := shape >> 4; s != 0; s >>= 4 {
		align := min(int(shapeAligns[s&0xF]), alignLimit)
		size = (size + align - 1) &^ (align - 1)
		size += int(shapeSizes[s&0xF])
	}
	return size
}

// With returns the shape with one more argument (or, first, the self) of
// the given shape after those it has. It panics if there are 15 already.
func (shape Shape) With(arg Shape) Shape {
	shift := 4
	for s := shape >> 4; s != 0; s >>= 4 {
		shift += 4
	}
	if shift >= 64 {
		panic("gdunsafe: a shape has room for 15 arguments")
	}
	return shape | arg&0xF<<shift
}

// ShapeFor returns the shape of T as a result.
func ShapeFor[T Returnable]() Shape { return shapeOf(reflect.TypeFor[T]()) }

// ShapeForArguments returns result with one argument for each field of the
// struct Args, which is how arguments are packed. It panics if Args has more
// than 15 fields.
func ShapeForArguments[Args any](result Shape) Shape {
	shape, shift := result&0xF, 4
	rtype := reflect.TypeFor[Args]()
	if rtype.NumField() > 15 {
		panic("gdunsafe: a shape has room for 15 arguments, " + rtype.String() + " has more")
	}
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
// about, and the type that was expected there. It means nothing for any
// other error (see [Error.ExpectedLen]).
func (err Error) Argument() (index int, expected variant.Type) {
	return int(err.argument), variant.Type(err.expected)
}

// ExpectedLen returns the number of arguments that a too-many or too-few
// arguments error says were wanted.
func (err Error) ExpectedLen() int { return int(err.expected) }

// ErrInvalidMethod is the [Error] for a method that does not exist.
func ErrInvalidMethod() Error { return Error{code: errorInvalidMethod} }

// ErrInstanceIsNull is the [Error] for a call on a null instance.
func ErrInstanceIsNull() Error { return Error{code: errorInstanceIsNull} }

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
	return args.first.AddBytes(uintptr(i) * unsafe.Sizeof(args.first)).Get().Get()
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

// ClassImplementation is implemented to add a class to the engine: see
// [RegisterClass].
type ClassImplementation interface {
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
	Recreate(Object) InstanceImplementation
	// Virtual returns the function that overrides the named virtual method
	// of a parent class, nil if the class does not override it.
	Virtual(name StringName, hash uint32) MethodImplementation

	IsVirtual() bool  // has methods for scripts to override
	IsAbstract() bool // cannot be instantiated
	IsExposed() bool  // visible to scripts and the editor
	IsRuntime() bool  // does not run in the editor

	// Icon returns the path of the class's editor icon, or an empty string.
	Icon() String
}

// InstanceImplementation is implemented by the instances of an [ClassImplementation]
// and by script instances. If it has a Free() method, that is called when
// the engine is done with the instance.
type InstanceImplementation interface {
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
	// EngineString returns the instance as text, which the engine frees.
	// The zero String leaves it to the engine.
	EngineString() String
	// Reference is called when the reference count of a RefCounted object
	// goes up (increment) or down. Going down, it reports whether the object
	// may be destroyed when the count reaches zero, which the engine asks of
	// a script instance and of an [ObjectAssociation]: what the instance of
	// a class reports is ignored.
	Reference(increment bool) bool
}

// MethodImplementation is implemented by the methods of an extension class.
type MethodImplementation interface {
	// PointerCall is called with one pointer per argument, each to a value
	// of the argument's own type, and a place for the result.
	PointerCall(instance InstanceImplementation, args PointerTo[Pointer], result MutablePointer)
	// DynamicCall is called with variants that have not been checked. The
	// result is handed to the engine.
	DynamicCall(instance InstanceImplementation, args Variants) (Variant, Error)
}

// CallableImplementation is implemented to make a [Callable]: see [NewCallable].
// If it has a Free() method, that is called when the engine has dropped its
// last reference to the callable.
type CallableImplementation interface {
	// Call calls the callable. The result is handed to the engine.
	Call(Variants) (Variant, Error)
	// IsValid reports whether the callable can still be called.
	IsValid() bool
	// Hash returns a hash that is equal for equal callables.
	Hash() uint32
	// Compare orders two callables: negative, zero or positive.
	Compare(CallableImplementation) int
	// EngineString returns the callable as text, which the engine frees.
	EngineString() String
	// ArgumentCount returns how many arguments the callable takes, -1 if
	// that is not known.
	ArgumentCount() int
}

// ScriptImplementation is implemented by script instances: see
// [NewScriptInstance].
type ScriptImplementation interface {
	InstanceImplementation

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
}

// ObjectAssociation is what the extension keeps alongside an engine object
// it holds on to: see [Object.SetAssociation].
type ObjectAssociation interface {
	// Removed is called as the object is destroyed, or its association is
	// set to nil.
	Removed()
	// Reference is called when the reference count of a RefCounted object
	// goes up (increment) or down. Going down, it reports whether the object
	// may be destroyed when the count reaches zero.
	Reference(increment bool) bool
}

var (
	classes      threadsafe.Handles[ClassImplementation, token]
	instances    threadsafe.Handles[InstanceImplementation, token]
	functions    threadsafe.Handles[MethodImplementation, token]
	callables    threadsafe.Handles[CallableImplementation, token]
	associations threadsafe.Handles[ObjectAssociation, token]
	tasks        threadsafe.Handles[*task, token]

	// virtuals remembers the function handed out for each virtual method of
	// each class: the engine asks again for every object.
	virtuals threadsafe.Map[virtualKey, token]
)

// registration is what the tables hold for an extension class that is
// registered, to be released when it no longer is.
type registration struct {
	class     token   // its entry in classes
	functions []token // its methods' entries in functions
}

var (
	// registrations has each registered class that has an entry in the
	// tables, by its name.
	registrations threadsafe.Map[word, *registration]
	// pushed has the entries in functions made for each method list, until
	// the list is registered (they are then the class's) or freed.
	pushed threadsafe.Map[word, []token]
)

type virtualKey struct {
	class token
	name  word
	hash  uint32
}

// InitializationLevel is a stage of the engine's start-up.
type InitializationLevel uint32

const (
	InitializationLevelCore    InitializationLevel = 0
	InitializationLevelServers InitializationLevel = 1
	InitializationLevelScene   InitializationLevel = 2
	InitializationLevelEditor  InitializationLevel = 3
)

// variantTypeOf returns the variant type of T.
func variantTypeOf[T Any]() variant.Type { return typeOf(reflect.TypeFor[T]()) }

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

// shapes has the shape of each variant type.
var shapes = func() (shapes [variant.TypePackedVector4Array + 1]Shape) {
	for _, info := range typeInfos {
		shapes[info.vtype] = info.shape
	}
	return shapes
}()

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

// Engine.

// The engine's version is graphics.gd/classdb/Engine's to export, which
// links to these.

// versionMajor returns the engine's major version, the 4 of 4.7.1.
func versionMajor() uint32 { return gd_version_major() }

// versionMinor returns the engine's minor version, the 7 of 4.7.1.
func versionMinor() uint32 { return gd_version_minor() }

// versionPatch returns the engine's patch version, the 1 of 4.7.1.
func versionPatch() uint32 { return gd_version_patch() }

// versionHex returns the version as 0xMMmmpp.
func versionHex() uint32 { return gd_version_hex() }

// versionTimestamp returns when the engine was built, in Unix seconds.
func versionTimestamp() uint64 { return gd_version_timestamp() }

// version returns the full version, such as "Godot Engine v4.7.1.stable.official".
func version() String { return String{raw: gd_version_string()} }

// versionStatus returns the release status, such as "stable" or "beta1".
func versionStatus() String { return String{raw: gd_version_status()} }

// versionBuild returns the build name, such as "official".
func versionBuild() String { return String{raw: gd_version_build()} }

// versionHash returns the hash of the commit the engine was built from.
func versionHash() String { return String{raw: gd_version_hash()} }

// libraryLocation returns the path of the extension's library, which
// graphics.gd/classdb/GDExtension exports (LibraryPath).
func libraryLocation() String { return String{raw: gd_library_location()} }

// OnTheMainThread reports whether the caller is on the engine's main thread.
func OnTheMainThread() bool { return gd_thread_is_main() }

// engineLog reports a message the way the engine reports its own, as an
// error (level 0), a warning (1) or an error in a script (2). text is the
// message and code the condition that failed; fn, file and line say where.
// graphics.gd/classdb/Engine, which exports reporting to the engine, and
// graphics.gd/internal link to it.
func engineLog(level uint32, text, code, fn, file string, line int, notifyEditor bool) {
	gd_log(level, text, code, fn, file, int32(line), notifyEditor)
}

// Engine memory.

// Allocation returns size bytes allocated with the engine's allocator.
func Allocation(size uintptr) MutablePointer { return gd_memory_alloc(int64(size), false) }

// Resize resizes an allocation made by [Allocation], keeping its contents. It
// may move.
func (ptr MutablePointer) Resize(size uintptr) MutablePointer {
	return gd_memory_resize(ptr, int64(size), false)
}

// Free releases an allocation made by [Allocation].
func (ptr MutablePointer) Free() { gd_memory_free(ptr, false) }

// Clear zeroes size bytes.
func (ptr MutablePointer) Clear(size uintptr) { gd_memory_clear(ptr, int64(size)) }

// AddBytes returns the pointer offset bytes further on: bytes, as
// [Pointer.Add] counts, not Ts.
func (ptr PointerTo[T]) AddBytes(offset uintptr) PointerTo[T] { return advance(ptr, offset) }

// AddBytes returns the pointer offset bytes further on: bytes, as
// [MutablePointer.Add] counts, not Ts.
func (ptr MutablePointerTo[T]) AddBytes(offset uintptr) MutablePointerTo[T] {
	return advance(ptr, offset)
}

// Strings.

// Encoding is a text encoding: [Latin1], [UTF8], [UTF16], [UTF32] or [Wide].
type Encoding uint32

const (
	Latin1  Encoding = 0
	UTF8    Encoding = 1
	UTF16   Encoding = 2 // in the platform's byte order
	UTF16LE Encoding = 3 // little-endian, when decoding text with no byte order mark
	UTF16BE Encoding = 4 // big-endian, when decoding text with no byte order mark
	UTF32   Encoding = 5
	Wide    Encoding = 6 // wchar_t
)

// Decode returns a new [String] with the text of s, whose bytes are in the
// encoding.
func (enc Encoding) Decode(s string) String {
	return String{raw: gd_string_decode(uint32(enc), unsafe.Pointer(unsafe.StringData(s)), len(s))}
}

// DecodeName returns the [StringName] for the text of s, whose bytes are in
// the encoding, which has to be [Latin1] or [UTF8].
func (enc Encoding) DecodeName(s string) StringName {
	return StringName{raw: gd_string_intern(uint32(enc), unsafe.Pointer(unsafe.StringData(s)), len(s))}
}

// EncodeToBytes writes s to buf in the encoding, as much of it as fits, and
// returns the number of bytes the whole string needs.
func (enc Encoding) EncodeToBytes(s String, buf []byte) int {
	return int(gd_string_encode(uint32(enc), s.raw, unsafe.Pointer(unsafe.SliceData(buf)), len(buf)))
}

// EncodeToString returns s as a Go string, of bytes in the encoding.
func (enc Encoding) EncodeToString(s String) string {
	buf := make([]byte, enc.EncodeToBytes(s, nil))
	enc.EncodeToBytes(s, buf)
	return unsafe.String(unsafe.SliceData(buf), len(buf))
}

// Index returns the code point at index, which must be in range.
func (s String) Index(index int) rune { return gd_string_at(s.raw, int64(index)) }

// Pointer returns the address of the string's code points, which are
// read-only and stay where they are until the string is modified or freed.
func (s String) Pointer() PointerTo[int32] { return PointerTo[int32](gd_string_data(s.raw)) }

// Mutate returns the address of the code point at index, for writing. The
// string is first made the only owner of its buffer.
func (s *String) Mutate(index int) MutablePointerTo[int32] {
	return MutablePointerTo[int32](gd_string_edit(&s.raw, int64(index)))
}

// Resize sets the string's length in code points, terminator included.
func (s *String) Resize(size int) { s.raw = gd_string_resize(s.raw, int64(size)) }

// Append appends other to the string.
func (s *String) Append(other String) { s.raw = gd_string_append(s.raw, other.raw) }

// AppendRune appends one code point to the string.
func (s *String) AppendRune(r rune) { s.raw = gd_string_append_rune(s.raw, r) }

// Variants.

// noescape hides a pointer from escape analysis, as the runtime's own
// noescape does, so that what it points to can stay on the caller's stack.
// It is for the calls in which the engine is done with the pointer before
// it returns, and runs no Go code that could move the stack meanwhile:
// making a variant from a value or a value from a variant, the nil variant,
// freeing a value, and constructing one. Those of them that do run Go code
// have what the engine writes to on the heap (see [onHeap]).
//
//go:nosplit
func noescape(p unsafe.Pointer) unsafe.Pointer {
	x := uintptr(p)
	return unsafe.Pointer(x ^ 0)
}

// onHeap returns a copy of value that the goroutine's stack does not have,
// for the engine to write to after it has run Go code, which can move the
// stack: it counts a reference to an object, or lets go of one, by calling
// the program if the object is one of the program's classes.
func onHeap[T any](value T) *T {
	p := new(T)
	*p = value
	if neverSet {
		heaped = unsafe.Pointer(p)
	}
	return p
}

var (
	neverSet bool
	heaped   unsafe.Pointer
)

// holdsObjects reports whether values of the type can hold the last reference
// to an object, or take one to it as they are made.
func holdsObjects(vtype variant.Type) bool {
	switch vtype {
	case variant.TypeArray, variant.TypeDictionary, variant.TypeCallable:
		return true
	}
	return false
}

// Freeable is the types whose values hold something of the engine's, which
// is released with [Free]. The others are plain values, with nothing to
// release, and an [Object] is freed as its class has it (see
// [Object.Free]).
type Freeable interface {
	String | StringName | NodePath | Callable | Signal | Dictionary | Array |
		PackedArray[byte] | PackedArray[int32] | PackedArray[int64] | PackedArray[float32] |
		PackedArray[float64] | PackedArray[String] | PackedArray[Vector2.XY] |
		PackedArray[Vector3.XYZ] | PackedArray[Color.RGBA] | PackedArray[Vector4.XYZW]
}

// Free releases a value of type T that the caller owns.
func Free[T Freeable](value T) {
	if holdsObjects(variantTypeOf[T]()) {
		// the engine clears it once what it held is freed.
		gd_builtin_free(uint32(variantTypeOf[T]()), unsafe.Pointer(onHeap(value)))
		return
	}
	gd_builtin_free(uint32(variantTypeOf[T]()), noescape(unsafe.Pointer(&value)))
}

// To converts the variant to T. The caller owns the result.
func (v Variant) To[T Any]() (value T) {
	gd_variant_into(uint32(variantTypeOf[T]()), v, noescape(unsafe.Pointer(&value)))
	return value
}

// Nil returns the nil variant, which needs no freeing.
func Nil() (v Variant) {
	gd_variant_nil((*Variant)(noescape(unsafe.Pointer(&v))))
	return v
}

// NewVariant returns a variant holding value, with its own reference to
// it: the caller still owns value.
func NewVariant[T Any](value T) (v Variant) {
	if variantTypeOf[T]() == variant.TypeObject {
		// the reference is counted before the variant is written.
		made := onHeap(v)
		gd_variant_from(uint32(variantTypeOf[T]()), noescape(unsafe.Pointer(&value)), made)
		return *made
	}
	gd_variant_from(uint32(variantTypeOf[T]()), noescape(unsafe.Pointer(&value)), (*Variant)(noescape(unsafe.Pointer(&v))))
	return v
}

// Data returns the address of the T inside the variant, for the types
// whose value a variant keeps outside itself (see gd_variant_data in gd.h).
func (v Variant) Data[T Any]() PointerTo[T] {
	return PointerTo[T](gd_variant_data(uint32(variantTypeOf[T]()), v))
}

// Type returns the type of the value the variant holds.
func (v Variant) Type() variant.Type { return variant.Type(gd_variant_type(v)) }

// Copy returns a new reference to the variant's value. With deep, arrays
// and dictionaries are duplicated all the way down.
func (v Variant) Copy(deep bool) (result Variant) {
	gd_variant_copy(v, deep, &result)
	return result
}

// Free releases the variant's reference to its value.
func (v Variant) Free() { gd_variant_free(v) }

// ObjectID returns the instance ID of the object the variant refers to, 0
// if it holds none.
func (v Variant) ObjectID() ObjectID { return ObjectID(gd_variant_object_id(v)) }

// Bool reports whether the value counts as true.
func (v Variant) Bool() bool { return gd_variant_bool(v) }

// EngineString returns the value as the engine's text, which the caller
// owns.
func (v Variant) EngineString() String { return String{raw: gd_variant_text(v)} }

// String returns the value as text, as the engine writes it.
func (v Variant) String() string {
	text := v.EngineString()
	defer Free(text)
	return UTF8.EncodeToString(text)
}

// Hash returns a hash of the value, with recursion the depth already
// reached in arrays and dictionaries (0).
func (v Variant) Hash(recursion int) int64 { return gd_variant_hash(v, int64(recursion)) }

// HashCompare reports whether two values are equal the way dictionary keys
// are.
func (v Variant) HashCompare(other Variant) bool { return gd_variant_hash_compare(v, other) }

// Call calls a method of the value by name.
func (v Variant) Call(method StringName, args ...Variant) (result Variant, err Error) {
	gd_variant_call(v, method.raw, args, &result, &err)
	return result, err
}

// HasMethod reports whether the value has a method of that name.
func (v Variant) HasMethod(method StringName) bool { return gd_variant_has_method(v, method.raw) }

// Evaluate applies an operator to a and b (b is ignored by the unary
// operators). It reports whether the operator applies to them.
func Evaluate(op variant.Operator, a, b Variant) (result Variant, ok bool) {
	ok = gd_variant_evaluate(uint32(op), a, b, &result)
	return result, ok
}

// Get gets what v[key] does in a script.
func (v Variant) Get(key Variant) (result Variant, ok bool) {
	ok = gd_variant_get(v, key, &result)
	return result, ok
}

// Set sets what v[key] = value does in a script. Like the setters below it
// is a method of the variant where it is: one that holds its value itself (a
// vector, say, where an array or an object is a reference) is changed in
// place.
func (v *Variant) Set(key, value Variant) bool { return gd_variant_set(v, key, value) }

// Field gets a property or member by name.
func (v Variant) Field(name StringName) (result Variant, ok bool) {
	ok = gd_variant_get_named(v, name.raw, &result)
	return result, ok
}

// SetField sets a property or member by name.
func (v *Variant) SetField(name StringName, value Variant) bool {
	return gd_variant_set_named(v, name.raw, value)
}

// Lookup gets the value under a key.
func (v Variant) Lookup(key Variant) (result Variant, ok bool) {
	ok = gd_variant_get_keyed(v, key, &result)
	return result, ok
}

// Insert sets the value under a key.
func (v *Variant) Insert(key, value Variant) bool { return gd_variant_set_keyed(v, key, value) }

// Has reports whether the variant has a value under the key, and whether
// it can be keyed that way at all.
func (v Variant) Has(key Variant) (has, valid bool) {
	has = gd_variant_has_key(v, key, &valid)
	return has, valid
}

// Index gets the value at an integer index. ok reports whether the variant
// can be indexed, and outOfBounds whether the index is past its end.
func (v Variant) Index(index int) (result Variant, ok, outOfBounds bool) {
	ok = gd_variant_get_indexed(v, int64(index), &result, &outOfBounds)
	return result, ok, outOfBounds
}

// SetIndex sets the value at an integer index.
func (v *Variant) SetIndex(index int, value Variant) (ok, outOfBounds bool) {
	ok = gd_variant_set_indexed(v, int64(index), value, &outOfBounds)
	return ok, outOfBounds
}

// Iterator iterates over a variant's elements, as `for x in v` does: it
// keeps a reference to the variant, and the state of the iteration, which
// [Iterator.Free] releases.
type Iterator struct {
	over  Variant
	state Variant
}

// Iterator starts iterating the variant. It reports whether there is a
// first element.
func (v Variant) Iterator() (iter Iterator, ok bool) {
	iter.over = v.Copy(false)
	ok = gd_variant_iter_init(iter.over, &iter.state)
	return iter, ok
}

// Next advances the iterator and reports whether there is another element.
func (iter *Iterator) Next() bool { return gd_variant_iter_next(iter.over, &iter.state) }

// Value gets the element the iterator is at.
func (iter Iterator) Value() (result Variant, ok bool) {
	ok = gd_variant_iter_get(iter.over, iter.state, &result)
	return result, ok
}

// Free releases the iterator's state and its reference to the variant.
func (iter Iterator) Free() {
	gd_variant_free(iter.state)
	gd_variant_free(iter.over)
}

// Values iterates over the variant's elements, as `for x in v` does. Each
// element belongs to the loop body.
func (v Variant) Values() iter.Seq[Variant] {
	return func(yield func(Variant) bool) {
		it, ok := v.Iterator()
		defer it.Free()
		for ; ok; ok = it.Next() {
			value, ok := it.Value()
			if !ok || !yield(value) {
				return
			}
		}
	}
}

// Variant types.

// Type is a type that the engine's values have: one of the variant types,
// and for objects the class and the script that narrow it, if any, or one
// of the engine's native structs (such as AudioFrame), which are not
// variant types. The zero Type is nil's.
//
// A Type borrows its class and its script, but for one that [TypeByName]
// found, which is released with [Type.Free].
type Type struct {
	vtype  variant.Type
	class  Class
	script Variant
	native string // the name of a native struct
}

// TypeFrom returns a variant type as a [Type].
func TypeFrom(vtype variant.Type) Type { return Type{vtype: vtype} }

// TypeFor returns the [Type] of T.
func TypeFor[T Any]() Type { return Type{vtype: variantTypeOf[T]()} }

// TypeByName returns the type of that name: a variant type (such as
// "Vector2", or "Variant" for nil's, which a variant holds any value of), the
// type of the objects of a class (such as "Node"), or a native struct (such
// as "AudioFrame"). It is nil's if there is none of that name. The
// caller owns the result, which holds the name of a class: see [Type.Free].
func TypeByName(name string) Type {
	if name == "Variant" {
		return Type{}
	}
	text := UTF8.Decode(name)
	vtype := variant.Type(gd_type_find(text.raw))
	Free(text)
	if vtype != variant.TypeNil {
		return Type{vtype: vtype}
	}
	class := Class(UTF8.DecodeName(name))
	if class.Tag() != (ClassTag{}) {
		return class.Type()
	}
	Free(StringName(class))
	if nativeStructs[name] {
		return Type{native: name}
	}
	return Type{}
}

// nativeStructs are the engine's native structs, which its API description
// lists. The engine has no list of them to ask for, and reports an error
// for a name that is none of them.
var nativeStructs = map[string]bool{
	"AudioFrame": true, "CaretInfo": true, "Glyph": true, "ObjectID": true,
	"PhysicsServer2DExtensionMotionResult": true, "PhysicsServer2DExtensionRayResult": true,
	"PhysicsServer2DExtensionShapeRestInfo": true, "PhysicsServer2DExtensionShapeResult": true,
	"PhysicsServer3DExtensionMotionCollision": true, "PhysicsServer3DExtensionMotionResult": true,
	"PhysicsServer3DExtensionRayResult": true, "PhysicsServer3DExtensionShapeRestInfo": true,
	"PhysicsServer3DExtensionShapeResult": true, "ScriptLanguageExtensionProfilingInfo": true,
}

// Free releases the class and the script of a type that owns them, as one
// from [TypeByName] does. A type that borrows them ([Class.Type],
// [TypeObject]) is not freed.
func (t Type) Free() {
	if t.class != (Class{}) {
		Free(StringName(t.class))
	}
	if t.script != (Variant{}) {
		t.script.Free()
	}
}

// Type returns the type of the objects of the class, which borrows the
// class: it must outlive the type.
func (class Class) Type() Type { return Type{vtype: variant.TypeObject, class: class} }

// TypeObject returns the type of the objects of the class (empty for any)
// that have the script, which is a variant holding the Script object (nil
// for any). The Type borrows both: they must outlive it.
func TypeObject(class Class, script Variant) Type {
	return Type{vtype: variant.TypeObject, class: class, script: script}
}

// Variant returns the variant type.
func (t Type) Variant() variant.Type { return t.vtype }

// Class returns the class that objects of the type have, empty for any.
func (t Type) Class() Class { return t.class }

// Script returns the script that objects of the type have, nil for any.
func (t Type) Script() Variant { return t.script }

// Shape returns how a value of the type is packed for a call: as a variant
// for nil's type, which a variant holds any value of, and as nothing for a
// native struct.
func (t Type) Shape() Shape {
	switch {
	case t.native != "" || int(t.vtype) >= len(shapes):
		return 0
	case t.vtype == variant.TypeNil:
		return ShapeVariant
	}
	return shapes[t.vtype]
}

// Size returns the size of a value of the type, as the engine lays it out:
// a variant for nil's type, which a variant holds any value of, a pointer
// for an object's, and for a native struct the size the engine says.
func (t Type) Size() int {
	if t.native != "" {
		name := UTF8.DecodeName(t.native)
		defer Free(name)
		return int(gd_memory_sizeof(name.raw))
	}
	return t.Shape().Size()
}

// Name returns the name of the type: of the variant type, such as
// "Vector2", or of the native struct.
func (t Type) Name() String {
	if t.native != "" {
		return UTF8.Decode(t.native)
	}
	return String{raw: gd_type_name(uint32(t.vtype))}
}

// ConvertibleTo reports whether a value of the type converts to another.
// With strict, only conversions that lose nothing count.
func (t Type) ConvertibleTo(to Type, strict bool) bool {
	return gd_type_convertible(uint32(t.vtype), uint32(to.vtype), strict)
}

// HasMember reports whether the type has a member of that name.
func (t Type) HasMember(member StringName) bool {
	return gd_type_has_member(uint32(t.vtype), member.raw)
}

// Constant returns a constant of the type, such as Vector2.ZERO.
func (t Type) Constant(name StringName) (result Variant) {
	gd_type_constant(uint32(t.vtype), name.raw, &result)
	return result
}

// Construct constructs a value of the type from variant arguments.
func (t Type) Construct(args ...Variant) (result Variant, err Error) {
	gd_type_construct(uint32(t.vtype), args, &result, &err)
	return result, err
}

// Call calls a static method of the type by name.
func (t Type) Call(method StringName, args ...Variant) (result Variant, err Error) {
	gd_type_call(uint32(t.vtype), method.raw, args, &result, &err)
	return result, err
}

// Builtin functions.

// Constructor constructs a T from packed arguments.
type Constructor[T Any] struct {
	_   [0]distinct[Constructor[T]]
	raw word
}

// ConstructorFor returns the nth constructor of T, in the order of the
// engine's API description.
func ConstructorFor[T Any](n int) Constructor[T] {
	return Constructor[T]{raw: gd_builtin_constructor_find(uint32(variantTypeOf[T]()), int64(n))}
}

// CallShaped constructs a T from the arguments at args, packed as shape says.
func (fn Constructor[T]) CallShaped(shape Shape, args unsafe.Pointer) (result T) {
	if holdsObjects(variantTypeOf[T]()) {
		made := onHeap(result)
		gd_builtin_construct(fn.raw, shape, noescape(args), unsafe.Pointer(made))
		return *made
	}
	gd_builtin_construct(fn.raw, shape, noescape(args), noescape(unsafe.Pointer(&result)))
	return result
}

// BuiltinMethod is a method of the variant type T.
type BuiltinMethod[T Any] struct {
	_   [0]distinct[BuiltinMethod[T]]
	raw word
}

// BuiltinMethodFor returns a method of T. The hash is the one the engine's
// API description gives for it.
func BuiltinMethodFor[T Any](name StringName, hash int64) BuiltinMethod[T] {
	return BuiltinMethod[T]{raw: gd_builtin_method_find(uint32(variantTypeOf[T]()), name.raw, hash)}
}

// CallShaped calls the method on self, which it may modify in place, with the
// arguments at args packed as shape says (whose first argument is self's
// own shape). The result is written to result, which is to be on the heap for
// a method that can run Go code.
func (fn BuiltinMethod[T]) CallShaped(self *T, shape Shape, args, result unsafe.Pointer) {
	gd_builtin_call(fn.raw, unsafe.Pointer(self), shape, args, result)
}

// Operand is a type an [Operator] applies to: struct{} stands for the
// missing operand of a unary operator.
type Operand interface{ Any | struct{} }

// Operator applies an operator to an A and a B, giving an R.
type Operator[A Any, B Operand, R Any] struct {
	_     [0]distinct[Operator[A, B, R]]
	raw   word
	shape Shape
}

// OperatorFor returns the operator for an A and a B, which gives an R.
func OperatorFor[A Any, B Operand, R Any](op variant.Operator) Operator[A, B, R] {
	return Operator[A, B, R]{
		raw:   gd_builtin_operator_find(uint32(op), uint32(typeOf(reflect.TypeFor[A]())), uint32(typeOf(reflect.TypeFor[B]()))),
		shape: ShapeFor[R]().With(ShapeFor[A]()).With(shapeOf(reflect.TypeFor[B]())),
	}
}

// Call applies the operator.
func (fn Operator[A, B, R]) Call(a A, b B) (result R) {
	args := struct {
		a A
		b B
	}{a, b}
	gd_builtin_operate(fn.raw, fn.shape, unsafe.Pointer(&args), unsafe.Pointer(&result))
	return result
}

// Getter gets a member of type E from a T.
type Getter[T, E Any] struct {
	_     [0]distinct[Getter[T, E]]
	raw   word
	shape Shape
}

// GetterFor returns the getter of a member of T.
func GetterFor[T, E Any](member StringName) Getter[T, E] {
	return Getter[T, E]{
		raw:   gd_builtin_getter_find(uint32(variantTypeOf[T]()), member.raw),
		shape: ShapeFor[E]().With(ShapeFor[T]()),
	}
}

// Call gets the member.
func (fn Getter[T, E]) Call(self T) (result E) {
	gd_builtin_get(fn.raw, unsafe.Pointer(&self), fn.shape, unsafe.Pointer(&result))
	return result
}

// Setter sets a member of type E of a T.
type Setter[T, E Any] struct {
	_     [0]distinct[Setter[T, E]]
	raw   word
	shape Shape
}

// SetterFor returns the setter of a member of T.
func SetterFor[T, E Any](member StringName) Setter[T, E] {
	return Setter[T, E]{
		raw:   gd_builtin_setter_find(uint32(variantTypeOf[T]()), member.raw),
		shape: empty.With(ShapeFor[T]()).With(ShapeFor[E]()),
	}
}

// Call sets the member of self, in place.
func (fn Setter[T, E]) Call(self *T, value E) {
	gd_builtin_set(fn.raw, unsafe.Pointer(self), fn.shape, unsafe.Pointer(&value))
}

// Indexer gets and sets the elements, of type E, of a T by index.
type Indexer[T Indexable, E Any | Variant] struct {
	_        [0]distinct[Indexer[T, E]]
	vtype    uint32
	get, set Shape
}

// IndexerFor returns the indexer of T's elements. E must be their type, which
// it panics if it is not: float64 for a Vector2.XY, int64 for a Vector2i.XY
// or a PackedArray[byte], the vector for a row of a matrix, a String for a
// String, and Variant for an Array.
func IndexerFor[T Indexable, E Any | Variant]() Indexer[T, E] {
	if want, got := elementTypes[reflect.TypeFor[T]()], reflect.TypeFor[E](); got != want {
		panic("gdunsafe: the elements of " + reflect.TypeFor[T]().String() + " are " + want.String() + ", not " + got.String())
	}
	return Indexer[T, E]{
		vtype: uint32(variantTypeOf[T]()),
		get:   ShapeFor[E]().With(ShapeFor[T]()),
		set:   empty.With(ShapeFor[T]()).With(ShapeFor[E]()),
	}
}

// Get gets the element at index of self, which must be long enough.
func (ix Indexer[T, E]) Get(self T, index int) (result E) {
	gd_builtin_get_indexed(ix.vtype, unsafe.Pointer(&self), int64(index), ix.get, unsafe.Pointer(&result))
	return result
}

// Set sets the element at index of self, in place.
func (ix Indexer[T, E]) Set(self *T, index int, value E) {
	gd_builtin_set_indexed(ix.vtype, unsafe.Pointer(self), int64(index), ix.set, unsafe.Pointer(&value))
}

// elementTypes is the type of each [Indexable] type's elements, as the
// engine's API description has it (indexing_return_type), for the way that
// the engine passes them: the numbers widened to int64 and float64.
var elementTypes = map[reflect.Type]reflect.Type{
	reflect.TypeFor[String]():                    reflect.TypeFor[String](),
	reflect.TypeFor[Vector2.XY]():                reflect.TypeFor[float64](),
	reflect.TypeFor[Vector2i.XY]():               reflect.TypeFor[int64](),
	reflect.TypeFor[Vector3.XYZ]():               reflect.TypeFor[float64](),
	reflect.TypeFor[Vector3i.XYZ]():              reflect.TypeFor[int64](),
	reflect.TypeFor[Transform2D.OriginXY]():      reflect.TypeFor[Vector2.XY](),
	reflect.TypeFor[Vector4.XYZW]():              reflect.TypeFor[float64](),
	reflect.TypeFor[Vector4i.XYZW]():             reflect.TypeFor[int64](),
	reflect.TypeFor[Quaternion.IJKX]():           reflect.TypeFor[float64](),
	reflect.TypeFor[Basis.XYZ]():                 reflect.TypeFor[Vector3.XYZ](),
	reflect.TypeFor[Projection.XYZW]():           reflect.TypeFor[Vector4.XYZW](),
	reflect.TypeFor[Color.RGBA]():                reflect.TypeFor[float64](),
	reflect.TypeFor[Array]():                     reflect.TypeFor[Variant](),
	reflect.TypeFor[PackedArray[byte]]():         reflect.TypeFor[int64](),
	reflect.TypeFor[PackedArray[int32]]():        reflect.TypeFor[int64](),
	reflect.TypeFor[PackedArray[int64]]():        reflect.TypeFor[int64](),
	reflect.TypeFor[PackedArray[float32]]():      reflect.TypeFor[float64](),
	reflect.TypeFor[PackedArray[float64]]():      reflect.TypeFor[float64](),
	reflect.TypeFor[PackedArray[String]]():       reflect.TypeFor[String](),
	reflect.TypeFor[PackedArray[Vector2.XY]]():   reflect.TypeFor[Vector2.XY](),
	reflect.TypeFor[PackedArray[Vector3.XYZ]]():  reflect.TypeFor[Vector3.XYZ](),
	reflect.TypeFor[PackedArray[Color.RGBA]]():   reflect.TypeFor[Color.RGBA](),
	reflect.TypeFor[PackedArray[Vector4.XYZW]](): reflect.TypeFor[Vector4.XYZW](),
}

// Keyer gets, sets and asks after the elements of a T by key, which are
// variants, as the keys are: the entries of a Dictionary, and the
// properties of an Object.
type Keyer[T Keyed] struct {
	_             [0]distinct[Keyer[T]]
	vtype         uint32
	get, set, has Shape
}

// KeyerFor returns the keyer of T's elements.
func KeyerFor[T Keyed]() Keyer[T] {
	return Keyer[T]{
		vtype: uint32(variantTypeOf[T]()),
		get:   ShapeVariant.With(ShapeFor[T]()).With(ShapeVariant),
		set:   empty.With(ShapeFor[T]()).With(ShapeVariant).With(ShapeVariant),
		has:   ShapeBool.With(ShapeFor[T]()).With(ShapeVariant),
	}
}

// Get gets the element under a key of self: nil if there is none.
func (kx Keyer[T]) Get(self T, key Variant) (result Variant) {
	gd_builtin_get_keyed(kx.vtype, unsafe.Pointer(&self), kx.get, unsafe.Pointer(&key), unsafe.Pointer(&result))
	return result
}

// Set sets the element under a key of self, in place.
func (kx Keyer[T]) Set(self *T, key, value Variant) {
	args := [2]Variant{key, value}
	gd_builtin_set_keyed(kx.vtype, unsafe.Pointer(self), kx.set, unsafe.Pointer(&args))
}

// Has reports whether self has an element under a key.
func (kx Keyer[T]) Has(self T, key Variant) bool {
	return gd_builtin_has_key(kx.vtype, unsafe.Pointer(&self), kx.has, unsafe.Pointer(&key))
}

// Utility is one of the engine's global functions, such as lerp or print.
type Utility struct {
	_   [0]distinct[Utility]
	raw word
}

// UtilityByName returns a utility function. The hash is the one the
// engine's API description gives for it.
func UtilityByName(name StringName, hash int64) Utility {
	return Utility{raw: gd_utility_find(name.raw, hash)}
}

// CallShaped calls the function with the arguments at args, packed as shape
// says, and writes its result to result.
func (fn Utility) CallShaped(shape Shape, args, result unsafe.Pointer) {
	gd_utility_call(fn.raw, shape, args, result)
}

// Arrays, dictionaries and packed arrays.

// Index returns a new reference to the element at index, which must be in
// range.
func (array Array) Index(index int) (result Variant) {
	gd_array_get(array.raw, int64(index), &result)
	return result
}

// SetIndex replaces the element at index, which must be in range. The
// array takes its own reference to the value.
func (array Array) SetIndex(index int, value Variant) { gd_array_set(array.raw, int64(index), value) }

// Set makes the array refer to the same elements as from, dropping the
// reference it held.
func (array *Array) Set(from Array) { gd_array_ref(&array.raw, from.raw) }

// SetType restricts an empty array to elements of one type.
func (array Array) SetType(t Type) {
	gd_array_set_typed(array.raw, uint32(t.vtype), StringName(t.class).raw, t.script)
}

// Values iterates over the array's elements. Each element belongs to the
// loop body.
func (array Array) Values() iter.Seq[Variant] {
	return func(yield func(Variant) bool) {
		v := NewVariant(array)
		defer v.Free()
		for value := range v.Values() {
			if !yield(value) {
				return
			}
		}
	}
}

// Lookup returns a new reference to the value under key.
func (dict Dictionary) Lookup(key Variant) (result Variant, ok bool) {
	ok = gd_dictionary_get(dict.raw, key, &result)
	return result, ok
}

// Insert sets the value under key. The dictionary takes its own references
// to both.
func (dict Dictionary) Insert(key, value Variant) { gd_dictionary_set(dict.raw, key, value) }

// SetType restricts an empty dictionary to keys and values of one type
// each, as [Array.SetType] does for an array's elements.
func (dict Dictionary) SetType(key, value Type) {
	gd_dictionary_set_typed(dict.raw, uint32(key.vtype), StringName(key.class).raw, key.script,
		uint32(value.vtype), StringName(value.class).raw, value.script)
}

// KeyValues iterates over the dictionary's keys and their values, in the
// order they were inserted. Each key and value belongs to the loop body.
func (dict Dictionary) KeyValues() iter.Seq2[Variant, Variant] {
	return func(yield func(key, value Variant) bool) {
		v := NewVariant(dict)
		defer v.Free()
		for key := range v.Values() {
			value, _ := dict.Lookup(key)
			if !yield(key, value) {
				return
			}
		}
	}
}

// Pointer returns the address of the element at index: the elements from
// there on follow it. They are read-only, and stay where they are until
// the array is modified or freed.
func (p PackedArray[T]) Pointer(index int) PointerTo[T] {
	return PointerTo[T](gd_packed_array_data(uint32(packedType[T]()), p.raw, int64(index)))
}

// Index returns the element at index, which still belongs to the array.
func (p PackedArray[T]) Index(index int) T { return p.Pointer(index).Get() }

// Mutate returns the address of the element at index, for writing. The array
// is first made the only owner of its elements.
func (p *PackedArray[T]) Mutate(index int) MutablePointerTo[T] {
	return MutablePointerTo[T](gd_packed_array_edit(uint32(packedType[T]()), &p.raw, int64(index)))
}

// Objects.

// Tag returns the [ClassTag] of the class, the zero ClassTag if the engine
// has no such class. It is kept for good: there is nothing to free.
func (class Class) Tag() ClassTag { return ClassTag{raw: gd_class_find(StringName(class).raw)} }

// MethodByName returns a method of the class, the zero Method if the
// engine has none of that name. The hash is the one the engine's API
// description gives for it.
func (class Class) MethodByName(name StringName, hash int64) Method {
	return Method{raw: gd_method_find(StringName(class).raw, name.raw, hash)}
}

// New returns a new instance of the class, null if it cannot be
// instantiated.
func New(class Class) Object { return Object{raw: gd_object_new(StringName(class).raw)} }

// Singleton returns the named singleton, null if there is none.
func Singleton(name StringName) Object { return Object{raw: gd_object_singleton(name.raw)} }

// Free destroys the object.
func (obj Object) Free() { gd_object_free(obj.raw) }

// Class returns the name of the object's class, which the caller owns.
func (obj Object) Class() Class { return Class(StringName{raw: gd_object_class(obj.raw)}) }

// Cast returns the object if it is an instance of the class, or of one
// that inherits it, and null otherwise.
func (obj Object) Cast(to ClassTag) Object { return Object{raw: gd_object_cast(obj.raw, to.raw)} }

// ID returns the object's instance ID.
func (obj Object) ID() ObjectID { return ObjectID(gd_object_id(obj.raw)) }

// Object returns the object with this instance ID, null if it no longer
// exists.
func (id ObjectID) Object() Object { return Object{raw: gd_object_from_id(uint64(id))} }

// Call calls a method with variant arguments, which the engine converts. Only
// a debug build of the engine checks them: to a release build, arguments that
// are missing and have no default are read from memory that is not theirs.
func (obj Object) Call(method Method, args ...Variant) (result Variant, err Error) {
	gd_object_call(method.raw, obj.raw, args, &result, &err)
	return result, err
}

// SetRef makes the Ref<T> at ptr refer to obj, taking a reference to
// it and dropping the one it held. It is how a method or virtual that
// returns a RefCounted object writes its result: the engine's Ref has its
// own reference, and the caller keeps the one it had.
func (ptr MutablePointer) SetRef(obj Object) { gd_ref_set(ptr, obj.raw) }

// Callables.

// NewCallable returns a callable backed by impl. If owner is not 0 the
// callable is bound to that object, and is invalid once the object is gone.
func NewCallable(impl CallableImplementation, owner ObjectID) (result Callable) {
	gd_callable_new(callables.New(impl), uint64(owner), &result)
	return result
}

// Implementation returns the implementation of a callable made by
// [NewCallable], nil for any other callable.
func (c Callable) Implementation() CallableImplementation {
	return callables.Get(gd_callable_get_id(c.raw))
}

// Call calls the callable with the arguments, and returns what it returns.
// What is called can be Go code, a callable made with [NewCallable] say:
// nothing the engine reads or writes during the call is where that code
// could move it.
func (c Callable) Call(args ...Variant) (result Variant, err Error) {
	v := NewVariant(c)
	result, err = v.Call(callMethod(), args...)
	v.Free()
	return result, err
}

// callMethod is the name of a callable's method that calls it.
var callMethod = sync.OnceValue(func() StringName { return UTF8.DecodeName("call") })

// Extension classes.

// NewPropertyList returns an empty list with room for capacity entries.
func NewPropertyList(capacity int) PropertyList {
	return PropertyList{raw: gd_property_list_new(int64(capacity))}
}

// Push adds a property to the list. The list keeps the property's names
// and hint string without taking references: they must stay valid for as
// long as the list is in use.
func (list PropertyList) Push(p Property) {
	gd_property_list_push(list.raw, uint32(p.Type), p.Name.raw, p.ClassName.raw, p.Hint, p.HintString.raw, p.Usage, p.Meta)
}

// Free frees a list the caller still owns.
func (list PropertyList) Free() { gd_property_list_free(list.raw) }

// propertyInfo reads the property an info handle refers to (its Meta is not
// the engine's to give back).
func propertyInfo(info word) Property {
	return Property{
		Type:       variant.Type(gd_property_info_type(info)),
		Name:       StringName{raw: gd_property_info_name(info)},
		ClassName:  StringName{raw: gd_property_info_class_name(info)},
		Hint:       gd_property_info_hint(info),
		HintString: String{raw: gd_property_info_hint_string(info)},
		Usage:      gd_property_info_usage(info),
	}
}

// defaults holds the memory that each method list keeps its default
// arguments in, until the list is freed.
var defaults threadsafe.Map[word, []MutablePointer]

// MethodFlags say what kind of method a method is, or a virtual method is.
type MethodFlags uint32

const (
	MethodNormal          MethodFlags = 1   // an ordinary method
	MethodEditor          MethodFlags = 2   // only for the editor
	MethodConst           MethodFlags = 4   // does not change what it is called on
	MethodVirtual         MethodFlags = 8   // may be overridden
	MethodVararg          MethodFlags = 16  // takes any number of arguments
	MethodStatic          MethodFlags = 32  // is not called on an instance
	MethodVirtualRequired MethodFlags = 128 // has to be overridden
)

// NewMethodList returns an empty list with room for capacity entries.
func NewMethodList(capacity int) MethodList {
	return MethodList{raw: gd_method_list_new(int64(capacity))}
}

// Push adds a method to the list. result describes what it returns (the
// zero PropertyList for nothing) and args its arguments, the last of which
// default to the values given. The list keeps name, result and args without
// copying them: they must stay valid until the list is freed.
func (list MethodList) Push(name StringName, fn MethodImplementation, flags MethodFlags, result, args PropertyList, values ...Variant) {
	var handle token
	if id, ok := idOf(fn); ok {
		handle = id
	} else if fn != nil {
		entry := functions.New(fn)
		handle = tagged(entry)
		entries, _ := pushed.Lookup(list.raw)
		pushed.Insert(list.raw, append(entries, entry))
	}
	list.push(name, handle, flags, result, args, values)
}

// Free frees the list. The methods of a list that was not registered are
// let go of with it.
func (list MethodList) Free() {
	gd_method_list_free(list.raw)
	if kept, ok := defaults.Lookup(list.raw); ok {
		for _, memory := range kept {
			memory.Free()
		}
		defaults.Remove(list.raw)
	}
	if entries, ok := pushed.Lookup(list.raw); ok {
		for _, entry := range entries {
			functions.Del(entry)
		}
		pushed.Remove(list.raw)
	}
}

// RegisterClass registers an extension class under a name, and returns
// the Class, which the caller owns.
func RegisterClass(name string, class ClassImplementation) Class {
	sname := UTF8.DecodeName(name)
	id, ok := idOf(class)
	if !ok {
		entry := classes.New(class)
		id = tagged(entry)
		registrations.Insert(sname.raw, &registration{class: entry})
	}
	gd_class_register(sname.raw, StringName(class.Parent()).raw, id,
		class.IsVirtual(), class.IsAbstract(), class.IsExposed(), class.IsRuntime(), class.Icon().raw)
	return Class(sname)
}

// Unregister removes an extension class. Classes that inherit it must be
// removed first.
func (class Class) Unregister() {
	name := StringName(class).raw
	gd_class_unregister(name)
	// The engine is done with the class, and so with what the tables kept
	// for it: the implementation, its methods and its virtuals.
	reg, ok := registrations.Lookup(name)
	if !ok {
		return
	}
	registrations.Remove(name)
	for _, entry := range reg.functions {
		functions.Del(entry)
	}
	id := tagged(reg.class)
	var overridden []virtualKey
	for key := range virtuals.Iter() {
		if key.class == id {
			overridden = append(overridden, key)
		}
	}
	for _, key := range overridden {
		if handle, _ := virtuals.Lookup(key); handle != 0 {
			functions.Del(untagged(handle))
		}
		virtuals.Remove(key)
	}
	classes.Del(reg.class)
}

// RegisterMethods registers every method in the list.
func (class Class) RegisterMethods(methods MethodList) {
	gd_class_register_methods(StringName(class).raw, methods.raw)
	if entries, ok := pushed.Lookup(methods.raw); ok {
		pushed.Remove(methods.raw)
		if reg, ok := registrations.Lookup(StringName(class).raw); ok {
			reg.functions = append(reg.functions, entries...)
		}
	}
}

// RegisterVirtual declares a virtual method that scripts and classes
// inheriting this one may override.
func (class Class) RegisterVirtual(method StringName, flags MethodFlags, result, args PropertyList) {
	gd_class_register_virtual(StringName(class).raw, method.raw, uint32(flags), result.raw, args.raw)
}

// RegisterConstant registers an integer constant, which belongs to the
// named enum unless enum is empty (the zero StringName). bitfield marks the
// enum as a set of flags.
func (class Class) RegisterConstant(enum, name StringName, value int64, bitfield bool) {
	gd_class_register_constant(StringName(class).raw, enum.raw, name.raw, value, bitfield)
}

// RegisterProperty registers a property. setter and getter name
// registered methods (the zero StringName for none).
func (class Class) RegisterProperty(property Property, setter, getter StringName) {
	list := NewPropertyList(1)
	list.Push(property)
	gd_class_register_property(StringName(class).raw, list.raw, setter.raw, getter.raw)
	list.Free()
}

// RegisterPropertyIndexed is RegisterProperty for a setter and getter
// shared by several properties, which take index as their first argument.
func (class Class) RegisterPropertyIndexed(property Property, setter, getter StringName, index int) {
	list := NewPropertyList(1)
	list.Push(property)
	gd_class_register_property_indexed(StringName(class).raw, list.raw, setter.raw, getter.raw, int64(index))
	list.Free()
}

// RegisterPropertyGroup starts a group in the inspector. The properties
// registered after it whose names begin with prefix are in it. Both stay
// the caller's.
func (class Class) RegisterPropertyGroup(group, prefix String) {
	gd_class_register_property_group(StringName(class).raw, group.raw, prefix.raw)
}

// RegisterPropertySubgroup starts a subgroup of the current group.
func (class Class) RegisterPropertySubgroup(subgroup, prefix String) {
	gd_class_register_property_subgroup(StringName(class).raw, subgroup.raw, prefix.raw)
}

// RegisterSignal registers a signal with one argument per entry of args.
func (class Class) RegisterSignal(signal StringName, args PropertyList) {
	gd_class_register_signal(StringName(class).raw, signal.raw, args.raw)
}

// SetInstance makes the object an instance of an extension class: the
// engine then reports on it through the instance.
func (obj Object) SetInstance(class Class, instance InstanceImplementation) {
	if id, ok := idOf(instance); ok {
		gd_object_set_instance_id(obj.raw, StringName(class).raw, id)
		return
	}
	gd_object_set_instance(obj.raw, StringName(class).raw, tagged(instances.New(instance)))
}

// SetAssociation associates the object with what the extension keeps for
// it. With nil, the object's association ends, after its Removed is called.
func (obj Object) SetAssociation(association ObjectAssociation) {
	if association == nil {
		gd_object_dissociate(obj.raw)
		return
	}
	gd_object_associate(obj.raw, associations.New(association))
}

// Association returns what the object is associated with, nil if nothing.
// With create, an object without an association is given the one that
// [ExtensionImplementation.NewAssociation] returns for it.
func (obj Object) Association(create bool) ObjectAssociation {
	return associations.Get(gd_object_association(obj.raw, create))
}

// Extension scripts.

// NewScriptInstance returns a script instance backed by impl, to be
// attached with [Object.SetScriptInstance].
func NewScriptInstance(impl ScriptImplementation) ScriptInstance {
	return ScriptInstance{raw: gd_script_instance_new(tagged(instances.New(impl)))}
}

// NewPlaceholder returns one of the engine's own placeholder instances for
// a script, which only stores property values.
func NewPlaceholder(language, script, owner Object) ScriptInstance {
	return ScriptInstance{raw: gd_script_placeholder_new(language.raw, script.raw, owner.raw)}
}

// UpdatePlaceholder tells a placeholder what properties the script has (an
// array of property dictionaries) and their default values.
func (instance ScriptInstance) UpdatePlaceholder(properties Array, values Dictionary) {
	gd_script_placeholder_update(instance.raw, properties.raw, values.raw)
}

// SetScriptInstance attaches a script instance to the object, replacing
// the one it had.
func (obj Object) SetScriptInstance(instance ScriptInstance) {
	gd_object_set_script_instance(obj.raw, instance.raw)
}

// ScriptImplementation returns the implementation of the instance that a
// script of the given language attached to the object, nil if there is none.
func (obj Object) ScriptImplementation(language Object) ScriptImplementation {
	script, _ := instances.Get(untagged(gd_object_get_script_instance(obj.raw, language.raw))).(ScriptImplementation)
	return script
}

// HasScriptMethod reports whether the object's script defines the method.
func (obj Object) HasScriptMethod(method StringName) bool {
	return gd_object_has_script_method(obj.raw, method.raw)
}

// CallScriptMethod calls a method that the object's script defines.
func (obj Object) CallScriptMethod(method StringName, args ...Variant) (result Variant, err Error) {
	gd_object_call_script_method(obj.raw, method.raw, args, &result, &err)
	return result, err
}

// Editor.

// These are exported from graphics.gd/classdb/Editor, whose extra.go links
// to them.

// editorAddDocumentation loads class documentation: the XML that the
// editor's --doctool writes.
func editorAddDocumentation(xml string) { gd_editor_add_documentation(xml) }

// editorAddPlugin adds the named EditorPlugin class to the editor.
func editorAddPlugin(class Class) { gd_editor_add_plugin(StringName(class).raw) }

// editorRemovePlugin removes it again.
func editorRemovePlugin(class Class) { gd_editor_remove_plugin(StringName(class).raw) }

// What is about one class each is exported from that class's package
// (graphics.gd/classdb/FileAccess and so on), whose extra.go links to the
// function here. Each takes an object as the engine's address for it.

func fileAccessWrite(file uintptr, buf []byte) { gd_file_access_write(word(file), buf) }
func fileAccessRead(file uintptr, buf []byte) int {
	return int(gd_file_access_read(word(file), buf))
}
func imageByte(image uintptr, offset int) byte { return gd_image_byte(word(image), int64(offset)) }
func imageData(image uintptr) uintptr          { return addressOf(gd_image_data(word(image))) }
func imageEdit(image uintptr) uintptr          { return addressOf(gd_image_edit(word(image))) }
func xmlParserLoad(parser uintptr, buf unsafe.Pointer, size int) int {
	return int(gd_xml_parser_load(word(parser), buf, size))
}
func workerThreadPoolAddTask(pool uintptr, fn func(), highPriority bool, description uintptr) {
	t := &task{single: fn}
	t.left.Store(1)
	gd_worker_thread_pool_add_task(word(pool), tasks.New(t), highPriority, word(description))
}
func workerThreadPoolAddGroupTask(pool uintptr, fn func(index int), elements, threads int, highPriority bool, description uintptr) {
	if elements <= 0 {
		return
	}
	t := &task{group: fn}
	t.left.Store(int32(elements))
	gd_worker_thread_pool_add_group_task(word(pool), tasks.New(t), int32(elements), int32(threads), highPriority, word(description))
}

// task is a function queued on a worker thread pool, and how many more
// times it is still to run.
type task struct {
	single func()
	group  func(index int)
	left   atomic.Int32
}

// ExtensionImplementation is implemented by the program, to be called by the engine: see
// [Init]. It is gd.h's callbacks, but for those of the values that
// are given to the engine one at a time ([NewCallable], [Object.SetInstance]
// and the like).
type ExtensionImplementation interface {
	// EngineInit is called as the engine reaches each level of its
	// start-up.
	EngineInit(level InitializationLevel)
	// EngineExit is called as the engine leaves each level.
	EngineExit(level InitializationLevel)
	// FirstFrame is called once, before the first frame.
	FirstFrame()
	// EveryFrame is called once a frame, after the scene has processed.
	EveryFrame()
	// FinalFrame is called once, after the last frame.
	FinalFrame()

	// NewAssociation supplies an association for an object that has none,
	// when [Object.Association] is asked to create one: nil for none.
	NewAssociation(obj Object) ObjectAssociation
	// EditorClassesUsed appends the names of the engine classes the program
	// uses to a packed array of strings, which the editor asks for when it
	// works out what an export can leave out.
	EditorClassesUsed(classes *PackedArray[String])
}

// extensionByID is what an [ExtensionImplementation] may have as well, to be called for
// the classes, instances and functions that have ids of their own.
//
// [RegisterClass] and its companions keep a table of what the engine holds
// and hand the engine an entry's number. A value with an ID method is not
// kept: the engine is given what ID returns, which is what gd.h passes (the
// address of a pinned value, say, that can be found again without a
// lookup), and hands it back to these methods of the extension, the value's
// own being left alone. An id must be even, and not zero: that is how it is
// told apart from the entries of the tables.
type extensionByID interface {
	// ClassCreate returns a new instance of the class: see
	// [ClassImplementation].
	ClassCreate(class uintptr, notifyPostInitialize bool) Object
	// ClassRecreate returns the id of an instance for an object that
	// already exists, 0 if that is not supported.
	ClassRecreate(class uintptr, obj Object) uintptr
	// ClassVirtual returns the id of the function that overrides the named
	// virtual method, 0 if the class does not override it. The engine may
	// ask more than once.
	ClassVirtual(class uintptr, name StringName, hash uint32) uintptr

	// The following are as the methods of [InstanceImplementation].
	InstanceSet(instance uintptr, property StringName, value Variant) bool
	InstanceGet(instance uintptr, property StringName) (Variant, bool)
	InstancePropertyList(instance uintptr) PropertyList
	InstanceHasDefault(instance uintptr, property StringName) bool
	InstanceGetDefault(instance uintptr, property StringName) (Variant, bool)
	InstanceValidateProperty(instance uintptr, property *Property) bool
	InstanceNotification(instance uintptr, what int32, reversed bool)
	InstanceString(instance uintptr) String
	InstanceReference(instance uintptr, increment bool)
	// InstanceFree is called when the engine is done with the instance.
	InstanceFree(instance uintptr)

	// VirtualCall calls a function that ClassVirtual returned, with one
	// pointer per argument and a place for the result.
	VirtualCall(instance, function uintptr, args PointerTo[Pointer], result MutablePointer)
	// PointerCall calls a method the same way.
	PointerCall(instance, function uintptr, args PointerTo[Pointer], result MutablePointer)
	// DynamicCall calls a method with variants that have not been checked.
	// The result is handed to the engine.
	DynamicCall(instance, function uintptr, args Variants) (Variant, Error)
}

// identified is what a value has that the engine knows by an id of its own.
type identified interface{ ID() uintptr }

var (
	extension ExtensionImplementation
	ids       extensionByID // extension, if it answers by id
)

// setExtension sets what the engine calls, for [Init].
func setExtension(impl ExtensionImplementation) {
	extension = impl
	ids, _ = impl.(extensionByID)
}

// currentExtension returns what [Init] was given. graphics.gd/internal
// links to it.
func currentExtension() ExtensionImplementation { return extension }

// byID reports whether id is one of the extension's own.
func byID(id token) bool { return id&1 == 0 && ids != nil }

// The entries of the tables are given to the engine as odd numbers.
func tagged(handle token) token { return handle<<1 | 1 }
func untagged(id token) token   { return id >> 1 }

// idOf returns the id of a value that has one (see extensionByID).
func idOf(value any) (token, bool) {
	if ids == nil {
		return 0, false
	}
	known, ok := value.(identified)
	if !ok {
		return 0, false
	}
	return token(known.ID()), true
}

// instanceID returns the id of the object's instance, 0 if it has none of
// its own. It is linked to by classdb and by the reload host.
func instanceID(obj uintptr) uintptr { return uintptr(gd_object_association(word(obj), false)) }

// Info returns the last property that was pushed to the list.
func (list PropertyList) Info() Property { return propertyInfo(list.raw) }

func (list MethodList) push(name StringName, function token, flags MethodFlags, result, args PropertyList, values []Variant) {
	var memory MutablePointer
	if len(values) > 0 {
		size := unsafe.Sizeof(Variant{}) * uintptr(len(values))
		memory = Allocation(size)
		memory.write(unsafe.Pointer(unsafe.SliceData(values)), size)
		kept, _ := defaults.Lookup(list.raw)
		defaults.Insert(list.raw, append(kept, memory))
	}
	gd_method_list_push(list.raw, name.raw, function, uint32(flags), result.raw, args.raw, int64(len(values)), Pointer(memory))
}

// The functions of a builtin type that is only known as the program runs.
// Nothing about them is checked: the caller says where self, the arguments
// and the result are, and how they are laid out.

// DynamicConstructor is a [Constructor] of a type found by its
// [variant.Type].
type DynamicConstructor struct {
	_   [0]distinct[DynamicConstructor]
	raw word
}

// DynamicConstructor returns the nth constructor of the type, in the
// order of the engine's API description.
func (t Type) DynamicConstructor(n int) DynamicConstructor {
	return DynamicConstructor{raw: gd_builtin_constructor_find(uint32(t.vtype), int64(n))}
}

// CallShaped constructs a value where result points from the arguments at args,
// packed as shape says. An array, a dictionary or a callable is to be
// constructed on the heap, as Go code can run before it is written.
func (fn DynamicConstructor) CallShaped(shape Shape, args, result unsafe.Pointer) {
	gd_builtin_construct(fn.raw, shape, noescape(args), noescape(result))
}

// DynamicMethod is a [BuiltinMethod] of a type found by its [variant.Type].
type DynamicMethod struct {
	_   [0]distinct[DynamicMethod]
	raw word
}

// MethodByName returns a method of the type. The hash is the one the
// engine's API description gives for it.
func (t Type) MethodByName(name StringName, hash int64) DynamicMethod {
	return DynamicMethod{raw: gd_builtin_method_find(uint32(t.vtype), name.raw, hash)}
}

// CallShaped calls the method on the value at self, which it may modify in
// place, with the arguments at args packed as shape says (whose first
// argument is self's own shape). The result is written to result, which is to
// be on the heap for a method that can run Go code.
func (fn DynamicMethod) CallShaped(self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	gd_builtin_call(fn.raw, self, shape, args, result)
}
