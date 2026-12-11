package gd

import (
	"fmt"
	"iter"
	"reflect"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/pointers"
	VariantPkg "graphics.gd/variant"
	DictionaryType "graphics.gd/variant/Dictionary"
)

func (d Dictionary) Index(key Variant) Variant {
	// the value comes back as a copy, which the result owns (Nil if the key
	// is missing).
	value, _ := pointers.Get(d).Lookup(pointers.Get(key))
	return pointers.New[Variant](value)
}

func (d Dictionary) SetIndex(key Variant, value Variant) {
	// the dictionary takes a copy of the value.
	pointers.Get(d).Insert(pointers.Get(key), pointers.Get(value))
}

func (d Dictionary) Free() {
	if ptr, ok := pointers.End(d); ok {
		free(ptr)
	}
}

func NewDictionary() Dictionary {
	return pointers.New[Dictionary](makeValue[gdunsafe.Dictionary](builtin.creation.Dictionary[0], gdunsafe.ShapeDictionary, nil))
}

func InternalDictionary[K comparable, V any](dict DictionaryType.Map[K, V]) Dictionary {
	proxy, state := DictionaryType.As(dict, NewDictionaryProxy[K, V])
	return proxy.load(state)
}

func DictionaryFromMap[V any](val V) DictionaryType.Any {
	var converted any
	if slice := reflect.ValueOf(val); slice.IsValid() && slice.Kind() == reflect.Slice {
		// a list that the engine takes as a dictionary has each element by
		// its index (ScriptLanguageExtension._get_public_constants).
		indexed := reflect.MakeMapWithSize(reflect.MapOf(reflect.TypeFor[int](), slice.Type().Elem()), slice.Len())
		for i := range slice.Len() {
			indexed.SetMapIndex(reflect.ValueOf(i), slice.Index(i))
		}
		converted = NewVariant(indexed.Interface()).Interface()
	} else {
		converted = NewVariant(val).Interface()
	}
	if converted == nil {
		return DictionaryType.New[VariantPkg.Any, VariantPkg.Any]()
	}
	return converted.(DictionaryType.Any)
}

// DictionaryMapFromMap returns the Go map (or struct) as a dictionary of the
// engine's with the given key and value types.
func DictionaryMapFromMap[T DictionaryType.Map[K, V], K comparable, V any](val any) T {
	var typed = DictionaryType.Through(NewDictionaryProxy[K, V]())
	untyped := DictionaryFromMap(val)
	for key, value := range untyped.Iter() {
		typed.SetIndex(VariantAs[K](NewVariant(key)), VariantAs[V](NewVariant(value)))
	}
	return T(typed)
}

func NewDictionaryProxy[K comparable, V any]() (DictionaryProxy[K, V], complex128) {
	return WrapDictionary[K, V](NewDictionary())
}

func DictionaryAs[T any](dictionary DictionaryType.Any) T {
	proxy, state := DictionaryType.As(dictionary, NewDictionaryProxy[VariantPkg.Any, VariantPkg.Any])
	dict := proxy.load(state)
	if pointers.Get(dict) == (gdunsafe.Dictionary{}) {
		return [1]T{}[0]
	}
	if dict.Size() == 0 {
		return [1]T{}[0]
	}
	result, err := ConvertToDesiredGoType(dict, reflect.TypeFor[T]())
	if err != nil {
		panic(fmt.Sprintf("could not convert dictionary to desired go type: %v", err))
	}
	return result.Interface().(T)
}

func (proxy DictionaryProxy[K, V]) Index(state complex128, key K) V {
	dict := proxy.load(state)
	val := dict.Index(NewVariant(key))
	value, err := convertVariantToDesiredGoType(val, reflect.TypeFor[V]())
	if err != nil {
		panic(fmt.Sprintf("could not convert variant to desired go type: %v", err))
	}
	return value.Interface().(V)
}
func (proxy DictionaryProxy[K, V]) Has(state complex128, key K) bool {
	return bool(proxy.load(state).Has(NewVariant(key)))
}
func (proxy DictionaryProxy[K, V]) Lookup(state complex128, key K) (V, bool) {
	k := NewVariant(key)
	ok := proxy.load(state).Has(k)
	if !ok {
		return [1]V{}[0], false
	}
	value := proxy.load(state).Index(k)
	result, err := convertVariantToDesiredGoType(value, reflect.TypeFor[V]())
	if err != nil {
		panic(fmt.Sprintf("could not convert variant to desired go type: %v", err))
	}
	return result.Interface().(V), true
}
func (proxy DictionaryProxy[K, V]) SetIndex(state complex128, key K, val V) {
	proxy.load(state).SetIndex(NewVariant(key), NewVariant(val))
}
func (proxy DictionaryProxy[K, V]) Clear(state complex128) {
	proxy.load(state).Clear()
}
func (proxy DictionaryProxy[K, V]) Sort(state complex128, less func(K, K) bool) {
	proxy.load(state).Sort()
}
func (proxy DictionaryProxy[K, V]) Iter(state complex128) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		dict := proxy.load(state)
		keys := dict.Keys()
		for _, key := range keys.Iter() {
			value := dict.Index(key)
			k, err := convertVariantToDesiredGoType(key, reflect.TypeFor[K]())
			if err != nil {
				panic(fmt.Sprintf("could not convert variant to desired go type: %v", err))
			}
			v, err := convertVariantToDesiredGoType(value, reflect.TypeFor[V]())
			if err != nil {
				panic(fmt.Sprintf("could not convert variant to desired go type: %v", err))
			}
			if !yield(k.Interface().(K), v.Interface().(V)) {
				break
			}
		}
	}
}
func (proxy DictionaryProxy[K, V]) Erase(state complex128, key K) bool {
	return bool(proxy.load(state).Erase(NewVariant(key)))
}
func (proxy DictionaryProxy[K, V]) Hash(state complex128) uint32 {
	return uint32(proxy.load(state).Hash())
}
func (proxy DictionaryProxy[K, V]) Len(state complex128) int {
	return int(proxy.load(state).Size())
}
func (proxy DictionaryProxy[K, V]) IsReadOnly(state complex128) bool {
	return bool(proxy.load(state).IsReadOnly())
}
func (proxy DictionaryProxy[K, V]) MakeReadOnly(state complex128) {
	proxy.load(state).MakeReadOnly()
}
func (proxy DictionaryProxy[K, V]) Any(state complex128) DictionaryType.Any {
	return DictionaryType.Through(DictionaryProxy[VariantPkg.Any, VariantPkg.Any](proxy), state)
}
