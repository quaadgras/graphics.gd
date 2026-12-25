//go:build reloads && !wasip1

package startup

// The guest of the reloads host imports gd.h (the module "gd", see
// gdunsafe's guestImports) and exports its callbacks. This file has the two
// directions: the imports, with what the host keeps track of as the guest
// registers classes, sets up instances and makes callables, and the engine's
// callbacks, which are passed on to the module that is live.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

var reloadsCtx = context.Background()

func reloadsBool(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

// reloadsImport is one of the guest's imports: memory is where the guest's
// memory starts, the stack has the arguments and takes the result.
type reloadsImport = func(memory unsafe.Pointer, stack []uint64)

// reloadsImports are the imports that the host has a hand in, each given
// the function it stands in front of.
var reloadsImports = map[string]func(next reloadsImport) reloadsImport{}

// reloadsEditorPlugins are the editor plugin classes that were added, guarded
// by reloadsStateMu.
var reloadsEditorPlugins = map[string]bool{}

// reloadsSetInstance is gd_object_set_instance, which sets the instance of an
// object and leaves its association as it is.
var reloadsSetInstance reloadsImport

func reloadsValueTypes(letters string) []api.ValueType {
	types := make([]api.ValueType, len(letters))
	for i, letter := range letters {
		if letter == 'i' {
			types[i] = api.ValueTypeI32
		} else {
			types[i] = api.ValueTypeI64
		}
	}
	return types
}

// reloadsInstantiateHostModule gives the guest gd.h.
func reloadsInstantiateHostModule(ctx context.Context, rt wazero.Runtime) error {
	builder := rt.NewHostModuleBuilder("gd")
	reloadsGuestImports(func(name, params, results string, fn func(memory unsafe.Pointer, stack []uint64)) {
		call := reloadsImport(fn)
		if wrap, ok := reloadsImports[name]; ok {
			call = wrap(call)
		}
		builder = builder.NewFunctionBuilder().WithGoModuleFunction(reloadsOutsideGuest(func(_ context.Context, m api.Module, stack []uint64) {
			// The guest's memory is allocated in one piece (see
			// reloadsPrepareRuntime), so this is where it stays.
			memory, _ := m.Memory().Read(0, 1)
			call(unsafe.Pointer(unsafe.SliceData(memory)), stack)
		}), reloadsValueTypes(params), reloadsValueTypes(results)).Export(name)
	})
	_, err := builder.Instantiate(ctx)
	return err
}

// reloadsGuestExports are the callbacks of the module that is live.
type reloadsGuestExports struct {
	module api.Module
	all    map[api.Function]struct{}

	on_engine_init, on_engine_exit                                                                      api.Function
	on_first_frame, on_every_frame, on_final_frame                                                      api.Function
	on_class_create, on_class_virtual                                                                   api.Function
	on_instance_set, on_instance_get, on_instance_property_list                                         api.Function
	on_instance_property_has_default, on_instance_property_get_default, on_instance_property_validation api.Function
	on_instance_notification, on_instance_to_string, on_instance_reference, on_instance_free            api.Function
	on_instance_virtual_call, on_instance_checked_call, on_instance_dynamic_call                        api.Function
	on_callable_call, on_callable_is_valid, on_callable_free, on_callable_hash                          api.Function
	on_callable_equal, on_callable_less_than, on_callable_to_string, on_callable_argument_count         api.Function

	// script instances (see reloads_scripts.go).
	on_script_property_set, on_script_property_get, on_script_property_list  api.Function
	on_script_property_type, on_script_property_state, on_script_is_category api.Function
	on_script_set_fallback, on_script_get_fallback, on_script_notification   api.Function
	on_script_to_string, on_script_reference, on_script_free                 api.Function
	on_script_owner, on_script_object, on_script_language                    api.Function
	on_script_method_list, on_script_has_method                              api.Function
	on_script_method_argument_count, on_script_call                          api.Function
}

func reloadsBindGuest(mod api.Module) *reloadsGuestExports {
	g := &reloadsGuestExports{module: mod, all: make(map[api.Function]struct{})}
	bind := func(name string) api.Function {
		fn := mod.ExportedFunction("gd_" + name)
		if fn == nil {
			panic("graphics.gd: the reloads guest does not export gd_" + name)
		}
		g.all[fn] = struct{}{}
		return fn
	}
	g.on_engine_init, g.on_engine_exit = bind("on_engine_init"), bind("on_engine_exit")
	g.on_first_frame, g.on_every_frame, g.on_final_frame = bind("on_first_frame"), bind("on_every_frame"), bind("on_final_frame")
	g.on_class_create, g.on_class_virtual = bind("on_class_create"), bind("on_class_virtual")
	g.on_instance_set, g.on_instance_get, g.on_instance_property_list = bind("on_instance_set"), bind("on_instance_get"), bind("on_instance_property_list")
	g.on_instance_property_has_default = bind("on_instance_property_has_default")
	g.on_instance_property_get_default = bind("on_instance_property_get_default")
	g.on_instance_property_validation = bind("on_instance_property_validation")
	g.on_instance_notification, g.on_instance_to_string = bind("on_instance_notification"), bind("on_instance_to_string")
	g.on_instance_reference, g.on_instance_free = bind("on_instance_reference"), bind("on_instance_free")
	g.on_instance_virtual_call, g.on_instance_checked_call = bind("on_instance_virtual_call"), bind("on_instance_checked_call")
	g.on_instance_dynamic_call = bind("on_instance_dynamic_call")
	g.on_callable_call, g.on_callable_is_valid = bind("on_callable_call"), bind("on_callable_is_valid")
	g.on_callable_free, g.on_callable_hash = bind("on_callable_free"), bind("on_callable_hash")
	g.on_callable_equal, g.on_callable_less_than = bind("on_callable_equal"), bind("on_callable_less_than")
	g.on_callable_to_string, g.on_callable_argument_count = bind("on_callable_to_string"), bind("on_callable_argument_count")
	g.on_script_property_set = bind("on_script_property_set")
	g.on_script_property_get = bind("on_script_property_get")
	g.on_script_property_list = bind("on_script_property_list")
	g.on_script_property_type = bind("on_script_property_type")
	g.on_script_property_state = bind("on_script_property_state")
	g.on_script_is_category = bind("on_script_is_category")
	g.on_script_set_fallback = bind("on_script_set_fallback")
	g.on_script_get_fallback = bind("on_script_get_fallback")
	g.on_script_notification = bind("on_script_notification")
	g.on_script_to_string = bind("on_script_to_string")
	g.on_script_reference = bind("on_script_reference")
	g.on_script_free = bind("on_script_free")
	g.on_script_owner = bind("on_script_owner")
	g.on_script_object = bind("on_script_object")
	g.on_script_language = bind("on_script_language")
	g.on_script_method_list = bind("on_script_method_list")
	g.on_script_has_method = bind("on_script_has_method")
	g.on_script_method_argument_count = bind("on_script_method_argument_count")
	g.on_script_call = bind("on_script_call")
	return g
}

// owns reports whether fn is one of this module's exports.
func (g *reloadsGuestExports) owns(fn api.Function) bool {
	_, ok := g.all[fn]
	return ok
}

var reloadsGuest atomic.Pointer[reloadsGuestExports]

func reloadsCall(fn api.Function, stack []uint64) { reloadsCallPooled(fn, stack) }

func reloadsNameOf(name uint64) string {
	return pointers.Raw[gd.StringName](gdcast.To[gdunsafe.StringName](uintptr(name))).String()
}

// What the guest registers. Godot's unregister_extension_class frees method
// binds with no live-instance protection, so classes are never unregistered
// on a swap: the engine keeps the registration from the session that first
// introduced each class, duplicate registrations from later sessions are
// skipped, and the engine's id for the class is mapped to the live module's.
// The engine is only ever given ids of the host's own (which are even, as
// gdunsafe.ExtensionImplementation's have to be): every module numbers its own from
// scratch.
func init() {
	reloadsImports["gd_class_register"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			name := reloadsNameOf(stack[0])
			reloadsStateMu.Lock()
			engineID, known := reloadsEngineClasses[name]
			if known {
				// The engine already has this class from an earlier session;
				// keep that registration and route its callbacks to the
				// current module's class. Its methods, properties and
				// signals must not re-register either (see below).
				reloadsClassRemap[engineID] = stack[2]
				reloadsDeduped[name] = true
				reloadsStateMu.Unlock()
				return
			}
			reloadsEngineClassID += 2
			engineID = reloadsEngineClassID
			reloadsEngineClasses[name] = engineID
			reloadsEngineClassNames[engineID] = name
			reloadsClassRemap[engineID] = stack[2]
			reloadsClasses = append(reloadsClasses, name)
			reloadsStateMu.Unlock()
			stack[2] = engineID
			next(memory, stack)
		}
	}
	// An editor plugin is added once: the module that takes over from the one
	// that added it has its class already (the engine reports the second).
	reloadsImports["gd_editor_add_plugin"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			name := reloadsNameOf(stack[0])
			reloadsStateMu.Lock()
			added := reloadsEditorPlugins[name]
			reloadsEditorPlugins[name] = true
			reloadsStateMu.Unlock()
			if !added {
				next(memory, stack)
			}
		}
	}
	reloadsImports["gd_editor_remove_plugin"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			reloadsStateMu.Lock()
			delete(reloadsEditorPlugins, reloadsNameOf(stack[0]))
			reloadsStateMu.Unlock()
			next(memory, stack)
		}
	}
	reloadsImports["gd_class_unregister"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			if reloadsExitCode.Load() == reloadsSwap {
				// A module on its way out must not unregister classes the
				// engine may still have live instances of (Godot frees the
				// method binds unconditionally).
				return
			}
			name := reloadsNameOf(stack[0])
			reloadsStateMu.Lock()
			if i := slices.Index(reloadsClasses, name); i >= 0 {
				reloadsClasses = slices.Delete(reloadsClasses, i, i+1)
			}
			if engineID, ok := reloadsEngineClasses[name]; ok {
				delete(reloadsEngineClassNames, engineID)
				delete(reloadsClassRemap, engineID)
			}
			delete(reloadsEngineClasses, name)
			reloadsStateMu.Unlock()
			next(memory, stack)
		}
	}
	// Drop what is registered for a class whose registration was skipped
	// this session: the engine has it from the original registration.
	for _, name := range []string{
		"gd_class_register_virtual", "gd_class_register_constant", "gd_class_register_property",
		"gd_class_register_property_indexed", "gd_class_register_property_group",
		"gd_class_register_property_subgroup", "gd_class_register_signal",
	} {
		reloadsImports[name] = func(next reloadsImport) reloadsImport {
			return func(memory unsafe.Pointer, stack []uint64) {
				reloadsStateMu.Lock()
				skip := reloadsDeduped[reloadsNameOf(stack[0])]
				reloadsStateMu.Unlock()
				if !skip {
					next(memory, stack)
				}
			}
		}
	}
	// Methods registered through a method list reach the engine with a
	// token of the host's own (see reloadsEngineTokenFor), which is only
	// tied to its method once the list is registered for a class.
	reloadsImports["gd_method_list_push"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			method := reloadsNameOf(stack[1])
			reloadsStateMu.Lock()
			reloadsEngineToken += 2
			token := reloadsEngineToken
			reloadsListPushes[stack[0]] = append(reloadsListPushes[stack[0]], reloadsListPush{
				name:   method,
				engine: token,
				module: stack[2],
			})
			reloadsStateMu.Unlock()
			stack[2] = token
			next(memory, stack)
		}
	}
	reloadsImports["gd_class_register_methods"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			className := reloadsNameOf(stack[0])
			reloadsStateMu.Lock()
			for _, m := range reloadsListPushes[stack[1]] {
				key := reloadsMethodKey{class: className, method: m.name, kind: reloadsTokenRegistered}
				reloadsModuleTokens[key] = m.module
				// A class registered by an earlier module is deduplicated, so
				// the engine keeps the token it was given back then.
				if _, known := reloadsEngineTokenOf[key]; !known {
					reloadsEngineTokens[m.engine] = key
					reloadsEngineTokenOf[key] = m.engine
				}
			}
			delete(reloadsListPushes, stack[1])
			skip := reloadsDeduped[className]
			reloadsStateMu.Unlock()
			if !skip {
				next(memory, stack)
			}
		}
	}
	reloadsImports["gd_object_set_instance_id"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			info := reloadsInstanceInfo{
				obj:   stack[0],
				class: reloadsNameOf(stack[1]),
				epoch: reloadsEpoch.Load(),
			}
			reloadsStateMu.Lock()
			_, known := reloadsInstanceOf[stack[0]]
			reloadsInstances[stack[2]] = info
			reloadsInstanceOf[stack[0]] = stack[2]
			reloadsStateMu.Unlock()
			if !known {
				reloadsForget(stack[0])
			}
			// An object handed over from an earlier module still has that
			// module's instance as its association, which the engine keeps:
			// it refuses another, and one that is removed first is not found
			// again (Object::set_instance_binding). Its instance is the
			// one kept here (see gd_object_association below), so only the
			// instance is set.
			if known && reloadsSetInstance != nil {
				reloadsSetInstance(memory, stack)
				return
			}
			next(memory, stack)
		}
	}
	// An object's instance is kept as its association (see reloadsInstanceID),
	// which outlives the module that set it.
	reloadsImports["gd_object_association"] = func(next reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			// The instance of an object that was handed over is not found
			// by the engine: an association that is removed and set again
			// (see gd_object_set_instance_id above) is one that the engine
			// has, and does not count (Object::set_instance_binding).
			reloadsStateMu.Lock()
			id, ok := reloadsInstanceOf[stack[0]]
			if ok {
				info, live := reloadsInstances[id]
				ok = live && info.obj == stack[0] && info.epoch == reloadsEpoch.Load()
			}
			reloadsStateMu.Unlock()
			if ok {
				stack[0] = id
				return
			}
			stack[1] = 0 // nothing is made for an object that has none
			next(memory, stack)
			if stack[0] != 0 && !reloadsInstanceLive(stack[0]) {
				stack[0] = 0
			}
		}
	}
	// A callable of the guest's is one of the host's to the engine, which
	// keeps an earlier module's (a signal connection, say) past a swap.
	reloadsImports["gd_callable_new"] = func(reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			callable := gdunsafe.NewCallable(&reloadsCallable{epoch: reloadsEpoch.Load(), id: stack[0]}, gdunsafe.ObjectID(stack[1]))
			*(*gdunsafe.Callable)(unsafe.Add(memory, uint32(stack[2]))) = callable
		}
	}
	reloadsImports["gd_callable_get_id"] = func(reloadsImport) reloadsImport {
		return func(memory unsafe.Pointer, stack []uint64) {
			callable := *(*gdunsafe.Callable)(unsafe.Add(memory, uint32(stack[0])))
			stack[0] = 0
			if guest, ok := callable.Implementation().(*reloadsCallable); ok && guest.live() {
				stack[0] = guest.id
			}
		}
	}
	// What the engine would call back for with a value of the guest's that
	// the host has no stand-in for.
	reloadsImports["gd_object_set_instance"] = func(next reloadsImport) reloadsImport {
		reloadsSetInstance = next // for the host (see gd_object_set_instance_id).
		return func(memory unsafe.Pointer, stack []uint64) {
			fmt.Fprintln(os.Stderr, "graphics.gd: gd_object_set_instance is not available to a project that is being reloaded")
		}
	}
	for _, name := range []string{
		"gd_object_associate", "gd_object_dissociate",
		"gd_worker_thread_pool_add_task", "gd_worker_thread_pool_add_group_task",
	} {
		reloadsImports[name] = func(reloadsImport) reloadsImport {
			return func(memory unsafe.Pointer, stack []uint64) {
				fmt.Fprintln(os.Stderr, "graphics.gd:", name, "is not available to a project that is being reloaded")
				if len(stack) > 0 {
					stack[0] = 0
				}
			}
		}
	}
}

