package Engine

import (
	"runtime"
	"sync"
	"unsafe"

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdmemory"
	"graphics.gd/internal/pointers"
)

// Pointer is a typed pointer to a value of type T in engine memory.
// The pointer is valid until the next barrier (typically end of frame).
type Pointer[T any] = gdmemory.Pointer[T]

// Allocate a value of type T, must not contain pointers or channels.
//
// Please be aware that the pointer returned from Allocate is not freed
// automatically. As such, be aware of possible memory leaks and/or cache
// and reuse Pointer[T] values.
func Allocate[T comparable](val T) Pointer[T] {
	return gdmemory.New(val)
}

// Version returns the version of the Engine, such as
// "Godot Engine v4.7.1.stable.official".
func Version() string {
	return pointers.New[gd.String](version()).String()
}

// version is the engine's, by way of graphics.gd, which leaves exporting
// the engine's version to this package.
//
//go:linkname version graphics%2egd.version
func version() gdunsafe.String

// engineLog reports an error (level 0) or a warning (1) to the engine, by
// way of graphics.gd.
//
//go:linkname engineLog graphics%2egd.engineLog
func engineLog(level uint32, text, code, fn, file string, line int, notifyEditor bool)

var (
	print_fn,
	print_rich_fn,
	print_err_fn,
	print_verbose_fn,
	push_error_fn,
	push_warning_fn gdunsafe.Utility
	print_setup = sync.OnceFunc(func() {
		utility := func(name string, hash int64) gdunsafe.Utility {
			n := gdunsafe.UTF8.DecodeName(name)
			defer gdunsafe.Free(n)
			return gdunsafe.UtilityByName(n, hash)
		}
		print_fn = utility("print", 2648703342)
		print_rich_fn = utility("print_rich", 2648703342)
		print_err_fn = utility("printerr", 2648703342)
		print_verbose_fn = utility("print_verbose", 2648703342)
		push_error_fn = utility("push_error", 2648703342)
		push_warning_fn = utility("push_warning", 2648703342)
	})
)

// Println converts one or more arguments of any type to string in the best way
// possible and prints them to the console.
func Println(v ...any) { //gd:print
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	print_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}

// PrintRich converts one or more arguments of any type to string in the best way possible
// and prints them to the console.
//
// The following BBCode tags are supported: b, i, u, s, indent, code, url, center, right,
// color, bgcolor, fgcolor.
//
// Color tags only support the following named colors: black, red, green, yellow, blue,
// magenta, pink, purple, cyan, white, orange, gray. Hexadecimal color codes are not supported.
//
// URL tags only support URLs wrapped by a URL tag, not URLs with a different title.
//
// When printing to standard output, the supported subset of BBCode is converted to ANSI
// escape codes for the terminal emulator to display. Support for ANSI escape codes varies
// across terminal emulators, especially for italic and strikethrough. In standard output,
// code is represented with faint text but without any font change. Unsupported tags are left
// as-is in standard output.
func PrintRich(v ...any) { //gd:print_rich
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	print_rich_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}

// Log prints one or more arguments to strings in the best way possible to standard error line
func Log(v ...any) { //gd:printerr
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	print_err_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}

// Logv prints if verbose mode is enabled (OS.is_stdout_verbose returning true), converts one or
// more arguments of any type to string in the best way possible and prints them to the console.
func Logv(v ...any) { //gd:print_verbose
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	print_verbose_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}

// Print prints one or more arguments to strings in the best way possible to the OS terminal.
// Unlike print, no newline is automatically added at the end.
func Print(v ...any) { //gd:prints printraw printt
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	print_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}

// Raise pushes an error message to Godot's built-in debugger and to the OS terminal.
func Raise(err error) { //gd:push_error
	if frames := gd.UserFrames(0); len(frames) > 0 {
		gd.LogError(err.Error(), frames, false)
	} else if pc, file, line, ok := runtime.Caller(1); ok {
		name := runtime.FuncForPC(pc).Name()
		engineLog(0, err.Error(), "", name, file, int(int32(line)), false)
	} else {
		print_setup()
		var variants []gdunsafe.Variant
		variants = append(variants, pointers.Get(gd.NewVariant(err.Error())))
		push_error_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
	}
}

// RaiseWarning pushes a warning message to Godot's built-in debugger and to the OS terminal.
func RaiseWarning(v ...any) { //gd:push_warning
	print_setup()
	var variants []gdunsafe.Variant
	for _, value := range v {
		variants = append(variants, pointers.Get(gd.NewVariant(value)))
	}
	push_warning_fn.CallShaped(gdunsafe.Shape(gd.ShapeVariants(len(variants))), unsafe.Pointer(&variants[0]), nil)
}
