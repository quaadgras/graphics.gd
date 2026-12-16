//go:build !cpp

package pointers

import "testing"

// An index past the end of an atomicSlice is the element at that index, not
// the next one to be appended.
func TestAtomicSliceIndexPastEnd(t *testing.T) {
	var s atomicSlice[[4]int]
	far := s.Index(5)
	if got := s.len.Load(); got != 6 {
		t.Fatalf("len after Index(5) = %d, want 6", got)
	}
	if s.Peek(5) != far {
		t.Fatalf("Peek(5) is not the page Index(5) returned")
	}
	for i := uint64(0); i < 6; i++ {
		if s.Peek(i) == nil {
			t.Fatalf("page %d missing", i)
		}
	}
}

type nurseryTriple Type[nurseryTriple, [3]uint64]

func (p nurseryTriple) Free() { End(p) }

// An off-main value born in a page that [born] has not reached yet is kept
// in the nursery: born grows only when an off-main allocation reaches a
// page, so main-thread allocations can take the table pages past it, and the
// stamp of the first off-main value there went to the wrong page, leaving it
// to be freed by the main thread's second Cycle (macOS CI, "use of an invalid
// reference" in TestBasisVariantAxes).
func TestNurseryPageAheadOfBorn(t *testing.T) {
	const s = 3
	defer func(f func() bool) { OffMain = f }(OffMain)
	offMain := false
	OffMain = func() bool { return offMain }

	var main []nurseryTriple
	for tables[s].len.Load() < born[s].len.Load()+3 {
		main = append(main, New[nurseryTriple]([3]uint64{1, 2, 3}))
	}
	offMain = true
	x := New[nurseryTriple]([3]uint64{4, 5, 6})
	offMain = false
	Cycle()
	Cycle()
	Cycle()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("off-main value freed by the main thread's cycles: %v", r)
		}
	}()
	if Get(x) != [3]uint64{4, 5, 6} {
		t.Fatal("wrong value")
	}
	for _, p := range main {
		p.Free()
	}
	x.Free()
}
