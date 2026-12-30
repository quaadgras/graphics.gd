//go:build !generate

package gd_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"graphics.gd/classdb"
	"graphics.gd/classdb/AnimatedSprite2D"
	"graphics.gd/classdb/DirAccess"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/ProjectSettings"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	"graphics.gd/variant"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/String"
)

// NeighbourNode writes down that it was processed.
type NeighbourNode struct {
	Node.Extension[NeighbourNode] `gd:"NeighbourNode"`

	id    int
	as    Object.ID
	story *neighbourStory
}

func (n *NeighbourNode) Process(delta Float.X) {
	if n.story != nil {
		n.story.processed(n, delta)
	}
}

// NeighbourStory is what happens to a number of nodes, which is up to the seed.
// It is told twice: with the engine processing each of the nodes, and with
// classdb processing those that it can. The nodes have to be processed in the
// same order in both.
type neighbourStory struct {
	rand  *rand.Rand
	log   []string
	seen  []string // of this frame
	wrong []string

	driver *NeighbourNode
	root   *NeighbourNode
	above  []*NeighbourNode
	nodes  []*NeighbourNode // all, whether they are in the tree or not.
	made   int

	during map[int]func() // what a node does as it is processed

	running *NeighbourNode // is being processed
	between bool           // frames, rather than in one
	frame   int
	frames  int
	taken   int
	done    chan struct{}
}

func (s *neighbourStory) node() *NeighbourNode {
	s.made++
	node := &NeighbourNode{id: s.made, story: s}
	node.AsNode().SetName(fmt.Sprint("N", node.id))
	node.as = Object.Instance(node.AsObject()).ID()
	s.nodes = append(s.nodes, node)
	return node
}

func (s *neighbourStory) processed(n *NeighbourNode, delta Float.X) {
	if s.frame >= s.frames {
		return
	}
	if n == s.driver {
		s.log = append(s.log, strings.Join(s.seen, " "))
		s.seen = s.seen[:0]
		s.taken = max(s.taken, gd.NodeProcessing.Taken())
		s.begin()
		return
	}
	if delta != Float.X(n.AsNode().GetProcessDeltaTime()) {
		s.wrong = append(s.wrong, fmt.Sprint(n.id, " was given another delta"))
	}
	if !n.AsNode().IsProcessing() {
		s.wrong = append(s.wrong, fmt.Sprint(n.id, " is processed, but says that it is not"))
	}
	s.seen = append(s.seen, fmt.Sprint(n.id))
	s.running = n
	defer func() { s.running = nil }()
	if act := s.during[n.id]; act != nil {
		delete(s.during, n.id)
		act()
	}
}

// begin is called as the first node of all is processed.
func (s *neighbourStory) begin() {
	s.frame++
	if s.frame >= s.frames {
		close(s.done)
		return
	}
	clear(s.during)
	if s.frame%8 != 0 { // leaves time for groups to form.
		return
	}
	for range s.rand.IntN(4) {
		s.act()()
	}
	for range s.rand.IntN(4) {
		s.during[s.nodes[s.rand.IntN(len(s.nodes))].id] = s.act()
	}
	for range s.rand.IntN(4) {
		act := s.act()
		Callable.Defer(Callable.New(func() { // in between two frames
			s.between = true
			act()
			s.between = false
		}))
	}
	for range s.rand.IntN(4) {
		// right before the engine processes the nodes of the next frame, or of
		// this one if it isn't at that yet.
		act := s.act()
		SceneTree.Get(s.root.AsNode()).OnProcessFrame(func() {
			s.between = true
			act()
			s.between = false
		}, Signal.Deferred|Signal.OneShot)
	}
	// The engine only looks at the order again once one of these happens, and
	// not as a node is moved, where classdb would have it do so.
	Callable.Defer(Callable.New(func() {
		s.driver.AsNode().SetProcessPriority(-100 - s.frame/8%2)
	}))
}

