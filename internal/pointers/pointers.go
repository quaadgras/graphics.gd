// Package pointers provides managed pointers that are invisible to the Go runtime.
//
// Usually, the Go runtime attempts to scan all pointers within a program and as such,
// the more pointers in use, the more overhead there will be to scan them.
//
// When working with fixed pointers allocated outside of the runtime, the naive approach
// would be to use a uintptr instead of a typed pointer but this can easily lead right
// into unsafe and undefined behavior as well as memory leaks. [runtime.SetFinalizer] is
// another option, except, this requires additional allocations and overhead that makes it
// unsuitable for scenarios where thousands of pointers are in use.
//
// Pointers exclusively managed through this package are protected against double frees,
// use-after-free and leaks. Runtime panics will be raised if any unsafe use is detected.
//
// The following constructors are available:
//
//	New(ptr) // panics-on-use after two garbage collection cycles.
//	Let(ptr) // like [New], but [End] operations on this pointer always return false.
//	Raw(ptr) // unsafe.Pointer equivalent, zero overhead, but provides no protection.
//	Add(ptr) // allocates and returns a static pointer that can be mutated with Set.
//
// The following methods are available:
//
//		Set(X, ptr) // sets and returns the mutable pointer at slot N.
//		End(X) (ptr, bool) // returns true on the first call to [End], false on all subsequent calls, GC-related metadata is marked for reuse.
//		Use(ptr) // refreshes a [New] pointer, as if it were just allocated, similar (in some sense) to [runtime.KeepAlive].
//		Pin(ptr) // pin a [New] pointer, so that it will be available for use until the next call to [Free]
//		Bad(ptr) // returns true if the pointer is nil, or freed.
//		Lay(ptr) // converts a [New] pointer to a [Let] pointer.
//
//	 	Ask(ptr) (ptr T, pinned bool, letted bool)
//		AsA[T](ptr) T // unsafe conversion between different pointer types of the same size.
//
// [Cycle] should be called periodically to invalidate any pointer-related resources for re-use. Invalidated pointers
// will eventually have their [Free] method called as long as the program continues to construct new pointers of the same types.
//
// The [For] function returns an iterator for all pointers of a given type, this can be used to free all pointers of a given type.
// Up to 16 pointer types for each shape are currently supported.
package pointers

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
	"graphics.gd/variant/Vector4"
)

const panicMessage = "use of an invalid reference (please read https://the.graphics.gd/guide/memory)"

const debug = false

const pageSize = 3 * 4 * 5 * 20
const shapesMax = 7

// tables stores the pointers that are managed by the pointers package.
// there is one table for each pointer shape, followed by the pointers
// themselves which have the following structure:
//
//	type entry[T Size] struct {
//		revision revision  // the current revision number.
//		freefunc func(any) // unsafe pointer to the free function method
//		pointers T		   // the actual pointer values.
//	 }
var tables [shapesMax]atomicSlice[[pageSize]atomic.Uint64]

var static [shapesMax][][pageSize]uint64
var counts [shapesMax]atomic.Uint64 // static counts

const (
	offsetRevision = iota
	offsetFreeFunc
	offsetPointers
)

// revision number, two most significant bits (in order of most to least) are used
// to indicate whether the pointer is pinned and whether or not it has been used in
// the last cycle.
type revision uint64

const (
	revisionEOF    = 0
	revisionLocked = 1
)

var allocs atomic.Int64

// matches ignores the most significant 2 bits (pinned and active), the
// closed bit participates on both sides: a handle never carries it, so a
// closed table entry mismatches every handle, while [Cycle] passes closed
// revisions to free functions so that their [End] matches the condemned
// entry.
func (r revision) matches(other revision) bool {
	const mask = 1<<62 - 1
	return r&mask == other&mask
}

// isPinned returns true if the pointer is pinned.
// (the most significant bit is set).
func (r revision) isPinned() bool {
	return r&(1<<63) != 0
}

// isActive returns true if the pointer was used in the last cycle.
func (r revision) isActive() bool {
	return r&(1<<62) != 0 || r.isPinned()
}

// active returns an active revision.
func (r revision) active() revision {
	return r | 1<<62
}

