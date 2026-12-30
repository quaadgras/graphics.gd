package classdb

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
)

// Neighbours are Go nodes that the engine would process one right after the
// other: siblings that are next to each other, have no children and have the
// same priority. Once there are many of them, the engine only processes the
// first few, and as it does the Process of the others is called from here. That
// is most of the time a scene of many small nodes spends on being processed, as
// the engine has to look at each node, and cross into Go for it.
//
// Nothing else changes: the nodes are processed in the order that the engine
// would have, as often, and with the same delta. What makes that possible is
// that the engine remains the one that decides. It keeps some of the nodes of
// each group (the anchors) and a group is processed as the engine comes to one
// of those. All nodes of a group inherit whether they can be processed, so that
// if the engine skips one (the scene is paused, say) it would skip each of them.
//
// The other nodes are not being processed as far as the engine is concerned
// (Node.set_process), so whoever asks the engine gets the wrong answer, and
// whoever has it stop processing one of them is not heard. Go goes through
// [gd.NodeProcessing] for these. A script doesn't, so none of this is done in a
// project that has any (see neighbours_scripts.go).
//
// Neither is it done under live reload (wasip1): the program that comes next would
// not know which of the nodes the engine doesn't process.
//
// GDDEBUG=noneighbours turns it off, and GDDEBUG=neighbours logs what is done.

// How long is spent on forming groups, each frame: this or a part of the time that
// it takes to process all nodes, if that is more. The engine moves the rest of its
// list for each node that it doesn't have to process anymore, so it is what most
// of the time goes to once there are many tens of thousands of them.
const (
	neighboursSpend = 500 * time.Microsecond
	neighboursShare = 8
)

var (
	neighboursFrom  = 256  // how many nodes with a Process there have to be, before any of this.
	neighboursLeast = 64   // how many there have to be next to each other.
	neighboursBlock = 1024 // there is an anchor in every so many nodes.

	debugNeighbours   = strings.Contains(","+os.Getenv("GDDEBUG")+",", ",neighbours,")
	neighboursAllowed = !strings.Contains(os.Getenv("GDDEBUG"), "noneighbours") && runtime.GOOS != "wasip1"
)

// neighbours is only used on the main thread, other than where it says so.
var neighbours struct {
	alive atomic.Int32 // instances of the classes with a Process, any thread.

	active bool // the nodes that the engine processes are being looked at.
	hooked bool // begin is called for each frame.

	// pass is the number of the current time that the engine processes all
	// nodes, or the last if it isn't at it (passing). It makes its copy of the
	// list of nodes to process right after begin.
	pass    uint32
	passing bool
	visited bool    // the engine has processed a node in this pass.
	at      uintptr // that node, or the last of the pass before.
	again   bool    // beginAgain is about to be called.
	delta   Float.X // of this pass

	last    *neighbourhood // which the node before was the last of, in this pass.
	spent   time.Duration  // on forming groups, in this pass.
	spend   time.Duration  // how much can be.
	began   time.Time      // this pass
	altered []uintptr      // instances that have come elsewhere in the order, during this pass.
	groups  []*neighbourhood
	orphans int // groups that are orphaned
	away    int // instances that are to be processed again as they enter a tree.

	parents map[Object.ID]*neighbourParent

	// listed counts the nodes that are neighbourListed, by listedAs. There are
	// few of these, so that for most nodes that the engine still processes this
	// tells that they aren't in a group. To look at the instance for that would
	// be to wait for memory that nothing else needs.
	listed [2048]uint32
}

// neighboursTest has how many nodes are added to a group, or taken, in a pass be
// up to chance rather than to the time that it takes.
var (
	neighboursTest *rand.Rand
	neighboursPace int // each more is half as many.

	neighboursTests uint64
)

func neighboursTook(start time.Time) time.Duration {
	if neighboursTest != nil {
		return 1
	}
	return time.Since(start)
}

func listedAs(self uintptr) uint32 { return uint32(self>>4) * 0x9E3779B1 >> 21 }

type neighbourParent struct {
	id       Object.ID
	children int64
	changed  bool // some were added, perhaps in between others.
	moved    bool // some were moved.
	walks    int  // how often it was moved, of late.
	retry    uint32
}

// node returns the parent, nil if it is gone.
func (parent *neighbourParent) node() Node.Advanced {
	node, _ := Object.As[Node.Instance](parent.id.Instance())
	return Node.Advanced(node)
}

