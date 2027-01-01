package gd

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/ring"
	"graphics.gd/variant"
	StringType "graphics.gd/variant/String"
)

// NodeProcessing is how classdb hears what Go is about to do with the
// processing of a node. It calls the Process of neighbouring Go nodes itself,
// from a list, in which case the engine has been told not to process them (see
// classdb/neighbours.go). Its functions are nil in a program without classdb,
// and don't change once it runs, as any thread may call them.
//
// The list is the main thread's, though. So a goroutine of the program's own has
// the main thread make the whole call (see [Elsewhere]) and not just the engine's
// part of it: the list has to hear of these in the order that they are made in.
// It has to do so before there is a list too, as there may be one by the time that
// the main thread gets to it.
var NodeProcessing struct {
	// Set is called for Node.set_process and reports whether that is all there
	// is to do, else the engine has to be called.
	Set func(node [1]gdreference.Object, enable bool) (done bool)
	// Is reports whether a node is processing, if the engine doesn't know.
	Is func(node [1]gdreference.Object) (processing, known bool)
	// Release has the engine process the node, as something is about to change
	// that only the engine knows how to take into account.
	Release func(node [1]gdreference.Object)
	// Below has the engine process the nodes below this one, as they may be on
	// another thread from now on.
	Below func(node [1]gdreference.Object)
	// Moves is called as a node is about to be moved within its parent.
	Moves func(node [1]gdreference.Object)
	// Hold is called on the main thread before an object is freed, and reports
	// whether that is done later, as the engine is still at it.
	Hold func(raw gdunsafe.Object) bool
	// Off has the engine process every node again, from then on, because of
	// something that can't be taken into account.
	Off func(because string)

	// Scripted is called on the main thread once [ScriptHeard] is 2.
	Scripted func()

	// Test has it done, or not, whatever is in the project, from so many nodes
	// on, in groups of at least so many. Taken returns how many nodes are not
	// processed by the engine, Quiet the methods that it was expected to have but
	// has not, and Wrong what was found to be wrong with the list since Test, which
	// has no script be known of that was loaded before. Search returns what there is
	// that the list can't be there with, or "". Named is the script that there is in a
	// folder, it is only there in a browser.
	Test   func(allowed bool, from, least, block int)
	Taken  func() int
	Wrong  func() string
	Quiet  func() []string
	Search func() string
	Named  func(within string) string
}

// UsesGDScript is set by the GDScript package: the program that imports it can
// make scripts that are not loaded from any file.
var UsesGDScript bool

// ScriptHeard is 2 once the engine has been asked for a script, by any thread, and
// 3 after the main thread has gone by that.
var ScriptHeard atomic.Uint32

// LoadsDone is called before something that was loaded gets used, or right after it
// has been loaded, as it may be a script or have one: if the main thread loaded it
// then it knows of that, but not if another did.
func LoadsDone() {
	switch {
	case ScriptHeard.Load() != 2 || NodeProcessing.Scripted == nil:
	case Elsewhere():
		LaterStatic(func() {
			NodeProcessing.Scripted()
			ring.Main.Flush() // which is before the call that this is about.
		})
	default:
		NodeProcessing.Scripted()
	}
}

// Loads is called with the path of what Go is about to load. It only matters in a
// browser, where nothing is heard of the scripts that come with it: those of the
// project are known, but not what there is anywhere else.
func Loads(path StringType.Readable) {
	if runtime.GOOS != "js" {
		return
	}
	switch name := path.String(); {
	case strings.HasPrefix(name, "res://"), strings.HasPrefix(name, "uid://"):
	case strings.Contains(name, "://"), strings.HasPrefix(name, "/"):
		nodeProcessingOff("what may be in " + name)
	}
}

// LoadsPack is called before more files are added to those of the project, which
// matters as it does for [Loads].
func LoadsPack() {
	if runtime.GOOS == "js" {
		nodeProcessingOff("what may be in another pack")
	}
}

// LoadsExtension is called before an extension is loaded: what is in that may use
// the processing of nodes as a script would.
func LoadsExtension() { nodeProcessingOff("another extension being loaded") }

// NodeProcessByText is called with an expression that the engine is going to
// evaluate, which can call the methods of a node.
func NodeProcessByText(expression string) {
	for _, name := range []string{"process", "script", "call", "set(", "set_deferred"} {
		if strings.Contains(strings.ReplaceAll(expression, " ", ""), name) {
			nodeProcessingOff("the expression " + expression)
			return
		}
	}
}

// SetNodeProcess is called before Node.set_process, which is not called if it
// returns true.
func SetNodeProcess(node [1]gdreference.Object, enable bool) bool {
	return NodeProcessing.Set != nil && NodeProcessing.Set(node, enable)
}