func (r revision) isClosed() bool  { return r == 0 || r&(1<<61) != 0 }
func (r revision) close() revision { return r | 1<<61 }
func (r revision) reset() revision { return r &^ (1 << 61) }

// expire an active pointer, so that
// it will need to be marked as active
// again to prevent it from being
// freed in the next cycle.
func (r revision) expire() revision {
	return r &^ (1 << 62)
}

// pinned returns a pinned revision.
func (r revision) pinned() revision {
	return r | 1<<63
}

// unpinned returns an unpinned revision.
func (r revision) unpinned() revision {
	return r &^ (1 << 63)
}

// writes stores a small ring of write indicies for each global, the garbage
// collection will cycle through these indicies to determine the write head
// for each table. Any entries -2 or less will be freed.
var writes [shapesMax]atomic.Uint64

var last_allocs int64

var debugCycle = os.Getenv("DEBUG_CYCLE") != ""

var cycleCalls int

// cycle_pending records whether the previous [Cycle] scan left work behind
// (an entry it expired but has not freed yet, or an entry whose condemn lost
// a race against a rescue). Without it, a cycle with no fresh allocations
// would skip the scan and expired entries would never reach the free step.
var cycle_pending bool

// Cycle triggers an deadline garbage collection cycle, to clean up temporary
// objects, only pointers allocated in the current or last cycle will
// be preserved.
func Cycle() {
	mallocs := allocs.Load()
	if mallocs <= last_allocs && !cycle_pending {
		return
	}
	cycle_pending = false
	if debugCycle {
		fmt.Printf("pointers.Cycle: scanning (mallocs=%d last=%d)\n", mallocs, last_allocs)
	}
	now := time.Now().UnixNano()
	for s := range shapesMax {
		tab := &tables[s]
		for j := range tab.len.Load() {
			// A page none of whose entries is waiting on a cycle (all closed,
			// pinned or never used) is not walked: after a load has come and
			// gone the tables are hundreds of thousands of closed slots, and
			// only the few pages the frame touches are worth a look.
			flag := work[s].Index(j)
			if !flag.Swap(false) {
				continue
			}
			pending := cycle_pending
			cycle_pending = false
			page := tab.Index(j)
			// births is the page's nursery timestamps; nil when no off-main
			// allocation ever touched this page (see born).
			births := born[s].Peek(j)
			for i := uint64(0); i < pageSize; i += uint64(s + 2) {
				rev := revision(page[i+offsetRevision].Load())
				if rev == revisionEOF {
					break // end of the table.
				}
				if rev == revisionLocked {
					// Mid-[malloc] (or mid-[end]/[Lay]) on another thread: the
					// new revision is not published yet, so the slot reads as
					// inactive — condemning it here would run the PREVIOUS
					// tenant's free function on the free-list link stored in
					// the pointer words and double-push the slot, poisoning
					// the free-list. Skip it and revisit next cycle.
					cycle_pending = true
					continue
				}
				if rev.isClosed() {
					continue
				}
				if births != nil && now-births[i].Load() < int64(nurseryAge) {
					// Nursery: born off the main thread less than nurseryAge
					// ago. The owning goroutine may be descheduled or parked
					// on the dispatch ring across whole cycles at any point,
					// so neither expire nor condemn it yet (see OffMain).
					cycle_pending = true
					continue
				}
				if rev.isActive() {
					if !rev.isPinned() {
						page[i+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.expire()))
						cycle_pending = true // freed on the next cycle if not rescued.
					}
				} else {
					// Condemn the entry before freeing it. The revision word is
					// the linearization point against concurrent rescues: a
					// [Get]/[Bad]/[Ask] on another thread re-activates an
					// inactive entry with a CAS, so either that CAS wins (ours
					// fails and the entry survives another cycle) or ours wins
					// and any late reader observes the closed revision and
					// panics instead of receiving a pointer we are about to
					// free. Without this, a goroutine could be handed the raw
					// pointer value in the same instant the free below runs.
					if !page[i+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.close())) {
						cycle_pending = true // rescued mid-condemn, revisit next cycle.
						continue
					}
					rev = rev.close() // [end] and free functions must match the stored revision.
					if debugCycle {
						fmt.Printf("pointers.Cycle: condemned shape=%d slot=%d\n", s, j*pageSize+i)
					}
					jump := uintptr(page[i+offsetFreeFunc].Load())
					if jump == 0 {
						end(rev, s, uint64(j*pageSize+i), nil)
					} else if page[i+offsetFreeFunc].CompareAndSwap(uint64(jump), 0) {
						switch s {
						case 1:
							type Solo struct {
								sentinal uint64
								revision revision
								checksum [1]uint64
							}
							free := *(*func(Solo))(funcOf(&jump))
							if debug {
								pc := reflect.ValueOf(free).Pointer()
								fmt.Println(runtime.FuncForPC(pc).FileLine(pc))
							}
							free(Solo{
								sentinal: j*pageSize + i,
								revision: rev,
								checksum: [1]uint64{page[i+offsetPointers].Load()},
							})
						case 2:
							type Pair struct {
								sentinal uint64
								revision revision
								checksum [2]uint64
							}
							free := *(*func(Pair))(funcOf(&jump))
							if debug {
								pc := reflect.ValueOf(free).Pointer()
								fmt.Println(runtime.FuncForPC(pc).FileLine(pc))
							}
							free(Pair{
								sentinal: j*pageSize + i,
								revision: rev,
								checksum: [2]uint64{
									page[i+offsetPointers].Load(),
									page[i+offsetPointers+1].Load(),
								},
							})
						case 3:
							type Trio struct {
								sentinal uint64
								revision revision
								checksum [3]uint64
							}
							free := *(*func(Trio))(funcOf(&jump))
							if debug {
								pc := reflect.ValueOf(free).Pointer()
								fmt.Println(runtime.FuncForPC(pc).FileLine(pc))
							}
							free(Trio{
								sentinal: j*pageSize + i,
								revision: rev,
								checksum: [3]uint64{
									page[i+offsetPointers].Load(),
									page[i+offsetPointers+1].Load(),
									page[i+offsetPointers+2].Load(),
								},
							})
						}
						// TODO confirm that [End] was called?
					}
				}
			}
			if cycle_pending {
				flag.Store(true)
			}
			cycle_pending = cycle_pending || pending
		}
	}
	last_allocs = mallocs
}

