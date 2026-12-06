//go:build reloads && !wasip1

package startup

// Script instances of the guest (see graphics.gd/internal/golang: a .go file
// attached to a node). The engine is given a stand-in for each, which passes
// what it is asked on to the module that is live. When a module is swapped
// out, the stand-in stays where it is, on its object: the values of the
// script's properties are taken from the old module on its way out, the new
// module attaches the script's class to the object again, and is given the
// values back. So a script that was saved is the one that runs, on the
// nodes that are there, with what the scene and the inspector set.

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/tetratelabs/wazero/api"
	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/variant"
)

type reloadsScript struct {
	epoch    uint32 // module epoch of id
	id       uint64 // the module's id for the instance
	instance uint64 // the engine's script instance, which this is behind

	owner, script, language gdunsafe.Object

	state []reloadsScriptProperty // across a swap
}

type reloadsScriptProperty struct {
	name  gdunsafe.StringName
	value gdunsafe.Variant
}

var (
	reloadsScripts         = map[*reloadsScript]struct{}{} // guarded by reloadsStateMu
	reloadsScriptAdopting  *reloadsScript                  // what gd_script_instance_new is for, on the main thread
	reloadsScriptAdoptFn   func(script, owner uint64)
	reloadsPropertyStates  = map[uint64]func(gdunsafe.StringName, gdunsafe.Variant) bool{}
	reloadsPropertyStateID uint64
)

func init() {
	reloadsImports["gd_script_instance_new"] = func(reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			if s := reloadsScriptAdopting; s != nil {
				// the module that took over attaches to an object that has
				// its script instance already.
				s.id, s.epoch = stack[0], reloadsEpoch.Load()
				stack[0] = s.instance
				return
			}
			s := &reloadsScript{epoch: reloadsEpoch.Load(), id: stack[0]}
			if g := s.guest(); g != nil {
				s.owner = reloadsObject(s.ask(g.on_script_owner))
				s.script = reloadsObject(s.ask(g.on_script_object))
				s.language = reloadsObject(s.ask(g.on_script_language))
			}
			s.instance = uint64(gdcast.To[uintptr](gdunsafe.NewScriptInstance(s)))
			reloadsStateMu.Lock()
			reloadsScripts[s] = struct{}{}
			reloadsStateMu.Unlock()
			stack[0] = s.instance
		}
	}
	reloadsImports["gd_script_property_add"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			if stack[0] != 0 {
				next(memory, stack) // the engine's
				return
			}
			reloadsStateMu.Lock()
			yield := reloadsPropertyStates[stack[1]]
			reloadsStateMu.Unlock()
			if yield != nil {
				yield(gdcast.To[gdunsafe.StringName](uintptr(stack[2])), *(*gdunsafe.Variant)(unsafe.Add(memory, uint32(stack[3]))))
			}
		}
	}
}

func (s *reloadsScript) guest() *reloadsGuestExports {
	if s.epoch != reloadsEpoch.Load() {
		return nil
	}
	return reloadsGuest.Load()
}

func (s *reloadsScript) ask(fn api.Function, args ...uint64) uint64 {
	stack := make([]uint64, 1+len(args), 8)
	stack[0] = s.id
	copy(stack[1:], args)
	reloadsCall(fn, stack)
	return stack[0]
}

func (s *reloadsScript) Set(property gdunsafe.StringName, value gdunsafe.Variant) bool {
	g := s.guest()
	if g == nil {
		return false
	}
	words := gdcast.To[[3]uint64](value)
	return uint32(s.ask(g.on_script_property_set, reloadsNameWord(property), words[0], words[1], words[2])) != 0
}

func (s *reloadsScript) Get(property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	g := s.guest()
	if g == nil {
		return gdunsafe.Variant{}, false
	}
	out := new(gdunsafe.Variant)
	ok := uint32(s.ask(g.on_script_property_get, reloadsNameWord(property), uint64(uintptr(unsafe.Pointer(out))))) != 0
	return *out, ok
}

