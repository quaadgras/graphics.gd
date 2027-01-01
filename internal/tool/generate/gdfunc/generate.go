package gdfunc

import (
	"fmt"
	"io"
	"strings"

	"graphics.gd/internal/gdjson"
	"graphics.gd/internal/tool/generate/gdtype"
)

// TrivialMethods maps class name → set of method names that are trivial
// (zero function calls in C++ body). When set, Generate emits jumponly.Call
// for these methods instead of gdunsafe.Object.CallShaped.
var TrivialMethods map[string]map[string]bool

// ThreadSafeSingletons are the engine singletons whose methods the engine
// guards internally (command queues or locks), per
// https://docs.godotengine.org/en/stable/tutorials/performance/thread_safe_apis.html
// Their generated bindings call the engine directly from any thread instead
// of routing through the cross-thread dispatch ring. The map value names an
// atomic.Bool in package gd that gates the direct dispatch at runtime, for
// singletons that are only thread-safe under certain project settings; empty
// means unconditionally thread-safe.
var ThreadSafeSingletons = map[string]string{
	"RenderingServer":    "", // Godot 4: off-render-thread calls go through its locked command queue
	"NavigationServer2D": "", // documented as "thread-safe and thread-friendly"
	"NavigationServer3D": "",
	"ResourceLoader":     "", // loading resources from threads is supported
	"ResourceSaver":      "",
	"WorkerThreadPool":   "",                          // built for use from threads
	"PhysicsServer2D":    "PhysicsServer2DThreadSafe", // only when run_on_separate_thread is enabled
	"PhysicsServer3D":    "PhysicsServer3DThreadSafe",
}

// UnsafeResult returns the type of gdunsafe's that the engine returns a
// result of the type here in: the same type for the values that gdunsafe
// has, the gdunsafe type of a handle, and an int64 for an enumeration or a
// bitfield, which is what the engine returns them as.
func UnsafeResult(result string) string {
	switch result {
	case "struct{}", "bool", "int64", "float64", "RID.Any", "Color.RGBA",
		"Vector2.XY", "Vector2i.XY", "Rect2.PositionSize", "Rect2i.PositionSize",
		"Vector3.XYZ", "Vector3i.XYZ", "Transform2D.OriginXY", "Vector4.XYZW", "Vector4i.XYZW",
		"Plane.NormalD", "Quaternion.IJKX", "AABB.PositionSize", "Basis.XYZ",
		"Transform3D.BasisOrigin", "Projection.XYZW":
		return result
	case "gdunsafe.Object":
		return "gdunsafe.Object"
	case "gdunsafe.String":
		return "gdunsafe.String"
	case "gdunsafe.StringName":
		return "gdunsafe.StringName"
	case "gdunsafe.NodePath":
		return "gdunsafe.NodePath"
	case "gdunsafe.Array":
		return "gdunsafe.Array"
	case "gdunsafe.Dictionary":
		return "gdunsafe.Dictionary"
	case "gdunsafe.Variant":
		return "gdunsafe.Variant"
	case "gdunsafe.Callable":
		return "gdunsafe.Callable"
	case "gdunsafe.Signal":
		return "gdunsafe.Signal"
	}
	if strings.HasPrefix(result, "gdunsafe.PackedArray[") {
		return result
	}
	return "int64"
}

// allocatingResults are engine return types whose value is *constructed* into
// the ptrcall return buffer and may heap-allocate (CoW containers, Strings,
// Variant). jumponly runs the C++ method on the goroutine stack without the cgo
// stack switch, so returning one of these can corrupt the musl allocator even
// when the method body looks call-free to the trivial-methods analyzer — the
// allocation happens in the binder's return-value construction, not the body
// (e.g. GLTFState.get_nodes is a "trivial" accessor but get_nodes_bind builds a
// TypedArray<GLTFNode>). Object/value-type returns are a plain store and stay on
// the fast path; these never do.
var allocatingResults = map[string]bool{
	"gdunsafe.Array":      true,
	"gdunsafe.String":     true,
	"gdunsafe.StringName": true,
	"gdunsafe.NodePath":   true,
	"gdunsafe.Dictionary": true,
	"gdunsafe.Variant":    true,
	"gdunsafe.Callable":   true,
}

