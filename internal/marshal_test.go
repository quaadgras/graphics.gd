package gd_test

import (
	"bytes"
	"reflect"
	"testing"
	"unsafe"

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Plane"
	"graphics.gd/variant/Projection"
	"graphics.gd/variant/Quaternion"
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

// TestMarshalAsTheEngine checks variant.Marshal and variant.UnmarshalAny
// against the engine's var_to_bytes and bytes_to_var: the bytes are to be
// the same, and each is to decode what the other encoded.
func TestMarshalAsTheEngine(t *testing.T) {
	name := func(s string) gdunsafe.StringName { return gdunsafe.UTF8.DecodeName(s) }
	varToBytes := gdunsafe.UtilityByName(name("var_to_bytes"), 2947269930)
	bytesToVar := gdunsafe.UtilityByName(name("bytes_to_var"), 4249819452)
	size := name("size")

	// engineBytes is var_to_bytes(v).
	engineBytes := func(v gdunsafe.Variant) []byte {
		var array gdunsafe.PackedArray[byte]
		varToBytes.CallShaped(gdunsafe.ShapePackedArray.With(gdunsafe.ShapeVariant), unsafe.Pointer(&v), unsafe.Pointer(&array))
		defer gdunsafe.Free(array)
		holder := gdunsafe.NewVariant(array)
		defer holder.Free()
		length, _ := holder.Call(size)
		buf := make([]byte, length.To[int64]())
		if len(buf) > 0 {
			ptr := gdunsafe.Pointer(array.Pointer(0))
			ptr.Read(buf)
		}
		return buf
	}
	// engineValue is bytes_to_var(data), which the caller frees.
	engineValue := func(data []byte) gdunsafe.Variant {
		holder := pointers.Get(gd.NewVariant(data))
		array := holder.To[gdunsafe.PackedArray[byte]]()
		defer gdunsafe.Free(array)
		var result gdunsafe.Variant
		bytesToVar.CallShaped(gdunsafe.ShapeVariant.With(gdunsafe.ShapePackedArray), unsafe.Pointer(&array), unsafe.Pointer(&result))
		return result
	}

	basis := Basis.XYZ{X: Vector3.XYZ{X: 1, Y: 2, Z: 3}, Y: Vector3.XYZ{X: 4, Y: 5, Z: 6}, Z: Vector3.XYZ{X: 7, Y: 8, Z: 9}}
	for _, value := range []any{
		true, false,
		int64(42), int64(-1), int64(1) << 40,
		float64(1.5), float64(0.1),
		"", "héllo", "four",
		Vector2.XY{X: 1, Y: 2}, Vector2i.XY{X: -3, Y: 4},
		Rect2.PositionSize{Position: Vector2.XY{X: 1, Y: 2}, Size: Vector2.XY{X: 3, Y: 4}},
		Rect2i.PositionSize{Position: Vector2i.XY{X: 1, Y: 2}, Size: Vector2i.XY{X: 3, Y: 4}},
		Vector3.XYZ{X: 1, Y: 2, Z: 3}, Vector3i.XYZ{X: 1, Y: -2, Z: 3},
		Transform2D.OriginXY{X: Vector2.XY{X: 1, Y: 2}, Y: Vector2.XY{X: 3, Y: 4}, Origin: Vector2.XY{X: 5, Y: 6}},
		Vector4.XYZW{X: 1, Y: 2, Z: 3, W: 4}, Vector4i.XYZW{X: 1, Y: 2, Z: 3, W: -4},
		Plane.NormalD{Normal: Vector3.XYZ{X: 0, Y: 1, Z: 0}, D: 2},
		Quaternion.IJKX{I: 0.5, J: 0.5, K: 0.5, X: 0.5},
		basis, Transform3D.BasisOrigin{Basis: basis, Origin: Vector3.XYZ{X: 10, Y: 11, Z: 12}},
		Projection.XYZW{X: Vector4.XYZW{X: 1, Y: 2, Z: 3, W: 4}, Y: Vector4.XYZW{X: 5, Y: 6, Z: 7, W: 8}, Z: Vector4.XYZW{X: 9, Y: 10, Z: 11, W: 12}, W: Vector4.XYZW{X: 13, Y: 14, Z: 15, W: 16}},
		Color.RGBA{R: 0.25, G: 0.5, B: 0.75, A: 1},
		[]any{int64(1), "two", Vector2.XY{X: 3, Y: 4}, []any{float64(0.1)}},
		map[any]any{"a": int64(1)},
		[]byte{1, 2, 3}, []int32{1, -2}, []int64{1 << 40}, []float32{1.5}, []float64{0.1},
		[]string{"a", "bcd", ""},
		[]Vector2.XY{{X: 1, Y: 2}, {X: 3, Y: 4}}, []Vector3.XYZ{{X: 1, Y: 2, Z: 3}},
		[]Color.RGBA{{R: 1, G: 0.5, B: 0, A: 1}}, []Vector4.XYZW{{X: 1, Y: 2, Z: 3, W: 4}},
	} {
		held := pointers.Get(gd.NewVariant(value))
		want := engineBytes(held)
		got, err := variant.Marshal(value)
		if err != nil {
			t.Fatalf("Marshal(%#v): %v", value, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Marshal(%#v)\n   is %x\nengine %x", value, got, want)
		}
		decoded, err := variant.UnmarshalAny(want)
		if err != nil {
			t.Fatalf("UnmarshalAny of the engine's %#v: %v", value, err)
		}
		if !reflect.DeepEqual(decoded, value) {
			t.Fatalf("the engine's %#v decoded as %#v", value, decoded)
		}
		back := engineValue(got)
		if back.Type() != held.Type() || !back.HashCompare(held) {
			t.Fatalf("the engine decoded %#v as %s", value, back.String())
		}
		back.Free()
	}
}
