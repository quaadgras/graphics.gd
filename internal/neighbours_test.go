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

	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	"graphics.gd/classdb/AnimatedSprite2D"
	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Node2D"
	"graphics.gd/classdb/Node3D"
	"graphics.gd/classdb/ProjectSettings"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	"graphics.gd/internal/notifyfilter"
	"graphics.gd/internal/ring"
	"graphics.gd/variant"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/String"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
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
	rand   *rand.Rand
	number int // among those that are told at once
	log    []string
	seen   []string // of this frame
	wrong  []string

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
	neighboursTold = append(neighboursTold, toldNeighbour{s.frame, s.number, n.id})
	s.running = n
	defer func() { s.running = nil }()
	if act := s.during[n.id]; act != nil {
		delete(s.during, n.id)
		act()
	}
}

// neighboursTold is each node that was processed, of all stories in the order that
// they were. One that pauses the scene does so for the others.
var neighboursTold []toldNeighbour

type toldNeighbour struct{ frame, story, id int }

// elsewhere is how many acts there are for goroutines to do, of all stories, in a
// frame.
var elsewhere struct{ frame, acts int }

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
	if runtime.GOARCH != "wasm" && s.rand.IntN(2) == 0 {
		// as the main thread gets to what goroutines have it do, which is once the
		// frame is over.
		var acts []func()
		for range s.rand.IntN(6) + 1 {
			acts = append(acts, s.actElsewhere())
		}
		// It would have to wait if there is no room for more, which there isn't
		// until the frame is over.
		if frame := Engine.GetProcessFrames(); elsewhere.frame != frame {
			elsewhere.frame, elsewhere.acts = frame, 0
		}
		if elsewhere.acts += len(acts); elsewhere.acts*20 < ring.Size {
			queued := make(chan struct{})
			go func() {
				defer close(queued)
				for _, act := range acts {
					act()
				}
			}()
			<-queued
		}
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
	all := func(enable bool) func() {
		return func() {
			for _, node := range s.nodes {
				if !node.freed() && node.AsNode().GetParent() == parent {
					node.AsNode().SetProcess(enable)
				}
			}
		}
	}
	kinds := 26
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
			// (the engine has no order for groups of the same one, which those of
			// another story are not to have either: it may pause all of them)
			n.SetProcessThreadGroupOrder(s.number*10000 + node.id)
			n.SetProcessThreadGroup(group)
		}
	case 24:
		name, act = "stop all", all(false)
	case 25:
		name, act = "start all", all(true)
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