// neighbourhood is a group of neighbours, in order.
type neighbourhood struct {
	parent   *neighbourParent
	priority int64
	watched  bool // parent tells of its changes.

	nodes []neighbour
	count int // of nodes that are not gone
	taken int // of nodes that the engine doesn't process
	young uint32

	pass uint32 // that next is of
	next int    // node to process

	anchors  bool // have to be looked at, before the next pass
	leaving  bool // some of the nodes are
	orphaned bool // not processed in this pass, as the anchors were lost first.
	doubt    bool // they were paused, disabled or the opposite in this pass.
	idle     bool // they can't be processed, as this pass begins.
}

type neighbour struct {
	tick func(unsafe.Pointer, Float.X)
	self unsafe.Pointer // the instance's word, which is pinned for as long as it is here.

	from    uint32 // pass that the engine processes it from, if it does.
	stopped uint32 // pass that it was stopped in, if it was in one.
	state   neighbourState
	was     neighbourState // before it was stopped
	leaving bool
	anchor  bool // the engine keeps on processing it
}

type neighbourState uint8

const (
	neighbourGone    neighbourState = iota // left the tree, or the group
	neighbourListed                        // processed by the engine
	neighbourTaken                         // processed here
	neighbourStopped                       // not processed: SetProcess(false)
	neighbourGiven                         // was taken, and is processed by the engine from the next pass on
)

// neighbourClasses are the engine's classes that do nothing in a frame of their
// own accord. Others do so right before the Process of the class that extends
// them (an AnimatedSprite2D goes to its next frame, say), which then has to be
// called right after, by the engine.
var neighbourClasses = []string{
	"Node", "CanvasItem", "CanvasLayer",
	"Node2D", "Sprite2D", "Polygon2D", "Line2D", "Marker2D", "MeshInstance2D", "MultiMeshInstance2D",
	"PointLight2D", "DirectionalLight2D", "LightOccluder2D",
	"Area2D", "StaticBody2D", "AnimatableBody2D", "CharacterBody2D", "RigidBody2D", "CollisionShape2D",
	"Node3D", "MeshInstance3D", "MultiMeshInstance3D", "Sprite3D", "Label3D", "Marker3D", "Decal",
	"OmniLight3D", "SpotLight3D", "DirectionalLight3D",
	"Area3D", "StaticBody3D", "AnimatableBody3D", "CharacterBody3D", "RigidBody3D", "CollisionShape3D",
	"Control", "ColorRect", "TextureRect", "NinePatchRect", "Panel", "Label",
}

// neighbourly is what an instance knows of its group.
type neighbourly struct {
	group *neighbourhood
	index int32
	away  bool // to be processed again as it enters a tree.
}

// processNeighbours is what the engine calls the _process of a node with, once
// neighbours are being looked for.
func processNeighbours(pv *pinnedVirtualFunc, instance uintptr, delta Float.X) {
	neighbours.visited, neighbours.at = true, instance
	if neighbours.listed[listedAs(instance)] == 0 && neighbours.orphans == 0 {
		pv.tick(unsafe.Pointer(instance), delta)
		gdreference.Barrier()
		if neighbours.spent < neighbours.spend && neighbours.pass >= pv.retry && threadcheck.Main() {
			neighbours.delta = delta
			if impl := instances.Get(instance); impl != nil {
				settleNeighbour(pv, impl)
			}
		} else if neighbours.last != nil && threadcheck.Main() {
			neighbours.last = nil
		}
		return
	}
	impl := instances.Get(instance)
	if impl == nil {
		return
	}
	if neighbours.orphans > 0 && neighbours.passing && threadcheck.Main() {
		catchUpBefore(impl)
	}
	if group := impl.neighbourly.group; group != nil {
		index := int(impl.neighbourly.index)
		if node := &group.nodes[index]; !neighbours.passing || node.state != neighbourListed || node.from > neighbours.pass ||
			group.pass == neighbours.pass && index < group.next {
			// it isn't the engine processing all nodes, but something that
			// notifies this one.
			node.tick(node.self, delta)
			gdreference.Barrier()
			return
		}
		for !group.process(index, delta) {
		}
	} else {
		pv.tick(unsafe.Pointer(instance), delta)
		gdreference.Barrier()
	}
	if threadcheck.Main() {
		neighbours.delta = delta
		settleNeighbour(pv, impl)
	}
}