// reloadsCallable is a callable of the guest's, for the engine.
type reloadsCallable struct {
	epoch uint32 // module epoch that made it
	id    uint64 // the module's id for it
}

func (c *reloadsCallable) live() bool { return c.epoch == reloadsEpoch.Load() }

// guest returns the module to call for the callable, nil if it is gone.
func (c *reloadsCallable) guest() *reloadsGuestExports {
	if !c.live() {
		return nil
	}
	return reloadsGuest.Load()
}

func (c *reloadsCallable) Call(args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	// The guest writes the result where it is told to, which cannot be this
	// goroutine's stack: that may move while the guest runs.
	out := new(reloadsCallResult)
	if g := c.guest(); g != nil {
		first, count := reloadsGuestVariants(args)
		reloadsCall(g.on_callable_call, []uint64{c.id, uint64(count), first, uint64(uintptr(unsafe.Pointer(&out.result))), uint64(uintptr(unsafe.Pointer(&out.err)))})
	}
	return out.result, out.err
}

type reloadsCallResult struct {
	result gdunsafe.Variant
	err    gdunsafe.Error
}

func (c *reloadsCallable) IsValid() bool {
	g := c.guest()
	if g == nil {
		return false
	}
	stack := []uint64{c.id}
	reloadsCall(g.on_callable_is_valid, stack)
	return uint32(stack[0]) != 0
}

