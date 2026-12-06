package classdb

import (
	"reflect"
	"strings"
	"weak"

	gdunsafe "graphics.gd"

	"graphics.gd/classdb/Engine"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/String"
)

func init() {
	gdclass.ScriptAttach = attachScript
	gdclass.ScriptDescribe = describeScript
}

// scriptClass is what is worked out once for a Go class that is attached to
// objects as a script, instead of being registered with the engine as a class
// of its own.
type scriptClass struct {
	class   classImplementation
	info    gdclass.ScriptInfo
	methods map[string]reflect.Method // by the name the engine calls them
	fields  []reflect.StructField     // the properties
}

var scriptClasses = make(map[reflect.Type]*scriptClass)

// scriptClassOf describes the class rtype, which embeds an Extension as an
// extension class does: its exported fields are the script's properties and
// signals, its methods are the script's methods, and those named after a
// virtual method of the class it extends (Process for _process) are called
// by that name too.
func scriptClassOf(rtype reflect.Type) *scriptClass {
	if known, ok := scriptClasses[rtype]; ok {
		return known
	}
	reference := reflect.New(rtype).Interface().(gdclass.Interface)
	superType := gdclass.SuperType(reference)
	super := reflect.New(superType).Elem().Interface()
	_, tool := reference.(Tool)
	script := &scriptClass{
		class: classImplementation{
			SuperType:      superType,
			Type:           rtype,
			Tool:           tool || runsInEditor(super),
			InEditor:       Engine.IsEditorHint(),
			VirtualMethods: reference.Virtual,
			Constructor:    func() reflect.Value { return reflect.New(rtype) },
		},
		info: gdclass.ScriptInfo{
			Name: nameOf(rtype),
			Base: nameOf(superType),
		},
		methods: make(map[string]reflect.Method),
	}
	script.info.Tool = script.class.Tool
	if _, ok := super.(interface{ AsRefCounted() [1]gd.RefCounted }); ok {
		script.class.RefCounted = true
	}
	parent, hasClass := rtype.FieldByName("Class")
	for method := range reflect.PointerTo(rtype).Methods() {
		if !method.IsExported() || strings.HasPrefix(method.Name, "As") {
			continue
		}
		switch method.Name {
		case "Super", "UnsafePointer", "Virtual", "OnRegister":
			continue
		case "Ready":
			continue // called as the node is told that it is ready, see instanceImplementation.ready
		}
		if hasClass {
			if _, ok := reflect.PointerTo(parent.Type).MethodByName(method.Name); ok {
				continue
			}
		}
		name := String.ToSnakeCase(method.Name)
		if reference.Virtual("_" + name).IsValid() {
			name = "_" + name
		}
		script.methods[name] = method
		if !strings.HasPrefix(name, "_") {
			// the editor names the method it connects a signal to with an
			// underscore (_on_button_pressed), which no Go method begins with.
			if _, taken := script.methods["_"+name]; !taken {
				script.methods["_"+name] = method
			}
		}
		script.info.Methods = append(script.info.Methods, name)
	}
	for _, field := range reflect.VisibleFields(rtype) {
		if !field.IsExported() || field.Anonymous || field.Name == "Object" || field.Tag.Get("gd") == "-" {
			continue
		}
		if _, ok := field.Type.MethodByName("AsNode"); ok {
			continue // a child node
		}
		name := String.ToSnakeCase(field.Name)
		if tag := field.Tag.Get("gd"); tag != "" {
			name = tag
		}
		if (field.Type.Kind() == reflect.Chan && field.Type.ChanDir() == reflect.SendDir) || reflect.PointerTo(field.Type).Implements(reflect.TypeFor[Signal.Pointer]()) {
			name, _, _ = strings.Cut(name, "(")
			script.info.Signals = append(script.info.Signals, name)
			continue
		}
		if _, ok := gd.VariantTypeOf(field.Type); !ok {
			continue
		}
		field.Name = name
		script.fields = append(script.fields, field)
		script.info.Properties = append(script.info.Properties, field)
	}
	scriptClasses[rtype] = script
	return script
}

func describeScript(rtype reflect.Type) gdclass.ScriptInfo { return scriptClassOf(rtype).info }