// IsNodeProcessing is asked before Node.is_processing.
func IsNodeProcessing(node [1]gdreference.Object) (processing, known bool) {
	if NodeProcessing.Is == nil {
		return false, false
	}
	return NodeProcessing.Is(node)
}

// ReleaseNodeProcess is called before anything else that changes when, or
// whether, a node is processed.
func ReleaseNodeProcess(node [1]gdreference.Object) {
	if NodeProcessing.Release != nil {
		NodeProcessing.Release(node)
	}
}

// NodeMoves is called before Node.move_child.
func NodeMoves(node [1]gdreference.Object) {
	if NodeProcessing.Moves != nil {
		NodeProcessing.Moves(node)
	}
}

// NodeThreads is called before Node.set_process_thread_group.
func NodeThreads(node [1]gdreference.Object) {
	ReleaseNodeProcess(node)
	if NodeProcessing.Below != nil {
		NodeProcessing.Below(node)
	}
}

// ReleaseNodeProcessFor does so if a method or property that is asked for by its
// name is one of those. A goroutine of the program's own has the main thread do
// it, right before the call.
func ReleaseNodeProcessFor(node gdreference.Object, name string) {
	switch {
	case !ProcessingByName(name) || Elsewhere():
	case strings.Contains(name, "thread_group"):
		NodeThreads([1]gdreference.Object{node})
	default:
		ReleaseNodeProcess([1]gdreference.Object{node})
	}
}

// SetNodeProcessByName is [SetNodeProcess] for a method that is asked for by its
// name, if it is the one. It is to be called on the main thread.
func SetNodeProcessByName(node gdreference.Object, method string, args []Variant) (done, known bool) {
	if method != "set_process" || len(args) != 1 || args[0].Type() != variant.TypeBool {
		return false, false
	}
	return SetNodeProcess([1]gdreference.Object{node}, args[0].Bool()), true
}

// ProcessingByName reports whether a method or property with the name may change
// how a node is processed.
func ProcessingByName(name string) bool {
	return strings.Contains(name, "process") || strings.Contains(name, "script") || strings.HasPrefix(name, "call") || name == "set" || name == "set_deferred"
}

// NodeProcessByName is called with the name of a method that is about to be called,
// or a property that is set, for a number of nodes or at a later time.
func NodeProcessByName(name string) {
	if ProcessingByName(name) {
		nodeProcessingOff(name + " being used by its name")
	}
}

// NodeProcessByCall is called with what a method that is asked for by its name is
// given: if it takes the name of another, then it is as if that was used.
func NodeProcessByCall(method string, args []Variant) {
	var used func(name string)
	switch method {
	case "call_group", "call_group_flags", "propagate_call", "call_deferred_thread_group", "call_thread_safe",
		"set_group", "set_group_flags", "set_deferred_thread_group", "set_thread_safe",
		"tween_property", "add_do_property", "add_undo_property":
		used = NodeProcessByName
	case "load_extension", "load_extension_from_function", "reload_extension":
		LoadsExtension()
		return
	case "instantiate":
		LoadsDone()
		return
	case "load", "load_threaded_request":
		used = func(name string) { Loads(StringType.New(name)) }
	case "load_resource_pack":
		LoadsPack()
		return
	default:
		return
	}
	for _, arg := range args {
		switch arg.Type() {
		case variant.TypeString, variant.TypeStringName, variant.TypeNodePath:
			used(fmt.Sprint(arg.ConvenientInterface()))
		}
	}
}

func nodeProcessingOff(because string) {
	switch {
	case NodeProcessing.Off == nil:
	case Elsewhere():
		LaterStatic(func() {
			NodeProcessing.Off(because)
			ring.Main.Flush() // which is before the call that this is about.
		})
	default:
		NodeProcessing.Off(because)
	}
}

// held are the ids of the objects that were freed, but that the engine has until
// it is done with them, nil if there are none. That is all but never.
var held atomic.Pointer[[]uint64]

// Held reports whether the object was freed, though the engine still has it.
func Held(id uint64) bool {
	ids := held.Load()
	return ids != nil && slices.Contains(*ids, id)
}

// Hold frees an object once the engine is done with the calls that it's in the
// middle of, for [NodeProcessing]. It is not there anymore as far as Go can tell.
// Main thread only.
func Hold(id uint64) {
	if Held(id) {
		return
	}
	var ids []uint64
	if before := held.Load(); before != nil {
		ids = append(ids, *before...)
	}
	ids = append(ids, id)
	held.Store(&ids)
	free := NewCallable(func() {
		if object := gdunsafe.ObjectID(id).Object(); object != (gdunsafe.Object{}) {
			Free(object)
		}
		ids := slices.DeleteFunc(slices.Clone(*held.Load()), func(other uint64) bool { return other == id })
		if len(ids) == 0 {
			held.Store(nil)
			return
		}
		held.Store(&ids)
	})
	free.CallDeferred()
}
