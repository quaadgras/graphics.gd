// Package Object provides methods for working with Object instances.
package Object

import (
	"reflect"
	"unsafe"

	gdunsafe "graphics.gd"

	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Error"
	"graphics.gd/variant/Signal"
)

// ID uniquely and opaquely identifies an Object instance.
type ID uint64

// Instance returns the Object instance identified by this ID.
func (id ID) Instance() Instance { //gd:instance_from_id is_instance_id_valid
	if id == 0 || gd.Held(uint64(id)) {
		return Nil
	}
	instance := gdunsafe.ObjectID(gdunsafe.ObjectID(id)).Object()
	if instance == (gdunsafe.Object{}) {
		return Nil
	}
	return Instance([1]gdreference.Object{gdreference.LetObject(instance)})
}

type Notification int

const (
	NotificationPostInitialize    Notification = 0 // Notification received when the object is initialized, before its script is attached. Used internally.
	NotificationPreDelete         Notification = 1 // Notification received when the object is about to be deleted. Can be used like destructors in object-oriented programming languages.
	NotificationExtensionReloaded Notification = 2 // Notification received when the object finishes hot reloading. This notification is only sent for extensions classes and derived.
)

/*
Instance is an advanced Variant type. All classes in the engine inherit from Object. Each class may define new properties, methods or
signals, which are available to all inheriting classes. For example, a Sprite2D instance is able to call Node.add_child because it
inherits from Node.

You can create new instances, using [New].

Objects can have a Script attached to them. Once the Script is instantiated, it effectively acts as an extension to the base class,
allowing it to define and inherit new properties, methods and signals.

Each [Interface] method can be overidden independently:

	type Interface interface {
		Get(property string) any
		GetPropertyList() []ClassDB.PropertyInfo
		Notification(what int, reversed bool)
		PropertyCanRevert(property string) bool
		PropertyGetRevert(property string) any
		Set(property string, value any) bool
		ToString() string
		ValidateProperty(ClassDB.PropertyInfo)
	}
*/
type Instance [1]gdreference.Object

// Extension can be embedded in a struct to create a new class. T should be the type of the struct
// that embeds this Extension.
type Extension[T gdclass.Interface] struct {
	gdclass.Extension[T, Instance]
}

// Singleton can be embedded in a struct to create a new singleton. T should be the type of the struct
// that embeds this Extension.
type Singleton[T gdclass.Interface] = Extension[T]

var otype gdunsafe.ClassTag

func init() {
	gdclass.Register("Object", func(ptr gdreference.Object) any { return Instance{ptr} })
	gd.Links = append(gd.Links, func() {
		name := gdunsafe.UTF8.DecodeName("Object")
		otype = gdunsafe.Class(name).Tag()
		gdunsafe.Free(name)
	})
}

func (self *Instance) SetObject(obj [1]gdclass.Object) bool {
	if gdreference.GetObject(obj[0]).Cast(otype) != (gdunsafe.Object{}) {
		self[0] = *(*gdclass.Object)(unsafe.Pointer(&obj))
		return true
	}
	return false
}

func (class *Extension[T]) AsObject() [1]gdreference.Object { return class.Super() }

// Nil is a nil Object instance. Useful for comparisons.
var Nil Instance

type Interface interface {
	Get(property string) any
	GetPropertyList() []PropertyInfo
	Notification(what int, reversed bool)
	PropertyCanRevert(property string) bool
	PropertyGetRevert(property string) any
	Set(property string, value any) bool
	ToString() string
	ValidateProperty(PropertyInfo)
}

type PropertyInfo struct {
	ClassName  string       `gd:"class_name"`
	Name       string       `gd:"name"`
	Hint       int          `gd:"hint"`
	HintString string       `gd:"hint_string"`
	Type       reflect.Type `gd:"type"`
	Usage      int          `gd:"usage"`
}

// New creates a new Object instance.
func New() Instance {
	if !gd.Linked {
		var placeholder Instance
		*(*gdreference.Object)(unsafe.Pointer(&placeholder)) = gdreference.NewObject()
		gd.StartupFunctions = append(gd.StartupFunctions, func() {
			if gd.Linked {
				raw, _ := gdreference.EndObject(New().AsObject()[0])
				gdreference.SetObject(*(*gdreference.Object)(unsafe.Pointer(&placeholder)), raw)
				gd.RegisterCleanup(func() {
					raw.Free()
				})
			}
		})
		return placeholder
	}
	return Instance{gdreference.OwnObject(gdunsafe.New(gdcast.Class(pointers.Get(gd.NewStringName("Object")))), gd.Free)}
}

