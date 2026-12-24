/**************************************************************************/
/*  test_quaternion.cpp                                                   */
/**************************************************************************/
/*                         This file is part of:                          */
/*                             GODOT ENGINE                               */
/*                        https://godotengine.org                         */
/**************************************************************************/
/* Copyright (c) 2014-present Godot Engine contributors (see AUTHORS.md). */
/* Copyright (c) 2007-2014 Juan Linietsky, Ariel Manzur.                  */
/*                                                                        */
/* Permission is hereby granted, free of charge, to any person obtaining  */
/* a copy of this software and associated documentation files (the        */
/* "Software"), to deal in the Software without restriction, including    */
/* without limitation the rights to use, copy, modify, merge, publish,    */
/* distribute, sublicense, and/or sell copies of the Software, and to     */
/* permit persons to whom the Software is furnished to do so, subject to  */
/* the following conditions:                                              */
/*                                                                        */
/* The above copyright notice and this permission notice shall be         */
/* included in all copies or substantial portions of the Software.        */
/*                                                                        */
/* THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,        */
/* EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF     */
/* MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. */
/* IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY   */
/* CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,   */
/* TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE      */
/* SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.                 */
/**************************************************************************/

// Ported from Godot 4.8's tests: test_dictionary.cpp

package Dictionary_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Dictionary"
)

func TestGodotAssignment(t *testing.T) {
	m := Dictionary.New[string, int]()
	m.SetIndex("Hello", 0)
	gdtests.That(t, m.Index("Hello"), 0)
	m.SetIndex("Hello", 3)
	gdtests.That(t, m.Index("Hello"), 3)
	m.SetIndex("World!", 4)
	gdtests.That(t, m.Index("World!"), 4)
	if k, ok := Dictionary.FindKey(m, 3); !ok || k != "Hello" {
		t.Errorf("FindKey(3) = %q, %v; want Hello, true", k, ok)
	}
	// Non-string keys.
	mi := Dictionary.New[int, int]()
	mi.SetIndex(12345, -5)
	gdtests.That(t, mi.Index(12345), -5)
	mi.SetIndex(0, 400)
	gdtests.That(t, mi.Index(0), 400)
}

func TestGodotSizeIsEmptyClear(t *testing.T) {
	m := Dictionary.New[int, int]()
	gdtests.That(t, m.Len(), 0)
	gdtests.That(t, m.IsEmpty(), true)
	m.SetIndex(1, 3)
	gdtests.That(t, m.Len(), 1)
	gdtests.That(t, m.IsEmpty(), false)
	Dictionary.Clear(m)
	gdtests.That(t, m.Len(), 0)
	gdtests.That(t, m.IsEmpty(), true)
}

func TestGodotHasAndHasAll(t *testing.T) {
	m := Dictionary.New[int, int]()
	gdtests.That(t, m.Has(1), false)
	m.SetIndex(1, 3)
	gdtests.That(t, m.Has(1), true)
	gdtests.That(t, m.HasAll(1), true)
	gdtests.That(t, m.HasAll(1, 2), false)
}

func TestGodotKeysAndValues(t *testing.T) {
	m := Dictionary.New[int, int]()
	gdtests.That(t, m.Keys(), []int(nil))
	gdtests.That(t, m.Values(), []int{})
	m.SetIndex(1, 3)
	gdtests.That(t, m.Keys(), []int{1})
	gdtests.That(t, m.Values(), []int{3})
}

func TestGodotSetGetGetOrAdd(t *testing.T) {
	m := Dictionary.New[int, int]()
	m.SetIndex(1, 3)
	gdtests.That(t, m.Index(1), 3)
	m.SetIndex(1, 5)
	gdtests.That(t, m.Index(1), 5)
	gdtests.That(t, m.GetOrAdd(1, 7), 5)
	gdtests.That(t, m.GetOrAdd(2, 7), 7)
	gdtests.That(t, m.Len(), 2)
}

func TestGodotMergeAndMerged(t *testing.T) {
	d1 := Dictionary.New[string, int]()
	d1.SetIndex("key1", 1)
	d1.SetIndex("key2", 2)
	d2 := Dictionary.New[string, int]()
	d2.SetIndex("key2", 200)
	d2.SetIndex("key3", 300)
	want := Dictionary.New[string, int]()
	want.SetIndex("key1", 1)
	want.SetIndex("key2", 2)
	want.SetIndex("key3", 300)
	d := Dictionary.Duplicate(d1)
	d.Merge(d2)
	gdtests.That(t, d.Len(), 3)
	gdtests.That(t, d.Index("key1"), 1)
	gdtests.That(t, d.Index("key2"), 2)
	gdtests.That(t, d.Index("key3"), 300)
	gdtests.That(t, Dictionary.Merged(d1, d2).Index("key2"), 2)
	// Merged must not modify its inputs.
	gdtests.That(t, d1.Len(), 2)
	_ = want
}

func TestGodotDuplicateShallow(t *testing.T) {
	d := Dictionary.New[int, int]()
	d.SetIndex(1, 10)
	d.SetIndex(2, 20)
	cp := Dictionary.Duplicate(d)
	gdtests.That(t, cp.Index(1), 10)
	cp.SetIndex(0, 0)
	gdtests.That(t, cp.Len(), 3)
	gdtests.That(t, d.Len(), 2)
	cp.Erase(0)
	gdtests.That(t, cp.RecursivelyEqualTo(d), true)
}

