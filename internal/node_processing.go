package gd

import (
	"strings"

	"graphics.gd/internal/gdreference"
)

// NodeProcessing is how classdb hears what Go is about to do with the
// processing of a node. It calls the Process of neighbouring Go nodes itself,
// from a list, in which case the engine has been told not to process them (see
// classdb/neighbours.go). Its functions are nil until it does so for a node.
var NodeProcessing struct {
	// Set is called for Node.set_process and reports whether that is all there
	// is to do, else the engine has to be called.
	Set func(node [1]gdreference.Object, enable bool) (done bool)
	// Is reports whether a node is processing, if the engine doesn't know.
	Is func(node [1]gdreference.Object) (processing, known bool)
	// Release has the engine process the node, as something is about to change
	// that only the engine knows how to take into account.
	Release func(node [1]gdreference.Object)
	// Moves is called as a node is about to be moved within its parent.
	Moves func(node [1]gdreference.Object)
	// Off has the engine process every node again, from then on, because of
	// something that can't be taken into account.
	Off func(because string)

	// Test has it done, or not, whatever is in the project, from so many nodes
	// on, in groups of at least so many. Taken returns how many nodes are not
	// processed by the engine, Quiet the methods that it was expected to have but
	// has not, and Search what is in the project that keeps it from being done.
	Test   func(allowed bool, from, least, block int)
	Taken  func() int
	Quiet  func() []string
	Search func() string
}

// UsesGDScript is set by the GDScript package: the program that imports it can
// make scripts that are not in the project's files.
var UsesGDScript bool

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

// ReleaseNodeProcessFor does so if a method or property that is asked for by its
// name is one of those.
func ReleaseNodeProcessFor(node gdreference.Object, name string) {
	if NodeProcessing.Release != nil && processingByName(name) {
		NodeProcessing.Release([1]gdreference.Object{node})
	}
}

func processingByName(name string) bool {
	return strings.Contains(name, "process") || strings.Contains(name, "script") || strings.HasPrefix(name, "call") || name == "set" || name == "set_deferred"
}

// NodeProcessByName is called with the name of a method that is about to be called,
// or a property that is set, for a number of nodes or at a later time.
func NodeProcessByName(name string) {
	if NodeProcessing.Off != nil && processingByName(name) {
		NodeProcessing.Off(name + " being used by its name")
	}
}

// LoadedFrom is called with the path of what the program loads.
func LoadedFrom(path string) {
	if NodeProcessing.Off == nil || strings.HasPrefix(path, "res://") || strings.HasPrefix(path, "uid://") {
		return
	}
	if strings.Contains(path, "://") || strings.HasPrefix(path, "/") || strings.Contains(path, ":\\") || strings.Contains(path, ":/") {
		NodeProcessing.Off("what may be in " + path)
	}
}
