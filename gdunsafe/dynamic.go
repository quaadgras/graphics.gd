package gdunsafe

import (
	"unsafe"

	"graphics.gd/variant"
)

// The functions of a builtin type that is only known as the program runs.
// Nothing about them is checked: the caller says where self, the arguments
// and the result are, and how they are laid out.

// DynamicConstructor is a [Constructor] of a type found by its
// [variant.Type].
type DynamicConstructor struct {
	_   [0]*DynamicConstructor
	raw word
}

// DynamicConstructorOf returns the nth constructor of the type, in the
// order of the engine's API description.
func DynamicConstructorOf(vtype variant.Type, n int) DynamicConstructor {
	return DynamicConstructor{raw: gd_builtin_constructor_find(uint32(vtype), int64(n))}
}

// Call constructs a value where result points from the arguments at args,
// packed as shape says.
func (fn DynamicConstructor) Call(shape Shape, args, result unsafe.Pointer) {
	gd_builtin_construct(fn.raw, shape, args, result)
}

// DynamicMethod is a [BuiltinMethod] of a type found by its [variant.Type].
type DynamicMethod struct {
	_   [0]*DynamicMethod
	raw word
}

// DynamicMethodOf returns a method of the type. The hash is the one the
// engine's API description gives for it.
func DynamicMethodOf(vtype variant.Type, method StringName, hash int64) DynamicMethod {
	return DynamicMethod{raw: gd_builtin_method_find(uint32(vtype), method.raw, hash)}
}

// Call calls the method on the value at self, which it may modify in
// place, with the arguments at args packed as shape says (whose first
// argument is self's own shape). The result is written to result.
func (fn DynamicMethod) Call(self unsafe.Pointer, shape Shape, args, result unsafe.Pointer) {
	gd_builtin_call(fn.raw, self, shape, args, result)
}
