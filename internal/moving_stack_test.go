//go:build !generate && cgo && !wasm

package gd_test

import (
	"testing"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	"graphics.gd/classdb/Resource"
	"graphics.gd/internal/gdreference"
)

func init() { classdb.Register[countedResource]() }

type countedResource struct {
	Resource.Extension[countedResource]
}

// The engine counts the reference that a variant has to an object, which for
// one of a class of the project's is a call to Go, before it writes the
// variant: where it is written cannot be on the stack, which that call can
// move. At some of these depths the call is what has the stack grow.
func TestVariantOfObjectAsTheStackMoves(t *testing.T) {
	var made []*countedResource
	bad := 0
	runOnMain(t, func(t testing.TB) {
		for range 400 {
			made = append(made, new(countedResource))
			_ = made[len(made)-1].AsObject()
		}
		for i, resource := range made {
			raw := gdreference.GetObject(resource.AsObject()[0])
			if variantAtDepth(i, raw) != raw.ID() {
				bad++
			}
		}
	})
	if bad > 0 {
		t.Fatalf("%d of %d variants do not hold the object they were made of", bad, len(made))
	}
}

//go:noinline
func variantAtDepth(depth int, raw gdunsafe.Object) gdunsafe.ObjectID {
	var frame [64]byte
	if depth > 0 {
		frame[depth%64] = byte(depth)
		id := variantAtDepth(depth-1, raw)
		if frame[depth%64] != byte(depth) {
			panic("the stack was written to")
		}
		return id
	}
	v := gdunsafe.NewVariant(raw)
	defer v.Free()
	return v.ObjectID()
}
