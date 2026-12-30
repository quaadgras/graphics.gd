//go:build cpp && (amd64 || arm64)

// Package threadcheck reports which of the engine's threads, if any, the
// caller is. In the cpp build the engine's threads are goroutines, as the
// program's own are, and any of them may run on any thread but the main one,
// which is locked to the goroutine that the program starts on: so that one is
// told by its thread (its m), and the others are asked of the engine, which
// knows the threads that it started.
package threadcheck

// currentm returns the m pointer (OS thread) from the current g struct.
func currentm() uintptr

var mainM = currentm()

// Init has the caller be on the main thread, which it is locked to.
func Init() { mainM = currentm() }

// ToldApart is set if a goroutine of the program's own can be told from one that
// the engine called, on a thread of its own.
const ToldApart = true

// Main reports whether the caller is on the main thread.
func Main() bool { return currentm() == mainM }

// FrameTemporaries reports whether reference wrappers created by the caller
// may be tracked as main-thread frame-temporaries.
func FrameTemporaries() bool { return Main() }

// IsEngine asks the engine whether it started the caller. It is set by the
// package that reaches the engine (graphics.gd).
var IsEngine = func() bool { return false }

// Engine reports whether the caller is one of the engine's threads, other
// than the main one.
func Engine() bool { return IsEngine() }

// Mark is nothing here: the engine knows its own threads.
func Mark() {}

// EnterCall is nothing here: see Mark.
func EnterCall() {}

// LeaveCall is nothing here: see Mark.
func LeaveCall() {}