// process the nodes up to the next one that the engine is going to process,
// after the node at index, that it is processing now. It returns false if one of
// them panicked, to be called again for the others.
func (group *neighbourhood) process(index int, delta Float.X) (done bool) {
	defer gd.Recover()
	pass := neighbours.pass
	if group.pass != pass {
		group.pass, group.next = pass, 0
	}
	seen := ring.Main.Head()
	main := threadcheck.Main()
	for group.next < len(group.nodes) {
		i := group.next
		node := &group.nodes[i]
		if node.state != neighbourTaken || group.doubt {
			switch node.state {
			case neighbourTaken:
				if !node.node().CanProcess() {
					group.next++
					continue
				}
			case neighbourListed:
				// The engine comes to each of these by itself, perhaps later
				// than to this one if they were moved.
				if node.from > pass || i < index || i > index && node.leaving && !node.due() {
					group.next++
					continue
				}
				if i > index {
					return true
				}
			case neighbourGiven:
				if !node.due() {
					group.next++
					continue
				}
			default:
				group.next++
				continue
			}
		}
		group.next++
		node.tick(node.self, delta)
		if main {
			gdreference.Barrier()
			seen = finishCalls(seen)
		}
	}
	return true
}

func (node *neighbour) instance() *instanceImplementation {
	return instances.Get(uintptr(node.self))
}

func (node *neighbour) node() Node.Instance {
	val, ok := node.instance().Interface()
	if !ok {
		return Node.Nil
	}
	return nodeOf(val)
}

func nodeOf(val any) Node.Instance {
	if val, ok := val.(interface{ AsNode() Node.Instance }); ok {
		return val.AsNode()
	}
	return Node.Nil
}

// due reports whether the engine would process the node.
func (node *neighbour) due() bool {
	n := node.node()
	return n != Node.Nil && n.IsInsideTree() && engineIsProcessing(n) && n.CanProcess()
}

// direct is set while it is the engine that is called.
var neighbourDirect bool

func engineSetProcess(node Node.Instance, enable bool) {
	neighbourDirect = true
	node.SetProcess(enable)
	neighbourDirect = false
}

func engineIsProcessing(node Node.Instance) bool {
	neighbourDirect = true
	defer func() { neighbourDirect = false }()
	return node.IsProcessing()
}

// settleNeighbour adds a node that the engine has just processed to a group, or
// has the engine leave it to its group.
func settleNeighbour(pv *pinnedVirtualFunc, impl *instanceImplementation) {
	n := &neighbours
	if !neighboursAllowed {
		return
	}
	group := impl.neighbourly.group
	if group == nil {
		if n.pass < pv.retry || n.spent >= n.spend || !n.passing {
			n.last = nil
			return
		}
		start := time.Now()
		group = joinNeighbours(pv, impl)
		n.spent += neighboursTook(start)
		if group == nil {
			// don't keep on looking at nodes of a class that has none.
			if pv.failed++; pv.failed >= 64 {
				pv.failed, pv.retry = 0, n.pass+512
			}
			n.last = nil
			return
		}
		pv.failed = 0
	}
	n.last = nil
	if group.next == len(group.nodes) {
		n.last = group
	}
	index := int(impl.neighbourly.index)
	if index >= len(group.nodes) || group.nodes[index].state != neighbourListed || group.nodes[index].leaving || group.nodes[index].anchor {
		return
	}
	if len(group.nodes) < neighboursLeast || n.spent >= n.spend {
		return
	}
	start := time.Now()
	if !group.watched {
		group.watch()
		if group.walk(); impl.neighbourly.group != group {
			n.last = nil
			n.spent += neighboursTook(start)
			return
		}
	}
	node := &group.nodes[index]
	val, ok := impl.Interface()
	if !ok {
		return
	}
	group.become(node, neighbourTaken)
	engineSetProcess(nodeOf(val), false)
	ring.Main.Flush() // the engine has to look for it in its list, which counts.
	n.spent += neighboursTook(start)
}

