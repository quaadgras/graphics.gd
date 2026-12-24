package Dictionary_test

import (
	"testing"

	"graphics.gd/variant"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Dictionary"
	"graphics.gd/variant/Vector2"
)

func TestAssignItself(t *testing.T) {
	d := Dictionary.New[string, int]()
	d.SetIndex("a", 1)
	d.SetIndex("b", 2)
	d.Assign(d)
	if d.Len() != 2 || d.Index("a") != 1 || d.Index("b") != 2 {
		t.Fatalf("a dictionary assigned to itself has %v", d.Keys())
	}
}

// Equal contents have the same hash, and what differs only deep inside of a value is in it.
func TestHashContents(t *testing.T) {
	array := func(v any) Array.Any { return Array.New(variant.New(v)) }
	dict := func(v any) Dictionary.Any {
		d := Dictionary.New[variant.Any, variant.Any]()
		d.SetIndex(variant.New("k"), variant.New(v))
		return d
	}
	for name, hash := range map[string]func(second bool) uint32{
		"Any":            func(b bool) uint32 { return Array.Hash(array(b)) },
		"array of array": func(b bool) uint32 { return Array.Hash(Array.New(Array.New(b))) },
		"Any of array":   func(b bool) uint32 { return Array.Hash(array(Array.New(b))) },
		"array of dict":  func(b bool) uint32 { return Array.Hash(Array.New(dict(b))) },
		"dict":           func(b bool) uint32 { d := dict(b); return d.Hash() },
		"dict of array":  func(b bool) uint32 { d := dict(array(b)); return d.Hash() },
		"dict of dict":   func(b bool) uint32 { d := dict(dict(b)); return d.Hash() },
		"vector": func(b bool) uint32 {
			v := Vector2.New(0, 1)
			if b {
				v.Y = 2
			}
			return Array.Hash(Array.New(v))
		},
		"where text parts": func(b bool) uint32 {
			if b {
				return Array.Hash(Array.New("a", "bc"))
			}
			return Array.Hash(Array.New("ab", "c"))
		},
	} {
		if hash(false) != hash(false) {
			t.Errorf("%s: equal contents, different hashes", name)
		}
		if hash(false) == hash(true) {
			t.Errorf("%s: different contents, same hash", name)
		}
	}
	itself := Array.New(variant.New(0))
	itself.SetIndex(0, variant.New(itself))
	Array.Hash(itself) // which has an end.
}

func TestInsertOutOfRange(t *testing.T) {
	for _, at := range []int{2, -2} {
		a := Array.New(1)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("no panic for an insert at %d", at)
				}
			}()
			a.Insert(at, 9)
		}()
		if a.Len() != 1 {
			t.Errorf("a failed insert at %d left %d elements", at, a.Len())
		}
	}
}
