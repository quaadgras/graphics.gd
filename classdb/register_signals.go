package classdb

import (
	"fmt"
	"reflect"
	"strings"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/variant"

	gd "graphics.gd/internal"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/String"
)

// registerSignals registers [Signal.Any], [Signal.Pair], [Signal.Trio] and [Signal.Quad] fields as signals
// emittable by the class, when the class is instantiated, the signal field needs to injected into the field
// so that it can be used and emitted.
func registerSignals(class gd.StringName, rtype reflect.Type) {
	for _, field := range visibleFieldsCached(rtype) {
		name := String.ToSnakeCase(field.Name)
		if !field.IsExported() {
			continue
		}
		if tag := field.Tag.Get("gd"); tag != "" {
			name = tag
		}
		name = strings.TrimSuffix(name, ")")
		name, args, _ := strings.Cut(name, "(")
		argNames := strings.Split(args, ",")
		if reflect.PointerTo(field.Type).Implements(reflect.TypeFor[Signal.Pointer]()) {
			var signalName = gd.NewStringName(name)
			var emit, ok = field.Type.MethodByName("Emit")
			if !ok {
				panic("gdextension.RegisterClass: Signal[T] Emit method not found")
			}
			ftype := emit.Type
			if ftype.Kind() != reflect.Func {
				panic("gdextension.RegisterClass: Signal[T] Emit field must be a function")
			}
			if ftype.NumOut() != 0 {
				panic(fmt.Sprintf("gdextension.RegisterClass: %v.%v must not return any values",
					rtype.Name(), name))
			}
			var args = gdunsafe.NewPropertyList(ftype.NumIn() - 1)
			for i := 1; i < ftype.NumIn(); i++ {
				vtype, ok := gd.VariantTypeOf(ftype.In(i))
				if ok {
					name := fmt.Sprintf("arg%d", i)
					if i-1 < len(argNames) {
						name = argNames[i-1]
					}
					args.Push(gdunsafe.Property{
						Type:       variant.Type(vtype),
						Name:       gdcast.StringName(pointers.Get(gd.NewStringName(name))),
						ClassName:  gdcast.StringName(pointers.Get(gd.NewStringName(nameOf(ftype.In(i))))),
						Hint:       0,
						HintString: gdcast.String(pointers.Get(gd.NewString(""))),
						Usage:      0,
						Meta:       0,
					})
				}
			}
			gdcast.Class(pointers.Get(class)).RegisterSignal(gdcast.StringName(pointers.Get(signalName)), args)
			args.Free()
		}
		if field.Type.Kind() == reflect.Chan && field.Type.ChanDir() == reflect.SendDir {
			var signalName = gd.NewStringName(name)
			var etype = field.Type.Elem()
			if etype.Kind() == reflect.Func {
				var args = gdunsafe.NewPropertyList(etype.NumOut())
				for i := 0; i < etype.NumOut(); i++ {
					arg := etype.Out(i)
					vtype, ok := gd.VariantTypeOf(arg)
					if ok {
						name := fmt.Sprintf("arg%d", i)
						if i < len(argNames) {
							name = argNames[i]
						}
						args.Push(gdunsafe.Property{
							Type:       variant.Type(vtype),
							Name:       gdcast.StringName(pointers.Get(gd.NewStringName(name))),
							ClassName:  gdcast.StringName(pointers.Get(gd.NewStringName(nameOf(arg)))),
							Hint:       0,
							HintString: gdcast.String(pointers.Get(gd.NewString(""))),
							Usage:      0,
							Meta:       0,
						})
					}
				}
				gdcast.Class(pointers.Get(class)).RegisterSignal(gdcast.StringName(pointers.Get(signalName)), args)
				args.Free()
			} else if !(etype.Kind() == reflect.Struct && etype.NumField() == 0) {
				var args = gdunsafe.NewPropertyList(1)
				vtype, ok := gd.VariantTypeOf(etype)
				if ok {
					name := "event"
					if len(argNames) > 0 {
						name = argNames[0]
					}
					args.Push(gdunsafe.Property{
						Type:       variant.Type(vtype),
						Name:       gdcast.StringName(pointers.Get(gd.NewStringName(name))),
						ClassName:  gdcast.StringName(pointers.Get(gd.NewStringName(nameOf(etype)))),
						Hint:       0,
						HintString: gdcast.String(pointers.Get(gd.NewString(""))),
						Usage:      0,
						Meta:       0,
					})
				}
				gdcast.Class(pointers.Get(class)).RegisterSignal(gdcast.StringName(pointers.Get(signalName)), args)
				args.Free()
			} else {
				var args = gdunsafe.NewPropertyList(0)
				gdcast.Class(pointers.Get(class)).RegisterSignal(gdcast.StringName(pointers.Get(signalName)), args)
				args.Free()
			}
		}
	}
}

type signalChan struct {
	signal gd.Signal
	rvalue reflect.Value
}

func manageSignals(instance Object.ID, signals []signalChan) {
	var cases = make([]reflect.SelectCase, len(signals))
	for i, signal := range signals {
		cases[i] = reflect.SelectCase{
			Dir:  reflect.SelectRecv,
			Chan: signal.rvalue,
		}
	}
	for {
		chosen, value, ok := reflect.Select(cases)
		if !ok {
			cases[chosen] = cases[len(cases)-1]
			cases = cases[:len(cases)-1]
			if len(cases) == 0 {
				break
			}
		}
		signal := signals[chosen]
		gd.NewCallable(func() {
			lookup := Object.ID(instance).Instance()
			if lookup == Object.Nil {
				panic("manageSignals: object freed")
			}
			gdreference.EndObject(lookup[0])
			rtype := value.Type()
			if rtype.Kind() == reflect.Struct && rtype.NumField() == 0 {
				signal.signal.Emit()
			} else if rtype.Kind() == reflect.Func {
				var args []gd.Variant
				results := value.Call(nil)
				for _, result := range results {
					args = append(args, gd.NewVariant(result.Interface()))
				}
				signal.signal.Emit(args...)
			} else {
				signal.signal.Emit(gd.NewVariant(value.Interface()))
			}
		}).CallDeferred()
	}
}
