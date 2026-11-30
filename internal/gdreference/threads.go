package gdreference

import (
	"runtime"
	"sync"

	gdunsafe "graphics.gd"

	"graphics.gd/internal/ring"
)

// An object created off the main thread is freed by a cleanup once Go no
// longer refers to it (see [OwnObject]), which only happens when the garbage
// collector gets around to it, so whatever is still waiting on one when the
// engine shuts down would be reported as leaked. They are kept track of here
// for [FreeThreadObjects] to free.
var threads struct {
	sync.Mutex
	last  uint64                   // id given to one
	owned map[uint64]*threadObject // by id
}

type threadObject struct {
	id      uint64
	obj     gdunsafe.Object
	free    func(gdunsafe.Object)
	cleanup runtime.Cleanup
}

// ownThreadObject has the object freed when the sentinel is garbage collected,
// returning the id of it, which is never zero, to store in the sentinel.
func ownThreadObject(sentinel *object, obj gdunsafe.Object, free func(gdunsafe.Object)) uint64 {
	threads.Lock()
	defer threads.Unlock()
	threads.last++
	owned := &threadObject{id: threads.last, obj: obj, free: free}
	owned.cleanup = runtime.AddCleanup(sentinel, func(owned *threadObject) {
		// Queue the free behind any still-buffered cross-thread calls
		// that reference the object: the wrapper was necessarily alive
		// when those were recorded, so FIFO order runs the free after
		// every queued use. A deferred callable would instead run at
		// the next Callable.Cycle, which can precede the frame drain.
		ring.Threads.Defer(owned.release)
	}, owned)
	if threads.owned == nil {
		threads.owned = make(map[uint64]*threadObject)
	}
	threads.owned[owned.id] = owned
	return owned.id
}

// release frees the object, unless the engine was given it in the meantime
// or has shut down and it was freed then.
func (owned *threadObject) release() {
	threads.Lock()
	_, ok := threads.owned[owned.id]
	delete(threads.owned, owned.id)
	threads.Unlock()
	if ok {
		owned.free(owned.obj)
	}
}

// disownThreadObject stops the object with the id from being freed with its
// sentinel, as the engine owns it now.
func disownThreadObject(id uint64) {
	threads.Lock()
	defer threads.Unlock()
	if owned, ok := threads.owned[id]; ok {
		delete(threads.owned, id)
		owned.cleanup.Stop()
	}
}

// FreeThreadObjects frees every object created off the main thread that Go
// still owns, for when the engine shuts down. Main thread only; any reference
// to them that Go still holds is invalid afterwards.
func FreeThreadObjects() {
	threads.Lock()
	owned := threads.owned
	threads.owned = nil
	threads.Unlock()
	for _, owned := range owned {
		owned.free(owned.obj)
	}
}
