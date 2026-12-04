//go:build !generate && !cpp

package gd_test

import (
	"testing"

	"graphics.gd/classdb/Image"
	gd "graphics.gd/internal"
	"graphics.gd/variant/Object"
)

// TestMainTemporaryInOffMainSlot has the main thread make variants in slots
// that a goroutine's variants were in a moment before: they are temporaries
// of the frame, and must be freed as the main thread's are, a frame or two
// later. The slots used to keep the time the goroutine's variants were made
// at, so that each variant made in one was kept as if it were the goroutine's
// for up to a second, and the image each held a reference to with it (what
// Object.Call, which calls through a variant of the object, did to a
// RefCounted object after a suite of tests that used goroutines).
func TestMainTemporaryInOffMainSlot(t *testing.T) {
	const n = 8
	var image Image.Instance
	var before int
	runOnMain(t, func(t testing.TB) {
		image = Object.Leak(Image.CreateEmpty(2, 2, false, Image.FormatRgba8)) // kept across frames
		before = gd.RefCounted(image.AsObject()[0]).GetReferenceCount()
		done := make(chan struct{})
		go func() { // off the main thread: the variants are born in the nursery.
			defer close(done)
			var variants [n]gd.Variant
			for i := range variants {
				variants[i] = gd.NewVariant(int64(i))
			}
			for _, variant := range variants {
				variant.Free() // their slots are free again, and made again first.
			}
		}()
		<-done
		for range n {
			_ = gd.NewVariant(image.AsObject()[0])
		}
		if made := gd.RefCounted(image.AsObject()[0]).GetReferenceCount(); made != before+n {
			t.Fatalf("the image has %d references with the variants, where it had %d", made, before)
		}
	})
	var after int
	for range 20 {
		runOnMain(t, func(t testing.TB) {
			after = gd.RefCounted(image.AsObject()[0]).GetReferenceCount()
		})
		if after == before {
			break
		}
	}
	runOnMain(t, func(t testing.TB) {
		defer Object.Free(image)
		if after != before {
			t.Fatalf("the image has %d references 20 frames later, where it had %d", after, before)
		}
	})
}