func (c *reloadsCallable) Free() {
	if g := c.guest(); g != nil {
		reloadsCall(g.on_callable_free, []uint64{c.id})
	}
}

func (c *reloadsCallable) Hash() uint32 {
	g := c.guest()
	if g == nil {
		return 0
	}
	stack := []uint64{c.id}
	reloadsCall(g.on_callable_hash, stack)
	return uint32(stack[0])
}

func (c *reloadsCallable) Compare(other gdunsafe.CallableImplementation) int {
	theirs, ok := other.(*reloadsCallable)
	g := c.guest()
	if !ok || g == nil || !theirs.live() {
		if c == other {
			return 0
		}
		return 1
	}
	stack := []uint64{c.id, theirs.id}
	reloadsCall(g.on_callable_equal, stack)
	if uint32(stack[0]) != 0 {
		return 0
	}
	stack = []uint64{c.id, theirs.id}
	reloadsCall(g.on_callable_less_than, stack)
	if uint32(stack[0]) != 0 {
		return -1
	}
	return 1
}

func (c *reloadsCallable) EngineString() gdunsafe.String {
	g := c.guest()
	if g == nil {
		return gdunsafe.UTF8.Decode("")
	}
	stack := []uint64{c.id}
	reloadsCall(g.on_callable_to_string, stack)
	return gdcast.To[gdunsafe.String](uintptr(stack[0]))
}