// passesCounted reports whether the engine counts a reference to something as
// a method is passed or returns it. For an object of a class of an extension's
// (or one that Go has associated something with), it calls back into Go to say
// so, which it can only do from the stack that cgo makes calls on; for anything
// else, the last reference may be the one that is dropped, and what frees the
// value then wants more stack than a goroutine has to spare. The analyzer does
// not see either, as it is not the method's body that does it.
func passesCounted(classDB map[string]gdjson.Class, method gdjson.Method) bool {
	counted := func(name string) bool {
		for ; name != ""; name = classDB[name].Inherits {
			if name == "RefCounted" {
				return true
			}
		}
		return false
	}
	for _, arg := range method.Arguments {
		if _, ok := classDB[arg.Type]; counted(arg.Type) || (!ok && arg.Type != "Object" && anchored(classDB, arg.Type)) {
			return true
		}
	}
	return counted(method.ReturnValue.Type)
}

type Type int

const (
	TypeDefault Type = iota
	TypeBuiltin
	TypeUtility
	TypeVarargs
)

// anchored reports whether a Go value of the given engine type carries a
// garbage-collected anchor that frees an engine-side resource when it is
// collected, and so has to outlive an engine call that took a raw pointer out
// of it. Plain value types (numbers, enums, the math structs, RIDs) hold
// nothing the collector can reclaim and are left alone, so that the common
// buffered call keeps its arguments in registers.
func anchored(classDB map[string]gdjson.Class, gdType string) bool {
	if class, ok := classDB[gdType]; ok {
		return !class.IsEnum
	}
	if strings.HasPrefix(gdType, "typedarray::") || strings.HasPrefix(gdType, "typeddictionary::") {
		return true
	}
	switch gdType {
	case "String", "StringName", "NodePath", "Array", "Dictionary", "Variant",
		"Callable", "Signal", "Object", "PackedByteArray", "PackedInt32Array",
		"PackedInt64Array", "PackedFloat32Array", "PackedFloat64Array",
		"PackedStringArray", "PackedVector2Array", "PackedVector3Array",
		"PackedVector4Array", "PackedColorArray":
		return true
	default:
		return false
	}
}

// keepalives emits the [runtime.KeepAlive] calls that have to follow an engine
// call. Everything the call handed to the engine as a raw pointer — the
// receiver and any reference-typed argument — is dead, as far as the collector
// is concerned, from the moment that pointer was extracted. Off the main thread
// the call is only *recorded* in the cross-thread ring at this point, and the
// frees those wrappers queue when they are collected are ordered behind the
// recorded calls, so a collection inside that window queues the free first and
// the engine frees the object before running the call that uses it.
//
// The receiver is kept alive through its one-word anchor rather than as a whole
// wrapper: keeping the wrapper live spills four words across every call (~1.5ns
// on a ~15ns buffered call), the anchor stays in a register.
func keepalives(w io.Writer, classDB map[string]gdjson.Class, method gdjson.Method, singleton bool) {
	// Singletons are process-lifetime and are never collected, so their
	// receiver needs no anchoring (matching the unchecked ObjectChecked).
	if !method.IsStatic && !singleton {
		fmt.Fprint(w, "\truntime.KeepAlive(self[0].Anchor())\n")
	}
	for _, arg := range method.Arguments {
		if !anchored(classDB, arg.Type) {
			continue
		}
		// Class-typed arguments arrive as a one element array of the wrapper
		// ([1]gdclass.Node, [1]gdreference.Object), both of which carry the
		// same one-word anchor as the receiver.
		if _, isClass := classDB[arg.Type]; isClass {
			fmt.Fprintf(w, "\truntime.KeepAlive(%s[0].Anchor())\n", fixReserved(arg.Name))
			continue
		}
		fmt.Fprintf(w, "\truntime.KeepAlive(%s)\n", fixReserved(arg.Name))
	}
}

func fixReserved(name string) string {
	switch name {
	case "bool":
		return "b"
	case "type":
		return "atype"
	case "range":
		return "arange"
	case "default":
		return "def"
	case "class":
		return "class_"
	case "func":
		return "fn"
	case "frame":
		return "frame_"
	case "interface":
		return "intf"
	case "internal":
		return "internal_"
	case "map":
		return "mapping"
	case "var":
		return "v"
	case "object":
		return "obj"
	case "string":
		return "s"
	case "RID":
		return "rid"
	case "variant":
		return "v"
	default:
		return name
	}
}

