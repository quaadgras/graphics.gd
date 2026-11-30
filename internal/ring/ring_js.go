//go:build js

package ring

import "unsafe"

// On the web the engine is a WebAssembly module of its own, whose memory is
// not this program's. A batch is copied into a ring in the engine's memory
// and made there in one call (gdu_ring_flush, in the web template's
// gdunsafe_web.cpp), which reads each entry as it is laid out here.
//
// A flushed call can call back into Go, and that Go code can buffer and
// flush more calls while the outer flush is still running in the engine.
// Each depth of flushes therefore has its own copy of the ring: a nested
// flush never writes over the entries of one that has not finished.
// Flushes at the same depth run one after another, so they share it.

//go:wasmimport gd gdu_ring_flush
func web_ring_flush(entries, stride, tail, head uint32)

//go:wasmimport gd gd_memory_alloc
func web_memory_alloc(size int64, padded uint32) uint32

//go:wasmimport gd bulk_copy
func web_copy_in(dst uint32, src unsafe.Pointer, size uint32)

// The engine's side reads an entry at these offsets.
func init() {
	var e Entry
	if unsafe.Offsetof(e.Object) != 0 || unsafe.Offsetof(e.Method) != 8 || unsafe.Offsetof(e.Shape) != 16 ||
		unsafe.Offsetof(e.Args) != 24 || unsafe.Offsetof(e.Result) != 24+256 {
		panic("ring: an entry is not laid out as gdu_ring_flush reads it")
	}
}

// copies[d] is the engine's copy of the ring for a flush at depth d.
var copies []uint32

// depth counts the flushes that are running.
var depth int

// Adopt is a no-op on the web: the engine is reached through its imports.
func Adopt() {}

func flush(entries unsafe.Pointer, tail, head uint32) {
	size := uint32(unsafe.Sizeof(Entry{}))
	if depth == len(copies) {
		copies = append(copies, web_memory_alloc(int64(Size*size), 0))
	}
	ring := copies[depth]
	depth++
	defer func() { depth-- }()
	from, to := tail&Mask, head&Mask
	if from < to || head-tail == 0 {
		web_copy_in(ring+from*size, unsafe.Add(entries, from*size), (to-from)*size)
	} else {
		web_copy_in(ring+from*size, unsafe.Add(entries, from*size), (Size-from)*size)
		web_copy_in(ring, entries, to*size)
	}
	web_ring_flush(ring, size, tail, head)
}
