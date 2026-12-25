package gd_test

import (
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/GDScript"
	"graphics.gd/classdb/Label"
	"graphics.gd/classdb/Node2D"
	"graphics.gd/variant/Angle"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Object"
)

// A Go method, or a Go function that is connected to a signal, asks things of
// objects without waiting for the engine to do them: what it asked is done by
// the time that the caller, which may be a script, goes on. The caller can
// look at the objects then, and it can free them.
type heldCalls struct {
	Node2D.Extension[heldCalls]

	label Label.Instance
}

func (n *heldCalls) Rename(label Label.Instance) {
	label.SetText("renamed")
	n.AsNode2D().SetRotation(Angle.Radians(1))
}

func (n *heldCalls) Hold(label Label.Instance) { n.label = label }

func TestHeldCallsAreDoneOnReturn(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		classdb.Register[heldCalls]()
		script := GDScript.New().AsScript()
		script.SetSourceCode(`
extends Object
func method(n, l):
	n.rename(l)
	var seen = [l.text, n.rotation]
	n.rename(l)
	l.free()
	n.free()
	return seen
func callable(fn, l):
	fn.call(l)
	var seen = l.text
	fn.call(l)
	l.free()
	return seen
`)
		if err := script.Reload(); err != nil {
			t.Fatal(err)
		}
		caller := Object.New()
		defer Object.Free(caller)
		Object.Instance(caller).SetScript(script)

		for range 50 {
			n := new(heldCalls)
			seen := Object.Call(caller, "method", n, Label.New())
			if got := seen.([]any); got[0] != "renamed" || got[1] != 1.0 {
				t.Fatalf("a script that called a method saw %v", got)
			}
			fn := Callable.New(func(label Label.Instance) { label.SetText("called") })
			if seen := Object.Call(caller, "callable", fn, Label.New()); seen != "called" {
				t.Fatalf("a script that called a function saw %v", seen)
			}
		}
	})
}
