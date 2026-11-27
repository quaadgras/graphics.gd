package classdb

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"

	gd "graphics.gd/internal"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/internal/threadsafe"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
)

type pinnedVirtualFunc struct {
	fn gd.ExtensionClassCallVirtualFunc

	// tab is the receiver class's static itab (classImplementation.tab):
	// with it, dispatch rebuilds the receiver interface directly from the
	// instance word (fastInterface) instead of resolving the instance
	// record. Nil on portable builds, which fall back to the table.
	tab unsafe.Pointer

	// tick is the per-frame virtuals' shortcut: _process and
	// _physics_process are called once per node per frame, so a scene runs
	// them tens of thousands of times where it runs any other virtual once,
	// and they are the only ones whose dispatch is worth specialising. It
	// calls the user's method with the instance word directly, skipping the
	// receiver interface, the conversion into the generic wrapper's any
	// parameter and the assertion back out of it — none of which recover
	// anything the instance word did not already carry. Nil unless the
	// method has exactly the func(*T, Float.X) shape [classImplementation.tickOf]
	// looks for; the generic path handles everything else.
	tick func(unsafe.Pointer, Float.X)
}

var (
	virtualPinner  runtime.Pinner
	pinnedVirtuals []*pinnedVirtualFunc
	// pinnedVirtualCache reuses a pinned dispatch record per (class,
	// interned method name): the engine resolves virtuals per instance,
	// so without it every node entering the tree pins a fresh record for
	// the same answer.
	pinnedVirtualCache threadsafe.Map[[2]uintptr, uintptr]
)

var debugOwnership = strings.Contains(os.Getenv("GDDEBUG"), "ownership")

// tickDisabled sends _process and _physics_process down the generic virtual
// path instead of [pinnedVirtualFunc.tick]. The shortcut is worth a few
// nanoseconds per node per frame, which is small enough that only an A/B in
// the same binary can measure it honestly — comparing two builds moves the
// answer by more than the effect (see BenchmarkVirtualProcess in
// internal/virtual_process_test.go). This makes that A/B possible, and gives
// anyone who suspects the shortcut a way to switch it off.
var tickDisabled = strings.Contains(os.Getenv("GDDEBUG"), "notick")

func init() {
	gd.ExtensionInstanceLookup = func(obj gdextension.Object) any {
		val := instances.Get(gdextension.ExtensionInstanceID(gdcast.Object(obj).InstanceID()))
		if val == nil {
			return nil
		}
		ptr, _ := val.Interface()
		return ptr
	}
	gd.ExtensionInstanceGoOnly = func(obj gdextension.Object, goOnly bool) (gdreference.Object, bool) {
		impl := instances.Get(gdextension.ExtensionInstanceID(gdcast.Object(obj).InstanceID()))
		if impl == nil {
			return gdreference.Object{}, false
		}
		if debugOwnership {
			var owner string = "Engine"
			if goOnly {
				owner = "Go"
			}
			_, file, line, _ := runtime.Caller(2)
			fmt.Fprintf(os.Stderr, "%s now owned by %s (%s:%d)\n", gd.ObjectGetClass(gdreference.RawObject(obj)).String(), owner, file, line)
		}
		if impl.refCounted {
			if goOnly { // the engine handed Go a reference
				if impl.goOwnsRef.Swap(true) {
					gd.Unreference(impl.object) // Go already has its one
				}
			}
			impl.root()
		} else if goOnly {
			// Go owns the object now: drop the strong root AND the
			// dispatch-word pin so the GC may collect the wrapper (its
			// cleanup then frees the engine object). The engine no
			// longer holds meaningful references, so it will not
			// dispatch on the (now unpinned) instance word.
			impl.setStrong(nil)
			impl.pinner.Unpin()
		} else {
			s, _ := impl.Interface()
			impl.setStrong(s)
			repinInstance(impl)
		}
		val, ok := impl.Interface()
		if !ok {
			return gdreference.Object{}, false
		}
		return val.AsObject()[0], true
	}
	gd.RegisterCleanup(func() {
		// Go holds a reference to RefCounted values until it collects them,
		// which no longer happens at exit: release it, after the loop, as it
		// may free the object and so remove instances.
		var release []gdextension.Object
		for instance := range instances.All {
			if instance != nil {
				if instance.goOwnsRef.Load() && !instance.freed {
					if _, alive := instance.Interface(); alive {
						release = append(release, instance.object)
					}
				}
				instance.Free()
			}
		}
		for _, raw := range release {
			gd.Free(raw)
		}
		virtualPinner.Unpin()
		virtualPinner = runtime.Pinner{}
		pinnedVirtuals = nil
		pinnedVirtualCache = threadsafe.Map[[2]uintptr, uintptr]{}
	})

	gdunsafe.SetExtension(extension{})
}

