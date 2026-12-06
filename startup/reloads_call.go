//go:build reloads && !wasip1

package startup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/sys"
)

// reloadsTrace enables the GD_RELOADS_TRACE diagnostics.
var reloadsTrace = os.Getenv("GD_RELOADS_TRACE") != ""

// The guest runs one thread at a time. Go's wasm port is single-threaded:
// the guest's stack pointer, current goroutine and scheduler live in the
// module's globals and memory, which every caller shares, so two threads
// inside it at once corrupt it (issue #348: the editor's thumbnail thread
// validates a Go resource's properties while the main thread is inspecting
// it). Godot calls extensions from any thread (worker pools, resource
// loading, the editor's scan of the project's files), so every way into the
// guest is an entry here: engine callbacks (reloadsCallPooled), the module's
// _start (reloadsRun) and instance hand-over.
//
// The guest is let go whenever it calls out to the host (see
// reloadsOutsideGuest). It is then parked in an import, which is the state
// it is in when a callback nests on the same thread, so another thread may
// enter it just the same, and an engine call that waits on threads which
// call back into the guest (a WorkerThreadPool group, say) does not
// deadlock.
//
// What the guest was let go for is not the import's to take back at any
// time, though: the frames of whoever entered meanwhile are on the guest's
// one stack above those of the import's caller, so that caller only goes on
// once they are gone, as it would if they were nested calls of its own
// thread. The entries are therefore a stack: an import returns to the guest
// when the entry it was called from is the last one again. (Two threads
// that took turns inside the guest, each returning from its imports as it
// pleased, ran over each other's frames: the editor's file scan asking for
// the class of every .go script, while the main thread started up.)
var reloadsGuestState struct {
	sync.Mutex
	turn    sync.Cond
	running bool   // a thread is running guest code
	entries []*int // those inside the guest, the running one last
}

func init() { reloadsGuestState.turn.L = &reloadsGuestState.Mutex }

// reloadsGuestEnter waits for the guest to be parked or empty and enters
// it, for a call that reloadsGuestLeave ends.
func reloadsGuestEnter() *int {
	entry := new(int)
	g := &reloadsGuestState
	g.Lock()
	for g.running {
		g.turn.Wait()
	}
	g.running = true
	g.entries = append(g.entries, entry)
	g.Unlock()
	return entry
}

// reloadsGuestLeave ends the call that the entry was for.
func reloadsGuestLeave(entry *int) {
	g := &reloadsGuestState
	g.Lock()
	if n := len(g.entries); n > 0 && g.entries[n-1] == entry {
		g.entries = g.entries[:n-1]
	}
	g.running = false
	g.turn.Broadcast()
	g.Unlock()
}

// reloadsGuestEnteredAbove reports whether a thread is inside the guest on
// top of its _start, which waits in the host for it to be done.
func reloadsGuestEnteredAbove() bool {
	g := &reloadsGuestState
	g.Lock()
	defer g.Unlock()
	return len(g.entries) > 1
}

// reloadsOutsideGuest wraps a host function the guest imports, letting go
// of the guest for as long as the host runs (see reloadsGuestState). It is
// taken back on the way out, once whoever entered it meanwhile has left,
// also when the host function panics, which is how a dead guest is unwound
// (reloadsUnwindDeadGuest).
func reloadsOutsideGuest(fn api.GoModuleFunc) api.GoModuleFunc {
	return func(ctx context.Context, m api.Module, stack []uint64) {
		g := &reloadsGuestState
		g.Lock()
		var entry *int
		if n := len(g.entries); n > 0 {
			entry = g.entries[n-1]
		}
		g.running = false
		g.turn.Broadcast()
		g.Unlock()
		defer func() {
			g.Lock()
			for g.running || (len(g.entries) > 0 && g.entries[len(g.entries)-1] != entry) {
				g.turn.Wait()
			}
			g.running = true
			g.Unlock()
		}()
		fn(ctx, m, stack)
	}
}

// reloadsCallPool holds the api.Function handles available for one guest
// export. wazero forbids calling a Function again before its previous
// call has returned — each handle owns the wasm stack the call runs on,
// so a re-entrant call would overwrite the frames of the outer one and
// corrupt its return — but engine callbacks nest: a virtual method that
// calls back into the engine can have another virtual dispatched to the
// guest before it returns (a ResourceFormatLoader answering _exists
// while the engine is still inside _recognize_path, for example). Every
// level of nesting therefore takes its own handle, resolved from the
// same export and kept for reuse.
type reloadsCallPool struct {
	free []api.Function
}

