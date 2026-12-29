package classdb

import (
	"fmt"
	"iter"
	"reflect"
	"strings"

	gdunsafe "graphics.gd"
	"graphics.gd/variant"

	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/Resource"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Enum"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/RefCounted"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/String"
)

func propertyOf(class gd.StringName, field reflect.StructField, push_into gdunsafe.PropertyList) bool {
	var name = String.ToSnakeCase(field.Name)
	tag, ok := field.Tag.Lookup("gd")
	if ok {
		name = tag
	}
	var vtype variant.Type
	var hint PropertyHint
	var hintString = nameOf(field.Type)
	var enum = registerEnumsFor(class, field.Type)
	var className = nameOf(field.Type)
	if instance, ok := field.Type.MethodByName("Instance"); ok && instance.Type.NumOut() == 2 && field.Type.Name() == "ID" {
		vtype = variant.TypeObject
		className = nameOf(instance.Type.Out(0))
		hintString = className
		field.Type = instance.Type.Out(0)
	} else {
		switch {
		case enum != nil:
			vtype = variant.TypeInt
			hint |= PropertyHintEnum
			hintString = enumHint(enum)
		case field.Type.Kind() == reflect.Pointer && field.Type.Implements(reflect.TypeFor[[0]interface{ Super() Resource.Instance }]().Elem()):
			vtype = variant.TypeObject
			hint |= PropertyHintResourceType
			hintString = nameOf(field.Type.Elem())
		default:
			vtype, ok = gd.VariantTypeOf(field.Type)
			if !ok {
				return false
			}
			if vtype == variant.TypeObject {
				hintString = nameOf(field.Type)
			}
			if vtype == variant.TypeArray {
				var ok bool
				var elem reflect.Type
				var etype variant.Type
				if field.Type.Implements(reflect.TypeFor[Array.Interface]()) {
					elem = reflect.Zero(field.Type).Interface().(Array.Interface).ElemType()
					etype, ok = gd.VariantTypeOf(elem)
				} else {
					elem = field.Type.Elem()
					etype, ok = gd.VariantTypeOf(elem)
				}
				if !ok {
					return false
				}
				if etype != variant.TypeNil {
					hint |= PropertyHintArrayType
					if elem.Implements(reflect.TypeFor[Resource.Any]()) {
						hintString = fmt.Sprintf("%d/%d:%s", variant.TypeObject, PropertyHintResourceType, nameOf(elem)) // MAKE_RESOURCE_TYPE_HINT
					} else {
						hintString = etype.String()
					}
				}
			}
			if vtype == variant.TypeDictionary && field.Type.Kind() == reflect.Map {
				khint, kok := elementHint(field.Type.Key(), "")
				ehint, eok := elementHint(field.Type.Elem(), field.Tag)
				if kok && eok {
					hint = PropertyHintDictionaryType
					hintString = khint + ";" + ehint
				}
			}
		}
	}
	if field.Type.Implements(reflect.TypeFor[[0]interface{ AsResource() Resource.Instance }]().Elem()) {
		hint |= PropertyHintResourceType
	}
	if field.Type.Implements(reflect.TypeFor[[0]interface{ AsNode() Node.Instance }]().Elem()) {
		hint |= PropertyHintNodeType
	}
	var usage = PropertyUsageStorage | PropertyUsageEditor
	if vtype == variant.TypeNil {
		usage |= PropertyUsageNilIsVariant
	}
	if rangeHint, ok := field.Tag.Lookup("range"); ok {
		hint |= PropertyHintRange
		hintString = rangeHint
	}
	if multilineHint, ok := field.Tag.Lookup("multiline"); ok {
		if vtype == variant.TypePackedStringArray {
			hint = PropertyHintTypeString
			hintString = fmt.Sprintf("%d/%d:%s", variant.TypeString, PropertyHintMultilineText, multilineHint) // MAKE_RESOURCE_TYPE_HINT
		} else if vtype == variant.TypeString {
			hint = PropertyHintMultilineText
			hintString = multilineHint
		}
	}
	push_into.Push(gdunsafe.Property{
		Type:       variant.Type(vtype),
		Name:       pointers.Get(gd.NewStringName(name)),
		ClassName:  pointers.Get(gd.NewStringName(className)),
		Hint:       uint32(hint),
		HintString: pointers.Get(gd.NewString(hintString)),
		Usage:      uint32(usage),
		Meta:       0,
	})
	return true
}