// extension is what the engine calls for the classes, instances and
// functions registered here, by the ids they were registered with: a class
// by twice where it is in classes, a method by twice where it is in
// methods, an instance by its dispatch word (see instanceID) and a virtual
// function by its own word (see virtualWord).
type extension struct{}

func classOf(id gdunsafe.ClassID) *classImplementation {
	return classes.Get(gdextension.ExtensionClassID(id >> 1))
}

func methodOf(id gdunsafe.FunctionID) *methodImplementation {
	return methods.Get(gdextension.FunctionID(id >> 1))
}

func instanceOf(id gdunsafe.InstanceID) *instanceImplementation {
	return instances.Get(gdextension.ExtensionInstanceID(id))
}

// handover returns a variant for the engine to keep: the variant itself if
// nothing else holds it, a copy of its words if it is borrowed.
func handover(v gd.Variant) gdunsafe.Variant {
	if raw, ok := pointers.End(v); ok {
		return gdunsafe.Variant(raw)
	}
	return gdunsafe.Variant(pointers.Get(v))
}

func (extension) InstanceSet(instance gdunsafe.InstanceID, field gdunsafe.StringName, value gdunsafe.Variant) bool {
	defer gd.Recover()
	return instanceOf(instance).Set(pointers.Let[gd.StringName](gdcast.StringNameWord(field)), pointers.Let[gd.Variant]([3]uint64(value)).Copy())
}

func (extension) InstanceGet(instance gdunsafe.InstanceID, field gdunsafe.StringName) (result gdunsafe.Variant, ok bool) {
	defer gd.Recover()
	v, ok := instanceOf(instance).Get(pointers.Let[gd.StringName](gdcast.StringNameWord(field)))
	if !ok {
		return result, false
	}
	return handover(v), true
}

func (extension) InstancePropertyList(instance gdunsafe.InstanceID) (list gdunsafe.PropertyList) {
	defer gd.Recover()
	return instanceOf(instance).GetPropertyList()
}

func (extension) InstanceValidateProperty(instance gdunsafe.InstanceID, property *gdunsafe.Property) (ok bool) {
	defer gd.Recover()
	return instanceOf(instance).ValidateProperty(property)
}

func (extension) InstanceHasDefault(instance gdunsafe.InstanceID, field gdunsafe.StringName) (ok bool) {
	defer gd.Recover()
	return instanceOf(instance).PropertyCanRevert(pointers.Let[gd.StringName](gdcast.StringNameWord(field)))
}

func (extension) InstanceGetDefault(instance gdunsafe.InstanceID, field gdunsafe.StringName) (result gdunsafe.Variant, ok bool) {
	defer gd.Recover()
	v, ok := instanceOf(instance).PropertyGetRevert(pointers.Let[gd.StringName](gdcast.StringNameWord(field)))
	if !ok {
		return result, false
	}
	return handover(v), true
}

func (extension) InstanceString(instance gdunsafe.InstanceID) (result gdunsafe.String) {
	defer gd.Recover()
	s, ok := instanceOf(instance).ToString()
	if !ok {
		return result
	}
	if raw, ok := pointers.End(s); ok {
		return gdcast.String(raw)
	}
	return gdcast.String(pointers.Get(s))
}

func (extension) InstanceReference(instance gdunsafe.InstanceID, increment bool) {
	if increment {
		instanceOf(instance).Reference()
		return
	}
	instanceOf(instance).Unreference()
}

func (extension) InstanceNotification(instance gdunsafe.InstanceID, what int32, reverse bool) {
	defer gd.Recover()
	instanceOf(instance).Notification(Object.Notification(what), reverse)
	gdreference.Barrier()
}

