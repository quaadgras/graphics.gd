//go:build !generate

package gd

import (
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/rodatacheck"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Path"
	StringType "graphics.gd/variant/String"
)

var (
	static_string_names = make(map[string]gdunsafe.StringName)
	static_strings      = make(map[string]gdunsafe.String)
	static_nodepaths    = make(map[string]gdunsafe.NodePath)
)

func init() {
	RegisterCleanup(func() {
		for _, name := range static_string_names {
			free(name)
		}
		for _, name := range static_strings {
			free(name)
		}
		for _, name := range static_nodepaths {
			free(name)
		}
	})
}

func (s String) StringName() StringName {
	var arg = pointers.Get(s)
	return pointers.New[StringName](makeValue[gdunsafe.StringName](builtin.creation.StringName[2], gdunsafe.ShapeStringName|gdunsafe.ShapeString<<4, unsafe.Pointer(&arg)))
}

// Copy returns a copy of the string that is owned by the provided context.
func (s String) Copy() String {
	var arg = pointers.Get(s)
	return pointers.New[String](makeValue[gdunsafe.String](builtin.creation.String[1], gdunsafe.ShapeString|gdunsafe.ShapeString<<4, unsafe.Pointer(&arg)))
}

// EndString returns a string for the engine to keep, as the result of a
// function it called: the string itself if it is Go's to give up, and a copy
// of it if it is one of the constants that are kept for the life of the
// program (see [InternalString]), which the engine would otherwise free.
func EndString(s String) (gdunsafe.String, bool) {
	if pointers.IsRaw(s) {
		return gdunsafe.UTF8.Decode(s.String()), true
	}
	return pointers.End(s)
}

// EndStringName is [EndString] for a string name.
func EndStringName(s StringName) (gdunsafe.StringName, bool) {
	if pointers.IsRaw(s) {
		return gdunsafe.UTF8.DecodeName(s.String()), true
	}
	return pointers.End(s)
}

func (s String) Free() {
	ptr, ok := pointers.End(s)
	if !ok {
		return
	}
	free(ptr)
}

func (s String) Len() int { return int(s.Length()) }
func (s String) Cap() int { return int(s.Length()) }

func (s String) String() string {
	if pointers.Get(s) == (gdunsafe.String{}) {
		return ""
	}
	if s.Length() == 0 {
		return ""
	}
	// Godot's String.Length() counts characters, but the UTF-8 encoding of a
	// non-ASCII string can need up to 4 bytes per character, and
	// string_to_utf8_chars writes at most len(buf) bytes. A character-counted
	// buffer therefore truncates multibyte sequences mid-character and yields
	// invalid UTF-8 (Godot then reports "Unicode parsing error" when the
	// string is handed back). Size the buffer for the worst-case byte length
	// and slice by the number of bytes actually written (which includes the
	// NUL terminator when the string fits, so drop a trailing NUL).
	var buf = make([]byte, s.Length()*4+1)
	n := gdunsafe.UTF8.EncodeToBytes(pointers.Get(s), buf)
	if n > 0 && buf[n-1] == 0 {
		n--
	}
	// string(buf[:n]) copies; unsafe.String would alias buf without keeping it
	// alive for the GC, so the returned value could dangle after collection.
	return string(buf[:n])
}

func StringFromStringName(s StringName) String {
	var arg = pointers.Get(s)
	return pointers.New[String](makeValue[gdunsafe.String](builtin.creation.String[2], gdunsafe.ShapeString|gdunsafe.ShapeStringName<<4, unsafe.Pointer(&arg)))
}

func StringFromNodePath(s NodePath) String {
	var arg = pointers.Get(s)
	return pointers.New[String](makeValue[gdunsafe.String](builtin.creation.String[3], gdunsafe.ShapeString|gdunsafe.ShapeNodePath<<4, unsafe.Pointer(&arg)))
}

func NewStringNameFromString(s String) StringName {
	var arg = pointers.Get(s)
	return pointers.New[StringName](makeValue[gdunsafe.StringName](builtin.creation.StringName[2], gdunsafe.ShapeStringName|gdunsafe.ShapeString<<4, unsafe.Pointer(&arg)))
}

