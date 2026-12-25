//go:build reloads && !wasip1

package startup

import (
	"sync"

	"github.com/tetratelabs/wazero/experimental"
)

// reloadsMemory allocates the memory of guests from the system: each is one
// piece of the most that a guest can have, of which a guest uses little. As a
// slice of Go's it is cleared in full by the garbage collector when it is used
// again, which makes all of it real: an editor grew by 2GB with some reloads.
//
// The memory of a guest that is closed stays until the next one is, as what
// the engine was handed in it may be in use still: a guest can end inside a
// call that the engine made, which then returns through the engine.
type reloadsMemory struct {
	mutex  sync.Mutex
	closed []byte
}

func (m *reloadsMemory) Allocate(_, most uint64) experimental.LinearMemory {
	if whole, err := reloadsReserve(most); err == nil {
		return &reloadsGuestMemory{owner: m, whole: whole}
	}
	return &reloadsGuestMemory{whole: make([]byte, most), ready: most}
}

type reloadsGuestMemory struct {
	owner *reloadsMemory // nil if the memory is Go's
	whole []byte
	ready uint64 // how much of it can be used so far
}

func (m *reloadsGuestMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.whole)) {
		return nil
	}
	if size > m.ready {
		if err := reloadsCommit(m.whole[m.ready:size]); err != nil {
			return nil
		}
		m.ready = size
	}
	return m.whole[:size]
}

func (m *reloadsGuestMemory) Free() {
	if m.owner == nil {
		return
	}
	m.owner.mutex.Lock()
	before := m.owner.closed
	m.owner.closed, m.whole = m.whole, nil
	m.owner.mutex.Unlock()
	if before != nil {
		reloadsRelease(before)
	}
}