// act returns something to happen.
func (s *neighbourStory) act() func() {
	node := s.alive()
	other := s.alive()
	parent := s.above[s.rand.IntN(len(s.above))].AsNode()
	number := s.rand.IntN(1 << 20)
	n := node.AsNode()
	inside := func() bool { return n.GetParent() != Node.Nil }
	name := ""
	act := func() {}
	kinds := 24
	if os.Getenv("NEIGHBOURS_KINDS") != "" {
		fmt.Sscan(os.Getenv("NEIGHBOURS_KINDS"), &kinds)
	}
	switch s.rand.IntN(kinds) {
	case 0, 1:
		name, act = "stop", func() { n.SetProcess(false) }
	case 2, 3:
		name, act = "start", func() { n.SetProcess(true) }
	case 4:
		name, act = "stop and start", func() { n.SetProcess(false); n.SetProcess(true) }
	case 5:
		name, act = "start and stop", func() { n.SetProcess(true); n.SetProcess(false) }
	case 6:
		name, act = "remove", func() {
			if inside() {
				n.GetParent().RemoveChild(n)
			}
		}
	case 7:
		name, act = "add", func() {
			if !inside() {
				parent.AddChild(n)
			}
		}
	case 8:
		name, act = "add new", func() {
			for range number%20 + 1 {
				parent.AddChild(s.node().AsNode())
			}
		}
	case 9:
		name, act = "move", func() {
			if inside() {
				n.GetParent().MoveChild(n, number%n.GetParent().GetChildCount())
			}
		}
	case 10:
		name, act = "priority", func() { n.SetProcessPriority(number%3 - 1) }
	case 11:
		name, act = "disable", func() { n.SetProcessMode(Node.ProcessModeDisabled) }
	case 12:
		name, act = "enable", func() { n.SetProcessMode(Node.ProcessModeInherit) }
	case 13:
		name, act = "child", func() {
			if o := other.AsNode(); inside() && o.GetParent() == Node.Nil && o != n {
				n.AddChild(o)
			}
		}
	case 14:
		name, act = "parent", func() {
			mode := Node.ProcessModeInherit
			if parent.ProcessMode() == mode {
				mode = Node.ProcessModeDisabled
			}
			parent.SetProcessMode(mode)
		}
	case 15:
		name, act = "pause", func() {
			tree := SceneTree.Get(s.root.AsNode())
			tree.SetPaused(true)
			Callable.Defer(Callable.New(func() { tree.SetPaused(false) }))
		}
	case 17:
		name, act = "stop by name", func() { Object.Call(n, "set_process", false) }
	case 18:
		name, act = "start by name", func() { Object.Call(n, "set_process", true) }
	case 19:
		name, act = "priority by name", func() { Object.Set(n, "process_priority", number%2) }
	case 20:
		name, act = "free", func() {
			if s.running != node {
				Object.Free(n)
			}
		}
	case 21:
		name, act = "queue free", func() {
			// (in between, that is before the next frame only if there is a
			// physics step first, which is up to the time)
			if n.IsInsideTree() && !s.between {
				n.QueueFree()
			}
		}
	case 22:
		name, act = "reparent", func() {
			if inside() && n.IsInsideTree() && parent.IsInsideTree() {
				n.Reparent(parent)
			}
		}
	case 23:
		name, act = "thread group", func() {
			group := Node.ProcessThreadGroupMainThread
			if n.ProcessThreadGroup() == group {
				group = Node.ProcessThreadGroupInherit
			}
			// (the engine has no order for groups of the same one)
			n.SetProcessThreadGroupOrder(node.id)
			n.SetProcessThreadGroup(group)
		}
	case 16:
		name, act = "remove many", func() {
			for i, count := number%parent.GetChildCount(), 0; i < parent.GetChildCount() && count < 30 && parent.GetChildCount() > 20; count++ {
				parent.RemoveChild(parent.GetChild(i))
			}
		}
	}
	return func() {
		if node.freed() || other.freed() {
			return
		}
		s.seen = append(s.seen, fmt.Sprintf("(%s %d)", name, node.id))
		act()
	}
}