// joinNeighbours returns the group that a node is added to, nil if it can't have
// one. The node has just been processed.
func joinNeighbours(pv *pinnedVirtualFunc, impl *instanceImplementation) *neighbourhood {
	n := &neighbours
	val, ok := impl.Interface()
	if !ok || impl.freed {
		return nil
	}
	instance := nodeOf(val)
	if instance == Node.Nil || !instance.IsInsideTree() {
		return nil
	}
	node := Node.Advanced(instance)
	if node.GetChildCount(true) != 0 ||
		node.GetProcessMode() != Node.ProcessModeInherit ||
		node.GetProcessThreadGroup() != Node.ProcessThreadGroupInherit ||
		!engineIsProcessing(instance) ||
		gd.ObjectGetScript(instance.AsObject()[0]).Type() != variant.TypeNil {
		return nil
	}
	above := instance.GetParent()
	if above == Node.Nil {
		return nil
	}
	id := Object.Instance(above.AsObject()).ID()
	parent := n.parents[id]
	if parent == nil {
		parent = &neighbourParent{id: id}
		n.parents[id] = parent
	}
	if n.pass < parent.retry {
		return nil
	}
	priority := node.GetProcessPriority()
	group := n.last
	if group == nil || group.parent != parent || group.priority != priority || !group.precedes(node.GetIndex(true)) {
		group = &neighbourhood{parent: parent, priority: priority, young: n.pass, pass: n.pass}
		n.groups = append(n.groups, group)
	}
	impl.neighbourly.group = group
	impl.neighbourly.index = int32(len(group.nodes))
	group.nodes = append(group.nodes, neighbour{
		tick: pv.tick, self: unsafe.Pointer(impl.id),
		anchor: len(group.nodes) < 2 || len(group.nodes)%neighboursBlock == 0,
	})
	group.become(&group.nodes[len(group.nodes)-1], neighbourListed)
	group.count++
	group.next = len(group.nodes)
	return group
}

// become changes the state of a node in the group.
func (group *neighbourhood) become(node *neighbour, state neighbourState) {
	switch node.state {
	case neighbourTaken:
		group.taken--
	case neighbourListed:
		neighbours.listed[listedAs(uintptr(node.self))]--
	}
	switch node.state = state; state {
	case neighbourTaken:
		group.taken++
	case neighbourListed:
		neighbours.listed[listedAs(uintptr(node.self))]++
	}
}

// precedes reports whether index is the one after that of the last node.
func (group *neighbourhood) precedes(index int64) bool {
	for i := len(group.nodes) - 1; i >= 0; i-- {
		if node := &group.nodes[i]; node.state != neighbourGone {
			return Node.Advanced(node.node()).GetIndex(true)+1 == index
		}
	}
	return false
}

// watch has the parent tell of nodes that are added to, removed from or moved
// within its children.
func (group *neighbourhood) watch() {
	group.watched = true
	parent := group.parent
	for _, other := range neighbours.groups {
		if other != group && other.parent == parent && other.watched {
			return
		}
	}
	if parent.children != 0 {
		return // from an earlier group.
	}
	node := parent.node()
	parent.children = node.GetChildCount(true)
	Node.Instance(node).OnChildOrderChanged(func() {
		children := parent.node().GetChildCount(true)
		switch {
		case children > parent.children:
			parent.changed = true
		case children == parent.children:
			parent.moved = true
		}
		parent.children = max(children, 1)
		beforePass()
	})
}

// beginNeighbours is called right before the engine processes all nodes.
func beginNeighbours() {
	n := &neighbours
	n.pass++
	n.passing, n.visited, n.at = true, false, 0
	n.altered = n.altered[:0]
	n.last = nil
	n.spent = 0
	n.began = time.Now()
	if neighboursTest != nil {
		n.spend = time.Duration(neighboursTest.IntN(4) * (1 + neighboursTest.IntN(1+int(n.alive.Load())>>neighboursPace)))
	}
	for i := 0; i < len(n.groups); i++ { // splitting a group adds one.
		n.groups[i].begin()
	}
	for _, parent := range n.parents {
		parent.changed, parent.moved = false, false
		if n.pass%64 == 0 {
			parent.walks = 0
		}
	}
	kept := n.groups[:0]
	for _, group := range n.groups {
		if group.count > 0 && len(group.nodes) > 0 {
			kept = append(kept, group)
		}
	}
	clear(n.groups[len(kept):])
	n.groups = kept
	if debugNeighbours && n.pass%128 == 0 {
		nodes, taken := 0, 0
		for _, group := range n.groups {
			nodes, taken = nodes+group.count, taken+group.taken
		}
		logNeighbours(fmt.Sprintf("frame %d: %d of %d nodes are processed from here, %d groups have %d", n.pass, taken, n.alive.Load(), len(n.groups), nodes))
	}
	if n.pass%256 == 0 {
		for id := range n.parents {
			if id.Instance() == Object.Nil {
				delete(n.parents, id)
			}
		}
	}
}

