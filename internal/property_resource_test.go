package gd_test

import (
	"runtime"
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/GDScript"
	"graphics.gd/classdb/Gradient"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Resource"
	"graphics.gd/variant/Object"
)

func init() {
	classdb.Register[heldBag](NewHeldBag)
	classdb.Register[bagHolder](NewBagHolder)
}

type heldBag struct {
	Resource.Extension[heldBag]

	Count int
	Inner *heldBag
	Ramp  Gradient.Instance
}

func NewHeldBag() *heldBag { return &heldBag{Ramp: Gradient.New()} }

type bagHolder struct {
	Node.Extension[bagHolder]

	Bag  *heldBag
	Bags []*heldBag
	Ramp Gradient.Instance

	given *heldBag
}

func NewBagHolder() *bagHolder { return &bagHolder{Bag: NewHeldBag(), Ramp: Gradient.New()} }

func (holder *bagHolder) Give(bag *heldBag) { holder.given = bag }
func (holder *bagHolder) Given() int        { return holder.given.Count }

// What an editor or a script sets a property to is often held by nothing else,
// as what it passes to a method is: Go holds on to it, for as long as it has it.
func TestGoHoldsWhatItIsGiven(t *testing.T) {
	const holders = 20
	var caller Object.Instance
	runOnMain(t, func(t testing.TB) {
		script := GDScript.New().AsScript()
		script.SetSourceCode(`
extends Object
var holders = []
func make(n):
	for i in n:
		holders.append(ClassDB.instantiate("bagHolder"))
func bag(i):
	var made = ClassDB.instantiate("heldBag")
	made.count = i
	return made
func assign():
	for i in holders.size():
		var holder = holders[i]
		holder.bag = bag(i)
		holder.bag.inner = bag(i)
		holder.ramp = Gradient.new()
		holder.ramp.set_color(0, Color(0, 0, 1))
		var bags: Array = [bag(i), bag(i)]
		holder.bags = bags
		holder.give(bag(i))
func check():
	for i in holders.size():
		var holder = holders[i]
		if holder.bag == null or holder.bag.count != i: return "bag %s" % holder.bag
		if holder.bag.inner == null or holder.bag.inner.count != i: return "inner %s" % holder.bag.inner
		if holder.ramp == null or holder.ramp.get_color(0) != Color(0, 0, 1): return "ramp %s" % holder.ramp
		if holder.bags.size() != 2 or holder.bags[1] == null or holder.bags[1].count != i: return "bags %s" % [holder.bags]
		if holder.given() != i: return "given"
	return "ok"
var kept = []
func done():
	for holder in holders:
		kept.append(holder.ramp)
		kept.append(holder.bag)
		kept.append(ClassDB.instantiate("heldBag").ramp)
		holder.free()
	holders.clear()
func outlived():
	for resource in kept:
		if not is_instance_valid(resource) or resource.get_reference_count() < 1: return "%s" % resource
		resource.resource_name = "kept"
	kept.clear()
	return "ok"
`)
		if err := script.Reload(); err != nil {
			t.Fatal(err)
		}
		caller = Object.Leak(Object.New())
		caller.SetScript(script)
		Object.Call(caller, "make", holders)
	})
	frames := func() {
		for range 5 {
			runtime.GC()
			runOnMain(t, func(testing.TB) {})
		}
	}
	for range 4 {
		frames()
		runOnMain(t, func(testing.TB) { Object.Call(caller, "assign") })
		frames()
		runOnMain(t, func(t testing.TB) {
			if got := Object.Call(caller, "check"); got != "ok" {
				t.Errorf("not as it was set: %v", got)
			}
		})
	}
	// what else has a resource keeps it when an object that had it is freed.
	runOnMain(t, func(testing.TB) { Object.Call(caller, "done") })
	frames()
	runOnMain(t, func(t testing.TB) {
		if got := Object.Call(caller, "outlived"); got != "ok" {
			t.Errorf("freed with what had it: %v", got)
		}
		Object.Free(caller)
	})
	frames()
}