func Generate(w io.Writer, classDB map[string]gdjson.Class, pkg string, class gdjson.Class, method gdjson.Method, ctype Type, setter_getter, singleton bool) {
	if ctype == TypeDefault && method.IsVararg {
		ctype = TypeVarargs
	}
	switch class.Name {
	case "Float", "Int", "Vector2", "Vector2i", "Rect2", "Rect2i", "Vector3", "Vector3i",
		"Transform2D", "Vector4", "Vector4i", "Plane", "Quaternion", "AABB", "Basis", "Transform3D",
		"RID", "Projection", "Color":
		return
	}
	result := gdtype.EngineTypeAsAddressable(class.Name, method.Name, "", method.ReturnValue.Meta, method.ReturnValue.Type)
	if method.ReturnType != "" {
		result = gdtype.EngineTypeAsAddressable(class.Name, method.Name, "", "", method.ReturnType)
	}
	ptrKind, isPtr := gdtype.Name(result).IsPointer()

	prefix := ""
	if pkg != "internal" {
		prefix = "gd."
	}
	if method.IsVirtual {
		fmt.Fprintf(w, "func (class) %s(impl func(ptr gdclass.Receiver", method.Name)
		for _, arg := range method.Arguments {
			fmt.Fprint(w, ", ")
			fmt.Fprintf(w, "%v %v", fixReserved(arg.Name), gdtype.EngineTypeAsAddressable(class.Name, method.Name, arg.Name, arg.Meta, arg.Type))
		}
		fmt.Fprintf(w, ") %v) (cb "+prefix+"ExtensionClassCallVirtualFunc) {\n", result)
		fmt.Fprint(w, "\treturn func(class any, p_args, p_back gdunsafe.Pointer) {\n")
		var hasPointerBarrier bool
		for i, arg := range method.Arguments {
			var argType = gdtype.EngineTypeAsAddressable(class.Name, method.Name, arg.Name, arg.Meta, arg.Type)
			pointerKind, argIsPtr := gdtype.Name(argType).IsPointer()
			if !argIsPtr {
				pointerKind = argType
			}
			// Callback arguments are borrowed engine references, released
			// by the deferred EndPointer below. Pin them so a concurrent
			// main-thread Cycle can't free them mid-callback (the callback
			// may run off-thread); EndPointer still frees the pin.
			fmt.Fprintf(w, "\t\tvar %v = %v\n", fixReserved(arg.Name), gdtype.Name(argType).LoadFromRawPointerValuePinned(
				fmt.Sprintf("gd.UnsafeGet[%v](p_args,%d)", pointerKind, i),
			))
			if argIsPtr {
				if strings.HasPrefix(string(argType), "Engine.Pointer[") && !hasPointerBarrier {
					fmt.Fprintf(w, "\t\tdefer %s\n", gdtype.Name(argType).EndPointer(fixReserved(arg.Name)))
					hasPointerBarrier = true
				} else if !strings.HasPrefix(string(argType), "Engine.Pointer[") {
					fmt.Fprintf(w, "\t\tdefer %s\n", gdtype.Name(argType).EndPointer(fixReserved(arg.Name)))
				}
			}
		}
		fmt.Fprintf(w, "\t\tself := gdclass.ReceiverOf(class)\n")
		if result != "" {
			fmt.Fprintf(w, "\t\tret := ")
		}
		fmt.Fprintf(w, "impl(self")
		for _, arg := range method.Arguments {
			fmt.Fprint(w, ", ")
			fmt.Fprintf(w, "%v", fixReserved(arg.Name))
		}
		fmt.Fprintf(w, ")\n")
		if result != "" {
			ret := gdtype.Name(result).ToUnderlying("ret")
			if set, ok := gdtype.Name(result).SetRefCountedResult(prefix, ret); ok {
				fmt.Fprintf(w, "\t\t%s\n", set)
			} else if strings.HasPrefix(result, "Engine.Pointer[") {
				// Engine.Pointer returns are unwrapped back to gdunsafe.Pointer.
				fmt.Fprintf(w, "\t\t"+prefix+"UnsafeSet(p_back, %s)\n", gdtype.Name(result).CallframeValue(ret))
			} else if isPtr {
				fmt.Fprintf(w, "ptr, ok := %s\n", gdtype.Name(result).EndResult(ret))
				fmt.Fprintf(w, "\n\t\tif !ok {\n")
				fmt.Fprintf(w, "\t\t\treturn\n")
				fmt.Fprintf(w, "\t\t}\n")
				// Godot pre-initialises Array/Dictionary return slots; assign
				// over them via UnsafeReplace* so the pre-allocated value is
				// destroyed rather than leaked (godotengine/godot#119440).
				// Mirrors the v2 generator's simpleVirtualCall.
				switch {
				case result == "Dictionary.Any" || strings.HasPrefix(result, "Dictionary.Map["):
					fmt.Fprintf(w, "\t\t%sUnsafeReplaceDictionary(p_back, ptr)\n", prefix)
				case result == "Array.Any" || strings.HasPrefix(result, "Array.Contains["):
					fmt.Fprintf(w, "\t\t%sUnsafeReplaceArray(p_back, ptr)\n", prefix)
				default:
					fmt.Fprintf(w, "\t\t%sUnsafeSet(p_back, ptr)\n", prefix)
				}
			} else {
				fmt.Fprintf(w, "\t\t"+prefix+"UnsafeSet(p_back, %s)\n", ret)
			}
		}
		fmt.Fprintf(w, "\t}\n")
		fmt.Fprintf(w, "}\n")
		return
	}
	if ctype == TypeBuiltin && strings.HasPrefix(class.Name, "Packed") {
		fmt.Fprintf(w, "\nfunc (self *class) %v(", gdjson.ConvertName(method.Name))
	} else {
		fmt.Fprintf(w, "\nfunc (self class) %v(", gdjson.ConvertName(method.Name))
	}

	if method.Name == "select" {
		method.Name = "select_"
	}
	if method.Name == "map" {
		method.Name = "map_"
	}

	for i, arg := range method.Arguments {
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "%v %v", fixReserved(arg.Name), gdtype.EngineTypeAsAddressable(class.Name, method.Name, arg.Name, arg.Meta, arg.Type))
	}
	if method.IsVararg {
		if len(method.Arguments) > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "args ...%sVariant", prefix)
	}
	fmt.Fprintf(w, ") %v { //gd:%s.%s\n", result, class.Name, method.Name)
	if singleton {
		fmt.Fprintf(w, "once.Do(singleton)\n\t")
	}
	var self = " gd.ObjectChecked(self.AsObject()),"
	if singleton {
		self = " gdreference.GetObject(self.AsObject()[0])," // singletons don't need to be checked.
	}
	if method.IsStatic {
		self = ""
	}
	var callResult = result
	if isPtr {
		callResult = ptrKind
	}
	if ctype == TypeVarargs {
		// The variants are held as wrappers and only unwrapped into the packed
		// argument list at the point of the call, so that they can be kept
		// alive across it: unwrapping them straight into the list would leave
		// the call carrying raw pointers to variants the collector is free to
		// destroy (see keepalives).
		fmt.Fprint(w, nodeProcessing(class, method))
		fmt.Fprintf(w, "var fixed = [...]%sVariant{", prefix)
		for i, arg := range method.Arguments {
			if i > 0 {
				fmt.Fprint(w, ", ")
			}
			fmt.Fprintf(w, "%sNewVariant(%s)", prefix, fixReserved(arg.Name))
		}
		fmt.Fprint(w, "}\n")
		fmt.Fprintf(w, "var dynamic []%sVariant\n", prefix)
		fmt.Fprintln(w, "for _, arg := range args {")
		fmt.Fprintf(w, "\tdynamic = append(dynamic, %sNewVariant(arg))\n", prefix)
		fmt.Fprintln(w, "}")
		fmt.Fprintln(w, "var packed = make([]gdunsafe.Variant, 0, len(fixed)+len(dynamic))")
		fmt.Fprintln(w, "for _, arg := range fixed {")
		fmt.Fprintln(w, "\tpacked = append(packed, pointers.Get(arg))")
		fmt.Fprintln(w, "}")
		fmt.Fprintln(w, "for _, arg := range dynamic {")
		fmt.Fprintln(w, "\tpacked = append(packed, pointers.Get(arg))")
		fmt.Fprintln(w, "}")
		callSelf := strings.TrimSuffix(strings.TrimSpace(self), ",")
		if callSelf == "" {
			callSelf = "(gdunsafe.Object{})"
		}
		fmt.Fprintf(w, "\tret, failure := %s.Call(methods.%v, packed...)\n", callSelf, method.Name)
		fmt.Fprintf(w, "\tvar err error\n\tif failure.Failed() {\n\t\terr = failure\n\t}\n")
		keepalives(w, classDB, method, singleton)
		fmt.Fprintln(w, "\truntime.KeepAlive(fixed)")
		fmt.Fprintln(w, "\truntime.KeepAlive(dynamic)")
		fmt.Fprintf(w, "\tif err != nil {\n")
		fmt.Fprintf(w, "\t\tpanic(err)\n")
		fmt.Fprintf(w, "\t}\n")
		if result != "" {
			fmt.Fprintf(w, "\treturn gd.VariantAs[%s](pointers.New[gd.Variant](ret))\n", result)
		} else {
			fmt.Fprintf(w, "\t_ = ret\n")
		}
		fmt.Fprintf(w, "}\n")
		return
	}
	if result == "" {
		callResult = "struct{}"
	}
	// The call is made with the type of gdunsafe's that the engine returns
	// for the result, which is converted to the one here.
	unsafeResult := UnsafeResult(callResult)
	callSelf := strings.TrimSuffix(strings.TrimSpace(self), ",")
	if callSelf == "" {
		callSelf = "(gdunsafe.Object{})"
	}
	var args strings.Builder
	args.WriteString("struct{")
	for i, arg := range method.Arguments {
		if i > 0 {
			args.WriteString("; ")
		}
		argType := gdtype.EngineTypeAsAddressable(class.Name, method.Name, arg.Name, arg.Meta, arg.Type)
		fmt.Fprintf(&args, "%s %s", fixReserved(arg.Name), gdtype.Name(argType).CallframeType())
	}
	args.WriteString("}{")
	for i, arg := range method.Arguments {
		if i > 0 {
			args.WriteString(", ")
		}
		_, ok := classDB[arg.Type]
		if ok {
			switch semantics := gdjson.ClassMethodOwnership[class.Name][method.Name][arg.Name]; semantics {
			case gdjson.OwnershipTransferred, gdjson.LifetimeBoundToClass:
				fmt.Fprintf(&args, "\tgd.PointerWithOwnershipTransferredToGodot(gdclass.Get%v(%v[0])[0])", arg.Type, fixReserved(arg.Name))
			case gdjson.IsTemporaryReference, gdjson.MustAssertInstanceID, gdjson.ReversesTheOwnership:
				fmt.Fprintf(&args, "\tgdreference.GetObject(gdclass.Get%v(%v[0])[0])", arg.Type, fixReserved(arg.Name))
			case gdjson.RefCountedManagement:
				fmt.Fprintf(&args, "\tgdreference.GetObject(gdclass.Get%v(%v[0])[0])", arg.Type, fixReserved(arg.Name))
			default:
				panic("unknown ownership: " + fmt.Sprint(semantics))
			}
			continue
		}
		argType := gdtype.EngineTypeAsAddressable(class.Name, method.Name, arg.Name, arg.Meta, arg.Type)
		args.WriteString(gdtype.Name(argType).CallframeValue(fixReserved(arg.Name)))
	}
	args.WriteString("}")
	call := func(fn string) string {
		return fmt.Sprintf("%s[%s](methods.%v, gdunsafe.Shape(%v), unsafe.Pointer(&r_args))", fn, unsafeResult, method.Name, shapeOf(class, method))
	}
	fmt.Fprint(w, nodeProcessing(class, method))
	fmt.Fprintf(w, "r_args := %s\n", args.String())
	var made string
	setter := setterCall(class, method, singleton)
	if setter != "" {
		made = setter
	} else if flag, threadSafe := ThreadSafeSingletons[class.Name]; threadSafe && !method.IsStatic {
		// thread-safe singleton: cross into the engine directly from any
		// thread instead of routing through the cross-thread dispatch ring.
		if flag == "" {
			made = callSelf + "." + call("CallShapedAnywhere")
		} else {
			if result == "" {
				fmt.Fprintf(w, "\tif %s%s.Load() {\n\t\t%s.%s\n\t} else {\n\t\t%s.%s\n\t}\n",
					prefix, flag, callSelf, call("CallShapedAnywhere"), callSelf, call("CallShaped"))
			} else {
				fmt.Fprintf(w, "\tvar r_made %s\n", unsafeResult)
				fmt.Fprintf(w, "\tif %s%s.Load() {\n\t\tr_made = %s.%s\n\t} else {\n\t\tr_made = %s.%s\n\t}\n",
					prefix, flag, callSelf, call("CallShapedAnywhere"), callSelf, call("CallShaped"))
			}
			made = "r_made"
		}
	} else if TrivialMethods != nil && TrivialMethods[class.Name][method.Name] && !allocatingResults[callResult] && !strings.HasPrefix(callResult, "gdunsafe.PackedArray[") && !passesCounted(classDB, method) {
		made = fmt.Sprintf("jumponly.Call[%s](%s, methods.%v, gdunsafe.Shape(%v), unsafe.Pointer(&r_args))", unsafeResult, callSelf, method.Name, shapeOf(class, method))
	} else {
		made = callSelf + "." + call("CallShaped")
	}
	if result == "" {
		if made != "r_made" {
			fmt.Fprintf(w, "\t%s\n", made)
		}
	} else if unsafeResult == callResult {
		fmt.Fprintf(w, "\tvar r_ret = %s\n", made)
	} else {
		fmt.Fprintf(w, "\tvar r_ret = gdcast.To[%s](%s)\n", callResult, made)
	}
	keepalives(w, classDB, method, singleton)
	if gdjson.Flushables[class.Name+"."+method.Name] {
		fmt.Fprint(w, "\tgd.Flush()\n")
	}
	if isPtr {
		_, ok := classDB[strings.TrimPrefix(result, "[1]gdclass.")]
		if ok || result == "[1]gdreference.Object" {
			if result == "[1]gdreference.Object" {
				switch semantics := gdjson.ClassMethodOwnership[class.Name][method.Name]["return value"]; semantics {
				case gdjson.RefCountedManagement, gdjson.OwnershipTransferred:
					fmt.Fprintf(w, "\tvar ret = [1]gdreference.Object{%sPointerWithOwnershipTransferredToGo(r_ret)}\n", prefix)
				case gdjson.LifetimeBoundToClass:
					fmt.Fprintf(w, "\tvar ret = [1]gdreference.Object{%sPointerLifetimeBoundTo(self.AsObject(), r_ret)}\n", prefix)
				case gdjson.MustAssertInstanceID:
					fmt.Fprintf(w, "\tvar ret = [1]gdreference.Object{gdreference.LetObject(r_ret)}\n")
				default:
					panic("unknown ownership: " + fmt.Sprint(semantics))
				}
			} else {
				switch semantics := gdjson.ClassMethodOwnership[class.Name][method.Name]["return value"]; semantics {
				case gdjson.RefCountedManagement, gdjson.OwnershipTransferred:
					fmt.Fprintf(w, "\tvar ret = [1]gdclass.%s{gdclass.New%[1]s("+prefix+"PointerWithOwnershipTransferredToGo(r_ret))}\n", method.ReturnValue.Type)
				case gdjson.LifetimeBoundToClass:
					fmt.Fprintf(w, "\tvar ret = [1]gdclass.%s{gdclass.New%[1]s("+prefix+"PointerLifetimeBoundTo(self.AsObject(), r_ret))}\n", method.ReturnValue.Type)
				case gdjson.MustAssertInstanceID:
					fmt.Fprintf(w, "\tvar ret = [1]gdclass.%s{gdclass.New%[1]s(gdreference.LetObject(r_ret))}\n", method.ReturnValue.Type)
				case gdjson.IsTemporaryReference:
					fmt.Fprintf(w, "\tvar ret = [1]gdclass.%s{gdclass.New%[1]s("+prefix+"PointerBorrowedTemporarily(r_ret))}\n", method.ReturnValue.Type)
				default:
					panic("unknown ownership: " + fmt.Sprint(semantics))
				}
			}
		} else {
			fmt.Fprintf(w, "\tvar ret = %s\n", gdtype.Name(result).LoadFromRawPointerValue("r_ret"))
		}
	} else if result != "" {
		fmt.Fprintf(w, "\tvar ret = %s\n", gdtype.Name(result).LoadFromRawPointerValue("r_ret"))
	}

	if method.Name == "queue_free" {
		fmt.Fprintf(w, "\tgd.PointerQueueFree(self.AsObject()[0])\n")
	}

	if result != "" {
		if strings.HasPrefix(result, "ArrayOf") || strings.HasPrefix(result, "gd.ArrayOf") {
			result = strings.ReplaceAll(result, "gd.ArrayOf", "gd.TypedArray")
			result = strings.ReplaceAll(result, "ArrayOf", "TypedArray")
			fmt.Fprintf(w, "\treturn %s(ret)\n", result)
		} else {
			fmt.Fprintf(w, "\treturn ret\n")
		}
	}
	/*if result != "" {
		fmt.Fprintf(w, "\tvar ret %v\n", result)
		fmt.Fprintf(w, "\treturn ret\n")
	}*/
	fmt.Fprintf(w, "}")
}