// enumHint returns the hint string that lists the values of an enum.
func enumHint(enum iter.Seq2[string, int]) string {
	var hint strings.Builder
	for name, value := range enum {
		if hint.Len() > 0 {
			hint.WriteByte(',')
		}
		fmt.Fprintf(&hint, "%s:%d", name, value)
	}
	return hint.String()
}

// elementHint returns the hint string for a key or a value of a map, in the
// type/hint:string format of [PropertyHintTypeString], and false if the type
// has no variant representation. The tag is that of the map's field.
func elementHint(rtype reflect.Type, tag reflect.StructTag) (string, bool) {
	// the enum is not registered: it would belong to the class with the map, and
	// not to a class that has a field of the enum's own type (registerEnumsFor).
	if rtype.Implements(reflect.TypeFor[Enum.Any]()) {
		enum := reflect.New(rtype).Interface().(Enum.Any)
		return fmt.Sprintf("%d/%d:%s", variant.TypeInt, PropertyHintEnum, enumHint(enum.Enum)), true
	}
	vtype, ok := gd.VariantTypeOf(rtype)
	if !ok {
		return "", false
	}
	var hint PropertyHint
	var hintString string
	multiline, isMultiline := tag.Lookup("multiline")
	switch {
	case vtype == variant.TypeObject && rtype.Implements(reflect.TypeFor[[0]interface{ AsResource() Resource.Instance }]().Elem()):
		hint, hintString = PropertyHintResourceType, nameOf(rtype)
	case vtype == variant.TypeObject && rtype.Implements(reflect.TypeFor[[0]interface{ AsNode() Node.Instance }]().Elem()):
		hint, hintString = PropertyHintNodeType, nameOf(rtype)
	case vtype == variant.TypeString && isMultiline:
		hint, hintString = PropertyHintMultilineText, multiline
	case vtype == variant.TypePackedStringArray && isMultiline:
		hint = PropertyHintTypeString
		hintString = fmt.Sprintf("%d/%d:%s", variant.TypeString, PropertyHintMultilineText, multiline)
	}
	return fmt.Sprintf("%d/%d:%s", vtype, hint, hintString), true
}

// propertyFieldByName returns the field of the struct with the given Go name,
// unless it is tagged gd:"-", as such a field is not a property.
func propertyFieldByName(rvalue reflect.Value, name string) reflect.Value {
	rfield, ok := rvalue.Type().FieldByName(name)
	// Embedded fields are not properties (registration skips them too): a
	// ShaderMaterial extension embeds a field named Shader, which must not be
	// mistaken for the engine's own shader property.
	if !ok || rfield.Anonymous || rfield.Tag.Get("gd") == "-" {
		return reflect.Value{}
	}
	return rvalue.FieldByIndex(rfield.Index)
}