// OffMain reports whether the calling goroutine's allocations must not be
// treated as main-thread frame-temporaries. The frame-temporary model frees
// every entry that goes two [Cycle]s without a [Get]: sound for the thread
// that drives the frames, unsound for any other goroutine, which can be
// descheduled (or parked on the cross-thread dispatch ring) across two
// cycles at any point — even between creating a value and its very first
// use — so the main thread frees the value out from underneath it ("use of
// an invalid reference", deterministic under CPU load). Entries born while
// OffMain reports true are therefore kept in the nursery: [Cycle] rescues
// them every cycle until they come of age (see nurseryAge), by which point
// any expression-scoped use has completed and longer-lived values have been
// anchored (see gd's anchors.go) or pinned.
//
// Set once at startup (to the inverse of threadcheck.FrameTemporaries); nil
// means allocations are treated as main-thread frame-temporaries.
var OffMain func() bool

// nurseryAge is how long a newborn off-main entry is protected from expiry,
// measured from its birth. It bounds both the retention of off-main
// temporaries (memory) and the goroutine-starvation window the nursery can
// absorb.
const nurseryAge = time.Second

// born holds a birth timestamp per table slot (same page/addr addressing as
// [tables]), written only for entries allocated while [OffMain] reports
// true: the [Cycle] scan skips expiry and condemnation of entries younger
// than [nurseryAge]. A single wait-free atomic store per off-main birth —
// no lists, no locks, no per-frame sweep (the scan already walks the whole
// table). A slot reused by a main-thread allocation has its timestamp
// cleared (see [nurseryClear]).
var born [shapesMax]atomicSlice[[pageSize]atomic.Int64]

// work flags each page of [tables] that holds an entry [Cycle] has yet to
// deal with: one active and unpinned (to expire), expired (to free), mid
// write or in the nursery. It is raised after any of those is published
// and lowered by the scan that finds the page has none left, so a raise
// racing the scan only costs the page another look.
var work [shapesMax]atomicSlice[atomic.Bool]

