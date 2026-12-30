//go:build !generate

package gd

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

type ExtensionClassCallVirtualFunc func(any, gdunsafe.Pointer, gdunsafe.Pointer)

var ExtensionInstanceLookup func(gdunsafe.Object) any
var ExtensionInstanceGoOnly func(gdunsafe.Object, bool) (gdreference.Object, bool)

// ExtensionWithClasses returns the program's extension with what the engine
// calls for the classes that classdb registers, which sets it, added to it.
// The start-up sets what it returns (see gdunsafe.Init).
var ExtensionWithClasses func(gdunsafe.ExtensionImplementation) gdunsafe.ExtensionImplementation

// ExtensionInstanceAdopt wraps an existing engine object of the given
// registered class in a fresh Go instance and rebinds the object's
// extension instance to it. Installed by the classdb package; used by
// the hot-reload runtime (graphics.gd/startup with -tags reloads) to
// hand objects that outlived a swapped-out wasm module over to its
// replacement.
var ExtensionInstanceAdopt func(class uintptr, obj gdunsafe.Object) uintptr

// ExtensionInstanceAdopted is called for each instance that was adopted, once
// all of them are. Set by package classdb.
var ExtensionInstanceAdopted func(instance uintptr)

// ScriptInstanceAdopt attaches the class of a script (see
// graphics.gd/internal/golang) to an object that the script is attached to
// already, for a module that takes over from another. Installed by the
// script language.
var ScriptInstanceAdopt func(script, owner gdunsafe.Object)

type NotificationType int32

func PointerWithOwnershipTransferredToGo(ptr gdunsafe.Object) gdreference.Object {
	if ptr == (gdunsafe.Object{}) {
		return gdreference.Object{}
	}
	if obj, ok := ExtensionInstanceGoOnly(ptr, true); ok {
		return obj
	}
	return gdreference.OwnObject(ptr, Free)
}

func PointerBorrowedTemporarily(ptr gdunsafe.Object) gdreference.Object {
	if ptr == (gdunsafe.Object{}) {
		return gdreference.Object{}
	}
	return gdreference.LetObject(ptr)
}

func PointerWithOwnershipTransferredToGodot(obj gdreference.Object) gdunsafe.Object {
	raw, ok := gdreference.EndObject(obj)
	if !ok {
		panic("illegal transfer of ownership from Go -> Godot")
	}
	if raw == (gdunsafe.Object{}) {
		return raw
	}
	ExtensionInstanceGoOnly(raw, false)
	return raw
}

func PointerQueueFree(ptr gdreference.Object) {
	gdreference.EndObject(ptr)
}

func PointerMustAssertInstanceID[T pointers.Generic[T, [3]uint64]](ptr gdunsafe.Object) T {
	if ptr == (gdunsafe.Object{}) {
		return T{}
	}
	id := ptr.ID()
	return pointers.Let[T]([3]uint64{gdcast.To[uint64](ptr), uint64(id)})
}

func PointerLifetimeBoundTo(obj [1]gdreference.Object, ptr gdunsafe.Object) gdreference.Object {
	if ptr == (gdunsafe.Object{}) {
		return gdreference.Object{}
	}
	return gdreference.LetObject(ptr)
}

func CallerIncrements(obj [1]gdreference.Object) gdunsafe.Object {
	RefCounted(obj[0]).Reference()
	return ObjectChecked([1]gdreference.Object{gdreference.Object(obj[0])})
}

func ObjectChecked(obj [1]gdreference.Object) gdunsafe.Object {
	raw := gdreference.GetObject(obj[0])
	if raw == (gdunsafe.Object{}) {
		panic("use of an invalid reference (please read https://the.graphics.gd/guide/memory)")
	}
	return raw
}

func (self RefCounted) AsObject() [1]gdreference.Object {
	return *(*[1]gdreference.Object)(unsafe.Pointer(&self))
}

func (class RefCounted) Virtual(s string) reflect.Value {
	return reflect.Value{}
}

func (self RefCounted) Free() {
	ObjectFree(self.AsObject()[0])
}

func (self *RefCounted) SetObject(obj [1]gdreference.Object) bool {
	ref := objectCast(gdreference.GetObject(obj[0]), refCountedClassTag)
	if ref != (gdunsafe.Object{}) {
		*self = RefCounted(obj[0])
		return true
	}
	return false
}

func ObjectIsAlive(raw [3]uint64) bool {
	return raw[1] == 0 || gdunsafe.ObjectID(raw[1]).Object() != (gdunsafe.Object{})
}

var debugFree = strings.Contains(os.Getenv("GDDEBUG"), "free")

// ReferenceCount returns the reference count of a RefCounted object, -1 for
// any other object.
func ReferenceCount(raw gdunsafe.Object) int {
	ref := objectCast(raw, refCountedClassTag)
	if ref == (gdunsafe.Object{}) {
		return -1
	}
	return RefCounted(gdreference.RawObject(ref)).GetReferenceCount()
}

