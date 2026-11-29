//go:build !generate

package gd

import (
	"hash/maphash"
	"reflect"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"

	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/pointers"
	VariantPkg "graphics.gd/variant"
	ArrayType "graphics.gd/variant/Array"
	CallableType "graphics.gd/variant/Callable"
)

var callables_hash = maphash.MakeSeed()

// comparableCallable wraps a Go function together with a stable identity,
// so that two Godot callables created from the same [CallableType.Function]
// can be recognized as equal even though the engine holds them separately.
// It is what the engine calls: a [gdunsafe.CallableImplementation].
type comparableCallable struct {
	fn any
	id any // comparable
}

// recoverCall reports a panic in a callable to the engine's log, and lets
// the call return nothing.
func recoverCall() {
	if !traceCrash {
		if err := recover(); err != nil {
			recovery(err)
		}
	}
}

func (callable *comparableCallable) Call(args gdunsafe.Variants) (result gdunsafe.Variant, failure gdunsafe.Error) {
	defer recoverCall()
	switch cb := callable.fn.(type) {
	case func():
		cb()
		return result, failure
	}
	arg_count := args.Len()
	vargs := make([]reflect.Value, min(arg_count, 16))
	rtype := reflect.TypeOf(callable.fn)
	for i := range arg_count {
		var to_type reflect.Type
		if rtype.IsVariadic() && i >= rtype.NumIn()-1 {
			to_type = rtype.In(rtype.NumIn() - 1).Elem()
		} else {
			if i >= rtype.NumIn() {
				return result, gdcast.Error(gdextension.CallError{
					Type:     gdextension.CallTooManyArguments,
					Expected: int32(rtype.NumIn()),
				})
			}
			to_type = rtype.In(i)
		}
		var err error
		vargs[i], err = ConvertToDesiredGoType(pointers.Let[Variant]([3]uint64(args.Index(i))), to_type)
		if err != nil {
			vtype, _ := VariantTypeOf(rtype.In(i))
			return result, gdcast.Error(gdextension.CallError{
				Type:     gdextension.CallInvalidArguments,
				Argument: int32(i),
				Expected: int32(vtype),
			})
		}
	}
	if len(vargs) < rtype.NumIn() && (!rtype.IsVariadic() && len(vargs) == rtype.NumIn()-1) {
		return result, gdcast.Error(gdextension.CallError{
			Type:     gdextension.CallTooFewArguments,
			Expected: int32(rtype.NumIn()),
		})
	}
	results := reflect.ValueOf(callable.fn).Call(vargs)
	if len(results) > 0 {
		// the engine takes the result over.
		raw, _ := pointers.End(CutVariant(results[0].Interface(), true))
		result = gdunsafe.Variant(raw)
	}
	return result, failure
}

func (callable *comparableCallable) IsValid() bool { return callable.fn != nil }

func (callable *comparableCallable) Hash() uint32 {
	return uint32(maphash.Comparable(callables_hash, callable.id))
}

func (callable *comparableCallable) Compare(other gdunsafe.CallableImplementation) int {
	if b, ok := other.(*comparableCallable); ok {
		if callable == b || (callable.id != nil && b.id != nil && callable.id == b.id) {
			return 0
		}
	}
	if other == nil || callable.Hash() < other.Hash() {
		return -1
	}
	return 1
}

func (callable *comparableCallable) UnsafeString() gdunsafe.String {
	// the engine takes the string over.
	raw, _ := pointers.End(NewString(reflect.ValueOf(callable.fn).String()))
	return gdcast.String(raw)
}

func (callable *comparableCallable) ArgumentCount() int {
	if rtype := reflect.TypeOf(callable.fn); rtype != nil && rtype.Kind() == reflect.Func {
		return rtype.NumIn()
	}
	return -1
}

// NewCallable creates a new callable out of the given function which must only accept
// godot-compatible types and return up to one godot-compatible type.
func NewCallable(fn any) Callable {
	return pointers.New[Callable](gdcast.CallableWord(gdunsafe.NewCallable(&comparableCallable{fn: fn}, 0)))
}

// NewComparableCallable creates a new comparable callable from the given function which must only accept
// godot-compatible types and return up to one godot-compatible type.
func NewComparableCallable[T comparable](fn any, id T) Callable {
	return pointers.New[Callable](gdcast.CallableWord(gdunsafe.NewCallable(&comparableCallable{fn: fn, id: id}, 0)))
}

func InternalCallable(fn CallableType.Function) Callable {
	if fn == (CallableType.Function{}) {
		return Callable{}
	}
	// A plain Go function goes to the engine as itself, so that the engine's
	// arguments convert to the parameter types the function declares (a
	// Dictionary to a struct, an Object to an extension class). Through
	// fn.Call they would only reach it in their convenience form, which
	// reflect cannot pass to such a parameter (#337).
	if value := CallableType.Receiver(fn); value != nil && reflect.TypeOf(value).Kind() == reflect.Func && CallableType.BoundArgumentsCount(fn) == 0 {
		return NewComparableCallable(value, fn)
	}
	return NewComparableCallable(fn.Call, fn)
}

// CallableProxy is engine-backed proxy state for a callable, the anchor
// carries the GC lifetime of goroutine-created callables — see anchors.go.
type CallableProxy struct {
	anchor *Callable
}

func (CallableProxy) Name(state complex128) string {
	return pointers.Load[Callable](state).GetMethod().String()
}
func (CallableProxy) Args(state complex128) (args int, bind ArrayType.Any) {
	c := pointers.Load[Callable](state)
	b := c.GetBoundArguments()
	return int(c.GetArgumentCount()), ArrayType.Through(WrapArray[VariantPkg.Any](b))
}
func (CallableProxy) Call(state complex128, args ...VariantPkg.Any) VariantPkg.Any {
	c := pointers.Load[Callable](state)
	vargs := make([]Variant, len(args))
	for i, arg := range args {
		// Rebuild engine variants from the Go representation. InternalVariant on a
		// proxy-backed Any reuses the shared handle; packing Call's return the same
		// way leaked/double-freed under the web GC cycle.
		vargs[i] = NewVariant(arg.Interface())
	}
	return VariantPkg.New(c.Call(vargs...).ConvenientInterface())
}
func (CallableProxy) Bind(state complex128, args ...VariantPkg.Any) (CallableType.Proxy, complex128) {
	c := pointers.Load[Callable](state)
	vargs := make([]Variant, len(args))
	for i, arg := range args {
		vargs[i] = NewVariant(arg.Interface())
	}
	return WrapCallable(c.Bind(vargs...))
}

func CallableAs[T any](callable Callable) T {
	fn, _ := reflect.TypeAssert[T](reflect.MakeFunc(reflect.TypeFor[T](), func(args []reflect.Value) (results []reflect.Value) {
		vargs := make([]Variant, len(args))
		for i, arg := range args {
			vargs[i] = NewVariant(arg.Interface())
		}
		result := callable.Call(vargs...)
		if reflect.TypeFor[T]().NumOut() == 0 {
			return nil
		}
		converted, err := ConvertToDesiredGoType(result, reflect.TypeFor[T]().Out(0))
		if err != nil {
			panic(err)
		}
		return []reflect.Value{converted}
	}))
	return fn
}