func (extension) InstanceFree(instance gdunsafe.InstanceID) {
	id := gdextension.ExtensionInstanceID(instance)
	if impl := instances.Get(id); impl != nil {
		impl.Free()
	}
	instances.Del(id)
}

func (extension) PointerCall(instance gdunsafe.InstanceID, fn gdunsafe.FunctionID, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	defer gd.Recover()
	var receiver *instanceImplementation
	if instance != 0 {
		receiver = instanceOf(instance)
	}
	methodOf(fn).checked(receiver, gdextension.Pointer(args), gdextension.Pointer(result))
	gdreference.Barrier()
}

func (extension) VirtualCall(instance gdunsafe.InstanceID, fn gdunsafe.FunctionID, args gdunsafe.PointerTo[gdunsafe.Pointer], result gdunsafe.MutablePointer) {
	virtualCall(gdextension.ExtensionInstanceID(instance), gdextension.Pointer(fn), gdextension.Pointer(result), gdextension.Pointer(args))
}

// virtualCall calls a virtual function: callData is the word the engine
// was given for it (see virtualWord).
func virtualCall(instance gdextension.ExtensionInstanceID, callData, result, args gdextension.Pointer) {
	defer gd.Recover()
	pv := virtualOf(callData)
	if pv.tick != nil && instance != 0 {
		pv.tick(unsafe.Pointer(uintptr(instance)), Float.X(gd.UnsafeGet[float64](args, 0)))
		gdreference.Barrier()
		return
	}
	if ptr, ok := fastInterface(pv.tab, instance); ok {
		pv.fn(ptr, args, result)
		gdreference.Barrier()
		return
	}
	receiver := instances.Get(instance)
	if receiver == nil {
		return
	}
	ptr, ok := receiver.Interface()
	if !ok {
		return
	}
	pv.fn(ptr, args, result)
	gdreference.Barrier()
}

func (extension) DynamicCall(instance gdunsafe.InstanceID, fn gdunsafe.FunctionID, args gdunsafe.Variants) (result gdunsafe.Variant, failure gdunsafe.Error) {
	defer gd.Recover() // a panic is reported, and the call returns nothing.
	var receiver *instanceImplementation
	if instance != 0 {
		receiver = instanceOf(instance)
	}
	var variants = make([]gd.Variant, args.Len())
	for i := range variants {
		variants[i] = pointers.Let[gd.Variant]([3]uint64(args.Index(i)))
	}
	v, err := methodOf(fn).dynamic(receiver, variants...)
	gdreference.Barrier()
	if err != nil {
		return result, gdunsafe.InvalidMethod()
	}
	return handover(v), failure
}

func (extension) ClassCreate(class gdunsafe.ClassID, notify_postinitialize bool) gdunsafe.Object {
	obj := gdreference.GetObject(classOf(class).CreateInstance(notify_postinitialize)[0])
	if threadcheck.Main() && ring.Main.Pending() {
		ring.Main.Flush()
	}
	return gdcast.Object(obj)
}

func (extension) ClassRecreate(class gdunsafe.ClassID, obj gdunsafe.Object) gdunsafe.InstanceID {
	return 0
}

func (extension) ClassVirtual(class gdunsafe.ClassID, method gdunsafe.StringName, hash uint32) gdunsafe.FunctionID {
	name := gdcast.StringNameWord(method)
	key := [2]uintptr{uintptr(class), uintptr(name[0])}
	if cached, ok := pinnedVirtualCache.Lookup(key); ok {
		return gdunsafe.FunctionID(cached)
	}
	classImpl := classOf(class)
	virtual, ok := classImpl.GetVirtual(pointers.Let[gd.StringName](name)).(gd.ExtensionClassCallVirtualFunc)
	if !ok || virtual == nil {
		pinnedVirtualCache.Insert(key, 0)
		return 0
	}
	pv := &pinnedVirtualFunc{fn: virtual, tab: classImpl.tab, tick: classImpl.tickOf(pointers.Let[gd.StringName](name).String())}
	virtualPinner.Pin(pv)
	pinnedVirtuals = append(pinnedVirtuals, pv)
	pinnedVirtualCache.Insert(key, virtualWord(pv))
	return gdunsafe.FunctionID(virtualWord(pv))
}