// needsCycle flags the page of a slot for [Cycle].
func needsCycle(shape int, slot uint64) {
	work[shape].Index(slot / pageSize).Store(true)
}

// nurseryKeep stamps a newborn off-main entry. Called by malloc BEFORE the
// entry's revision is published: the slot is still revisionLocked, which
// the Cycle scan skips, so there is no window in which the newborn is
// visible but unprotected.
func nurseryKeep(shape int, slot uint64, now int64) {
	born[shape].Index(slot / pageSize)[slot%pageSize].Store(now)
}

// nurseryClear takes the birth time off a slot that a main-thread
// allocation is reusing, so that the slot's new tenant is not kept in the
// nursery as if it were the off-main one before it. Called, like
// [nurseryKeep], while the slot is still revisionLocked. A slot that was
// last stamped up to [nurseryAge] ago otherwise kept every main-thread
// temporary made in it for the rest of that time, and whatever it holds a
// reference to (Object.Call's variant of a RefCounted object, say): a
// goroutine that frees its values hands their freshly stamped slots straight
// to the main thread's next allocations. The page's timestamps are only
// loaded where an off-main allocation ever reached the page, and written
// only when there is a stamp to clear.
func nurseryClear(shape int, slot uint64) {
	births := born[shape].Peek(slot / pageSize)
	if births == nil {
		return
	}
	if birth := &births[slot%pageSize]; birth.Load() != 0 {
		birth.Store(0)
	}
}

// Peek returns the element at i, or nil if the slice has not grown that far
// (never allocates — for readers that must not extend the table).
func (s *atomicSlice[T]) Peek(i uint64) *T {
	l := s.len.Load()
	if i >= l {
		return nil
	}
	return unsafe.Slice(s.ptr.Load(), l)[i]
}

// New manages the given pointer value discretely.
func New[T Generic[T, P], P Size](ptr P) T {
	return malloc(ptr, T.Free)
}

// Let returns a borrowed pointer, which we will not be freed when [End] is called.
func Let[T Generic[T, P], P Size](ptr P) T {
	return malloc(ptr, (func(T))(nil))
}

func malloc[T Generic[T, P], P Size](ptr P, free func(T)) T {
	allocs.Add(1)
	tab := &tables[shape[P]()]
	wat := &writes[shape[P]()]
	for {
		idx := wat.Load()
		page, addr := idx/pageSize, idx%pageSize
		arr := tab.Index(page)
		rev := revision(arr[addr+offsetRevision].Load())
		nxt := arr[addr+offsetPointers].Load()
		if rev == 0 {
			nxt = idx + offsetPointers + uint64(shape[P]())
		}
		if wat.CompareAndSwap(idx, nxt) && rev != revisionLocked && rev.isClosed() && arr[addr+offsetRevision].CompareAndSwap(uint64(rev), revisionLocked) {
			var current Structure[T, P]
			current.sentinal = idx
			// .unpinned() clears any pin bit inherited from a previous
			// allocation in this reused slot — reset() only clears the
			// closed bit, so without this a slot that a caller pinned via
			// [Pin] (e.g. a generated callback wrapping its borrowed args
			// in pointers.Pin) would stay pinned forever once the slot is
			// reused, leaking it past every Cycle.
			rev := (max(rev, 2) + 1).active().reset().unpinned()
			if OffMain != nil && OffMain() {
				// Stamp the nursery BEFORE publishing the revision: the slot
				// is still revisionLocked here, which the Cycle scan skips,
				// so the newborn is never visible unprotected.
				nurseryKeep(shape[P](), idx, time.Now().UnixNano())
			} else {
				nurseryClear(shape[P](), idx)
			}
			arr[addr+offsetRevision].Store(uint64(rev))
			needsCycle(shape[P](), idx)
			//
			// NOTE the below function extraction is somewhat unsafe and
			// relies on specific assumptions on how static function pointers
			// are represented by the Go compiler. Tests should catch when
			// this assumption breaks. We do this to avoid allocations and
			// to avoid the Go runtime from pointer-scanning our [tables].
			//
			var (
				free = free
				jump = uint64(wordOf(*(*unsafe.Pointer)(unsafe.Pointer(&free))))
			)
			var (
				local [3]uint64
			)
			*(*P)(unsafe.Pointer(&local)) = ptr
			arr[addr+offsetFreeFunc].Store(jump)
			for i := range uint64(shape[P]()) {
				arr[addr+offsetPointers+i].Store(local[i])
			}
			current.revision = rev
			current.checksum = ptr
			return T(current)
		}
	}
}

