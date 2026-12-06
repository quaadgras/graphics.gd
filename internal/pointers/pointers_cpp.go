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
	"runtime"
	"sync"
	"sync/atomic"

	gdunsafe "graphics.gd"
)

const panicMessage = "use of an invalid reference (please read https://the.graphics.gd/guide/memory)"

// entry is what the copies of a pointer share.
type entry[S Size] struct {
	value S
	state atomic.Uint32
	drop  *runtime.Cleanup // of an entry that owns more than memory
}

// what the state of an entry is made of.
const (
	owned  = 1 << iota // made by New
	static             // made by Add, and not freed
	raw                // made by Raw, with no protections
	pinned
	ended
)

func (e *entry[S]) is(bits uint32) bool { return e.state.Load()&bits != 0 }

func made[S Size](value S, state uint32) *entry[S] {
	e := &entry[S]{value: value}
	e.state.Store(state)
	return e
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

// Cycle frees what was let go of. Main thread only.
func Cycle() {
	dropped.Lock()
	free := dropped.free
	dropped.free = nil
	dropped.Unlock()
	for _, f := range free {
		f()
	}
}

// New manages the given pointer value discretely.
func New[T Generic[T, P], P Size](ptr P) T {
	e := made(ptr, owned)
	if owns(ptr) {
		drop := runtime.AddCleanup(e, func(value P) {
			dropped.Lock()
			defer dropped.Unlock()
			dropped.free = append(dropped.free, func() {
				T(Structure[T, P]{entry: made(value, owned)}).Free()
			})
		}, ptr)
		e.drop = &drop
	}
	return T(Structure[T, P]{entry: e})
}

// Let returns a borrowed pointer, which we will not be freed when [End] is called.
func Let[T Generic[T, P], P Size](ptr P) T { return T(Structure[T, P]{entry: made(ptr, 0)}) }

// Add allocates a new pointer that can be mutated with [Set].
func Add[T Generic[T, P], P Size](val P) T { return T(Structure[T, P]{entry: made(val, static)}) }

// Raw returns a pointer with no protections on use. The zero value has the zero
// pointer.
func Raw[T Generic[T, P], P Size](ptr P) T {
	if ptr == zero[P]() {
		return T(Structure[T, P]{})
	}
	return T(Structure[T, P]{entry: made(ptr, raw)})
}

// IsRaw reports whether the pointer was made with [Raw], and has a value:
// one that is somebody else's to free, which [End] does not give up.
func IsRaw[T Generic[T, P], P Size](ptr T) bool {
	p := Structure[T, P](ptr)
	return p.entry != nil && p.entry.is(raw)
}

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

	entry *entry[P]
}

// Get returns the underlying pointer value, or panics if the pointer
// has been freed.
func Get[T Generic[T, P], P Size](ptr T) P {
	p := Structure[T, P](ptr)
	if p.entry == nil {
		return zero[P]()
	}
	if p.entry.is(ended) {
		panic(panicMessage)
	}
	return p.entry.value
}

// Bad returns true if the pointer is nil, or freed.
func Bad[T Generic[T, P], P Size](ptr T) bool {
	p := Structure[T, P](ptr)
	return p.entry != nil && p.entry.is(raw|ended)
}

// Set overwrites the underlying pointer value.
func Set[T Generic[T, P], P Size](ptr T, val P) {
	p := Structure[T, P](ptr)
	if p.entry == nil || p.entry.is(raw) {
		return
	}
	if p.entry.is(ended) {
		panic(panicMessage)
	}
	p.entry.value = val
}

// Pin returns the pointer, which does not expire.
func Pin[T Generic[T, P], P Size](ptr T) T {
	if p := Structure[T, P](ptr); p.entry != nil && !p.entry.is(raw) {
		p.entry.state.Or(pinned)
	}
	return ptr
}

// Debug does nothing.
func Debug[T Generic[T, P], P Size](ptr T) {}

// Lay the pointer, preventing the free operation from being called on it.
func Lay[T Generic[T, P], P Size](ptr T) T {
	if p := Structure[T, P](ptr); p.entry != nil {
		p.entry.state.And(^uint32(owned))
		p.entry.keep()
	}
	return ptr
}

// keep stops the value from being freed when the entry is let go of.
func (e *entry[S]) keep() {
	if e.drop != nil {
		e.drop.Stop()
	}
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

		entry *entry[S]
	}

	Free()
}

type Liveness[S Size] interface {
	IsAlive(raw S) bool
}

// End the lifetime of the pointer, returning the underlying pointer value
// and ok=true if this is the first time the pointer has been freed.
func End[T Generic[T, Raw], Raw Size](ptr T) (Raw, bool) {
	p := Structure[T, Raw](ptr)
	if p.entry == nil || p.entry.is(static|raw) {
		return zero[Raw](), false
	}
	was := p.entry.state.Or(ended)
	if was&ended != 0 {
		return zero[Raw](), false
	}
	p.entry.keep()
	if p.entry.value == zero[Raw]() {
		return zero[Raw](), false
	}
	return p.entry.value, true
}

// Owned reports whether the value behind the pointer is ours to free.
func Owned[T Generic[T, P], P Size](ptr T) bool {
	p := Structure[T, P](ptr)
	return p.entry != nil && p.entry.is(owned)
}

// AsA unsafely converts between different pointer types of the same size.
func AsA[T Generic[T, P], U Generic[U, P], P Size](ptr U) T {
	p := Structure[U, P](ptr)
	return T(Structure[T, P]{entry: p.entry})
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
		return zero[P](), Unsafe
	case p.entry.is(raw):
		return p.entry.value, Unsafe
	case p.entry.is(ended):
		panic(panicMessage)
	case p.entry.is(static):
		return p.entry.value, Static
	case p.entry.is(pinned):
		return p.entry.value, Pinned
	case !p.entry.is(owned):
		return p.entry.value, Letted
	}
	return p.entry.value, Normal
}

// Type is what the types of pointers are declared as.
type Type[T any, S Size] struct {
	_ [0]*T // prevents converting between different pointer types.

	entry *entry[S]
}
