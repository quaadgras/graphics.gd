//go:build !generate

package gd_test

import (
	"runtime"
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/SceneTree"
	"graphics.gd/classdb/WorkerThreadPool"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
)

// collects has Go collect its garbage on the thread that it is processed by.
type collects struct {
	Node.Extension[collects] `gd:"TestCollects"`

	count int
}

func (c *collects) Process(Float.X) { runtime.GC(); c.count++ }

// nests calls itself by way of the engine, and keeps what it holds on its stack.
type nests struct {
	Node.Extension[nests] `gd:"TestNests"`

	processed, nested int
}

func (n *nests) Process(Float.X) {
	n.processed++
	n.Nest(n.processed % 2)
}

func (n *nests) Nest(depth int) int {
	var held [32]*int
	for i := range held {
		held[i] = new(int)
		*held[i] = depth + i
	}
	sum := deeper(depth % 5 * 7)
	if depth > 0 {
		sum += int(Object.Call(n.AsNode(), "nest", depth-1).(int))
	}
	n.AsNode().GetPathTo(n.AsNode()) // that has a result: a call made at once
	for i, at := range held {
		if *at != depth+i {
			panic("something on the stack has changed")
		}
	}
	n.nested++
	return sum - deeper(depth%5*7) + 1
}

//go:noinline
func deeper(n int) int { // has the stack grow, and so move
	var pad [256]byte
	if n > 0 {
		pad[n%256] = byte(n)
		return deeper(n-1) + int(pad[n%256])
	}
	return 0
}

// TestCollectWhileCalling has the main thread go in and out of the engine, calls
// within calls, as Go collects its garbage all the time: every one of these may find
// it in Go, in the engine, or on its way.
func TestCollectWhileCalling(t *testing.T) {
	classdb.Register[nests]()
	if runtime.GOARCH != "wasm" {
		done := make(chan struct{})
		defer close(done)
		for range 2 {
			go func() {
				for {
					select {
					case <-done:
						return
					default:
						runtime.GC()
					}
				}
			}()
		}
	}
	node := new(nests)
	var below []*nests
	for range 300 {
		below = append(below, new(nests))
		node.AsNode().AddChild(below[len(below)-1].AsNode())
	}
	calls := 0
	neighbourFrames(func(frame int) bool {
		if frame == 0 {
			SceneTree.Add(node.AsNode())
		}
		for i := range 40 {
			depth := (frame + i) % 6 // the engine's own entry holds 8
			if got := node.Nest(depth); got != depth+1 {
				t.Errorf("%d calls within calls, not %d", got, depth+1)
				return false
			}
			calls += depth + 1
		}
		// The engine calls back once for every node, in one call.
		Object.Call(node.AsNode(), "propagate_call", "nest", []any{1}, false)
		return frame < 60
	})
	if calls < 5000 {
		t.Errorf("only %d calls", calls)
	}
	for _, n := range below {
		if n.processed < 55 || n.nested != 2*61+n.processed+(n.processed+1)/2 {
			t.Errorf("%d calls of a node that is processed %d times", n.nested, n.processed)
			break
		}
	}
	Object.Free(node.AsNode())
}

// TestCollectWhileWaiting has the main thread wait, in the engine, for a thread that
// Go is collecting its garbage on. All that runs Go is stopped for that, which the
// main thread must not be taken to be: it only goes on once the other has.
func TestCollectWhileWaiting(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Skip("there is one thread")
	}
	t.Run("for a task", func(t *testing.T) {
		runOnMain(t, func(t testing.TB) {
			for range 20 {
				WorkerThreadPool.WaitForTaskCompletion(WorkerThreadPool.AddTask(runtime.GC, false, ""))
			}
		})
	})
	t.Run("for nodes", func(t *testing.T) {
		classdb.Register[collects]()
		above := Node.New()
		var nodes []*collects
		for range 4 {
			node := new(collects)
			node.AsNode().SetProcessThreadGroup(Node.ProcessThreadGroupSubThread)
			above.AddChild(node.AsNode())
			nodes = append(nodes, node)
		}
		neighbourFrames(func(frame int) bool {
			if frame == 0 {
				SceneTree.Add(above)
			}
			return frame < 30
		})
		for _, node := range nodes {
			if node.count < 20 {
				t.Errorf("processed %d times in 30 frames", node.count)
			}
		}
		Object.Free(above)
	})
}
