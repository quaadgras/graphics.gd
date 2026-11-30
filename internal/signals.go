//go:build !generate

package gd

import (
	"iter"
	"unsafe"

	gdunsafe "graphics.gd"

	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/threadcheck"
	VariantPkg "graphics.gd/variant"
	CallableType "graphics.gd/variant/Callable"
	DictionaryType "graphics.gd/variant/Dictionary"
	ErrorType "graphics.gd/variant/Error"
	SignalType "graphics.gd/variant/Signal"
	StringType "graphics.gd/variant/String"
)

func (s Signal) Free() {
	if ptr, ok := pointers.End(s); ok {
		free(ptr)
	}
}

func NewSignalOf(object [1]gdreference.Object, signal StringName) Signal {
	return pointers.New[Signal](makeValue[gdunsafe.Signal](builtin.creation.Signal[2], gdunsafe.ShapeSignal|gdunsafe.ShapeObject<<4|gdunsafe.ShapeStringName<<8, unsafe.Pointer(&struct {
		object gdunsafe.Object
		signal gdunsafe.StringName
	}{
		object: gdreference.GetObject(gdreference.Object(object[0])),
		signal: pointers.Get(signal),
	})))
}

func InternalSignal(signal SignalType.Any) Signal {
	proxy, state := SignalType.Proxy(signal, NewSignalCheck, NewSignalProxy)
	return proxy.load(state)
}

func NewSignalProxy() (SignalProxy, complex128) {
	panic("NewSignalProxy: not implemented")
}

func NewSignalCheck(SignalProxy, complex128) bool {
	return true
}

func (proxy SignalProxy) Attach(raw complex128, fn CallableType.Function, flags SignalType.Flags) error {
	sig := proxy.load(raw)
	return ToError(ErrorType.Code(sig.Connect(InternalCallable(fn), Int(flags))))
}
func (proxy SignalProxy) Remove(raw complex128, fn CallableType.Function) {
	sig := proxy.load(raw)
	sig.Disconnect(InternalCallable(fn))
}
func (proxy SignalProxy) Name(raw complex128) StringType.Unicode {
	sig := proxy.load(raw)
	return StringType.New(sig.GetName().String())
}
func (proxy SignalProxy) Consumers(raw complex128) iter.Seq[SignalType.Consumer] {
	sig := proxy.load(raw)
	return func(fn func(SignalType.Consumer) bool) {
		for _, conn := range sig.GetConnections().Iter() {
			if !fn(DictionaryAs[SignalType.Consumer](conn.Interface().(DictionaryType.Any))) {
				break
			}
		}
	}
}
func (proxy SignalProxy) Emit(raw complex128, values ...VariantPkg.Any) {
	if threadcheck.Main() {
		sig := proxy.load(raw)
		vargs := make([]Variant, len(values))
		for i, v := range values {
			vargs[i] = NewVariant(v)
		}
		sig.Emit(vargs...)
		return
	}
	CallableType.Defer(CallableType.New(func() {
		sig := proxy.load(raw)
		vargs := make([]Variant, len(values))
		for i, v := range values {
			vargs[i] = NewVariant(v)
		}
		sig.Emit(vargs...)
	}))
}
func (proxy SignalProxy) Emitter(raw complex128) VariantPkg.Any {
	return VariantPkg.New(gdreference.GetObject(gdreference.Object(proxy.load(raw).GetObject())))
}
