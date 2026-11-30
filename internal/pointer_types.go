package gd

import (
	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
)

// All pointer types from the engine need to be defined here.
// Each pointer of a given shape (number of uintptrs) must implement
// a Free method and have a unique [pointers.Type] array size, this
// is required for the pointers garbage collector to call the correct
// Free method.

type RefCounted gdreference.Object

type enginePointer = EnginePointer
type VariantPointers = [3]uint64

type Variant pointers.Type[Variant, gdunsafe.Variant]
type Signal pointers.Type[Signal, gdunsafe.Signal]
type Callable pointers.Type[Callable, gdunsafe.Callable]

type Dictionary pointers.Type[Dictionary, gdunsafe.Dictionary]
type Array pointers.Type[Array, gdunsafe.Array]
type String pointers.Type[String, gdunsafe.String]
type StringName pointers.Type[StringName, gdunsafe.StringName]
type NodePath pointers.Type[NodePath, gdunsafe.NodePath]

type PackedByteArray pointers.Type[PackedByteArray, gdunsafe.PackedArray[byte]]
type PackedInt32Array pointers.Type[PackedInt32Array, gdunsafe.PackedArray[int32]]
type PackedInt64Array pointers.Type[PackedInt64Array, gdunsafe.PackedArray[int64]]
type PackedFloat32Array pointers.Type[PackedFloat32Array, gdunsafe.PackedArray[float32]]
type PackedFloat64Array pointers.Type[PackedFloat64Array, gdunsafe.PackedArray[float64]]
type PackedStringArray pointers.Type[PackedStringArray, gdunsafe.PackedArray[gdunsafe.String]]
type PackedVector2Array pointers.Type[PackedVector2Array, gdunsafe.PackedArray[Vector2]]
type PackedVector3Array pointers.Type[PackedVector3Array, gdunsafe.PackedArray[Vector3]]
type PackedVector4Array pointers.Type[PackedVector4Array, gdunsafe.PackedArray[Vector4]]
type PackedColorArray pointers.Type[PackedColorArray, gdunsafe.PackedArray[Color]]
