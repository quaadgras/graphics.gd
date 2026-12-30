//go:build !generate

package gd_test

import (
	"runtime"
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/SceneTree"
	"graphics.gd/classdb/WorkerThreadPool"
	gd "graphics.gd/internal"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Object"
)

// neighbourThreads has something happen to some of a hundred nodes, by their names,
// and returns how often each was processed in 20 frames after that. The rest is
// returned as "other", if those were not all processed as often.
func neighbourThreads(t *testing.T, allowed bool, act func(above Node.Instance, nodes map[string]*NeighbourCount), names ...string) map[string]int {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	registerNeighbourCount.Do(func() {
		classdb.Register[NeighbourCount]()
		classdb.Register[NeighbourAnimated]()
	})
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	var above *NeighbourNode
	var nodes []*NeighbourCount
	named := make(map[string]*NeighbourCount)
	counts := make(map[string]int)
	start := 0
	wrong := neighbourFrames(func(frame int) bool {
		switch {
		case frame == 0:
			gd.NodeProcessing.Test(allowed, 16, 4, 16)
			above = &NeighbourNode{}
			for i := range 100 {
				nodes = append(nodes, &NeighbourCount{})
				above.AsNode().AddChild(nodes[i].AsNode())
			}
			for i, name := range names {
				named[name] = nodes[21+i*5]
			}
			SceneTree.Add(above)
		case start == 0:
			if allowed && gd.NodeProcessing.Taken() < 90 {
				if frame > 5000 {
					t.Errorf("only %d nodes were processed here", gd.NodeProcessing.Taken())
					return false
				}
				return true
			}
			start = frame
			act(above.AsNode(), named)
		case frame == start+20:
			for name, node := range named {
				counts[name] = -node.count
			}
			counts["other"] = -nodes[90].count
		case frame == start+40:
			for name, node := range named {
				counts[name] += node.count
			}
			counts["other"] += nodes[90].count
			Object.Free(above.AsNode())
			return false
		}
		return true
	})
	if wrong != "" {
		t.Error(wrong)
	}
	return counts
}

// TestNeighboursGoroutine checks that what a goroutine of the program's own has the
// engine change about the processing of a node is heard of, in the order that it
// did.
func TestNeighboursGoroutine(t *testing.T) {
	acts := []struct {
		name  string
		act   func(above, n Node.Instance)
		count int
		asked bool // what IsProcessing is after it
	}{
		{"stop", func(_, n Node.Instance) { n.SetProcess(false) }, 0, false},
		{"start", func(_, n Node.Instance) { n.SetProcess(true) }, 20, true},
		{"stop and start", func(_, n Node.Instance) { n.SetProcess(false); n.SetProcess(true) }, 20, true},
		{"start and stop", func(_, n Node.Instance) { n.SetProcess(true); n.SetProcess(false) }, 0, false},
		{"disable", func(_, n Node.Instance) { n.SetProcessMode(Node.ProcessModeDisabled) }, 0, true},
		{"priority", func(_, n Node.Instance) { n.SetProcessPriority(5) }, 20, true},
		{"move", func(above, n Node.Instance) { above.MoveChild(n, 3) }, 20, true},
		{"move and stop", func(above, n Node.Instance) { above.MoveChild(n, 3); n.SetProcess(false) }, 0, false},
		{"priority, and asked for it", func(_, n Node.Instance) {
			if n.SetProcessPriority(5); n.ProcessPriority() != 5 {
				panic("the priority was asked for before it was set")
			}
		}, 20, true},
		{"thread group", func(_, n Node.Instance) { n.SetProcessThreadGroup(Node.ProcessThreadGroupMainThread) }, 20, true},
		{"stop by name", func(_, n Node.Instance) { Object.Call(n, "set_process", false) }, 0, false},
		{"disable by name", func(_, n Node.Instance) { Object.Set(n, "process_mode", int(Node.ProcessModeDisabled)) }, 0, true},
		{"remove, stop and add", func(above, n Node.Instance) {
			above.RemoveChild(n)
			n.SetProcess(false)
			above.AddChild(n)
		}, 0, false},
		{"stop, remove and add", func(above, n Node.Instance) {
			n.SetProcess(false)
			above.RemoveChild(n)
			above.AddChild(n)
		}, 0, false},
		{"remove and add", func(above, n Node.Instance) {
			above.RemoveChild(n)
			above.AddChild(n)
		}, 20, true},
	}
	var names []string
	for _, act := range acts {
		names = append(names, act.name)
	}
	for _, allowed := range []bool{false, true} {
		asked := make(chan map[string]bool, 1)
		counts := neighbourThreads(t, allowed, func(above Node.Instance, nodes map[string]*NeighbourCount) {
			go func() {
				got := make(map[string]bool)
				for _, act := range acts {
					n := nodes[act.name].AsNode()
					act.act(above, n)
					got[act.name] = n.IsProcessing()
				}
				asked <- got
			}()
		}, names...)
		got := <-asked
		for _, act := range acts {
			if counts[act.name] != act.count {
				t.Errorf("list %v, %s: processed %d times, instead of %d", allowed, act.name, counts[act.name], act.count)
			}
			if got[act.name] != act.asked {
				t.Errorf("list %v, %s: IsProcessing is %v", allowed, act.name, got[act.name])
			}
		}
		if counts["other"] != 20 {
			t.Errorf("list %v, another: processed %d times", allowed, counts["other"])
		}
	}
}