func (s *neighbourStory) alive() *NeighbourNode {
	for {
		if node := s.nodes[s.rand.IntN(len(s.nodes))]; !node.freed() {
			return node
		}
	}
}

// freed reports whether the engine has freed the node, perhaps with another.
func (n *NeighbourNode) freed() bool { return n.as.Instance() == Object.Nil }

// tellNeighbourStories tells all of them at once, from the same frame on, as they
// have the scene that they pause in common.
func tellNeighbourStories(seed, count uint64, frames int, allowed bool) (stories []*neighbourStory) {
	for i := range count {
		stories = append(stories, &neighbourStory{
			rand: rand.New(rand.NewPCG(seed+i, 0)), frames: frames,
			during: map[int]func(){}, done: make(chan struct{}),
		})
	}
	begin := func(s *neighbourStory) {
		s.root = &NeighbourNode{}
		s.driver = &NeighbourNode{story: s}
		s.driver.AsNode().SetProcessPriority(-100)
		s.root.AsNode().AddChild(s.driver.AsNode())
		for range 3 {
			above := &NeighbourNode{}
			s.above = append(s.above, above)
			parent := above.AsNode()
			s.root.AsNode().AddChild(parent)
			for range 60 {
				parent.AddChild(s.node().AsNode())
			}
		}
		SceneTree.Add(s.root)
	}
	Callable.Defer(Callable.New(func() {
		gd.NodeProcessing.Test(allowed, 16+int(seed%64), 4, 16) // (what is up to chance too depends on these)
		for _, s := range stories {
			begin(s)
		}
	}))
	ended := time.After(time.Minute)
	for _, s := range stories {
		select {
		case <-s.done:
		case <-ended:
			s.wrong = append(s.wrong, "it never ended")
			return stories
		}
	}
	end := make(chan struct{})
	Callable.Defer(Callable.New(func() {
		defer close(end)
		SceneTree.Get(stories[0].root.AsNode()).SetPaused(false)
		for _, s := range stories {
			var outside []*NeighbourNode // each may have others, which go with it.
			for _, node := range s.nodes {
				if !node.freed() && node.AsNode().GetParent() == Node.Nil {
					outside = append(outside, node)
				}
			}
			for _, node := range append(outside, s.root) {
				Object.Free(node.AsNode())
			}
		}
	}))
	<-end
	return stories
}

var neighbourActs = regexp.MustCompile(`\([^)]*\)`)

var registerNeighbours sync.Once

// TestNeighboursOrder checks that nodes are processed in the same order, by
// classdb, as they are by the engine.
func TestNeighboursOrder(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	taken := 0
	from, count := uint64(0), uint64(24)
	if seeds := os.Getenv("NEIGHBOUR_SEEDS"); seeds != "" { // from-count
		fmt.Sscanf(seeds, "%d-%d", &from, &count)
	}
	engine := tellNeighbourStories(from, count, 200, false)
	if os.Getenv("NEIGHBOURS_OFF") != "" {
		return
	}
	here := tellNeighbourStories(from, count, 200, os.Getenv("NEIGHBOURS_CONTROL") == "")
	for n := range engine {
		seed, engine, here := from+uint64(n), engine[n], here[n]
		taken = max(taken, here.taken)
		if engine.taken > 0 {
			t.Fatalf("seed %d: %d nodes were not processed by the engine", seed, engine.taken)
		}
		for _, wrong := range slices.Concat(engine.wrong, here.wrong) {
			t.Errorf("seed %d: %s", seed, wrong)
		}
		for i := range min(len(engine.log), len(here.log)) {
			if engine.log[i] != here.log[i] {
				same := 0 // up to a few before the first that is different.
				for same < min(len(engine.log[i]), len(here.log[i])) && engine.log[i][same] == here.log[i][same] {
					same++
				}
				same = max(0, same-40)
				var acts []string // of the frames before
				for frame := max(0, i-18); frame <= i; frame++ {
					acts = append(acts, fmt.Sprint(frame, ":"))
					acts = append(acts, neighbourActs.FindAllString(here.log[frame], -1)...)
				}
				kind := "in another order"
				a, b := strings.Fields(engine.log[i]), strings.Fields(here.log[i])
				slices.Sort(a)
				slices.Sort(b)
				if !slices.Equal(a, b) {
					kind = "missed, or processed twice"
				} else if strings.Contains(engine.log[i], "(move ") {
					continue // see catchUpBefore.
				}
				t.Errorf("seed %d, frame %d: "+kind+" (%d taken)\nengine: %s\nhere:   %s\nbefore: %s", seed, i, here.taken, engine.log[i][same:], here.log[i][same:], strings.Join(acts, " "))
				if os.Getenv("NEIGHBOURS_FULL") != "" {
					t.Logf("engine: %s\nhere:   %s", engine.log[i], here.log[i])
				}
				break
			}
		}
	}
	if taken < 100 {
		t.Errorf("only %d nodes were ever processed here", taken)
	}
}