// attachScript makes a value of the Go class rtype for an object that
// exists already, and returns the script instance that the engine reaches
// the value through. The engine owns the object, and frees the instance when
// the object is freed or its script is changed.
func attachScript(rtype reflect.Type, owner, script, language gdunsafe.Object) gdunsafe.ScriptInstance {
	class := scriptClassOf(rtype)
	value := class.class.Constructor()
	super := (*gdreference.Object)(value.UnsafePointer())
	gdreference.PinObject(super, owner)
	instance := class.class.reloadInstance(value, super)
	instance.weak = weak.Make(super)
	iface, _ := reflect.TypeAssert[gdclass.Pointer](value)
	instance.setStrong(iface)
	attached := &scriptInstance{
		class:    class,
		instance: instance,
		owner:    owner,
		script:   script,
		language: language,
	}
	handle := gdunsafe.NewScriptInstance(attached)
	instance.carrySignals()
	instance.OnCreate(value)
	return handle
}

// scriptInstance is a value of a Go class that is attached to an object as
// its script.
type scriptInstance struct {
	class    *scriptClass
	instance *instanceImplementation

	owner, script, language gdunsafe.Object

	fallback map[string]gd.Variant
}

func (script *scriptInstance) Owner() gdunsafe.Object    { return script.owner }
func (script *scriptInstance) Script() gdunsafe.Object   { return script.script }
func (script *scriptInstance) Language() gdunsafe.Object { return script.language }
func (script *scriptInstance) IsPlaceholder() bool       { return false }

func (script *scriptInstance) Set(property gdunsafe.StringName, value gdunsafe.Variant) bool {
	defer gd.Recover()
	return script.instance.Set(pointers.Let[gd.StringName](property), pointers.Let[gd.Variant](value).Copy())
}

func (script *scriptInstance) Get(property gdunsafe.StringName) (result gdunsafe.Variant, ok bool) {
	defer gd.Recover()
	name := pointers.Let[gd.StringName](property)
	v, ok := script.instance.Get(name)
	if !ok {
		// a signal is read as a property is (node.arrived.connect).
		if len(script.class.info.Signals) == len(script.instance.signals) {
			sname := name.String()
			for i, signal := range script.class.info.Signals {
				if signal == sname {
					return handover(gd.NewVariant(script.instance.signals[i].signal)), true
				}
			}
		}
		return result, false
	}
	return handover(v), true
}

func (script *scriptInstance) PropertyList() gdunsafe.PropertyList {
	defer gd.Recover()
	list := gdunsafe.NewPropertyList(len(script.class.fields))
	for _, field := range script.class.fields {
		field.Tag = reflect.StructTag(`gd:"` + field.Name + `"`)
		propertyOf(gd.StringName{}, field, list)
	}
	return list
}

func (script *scriptInstance) HasDefault(property gdunsafe.StringName) bool {
	defer gd.Recover()
	return script.instance.PropertyCanRevert(pointers.Let[gd.StringName](property))
}

func (script *scriptInstance) GetDefault(property gdunsafe.StringName) (result gdunsafe.Variant, ok bool) {
	defer gd.Recover()
	v, ok := script.instance.PropertyGetRevert(pointers.Let[gd.StringName](property))
	if !ok {
		return result, false
	}
	return handover(v), true
}

func (script *scriptInstance) ValidateProperty(property *gdunsafe.Property) bool {
	defer gd.Recover()
	return script.instance.ValidateProperty(property)
}

func (script *scriptInstance) Notification(what int32, reversed bool) {
	defer gd.Recover()
	script.instance.Notification(Object.Notification(what), reversed)
}

func (script *scriptInstance) EngineString() gdunsafe.String {
	defer gd.Recover()
	if s, ok := script.instance.ToString(); ok {
		return handoverString(s)
	}
	return gdunsafe.String{}
}

func handoverString(s gd.String) gdunsafe.String {
	if raw, ok := pointers.End(s); ok {
		return gdunsafe.String(raw)
	}
	return pointers.Get(s)
}

// Reference reports that the object may be destroyed when the engine's last
// reference to it goes: the value holds none of its own.
func (script *scriptInstance) Reference(increment bool) bool { return true }

func (script *scriptInstance) IsCategory(*gdunsafe.Property) bool { return false }

