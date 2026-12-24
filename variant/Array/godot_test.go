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

// Ported from Godot 4.8's tests: test_array.cpp

package Array_test

import (
	"reflect"
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Array"
)

func eq(t *testing.T, got, want []int) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGodotSizeClearIsEmpty(t *testing.T) {
	a := Array.New[int]()
	gdtests.That(t, a.Len(), 0)
	gdtests.That(t, Array.IsEmpty(a), true)
	a.PushBack(1)
	gdtests.That(t, a.Len(), 1)
	Array.Clear(a)
	gdtests.That(t, Array.IsEmpty(a), true)
	gdtests.That(t, a.Len(), 0)
}

func TestGodotFill(t *testing.T) {
	a := Array.New[int]()
	a.Resize(5)
	Array.Fill(a, 7)
	eq(t, a.Slice(), []int{7, 7, 7, 7, 7})
	empty := Array.New[int]()
	Array.Fill(empty, 7)
	gdtests.That(t, empty.Len(), 0)
}

func TestGodotReverse(t *testing.T) {
	odd := Array.New(1, 2, 3)
	Array.Reverse(odd)
	eq(t, odd.Slice(), []int{3, 2, 1})
	even := Array.New("a", "b", "c", "d")
	Array.Reverse(even)
	gdtests.That(t, even.Slice(), []string{"d", "c", "b", "a"})
	empty := Array.New[int]()
	Array.Reverse(empty)
	gdtests.That(t, empty.Len(), 0)
}

func TestGodotAppendAndAppendArray(t *testing.T) {
	a := Array.New[int]()
	a.Append(1)
	a.Append(2)
	a.Append(3)
	eq(t, a.Slice(), []int{1, 2, 3})
	b := Array.New[int]()
	a.AppendArray(b)
	gdtests.That(t, a.Len(), 3)
	b.PushBack(2)
	a.AppendArray(b)
	eq(t, a.Slice(), []int{1, 2, 3, 2})
}

func TestGodotResizeInsertErase(t *testing.T) {
	a := Array.New[int]()
	a.Resize(2)
	gdtests.That(t, a.Len(), 2)
	a.Insert(0, 1)
	gdtests.That(t, a.Index(0), 1)
	a.Insert(0, 2)
	gdtests.That(t, a.Index(0), 2)
	Array.Erase(a, 2)
	gdtests.That(t, a.Index(0), 1)
	a.Resize(0)
	gdtests.That(t, a.Len(), 0)
	a.Insert(0, 8)
	gdtests.That(t, a.Len(), 1)
	a.Insert(1, 16)
	gdtests.That(t, a.Index(1), 16)
	a.Insert(-1, 3)
	gdtests.That(t, a.Index(1), 3)
}

func TestGodotFrontBack(t *testing.T) {
	a := Array.New[int]()
	a.PushBack(1)
	gdtests.That(t, Array.First(a), 1)
	gdtests.That(t, Array.Last(a), 1)
	a.PushBack(3)
	gdtests.That(t, Array.First(a), 1)
	gdtests.That(t, Array.Last(a), 3)
	gdtests.That(t, a.Index(-1), 3)
}

func TestGodotHasAndCount(t *testing.T) {
	a := Array.New(1, 1)
	gdtests.That(t, Array.Has(1, a), true)
	gdtests.That(t, Array.Has(2, a), false)
	gdtests.That(t, Array.Count(a, 1), 2)
	gdtests.That(t, Array.Count(a, 2), 0)
}

func TestGodotRemoveAt(t *testing.T) {
	a := Array.New(1, 2)
	Array.Remove(a, 0)
	eq(t, a.Slice(), []int{2})
	Array.Remove(a, 0)
	gdtests.That(t, a.Len(), 0)
	a.PushBack(3)
	a.PushBack(4)
	Array.Remove(a, -1)
	eq(t, a.Slice(), []int{3})
	Array.Remove(a, -1)
	gdtests.That(t, a.Len(), 0)
	// Removing from an empty array is a no-op.
	Array.Remove(a, 0)
	gdtests.That(t, a.Len(), 0)
}