// Set needs to reference++ any resources that are sucessfully set.
func (instance *instanceImplementation) Set(name gd.StringName, value gd.Variant) bool {
	val, ok := instance.Interface()
	if !ok {
		return false
	}
	sname := name.String()
	setter, hasSetter := val.(interface {
		Set(string, any) bool
	})
	rvalue := reflect.ValueOf(val).Elem()
	field := propertyFieldByName(rvalue, sname)
	if !field.IsValid() || !field.CanSet() {
		for _, rfield := range reflect.VisibleFields(rvalue.Type()) {
			if !rfield.IsExported() || rfield.Anonymous {
				continue
			}
			tag, hasTag := rfield.Tag.Lookup("gd")
			if tag == "-" {
				continue // not a property, the fields after it still are.
			}
			if hasTag && !rfield.Anonymous && tag == sname {
				field = rvalue.FieldByIndex(rfield.Index)
				break
			}
			if !hasTag && String.ToSnakeCase(rfield.Name) == sname {
				field = rvalue.FieldByIndex(rfield.Index)
				break
			}
		}
		if !field.IsValid() || !field.CanSet() {
			if hasSetter {
				return setter.Set(sname, value.ConvenientInterface())
			}
			return false
		}
	}
	onSetter, hasOnSetter := val.(interface {
		OnSet(string, any)
	})
	if value.Type() == variant.TypeNil {
		nilVal := reflect.Zero(field.Type())
		releaseProperty(field)
		field.Set(nilVal)
		if hasOnSetter {
			onSetter.OnSet(name.String(), nilVal)
		}
		return true
	}
	if reflect.PointerTo(field.Type()).Implements(reflect.TypeFor[Enum.Pointer]()) {
		if value.Type() != variant.TypeInt {
			return false
		}
		intVal := int(value.Int())
		field.Addr().Interface().(Enum.Pointer).SetInt(intVal)
		if hasOnSetter {
			onSetter.OnSet(name.String(), intVal)
		}
		return true
	}
	var isExtensionClass bool
	var converted reflect.Value
	if value.Type() == variant.TypeObject && field.Kind() != reflect.Uint64 { // support setting Object.ID fields with Object
		obj := gd.VariantAsObject(value)
		ext := gd.ExtensionInstanceLookup(gdreference.GetObject(obj))
		// only assign the Go instance directly when the field can hold it,
		// fields declared with an engine class type (e.g. Resource.Instance)
		// need to go through the usual object conversion below instead.
		if ext != nil && reflect.TypeOf(ext).AssignableTo(field.Type()) {
			converted = reflect.ValueOf(ext)
			isExtensionClass = true
		}
	}
	if !converted.IsValid() {
		var err error
		converted, err = gd.ConvertToDesiredGoType(value, field.Type())
		if err != nil {
			Engine.Raise(err)
			return false
		}
	}
	if converted.Kind() == reflect.Array || isExtensionClass {
		obj, ok := converted.Interface().(gd.IsClass)
		if !ok {
			return false
		}
		if !isExtensionClass {
			ref, ok := Object.As[gd.RefCounted](obj)
			if ok {
				ref.Reference()
			}
		}
		releaseProperty(field) // after, as it can be the same one.
	}
	field.Set(converted)
	if hasOnSetter {
		onSetter.OnSet(name.String(), value.ConvenientInterface())
	}
	return true
}

// releaseProperty lets go of the resource in a field that is about to be set,
// if it is one that Set took a reference to. Any other is Go's, which lets go
// of it when nothing in Go has it any longer: one that Go made, or one of a Go
// class (see gd.ExtensionInstanceLookup).
func releaseProperty(field reflect.Value) {
	if field.IsZero() || field.Kind() != reflect.Array {
		return
	}
	counted, ok := field.Interface().(RefCounted.Any)
	if !ok {
		return
	}
	ref := counted.AsRefCounted()[0]
	raw, held := gdreference.AskObject(gdreference.Object(ref))
	if held != gdreference.TypeBorrow || raw == (gdunsafe.Object{}) {
		return
	}
	if ref.Unreference() {
		raw.Free()
	}
}

func (instance *instanceImplementation) Get(name gd.StringName) (gd.Variant, bool) {
	val, ok := instance.Interface()
	if !ok {
		return gd.Variant{}, false
	}
	getter, hasGetter := val.(interface {
		Get(string) any
	})
	sname := name.String()
	rvalue := reflect.ValueOf(val).Elem()
	field := propertyFieldByName(rvalue, String.ToPascalCase(sname))
	if !field.IsValid() {
		for _, rfield := range reflect.VisibleFields(rvalue.Type()) {
			if !rfield.IsExported() || rfield.Anonymous {
				continue
			}
			tag, hasTag := rfield.Tag.Lookup("gd")
			if tag == "-" {
				continue
			}
			if hasTag && !rfield.Anonymous && tag == sname {
				field = rvalue.FieldByIndex(rfield.Index)
				break
			}
			if !hasTag && String.ToSnakeCase(rfield.Name) == sname {
				field = rvalue.FieldByIndex(rfield.Index)
				break
			}
		}
	}
	if !field.IsValid() {
		if hasGetter {
			value := getter.Get(name.String())
			if value == nil {
				return gd.Variant{}, false
			}
			return gd.NewVariant(value), true
		}
		return gd.Variant{}, false
	}
	if field.Type().Kind() == reflect.Chan || reflect.PointerTo(field.Type()).Implements(reflect.TypeFor[Signal.Pointer]()) {
		return gd.Variant{}, false
	}
	return gd.NewVariant(field.Interface()), true
}

