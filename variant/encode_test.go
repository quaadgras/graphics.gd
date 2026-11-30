package variant_test

import (
	"reflect"
	"testing"

	"graphics.gd/variant"
	"graphics.gd/variant/Basis"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Path"
	"graphics.gd/variant/RID"
	"graphics.gd/variant/Rect2i"
	"graphics.gd/variant/String"
	"graphics.gd/variant/Transform3D"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector2i"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector4"
)

// TestMarshal encodes values and decodes them again. That the encoding is
// the engine's is checked against the engine, in graphics.gd/internal.
func TestMarshal(t *testing.T) {
	basis := Basis.XYZ{X: Vector3.XYZ{X: 1, Y: 2, Z: 3}, Y: Vector3.XYZ{X: 4, Y: 5, Z: 6}, Z: Vector3.XYZ{X: 7, Y: 8, Z: 9}}
	for _, value := range []any{
		nil, true, false,
		int64(42), int64(-1), int64(1) << 40,
		float64(1.5), float64(0.1),
		"", "héllo", "four",
		Vector2.XY{X: 1, Y: 2}, Vector2i.XY{X: -3, Y: 4},
		Rect2i.PositionSize{Position: Vector2i.XY{X: 1, Y: 2}, Size: Vector2i.XY{X: 3, Y: 4}},
		Vector3.XYZ{X: 1, Y: 2, Z: 3}, Vector4.XYZW{X: 1, Y: 2, Z: 3, W: 4},
		basis, Transform3D.BasisOrigin{Basis: basis, Origin: Vector3.XYZ{X: 10, Y: 11, Z: 12}},
		Color.RGBA{R: 0.25, G: 0.5, B: 0.75, A: 1},
		RID.Any(1234567890123),
		[]any{int64(1), "two", Vector2.XY{X: 3, Y: 4}, []any{nil}},
		map[any]any{"a": int64(1), int64(2): []any{"b"}},
		[]byte{1, 2, 3}, []byte{}, []int32{1, -2}, []int64{1 << 40}, []float32{1.5}, []float64{0.1},
		[]string{"a", "bcd", ""},
		[]Vector2.XY{{X: 1, Y: 2}, {X: 3, Y: 4}}, []Vector3.XYZ{{X: 1, Y: 2, Z: 3}},
		[]Color.RGBA{{R: 1, G: 0.5, B: 0, A: 1}}, []Vector4.XYZW{{X: 1, Y: 2, Z: 3, W: 4}},
	} {
		data, err := variant.Marshal(value)
		if err != nil {
			t.Fatalf("Marshal(%#v): %v", value, err)
		}
		if len(data)%4 != 0 {
			t.Fatalf("Marshal(%#v) is %d bytes, not a multiple of four", value, len(data))
		}
		size, err := variant.UnmarshalSize(data)
		if err != nil || int(size) != len(data) {
			t.Fatalf("UnmarshalSize of %#v = %d, %v, of %d bytes", value, size, err, len(data))
		}
		got, err := variant.UnmarshalAny(data)
		if err != nil {
			t.Fatalf("UnmarshalAny of %#v: %v", value, err)
		}
		if !reflect.DeepEqual(got, value) {
			t.Fatalf("%#v came back as %#v", value, got)
		}
		// Whatever is cut short is an error, not a panic.
		for cut := range len(data) {
			if _, err := variant.UnmarshalAny(data[:cut]); err == nil && cut < len(data) && value != nil {
				t.Fatalf("%#v decoded from %d of its %d bytes", value, cut, len(data))
			}
		}
	}
	// Integers and floats are narrowed where nothing is lost.
	for value, size := range map[any]int{int8(1): 8, int64(1): 8, int64(1) << 40: 12, float64(1.5): 8, float64(0.1): 12, float32(0.1): 8} {
		if data, _ := variant.Marshal(value); len(data) != size {
			t.Fatalf("%T(%v) took %d bytes, not %d", value, value, len(data), size)
		}
	}
	for path, want := range map[string]string{"/root/Main:position:x": "/root/Main:position:x", "a/b": "a/b", "": ""} {
		data, err := variant.Marshal(Path.ToNode(String.New(path)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := variant.UnmarshalAny(data)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := got.(Path.ToNode); !ok || got.String() != want {
			t.Fatalf("node path %q came back as %#v", path, got)
		}
	}
	data, _ := variant.Marshal(String.Name(String.New("name")))
	if got, _ := variant.UnmarshalAny(data); got.(String.Name).String() != "name" {
		t.Fatalf("a name came back as %#v", got)
	}
}