func TestGodotGetAndSet(t *testing.T) {
	a := Array.New(1, 2, 3)
	gdtests.That(t, a.Index(0), 1)
	gdtests.That(t, a.Index(1), 2)
	gdtests.That(t, a.Index(2), 3)
	a.SetIndex(1, 5)
	gdtests.That(t, a.Index(1), 5)
}

func TestGodotSortAndBinarySearch(t *testing.T) {
	a := Array.New(3, 4, 2, 1)
	Array.Sort(a)
	eq(t, a.Slice(), []int{1, 2, 3, 4})
	gdtests.That(t, Array.BinarySearch(a, 1, true), 0)
	gdtests.That(t, Array.BinarySearch(a, 3, true), 2)
	gdtests.That(t, Array.BinarySearch(a, -100, true), 0)
	gdtests.That(t, Array.BinarySearch(a, 100, true), 4)
	desc := Array.New(3, 4, 2, 1)
	Array.SortFunc(func(a, b int) bool { return b < a }, desc)
	eq(t, desc.Slice(), []int{4, 3, 2, 1})
	gdtests.That(t, desc.BinarySearchFunc(func(a, b int) bool { return b < a }, 1, true), 3)
	gdtests.That(t, desc.BinarySearchFunc(func(a, b int) bool { return b < a }, 4, true), 0)
	gdtests.That(t, desc.BinarySearchFunc(func(a, b int) bool { return b < a }, 100, true), 0)
	gdtests.That(t, desc.BinarySearchFunc(func(a, b int) bool { return b < a }, -100, true), 4)
}

func TestGodotFilterAnyAll(t *testing.T) {
	nums := Array.New(1, 2, 3, 4, 5, 6, 7)
	odd := func(v int) bool { return v%2 == 1 }
	even := func(v int) bool { return v%2 == 0 }
	gdtests.That(t, Array.IfAny(odd, nums), true)
	gdtests.That(t, Array.IfAny(even, nums), true)
	gdtests.That(t, Array.All(odd, nums), false)
	gdtests.That(t, Array.All(even, nums), false)
	eq(t, Array.Filter(odd, nums).Slice(), []int{1, 3, 5, 7})
	eq(t, Array.Filter(even, nums).Slice(), []int{2, 4, 6})
	od := Array.Filter(odd, nums)
	gdtests.That(t, Array.All(odd, od), true)
	gdtests.That(t, Array.IfAny(odd, od), true)
	gdtests.That(t, Array.All(even, od), false)
	gdtests.That(t, Array.IfAny(even, od), false)
}

func TestGodotMapAndReduce(t *testing.T) {
	a := Array.New(1, 2, 3, 4, 5)
	eq(t, Array.Map(func(v int) int { return v + 5 }, a).Slice(), []int{6, 7, 8, 9, 10})
	gdtests.That(t, Array.Reduce(a, func(acc, v int) int { return acc + v }, 0), 15)
}

func TestGodotPushFrontPopFrontPopBack(t *testing.T) {
	a := Array.New[int]()
	a.PushFront(1)
	a.PushFront(2)
	gdtests.That(t, a.Index(0), 2)
	Array.PopFront(a)
	gdtests.That(t, a.Index(0), 1)
	gdtests.That(t, a.Len(), 1)
	a.PushFront(2)
	a.PushFront(3)
	Array.PopBack(a)
	gdtests.That(t, a.Index(1), 2)
	gdtests.That(t, a.Len(), 2)
}

func TestGodotPopAt(t *testing.T) {
	a := Array.New(2, 4, 6, 8, 10)
	gdtests.That(t, Array.PopAt(a, 2), 6)
	eq(t, a.Slice(), []int{2, 4, 8, 10})
	gdtests.That(t, Array.PopAt(a, 2), 8)
	eq(t, a.Slice(), []int{2, 4, 10})
	gdtests.That(t, Array.PopAt(a, -1), 10)
	eq(t, a.Slice(), []int{2, 4})
	gdtests.That(t, Array.PopAt(a, 0), 2)
	gdtests.That(t, Array.PopAt(a, 0), 4)
	gdtests.That(t, Array.IsEmpty(a), true)
	gdtests.That(t, Array.PopAt(a, 24), 0)
}

