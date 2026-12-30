//go:build !generate && !cpp

package gd_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Node2D"
	"graphics.gd/classdb/SceneTree"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Vector2"
)

// TestSetterArguments checks that the methods which take one argument in a
// register (see gd.CallSetter) are given it as it was, whatever its type, by any
// kind of reference and from any goroutine.
func TestSetterArguments(t *testing.T) {
	check := func(t testing.TB, node Node2D.Instance, i int) {
		t.Helper()
		at, scale := Vector2.New(1.5+float32(i), -2.25), Vector2.New(-3, 0.125)
		mode := []Node.ProcessMode{Node.ProcessModeAlways, Node.ProcessModeDisabled}[i%2]
		node.SetPosition(at)
		node.SetScale(scale)
		node.SetRotation(Angle.Radians(0.5))
		node.AsCanvasItem().SetZIndex(-7 - i)
		node.AsCanvasItem().SetVisible(i%2 == 1)
		node.AsNode().SetProcessMode(mode)
		if got := node.Position(); got != at {
			t.Errorf("position: got %v, want %v", got, at)
		}
		if got := node.Scale(); !Vector2.IsApproximatelyEqual(got, scale) {
			t.Errorf("scale: got %v, want %v", got, scale)
		}
		if got := node.Rotation(); got < 0.499 || got > 0.501 {
			t.Errorf("rotation: got %v, want 0.5", got)
		}
		if got := node.AsCanvasItem().ZIndex(); got != -7-i {
			t.Errorf("z index: got %v, want %v", got, -7-i)
		}
		if got := node.AsCanvasItem().Visible(); got != (i%2 == 1) {
			t.Errorf("visible: got %v", got)
		}
		if got := node.AsNode().ProcessMode(); got != mode {
			t.Errorf("process mode: got %v, want %v", got, mode)
		}
	}
	runOnMain(t, func(t testing.TB) {
		node := Node2D.New()
		defer Object.Free(node)
		for i := range 4 {
			check(t, node, i)
		}
		child := Node2D.New()
		child.AsNode().SetName("Child")
		node.AsNode().AddChild(child.AsNode()) // which is the engine's from here on
		borrowed := Object.To[Node2D.Instance](node.AsNode().GetNode("Child"))
		for i := range 4 {
			check(t, borrowed, i)
			check(t, child, i)
		}
	})
	node := Node2D.New() // on a goroutine that is not on the main thread
	for i := range 4 {
		check(t, node, i)
	}
	node.AsNode().QueueFree()
}

// TestSettersFillRing makes more calls than there is room for, which are to be
// made in order, and among calls that are made in the other way.
func TestSettersFillRing(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		node := Node2D.New()
		defer Object.Free(node)
		for i := range 3*ring.Size + 5 {
			node.SetPosition(Vector2.New(i, 0))
			if i%3 == 0 {
				node.Translate(Vector2.New(0, 1))
				node.AsNode().SetName("Filled")
			}
		}
		if got, want := node.Position(), Vector2.New(3*ring.Size+4, 0); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

// TestSetterOfFreedObject checks that a reference to an object which was freed
// in an earlier frame is noticed, as it is for any other method.
func TestSetterOfFreedObject(t *testing.T) {
	var node Node2D.Instance
	runOnMain(t, func(t testing.TB) {
		node = Node2D.New()
		node.SetPosition(Vector2.New(1, 1))
		node.AsNode().Name() // makes what is held back
		Object.Free(node)
	})
	for range 3 {
		runOnMain(t, func(t testing.TB) {}) // which is a frame at least
	}
	runOnMain(t, func(t testing.TB) {
		if gdreference.GetObject(node.AsObject()[0]) != (gdunsafe.Object{}) {
			t.Fatal("the node has not been freed")
		}
		defer func() {
			if err := fmt.Sprint(recover()); !strings.Contains(err, "invalid reference") {
				t.Errorf("setting the position of a freed node: %v", err)
			}
		}()
		node.SetPosition(Vector2.New(2, 2))
	})
}

// TestSetterCallsBack leaves one call for the engine's side of the ring to make
// as a callback returns, which calls back into Go: what that calls must not
// touch the call that is running, and is to be made as well.
func TestSetterCallsBack(t *testing.T) {
	next := (*uint32)(unsafe.Pointer(&ring.Main)) // its first field, which gd.c reads too
	for round := range 3 {
		var node Node2D.Instance
		var renamed string
		var during Vector2.XY
		runOnMain(t, func(t testing.TB) {
			node = Node2D.New()
			SceneTree.Add(node.AsNode()) // or nobody is told that it is renamed
			node.AsNode().OnRenamed(func() {
				renamed = node.AsNode().Name()
				node.SetPosition(Vector2.New(1, 2))
				node.SetRotation(Angle.Radians(0.25))
				during = node.Position()
				node.SetPosition(Vector2.New(3, round)) // for as this returns
			})
			node.AsNode().Name() // makes what is held back
			node.AsNode().SetName("Outer")
			if !ring.Main.Pending() {
				t.Fatal("SetName was not held back")
			}
		})
		runOnMain(t, func(t testing.TB) {
			defer node.AsNode().QueueFree()
			if renamed != "Outer" {
				t.Errorf("renamed to %q, want Outer", renamed)
			}
			if during != Vector2.New(1, 2) {
				t.Errorf("position in the callback: got %v", during)
			}
			if got := node.Position(); got != Vector2.New(3, round) {
				t.Errorf("position: got %v", got)
			}
			if got := node.Rotation(); got != 0.25 {
				t.Errorf("rotation: got %v", got)
			}
			if ring.Main.Pending() || *next != 0 {
				t.Errorf("the ring is at %d, pending %v", *next, ring.Main.Pending())
			}
		})
	}
}

// TestCallerOfSetter checks that a call is recorded with where it was made, to be
// reported if it crashes the engine: with the method of an Instance that made it,
// as SetName is, which is not called in this way.
func TestCallerOfSetter(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("recorded by other means on " + runtime.GOARCH)
	}
	runOnMain(t, func(t testing.TB) {
		node := Node2D.New()
		defer Object.Free(node)
		next := (*uint32)(unsafe.Pointer(&ring.Main))
		check := func(name string) {
			t.Helper()
			pc := ring.Main.Entries[(*next-1)&ring.Mask].PC
			if fn := runtime.FuncForPC(pc); !strings.HasSuffix(fn.Name(), ".Instance."+name) {
				t.Errorf("%s was recorded with %#x, in %s", name, pc, fn.Name())
			}
		}
		node.SetPosition(Vector2.New(1, 2))
		check("SetPosition")
		node.SetRotation(1)
		check("SetRotation")
		node.AsCanvasItem().SetZIndex(1)
		check("SetZIndex")
		node.AsCanvasItem().SetVisible(false)
		check("SetVisible")
		node.AsNode().SetName("Named")
		check("SetName")
	})
}