// end closes the slot, first copying the value it holds into live (if
// not nil): the slot is about to be threaded onto the free list, and the
// value it held is the one the caller has to free.
func end(rev revision, s int, p uint64, live *[3]uint64) bool {
	if rev < 2 {
		return false
	}
	page, addr := uint64(p/pageSize), uint64(p%pageSize)
	arr := tables[s].Index(page)
	for {
		existing := revision(arr[addr+offsetRevision].Load())
		if !rev.matches(existing) {
			return false
		}
		if existing != revisionLocked && arr[addr+offsetRevision].CompareAndSwap(uint64(existing), revisionLocked) {
			if live != nil {
				for i := range uint64(s) {
					live[i] = arr[addr+offsetPointers+i].Load()
				}
			}
			for {
				end := writes[s].Load()
				arr[addr+offsetPointers].Store(end)
				if writes[s].CompareAndSwap(end, p) {
					arr[addr+offsetRevision].Store(uint64(existing.close())) // next free.
					return true
				}
			}
		}
	}
}

// Cut either gets the pointer, or ends it, depending on the parameter passed.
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

	sentinal uint64
	revision revision
	checksum P
}

// Get returns the underlying pointer value, or panics if the pointer
// has been freed.
func Get[T Generic[T, P], P Size](ptr T) P {
	p := (*Structure[T, P])(unsafe.Pointer(&ptr))
	if p.revision == 0 && p.sentinal == 0 {
		return p.checksum
	}
	if p.revision == 0 {
		var result [3]uint64
		for i := 0; i < shape[P](); i++ {
			result[i] = static[shape[P]()][p.sentinal/pageSize][uintptr(p.sentinal)%pageSize+uintptr(i)]
		}
		return *(*P)(unsafe.Pointer(&result))
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	var ptrs [3]uint64
	for i := 0; i < shape[P](); i++ {
		ptrs[i] = arr[addr+offsetPointers+uint64(i)].Load()
	}
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if rev == revisionLocked {
			continue
		}
		if !rev.matches(p.revision) {
			panic(fmt.Sprintf("%s [get: slot=%d shape=%d table_rev=%x handle_rev=%x]", panicMessage, p.sentinal, shape[P](), uint64(rev), uint64(p.revision)))
		}
		if !rev.isActive() {
			if live, ok := any(T(*p)).(Liveness[P]); ok && !live.IsAlive(*(*P)(unsafe.Pointer(&ptrs))) {
				panic(panicMessage)
			}
			// The activation CAS must succeed before the pointer may be
			// returned: [Cycle] condemns inactive entries with a CAS on the
			// same word, so a failure here can mean the entry was just
			// condemned — retry and either observe the closed revision
			// (panic) or win the race on the next attempt.
			// The activation CAS must succeed before the pointer may be
			// returned: [Cycle] condemns inactive entries with a CAS on the
			// same word, so a failure here can mean the entry was just
			// condemned — retry and either observe the closed revision
			// (panic) or win the race on the next attempt.
			if !arr[addr+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.active())) {
				continue
			}
			needsCycle(shape[P](), p.sentinal)
		}
		return *(*P)(unsafe.Pointer(&ptrs))
	}
}

// Bad returns true if the pointer is nil, or freed.
func Bad[T Generic[T, P], P Size](ptr T) bool {
	p := (Structure[T, P])(ptr)
	if p.revision == 0 && p.sentinal == 0 {
		return p.checksum != zero[P]()
	}
	if p.revision == 0 {
		return true
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if rev == revisionLocked {
			continue
		}
		if !rev.matches(p.revision) {
			return true
		}
		if rev.isActive() {
			return false
		}
		// Same rescue rule as [Get]: reporting the pointer as good requires
		// winning the activation CAS against a concurrent [Cycle] condemn.
		if arr[addr+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.active())) {
			needsCycle(shape[P](), p.sentinal)
			return false
		}
	}
}