func (c *reloadsCallable) ArgumentCount() int {
	g := c.guest()
	if g == nil {
		return -1
	}
	stack := []uint64{c.id}
	reloadsCall(g.on_callable_argument_count, stack)
	return int(int64(stack[0]))
}

// reloadsExtension is what the engine calls for the classes, instances and
// functions of the guest: each call is passed on to the module that is
// live. Class ids are mapped to that module's, classes it does not have are
// answered inertly, and so is anything for an instance that died with a
// module that was swapped out. Method binds and virtual functions carry the
// host's tokens (see reloadsEngineTokenFor), which are translated to the
// module's: a method it no longer has is not called.
type reloadsExtension struct{ lifecycleCallbacks }

// The host's extension is the guest's from the start: classdb registers
// nothing here, so there is nothing of the host's own for the engine to
// call, and nothing is called for the guest until a module is live.
func init() {
	reloadsNative, _ = extension.(reloadsByID)
	extension = reloadsExtension{}
}

// reloadsByID is the part of the program's extension that has its classes.
type reloadsByID interface {
	ClassCreate(class uintptr, notify bool) gdunsafe.Object
	ClassRecreate(class uintptr, obj gdunsafe.Object) uintptr
	ClassVirtual(class uintptr, name gdunsafe.StringName, hash uint32) uintptr
	InstanceSet(instance uintptr, property gdunsafe.StringName, value gdunsafe.Variant) bool
	InstanceGet(instance uintptr, property gdunsafe.StringName) (gdunsafe.Variant, bool)
	InstancePropertyList(instance uintptr) gdunsafe.PropertyList
	InstanceHasDefault(instance uintptr, property gdunsafe.StringName) bool
	InstanceGetDefault(instance uintptr, property gdunsafe.StringName) (gdunsafe.Variant, bool)
	InstanceValidateProperty(instance uintptr, property *gdunsafe.Property) bool
	InstanceNotification(instance uintptr, what int32, reversed bool)
	InstanceString(instance uintptr) gdunsafe.String
	InstanceReference(instance uintptr, increment bool)
	InstanceFree(instance uintptr)
	VirtualCall(instance uintptr, function uintptr, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer)
	PointerCall(instance uintptr, function uintptr, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer)
	DynamicCall(instance uintptr, function uintptr, args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error)
}