// UnsafeSetRefCounted writes the result of a pointer call whose type is a
// Ref<T>, which is the engine's: it takes its own reference to obj (see
// gdunsafe.MutablePointer.SetRef), and the caller keeps the one it has.
func UnsafeSetRefCounted(result gdunsafe.Pointer, obj gdunsafe.Object) {
	gdunsafe.MutablePointer(result).SetRef(obj)
}

// Reference takes one more reference to a RefCounted object, and reports
// whether it could: one that is being freed has none to add to.
func Reference(raw gdunsafe.Object) bool {
	ref := objectCast(raw, refCountedClassTag)
	if ref == (gdunsafe.Object{}) || RefCounted(gdreference.RawObject(ref)).GetReferenceCount() == 0 {
		return false
	}
	RefCounted(gdreference.RawObject(ref)).Reference()
	return true
}

// Unreference drops one reference to a RefCounted object, which must not be
// the last.
func Unreference(raw gdunsafe.Object) {
	if ref := objectCast(raw, refCountedClassTag); ref != (gdunsafe.Object{}) {
		RefCounted(gdreference.RawObject(ref)).Unreference()
	}
}

func Free(raw gdunsafe.Object) {
	if raw == (gdunsafe.Object{}) {
		return
	}
	ref := objectCast(raw, refCountedClassTag)
	if ref != (gdunsafe.Object{}) {
		// Important that we don't destroy RefCounted objects, instead
		// they should be unreferenced instead.
		if last := RefCounted(gdreference.RawObject(ref)).Unreference(); !last {
			return
		}
	}
	if debugFree {
		fmt.Println(raw)
		fmt.Fprintln(os.Stderr, "FREE ", ObjectGetClass(gdreference.RawObject(raw)).String())
		fmt.Println(runtime.Caller(2))
	}
	if threadcheck.Main() {
		ring.Main.Flush()
		if NodeProcessing.Hold != nil && NodeProcessing.Hold(raw) {
			return
		}
	} else if !threadcheck.Engine() {
		// user goroutine: destructors run on the thread that frees (Node's
		// scene-tree teardown is main-thread-only), so free on the main
		// thread, in queue order behind this goroutine's buffered uses.
		ring.Threads.Run(func() {
			ring.Main.Flush()
			raw.Free()
		})
		return
	}
	raw.Free()
}

func ObjectFree(self gdreference.Object) {
	raw, ok := gdreference.EndObject(self)
	if !ok {
		return
	}
	Free(raw)
}

type Class[T any, S IsClass] struct {
	_     [0]*T
	super S
}

func (class *Class[T, S]) AsObject() [1]gdreference.Object {
	return class.super.AsObject()
}

func (class Class[T, S]) class() S { return class.super } //lint:ignore U1000 false positive.

func (class *Class[T, S]) Super() *S { return &class.super }

func (class Class[T, S]) Virtual(s string) reflect.Value {
	return class.super.Virtual(s)
}

func VirtualByName(class IsClass, name string) reflect.Value {
	return class.Virtual(name)
}

func classNameOf(rtype reflect.Type) string {
	if rtype.Kind() == reflect.Pointer || rtype.Kind() == reflect.Array {
		return classNameOf(rtype.Elem())
	}
	if rtype.Implements(reflect.TypeFor[[0]IsClass]().Elem()) {
		if rtype.Field(0).Anonymous {
			if rename, ok := rtype.Field(0).Tag.Lookup("gd"); ok {
				return rename
			}
		}
		if rtype.Name() == "" && rtype.Field(0).Anonymous {
			return classNameOf(rtype.Field(0).Type)
		}
		return strings.TrimPrefix(rtype.Name(), "class")
	}
	return ""
}

type Singleton interface {
	IsSingleton()
}

type Extends[T IsClass] interface {
	class() T

	Virtual(string) reflect.Value
}

type PointerToClass interface {
	IsClass
	SetPointer([1]gdreference.Object)
}

type ObjectAny interface {
	AsObject() [1]gdreference.Object
}

type IsClass interface {
	Virtual(string) reflect.Value
	AsObject() [1]gdreference.Object
}

type IsClassCastable interface {
	SetObject([1]gdreference.Object) bool
}

// BindStruct is installed by the classdb/Node package. After a successful
// cast of a plain struct type (one that embeds a class Instance), it fills
// the struct's remaining class-typed fields with deferred references that
// resolve by node path relative to the object that was cast. See
// [Object.As] and https://github.com/quaadgras/graphics.gd/discussions/283
var BindStruct func(value any, root [1]gdreference.Object)

// objectCast returns obj if it is of the class the tag is for (or of one
// that extends it), 0 if it is not.
func objectCast(obj gdunsafe.Object, to gdunsafe.ClassTag) gdunsafe.Object {
	return obj.Cast(to)
}