// reloadsCallPools is keyed by the handle the generated bindings resolved
// for each export (reloadsBindGuest); it is cleared on every guest swap.
// It belongs to the thread running the guest (see reloadsGuestState), as
// does reloadsCallDepth.
var reloadsCallPools = map[api.Function]*reloadsCallPool{}

var reloadsCallDepth int

// reloadsGuestDead is set when the live module exits on its own — a Go
// panic (exit code 2, which is also the swap code, so an exit is told
// apart from a swap by reloadsExitCode still being reloadsKeepRunning)
// or an os.Exit — inside an engine callback, while the host is still
// deep in the engine frame that made the call and the guest's _start is
// parked in the yield below it. wazero does not refuse calls into a
// closed module: it runs them and only reports the closure once they
// return, so every further callback of that frame would execute the
// dead guest's runtime mid-exit (on its crash stack, its tables torn
// down) and hand the engine garbage, and returning from the yield would
// resume _start the same way; the host then segfaulted inside the
// engine. Instead the remaining calls are answered inertly, the yield
// unwinds _start with the guest's own exit error, and the session drops
// the build and waits for the next successful one — a panic in the
// project no longer costs the editor, like a compile error.
var reloadsGuestDead atomic.Bool
var reloadsGuestExit atomic.Pointer[sys.ExitError]

func reloadsGuestDied(exit *sys.ExitError) {
	if reloadsGuestDead.Swap(true) {
		return
	}
	reloadsGuestExit.Store(exit)
	reloadsGuest.Store(nil) // forwarders answer inertly from here on
	fmt.Fprintf(os.Stderr, "graphics.gd: the project exited (%s) inside an engine callback; hot reload resumes with the next build that compiles\n", exit)
}

// reloadsUnwindDeadGuest panics with the dead guest's exit error, which
// wazero passes through unwrapped as the result of the module's
// instantiation — the same way the guest's own proc_exit unwinds — so a
// control host function (ready, yield) never resumes a closed module.
func reloadsUnwindDeadGuest() {
	if exit := reloadsGuestExit.Load(); exit != nil {
		panic(exit)
	}
}

func reloadsCallPooled(fn api.Function, stack []uint64) {
	defer reloadsGuestLeave(reloadsGuestEnter())
	if reloadsGuestDead.Load() {
		clear(stack) // zero results: the engine reads them as the answer
		return
	}
	pool := reloadsCallPools[fn]
	if pool == nil {
		// The first call through this handle since the guest was bound.
		// A thread that picked up the previous module's exports just
		// before a swap has waited here while that module closed, and
		// wazero would still run the call (see reloadsGuestDead), so it
		// is answered inertly, as it would have been a moment later.
		if g := reloadsGuest.Load(); g == nil || !g.owns(fn) {
			clear(stack)
			return
		}
		pool = &reloadsCallPool{free: []api.Function{fn}}
		reloadsCallPools[fn] = pool
	}
	call := fn
	if n := len(pool.free); n > 0 {
		call = pool.free[n-1]
		pool.free = pool.free[:n-1]
	} else if g := reloadsGuest.Load(); g != nil {
		if names := fn.Definition().ExportNames(); len(names) > 0 {
			if spare := g.module.ExportedFunction(names[0]); spare != nil {
				call = spare
			}
		}
	}
	reloadsCallDepth++
	if reloadsTrace {
		fmt.Fprintf(os.Stderr, "graphics.gd: guest call %v depth=%d\n", fn.Definition().ExportNames(), reloadsCallDepth)
	}
	err := call.CallWithStack(reloadsCtx, stack)
	reloadsCallDepth--
	if call != fn || len(pool.free) == 0 {
		pool.free = append(pool.free, call)
	}
	if err != nil {
		var exit *sys.ExitError
		if errors.As(err, &exit) && reloadsExitCode.Load() == reloadsKeepRunning {
			reloadsGuestDied(exit)
			clear(stack)
			return
		}
		os.Stderr.WriteString("graphics.gd/startup: reloads guest call failed: " + err.Error() + "\n")
	}
}