// reloadsNative is what the engine would call in a program that is not a
// reloads host: the classes that the host has itself. They are the ones the
// engine has when the host gives up on reloading (see reloadsFallback) and
// registers them, so from then on (reloadsFellBack) its calls are theirs.
var (
	reloadsNative   reloadsByID
	reloadsFellBack bool
)

// reloadsInstanceID returns the id an object's instance was given, 0 if it
// has none.
//
//go:linkname reloadsInstanceID graphics%2egd.instanceID
func reloadsInstanceID(object uintptr) uintptr

// reloadsGuestImports calls yield for each of gd.h's functions as a guest
// imports it: see gdunsafe's guestImportsAll.
//
//go:linkname reloadsGuestImports graphics%2egd.guestImportsAll
func reloadsGuestImports(yield func(name, params, results string, call func(memory unsafe.Pointer, stack []uint64)))

// reloadsGuestVariants returns where the engine has the arguments of a
// call, and how many there are, to pass them on to a guest.
//
//go:linkname reloadsGuestVariants graphics%2egd.guestVariants
func reloadsGuestVariants(args gdunsafe.Variants) (first uint64, count int)

// reloadsGuestPropertyList returns the property list that a guest returned.
//
//go:linkname reloadsGuestPropertyList graphics%2egd.guestPropertyList
func reloadsGuestPropertyList(raw uint64) gdunsafe.PropertyList