func TestGodotSort(t *testing.T) {
	d := Dictionary.New[int, int]()
	for _, k := range []int{3, 2, 4, 1} {
		d.SetIndex(k, k)
	}
	gdtests.That(t, d.Keys(), []int{3, 2, 4, 1})
	Dictionary.Sort(d)
	gdtests.That(t, d.Keys(), []int{1, 2, 3, 4})
	ds := Dictionary.New[string, int]()
	ds.SetIndex("b", 2)
	ds.SetIndex("c", 3)
	ds.SetIndex("a", 1)
	Dictionary.Sort(ds)
	gdtests.That(t, ds.Keys(), []string{"a", "b", "c"})
}

func TestGodotAssign(t *testing.T) {
	untyped := Dictionary.New[string, int]()
	untyped.SetIndex("key1", 1)
	untyped.SetIndex("key3", 5)
	typed := Dictionary.New[string, int]()
	typed.SetIndex("key2", 2)
	typed.Assign(untyped)
	// Godot: assign resizes the dictionary to match the source.
	gdtests.That(t, typed.Len(), 2)
	gdtests.That(t, typed.Has("key2"), false)
	gdtests.That(t, typed.Has("key1"), true)
	gdtests.That(t, typed.Has("key3"), true)
}

func TestGodotIterationAndOrder(t *testing.T) {
	d := Dictionary.New[int, int]()
	d.SetIndex(4, 40)
	d.SetIndex(8, 80)
	d.SetIndex(12, 120)
	gdtests.That(t, d.Keys(), []int{4, 8, 12})
	count := 0
	for k, v := range d.Iter() {
		if k != v/10 {
			t.Errorf("iter %d -> %d, inconsistent", k, v)
		}
		count++
	}
	gdtests.That(t, count, d.Len())
	if k, ok := Dictionary.FindKey(d, 40); !ok || k != 4 {
		t.Errorf("FindKey(40) = %d, %v; want 4, true", k, ok)
	}
	if _, ok := Dictionary.FindKey(d, 999); ok {
		t.Error("FindKey(999) found, want not found")
	}
}

func TestGodotRecursivelyEqualTo(t *testing.T) {
	d1 := Dictionary.New[int, int]()
	d1.SetIndex(1, 1)
	d2 := Dictionary.New[int, int]()
	d2.SetIndex(1, 1)
	gdtests.That(t, d1.RecursivelyEqualTo(d1), true)
	gdtests.That(t, d1.RecursivelyEqualTo(d2), true)
	d2.SetIndex(2, 2)
	gdtests.That(t, d1.RecursivelyEqualTo(d2), false)
	gdtests.That(t, d2.RecursivelyEqualTo(d1), false)
	other := Dictionary.New[int, int]()
	other.SetIndex(2, 1)
	gdtests.That(t, d1.RecursivelyEqualTo(other), false)
	// Nested.
	n1 := Dictionary.New[int, any]()
	inner1 := Dictionary.New[int, any]()
	inner1.SetIndex(3, 4)
	n1.SetIndex(1, inner1)
	n2 := Dictionary.New[int, any]()
	inner2 := Dictionary.New[int, any]()
	inner2.SetIndex(3, 4)
	n2.SetIndex(1, inner2)
	gdtests.That(t, n1.RecursivelyEqualTo(n2), true)
	inner2.SetIndex(3, 0)
	gdtests.That(t, n1.RecursivelyEqualTo(n2), false)
}

func TestGodotHashChangesWithContents(t *testing.T) {
	d := Dictionary.New[int, int]()
	d.SetIndex(1, 1)
	h := d.Hash()
	d.SetIndex(0, 0)
	if d.Hash() == h {
		t.Errorf("Hash unchanged after adding entry: %d", h)
	}
	d.Erase(0)
	gdtests.That(t, d.Hash(), h)
	cp := Dictionary.Duplicate(d)
	gdtests.That(t, cp.Hash(), h)
}

func TestGodotOmitted(t *testing.T) {
	t.Run("omitted: String/StringName key equivalence", func(t *testing.T) {
		t.Skip(`Go keys are statically typed; no String/StringName distinction: map[StringName("Hello")] = 8; CHECK(int(map["Hello"]) == 8);`)
	})
	t.Run("omitted: get_key_list/get_key_at_index/getptr/get_valid", func(t *testing.T) {
		t.Skip(`no equivalents; Keys()/Index() cover the same ground: Variant val = map.get_key_at_index(0);`)
	})
	t.Run("omitted: read-only set returns false", func(t *testing.T) {
		t.Skip(`Go localFirst.SetIndex panics on read-only maps instead of returning false: CHECK_FALSE(map.set(1, 2));`)
	})
	t.Run("omitted: merge with overwrite", func(t *testing.T) {
		t.Skip(`Merge/Merged have no overwrite parameter (no-overwrite only): d_test.merge(d2, true);`)
	})
	t.Run("omitted: deep duplicate", func(t *testing.T) {
		t.Skip(`Duplicate is shallow only; no deep-duplicate equivalent: Dictionary deep_d = d.duplicate(true);`)
	})
	t.Run("omitted: recursive duplicate/hash/comparison on keys", func(t *testing.T) {
		t.Skip(`disabled upstream (#if 0): TEST_CASE("[Dictionary] Duplicate recursive dictionary on keys")`)
	})
	t.Run("omitted: typed dictionaries", func(t *testing.T) {
		t.Skip(`typed dictionaries are static Go type parameters: TypedDictionary<int, int> d1;`)
	})
	t.Run("omitted: object values", func(t *testing.T) {
		t.Skip(`needs the engine running: TypedDictionary<double, Object *> tdict`)
	})
}