// beforePass is called for what beginNeighbours has to know of. If that has been
// called, but the engine is still at the other calls that were deferred to before
// it processes the nodes, then it's called again after those.
func beforePass() {
	n := &neighbours
	if !n.passing || n.visited || n.again {
		return
	}
	n.again = true
	again := gd.NewCallable(func() {
		n.again = false
		if n.passing && !n.visited {
			beginNeighbours()
		}
	})
	again.CallDeferred()
}

// endNeighbours is called right after the engine has processed the nodes.
//
//go:linkname endNeighbours
func endNeighbours() {
	n := &neighbours
	if n.orphans > 0 && threadcheck.Main() {
		catchUpBefore(nil)
	}
	if n.passing {
		n.spend = max(neighboursSpend, (time.Since(n.began)-n.spent)/neighboursShare)
	}
	n.passing = false
	if !neighboursAllowed {
		n.active = n.active && len(n.groups) > 0
		return
	}
	if !threadcheck.Main() {
		return
	}
	switch alive := n.alive.Load(); {
	case !n.active && int(alive) >= neighboursFrom:
		if !checkForScripts() {
			return
		}
		tree, ok := Object.As[SceneTree.Instance](Engine.GetMainLoop())
		if !ok || Engine.IsEditorHint() {
			neighboursAllowed = false
			return
		}
		if !n.hooked {
			// Deferred, as the engine has the calls that were deferred before
			// then made in between the signal and processing the nodes.
			tree.OnProcessFrame(beginNeighbours, Signal.Deferred)
			n.hooked = true
			linkQuietMethods()
			n.parents = make(map[Object.ID]*neighbourParent)
			gd.NodeProcessing.Set = setNeighbourProcess
			gd.NodeProcessing.Is = isNeighbourProcessing
			gd.NodeProcessing.Release = releaseNeighbour
			gd.NodeProcessing.Moves = alterNeighbour
			gd.NodeProcessing.Off = neighboursOff
		}
		n.active = true
	case n.active && int(alive) < neighboursFrom/2 && len(n.groups) == 0:
		n.active = false
	}
}

// neighboursOff has the engine process every node again, for good.
func neighboursOff(because string) {
	if !neighboursAllowed {
		return
	}
	neighboursAllowed = false
	logNeighbours("off, because of " + because)
	if !threadcheck.Main() {
		return // which is done before the next pass, then.
	}
	for _, group := range neighbours.groups {
		group.disband()
	}
}

func init() {
	gd.NodeProcessing.Test = func(allowed bool, from, least, block int) {
		neighboursAllowed, scripts.finished = allowed, true
		neighboursFrom, neighboursLeast, neighboursBlock = from, least, block
		if neighboursTest = nil; allowed {
			neighboursTests++
			neighboursTest = rand.New(rand.NewPCG(uint64(from), neighboursTests))
			neighboursPace = 4 + neighboursTest.IntN(5)
		}
	}
	gd.NodeProcessing.Quiet = linkQuietMethods
	gd.NodeProcessing.Search = func() string {
		allowed := neighboursAllowed
		scripts.started, scripts.finished, scripts.found = false, false, ""
		for !checkForScripts() && scripts.found == "" {
		}
		neighboursAllowed, scripts.finished = allowed, true
		return scripts.found
	}
	gd.NodeProcessing.Taken = func() (taken int) {
		for _, group := range neighbours.groups {
			taken += group.taken
		}
		return taken
	}
}

func logNeighbours(text string) {
	if debugNeighbours {
		os.Stderr.WriteString("[neighbours] " + text + "\n")
	}
}

