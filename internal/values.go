package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

// Values of the engine's builtin types, made, converted and freed through
// graphics.gd, which keeps what they are given on the caller's stack.

// makeValue constructs a T with a builtin constructor from the arguments at
// ptr, packed as shape (which includes the result) says.
func makeValue[T any](constructor gdunsafe.DynamicConstructor, shape gdunsafe.Shape, ptr unsafe.Pointer) (value T) {
	switch any(value).(type) {
	case gdunsafe.Array, gdunsafe.Dictionary, gdunsafe.Callable:
		made := onHeap[T]()
		constructor.CallShaped(shape, ptr, unsafe.Pointer(made))
		return *made
	}
	constructor.CallShaped(shape, ptr, unsafe.Pointer(&value))
	return value
}

// onHeap returns a zero T that the goroutine's stack does not have, for what
// the engine writes to after it has run Go code, which can move the stack.
func onHeap[T any]() *T {
	p := new(T)
	if neverSet {
		heaped = unsafe.Pointer(p)
	}
	return p
}

var (
	neverSet bool
	heaped   unsafe.Pointer
)

// free releases value. On a goroutine of the program's own (typically a
// garbage-collector cleanup), it is released behind the calls that are
// buffered, which may still refer to it.
func free[T gdunsafe.Freeable](value T) {
	if !threadcheck.Main() && !threadcheck.Engine() {
		ring.Threads.Defer(func() { gdunsafe.Free(value) })
		return
	}
	gdunsafe.Free(value)
}

// isZero reports whether v is the zero value of its type.
func isZero[T comparable](v T) bool {
	var zero T
	return v == zero
}

// ShapeVariants is the shape of count variant arguments, with no result.
func ShapeVariants(count int) gdunsafe.Shape {
	var shape gdunsafe.Shape
	for range count {
		shape = shape.With(gdunsafe.ShapeVariant)
	}
	return shape
}

// callError returns err as an error, which is nil when the call was made.
func callError(err gdunsafe.Error) error {
	if err.Failed() {
		return err
	}
	return nil
}