// actElsewhere returns something for a goroutine to do, none of which has it wait
// for the main thread: that is waiting for it.
func (s *neighbourStory) actElsewhere() func() {
	node := s.alive()
	number := s.rand.IntN(1 << 20)
	n := node.AsNode()
	name := ""
	act := func() {}
	switch s.rand.IntN(12) {
	case 10, 11:
		enable := number%2 == 0
		var all []Node.Instance
		for _, other := range s.nodes {
			if !other.freed() && other.AsNode().GetParent() == n.GetParent() {
				all = append(all, other.AsNode())
			}
		}
		all = all[:min(len(all), 20)]
		name, act = fmt.Sprint("all processing ", enable), func() {
			for _, n := range all {
				n.SetProcess(enable)
			}
		}
	case 0, 1:
		name, act = "stop", func() { n.SetProcess(false) }
	case 2, 3:
		name, act = "start", func() { n.SetProcess(true) }
	case 4:
		name, act = "stop and start", func() { n.SetProcess(false); n.SetProcess(true) }
	case 5:
		name, act = "priority", func() { n.SetProcessPriority(number%3 - 1) }
	case 6:
		name, act = "disable", func() { n.SetProcessMode(Node.ProcessModeDisabled) }
	case 7:
		name, act = "enable", func() { n.SetProcessMode(Node.ProcessModeInherit) }
	case 8:
		name, act = "priority by name", func() { Object.Set(n, "process_priority", number%2) }
	case 9:
		if parent := n.GetParent(); parent != Node.Nil {
			index := number % parent.GetChildCount()
			name, act = "move", func() { parent.MoveChild(n, index) }
		}
	}
	s.seen = append(s.seen, fmt.Sprintf("(elsewhere: %s %d)", name, node.id))
	return act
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
	neighboursTold = nil
	for i := range count {
		stories = append(stories, &neighbourStory{
			rand: rand.New(rand.NewPCG(seed+i, 0)), number: int(i), frames: frames,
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
		if wrong := gd.NodeProcessing.Wrong(); wrong != "" {
			stories[0].wrong = append(stories[0].wrong, wrong+" (in one of the stories)")
		}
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
	told := neighboursTold
	if os.Getenv("NEIGHBOURS_OFF") != "" {
		return
	}
	here := tellNeighbourStories(from, count, 200, os.Getenv("NEIGHBOURS_CONTROL") == "")
	for i := range min(len(told), len(neighboursTold)) {
		if told[i] != neighboursTold[i] {
			t.Errorf("(frame, seed - %d, node) the engine goes on with %v after %v, where %v are processed here", from, told[i:min(i+5, len(told))], told[max(i-5, 0):i], neighboursTold[i:min(i+5, len(neighboursTold))])
			break
		}
	}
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
		"moved and given another priority": func(first, second, last Node.Instance) {
			last.GetParent().MoveChild(last, 0)
			last.SetProcessPriority(-3)
		},
		"moved to before it, which is moved too": func(first, second, last Node.Instance) {
			last.GetParent().MoveChild(first, 2)
			last.GetParent().MoveChild(second, 0)
			last.GetParent().MoveChild(last, 1)
		},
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
			wrong := neighbourFrames(func(frame int) bool {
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
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 8 {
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
			if wrong != "" {
				t.Error(wrong)
			}
			_ = before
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

var registerNeighbourMoved sync.Once

// NeighbourMoved moves itself, like nearly every sprite of a game.
type NeighbourMoved struct {
	Node2D.Extension[NeighbourMoved] `gd:"NeighbourMoved"`

	count   int
	waiting bool // for the engine to make the call of the one before.
}

func (n *NeighbourMoved) Process(delta Float.X) {
	n.count++
	n.waiting = ring.Main.Pending()
	n.AsNode2D().SetPosition(Vector2.New(n.count, 1))
}

// TestNeighboursWait checks that the calls of nodes that move are made together.
// That they are not is, again, nothing that anything else would notice: on the
// web none of these methods was recognised.
func TestNeighboursWait(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	registerNeighbourMoved.Do(func() { classdb.Register[NeighbourMoved]() })
	if notifyfilter.Wanted() {
		t.Skip("there is a class that may be told that a node was moved")
	}
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	const all = 100
	var above *NeighbourNode
	var nodes []*NeighbourMoved
	waiting, taken := 0, 0
	wrong := neighbourFrames(func(frame int) bool {
		if frame == 0 {
			gd.NodeProcessing.Test(true, 0, 1, 16)
			above = &NeighbourNode{}
			for range all {
				nodes = append(nodes, &NeighbourMoved{})
				above.AsNode().AddChild(nodes[len(nodes)-1].AsNode())
			}
			SceneTree.Add(above)
			return true
		}
		if taken = gd.NodeProcessing.Taken(); taken < 80 && frame < 5000 {
			return true
		}
		for i, node := range nodes {
			if node.waiting {
				waiting++
			}
			if at := node.AsNode2D().Position(); int(at.X) != node.count {
				t.Errorf("node %d is at %v after it was processed %d times", i, at, node.count)
			}
		}
		Object.Free(above.AsNode())
		return false
	})
	if wrong != "" {
		t.Error(wrong)
	}
	if waiting < all/2 {
		t.Errorf("the calls of only %d nodes waited for those of the next, of the %d processed here", waiting, taken)
	}
}

// TestCallsAllocate checks that the calls that many small nodes make allocate
// nothing: they are made so often that it is the collector that would then decide
// how long the slowest frames take.
func TestCallsAllocate(t *testing.T) {
	const calls = 10000
	allocated := make(chan [4]uint64)
	Callable.Defer(Callable.New(func() {
		var counts [4]uint64
		flat, deep := Node2D.New(), Node3D.New()
		for i, call := range [...]func(){
			func() { flat.SetPosition(Vector2.New(1, 2)) },
			func() { flat.SetRotation(1) },
			func() { deep.SetPosition(Vector3.New(1, 2, 3)) },
			func() { deep.Position() },
		} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for range calls {
				call()
			}
			runtime.ReadMemStats(&after)
			counts[i] = after.Mallocs - before.Mallocs
		}
		Object.Free(flat)
		Object.Free(deep)
		allocated <- counts
	}))
	for i, count := range <-allocated {
		if count > calls/10 {
			t.Errorf("%d calls of %s allocated %d times", calls, [...]string{"Node2D.SetPosition", "Node2D.SetRotation", "Node3D.SetPosition", "Node3D.Position"}[i], count)
		}
	}
}

// NeighbourCount counts how often it was processed.
type NeighbourCount struct {
	Node.Extension[NeighbourCount] `gd:"NeighbourCount"`

	count int
	fails bool
	act   func()
}

func (n *NeighbourCount) Process(delta Float.X) {
	n.count++
	if n.act != nil {
		n.act()
	}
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
//
// It returns what was wrong with the list in the meantime.
func neighbourFrames(each func(frame int) bool) (wrong string) {
	done := make(chan struct{})
	frame := 0
	var next func()
	next = func() {
		if !each(frame) {
			wrong = gd.NodeProcessing.Wrong()
			close(done)
			return
		}
		frame++
		Callable.Defer(Callable.New(next))
	}
	Callable.Defer(Callable.New(next))
	<-done
	return wrong
}

// TestNeighboursFound has a group lose the nodes that the engine still processes,
// right before it is its turn, and then get some of them back.
func TestNeighboursFound(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, test := range map[string]struct {
		by    int // the node that does it, -1 for one that comes before the group
		start []int
	}{
		"none": {-1, nil}, "the first": {-1, []int{0}}, "the second": {-1, []int{1}}, "both": {-1, []int{1, 0}},
		"none, by one of them": {5, nil}, "the last, by one of them": {5, []int{16}},
		"the last, by the first": {0, []int{16}}, "all, by the last": {16, []int{0, 1, 16}},
		"all, by the one after it": {17, []int{0, 1, 16}},
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var root, first *NeighbourLetter
			var nodes []*NeighbourLetter
			armed := false
			wrong := neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 16)
					root = &NeighbourLetter{letter: "r", to: &to}
					first = &NeighbourLetter{letter: "1", to: &to}
					first.AsNode().SetProcessPriority(-1)
					for n := range 20 {
						nodes = append(nodes, &NeighbourLetter{letter: string(rune('A' + n)), to: &to})
						root.AsNode().AddChild(nodes[n].AsNode())
					}
					root.AsNode().AddChild(first.AsNode())
					SceneTree.Add(root)
				case !armed:
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 17 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					armed = true
					to.Reset()
					by := first
					if test.by >= 0 {
						by = nodes[test.by]
					}
					by.act = func() {
						for _, n := range []int{0, 1, 16} { // which are the engine's.
							nodes[n].AsNode().SetProcess(false)
						}
						for _, n := range test.start {
							nodes[n].AsNode().SetProcess(true)
						}
					}
				default:
					orders[i] = to.String()
					Object.Free(root.AsNode())
					return false
				}
				return true
			})
			if wrong != "" {
				t.Error(wrong)
			}
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursMovedLast has the engine come to none of a group's nodes, of which
// just one is left that was moved, as were or have left those that came after it.
func TestNeighboursMovedLast(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	remove := func(nodes []*NeighbourLetter, which ...int) {
		for _, n := range which {
			nodes[n].AsNode().GetParent().RemoveChild(nodes[n].AsNode())
		}
	}
	for name, act := range map[string]func(nodes []*NeighbourLetter){
		"moved": func(nodes []*NeighbourLetter) {
			nodes[5].AsNode().GetParent().MoveChild(nodes[5].AsNode(), 18)
			remove(nodes, 0, 1, 2, 3, 4)
			for _, n := range nodes[6:20] {
				n.AsNode().SetProcess(false)
			}
		},
		"moved, the next has left": func(nodes []*NeighbourLetter) {
			nodes[5].AsNode().GetParent().MoveChild(nodes[5].AsNode(), 18)
			remove(nodes, 0, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19)
		},
		"moved, the next that isn't processed has left": func(nodes []*NeighbourLetter) {
			nodes[6].AsNode().SetProcess(false)
			nodes[5].AsNode().GetParent().MoveChild(nodes[5].AsNode(), 18)
			remove(nodes, 19, 18, 17, 16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 4, 3, 2, 1, 0)
		},
		"moved to the front": func(nodes []*NeighbourLetter) {
			nodes[5].AsNode().GetParent().MoveChild(nodes[5].AsNode(), 0)
			remove(nodes, 0, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19)
		},
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var root, first *NeighbourLetter
			var nodes []*NeighbourLetter
			armed := false
			wrong := neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 16)
					root = &NeighbourLetter{letter: "r", to: &to}
					first = &NeighbourLetter{letter: "1", to: &to}
					first.AsNode().SetProcessPriority(-1)
					for n := range 40 {
						nodes = append(nodes, &NeighbourLetter{letter: string(rune('A' + n)), to: &to})
						root.AsNode().AddChild(nodes[n].AsNode())
					}
					nodes[20].AsNode().AddChild(Node.New()) // the first group ends here.
					root.AsNode().AddChild(first.AsNode())
					SceneTree.Add(root)
				case !armed:
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 32 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					armed = true
					to.Reset()
					first.act = func() { act(nodes) }
				default:
					orders[i] = to.String()
					for _, n := range nodes {
						if n.AsNode().GetParent() == Node.Nil {
							Object.Free(n.AsNode())
						}
					}
					Object.Free(root.AsNode())
					return false
				}
				return true
			})
			if wrong != "" {
				t.Error(wrong)
			}
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursAlone has a node that is alone in its group, as it has another
// priority than the many next to it. That is not to keep these out of one.
func TestNeighboursAlone(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	var to strings.Builder
	var root *NeighbourLetter
	var many []*NeighbourLetter
	add := func() {
		many = many[:0]
		for range 40 {
			node := &NeighbourLetter{letter: "n", to: &to}
			root.AsNode().AddChild(node.AsNode())
			many = append(many, node)
		}
	}
	since, replaced := 0, 0 // the frame that they were last replaced in, and how often they were
	wrong := neighbourFrames(func(frame int) bool {
		to.Reset()
		switch {
		case frame == 0:
			gd.NodeProcessing.Test(true, 16, 8, 16)
			root = &NeighbourLetter{letter: "r", to: &to}
			alone := &NeighbourLetter{letter: "a", to: &to}
			root.AsNode().AddChild(alone.AsNode())
			alone.AsNode().SetProcessPriority(5)
			add()
			SceneTree.Add(root)
		case gd.NodeProcessing.Taken() < 20 && frame-since > 400: // (it is up to chance how many are, each frame)
			t.Errorf("after they were replaced %d times, %d nodes are processed here", replaced, gd.NodeProcessing.Taken())
			Object.Free(root.AsNode())
			return false
		case gd.NodeProcessing.Taken() >= 20 && frame-since > 150: // so that the one that is alone was left out by now.
			if replaced == 3 {
				Object.Free(root.AsNode())
				return false
			}
			for _, node := range many {
				Object.Free(node.AsNode())
			}
			add()
			since = frame
			replaced++
		}
		return true
	})
	if wrong != "" {
		t.Error(wrong)
	}
}

// TestNeighboursBefore changes a node once the list has begun with a frame, but the
// engine is yet to: it goes by the change in that same frame.
func TestNeighboursBefore(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, change := range map[string]func(stopped, taken Node.Instance){
		"start":          func(stopped, taken Node.Instance) { stopped.SetProcess(true) },
		"start by name":  func(stopped, taken Node.Instance) { Object.Call(stopped, "set_process", true) },
		"stop":           func(stopped, taken Node.Instance) { taken.SetProcess(false) },
		"stop and start": func(stopped, taken Node.Instance) { taken.SetProcess(false); taken.SetProcess(true) },
		"start and stop": func(stopped, taken Node.Instance) { stopped.SetProcess(true); stopped.SetProcess(false) },
		"start both ways": func(stopped, taken Node.Instance) {
			stopped.SetProcess(true)
			stopped.SetProcessPriority(1)
			taken.SetProcessPriority(-1)
		},
		"move": func(stopped, taken Node.Instance) {
			stopped.SetProcess(true)
			taken.GetParent().MoveChild(taken, 0)
		},
		"disable": func(stopped, taken Node.Instance) {
			stopped.SetProcess(true)
			taken.SetProcessMode(Node.ProcessModeDisabled)
		},
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var above *NeighbourLetter
			stopped, armed := 0, 0 // frames
			wrong := neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 64)
					above = &NeighbourLetter{letter: "a", to: &to}
					for n := range 24 {
						above.AsNode().AddChild((&NeighbourLetter{letter: string(rune('A' + n)), to: &to}).AsNode())
					}
					SceneTree.Add(above)
				case stopped == 0:
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 20 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					stopped = frame
					above.AsNode().GetChild(8).SetProcess(false)
				case armed == 0:
					if frame < stopped+4 {
						return true
					}
					armed = frame
					node, taken := above.AsNode().GetChild(8), above.AsNode().GetChild(14)
					SceneTree.Get(above.AsNode()).OnProcessFrame(func() {
						to.Reset()
						change(node, taken)
					}, Signal.Deferred|Signal.OneShot)
				case frame < armed+4:
				default:
					orders[i] = to.String()
					Object.Free(above.AsNode())
					return false
				}
				return true
			})
			if wrong != "" {
				t.Error(wrong)
			}
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursWithin has the engine come to a node with those before it still to be
// processed, as the ones that it was to do so with are gone. What the first of them
// does goes for the node as well, though the engine has already looked at it.
func TestNeighboursWithin(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, change := range map[string]func(at Node.Instance){
		"nothing":  func(at Node.Instance) {},
		"stop":     func(at Node.Instance) { at.SetProcess(false) },
		"remove":   func(at Node.Instance) { at.GetParent().RemoveChild(at) },
		"disable":  func(at Node.Instance) { at.SetProcessMode(Node.ProcessModeDisabled) },
		"priority": func(at Node.Instance) { at.SetProcessPriority(-1) },
		"disable the parent": func(at Node.Instance) {
			at.GetParent().SetProcessMode(Node.ProcessModeDisabled)
		},
		"pause": func(at Node.Instance) {
			tree := SceneTree.Get(at)
			tree.SetPaused(true)
			Callable.Defer(Callable.New(func() { tree.SetPaused(false) }))
		},
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var root, first, above *NeighbourLetter
			var nodes []*NeighbourLetter
			var at Node.Instance
			armed := 0 // frame
			wrong := neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 8)
					root = &NeighbourLetter{letter: "r", to: &to}
					first = &NeighbourLetter{letter: "1", to: &to}
					above = &NeighbourLetter{letter: "a", to: &to}
					root.AsNode().AddChild(first.AsNode())
					root.AsNode().AddChild(above.AsNode())
					for n := range 24 {
						nodes = append(nodes, &NeighbourLetter{letter: string(rune('A' + n)), to: &to})
						above.AsNode().AddChild(nodes[n].AsNode())
					}
					SceneTree.Add(root)
				case armed == 0:
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 20 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					armed = frame
					to.Reset()
					first.act = func() {
						// the engine processes these two, and the ninth.
						above.AsNode().RemoveChild(nodes[0].AsNode())
						above.AsNode().RemoveChild(nodes[1].AsNode())
					}
					at = nodes[8].AsNode()
					nodes[4].act = func() { change(at) }
				case frame < armed+2:
				default:
					orders[i] = to.String()
					for _, node := range nodes {
						if node.AsNode().GetParent() == Node.Nil {
							Object.Free(node.AsNode())
						}
					}
					Object.Free(root.AsNode())
					return false
				}
				return true
			})
			if wrong != "" {
				t.Error(wrong)
			}
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursFreed has a node free the one that the engine is at, or what that is
// below of. The engine isn't done with it, so it is to remain until that is.
func TestNeighboursFreed(t *testing.T) {
	registerNeighbourLetter.Do(func() { classdb.Register[NeighbourLetter]() })
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	for name, test := range map[string]struct {
		lose  []int // the nodes that are removed as the frame begins.
		by    int
		frees func(nodes []*NeighbourLetter, box, last *NeighbourLetter) *NeighbourLetter
	}{
		"by one after it":    {nil, 10, func(nodes []*NeighbourLetter, _, _ *NeighbourLetter) *NeighbourLetter { return nodes[8] }},
		"by one before it":   {[]int{0, 1}, 4, func(nodes []*NeighbourLetter, _, _ *NeighbourLetter) *NeighbourLetter { return nodes[8] }},
		"by another group":   {[]int{0, 1, 8, 16}, 4, func(_ []*NeighbourLetter, _, last *NeighbourLetter) *NeighbourLetter { return last }},
		"with what is above": {[]int{0, 1, 8, 16}, 4, func(_ []*NeighbourLetter, box, _ *NeighbourLetter) *NeighbourLetter { return box }},
		"not that one":       {nil, 10, func(nodes []*NeighbourLetter, _, _ *NeighbourLetter) *NeighbourLetter { return nodes[7] }},
	} {
		var orders [2]string
		for i, allowed := range []bool{false, true} {
			var to strings.Builder
			var root, first, above, box, last *NeighbourLetter
			var nodes []*NeighbourLetter
			var id Object.ID
			armed := 0 // frame
			wrong := neighbourFrames(func(frame int) bool {
				switch {
				case frame == 0:
					gd.NodeProcessing.Test(allowed, 16, 4, 8)
					letter := func(name string, parent *NeighbourLetter) *NeighbourLetter {
						node := &NeighbourLetter{letter: name, to: &to}
						if parent != nil {
							parent.AsNode().AddChild(node.AsNode())
						}
						return node
					}
					root = letter("r", nil)
					first = letter("1", root)
					above = letter("a", root)
					for n := range 24 {
						nodes = append(nodes, letter(string(rune('A'+n)), above))
					}
					box = letter("b", root)
					box.AsNode().SetProcess(false)
					last = letter("l", box)
					letter("z", root)
					SceneTree.Add(root)
				case armed == 0:
					if frame < 5 || allowed && gd.NodeProcessing.Taken() < 20 {
						if frame < 2000 {
							return true
						}
						t.Errorf("only %d nodes are processed here", gd.NodeProcessing.Taken())
					}
					armed = frame
					box.AsNode().SetProcess(false)
					to.Reset()
					first.act = func() {
						for _, i := range test.lose {
							above.AsNode().RemoveChild(nodes[i].AsNode())
						}
					}
					nodes[test.by].act = func() {
						node := test.frees(nodes, box, last)
						id = Object.Instance(node.AsObject()).ID()
						Object.Free(node.AsNode())
						if Object.InstanceIsValid(node.AsNode()) {
							t.Errorf("%s: the node is valid once it's freed", name)
						}
						if id.Instance() != Object.Nil {
							t.Errorf("%s: there is an instance once it's freed", name)
						}
						if held := gdunsafe.ObjectID(id).Object() != (gdunsafe.Object{}); held != (allowed && name != "not that one") {
							t.Errorf("%s: the engine still has the node: %v (list: %v)", name, held, allowed)
						}
					}
				case frame < armed+3:
				default:
					if id == 0 || gdunsafe.ObjectID(id).Object() != (gdunsafe.Object{}) || gd.Held(uint64(id)) {
						t.Errorf("%s: the node was not freed (list: %v)", name, allowed)
					}
					orders[i] = to.String()
					for _, i := range test.lose {
						Object.Free(nodes[i].AsNode())
					}
					Object.Free(root.AsNode())
					return false
				}
				return true
			})
			if wrong != "" {
				t.Error(wrong)
			}
		}
		if orders[0] != orders[1] {
			t.Errorf("%s: the order is %s, not %s", name, orders[1], orders[0])
		}
	}
}

