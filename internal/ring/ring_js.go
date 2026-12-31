//go:build js

package ring

import "unsafe"

// On the web the engine is a WebAssembly module of its own, whose memory is
// not this program's. Nearly every call's arguments are at most eight words,
// which are passed as such, so that nothing has to be copied: a call into the
// other module costs less than copying the entry there does. What is larger is
// copied into the engine's memory and made from there (gdu_ring_flush, in the
// web template's gdunsafe_web.cpp).
//
// The engine can call back into Go in the middle of a batch, and that Go code
// can buffer and flush more calls. The entries of the batch are not written to
// until it is done (see Ring.floor).

//go:wasmimport gd gdu_method_call_words
func web_method_call_words(method uint32, object uint32, shape uint64, a0, a1, a2, a3, a4, a5, a6, a7 uint64) uint64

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

// copies[d] is the engine's copy of a large entry, for a flush at depth d:
// those at the same depth run one after another, so they share it.
var copies []uint32

// depth counts the flushes that are running.
var depth int

// Adopt is a no-op on the web: the engine is reached through its imports.
func Adopt() {}

func flush(entries unsafe.Pointer, tail, head uint32) {
	depth++
	defer func() { depth-- }()
	for i := tail; i != head; i++ {
		e := &(*[Size]Entry)(entries)[i&Mask]
		// (one argument is never more than eight words)
		if e.Shape>>8 != 0 && sizeArguments(e.Shape) > 64 {
			flushLarge(e)
			continue
		}
		args := (*[8]uint64)(unsafe.Pointer(&e.Args))
		web_method_call_words(uint32(e.Method), uint32(e.Object), e.Shape,
			args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7])
	}
}

// flushLarge makes the call of an entry with arguments of more than eight words.
//
//go:noinline
func flushLarge(e *Entry) {
	size := uint32(unsafe.Sizeof(Entry{}))
	for depth > len(copies) {
		copies = append(copies, web_memory_alloc(int64(size), 0))
	}
	at := copies[depth-1]
	web_copy_in(at, unsafe.Pointer(e), size)
	web_ring_flush(at, size, 0, 1)
}
