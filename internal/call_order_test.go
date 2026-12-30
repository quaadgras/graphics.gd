//go:build !generate

package gd_test

import (
	"testing"

	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/String"
)

// TestCallOrder checks that a call doesn't overtake those before it: one with no
// result is buffered, while one that takes any number of arguments isn't.
func TestCallOrder(t *testing.T) {
	done := make(chan struct{})
	Callable.Defer(Callable.New(func() {
		defer close(done)
		node := Node.New()
		node.AddToGroup("call_order")
		SceneTree.Add(node)
		for name, stop := range map[string]func(){
			"SceneTree.CallGroup": func() { SceneTree.Get(node).CallGroup("call_order", "set_process", false) },
			"Object.Call":         func() { Object.Call(node, "set_process", false) },
			"Node.CallThreadSafe": func() {
				Node.Advanced(node).CallThreadSafe(String.Name(String.New("set_process")), gd.NewVariant(false))
			},
		} {
			node.SetProcess(true)
			stop()
			if node.IsProcessing() {
				t.Errorf("%s was called before the SetProcess that came first", name)
			}
		}
		Object.Free(node)
	}))
	<-done
}
