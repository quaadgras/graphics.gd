//go:build !generate

package gd_test

import (
	"sync"
	"testing"

	"graphics.gd/classdb"
	gd "graphics.gd/internal"
	"graphics.gd/classdb/Image"
	"graphics.gd/classdb/Texture2D"
	"graphics.gd/variant/Object"
)

// TestingImageTexture is a Texture2D made in Go whose image is one that Go
// keeps elsewhere.
type TestingImageTexture struct {
	Texture2D.Extension[TestingImageTexture]
}

var testingImage Image.Instance

func (tex *TestingImageTexture) GetImage() Image.Instance { return testingImage }

var registerImageTexture sync.Once

// referenceCount asks the engine how many references the object has, by
// a call that makes none of its own.
func referenceCount(image Image.Instance) int {
	return gd.RefCounted(image.AsObject()[0]).GetReferenceCount()
}

// TestRefCountedResult has the engine call a Go virtual whose result is a
// Ref<T> (Texture2D._get_image) for an image Go keeps: the engine's Ref takes
// its own reference, as godot-cpp's does, so the image's count goes up for
// the result and back down when the engine lets go, while Go's reference is
// left alone.
func TestRefCountedResult(t *testing.T) {
	registerImageTexture.Do(func() { classdb.Register[TestingImageTexture]() })
	var image Image.Instance
	var before int
	runOnMain(t, func(t testing.TB) {
		image = Object.Leak(Image.CreateEmpty(2, 2, false, Image.FormatRgba8)) // kept across frames
		testingImage = image
		tex := new(TestingImageTexture)
		before = referenceCount(image)
		for range 3 {
			got := tex.AsTexture2D().GetImage()
			if Object.Instance(got.AsObject()).ID() != Object.Instance(image.AsObject()).ID() {
				t.Fatal("get_image returned another image")
			}
		}
		if after := referenceCount(image); after < before {
			t.Fatalf("the image lost references to the results: %d, then %d", before, after)
		}
		if image.GetWidth() != 2 {
			t.Fatal("the image Go keeps is no longer usable")
		}
	})
	// Go lets go of the results as it collects them, which takes a frame or
	// more: wait for the count to come back to what it was.
	var after int
	for range 20 {
		runOnMain(t, func(t testing.TB) {
			collectGarbage()
			after = referenceCount(image)
		})
		if after == before {
			break
		}
	}
	runOnMain(t, func(t testing.TB) {
		if after != before {
			t.Fatalf("the image has %d references, where it had %d", after, before)
		}
		if image.GetWidth() != 2 {
			t.Fatal("the image Go keeps is no longer usable")
		}
		Object.Free(image)
	})
}