func TestGodotMaxAndMin(t *testing.T) {
	a := Array.New[int]()
	a.PushBack(3)
	a.PushFront(4)
	a.PushBack(5)
	a.PushBack(2)
	gdtests.That(t, Array.Max(a), 5)
	gdtests.That(t, Array.Min(a), 2)
}

func TestGodotSlice(t *testing.T) {
	a := Array.New(0, 1, 2, 3, 4, 5)
	eq(t, Array.Slice(a, 1, 3).Slice(), []int{1, 2})
	eq(t, Array.Slice(a, 1, -1).Slice(), []int{1, 2, 3, 4})
	eq(t, Array.Slice(a, 2, -2).Slice(), []int{2, 3})
	eq(t, Array.Slice(a, -2, 6).Slice(), []int{4, 5})
	eq(t, Array.Slice(a, 2, 42).Slice(), []int{2, 3, 4, 5})
	gdtests.That(t, Array.Slice(a, 0, 0).Len(), 0)
	gdtests.That(t, Array.Slice(a, 6, 6).Len(), 0)
	// from past upto: empty, not swapped.
	gdtests.That(t, Array.Slice(a, 4, 1).Len(), 0)
	gdtests.That(t, Array.Slice(a, 3, -4).Len(), 0)
	gdtests.That(t, Array.Slice(Array.New[int](), 1, 1).Len(), 0)
	gdtests.That(t, Array.Slice(a, 6, 6).Len(), 0)
}

func TestGodotDuplicate(t *testing.T) {
	a := Array.New(1, 2, 3)
	cp := Array.Duplicate(a)
	eq(t, cp.Slice(), []int{1, 2, 3})
	cp.SetIndex(0, 99)
	gdtests.That(t, a.Index(0), 1)
	gdtests.That(t, cp.Index(0), 99)
}

func TestGodotHash(t *testing.T) {
	a := Array.New(1, 2, 3)
	h := Array.Hash(a)
	a.PushBack(0)
	if Array.Hash(a) == h {
		t.Errorf("Hash unchanged after push_back: %d", h)
	}
	Array.PopBack(a)
	gdtests.That(t, Array.Hash(a), h)
	b := Array.Duplicate(a)
	gdtests.That(t, Array.Hash(b), h)
}

func TestGodotFindAndFindLast(t *testing.T) {
	a := Array.New("a", "b", "c", "a", "b")
	gdtests.That(t, Array.Find(a, "a"), 0)
	gdtests.That(t, Array.Find(a, "c"), 2)
	gdtests.That(t, Array.FindLast(a, "b"), 4)
	gdtests.That(t, Array.FindLast(a, "c"), 2)
	gdtests.That(t, Array.Find(a, "z"), -1)
}

func TestGodotOmitted(t *testing.T) {
	t.Run("omitted: slice with step", func(t *testing.T) {
		t.Skip(`no Array.Slice step parameter: Array slice7 = array.slice(4, 0, -2);`)
	})
	t.Run("omitted: single-arg slice", func(t *testing.T) {
		t.Skip(`Array.Slice requires upto: Array slice3 = array.slice(3);`)
	})
	t.Run("omitted: deep duplicate", func(t *testing.T) {
		t.Skip(`Duplicate is shallow only: Array deep_a = a.duplicate(true);`)
	})
	t.Run("omitted: recursive duplicate/hash/comparison", func(t *testing.T) {
		t.Skip(`recursive Array: TEST_CASE("[Array] Duplicate recursive array")`)
	})
	t.Run("omitted: find/rfind with from", func(t *testing.T) {
		t.Skip(`Find/FindLast have no from parameter: CHECK_EQ(array.find("a", 1), 3);`)
	})
	t.Run("omitted: typed copying / object values", func(t *testing.T) {
		t.Skip(`needs the engine running / typed-array copying: TEST_CASE("[Array] Typed copying")`)
	})
}