func (script *scriptInstance) PropertyType(property gdunsafe.StringName) (variant.Type, bool) {
	name := pointers.Let[gd.StringName](property).String()
	for _, field := range script.class.fields {
		if field.Name == name {
			vtype, ok := gd.VariantTypeOf(field.Type)
			return variant.Type(vtype), ok
		}
	}
	return variant.TypeNil, false
}

func (script *scriptInstance) PropertyState(yield func(property gdunsafe.StringName, value gdunsafe.Variant) bool) {
	defer gd.Recover()
	for _, field := range script.class.fields {
		name := gd.NewStringName(field.Name)
		value, ok := script.instance.Get(name)
		if !ok {
			continue
		}
		if !yield(pointers.Get(name), pointers.Get(value)) {
			return
		}
	}
}

func (script *scriptInstance) SetFallback(property gdunsafe.StringName, value gdunsafe.Variant) bool {
	if script.fallback == nil {
		script.fallback = make(map[string]gd.Variant)
	}
	script.fallback[pointers.Let[gd.StringName](property).String()] = pointers.Pin(pointers.Let[gd.Variant](value).Copy())
	return true
}

func (script *scriptInstance) GetFallback(property gdunsafe.StringName) (gdunsafe.Variant, bool) {
	value, ok := script.fallback[pointers.Let[gd.StringName](property).String()]
	if !ok {
		return gdunsafe.Variant{}, false
	}
	return handover(value.Copy()), true
}

func (script *scriptInstance) MethodList() gdunsafe.MethodList {
	return gdunsafe.NewMethodList(0)
}

func (script *scriptInstance) HasMethod(method gdunsafe.StringName) bool {
	if script.instance.isEditor {
		return false // only a tool script runs in the editor.
	}
	_, ok := script.class.methods[pointers.Let[gd.StringName](method).String()]
	return ok
}

func (script *scriptInstance) MethodArgumentCount(method gdunsafe.StringName) int {
	if method, ok := script.class.methods[pointers.Let[gd.StringName](method).String()]; ok {
		return method.Type.NumIn() - 1
	}
	return -1
}

func (script *scriptInstance) Call(name gdunsafe.StringName, args gdunsafe.Variants) (result gdunsafe.Variant, failure gdunsafe.Error) {
	defer gd.Recover() // a panic is reported, and the call returns nothing.
	method, ok := script.class.methods[pointers.Let[gd.StringName](name).String()]
	if !ok || script.instance.isEditor {
		return result, gdunsafe.ErrInvalidMethod()
	}
	if failure := args.ExpectedLen(method.Type.NumIn() - 1); failure != (gdunsafe.Error{}) {
		return result, failure
	}
	if profile := gdclass.ScriptProfile; profile != nil {
		defer profile(script.class.class.Type, method)()
	}
	receiver, ok := script.instance.Interface()
	if !ok {
		return result, gdunsafe.ErrInstanceIsNull()
	}
	values := make([]reflect.Value, args.Len())
	for i := range values {
		value, err := gd.ConvertToDesiredGoType(pointers.Let[gd.Variant](args.Index(i)), method.Type.In(i+1))
		if err != nil {
			Engine.Raise(err)
			return result, gdunsafe.ErrInvalidMethod()
		}
		values[i] = value
	}
	results := reflect.ValueOf(receiver).Method(method.Index).Call(values)
	gdreference.Barrier()
	if len(results) > 0 {
		return handover(gd.NewVariant(results[0].Interface())), failure
	}
	return result, failure
}

// Free is called when the engine is done with the instance: the object is
// being freed, or was given another script.
func (script *scriptInstance) Free() {
	defer gd.Recover()
	instance := script.instance
	if instance.freed {
		return
	}
	val, ok := instance.Interface()
	if ok {
		if onfree, ok := val.(interface{ OnFree() }); ok {
			onfree.OnFree()
		}
		gdreference.EndObject(val.AsObject()[0])
	}
	for _, signal := range instance.signals {
		if signal.rvalue.IsValid() {
			signal.rvalue.Close()
		}
		signal.signal.Free()
	}
	for _, value := range script.fallback {
		value.Free()
	}
	for _, addr := range instance.engineMemory {
		gdunsafe.MutablePointer(addr).Free()
	}
	instance.engineMemory = nil
	instance.setStrong(nil)
	instance.freed = true
}