// TestLaterOfFreedObject checks that what a goroutine left for the main thread to do
// with an object is not done if that has been freed when it gets to it.
func TestLaterOfFreedObject(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	for round := range 20 {
		runOnMain(t, func(t testing.TB) {
			above, n := &NeighbourNode{}, &NeighbourNode{}
			above.AsNode().AddChild(n.AsNode())
			SceneTree.Add(above)
			done := make(chan struct{})
			go func() {
				defer close(done)
				n.AsNode().SetProcess(false)
				n.AsNode().SetProcessMode(Node.ProcessModeDisabled)
				above.AsNode().MoveChild(n.AsNode(), 0)
				Object.Set(n.AsNode(), "process_priority", round)
			}()
			<-done
			Object.Free(above.AsNode())
			for range 50 { // for the memory that it had to be used for something else.
				Object.Free(Node.New())
			}
		})
	}
}

// TestNeighboursGoroutineOff checks that a goroutine that uses the processing of nodes
// by its name has the engine process each of them again, before it does.
func TestNeighboursGoroutineOff(t *testing.T) {
	for name, act := range map[string]func(above Node.Instance){
		"call_group": func(above Node.Instance) { SceneTree.Get(above).CallGroup("stopping", "set_process", false) },
		"call_group by name": func(above Node.Instance) {
			Object.Call(SceneTree.Get(above), "call_group", "stopping", "set_process", false)
		},
		"set_group": func(above Node.Instance) {
			SceneTree.Get(above).SetGroup("stopping", "process_mode", int(Node.ProcessModeDisabled))
		},
	} {
		counts := neighbourThreads(t, true, func(above Node.Instance, nodes map[string]*NeighbourCount) {
			nodes["stop"].AsNode().AddToGroup("stopping")
			go act(above)
		}, "stop")
		if counts["stop"] != 0 || counts["other"] != 20 {
			t.Errorf("%s: processed %d times after it was to stop, another %d times", name, counts["stop"], counts["other"])
		}
	}
}

// TestNeighboursThreads checks what the engine's own threads can change: nodes that
// are not in the tree, and those of a thread group that they process.
func TestNeighboursThreads(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Skip("there is one thread")
	}
	for _, allowed := range []bool{false, true} {
		counts := neighbourThreads(t, allowed, func(above Node.Instance, nodes map[string]*NeighbourCount) {
			outside := func(name string, act func(n Node.Instance)) {
				n := nodes[name].AsNode()
				above.RemoveChild(n)
				if n.IsInsideTree() { // (asking has the engine do it first)
					t.Error("it is still in the tree")
				}
				done := make(chan struct{})
				WorkerThreadPool.AddNativeTask(func() {
					defer close(done)
					if !threadcheck.Engine() {
						t.Error("the task is not on a thread of the engine's")
					}
					act(n)
					if name == "stop" && n.IsProcessing() || name == "start" && !n.IsProcessing() {
						t.Errorf("list %v, %s outside of the tree: IsProcessing is wrong", allowed, name)
					}
				}, true, name)
				<-done
				above.AddChild(n)
			}
			outside("stop", func(n Node.Instance) { n.SetProcess(false) })
			outside("start", func(n Node.Instance) { n.SetProcess(true) })
			outside("stop by name", func(n Node.Instance) { Object.Call(n, "set_process", false) })
			outside("priority", func(n Node.Instance) { n.SetProcessPriority(3) })
		}, "stop", "start", "stop by name", "priority")
		want := map[string]int{"stop": 0, "start": 20, "stop by name": 0, "priority": 20, "other": 20}
		for name, count := range want {
			if counts[name] != count {
				t.Errorf("list %v, %s outside of the tree: processed %d times, instead of %d", allowed, name, counts[name], count)
			}
		}
		for how, group := range map[string]func(above Node.Instance){
			"": func(above Node.Instance) { above.SetProcessThreadGroup(Node.ProcessThreadGroupSubThread) },
			" by name": func(above Node.Instance) {
				Object.Set(above, "process_thread_group", int(Node.ProcessThreadGroupSubThread))
			},
			" from there": func(above Node.Instance) { go above.SetProcessThreadGroup(Node.ProcessThreadGroupSubThread) },
		} {
			counts := neighbourThreads(t, allowed, func(above Node.Instance, nodes map[string]*NeighbourCount) {
				group(above)
				n := nodes["stop"]
				n.act = func() {
					if n.count > 3 { // it is on a thread of the engine's by then.
						n.AsNode().SetProcess(false)
						n.act = nil
					}
				}
				n.count = 0
			}, "stop")
			if counts["stop"] != 0 || counts["other"] != 20 {
				t.Errorf("list %v, a thread group%s: processed %d times after it was to stop, another %d times", allowed, how, counts["stop"], counts["other"])
			}
		}
	}
}