func (s StringName) Free() {
	ptr, ok := pointers.End(s)
	if !ok {
		return
	}
	if ptr == (gdunsafe.StringName{}) {
		return
	}
	free(ptr)
}

func (s StringName) String() string {
	if pointers.Get(s) == (gdunsafe.StringName{}) {
		return ""
	}
	// Build the temporary conversion String as an UNTRACKED (Raw) handle
	// and free it explicitly. A tracked pointers.New here would be
	// reclaimable by the main thread's per-frame Cycle, which — when this
	// runs off the loader thread — races our read and crashes (this was
	// the original SIGSEGV). A Raw handle is invisible to Cycle, so it
	// can't be freed out from under us; we own its lifetime and free it
	// once we've copied the bytes out.
	arg := pointers.Get(s)
	tmp := pointers.Raw[String](makeValue[gdunsafe.String](builtin.creation.String[2], gdunsafe.ShapeString|gdunsafe.ShapeStringName<<4, unsafe.Pointer(&arg)))
	out := tmp.String()
	raw := pointers.Get(tmp)
	free(raw)
	return out
}

func (s String) NodePath() NodePath {
	var arg = pointers.Get(s)
	return pointers.New[NodePath](makeValue[gdunsafe.NodePath](builtin.creation.NodePath[2], gdunsafe.ShapeNodePath|gdunsafe.ShapeString<<4, unsafe.Pointer(&arg)))
}

func (n NodePath) InternalString() String {
	var ptr = pointers.Get(n)
	return pointers.New[String](makeValue[gdunsafe.String](builtin.creation.String[3], gdunsafe.ShapeString|gdunsafe.ShapeNodePath<<4, unsafe.Pointer(&ptr)))
}

func (n NodePath) String() string {
	// Untracked temporary conversion String, freed explicitly — same
	// rationale as StringName.String: a tracked temp here races the
	// main-thread Cycle when called off-thread.
	arg := pointers.Get(n)
	tmp := pointers.Raw[String](makeValue[gdunsafe.String](builtin.creation.String[3], gdunsafe.ShapeString|gdunsafe.ShapeNodePath<<4, unsafe.Pointer(&arg)))
	out := tmp.String()
	raw := pointers.Get(tmp)
	free(raw)
	return out
}

func (n NodePath) Free() {
	ptr, ok := pointers.End(n)
	if !ok {
		return
	}
	free(ptr)
}

func InternalString(s StringType.Unicode) String {
	if str := s.String(); rodatacheck.String(str) && threadcheck.Main() {
		if name, ok := static_strings[str]; ok {
			return pointers.Raw[String](name)
		}
		name := gdunsafe.UTF8.Decode(str)
		static_strings[str] = name
		return pointers.Raw[String](name)
	}
	proxy, state := StringType.Proxy(s, StringCacheCheck, NewStringProxy)
	return proxy.load(state)
}

func StringCacheCheck(_ StringProxy, raw complex128) bool { return true }

func NewStringProxy() (StringProxy, complex128) {
	return WrapString(NewString(""))
}

func (proxy StringProxy) Len(raw complex128) int {
	return proxy.load(raw).Len()
}
func (proxy StringProxy) Slice(raw complex128, index int, close int) StringType.Unicode {
	s := proxy.load(raw)
	s = s.Substr(Int(index), Int(close))
	return StringType.Via(WrapString(s))
}
func (proxy StringProxy) String(raw complex128) string {
	return proxy.load(raw).String()
}
func (proxy StringProxy) Index(raw complex128, n int) byte {
	return byte(pointers.Get(proxy.load(raw)).Index(n))
}
func (proxy StringProxy) DecodeRune(raw complex128) (StringType.Rune, int, StringType.Unicode) {
	s := proxy.load(raw)
	next := s.Substr(0, s.Length())
	return StringType.Rune(pointers.Get(proxy.load(raw)).Index(0)), 0, StringType.Via(WrapString(next))
}
func (proxy StringProxy) AppendRune(raw complex128, r StringType.Rune) StringType.Unicode {
	s := proxy.load(raw)
	str := s.Substr(0, s.Length())
	pointers.Set(str, stringAppendRune(pointers.Get(str), rune(r)))
	return StringType.Via(WrapString(str))
}
func (proxy StringProxy) AppendOther(raw complex128, api StringType.API, raw2 complex128) StringType.Unicode {
	s := proxy.load(raw)
	s2 := otherString(api, raw2)
	sub := s.Substr(0, s.Length())
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(s2)))
	return StringType.Via(WrapString(sub))
}
func (proxy StringProxy) AppendString(raw complex128, str string) StringType.Unicode {
	s := proxy.load(raw)
	sub := s.Substr(0, s.Length())
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(NewString(str))))
	return StringType.Via(WrapString(sub))
}
func (proxy StringProxy) CompareOther(raw complex128, other_api StringType.API, raw2 complex128) int {
	return int(proxy.load(raw).CasecmpTo(otherString(other_api, raw2)))
}