// nodeProcessing returns what a method that has to do with the processing of a
// node begins with. The engine is not told of the nodes that classdb processes
// itself (see gd.NodeProcessing), so classdb is asked first, on the main thread:
// a goroutine of the program's own has it make the whole call.
func nodeProcessing(class gdjson.Class, method gdjson.Method) string {
	switch class.Name + "." + method.Name {
	case "ResourceLoader.load":
		return "gd.Loads(path)\ndefer gd.LoadsDone()\n"
	case "ResourceLoader.load_threaded_request":
		return "gd.Loads(path)\n"
	case "ResourceLoader.load_threaded_get":
		return "defer gd.LoadsDone()\n"
	case "ProjectSettings.load_resource_pack":
		return "gd.LoadsPack()\n"
	case "PackedScene.instantiate":
		return "gd.LoadsDone()\n"
	case "Expression.parse":
		return "gd.NodeProcessByText(expression.String())\n"
	case "GDExtensionManager.load_extension", "GDExtensionManager.load_extension_from_function", "GDExtensionManager.reload_extension":
		return "gd.LoadsExtension()\n"
	case "SceneTree.call_group", "SceneTree.call_group_flags", "Node.propagate_call", "Node.call_deferred_thread_group", "Node.call_thread_safe":
		return "gd.NodeProcessByName(method.String())\n"
	case "SceneTree.set_group", "SceneTree.set_group_flags", "Node.set_deferred_thread_group", "Node.set_thread_safe",
		"Tween.tween_property", "UndoRedo.add_do_property", "UndoRedo.add_undo_property":
		return "gd.NodeProcessByName(property.String())\n"
	}
	if class.Name != "Node" {
		return ""
	}
	later := func(call, objects string) string {
		return "if gd.Elsewhere() {\ngd.LaterWith(func(objects []gdreference.Object) {\n" +
			"class{gdclass.NewNode(objects[0])}." + call + "\n}, self.AsObject()" + objects + ")\nreturn\n}\n"
	}
	switch method.Name {
	case "set_process":
		return later("SetProcess(enable)", "") + "if gd.SetNodeProcess(self.AsObject(), enable) {\nreturn\n}\n"
	case "is_processing":
		return "if gd.Elsewhere() {\nvar processing bool\ngd.WaitWith(func(objects []gdreference.Object) {\n" +
			"processing = class{gdclass.NewNode(objects[0])}.IsProcessing()\n}, self.AsObject())\nreturn processing\n}\n" +
			"if processing, known := gd.IsNodeProcessing(self.AsObject()); known {\nreturn processing\n}\n"
	case "move_child":
		return later("MoveChild([1]gdclass.Node{gdclass.NewNode(objects[1])}, to_index)", ", child_node[0].AsObject()") +
			"gd.NodeMoves(child_node[0].AsObject())\n"
	case "set_process_mode":
		return later("SetProcessMode(mode)", "") + "gd.ReleaseNodeProcess(self.AsObject())\n"
	case "set_process_priority":
		return later("SetProcessPriority(priority)", "") + "gd.ReleaseNodeProcess(self.AsObject())\n"
	case "set_process_thread_group":
		return later("SetProcessThreadGroup(mode)", "") + "gd.NodeThreads(self.AsObject())\n"
	}
	return ""
}