// Add allocates a new pointer that can be mutated with [Set].
func Add[T Generic[T, P], P Size](val P) T {
	addr := counts[shape[P]()].Add(uint64(shape[P]()))
	var result Structure[T, P]
	if len(static[shape[P]()]) <= int(addr/pageSize) {
		static[shape[P]()] = append(static[shape[P]()], [pageSize]uint64{})
	}
	var local [3]uint64
	*(*P)(unsafe.Pointer(&local)) = val
	for i := 0; i < shape[P](); i++ {
		static[shape[P]()][addr/pageSize][addr%pageSize+uint64(i)] = uint64(local[i])
	}
	result.sentinal = addr
	return T(result)
}

// Set overwrites the underlying added pointer value.
func Set[T Generic[T, P], P Size](ptr T, val P) {
	p := (Structure[T, P])(ptr)
	if p.revision == 0 && p.sentinal == 0 {
		return
	}
	if p.revision == 0 {
		var local [3]uint64
		*(*P)(unsafe.Pointer(&local)) = val
		for i := 0; i < shape[P](); i++ {
			static[shape[P]()][p.sentinal/pageSize][uint64(p.sentinal)%pageSize+uint64(i)] = uint64(local[i])
		}
		return
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if !rev.matches(p.revision) {
			panic(panicMessage)
		}
		if rev != revisionLocked && arr[addr+offsetRevision].CompareAndSwap(uint64(rev), revisionLocked) {
			var local [3]uint64
			*(*P)(unsafe.Pointer(&local)) = val
			for i := 0; i < shape[P](); i++ {
				arr[addr+offsetPointers+uint64(i)].Store(uint64(local[i]))
			}
			arr[addr+offsetRevision].Store(uint64(rev.active()))
			needsCycle(shape[P](), p.sentinal)
			return
		}
	}
}

type atomicSlice[T any] struct {
	mut sync.Mutex // only locked for appends.
	ptr atomic.Pointer[*T]
	len atomic.Uint64
}

// Index returns the element at the given index, extending the slice if necessary.
func (s *atomicSlice[T]) Index(i uint64) *T {
	l := s.len.Load()
	old := unsafe.Slice(s.ptr.Load(), l)
	if uint64(i) >= l {
		s.mut.Lock()
		defer s.mut.Unlock()
		l = s.len.Load()
		if !(uint64(i) >= l) {
			old := unsafe.Slice(s.ptr.Load(), l)
			return old[i]
		}
		end := new(T)
		new := make([]*T, len(old)+1)
		copy(new, old)
		new[len(old)] = end
		s.ptr.Store(&new[0])
		s.len.Store(uint64(len(new)))
		return end
	}
	return old[i]
}

// Raw returns an [unsafe.Pointer] equivalent to [Pointer], zero overhead, but it provides no protections on use.
func Raw[T Generic[T, P], P Size](ptr P) T {
	var result struct {
		_ [0]*T

		sentinal uint64
		revision revision
		checksum P
	}
	result.checksum = ptr
	return T(result)
}

// Pin the pointer, preventing it from being freed until [Free] is called on it.
func Pin[T Generic[T, P], P Size](ptr T) T {
	p := (Structure[T, P])(ptr)
	if (p.revision == 0 && p.sentinal == 0) || p.revision.isPinned() {
		return ptr
	}
	if p.revision == 0 {
		panic("cannot pin an invalid reference (please read https://the.graphics.gd/guide/memory)")
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if rev == revisionLocked {
			continue
		}
		if !rev.matches(p.revision) {
			panic(panicMessage)
		}
		if rev.isPinned() {
			return ptr
		}
		// The CAS can lose against a concurrent activation (Get's rescue or
		// the nursery's), so it must be retried until the pin is really set:
		// a silently-lost pin leaves the value collectable by [Cycle] while
		// its owner believes it pinned.
		if arr[addr+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.pinned())) {
			return ptr
		}
	}
}