// begin a pass.
func (group *neighbourhood) begin() {
	if group.orphaned {
		group.orphaned = false
		neighbours.orphans--
	}
	if group.count == 0 {
		return
	}
	group.doubt = false
	if !neighboursAllowed && !group.leaving {
		group.disband()
	}
	if group.leaving {
		group.leaving = false
		var gaps []int
		for i := range group.nodes {
			if group.nodes[i].leaving {
				group.drop(i)
				gaps = append(gaps, i)
			}
		}
		group.splitAfter(gaps)
	}
	if group.watched && (group.parent.changed || group.parent.moved) {
		if group.parent.moved || !group.together() {
			if group.parent.walks++; group.parent.walks > 16 {
				// they are moved about all the time.
				group.parent.retry = neighbours.pass + 1024
				group.disband()
				group.begin()
				return
			}
			group.walk()
		}
	}
	if gone := len(group.nodes) - group.count; gone > 64 && gone > len(group.nodes)/4 {
		group.compact()
	}
	if group.anchors {
		group.anchor()
	}
	if group.taken == 0 && len(group.nodes) < neighboursLeast && neighbours.pass-group.young > 128 {
		// there are too few of them.
		for i := range group.nodes {
			if group.nodes[i].state != neighbourGone {
				group.drop(i)
			}
		}
		group.parent.retry = neighbours.pass + 512
	}
	if group.taken > 0 {
		parent := group.parent.node()
		group.idle = parent == (Node.Advanced{}) || !parent.CanProcess()
	}
}

// together reports whether there is nothing in between the nodes, which has
// their indices add up.
func (group *neighbourhood) together() bool {
	var first, last *neighbour
	for i := range group.nodes {
		if group.nodes[i].state != neighbourGone {
			first = &group.nodes[i]
			break
		}
	}
	for i := len(group.nodes) - 1; i >= 0; i-- {
		if group.nodes[i].state != neighbourGone {
			last = &group.nodes[i]
			break
		}
	}
	return first != nil && Node.Advanced(last.node()).GetIndex(true)-Node.Advanced(first.node()).GetIndex(true) == int64(group.count-1)
}

// walk splits the group where its nodes are not next to each other.
func (group *neighbourhood) walk() {
	var gaps []int
	previous := int64(-1)
	for i := range group.nodes {
		if group.nodes[i].state == neighbourGone {
			continue
		}
		index := Node.Advanced(group.nodes[i].node()).GetIndex(true)
		if previous >= 0 && index != previous+1 {
			gaps = append(gaps, i-1)
		}
		previous = index
	}
	group.splitAfter(gaps)
}

// splitAfter splits the group after each of the nodes, which are in order.
func (group *neighbourhood) splitAfter(gaps []int) {
	for _, gap := range slices.Backward(gaps) {
		group.split(gap)
	}
}

// split makes a group of its own of the nodes after index.
func (group *neighbourhood) split(index int) {
	if !slices.ContainsFunc(group.nodes[index+1:], func(node neighbour) bool { return node.state != neighbourGone }) {
		return
	}
	rest := &neighbourhood{
		parent: group.parent, priority: group.priority, watched: group.watched, young: neighbours.pass,
		nodes: append([]neighbour(nil), group.nodes[index+1:]...),
		pass:  group.pass, next: max(0, group.next-index-1),
		anchors: true, leaving: false,
	}
	clear(group.nodes[index+1:])
	group.nodes = group.nodes[:index+1]
	group.anchors = true
	for i := range rest.nodes {
		node := &rest.nodes[i]
		if node.state == neighbourGone {
			continue
		}
		impl := node.instance()
		impl.neighbourly.group, impl.neighbourly.index = rest, int32(i)
		rest.count++
		group.count--
		rest.leaving = rest.leaving || node.leaving
		if node.state == neighbourTaken {
			rest.taken++
			group.taken--
		}
	}
	neighbours.groups = append(neighbours.groups, rest)
}

// drop a node from the group.
func (group *neighbourhood) drop(index int) {
	node := &group.nodes[index]
	if node.state == neighbourGone {
		return
	}
	node.instance().neighbourly = neighbourly{}
	group.become(node, neighbourGone)
	*node = neighbour{}
	group.count--
}

func (group *neighbourhood) compact() {
	kept := group.nodes[:0]
	for i := range group.nodes {
		if group.nodes[i].state == neighbourGone {
			continue
		}
		group.nodes[i].instance().neighbourly.index = int32(len(kept))
		kept = append(kept, group.nodes[i])
	}
	clear(group.nodes[len(kept):])
	group.nodes = kept
	group.anchors = true
}

// anchor picks the nodes that the engine keeps on processing: the first two, so
// that one can leave as the engine is about to come to it, and one in each block.
func (group *neighbourhood) anchor() {
	group.anchors = false
	for i := range group.nodes {
		group.nodes[i].anchor = false
	}
	anchor := func(from, to int) int {
		for i := from; i < min(to, len(group.nodes)); i++ {
			node := &group.nodes[i]
			switch node.state {
			case neighbourGone, neighbourStopped:
				continue
			case neighbourTaken:
				group.become(node, neighbourListed)
				node.from = neighbours.pass
				engineSetProcess(node.node(), true)
			}
			node.anchor = true
			return i
		}
		return to
	}
	first := anchor(0, len(group.nodes))
	anchor(first+1, len(group.nodes))
	for from := neighboursBlock; from < len(group.nodes); from += neighboursBlock {
		anchor(from, from+neighboursBlock)
	}
}

