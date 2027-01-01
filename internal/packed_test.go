package gd_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	gd "graphics.gd/internal"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Packed"
	"graphics.gd/variant/Vector2"
)

func TestPacked(t *testing.T) {
	var array = gd.NewPackedInt32Array()
	array.Resize(2)
	if array.Size() != 2 {
		t.Fatal("packed array failed to resize")
	}
	array.SetIndex(0, 1)
	if array.Index(0) != 1 {
		t.Fatal("bad")
	}

	var sliced = gd.NewPackedInt64Slice([]int64{1, 2, 3})
	if sliced.Index(0) != 1 {
		t.Fatal("bad")
	}
}

// An empty packed array has no engine buffer, so its unsafe pointer is
// null: converting an empty Go slice into one (every omitted packed
// argument, like DrawPolygon's uvs) and reading an empty one back must
// both be no-ops rather than nil dereferences. This only bit the wasm
// builds (the web export and the hot-reload guest), where the copy goes
// through host memory accessors instead of a plain copy.
func TestPackedEmpty(t *testing.T) {
	var points = gd.InternalPacked[gd.PackedVector2Array, gd.Vector2](Packed.New[Vector2.XY]())
	if points.Size() != 0 {
		t.Fatal("empty packed array should stay empty")
	}
	if got := points.AsSlice(); len(got) != 0 {
		t.Fatal("empty packed array should read back empty")
	}
	var empty = gd.NewPackedVector2Slice(nil)
	if empty.Size() != 0 || len(empty.AsSlice()) != 0 {
		t.Fatal("empty packed slice should stay empty")
	}
	var bytes = gd.NewPackedByteSlice(nil)
	if bytes.Size() != 0 || len(bytes.Bytes()) != 0 {
		t.Fatal("empty packed byte slice should stay empty")
	}
	// A refilled array still copies in bulk after the empty round trip.
	var filled = gd.InternalPacked[gd.PackedVector2Array, gd.Vector2](Packed.New(Vector2.XY{X: 1, Y: 2}, Vector2.XY{X: 3, Y: 4}))
	if got := filled.AsSlice(); len(got) != 2 || got[1] != (gd.Vector2{X: 3, Y: 4}) {
		t.Fatal("packed array bulk copy lost data", got)
	}
}

// TestPackedSlice checks that what Go gets of a packed array is all of it, for each of
// the ways there are to ask for that, and a copy: of none of these may a write end up
// in the engine's array, or the other way around.
func TestPackedSlice(t *testing.T) {
	want := make([]byte, 16<<20)
	for i := range want {
		want[i] = byte(i * i >> 3)
	}
	packed := gd.NewPackedByteSlice(want)
	boxed := gd.NewVariant(packed).Interface().(Packed.Bytes)
	began := time.Now()
	for name, got := range map[string][]byte{
		"Bytes": packed.Bytes(),
		"Slice": boxed.Bytes(),
	} {
		if !bytes.Equal(got, want) {
			t.Errorf("%s: %d bytes that aren't what the array was made of", name, len(got))
		}
		got[5]++
		if packed.Index(5) != want[5] || boxed.Index(5) != want[5] {
			t.Errorf("%s isn't a copy", name)
		}
	}
	// This was 2 s on a fast computer when each byte was asked for by itself.
	if took := time.Since(began); took > 500*time.Millisecond {
		t.Errorf("it takes %v to copy 16 MB twice", took)
	}
	points := []gd.Vector3{{X: 1}, {Y: 2}, {Z: 3}}
	through := Packed.Array[gd.Vector3](Array.Through(gd.WrapPacked[gd.PackedVector3Array, gd.Vector3](gd.NewPackedVector3Slice(points))))
	if got := Array.Contains[gd.Vector3](through).Slice(); !slices.Equal(got, points) {
		t.Errorf("%v instead of %v", got, points)
	}
	none := Packed.Array[gd.Vector3](Array.Through(gd.WrapPacked[gd.PackedVector3Array, gd.Vector3](gd.NewPackedVector3Array())))
	if got := Array.Contains[gd.Vector3](none).Slice(); len(got) != 0 {
		t.Errorf("%v of an empty array", got)
	}
}