func InternalNodePath(s Path.ToNode) NodePath {
	if str := s.String(); rodatacheck.String(str) && threadcheck.Main() {
		if name, ok := static_nodepaths[str]; ok {
			return pointers.Raw[NodePath](name)
		}
		name := gdunsafe.UTF8.Decode(str)
		path := makeValue[gdunsafe.NodePath](builtin.creation.NodePath[2], gdunsafe.ShapeNodePath|gdunsafe.ShapeString<<4, unsafe.Pointer(&name))
		static_nodepaths[str] = path
		free(name)
		return pointers.Raw[NodePath](path)
	}
	proxy, state := StringType.Proxy(s, NodePathCheck, NewNodePathProxy)
	return proxy.load(state)
}

func NodePathCheck(_ NodePathProxy, raw complex128) bool { return true }

func NewNodePathProxy() (NodePathProxy, complex128) {
	return WrapNodePath(NewString("").NodePath())
}

func (proxy NodePathProxy) Len(raw complex128) int {
	return proxy.load(raw).InternalString().Len()
}
func (proxy NodePathProxy) Slice(raw complex128, index int, close int) StringType.Unicode {
	// The slice of a path is returned as a plain string wrapper (previously
	// it round-tripped through NodePath but was packed as a StringProxy
	// anyway, relying on the two engine types sharing a pointer shape —
	// the typed wrap is required now that the anchor's cleanup runs the
	// wrapper's own destructor).
	s := proxy.load(raw)
	return StringType.Via(WrapString(s.InternalString().Substr(Int(index), Int(close))))
}
func (proxy NodePathProxy) String(raw complex128) string {
	return proxy.load(raw).String()
}
func (proxy NodePathProxy) Index(raw complex128, n int) byte {
	return byte(pointers.Get(proxy.load(raw).InternalString()).Index(n))
}
func (proxy NodePathProxy) DecodeRune(raw complex128) (StringType.Rune, int, StringType.Unicode) {
	s := proxy.load(raw)
	str := s.InternalString()
	next := str.Substr(0, 1)
	return StringType.Rune(pointers.Get(str).Index(0)), 0, StringType.Via(WrapString(next))
}
func (proxy NodePathProxy) AppendRune(raw complex128, r StringType.Rune) StringType.Unicode {
	s := proxy.load(raw)
	str := s.InternalString()
	pointers.Set(str, stringAppendRune(pointers.Get(str), rune(r)))
	return StringType.Via(WrapNodePath(str.NodePath()))
}
func (proxy NodePathProxy) AppendOther(raw complex128, api StringType.API, raw2 complex128) StringType.Unicode {
	s := proxy.load(raw)
	s2 := otherNodePath(api, raw2)
	sub := s.InternalString()
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(s2.InternalString())))
	return StringType.Via(WrapNodePath(sub.NodePath()))
}
func (proxy NodePathProxy) AppendString(raw complex128, str string) StringType.Unicode {
	s := proxy.load(raw)
	sub := s.InternalString()
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(NewString(str))))
	return StringType.Via(WrapNodePath(sub.NodePath()))
}
func (proxy NodePathProxy) CompareOther(raw complex128, other_api StringType.API, raw2 complex128) int {
	return int(proxy.load(raw).InternalString().CasecmpTo(otherNodePath(other_api, raw2).InternalString()))
}