// TestNeighboursStopped checks that nodes are processed again once they are told to,
// after every one of them was stopped, which leaves the engine with none that it
// would process the others with.
func TestNeighboursStopped(t *testing.T) {
	registerNeighbours.Do(func() { classdb.Register[NeighbourNode]() })
	registerNeighbourCount.Do(func() {
		classdb.Register[NeighbourCount]()
		classdb.Register[NeighbourAnimated]()
	})
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	const all = 100
	for _, started := range []int{1, 2, all} { // how many of them
		var above *NeighbourNode
		var nodes []*NeighbourCount
		at, taken := 0, 0
		wrong := neighbourFrames(func(frame int) bool {
			switch {
			case frame == 0:
				gd.NodeProcessing.Test(true, 16, 4, 16)
				above = &NeighbourNode{}
				for range all {
					nodes = append(nodes, &NeighbourCount{})
					above.AsNode().AddChild(nodes[len(nodes)-1].AsNode())
				}
				SceneTree.Add(above)
			case at == 0:
				if gd.NodeProcessing.Taken() < 90 && frame < 5000 {
					return true
				}
				at = frame
				for _, node := range nodes {
					node.AsNode().SetProcess(false)
				}
			case frame == at+10:
				for _, node := range nodes {
					node.count = 0
				}
				for _, node := range nodes[all-started:] {
					node.AsNode().SetProcess(true)
				}
			case frame == at+210:
				taken = gd.NodeProcessing.Taken()
				for i, node := range nodes {
					if want := map[bool]int{true: 200}[i >= all-started]; node.count != want {
						t.Errorf("%d started: node %d was processed %d times, instead of %d", started, i, node.count, want)
						if i > 3 {
							break
						}
					}
				}
				Object.Free(above.AsNode())
				return false
			}
			return true
		})
		if wrong != "" {
			t.Error(wrong)
		}
		if started == all && taken < 90 {
			t.Errorf("only %d nodes were processed here again", taken)
		}
	}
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
	wrong := neighbourFrames(func(frame int) bool {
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
	if wrong != "" {
		t.Error(wrong)
	}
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
		wrong := neighbourFrames(func(frame int) bool {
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
		if wrong != "" {
			t.Error(wrong)
		}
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
	// The search is done at once, or a step of it in every so many frames, which is
	// how it goes when the project is large or the computer slow.
	search := func(file, data string, every int) (found string) {
		neighbourFrames(func(frame int) bool {
			if file != "" && frame == 0 {
				if err := os.WriteFile(ProjectSettings.GlobalizePath(file), []byte(data), 0o644); err != nil {
					found = "nothing, " + err.Error()
					return false
				}
			}
			var done bool
			if every == 0 {
				found, done = gd.NodeProcessing.Search(true, time.Hour)
			} else {
				if frame%every != 0 {
					return true
				}
				found, done = gd.NodeProcessing.Search(frame == 0, 0)
			}
			if file != "" {
				path := ProjectSettings.GlobalizePath(file)
				// it can't be removed on Windows, or saved to by an editor.
				if files, err := os.ReadDir("/proc/self/fd"); err == nil {
					for _, fd := range files {
						if open, _ := os.Readlink("/proc/self/fd/" + fd.Name()); open == path {
							t.Errorf("%s is still open", file)
						}
					}
				}
				if !done {
					return true
				}
				if err := os.Remove(path); err != nil {
					t.Error(err)
				}
			}
			return !done
		})
		return found
	}
	gd.UsesGDScript = true
	if found := search("", "", 0); found == "" {
		t.Error("a program with the GDScript package has scripts")
	}
	gd.UsesGDScript = false
	if found := search("", "", 0); found != "" {
		t.Skipf("the project already has %s", found)
	}
	switch runtime.GOOS {
	case "js", "android", "ios":
		t.Skip("there is no writing to the project's files in a browser, or in an app")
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
		for _, every := range [...]int{0, 1, 3} {
			if found := search(test.file, test.data, every); found != test.want {
				t.Errorf("%s: found %q, not %q (a step every %d frames)", test.file, found, test.want, every)
			}
		}
	}
}
