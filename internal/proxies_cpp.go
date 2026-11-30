//go:build !generate && cpp

package gd

import gdunsafe "graphics.gd"

// In the cpp build the collector looks at the engine's values, so a proxy holds
// the value that it is for, in the interface that it is kept in, which has room
// for it (compiler.gd's do). The state that goes with it says nothing.

// StringProxy is engine-backed proxy state for a value of the engine.
type StringProxy struct {
	value String
}

func (proxy StringProxy) load(complex128) String { return proxy.value }

// StringNameProxy is engine-backed proxy state for a value of the engine.
type StringNameProxy struct {
	value StringName
}

func (proxy StringNameProxy) load(complex128) StringName { return proxy.value }

// NodePathProxy is engine-backed proxy state for a value of the engine.
type NodePathProxy struct {
	value NodePath
}

func (proxy NodePathProxy) load(complex128) NodePath { return proxy.value }

// ArrayProxy is engine-backed proxy state for a value of the engine.
type ArrayProxy[T any] struct {
	value Array
}

func (proxy ArrayProxy[T]) load(complex128) Array { return proxy.value }

// DictionaryProxy is engine-backed proxy state for a value of the engine.
type DictionaryProxy[K comparable, V any] struct {
	value Dictionary
}

func (proxy DictionaryProxy[K, V]) load(complex128) Dictionary { return proxy.value }

// PackedProxy is engine-backed proxy state for a value of the engine.
type PackedProxy[P Packed[P, V], V gdunsafe.Packable] struct {
	value P
}

func (proxy PackedProxy[P, V]) load(complex128) P { return proxy.value }

// PackedStringArrayProxy is engine-backed proxy state for a value of the engine.
type PackedStringArrayProxy struct {
	value PackedStringArray
}

func (proxy PackedStringArrayProxy) load(complex128) PackedStringArray { return proxy.value }

// VariantProxy is engine-backed proxy state for a variant. It holds a place for
// the variant, as what makes one of a value is a method of the proxy.
type VariantProxy struct {
	held *Variant
}

func (proxy VariantProxy) load(complex128) Variant {
	if proxy.held == nil {
		return Variant{}
	}
	return *proxy.held
}

func (proxy VariantProxy) store(v Variant) complex128 {
	*proxy.held = v
	return 0
}

func newVariantProxy() (VariantProxy, complex128) { return VariantProxy{new(Variant)}, 0 }

// CallableProxy is engine-backed proxy state for a value of the engine.
type CallableProxy struct {
	value Callable
}

func (proxy CallableProxy) load(complex128) Callable { return proxy.value }

// SignalProxy is engine-backed proxy state for a value of the engine.
type SignalProxy struct {
	value Signal
}

func (proxy SignalProxy) load(complex128) Signal { return proxy.value }

// WrapString returns the proxy for a value.
func WrapString(s String) (StringProxy, complex128) { return StringProxy{s}, 0 }

// WrapStringName returns the proxy for a value.
func WrapStringName(s StringName) (StringNameProxy, complex128) { return StringNameProxy{s}, 0 }

// WrapNodePath returns the proxy for a value.
func WrapNodePath(n NodePath) (NodePathProxy, complex128) { return NodePathProxy{n}, 0 }

// WrapArray returns the proxy for a value.
func WrapArray[T any](a Array) (ArrayProxy[T], complex128) { return ArrayProxy[T]{a}, 0 }

// WrapDictionary returns the proxy for a value.
func WrapDictionary[K comparable, V any](d Dictionary) (DictionaryProxy[K, V], complex128) {
	return DictionaryProxy[K, V]{d}, 0
}

// WrapPacked returns the proxy for a value.
func WrapPacked[P Packed[P, V], V gdunsafe.Packable](p P) (PackedProxy[P, V], complex128) {
	return PackedProxy[P, V]{p}, 0
}

// WrapPackedStrings returns the proxy for a value.
func WrapPackedStrings(p PackedStringArray) (PackedStringArrayProxy, complex128) {
	return PackedStringArrayProxy{p}, 0
}

// WrapVariant returns the proxy for a value.
func WrapVariant(v Variant) (VariantProxy, complex128) { return VariantProxy{&v}, 0 }

// WrapCallable returns the proxy for a value.
func WrapCallable(c Callable) (CallableProxy, complex128) { return CallableProxy{c}, 0 }

// WrapSignal returns the proxy for a value.
func WrapSignal(s Signal) (SignalProxy, complex128) { return SignalProxy{s}, 0 }

// CycleAnchors does nothing: nothing is anchored.
func CycleAnchors() {}

// anchorTracked returns the value, which nothing but its handle keeps.
func anchorTracked[T any](value T) (*T, T) { return nil, value }

// From returns the proxy for the dictionary that another proxy is for, which is
// a dictionary of any keys and values.
func (DictionaryProxy[K, V]) From(proxy any) any {
	if other, ok := proxy.(interface{ load(complex128) Dictionary }); ok {
		return DictionaryProxy[K, V]{other.load(0)}
	}
	return DictionaryProxy[K, V]{}
}
