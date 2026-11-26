package gdcast

import (
	"graphics.gd/gdunsafe"
	"graphics.gd/internal/gdextension"
)

// The handles of graphics.gd/gdunsafe, from the words that
// graphics.gd/internal/gdextension keeps them in.

func Object(obj gdextension.Object) gdunsafe.Object { return To[gdunsafe.Object](obj) }
func String(s gdextension.String) gdunsafe.String   { return To[gdunsafe.String](s) }
func StringName(s gdextension.StringName) gdunsafe.StringName {
	return To[gdunsafe.StringName](s)
}
func Class(s gdextension.StringName) gdunsafe.Class { return To[gdunsafe.Class](s) }
func Array(a gdextension.Array) gdunsafe.Array      { return To[gdunsafe.Array](a) }
func Dictionary(d gdextension.Dictionary) gdunsafe.Dictionary {
	return To[gdunsafe.Dictionary](d)
}
func Callable(c gdextension.Callable) gdunsafe.Callable { return To[gdunsafe.Callable](c) }
func ClassTag(t gdextension.ObjectType) gdunsafe.ClassTag {
	return To[gdunsafe.ClassTag](t)
}
func Method(m gdextension.MethodForClass) gdunsafe.Method { return To[gdunsafe.Method](m) }
func Variant(v gdextension.Variant) gdunsafe.Variant      { return gdunsafe.Variant(v) }
func Variants(v []gdextension.Variant) []gdunsafe.Variant {
	return Slice[gdunsafe.Variant](v)
}

// And the words, from the handles.

func ObjectWord(obj gdunsafe.Object) gdextension.Object { return To[gdextension.Object](obj) }
func StringWord(s gdunsafe.String) gdextension.String   { return To[gdextension.String](s) }
func StringNameWord(s gdunsafe.StringName) gdextension.StringName {
	return To[gdextension.StringName](s)
}
func ArrayWord(a gdunsafe.Array) gdextension.Array { return To[gdextension.Array](a) }
func DictionaryWord(d gdunsafe.Dictionary) gdextension.Dictionary {
	return To[gdextension.Dictionary](d)
}
func CallableWord(c gdunsafe.Callable) gdextension.Callable {
	return To[gdextension.Callable](c)
}
func ClassTagWord(t gdunsafe.ClassTag) gdextension.ObjectType {
	return To[gdextension.ObjectType](t)
}
func MethodWord(m gdunsafe.Method) gdextension.MethodForClass {
	return To[gdextension.MethodForClass](m)
}
func VariantWord(v gdunsafe.Variant) gdextension.Variant { return gdextension.Variant(v) }
func PointerWord(p gdunsafe.Pointer) gdextension.Pointer { return gdextension.Pointer(p) }
func ErrorWord(err gdunsafe.Error) gdextension.CallError { return To[gdextension.CallError](err) }
func Error(err gdextension.CallError) gdunsafe.Error     { return To[gdunsafe.Error](err) }