func (obj Instance) AsObject() [1]gdreference.Object { return obj }
func (self *Instance) UnsafePointer() unsafe.Pointer { return unsafe.Pointer(self) }

// Virtual method lookup.
func (obj Instance) Virtual(name string) reflect.Value { return reflect.Value{} }

// ClassName returns the object's built-in class name, as a string.
func (obj Instance) ClassName() string { //gd:Object.get_class
	return gd.ObjectGetClass(obj[0]).String()
}

// CanTranslateMessages returns true if the object is allowed to translate messages with tr and tr_n.
// See also [Instance.SetMessageTranslation].
func (obj Instance) CanTranslateMessages() bool { //gd:Object.can_translate_messages
	return bool(gd.ObjectCanTranslateMessages(obj[0]))
}

// ID returns the object's unique instance ID. This ID can be saved in EncodedObjectAsID, and can be used
// to retrieve this object instance with [ID.Instance].
func (obj Instance) ID() ID { //gd:Object.get_instance_id
	var id gdunsafe.ObjectID
	id = gdunsafe.ObjectID(gdreference.GetObject(obj[0]).ID())
	return ID(id)
}

// SignalsBlocked returns true if the object is blocking its signals from being emitted.
// See [Instance.SetSignalsBlocked].
func (obj Instance) SignalsBlocked() bool { //gd:Object.is_blocking_signals
	return bool(gd.ObjectIsBlockingSignals(obj[0]))
}

// NotifyPropertyListChanged emits the property_list_changed signal. This is mainly used to
// refresh the editor, so that the Inspector and editor plugins are properly updated.
func (obj Instance) NotifyPropertyListChanged() { //gd:Object.notify_property_list_changed
	gd.ObjectNotifyPropertyListChanged(obj[0])
}

// SetBlockSignals if set to true, the object becomes unable to emit signals. Signal connections will
// not work, until it is set to false.
func (obj Instance) SetSignalsBlocked(enable bool) { //gd:Object.set_block_signals
	gd.ObjectSetBlockSignals(obj[0], enable)
}

// SetMessageTranslation if set to true, allows the object to translate messages with tr and tr_n.
// Enabled by default. See also [Instance.CanTranslateMessages].
func (obj Instance) SetMessageTranslation(enable bool) { //gd:Object.set_message_translation
	gd.ObjectSetMessageTranslation(obj[0], enable)
}

// SetScript attaches script to the object, and instantiates it. As a result, the script's _init is called.
// A Script is used to extend the object's functionality.
//
// If a script already exists, its instance is detached, and its property values and state are lost. Built-in
// property values are still kept.
func (obj Instance) SetScript(script [1]gdclass.Script) { //gd:Object.set_script
	gd.PointerWithOwnershipTransferredToGodot(gdclass.GetScript(script[0])[0])
	value := gd.NewVariant(gdclass.GetScript(script[0])[0])
	if gd.Elsewhere() {
		gd.LaterWith(func(objects []gdreference.Object) {
			gd.ReleaseNodeProcess([1]gdreference.Object{objects[0]})
			gd.ObjectSetScript(objects[0], value)
		}, obj.AsObject())
		return
	}
	gd.ReleaseNodeProcess([1]gdreference.Object{obj[0]})
	gd.ObjectSetScript(obj[0], value)
}

// String returns a String representing the object. Defaults to "<ClassName#RID>". Override _to_string to
// customize the string representation of the object.
func (obj Instance) String() string { //gd:Object.to_string
	if obj == Nil {
		return "<Nil>"
	}
	return gd.ObjectToString(obj[0]).String()
}

// Translate translates a message, using the translation catalogs configured in the Project Settings.
// Note that most Control nodes automatically translate their strings, so this method is mostly useful
// for formatted strings or custom drawn text.
//
// If [Instance.CanTranslateMessages] is false, or no translation is available, this method returns the
// message without changes. See [Instance.SetMessageTranslation].
func (obj Instance) Translate(message string) string { //gd:Object.tr
	return gd.ObjectTr(obj[0], gd.NewStringName(message), gd.NewStringName("")).String()
}

// Translation translates a message or plural_message, using the translation catalogs configured in the Project Settings.
// Further context can be specified to help with the translation.
//
// If [Instance.CanTranslateMessages] is false, or no translation is available, this method returns message or plural_message,
// without changes. See [Instance.SetMessageTranslation].
//
// The n is the number, or amount, of the message's subject. It is used by the translation system to fetch the correct plural
// form for the current language.
//
// For detailed examples, see Localization using gettext.
//
// Note: Negative and float numbers may not properly apply to some countable subjects. It's recommended to handle these cases
// with [Instance.Translate].
//
// Note: This method can't be used without an Object instance, as it requires the [Instance.CanTranslateMessages] method.
// To translate strings in a static context, use [TranslationServer.TranslatePlural].
func (obj Instance) Translation(message string, plural_message string, n int, context string) string { //gd:Object.tr_n
	return gd.ObjectTrN(obj[0], gd.NewStringName(message), gd.NewStringName(plural_message), gd.Int(n), gd.NewStringName(context)).String()
}