// setterCall returns the call of a method that has no result and takes one
// argument of up to eight bytes, which most of the methods that set something
// do, or nothing for any other method. It has the call made by gd.CallSetter,
// which is given the argument in a register: a frame of arguments has to be
// written to memory, read, and written again.
func setterCall(class gdjson.Class, method gdjson.Method, singleton bool) string {
	if singleton || method.IsStatic || method.IsVararg || len(method.Arguments) != 1 || method.ReturnValue.Type != "" || method.ReturnType != "" {
		return ""
	}
	if TrivialMethods != nil && TrivialMethods[class.Name][method.Name] {
		return "" // does not have to leave the goroutine's stack at all.
	}
	if _, threadSafe := ThreadSafeSingletons[class.Name]; threadSafe {
		return ""
	}
	arg := "r_args." + fixReserved(method.Arguments[0].Name)
	switch shape := sizeOf(class.Name, method.Arguments[0].Meta, method.Arguments[0].Type); shape {
	case "gdunsafe.ShapeInt":
		arg = "uint64(" + arg + ")"
	case "gdunsafe.ShapeBool":
		arg = "gd.WordOfBool(" + arg + ")"
	case "gdunsafe.ShapeFloat":
		arg = "gd.WordOfFloat(" + arg + ")"
	case "gdunsafe.ShapeVector2":
		return fmt.Sprintf("gd.CallSetterVector2(self.AsObject(), methods.%v, %s.X, %s.Y)", method.Name, arg, arg)
	default:
		return ""
	}
	return fmt.Sprintf("gd.CallSetter(self.AsObject(), methods.%v, gdunsafe.Shape(%v), %s)", method.Name, shapeOf(class, method), arg)
}