func (s *reloadsScript) PropertyList() gdunsafe.PropertyList {
	g := s.guest()
	if g == nil {
		return gdunsafe.PropertyList{}
	}
	return reloadsGuestPropertyList(s.ask(g.on_script_property_list))
}

func (s *reloadsScript) HasDefault(gdunsafe.StringName) bool { return false }
func (s *reloadsScript) GetDefault(gdunsafe.StringName) (gdunsafe.Variant, bool) {
	return gdunsafe.Variant{}, false
}
func (s *reloadsScript) ValidateProperty(*gdunsafe.Property) bool { return false }

func (s *reloadsScript) Notification(what int32, reversed bool) {
	if g := s.guest(); g != nil {
		s.ask(g.on_script_notification, uint64(uint32(what)), reloadsBool(reversed))
	}
}

func (s *reloadsScript) EngineString() gdunsafe.String {
	g := s.guest()
	if g == nil {
		return gdunsafe.String{}
	}
	return gdcast.To[gdunsafe.String](uintptr(s.ask(g.on_script_to_string)))
}

func (s *reloadsScript) Reference(increment bool) bool {
	g := s.guest()
	if g == nil {
		return true
	}
	return uint32(s.ask(g.on_script_reference, reloadsBool(increment))) != 0
}

// Free is called when the engine is done with the script instance.
func (s *reloadsScript) Free() {
	if g := s.guest(); g != nil {
		s.ask(g.on_script_free)
	}
	reloadsStateMu.Lock()
	delete(reloadsScripts, s)
	reloadsStateMu.Unlock()
	s.drop()
}

func (s *reloadsScript) drop() {
	for _, kept := range s.state {
		kept.value.Free()
	}
	s.state = nil
}

func (s *reloadsScript) Owner() gdunsafe.Object    { return s.owner }
func (s *reloadsScript) Script() gdunsafe.Object   { return s.script }
func (s *reloadsScript) Language() gdunsafe.Object { return s.language }
func (s *reloadsScript) IsPlaceholder() bool       { return false }

func (s *reloadsScript) IsCategory(property *gdunsafe.Property) bool {
	g := s.guest()
	if g == nil {
		return false
	}
	// The guest reads the property from a list, and writes it back there.
	list := gdunsafe.NewPropertyList(1)
	defer list.Free()
	list.Push(*property)
	if uint32(s.ask(g.on_script_is_category, reloadsGuestPropertyListWord(list))) == 0 {
		return false
	}
	*property = list.Info()
	return true
}

func (s *reloadsScript) PropertyType(property gdunsafe.StringName) (variant.Type, bool) {
	g := s.guest()
	if g == nil {
		return variant.TypeNil, false
	}
	vtype := int64(s.ask(g.on_script_property_type, reloadsNameWord(property)))
	if vtype < 0 {
		return variant.TypeNil, false
	}
	return variant.Type(vtype), true
}

func (s *reloadsScript) PropertyState(yield func(gdunsafe.StringName, gdunsafe.Variant) bool) {
	g := s.guest()
	if g == nil {
		for _, kept := range s.state {
			if !yield(kept.name, kept.value) {
				return
			}
		}
		return
	}
	// The guest adds each property with gd_script_property_add, as it does
	// for the engine: with no adder, it is for the function kept here.
	reloadsStateMu.Lock()
	reloadsPropertyStateID++
	key := reloadsPropertyStateID
	reloadsPropertyStates[key] = yield
	reloadsStateMu.Unlock()
	s.ask(g.on_script_property_state, 0, key)
	reloadsStateMu.Lock()
	delete(reloadsPropertyStates, key)
	reloadsStateMu.Unlock()
}

func (s *reloadsScript) SetFallback(property gdunsafe.StringName, value gdunsafe.Variant) bool {
	g := s.guest()
	if g == nil {
		return false
	}
	words := gdcast.To[[3]uint64](value)
	return uint32(s.ask(g.on_script_set_fallback, reloadsNameWord(property), words[0], words[1], words[2])) != 0
}

