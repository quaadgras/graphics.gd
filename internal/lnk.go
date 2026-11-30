//go:build !generate

package gd

import (
	"reflect"
	"strconv"
	"strings"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant"
)

var Linked bool = false
var LinkedCore bool = false
var LinkedEditor bool = false

var Links []func()
var LinkStartup func()

// Link needs to be called once for the API to load in all of the
// dynamic function pointers. Typically, the link layer will take
// care of this (and you won't need to call it yourself).
// PlatformLinks link the classes that Godot's register_platform_apis()
// registers (JavaScriptBridge on the web, JavaClassWrapper on Android...).
// That runs after the extension's Scene level, so they are linked by
// LinkPlatform at startup.
var PlatformLinks []func()

var linkedPlatform bool

// LinkPlatform links PlatformLinks, once; call it when the engine starts
// its main loop (the GDExtension startup callback).
func LinkPlatform() {
	if linkedPlatform {
		return
	}
	linkedPlatform = true
	for _, fn := range PlatformLinks {
		fn()
	}
}

func Init(level gdunsafe.InitializationLevel) {
	if !LinkedCore && level == gdunsafe.InitializationLevelCore {
		linkBuiltin()
		linkTypeset()
		linkTypesetCreation()
		LinkMethods(pointers.Get(NewStringName("Object")), &object_methods, false)
		if LinkStartup != nil {
			LinkStartup()
		}
		LinkedCore = true
	}
	if !Linked && level == gdunsafe.InitializationLevelScene {
		LinkMethods(pointers.Get(NewStringName("RefCounted")), &refcounted_methods, false)
		for _, fn := range Links {
			fn()
		}
		Linked = true
	}
	if !LinkedEditor && level == gdunsafe.InitializationLevelEditor {
		for _, fn := range EditorStartupFunctions {
			fn()
		}
		LinkedEditor = true
	}
}

// linkBuiltin is very similar to [Godot.linkMethods], except it loads in methods for the
// builtin Godot classes.
func linkBuiltin() {
	rvalue := reflect.ValueOf(&builtin).Elem()
	for i := 1; i < rvalue.NumField(); i++ {
		class := rvalue.Type().Field(i)
		value := reflect.NewAt(class.Type, unsafe.Add(rvalue.Addr().UnsafePointer(), class.Offset))
		for method := range class.Type.Fields() {
			method.Name = strings.TrimSuffix(method.Name, "_")
			direct := reflect.NewAt(method.Type, unsafe.Add(value.UnsafePointer(), method.Offset))
			hash, err := strconv.ParseInt(method.Tag.Get("hash"), 10, 64)
			if err != nil {
				panic("gd.Link: invalid gd.API builtin function hash for " + method.Name + ": " + err.Error())
			}
			vtype, _ := variantTypeFromName(class.Name)
			name := gdunsafe.UTF8.DecodeName(method.Name)
			*(direct.Interface().(*gdunsafe.DynamicMethod)) = gdcast.To[gdunsafe.DynamicMethod](gdunsafe.TypeFrom(variant.Type(vtype)).MethodByName(name, hash))
			gdunsafe.Free(name)
		}
	}
}

func LinkMethods(className gdunsafe.StringName, methods any, editor bool) {
	if editor {
		EditorStartupFunctions = append(EditorStartupFunctions, func() {
			LinkMethods(className, methods, false)
		})
		return
	}
	rvalue := reflect.ValueOf(methods)
	for method := range rvalue.Elem().Fields() {
		direct := reflect.NewAt(method.Type, unsafe.Add(rvalue.UnsafePointer(), method.Offset))

		method.Name = strings.TrimSuffix(method.Name, "_")

		hash, err := strconv.ParseInt(method.Tag.Get("hash"), 10, 64)
		if err != nil {
			panic("gd.Link: invalid gd.API builtin function hash for " + method.Name + ": " + err.Error())
		}
		// 0 for a method that the engine was built without.
		name := gdunsafe.UTF8.DecodeName(method.Name)
		*(direct.Interface().(*gdunsafe.Method)) = gdcast.Class(className).MethodByName(name, hash)
		gdunsafe.Free(name)
	}
}

var refCountedClassTag gdunsafe.ClassTag

func linkTypeset() {
	refCountedClassTag = gdcast.Class(pointers.Get(NewStringName("RefCounted"))).Tag()
}

// linkTypesetCreation, each field is an array of constructors.
func linkTypesetCreation() {
	rvalue := reflect.ValueOf(&builtin.creation).Elem()
	for field := range rvalue.Type().Fields() {
		esize := field.Type.Elem().Size()
		vtype, _ := variantTypeFromName(field.Name)
		for i := 0; i < field.Type.Len(); i++ {
			value := reflect.NewAt(field.Type.Elem(), unsafe.Add(rvalue.Addr().UnsafePointer(), field.Offset+uintptr(i)*esize))
			*(value.Interface().(*gdunsafe.DynamicConstructor)) = gdunsafe.TypeFrom(variant.Type(vtype)).DynamicConstructor(i)
		}
	}
}