func InternalStringName(s StringType.Name) StringName {
	if str := s.String(); rodatacheck.String(str) && threadcheck.Main() {
		if name, ok := static_string_names[str]; ok {
			return pointers.Raw[StringName](name)
		}
		name := gdunsafe.UTF8.DecodeName(str)
		static_string_names[str] = name
		return pointers.Raw[StringName](name)
	}
	proxy, state := StringType.Proxy(s, StringNameCheck, NewStringNameProxy)
	return proxy.load(state)
}

func StringNameCheck(_ StringNameProxy, raw complex128) bool { return true }

func NewStringNameProxy() (StringNameProxy, complex128) {
	return WrapStringName(NewStringName(""))
}

func (proxy StringNameProxy) Len(raw complex128) int {
	return int(proxy.load(raw).Length())
}
func (proxy StringNameProxy) Slice(raw complex128, index int, close int) StringType.Unicode {
	s := proxy.load(raw)
	return StringType.Via(WrapStringName(s.Substr(Int(index), Int(close)).StringName()))
}
func (proxy StringNameProxy) String(raw complex128) string {
	return proxy.load(raw).String()
}
func (proxy StringNameProxy) Index(raw complex128, n int) byte {
	name := proxy.load(raw)
	s := name.Substr(0, name.Length())
	return byte(pointers.Get(s).Index(n))
}
func (proxy StringNameProxy) DecodeRune(raw complex128) (StringType.Rune, int, StringType.Unicode) {
	s := proxy.load(raw)
	next := s.Substr(0, 1).StringName()
	return StringType.Rune(pointers.Get(s.Substr(0, s.Length())).Index(0)), 0, StringType.Via(WrapStringName(next))
}
func (proxy StringNameProxy) AppendRune(raw complex128, r StringType.Rune) StringType.Unicode {
	s := proxy.load(raw)
	str := s.Substr(0, s.Length())
	pointers.Set(str, stringAppendRune(pointers.Get(str), rune(r)))
	return StringType.Via(WrapStringName(str.StringName()))
}
func (proxy StringNameProxy) AppendOther(raw complex128, api StringType.API, raw2 complex128) StringType.Unicode {
	s := proxy.load(raw)
	s2 := otherStringName(api, raw2).String()
	sub := s.Substr(0, s.Length())
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(NewString(s2))))
	return StringType.Via(WrapStringName(sub.StringName()))
}
func (proxy StringNameProxy) AppendString(raw complex128, str string) StringType.Unicode {
	s := proxy.load(raw)
	sub := s.Substr(0, s.Length())
	pointers.Set(sub, stringAppend(pointers.Get(sub), pointers.Get(NewString(str))))
	return StringType.Via(WrapStringName(sub.StringName()))
}
func (proxy StringNameProxy) CompareOther(raw complex128, other_api StringType.API, raw2 complex128) int {
	other := otherStringName(other_api, raw2)
	return int(proxy.load(raw).CasecmpTo(other.Substr(0, other.Length())))
}

// stringAppend returns s with other appended, which replaces s.
func stringAppend(s, other gdunsafe.String) gdunsafe.String {
	s.Append(other)
	return s
}

// stringAppendRune returns s with r appended, which replaces s.
func stringAppendRune(s gdunsafe.String, r rune) gdunsafe.String {
	s.AppendRune(r)
	return s
}

// otherString returns the text of another API's state as an engine string.
func otherString(api StringType.API, state complex128) String {
	if proxy, ok := api.(StringProxy); ok {
		return proxy.load(state)
	}
	return NewString(api.String(state))
}

// otherStringName returns the text of another API's state as an engine name.
func otherStringName(api StringType.API, state complex128) StringName {
	if proxy, ok := api.(StringNameProxy); ok {
		return proxy.load(state)
	}
	return NewStringName(api.String(state))
}

// otherNodePath returns the text of another API's state as an engine path.
func otherNodePath(api StringType.API, state complex128) NodePath {
	if proxy, ok := api.(NodePathProxy); ok {
		return proxy.load(state)
	}
	return NewString(api.String(state)).NodePath()
}