// Debug prints the current state of the pointer.
func Debug[T Generic[T, P], P Size](ptr T) {
	p := (Structure[T, P])(ptr)
	if p.revision == 0 && p.sentinal == 0 {
		fmt.Printf("pointer raw %d\n", p.sentinal)
	}
	if p.revision == 0 {
		fmt.Printf("pointer static %d\n", p.sentinal)
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	rev := revision(arr[addr+offsetRevision].Load())
	free := arr[addr+offsetFreeFunc].Load()
	fmt.Printf("pointer %d active %v closed %v freefunc %v\n", p.sentinal, rev.isActive(), rev.isClosed(), free != 0)
}

// Lay the pointer, preventing the free operation from being called on it (it can still expire).
func Lay[T Generic[T, P], P Size](ptr T) T {
	p := (Structure[T, P])(ptr)
	if p.revision == 0 {
		return ptr // raw and static pointers get laid for free
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if !rev.matches(p.revision) {
			panic(panicMessage)
		}
		if rev != revisionLocked && arr[addr+offsetRevision].CompareAndSwap(uint64(rev), revisionLocked) {
			arr[addr+offsetFreeFunc].Store(0)
			arr[addr+offsetRevision].Store(uint64(rev.active()))
			needsCycle(shape[P](), p.sentinal)
			return ptr
		}
	}
}

func Pack[T Generic[T, P], P Size](ptr T) complex128 {
	p := (Structure[T, P])(ptr)
	return *(*complex128)(unsafe.Pointer(&p.sentinal))
}

func Load[T Generic[T, P], P Size](data complex128) T {
	var result Structure[T, P]
	*(*complex128)(unsafe.Pointer(&result.sentinal)) = data
	result.checksum = Get[T](result)
	return T(result)
}

// Size is what a pointer can hold: up to three words, in an array of them or
// as one of graphics.gd's (gdunsafe's) handles, which are laid out as the
// array of as many words.
type Size interface {
	~[1]uint32 | ~[1]uintptr | ~[1]uint64 | ~[2]uint64 | ~[3]uint64 | ~[2]uint32 |
		gdunsafe.String | gdunsafe.StringName | gdunsafe.NodePath | gdunsafe.Object |
		gdunsafe.Array | gdunsafe.Dictionary | gdunsafe.Callable | gdunsafe.Signal |
		gdunsafe.PackedArray[byte] | gdunsafe.PackedArray[int32] | gdunsafe.PackedArray[int64] |
		gdunsafe.PackedArray[float32] | gdunsafe.PackedArray[float64] | gdunsafe.PackedArray[gdunsafe.String] |
		gdunsafe.PackedArray[Vector2.XY] | gdunsafe.PackedArray[Vector3.XYZ] |
		gdunsafe.PackedArray[Color.RGBA] | gdunsafe.PackedArray[Vector4.XYZW]
}

// shape returns the number of 64-bit words that a P is kept in, which is the
// table it is kept in.
func shape[P Size]() int { return int((unsafe.Sizeof([1]P{}[0]) + 7) / 8) }

// zero returns the zero P.
func zero[P Size]() (p P) { return p }

// Generic pointer.
type Generic[T any, S Size] interface {
	~struct {
		_ [0]*T

		sentinal uint64
		revision revision
		checksum S
	}

	Free()
}

type Liveness[S Size] interface {
	IsAlive(raw S) bool
}

// End the lifetime of the pointer, returning the underlying pointer value
// and ok=true if this is the first time the pointer has been freed.
//
// The value returned is the one the slot holds, not the one the handle
// was made with: [Set] moves a slot on (a packed array that is resized,
// or unshared by a write, comes back from the engine holding a different
// buffer) and every handle made before that still carries the old value.
// Freeing that one would give up a share of a buffer the handle no
// longer has, and leak the buffer it does.
func End[T Generic[T, Raw], Raw Size](ptr T) (Raw, bool) {
	p := (Structure[T, Raw])(ptr)
	var live [3]uint64
	if end(p.revision, shape[Raw](), uint64(p.sentinal), &live) {
		if raw := *(*Raw)(unsafe.Pointer(&live)); raw != zero[Raw]() {
			return raw, true
		}
	}
	return zero[Raw](), false
}

// Owned reports whether the value behind the pointer is ours to free: a
// pointer made with [New] that has not since been [Lay]ed. A borrowed
// ([Let]), laid, static or raw pointer is only another name for a value
// that somebody else holds, so nothing may be done through it that
// gives the value up — which is what unsharing a copy-on-write buffer
// does to the buffer it leaves behind.
func Owned[T Generic[T, P], P Size](ptr T) bool {
	p := (Structure[T, P])(ptr)
	if p.revision == 0 {
		return false
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	return tables[shape[P]()].Index(page)[addr+offsetFreeFunc].Load() != 0
}

// AsA unsafely converts between different pointer types of the same size.
func AsA[T Generic[T, P], U Generic[U, P], P Size](ptr U) T {
	p := (Structure[U, P])(ptr)
	return T(Structure[T, P]{
		sentinal: p.sentinal,
		revision: p.revision,
		checksum: p.checksum,
	})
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
	p := (struct {
		_ [0]*T

		sentinal uint64
		revision revision
		checksum P
	})(ptr)
	if p.revision == 0 && p.sentinal == 0 {
		return p.checksum, Unsafe
	}
	if p.revision == 0 {
		var result [3]uint64
		for i := 0; i < shape[P](); i++ {
			result[i] = static[shape[P]()][p.sentinal/pageSize][uintptr(p.sentinal)%pageSize+uintptr(i)]
		}
		return *(*P)(unsafe.Pointer(&result)), Static
	}
	page, addr := uint64(p.sentinal/pageSize), uint64(p.sentinal%pageSize)
	arr := tables[shape[P]()].Index(page)
	var ptrs [3]uint64
	for i := 0; i < shape[P](); i++ {
		ptrs[i] = arr[addr+offsetPointers+uint64(i)].Load()
	}
	for {
		rev := revision(arr[addr+offsetRevision].Load())
		if rev == revisionLocked {
			continue
		}
		if !rev.matches(p.revision) {
			panic(fmt.Sprintf("%s [ask: slot=%d shape=%d table_rev=%x handle_rev=%x]", panicMessage, p.sentinal, shape[P](), uint64(rev), uint64(p.revision)))
		}
		if !rev.isActive() {
			if live, ok := any(T(p)).(Liveness[P]); ok && !live.IsAlive(*(*P)(unsafe.Pointer(&ptrs))) {
				panic(panicMessage)
			}
			// Same rescue rule as [Get]: retry on CAS failure in case the
			// entry was concurrently condemned by [Cycle].
			if !arr[addr+offsetRevision].CompareAndSwap(uint64(rev), uint64(rev.active())) {
				continue
			}
			needsCycle(shape[P](), p.sentinal)
		}
		switch {
		case rev.isPinned():
			return *(*P)(unsafe.Pointer(&ptrs)), Pinned
		case arr[addr+offsetFreeFunc].Load() == 0:
			return *(*P)(unsafe.Pointer(&ptrs)), Letted
		default:
			return *(*P)(unsafe.Pointer(&ptrs)), Normal
		}
	}
}

// Half pointer value that safely wraps a single uintptr-sized value.
type Type[T any, S Size] struct {
	_ [0]*T // prevents converting between different pointer types.

	// if both 'sentinal' and 'revision' fields are zero, then this is
	// an unsafe pointer and the checksum value is used directly, in
	// this case, no memory-safety protections are provided.
	//
	// if the 'sentinal' is non-zero but the 'revision' is zero, then
	// this is a static pointer, it cannot be freed and the checksum
	// value is ignored.
	sentinal uint64
	revision revision
	checksum S
}

// Half pointer value that safely wraps a single uintptr-sized value.
type Trio[T Generic[T, [3]uint64]] struct {
	_ [0]*T // prevents converting between different pointer types.

	// if both 'sentinal' and 'revision' fields are zero, then this is
	// an unsafe pointer and the checksum value is used directly, in
	// this case, no memory-safety protections are provided.
	//
	// if the 'sentinal' is non-zero but the 'revision' is zero, then
	// this is a static pointer, it cannot be freed and the checksum
	// value is ignored.
	sentinal uint64
	revision revision
	checksum [3]uint64
}