func shapeOf(class gdjson.Class, method gdjson.Method) string {
	var result = method.ReturnValue.Type
	if result == "" {
		result = method.ReturnType
	}
	var shape string
	if result != "" {
		shape += sizeOf(class.Name, method.ReturnValue.Meta, result)
	} else {
		shape = "0"
	}
	for i, arg := range method.Arguments {
		shape += "|(" + sizeOf(class.Name, arg.Meta, arg.Type) + "<<" + fmt.Sprint(4*(i+1)) + ")"
	}
	return shape
}

func sizeOf(name, meta, gdType string) string {
	if strings.HasPrefix(gdType, "typedarray::") {
		return "gdunsafe.ShapeArray"
	}
	if strings.HasPrefix(gdType, "typeddictionary::") {
		return "gdunsafe.ShapeDictionary"
	}
	switch gdType {
	case "int", "Int":
		return "gdunsafe.ShapeInt"
	case "float", "Float":
		return "gdunsafe.ShapeFloat"
	case "bool", "Bool":
		return "gdunsafe.ShapeBool"
	case "StringName", "Vector2", "Vector2i", "Rect2", "Rect2i", "Vector3", "Vector3i", "Transform2D",
		"Vector4", "Vector4i", "Plane", "Quaternion", "AABB", "Basis", "Transform3D", "Projection", "Color", "RID",
		"NodePath", "Signal", "Array", "Dictionary", "String", "Callable", "Variant", "Object":
		return "gdunsafe.Shape" + gdType
	case "PackedInt32Array", "PackedInt64Array", "PackedFloat32Array", "PackedFloat64Array", "PackedVector2Array", "PackedVector3Array", "PackedVector4Array", "PackedColorArray", "PackedStringArray", "PackedByteArray":
		return "gdunsafe.ShapePackedArray"
	// strange C++ cases
	case "const uint8_t **", "const void*", "const uint8_t*", "const uint8_t *", "float*", "int32_t*", "void*", "uint8_t*":
		return "gdunsafe.ShapePointer"
	default:
		if strings.HasPrefix(gdType, "enum::") || strings.HasPrefix(gdType, "bitfield::") {
			return "gdunsafe.ShapeInt"
		}
		return "gdunsafe.ShapeObject"
	}
}