// reloadsGuestPropertyListWord returns a property list as a guest is passed
// it.
//
//go:linkname reloadsGuestPropertyListWord graphics%2egd.guestPropertyListWord
func reloadsGuestPropertyListWord(list gdunsafe.PropertyList) uint64

// reloadsGuestMethodList returns the method list that a guest returned.
//
//go:linkname reloadsGuestMethodList graphics%2egd.guestMethodList
func reloadsGuestMethodList(raw uint64) gdunsafe.MethodList

func reloadsObject(raw uint64) gdunsafe.Object { return gdcast.To[gdunsafe.Object](uintptr(raw)) }

func reloadsNameWord(name gdunsafe.StringName) uint64 {
	return uint64(gdcast.To[uintptr](name))
}

// reloadsInstanceGuest returns the module to call for an instance, nil if
// the instance is not the live module's.
func reloadsInstanceGuest(instance uintptr) *reloadsGuestExports {
	if !reloadsInstanceLive(uint64(instance)) {
		return nil
	}
	return reloadsGuest.Load()
}

func (reloadsExtension) ClassCreate(class uintptr, notify bool) gdunsafe.Object {
	if reloadsFellBack {
		return reloadsNative.ClassCreate(class, notify)
	}
	reloadsStateMu.Lock()
	id, ok := reloadsClassRemap[uint64(class)]
	reloadsStateMu.Unlock()
	g := reloadsGuest.Load()
	if !ok || g == nil {
		return gdunsafe.Object{}
	}
	stack := []uint64{id, reloadsBool(notify)}
	reloadsCall(g.on_class_create, stack)
	// What the guest asked of the object (that it be told that it was made) is
	// only written down here, and the engine may free it as soon as it has it.
	if threadcheck.Main() && ring.Main.Pending() {
		ring.Main.Flush()
	}
	if reloadsTrace {
		fmt.Fprintf(os.Stderr, "graphics.gd: class create id=%x -> obj=%x\n", id, stack[0])
	}
	return reloadsObject(stack[0])
}

