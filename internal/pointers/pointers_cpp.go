//go:build cpp

// Package pointers provides managed pointers. With the cpp tag the engine's
// memory is Go's, so there are no tables: a pointer holds its value, which the
// collector looks at, and what is left to manage is whose the value is to free.
//
// See pointers.go for what the functions are, which is the same here but that
// a [New] pointer does not expire: it is good until it is freed. One that is
// not freed is let go of by the collector, and its value freed on the main
// thread if that has an effect but to memory (see owns).
package pointers

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	gdunsafe "graphics.gd"
)

const panicMessage = "use of an invalid reference (please read https://the.graphics.gd/guide/memory)"

// entry is what the copies of a pointer share.
type entry[S Size] struct {
	value  S
	owned  bool // to be freed by End
	static bool
	pinned atomic.Bool
	ended  atomic.Bool
	packed atomic.Uint64 // its id among the packed, if it is one
	drop   runtime.Cleanup
}

// OffMain reports whether the caller is not on the main thread. Nothing here
// asks, as nothing expires.
var OffMain func() bool

// owns reports whether a value may hold a reference to an object, or to
// something else that the engine counts and that is not memory alone.
func owns(value any) bool {
	switch v := value.(type) {
	case gdunsafe.Array, gdunsafe.Dictionary, gdunsafe.Callable:
		return true
	case gdunsafe.Variant:
		switch v.Type() {
		case 24, 25, 27, 28: // an Object, a Callable, a Dictionary or an Array
			return true
		}
	}
	return false
}

// dropped are the values that were let go of, to be freed by [Cycle].
var dropped struct {
	sync.Mutex
	free []func()
}

// packed are the pointers that a complex128 stands for, which the collector
// does not see: they are kept until they are not used for two cycles, unless
// they are pinned or static.
var packed struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*packedEntry
}

type packedEntry struct {
	entry any
	keep  func() bool // whether it is kept, however long it is not used
	used  uint64      // the cycle that it was last used in
}

var cycle uint64

// Cycle frees what was let go of. Main thread only.
func Cycle() {
	dropped.Lock()
	free := dropped.free
	dropped.free = nil
	dropped.Unlock()
	for _, f := range free {
		f()
	}
	packed.Lock()
	defer packed.Unlock()
	cycle++
	for id, e := range packed.entries {
		if cycle-e.used > 2 && !e.keep() {
			delete(packed.entries, id)
		}
	}
}

// New manages the given pointer value discretely.
func New[T Generic[T, P], P Size](ptr P) T {
	e := &entry[P]{value: ptr, owned: true}
	if owns(ptr) {
		e.drop = runtime.AddCleanup(e, func(value P) {
			dropped.Lock()
			defer dropped.Unlock()
			dropped.free = append(dropped.free, func() {
				T(Structure[T, P]{entry: &entry[P]{value: value, owned: true}}).Free()
			})
		}, ptr)
	}
	return T(Structure[T, P]{entry: e})
}

// Let returns a borrowed pointer, which we will not be freed when [End] is called.
func Let[T Generic[T, P], P Size](ptr P) T {
	return T(Structure[T, P]{entry: &entry[P]{value: ptr}})
}

// Add allocates a new pointer that can be mutated with [Set].
func Add[T Generic[T, P], P Size](val P) T {
	return T(Structure[T, P]{entry: &entry[P]{value: val, static: true}})
}

// Raw returns an [unsafe.Pointer] equivalent to [Pointer], zero overhead, but it provides no protections on use.
func Raw[T Generic[T, P], P Size](ptr P) T { return T(Structure[T, P]{checksum: ptr}) }

// Cut either ends the pointer (true) or gets it (false).
func Cut[T Generic[T, P], P Size](ptr T, end bool) P {
	if end {
		raw, ok := End(ptr)
		if !ok {
			panic(panicMessage)
		}
		return raw
	}
	return Get(ptr)
}

type Structure[T Generic[T, P], P Size] = struct {
	_ [0]*T

	entry    *entry[P]
	checksum P
}

// Get returns the underlying pointer value, or panics if the pointer
// has been freed.
func Get[T Generic[T, P], P Size](ptr T) P {
	p := Structure[T, P](ptr)
	if p.entry == nil {
		return p.checksum
	}
	if p.entry.ended.Load() {
		panic(panicMessage)
	}
	return p.entry.value
}

// Bad returns true if the pointer is nil, or freed.
func Bad[T Generic[T, P], P Size](ptr T) bool {
	p := Structure[T, P](ptr)
	if p.entry == nil {
		return p.checksum != zero[P]()
	}
	return p.entry.ended.Load()
}

