//go:build !generate && !cpp

package gd_test

import (
	"fmt"
	"testing"

	"graphics.gd/classdb/Node"
	"graphics.gd/internal/ring"
	"graphics.gd/variant/Object"
)

// TestRingBatches checks that calls with no result made in a frame are held
// back in the ring and made together, in order, before a call with a
// result: on the web as well as natively.
func TestRingBatches(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		node := Node.New()
		defer Object.Free(node)
		node.Name() // nothing is held back after a call with a result
		if ring.Main.Pending() {
			t.Fatal("calls are held back after a call with a result")
		}
		for i := range 10 {
			node.SetName(fmt.Sprint("Batched", i))
			if !ring.Main.Pending() {
				t.Fatalf("SetName %d was not held back", i)
			}
		}
		if got := node.Name(); got != "Batched9" {
			t.Fatalf("after ten buffered calls the name is %q", got)
		}
		if ring.Main.Pending() {
			t.Fatal("the buffered calls were not made before the call with a result")
		}
	})
}