func (reloadsExtension) ClassRecreate(class uintptr, obj gdunsafe.Object) uintptr {
	if reloadsFellBack {
		return reloadsNative.ClassRecreate(class, obj)
	}
	return 0
}

func (reloadsExtension) ClassVirtual(class uintptr, name gdunsafe.StringName, hash uint32) uintptr {
	if reloadsFellBack {
		return reloadsNative.ClassVirtual(class, name, hash)
	}
	reloadsStateMu.Lock()
	id, ok := reloadsClassRemap[uint64(class)]
	className := reloadsEngineClassNames[uint64(class)]
	reloadsStateMu.Unlock()
	g := reloadsGuest.Load()
	if !ok || g == nil {
		return 0
	}
	stack := []uint64{id, reloadsNameWord(name), uint64(hash)}
	reloadsCall(g.on_class_virtual, stack)
	key := reloadsMethodKey{class: className, method: reloadsNameOf(reloadsNameWord(name)), hash: hash, kind: reloadsTokenVirtual}
	if stack[0] == 0 {
		reloadsStateMu.Lock()
		reloadsModuleTokens[key] = 0
		reloadsStateMu.Unlock()
		return 0
	}
	return uintptr(reloadsEngineTokenFor(key, stack[0]))
}

func (reloadsExtension) InstanceSet(instance uintptr, property gdunsafe.StringName, value gdunsafe.Variant) bool {
	if reloadsFellBack {
		return reloadsNative.InstanceSet(instance, property, value)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		// between modules: one that was set before can be set again.
		name := reloadsPropertyName(property)
		was, ok := reloadsKeptValue(uint64(instance), name)
		if ok {
			was.Free()
			reloadsKeep(uint64(instance), name, value)
		}
		return ok
	}
	words := gdcast.To[[3]uint64](value)
	stack := []uint64{uint64(instance), reloadsNameWord(property), words[0], words[1], words[2]}
	reloadsCall(g.on_instance_set, stack)
	if uint32(stack[0]) == 0 {
		return false
	}
	reloadsKeep(uint64(instance), reloadsPropertyName(property), value)
	return true
}

func (reloadsExtension) InstanceGet(instance uintptr, property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	if reloadsFellBack {
		return reloadsNative.InstanceGet(instance, property)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return reloadsKeptValue(uint64(instance), reloadsPropertyName(property))
	}
	out := new(gdunsafe.Variant)
	stack := []uint64{uint64(instance), reloadsNameWord(property), uint64(uintptr(unsafe.Pointer(out)))}
	reloadsCall(g.on_instance_get, stack)
	ok := uint32(stack[0]) != 0
	if ok && reloadsHoldsObject(*out) {
		reloadsKeep(uint64(instance), reloadsPropertyName(property), *out)
	}
	return *out, ok
}

func (reloadsExtension) InstancePropertyList(instance uintptr) gdunsafe.PropertyList {
	if reloadsFellBack {
		return reloadsNative.InstancePropertyList(instance)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return gdunsafe.PropertyList{}
	}
	stack := []uint64{uint64(instance)}
	reloadsCall(g.on_instance_property_list, stack)
	return reloadsGuestPropertyList(stack[0])
}

func (reloadsExtension) InstanceHasDefault(instance uintptr, property gdunsafe.StringName) bool {
	if reloadsFellBack {
		return reloadsNative.InstanceHasDefault(instance, property)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return false
	}
	stack := []uint64{uint64(instance), reloadsNameWord(property)}
	reloadsCall(g.on_instance_property_has_default, stack)
	return uint32(stack[0]) != 0
}

func (reloadsExtension) InstanceGetDefault(instance uintptr, property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	if reloadsFellBack {
		return reloadsNative.InstanceGetDefault(instance, property)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return gdunsafe.Variant{}, false
	}
	out := new(gdunsafe.Variant)
	stack := []uint64{uint64(instance), reloadsNameWord(property), uint64(uintptr(unsafe.Pointer(out)))}
	reloadsCall(g.on_instance_property_get_default, stack)
	return *out, uint32(stack[0]) != 0
}