// Connect connects a signal by name to a callable. Optional flags can be also added to configure the connection's behavior
// (see Signal.Flags constants).
//
// A signal can only be connected once to the same Callable. If the signal is already connected, this method returns
// Error.InvalidParameter and pushes an error message, unless the signal is connected with [Signal.Weak]. To prevent this,
// use [Instance.IsConnected] first to check for existing connections.
//
// If the callable's object is freed, the connection will be lost.
func (obj Instance) Connect(signal string, callable any, flags ...Signal.Flags) error { //gd:Object.connect
	var all_flags Signal.Flags
	for _, f := range flags {
		all_flags |= f
	}
	err := Error.Code(gd.ObjectConnect(obj[0], gd.NewStringName(signal), gd.NewCallable(callable), gd.Int(all_flags)))
	if err != 0 {
		return err
	}
	return nil
}

// IsConnected returns true if a connection exists between the given signal name and callable.
func (obj Instance) IsConnected(signal string, callable any) bool { //gd:Object.is_connected
	return gd.ObjectIsConnected(obj[0], gd.NewStringName(signal), gd.NewCallable(callable))
}

// Use keeps an object alive, preventing it from being garbage collected until the next frame.
func Use(obj interface{ AsObject() [1]gdclass.Object }) {
	if p, ok := obj.(gdclass.Pointer); ok {
		gdreference.UseObject((*gdreference.Object)(reflect.ValueOf(p).UnsafePointer()))
	} else {
		var obj = obj.AsObject()
		gdreference.UseObject(&obj[0])
	}
}

// Signal returns the signal with the given name, or a nil signal if it does not exist.
func (obj Instance) Signal(name string) Signal.Any {
	signal := gd.NewSignalOf(obj, gd.NewStringName(name))
	if signal == (gd.Signal{}) {
		return Signal.Nil
	}
	return Signal.Via(gd.WrapSignal(signal))
}

// HasMethod returns true if the object has a method with the given name.
func (obj Instance) HasMethod(name string) bool { //gd:Object.has_method
	return gd.ObjectHasMethod(obj[0], gd.NewStringName(name))
}

type MethodInfo struct {
	Name        string         `gd:"name"`
	Args        []PropertyInfo `gd:"args"`
	DefaultArgs []any          `gd:"default_args"`
	ReturnValue PropertyInfo   `gd:"return"`
	Flags       int            `gd:"flags"`
}

// SetMeta adds or changes the entry name inside the object's metadata. The metadata
// value can be any Variant, although some types cannot be serialized correctly.
//
// If value is null, the entry is removed. This is the equivalent of using
// [Instance.RemoveMeta]. See also [Instance.HasMeta] and [Instance.GetMeta].
//
// Note: A metadata's name must be a valid identifier as per
// [String.IsValidIdentifier] method.
//
// Note: Metadata that has a name starting with an underscore (_) is considered
// editor-only. Editor-only metadata is not displayed in the Inspector and should
// not be edited, although it can still be found by this method.
func (obj Instance) SetMeta(property string, value any) { //gd:Object.set_meta
	gd.ObjectSetMeta(obj.AsObject()[0], gd.NewStringName(property), gd.NewVariant(value))
}

// Returns true if a metadata entry is found with the given name.
//
// Note: A metadata's name must be a valid identifier as per
// [String.IsValidIdentifier] method.
func (obj Instance) HasMeta(name string) bool { //gd:Object.has_meta
	return gd.ObjectHasMeta(obj.AsObject()[0], gd.NewStringName(name))
}

// Returns the object's metadata value for the given entry name. If the entry does
// not exist, returns default. If default is null, an error is also generated.
//
// Note: A metadata's name must be a valid identifier as per
// [String.IsValidIdentifier] method.
//
// Note: Metadata that has a name starting with an underscore (_) is considered
// editor-only. Editor-only metadata is not displayed in the Inspector and should
// not be edited, although it can still be found by this method.
func (obj Instance) GetMeta(property string) any { //gd:Object.get_meta
	return gd.ObjectGetMeta(obj.AsObject()[0], gd.NewStringName(property)).ConvenientInterface()
}