// NeighbourLetter writes down its letter, and does something the first time after
// it is told to.
type NeighbourLetter struct {
	Node.Extension[NeighbourLetter] `gd:"NeighbourLetter"`

	letter string
	act    func()
	to     *strings.Builder
}

func (n *NeighbourLetter) Process(delta Float.X) {
	n.to.WriteString(n.letter)
	if act := n.act; act != nil {
		n.act = nil
		act()
	}
}

var registerNeighbourLetter sync.Once

// TestNeighboursOrphans has a group lose the nodes that the engine still
// processes, right before it is its turn, along with something that changes where
// other nodes come. The engine goes by what the order was as the frame began.
func TestNeighboursOrphans(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, change := range map[string]func(first, second, last Node.Instance){
		"nothing":  func(first, second, last Node.Instance) {},
		"priority": func(first, second, last Node.Instance) { second.SetProcessPriority(0) },
		"moved":    func(first, second, last Node.Instance) { last.GetParent().MoveChild(last, 0) },
		"disabled": func(first, second, last Node.Instance) { second.SetProcessMode(Node.ProcessModeDisabled) },
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var root, first, second, before, above, last *NeighbourLetter
			letter := func(name string, parent *NeighbourLetter) *NeighbourLetter {
				node := &NeighbourLetter{letter: name, to: &to}
				if parent != nil {
					parent.AsNode().AddChild(node.AsNode())
				}
				return node
			}
			armed := 0 // frame
			neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 16)
					root = letter("r", nil)
					before = letter("b", root)
					above = letter("a", root)
					for n := range 12 {
						letter(string(rune('A'+n)), above)
					}
					last = letter("l", root)
					second = letter("2", root)
					second.AsNode().SetProcessPriority(-1)
					first = letter("1", root)
					first.AsNode().SetProcessPriority(-2)
					SceneTree.Add(root)
				case armed == 0:
					if frame < 60 || allowed && gd.NodeProcessing.Taken() < 8 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					armed = frame
					to.Reset()
					first.act = func() {
						for range 3 {
							above.AsNode().RemoveChild(above.AsNode().GetChild(0))
						}
						change(first.AsNode(), second.AsNode(), last.AsNode())
					}
				default:
					orders[i] = to.String()
					Object.Free(root.AsNode())
					return false
				}
				return true
			})
			_ = before
		}
		if name == "moved" && orders[1] == strings.Replace(orders[0], "DEFGHIJKLl", "lDEFGHIJKL", 1) {
			// the one that is after them was moved, so that it may only be at the
			// end that they are known to have been left out.
			continue
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursQuiet checks that the engine has each of the methods that nodes
// don't have to wait for each other's calls of. One whose hash has changed is
// waited for, which nothing else would notice other than that it is slow.
func TestNeighboursQuiet(t *testing.T) {
	unknown := make(chan []string)
	Callable.Defer(Callable.New(func() { unknown <- gd.NodeProcessing.Quiet() }))
	if missing := <-unknown; len(missing) > 0 {
		t.Errorf("the engine has no %s", strings.Join(missing, ", "))
	}
}

// NeighbourCount counts how often it was processed.
type NeighbourCount struct {
	Node.Extension[NeighbourCount] `gd:"NeighbourCount"`

	count int
	fails bool
}

func (n *NeighbourCount) Process(delta Float.X) {
	n.count++
	if n.fails {
		panic("on purpose, a neighbour's Process fails")
	}
}

// NeighbourAnimated is a node that the engine does something with by itself.
type NeighbourAnimated struct {
	AnimatedSprite2D.Extension[NeighbourAnimated] `gd:"NeighbourAnimated"`

	count int
}

func (n *NeighbourAnimated) Process(delta Float.X) { n.count++ }

// neighbourFrames has the function called in each of the next frames, before any
// of the nodes is processed, until it returns false.
func neighbourFrames(each func(frame int) bool) {
	done := make(chan struct{})
	frame := 0
	var next func()
	next = func() {
		if !each(frame) {
			close(done)
			return
		}
		frame++
		Callable.Defer(Callable.New(next))
	}
	Callable.Defer(Callable.New(next))
	<-done
}

// TestNeighboursAll checks that each node is processed once in every frame: next
// to nodes that panic, and as something is loaded that may have scripts in it, in
// which case the engine has to process all of them again.
func TestNeighboursAll(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	registerNeighbourCount.Do(func() {
		classdb.Register[NeighbourCount]()
		classdb.Register[NeighbourAnimated]()
	})
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	const fails = 57
	var (
		above    *NeighbourNode
		nodes    []*NeighbourCount
		animated []*NeighbourAnimated
		taken    [2]int
		from, at int
	)
	check := func(when string, frames int) {
		for i, node := range nodes {
			if node.count != frames {
				t.Errorf("%s: node %d was processed %d times in %d frames", when, i, node.count, frames)
			}
		}
		for i, node := range animated {
			if node.count != frames {
				t.Errorf("%s: animated node %d was processed %d times in %d frames", when, i, node.count, frames)
			}
		}
	}
	neighbourFrames(func(frame int) bool {
		switch {
		case frame == 0:
			gd.NodeProcessing.Test(true, 16, 4, 16)
			above = &NeighbourNode{}
			for range 100 {
				nodes = append(nodes, &NeighbourCount{})
				above.AsNode().AddChild(nodes[len(nodes)-1].AsNode())
			}
			for range 100 {
				animated = append(animated, &NeighbourAnimated{})
				above.AsNode().AddChild(animated[len(animated)-1].AsNode())
			}
			SceneTree.Add(above)
		case nodes[0].count == 0:
			from = frame + 1 // the first in which they are processed
		case at == 0:
			if taken[0] = gd.NodeProcessing.Taken(); taken[0] < 90 && frame < 5000 {
				return true
			}
			at = frame - from // how many have been.
			check("at first", at)
			nodes[fails].fails = true
		case frame == from+at+1:
			check("as one panics", at+1)
			nodes[fails].fails = false
			gd.LoadedFrom("res://main.tscn")
			if gd.NodeProcessing.Taken() == 0 {
				t.Error("something of the project itself was taken to have scripts")
			}
			gd.LoadedFrom("user://mod.tscn")
			taken[1] = gd.NodeProcessing.Taken()
		case frame == from+at+20:
			check("as a mod was loaded", at+20)
			Object.Free(above.AsNode())
			return false
		}
		return frame < 10000
	})
	if taken[0] < 90 || taken[0] > 100 {
		t.Errorf("%d nodes were processed here, of 100 that could have been and 100 that couldn't", taken[0])
	}
	if taken[1] != 0 {
		t.Errorf("%d nodes were still processed here once there may have been a script", taken[1])
	}
}

var registerNeighbourCount sync.Once

// TestNeighboursByName checks that nodes stop processing as they are told to by
// the name of the method, which only the engine hears of.
func TestNeighboursByName(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	registerNeighbourCount.Do(func() {
		classdb.Register[NeighbourCount]()
		classdb.Register[NeighbourAnimated]()
	})
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, stop := range map[string]func(SceneTree.Instance, Node.Instance){
		"call_group": func(tree SceneTree.Instance, _ Node.Instance) { tree.CallGroup("neighbours", "set_process", false) },
		"set_group": func(tree SceneTree.Instance, _ Node.Instance) {
			tree.SetGroup("neighbours", "process_mode", int(Node.ProcessModeDisabled))
		},
		"propagate_call": func(_ SceneTree.Instance, above Node.Instance) {
			Node.Advanced(above).PropagateCall(String.Name(String.New("set_process")), Array.New(variant.New(false)), false)
		},
	} {
		var above *NeighbourNode
		var nodes []*NeighbourCount
		taken, before, at := 0, 0, 0
		neighbourFrames(func(frame int) bool {
			switch {
			case frame == 0:
				gd.NodeProcessing.Test(true, 16, 4, 16)
				above = &NeighbourNode{}
				for range 50 {
					node := &NeighbourCount{}
					node.AsNode().AddToGroup("neighbours")
					nodes = append(nodes, node)
					above.AsNode().AddChild(node.AsNode())
				}
				SceneTree.Add(above)
			case at == 0:
				if taken = gd.NodeProcessing.Taken(); taken < 40 && frame < 5000 {
					return true
				}
				at = frame
				before = nodes[0].count
				stop(SceneTree.Get(above.AsNode()), above.AsNode())
			case frame == at+20:
				for i, node := range nodes {
					if node.count > before+1 {
						t.Errorf("%s: node %d was processed %d times after it was to stop", name, i, node.count-before)
					}
				}
				Object.Free(above.AsNode())
				return false
			}
			return true
		})
		if taken < 40 {
			t.Errorf("%s: only %d nodes were processed here", name, taken)
		}
	}
}

// TestNeighboursScripts checks that anything in the project that may use the
// processing of a node, other than Go, is found.
func TestNeighboursScripts(t *testing.T) {
	uses := gd.UsesGDScript
	defer func() { gd.UsesGDScript = uses }()
	search := func(file, data string) (found string) {
		neighbourFrames(func(int) bool {
			if file != "" {
				if err := os.WriteFile(ProjectSettings.GlobalizePath(file), []byte(data), 0o644); err != nil {
					found = "nothing, " + err.Error()
					return false
				}
			}
			found = gd.NodeProcessing.Search()
			if file != "" {
				DirAccess.RemoveAbsolute(file)
			}
			return false
		})
		return found
	}
	gd.UsesGDScript = true
	if found := search("", ""); found == "" {
		t.Error("a program with the GDScript package has scripts")
	}
	gd.UsesGDScript = false
	if found := search("", ""); found != "" {
		t.Skipf("the project already has %s", found)
	}
	if runtime.GOOS == "js" {
		t.Skip("there is no writing to the project's files in a browser")
	}
	for _, test := range [...]struct{ file, data, want string }{
		{"res://neighbour.gd", "extends Node", "res://neighbour.gd"},
		{"res://neighbour.cs", "class A {}", "res://neighbour.cs"},
		{"res://neighbour.gdc", "", "res://neighbour.gdc"},
		{"res://neighbour.gd.remap", "", "res://neighbour.gd.remap"},
		{"res://neighbour.tscn", strings.Repeat(" ", 256<<10-4) + `[sub_resource type="GDScript" id="1"]`, "a script in res://neighbour.tscn"},
		{"res://neighbour.tscn", `[connection signal="ready" from="." to="." method="set_process"]`, "set_process in res://neighbour.tscn"},
		{"res://neighbour.res", "RSCC....", "what may be a script in res://neighbour.res"},
		{"res://neighbour.tscn", `[node name="A" type="Sprite2D"]`, ""},
	} {
		if found := search(test.file, test.data); found != test.want {
			t.Errorf("%s: found %q, not %q", test.file, found, test.want)
		}
	}
}