func (reloadsExtension) InstanceValidateProperty(instance uintptr, property *gdunsafe.Property) bool {
	if reloadsFellBack {
		return reloadsNative.InstanceValidateProperty(instance, property)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return false
	}
	// The guest reads the property from a list, and writes it back there.
	list := gdunsafe.NewPropertyList(1)
	defer list.Free()
	list.Push(*property)
	stack := []uint64{uint64(instance), reloadsGuestPropertyListWord(list)}
	reloadsCall(g.on_instance_property_validation, stack)
	if uint32(stack[0]) == 0 {
		return false
	}
	*property = list.Info()
	return true
}

func (reloadsExtension) InstanceNotification(instance uintptr, what int32, reversed bool) {
	if reloadsFellBack {
		reloadsNative.InstanceNotification(instance, what, reversed)
		return
	}
	if g := reloadsInstanceGuest(instance); g != nil {
		reloadsCall(g.on_instance_notification, []uint64{uint64(instance), uint64(uint32(what)), reloadsBool(reversed)})
	}
}

func (reloadsExtension) InstanceString(instance uintptr) gdunsafe.String {
	if reloadsFellBack {
		return reloadsNative.InstanceString(instance)
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return gdunsafe.String{}
	}
	stack := []uint64{uint64(instance)}
	reloadsCall(g.on_instance_to_string, stack)
	return gdcast.To[gdunsafe.String](uintptr(stack[0]))
}

func (reloadsExtension) InstanceReference(instance uintptr, increment bool) {
	if reloadsFellBack {
		reloadsNative.InstanceReference(instance, increment)
		return
	}
	if g := reloadsInstanceGuest(instance); g != nil {
		reloadsCall(g.on_instance_reference, []uint64{uint64(instance), reloadsBool(increment)})
	}
}

func (reloadsExtension) InstanceFree(instance uintptr) {
	if reloadsFellBack {
		reloadsNative.InstanceFree(instance)
		return
	}
	if g := reloadsInstanceGuest(instance); g != nil {
		reloadsCall(g.on_instance_free, []uint64{uint64(instance)})
	}
	// Forget the instance now that the engine has released it.
	reloadsStateMu.Lock()
	info, ok := reloadsInstances[uint64(instance)]
	last := ok && reloadsInstanceOf[info.obj] == uint64(instance)
	if last {
		delete(reloadsInstanceOf, info.obj)
	}
	delete(reloadsInstances, uint64(instance))
	reloadsStateMu.Unlock()
	if last {
		reloadsForget(info.obj)
	}
}

func (reloadsExtension) VirtualCall(instance uintptr, function uintptr, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	if reloadsFellBack {
		reloadsNative.VirtualCall(instance, function, args, result)
		return
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return
	}
	if fn := reloadsModuleToken(uint64(function)); fn != 0 {
		reloadsCall(g.on_instance_virtual_call, []uint64{uint64(instance), fn, uint64(args), uint64(result)})
	}
}

func (reloadsExtension) PointerCall(instance uintptr, function uintptr, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	if reloadsFellBack {
		reloadsNative.PointerCall(instance, function, args, result)
		return
	}
	g := reloadsInstanceGuest(instance)
	if g == nil {
		return
	}
	if fn := reloadsModuleToken(uint64(function)); fn != 0 {
		reloadsCall(g.on_instance_checked_call, []uint64{uint64(instance), fn, uint64(args), uint64(result)})
	}
}

func (reloadsExtension) DynamicCall(instance uintptr, function uintptr, args gdunsafe.Variants) (gdunsafe.Variant, gdunsafe.Error) {
	if reloadsFellBack {
		return reloadsNative.DynamicCall(instance, function, args)
	}
	out := new(reloadsCallResult)
	if g := reloadsInstanceGuest(instance); g != nil {
		if fn := reloadsModuleToken(uint64(function)); fn != 0 {
			first, count := reloadsGuestVariants(args)
			reloadsCall(g.on_instance_dynamic_call, []uint64{uint64(instance), fn, uint64(count), first, uint64(uintptr(unsafe.Pointer(&out.result))), uint64(uintptr(unsafe.Pointer(&out.err)))})
		}
	}
	return out.result, out.err
}