func (instance *instanceImplementation) GetPropertyList() gdunsafe.PropertyList {
	val, ok := instance.Interface()
	if !ok {
		return gdunsafe.PropertyList{}
	}
	if impl, ok := val.(interface {
		GetPropertyList() []Object.PropertyInfo
	}); ok {
		var list = impl.GetPropertyList()
		var results = gdunsafe.NewPropertyList(len(list))
		for _, info := range list {
			vtype, _ := gd.VariantTypeOf(info.Type)
			results.Push(gdunsafe.Property{
				Type:       variant.Type(vtype),
				Name:       pointers.Get(gd.NewStringName(info.Name)),
				ClassName:  pointers.Get(gd.NewStringName(info.ClassName)),
				Hint:       uint32(info.Hint),
				HintString: pointers.Get(gd.NewString(info.HintString)),
				Usage:      uint32(info.Usage),
				Meta:       0,
			})
		}
		return results
	}
	return gdunsafe.PropertyList{}
}

func (instance *instanceImplementation) PropertyCanRevert(name gd.StringName) bool {
	val, ok := instance.Interface()
	if !ok {
		return false
	}
	if impl, ok := val.(interface {
		PropertyCanRevert(string) bool
	}); ok {
		return bool(impl.PropertyCanRevert(name.String()))
	}
	// When only PropertyGetRevert is implemented, a non-nil revert value implies the
	// property can be reverted (Godot calls _property_can_revert before _property_get_revert).
	if impl, ok := val.(interface {
		PropertyGetRevert(string) any
	}); ok {
		if impl.PropertyGetRevert(name.String()) != nil {
			return true
		}
	}
	sname := name.String()
	rtype := reflect.TypeOf(val).Elem()
	field, ok := rtype.FieldByName(sname)
	if !ok {
		for _, rfield := range reflect.VisibleFields(rtype) {
			if rfield.Tag.Get("gd") == sname {
				field = rtype.FieldByIndex(rfield.Index)
				ok = true
				break
			}
		}
	}
	if !ok {
		return false
	}
	_, ok = field.Tag.Lookup("default")
	return ok
}
func (instance *instanceImplementation) PropertyGetRevert(name gd.StringName) (gd.Variant, bool) {
	val, ok := instance.Interface()
	if !ok {
		return gd.Variant{}, false
	}
	if impl, ok := val.(interface {
		PropertyGetRevert(string) any
	}); ok {
		if v := impl.PropertyGetRevert(name.String()); v != nil {
			return gd.NewVariant(v), true
		}
	}
	sname := name.String()
	rtype := reflect.TypeOf(val).Elem()
	field, ok := rtype.FieldByName(sname)
	if !ok {
		for _, rfield := range reflect.VisibleFields(rtype) {
			if rfield.Tag.Get("gd") == sname {
				field = rtype.FieldByIndex(rfield.Index)
				ok = true
				break
			}
		}
	}
	if !ok {
		return gd.Variant{}, false
	}
	var value = reflect.New(field.Type)
	if tag := field.Tag.Get("default"); tag != "" {
		_, err := fmt.Sscanf(tag, "%v", value.Interface())
		if err != nil {
			return gd.Variant{}, false
		}
	}
	return gd.NewVariant(value.Elem().Interface()), true
}

func (instance *instanceImplementation) ValidateProperty(property *gdunsafe.Property) bool {
	val, ok := instance.Interface()
	if !ok {
		return false
	}
	switch validate := val.(type) {
	case interface {
		ValidateProperty(Object.PropertyInfo) bool
	}:
		return bool(validate.ValidateProperty(Object.PropertyInfo{
			ClassName:  pointers.Raw[gd.StringName](property.ClassName).String(),
			Usage:      int(property.Usage),
			Type:       gd.ConvieniantGoTypeOf(variant.Type(property.Type)),
			HintString: pointers.Raw[gd.String](property.HintString).String(),
			Hint:       int(property.Hint),
			Name:       pointers.Raw[gd.StringName](property.Name).String(),
		}))
	}
	return true
}