func (s *reloadsScript) GetFallback(property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	g := s.guest()
	if g == nil {
		return gdunsafe.Variant{}, false
	}
	out := new(gdunsafe.Variant)
	ok := uint32(s.ask(g.on_script_get_fallback, reloadsNameWord(property), uint64(uintptr(unsafe.Pointer(out))))) != 0
	return *out, ok
}

func (s *reloadsScript) MethodList() gdunsafe.MethodList {
	g := s.guest()
	if g == nil {
		return gdunsafe.MethodList{}
	}
	return reloadsGuestMethodList(s.ask(g.on_script_method_list))
}

func (s *reloadsScript) HasMethod(method gdunsafe.StringName) bool {
	g := s.guest()
	return g != nil && uint32(s.ask(g.on_script_has_method, reloadsNameWord(method))) != 0
}

func (s *reloadsScript) MethodArgumentCount(method gdunsafe.StringName) int {
	g := s.guest()
	if g == nil {
		return 0
	}
	return int(int64(s.ask(g.on_script_method_argument_count, reloadsNameWord(method))))
}

func (s *reloadsScript) Call(method gdunsafe.StringName, args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	// The guest writes the result where it is told to, which cannot be this
	// goroutine's stack: that may move while the guest runs.
	out := new(reloadsCallResult)
	g := s.guest()
	if g == nil {
		return gdunsafe.Variant{}, gdunsafe.ErrInstanceIsNull()
	}
	first, count := reloadsGuestVariants(args)
	s.ask(g.on_script_call, reloadsNameWord(method), uint64(count), first, uint64(uintptr(unsafe.Pointer(&out.result))), uint64(uintptr(unsafe.Pointer(&out.err))))
	return out.result, out.err
}

// reloadsKeepScripts takes the values of the properties of every script
// instance from the module that is about to be swapped out.
func reloadsKeepScripts() {
	reloadsStateMu.Lock()
	scripts := make([]*reloadsScript, 0, len(reloadsScripts))
	for s := range reloadsScripts {
		scripts = append(scripts, s)
	}
	reloadsStateMu.Unlock()
	for _, s := range scripts {
		if s.guest() == nil {
			continue // of a module that died: what it had kept, it keeps.
		}
		s.drop()
		s.PropertyState(func(name gdunsafe.StringName, value gdunsafe.Variant) bool {
			s.state = append(s.state, reloadsScriptProperty{name: name, value: value.Copy(false)})
			return true
		})
	}
}

// reloadsAdoptScripts has the module that is now live attach the classes of
// its scripts to the objects that had script instances of an earlier one,
// and gives it the values of their properties.
func reloadsAdoptScripts() {
	if reloadsScriptAdoptFn == nil {
		return
	}
	reloadsStateMu.Lock()
	var stale []*reloadsScript
	for s := range reloadsScripts {
		if s.epoch != reloadsEpoch.Load() {
			stale = append(stale, s)
		}
	}
	reloadsStateMu.Unlock()
	adopted := 0
	if reloadsTrace {
		fmt.Fprintf(os.Stderr, "graphics.gd: %d script instances to hand over\n", len(stale))
	}
	for _, s := range stale {
		reloadsScriptAdopting = s
		reloadsScriptAdoptFn(uint64(gdcast.To[uintptr](s.script)), uint64(gdcast.To[uintptr](s.owner)))
		reloadsScriptAdopting = nil
		if s.guest() == nil {
			continue // the script has no class in this module: it stays inert.
		}
		adopted++
		for _, kept := range s.state {
			s.Set(kept.name, kept.value)
		}
		s.drop()
	}
	if adopted > 0 {
		fmt.Fprintf(os.Stderr, "graphics.gd: handed %d script instances over to the new build\n", adopted)
	}
}