// give the node at index to the engine, from the next pass on.
func (group *neighbourhood) give(index int) {
	node := &group.nodes[index]
	node.leaving = true
	group.leaving = true
	beforePass()
	switch node.state {
	case neighbourTaken:
		group.become(node, neighbourGiven)
		engineSetProcess(node.node(), true)
	case neighbourListed:
		group.lost()
	}
}

// disband has the engine process each of the nodes, from the next pass on.
func (group *neighbourhood) disband() {
	for i := range group.nodes {
		if group.nodes[i].state != neighbourGone && !group.nodes[i].leaving {
			group.give(i)
		}
	}
}

// lost is called as an anchor may not be processed by the engine after all. If
// it was the last one, the nodes that it was to have processed are made up for.
func (group *neighbourhood) lost() {
	group.anchors = true
	beforePass()
	if !neighbours.passing || group.pass == neighbours.pass && group.next >= len(group.nodes) {
		return
	}
	if group.taken == 0 && !group.leaving {
		return
	}
	if group.idle && !group.doubt || group.doubt && group.passed() {
		return // the engine skips them, or has.
	}
	next := group.next
	if group.pass != neighbours.pass {
		next = 0
	}
	for i := next; i < len(group.nodes); i++ {
		node := &group.nodes[i]
		if node.state == neighbourListed && node.from <= neighbours.pass && (!node.leaving || node.due()) {
			return
		}
	}
	if !group.orphaned {
		group.orphaned = true
		neighbours.orphans++
	}
}

// passed reports whether the engine is at a node that comes after the group.
func (group *neighbourhood) passed() bool {
	impl := instances.Get(neighbours.at)
	if impl == nil {
		return false
	}
	val, ok := impl.Interface()
	if !ok {
		return false
	}
	at := nodeOf(val)
	i := slices.IndexFunc(group.nodes, func(node neighbour) bool { return node.state != neighbourGone && node.node().IsInsideTree() })
	return i >= 0 && at != Node.Nil && at.IsInsideTree() && processedBefore(group.nodes[i].node(), at)
}

// catchUpBefore processes the nodes of groups that the engine isn't going to come
// to, as each of the anchors was lost before it did. Those are processed once the
// engine is at a node that comes after them, or has processed all (nil).
//
// Where that is was up to what the order was as the frame began. So a node that
// was given another priority since, or moved, doesn't tell. The engine may come to
// nodes that they were to be processed before, until it's at one that does.
func catchUpBefore(impl *instanceImplementation) {
	var at Node.Instance
	if impl != nil {
		if slices.Contains(neighbours.altered, impl.id) {
			return
		}
		val, ok := impl.Interface()
		if !ok {
			return
		}
		at = nodeOf(val)
	}
	for {
		var next *neighbourhood
		var first Node.Instance
		for _, group := range neighbours.groups {
			if !group.orphaned {
				continue
			}
			i := slices.IndexFunc(group.nodes, func(node neighbour) bool { return node.state != neighbourGone })
			if i < 0 {
				group.orphaned = false
				neighbours.orphans--
				continue
			}
			node := group.nodes[i].node()
			if (at == Node.Nil || processedBefore(node, at)) && (next == nil || processedBefore(node, first)) {
				next, first = group, node
			}
		}
		if next == nil {
			return
		}
		next.orphaned = false
		neighbours.orphans--
		if at == Node.Nil && next.doubt {
			continue // they were paused after the last node that was processed.
		}
		for !next.process(len(next.nodes), neighbours.delta) {
		}
	}
}

// processedBefore reports whether the engine processes a before b.
func processedBefore(a, b Node.Instance) bool {
	if first, second := a.ProcessPriority(), b.ProcessPriority(); first != second {
		return first < second
	}
	return Node.Advanced(b).IsGreaterThan(a.AsNode())
}

