//go:build !generate

package gd

import (
	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/pointers"
)

// FIXME/TODO move this into gdextension package?
//

// Copy returns a copy of the variant that will belong to the provided context.
func (variant Variant) Copy() Variant {
	return pointers.New[Variant]([3]uint64(gdunsafe.Variant(pointers.Get(variant)).Copy(false)))
}

// Type returns the variant's type, similar to [reflect.Kind] but for a variant
// value.
func (variant Variant) Type() gdextension.VariantType {
	return gdextension.VariantType(gdunsafe.Variant(pointers.Get(variant)).Type())
}

// Get returns the value specified by the given key variant and a boolean
// indiciating whether the get operation was valid.
func (variant Variant) Get(key Variant) (val Variant, ok bool) {
	raw, ok := gdunsafe.Variant(pointers.Get(variant)).Lookup(gdunsafe.Variant(pointers.Get(key)))
	return pointers.New[Variant]([3]uint64(raw)), ok
}

// Set sets the value specified by the given key variant to the given value
// variant. Returns true if the set operation was valid.
func (variant Variant) Set(key, val Variant) bool {
	self := gdunsafe.Variant(pointers.Get(variant))
	return self.Insert(gdunsafe.Variant(pointers.Get(key)), gdunsafe.Variant(pointers.Get(val)))
}

// Call calls a method on the variant dynamically.
func (variant Variant) Call(method StringName, args ...Variant) (Variant, error) {
	var converted []gdunsafe.Variant
	for i := range args {
		converted = append(converted, gdunsafe.Variant(pointers.Get(args[i])))
	}
	raw, err := gdunsafe.Variant(pointers.Get(variant)).Call(gdcast.StringName(pointers.Get(method)), converted...)
	return pointers.New[Variant]([3]uint64(raw)), gdcast.ErrorWord(err).Err()
}

// Iterator returns an iterator for the variant.
func (variant Variant) Iterator() Iterator {
	raw, ok := gdunsafe.Variant(pointers.Get(variant)).Iterator()
	if !ok {
		panic("failed to initialize iterator")
	}
	halves := gdcast.To[[2][3]uint64](raw)
	return Iterator{
		over: pointers.New[Variant](halves[0]),
		iter: pointers.New[iterator](gdextension.Iterator(halves[1])),
	}
}

// Hash returns the hash value of the variant.
func (variant Variant) Hash() Int {
	return gdunsafe.Variant(pointers.Get(variant)).Hash(0)
}

// RecursiveHash returns the hash value of the variant recursively.
func (variant Variant) RecursiveHash(count Int) Int {
	return gdunsafe.Variant(pointers.Get(variant)).Hash(int(count))
}