// Set overwrites the underlying pointer value.
func Set[T Generic[T, P], P Size](ptr T, val P) {
	p := Structure[T, P](ptr)
	if p.entry == nil {
		return
	}
	if p.entry.ended.Load() {
		panic(panicMessage)
	}
	p.entry.value = val
}

// Pin the pointer, so that what was packed of it is kept until it is freed.
func Pin[T Generic[T, P], P Size](ptr T) T {
	if p := Structure[T, P](ptr); p.entry != nil {
		p.entry.pinned.Store(true)
	}
	return ptr
}

// Debug does nothing.
func Debug[T Generic[T, P], P Size](ptr T) {}

// Lay the pointer, preventing the free operation from being called on it.
func Lay[T Generic[T, P], P Size](ptr T) T {
	if p := Structure[T, P](ptr); p.entry != nil {
		p.entry.owned = false
		p.entry.drop.Stop()
	}
	return ptr
}

// Pack returns what [Load] returns the pointer for.
func Pack[T Generic[T, P], P Size](ptr T) complex128 {
	p := Structure[T, P](ptr)
	if p.entry == nil {
		if p.checksum == zero[P]() {
			return 0
		}
		p.entry = &entry[P]{value: p.checksum}
	}
	e := p.entry
	packed.Lock()
	defer packed.Unlock()
	id := e.packed.Load()
	if id == 0 {
		packed.next++
		id = packed.next
		e.packed.Store(id)
	}
	if packed.entries == nil {
		packed.entries = make(map[uint64]*packedEntry)
	}
	packed.entries[id] = &packedEntry{entry: e, used: cycle, keep: func() bool {
		return e.static || e.pinned.Load() && !e.ended.Load()
	}}
	return complex(math.Float64frombits(id), 0)
}

func Load[T Generic[T, P], P Size](data complex128) T {
	id := math.Float64bits(real(data))
	if id == 0 {
		return T(Structure[T, P]{})
	}
	packed.Lock()
	found, ok := packed.entries[id]
	if ok {
		found.used = cycle
	}
	packed.Unlock()
	if !ok {
		panic(panicMessage)
	}
	e, ok := found.entry.(*entry[P])
	if !ok || e.ended.Load() {
		panic(panicMessage)
	}
	return T(Structure[T, P]{entry: e})
}

// Size is what a pointer can hold.
type Size interface {
	comparable
}

// zero returns the zero P.
func zero[P Size]() (p P) { return p }

// Generic pointer.
type Generic[T any, S Size] interface {
	~struct {
		_ [0]*T

		entry    *entry[S]
		checksum S
	}

	Free()
}

type Liveness[S Size] interface {
	IsAlive(raw S) bool
}

// End the lifetime of the pointer, returning the underlying pointer value
// and ok=true if this is the first time the pointer has been freed, and it is
// ours to free.
func End[T Generic[T, Raw], Raw Size](ptr T) (Raw, bool) {
	p := Structure[T, Raw](ptr)
	if p.entry == nil || p.entry.static || !p.entry.ended.CompareAndSwap(false, true) {
		return zero[Raw](), false
	}
	p.entry.drop.Stop()
	if id := p.entry.packed.Load(); id != 0 {
		packed.Lock()
		delete(packed.entries, id)
		packed.Unlock()
	}
	if !p.entry.owned || p.entry.value == zero[Raw]() {
		return zero[Raw](), false
	}
	return p.entry.value, true
}

// Owned reports whether the value behind the pointer is ours to free.
func Owned[T Generic[T, P], P Size](ptr T) bool {
	p := Structure[T, P](ptr)
	return p.entry != nil && p.entry.owned
}

// AsA unsafely converts between different pointer types of the same size.
func AsA[T Generic[T, P], U Generic[U, P], P Size](ptr U) T {
	p := Structure[U, P](ptr)
	return T(Structure[T, P]{entry: p.entry, checksum: p.checksum})
}

type Kind int

const (
	Normal Kind = iota
	Pinned
	Letted
	Static
	Unsafe
)

// Ask returns the pointer value, as well as the raw, pinned and letted status.
func Ask[T Generic[T, P], P Size](ptr T) (P, Kind) {
	p := Structure[T, P](ptr)
	switch {
	case p.entry == nil:
		return p.checksum, Unsafe
	case p.entry.ended.Load():
		panic(panicMessage)
	case p.entry.static:
		return p.entry.value, Static
	case p.entry.pinned.Load():
		return p.entry.value, Pinned
	case !p.entry.owned:
		return p.entry.value, Letted
	}
	return p.entry.value, Normal
}

// Type is what the types of pointers are declared as.
type Type[T any, S Size] struct {
	_ [0]*T // prevents converting between different pointer types.

	entry    *entry[S]
	checksum S
}
