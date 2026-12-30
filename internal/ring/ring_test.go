package ring

import (
	"testing"
	"unsafe"
)

// TestEmptyRingStartsOver checks that calls which are run as they come all go
// through the first entry, and that a flush inside a running one leaves the
// entries of the running one alone.
func TestEmptyRingStartsOver(t *testing.T) {
	var arg [16]byte
	r := new(Ring)
	for i := range 3 * Size {
		r.Buffer(uintptr(i), 42, shapeVector2, unsafe.Pointer(&arg), 7)
		if r.Entries[0].Object != uintptr(i) {
			t.Fatalf("call %d did not go through the first entry (head %d)", i, r.head)
		}
		r.Flush()
		if r.head != 0 || r.tail != 0 || r.floor != 0 {
			t.Fatalf("after call %d: head %d, tail %d, floor %d", i, r.head, r.tail, r.floor)
		}
	}
	// a batch of two is running, and what it called makes a call of its own.
	r.Buffer(1, 42, shapeVector2, unsafe.Pointer(&arg), 7)
	r.Buffer(2, 42, shapeVector2, unsafe.Pointer(&arg), 7)
	r.tail = r.head
	r.depth++
	r.Buffer(3, 42, shapeVector2, unsafe.Pointer(&arg), 7)
	r.Flush()
	if r.head != 2 || r.tail != 2 || r.floor != 0 {
		t.Fatalf("inside a flush: head %d, tail %d, floor %d", r.head, r.tail, r.floor)
	}
	if r.Entries[0].Object != 1 || r.Entries[1].Object != 2 {
		t.Fatal("a flush inside a flush let go of entries that are still running")
	}
}