// notified is called for the notifications of an instance that is a neighbour,
// or was one.
func (instance *instanceImplementation) notified(what Object.Notification) {
	at := &instance.neighbourly
	switch what {
	case Node.NotificationEnterTree:
		if at.away {
			at.away = false
			neighbours.away--
			if val, ok := instance.Interface(); ok {
				engineSetProcess(nodeOf(val), true)
			}
		}
	case Node.NotificationExitTree:
		instance.leaveNeighbours(true)
	case Node.NotificationChildOrderChanged:
		if at.group != nil {
			at.group.give(int(at.index)) // it has a child, that may come after it.
		}
	case Node.NotificationPaused, Node.NotificationUnpaused, Node.NotificationDisabled, Node.NotificationEnabled:
		if at.group == nil {
			return
		}
		if val, ok := instance.Interface(); ok && Node.Advanced(nodeOf(val)).GetProcessMode() != Node.ProcessModeInherit {
			at.group.give(int(at.index)) // it is just this one.
		} else {
			at.group.doubt = neighbours.passing
		}
	}
}

// leaveNeighbours is called as an instance leaves the tree, or is freed.
func (instance *instanceImplementation) leaveNeighbours(exits bool) {
	at := &instance.neighbourly
	if at.away && !exits {
		at.away = false
		neighbours.away--
	}
	group := at.group
	if group == nil {
		return
	}
	state := group.nodes[at.index].state
	group.drop(int(at.index))
	switch state {
	case neighbourTaken:
		if exits {
			at.away = true
			neighbours.away++
		}
	case neighbourListed:
		group.lost()
	}
}

func neighbourOf(node [1]gdreference.Object) *instanceImplementation {
	if neighbourDirect || len(neighbours.groups) == 0 && neighbours.away == 0 || !threadcheck.Main() {
		return nil
	}
	raw := gdreference.GetObject(node[0])
	impl := instances.Get(uintptr(objectInstanceID(gdcast.To[uintptr](raw))))
	if impl == nil || impl.neighbourly.group == nil && !impl.neighbourly.away {
		return nil
	}
	return impl
}

// setNeighbourProcess is Node.set_process, it returns true if that is all.
func setNeighbourProcess(object [1]gdreference.Object, enable bool) bool {
	impl := neighbourOf(object)
	if impl == nil {
		return false
	}
	if impl.neighbourly.away {
		if !enable {
			impl.neighbourly.away = false
			neighbours.away--
		}
		return true
	}
	group := impl.neighbourly.group
	node := &group.nodes[impl.neighbourly.index]
	if node.state == neighbourGiven {
		return false
	}
	if enable {
		if node.state != neighbourStopped {
			return node.state == neighbourTaken
		}
		if neighbours.passing && node.stopped == neighbours.pass {
			// the engine would never have known.
			group.become(node, node.was)
			return node.state == neighbourTaken
		}
		group.become(node, neighbourListed)
		node.from = neighbours.pass + 1
		return false
	}
	if node.state == neighbourStopped {
		return true
	}
	was := node.state
	group.become(node, neighbourStopped)
	node.was, node.stopped = was, 0
	if neighbours.passing {
		node.stopped = neighbours.pass
	}
	if was == neighbourTaken {
		return true
	}
	group.lost()
	return false
}

func isNeighbourProcessing(object [1]gdreference.Object) (processing, known bool) {
	impl := neighbourOf(object)
	if impl == nil {
		return false, false
	}
	if impl.neighbourly.away {
		return true, true
	}
	switch impl.neighbourly.group.nodes[impl.neighbourly.index].state {
	case neighbourTaken:
		return true, true
	case neighbourStopped:
		return false, true
	}
	return false, false
}

// alterNeighbour is called as a node is about to come elsewhere in the order.
func alterNeighbour(object [1]gdreference.Object) {
	if !neighbours.passing || neighbourDirect || !threadcheck.Main() {
		return
	}
	if id := uintptr(objectInstanceID(gdcast.To[uintptr](gdreference.GetObject(object[0])))); id != 0 {
		neighbours.altered = append(neighbours.altered, id)
	}
}

func releaseNeighbour(object [1]gdreference.Object) {
	alterNeighbour(object)
	impl := neighbourOf(object)
	if impl == nil {
		return
	}
	if impl.neighbourly.away {
		impl.neighbourly.away = false
		neighbours.away--
		if val, ok := impl.Interface(); ok {
			engineSetProcess(nodeOf(val), true)
		}
		return
	}
	impl.neighbourly.group.give(int(impl.neighbourly.index))
}
