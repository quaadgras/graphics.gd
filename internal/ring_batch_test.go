//go:build !generate && !cpp

package gd_test

import (
	"fmt"
	"sync"
	"testing"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	"graphics.gd/classdb/Node"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/variant/Float"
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

// RingCallNode's _process makes one call that is held back.
type RingCallNode struct {
	Node.Extension[RingCallNode] `gd:"RingCallNode"`
}

func (n *RingCallNode) Process(delta Float.X) { n.AsNode().SetProcessPriority(1) }

var registerRingCall = sync.OnceFunc(func() { classdb.Register[RingCallNode]() })

// TestRingStartsOver checks that a call made in a callback, which the engine's
// side of the ring runs as the callback returns, leaves the ring at its first
// entry: that is the one that is still in the processor's cache for the next
// node's.
func TestRingStartsOver(t *testing.T) {
	registerRingCall()
	runOnMain(t, func(t testing.TB) {
		node := new(RingCallNode)
		object := gd.ObjectChecked(node.AsObject())
		defer Object.Free(node)
		class, method := gd.NewStringName("Object"), gd.NewStringName("notification")
		defer class.Free()
		defer method.Free()
		notify := gdcast.Class(pointers.Get(class)).MethodByName(pointers.Get(method), notificationHash)
		if notify == (gdunsafe.Method{}) {
			t.Fatal("Object.notification method bind not found: the hash has drifted from this engine build")
		}
		args := notifyArgs{what: int64(Node.NotificationProcess)}
		next := (*uint32)(unsafe.Pointer(&ring.Main)) // its first field, which gd.c reads too
		for i := range 3 {
			object.CallShaped[struct{}](notify, gdunsafe.Shape(shapeNotification), unsafe.Pointer(&args)) // runs Process
			node.AsNode().Name()                                                                          // runs the batch
			if ring.Main.Pending() || *next != 0 {
				t.Fatalf("round %d: the ring is at %d, not at its first entry", i, *next)
			}
		}
	})
}
