package gd

import (
	"runtime"
	"unsafe"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/jumponly"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/ring"
	"graphics.gd/internal/threadcheck"
)

func callBuiltinMethod[T any](self unsafe.Pointer, method gdextension.MethodForBuiltinType, shape gdextension.Shape, args unsafe.Pointer) T {
	// ring.Main is a main-thread-only batch buffer; a non-main caller (e.g. the
	// dedicated resource-loading thread, via a ResourceFormatLoader callback that
	// performs String operations) must not touch it, or it races the main thread.
	// No ring.Threads.Barrier here either: builtin values are only mutated by
	// synchronous crossings (this path never buffers), so a builtin call has no
	// queued state to observe — and thread-safe singleton bindings construct
	// their String arguments through here, which must keep making progress even
	// while the main thread is parked and the cross-thread ring cannot drain.
	if threadcheck.Main() {
		ring.Main.Flush()
	}
	var result T
	gdcast.To[gdunsafe.DynamicMethod](method).CallShaped(self, gdunsafe.Shape(shape), args, unsafe.Pointer(&result))
	return result
}

// builtin methods that are strictly required for graphics.gd to function.
var builtin struct {
	typeset

	Array struct {
		size           gdextension.MethodForBuiltinType `hash:"3173160232"`
		resize         gdextension.MethodForBuiltinType `hash:"848867239"`
		is_read_only   gdextension.MethodForBuiltinType `hash:"3918633141"`
		make_read_only gdextension.MethodForBuiltinType `hash:"3218959716"`
	}
	Callable struct {
		get_method          gdextension.MethodForBuiltinType `hash:"1825232092"`
		get_bound_arguments gdextension.MethodForBuiltinType `hash:"4144163970"`
		get_argument_count  gdextension.MethodForBuiltinType `hash:"3173160232"`
		bindv               gdextension.MethodForBuiltinType `hash:"3564560322"`
		call_deferred       gdextension.MethodForBuiltinType `hash:"3286317445"`
	}
	Dictionary struct {
		keys           gdextension.MethodForBuiltinType `hash:"4144163970"`
		has            gdextension.MethodForBuiltinType `hash:"3680194679"`
		clear          gdextension.MethodForBuiltinType `hash:"3218959716"`
		sort           gdextension.MethodForBuiltinType `hash:"3218959716"`
		erase          gdextension.MethodForBuiltinType `hash:"1776646889"`
		hash           gdextension.MethodForBuiltinType `hash:"3173160232"`
		size           gdextension.MethodForBuiltinType `hash:"3173160232"`
		is_read_only   gdextension.MethodForBuiltinType `hash:"3918633141"`
		make_read_only gdextension.MethodForBuiltinType `hash:"3218959716"`
	}
	PackedByteArray struct {
		resize    gdextension.MethodForBuiltinType `hash:"848867239"`
		size      gdextension.MethodForBuiltinType `hash:"3173160232"`
		duplicate gdextension.MethodForBuiltinType `hash:"247621236"`
		set       gdextension.MethodForBuiltinType `hash:"3638975848"`
	}
	PackedColorArray struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"1444096570"`
	}
	PackedFloat32Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"1113000516"`
	}
	PackedFloat64Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"1113000516"`
	}
	PackedInt32Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"3638975848"`
	}
	PackedStringArray struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"725585539"`
	}
	PackedVector2Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"635767250"`
	}
	PackedVector3Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"3975343409"`
	}
	PackedVector4Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"1350366223"`
	}
	PackedInt64Array struct {
		resize gdextension.MethodForBuiltinType `hash:"848867239"`
		size   gdextension.MethodForBuiltinType `hash:"3173160232"`
		set    gdextension.MethodForBuiltinType `hash:"3638975848"`
	}
	Signal struct {
		emit            gdextension.MethodForBuiltinType `hash:"3286317445"`
		connect         gdextension.MethodForBuiltinType `hash:"979702392"`
		disconnect      gdextension.MethodForBuiltinType `hash:"3470848906"`
		get_name        gdextension.MethodForBuiltinType `hash:"1825232092"`
		get_connections gdextension.MethodForBuiltinType `hash:"4144163970"`
		get_object      gdextension.MethodForBuiltinType `hash:"4008621732"`
	}
	String struct {
		length     gdextension.MethodForBuiltinType `hash:"3173160232"`
		substr     gdextension.MethodForBuiltinType `hash:"787537301"`
		casecmp_to gdextension.MethodForBuiltinType `hash:"2920860731"`
	}
	StringName struct {
		length     gdextension.MethodForBuiltinType `hash:"3173160232"`
		substr     gdextension.MethodForBuiltinType `hash:"787537301"`
		casecmp_to gdextension.MethodForBuiltinType `hash:"2920860731"`
	}
}

func (a Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Array.size, gdextension.SizeInt|gdextension.SizeArray<<4, nil)
}

func (a Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Array.resize, 0|gdextension.SizeArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a Array) IsReadOnly() bool {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Array.is_read_only, gdextension.SizeBool|gdextension.SizeArray<<4, nil)
}
func (a Array) MakeReadOnly() {
	var ptr = pointers.Get(a)
	callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Array.make_read_only, 0|gdextension.SizeArray<<4, nil)
}

func (c Callable) GetMethod() StringName {
	var ptr = pointers.Get(c)
	return pointers.New[StringName](callBuiltinMethod[gdextension.StringName](unsafe.Pointer(&ptr), builtin.Callable.get_method, gdextension.SizeStringName|gdextension.SizeCallable<<4, nil))
}
func (c Callable) GetBoundArguments() Array {
	var ptr = pointers.Get(c)
	return pointers.New[Array](callBuiltinMethod[gdextension.Array](unsafe.Pointer(&ptr), builtin.Callable.get_bound_arguments, gdextension.SizeArray|gdextension.SizeCallable<<4, nil))
}
func (c Callable) GetArgumentCount() int64 {
	var ptr = pointers.Get(c)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Callable.get_argument_count, gdextension.SizeInt|gdextension.SizeCallable<<4, nil)
}
func (c Callable) Call(args ...Variant) Variant {
	var values = make([]gdunsafe.Variant, len(args))
	for i, arg := range args {
		values[i] = gdunsafe.Variant(pointers.Get(arg))
	}
	if threadcheck.Main() {
		ring.Main.Flush()
	}
	result, _ := gdcast.Callable(pointers.Get(c)).Call(values...)
	return pointers.New[Variant]([3]uint64(result))
}
func (c Callable) CallDeferred() Variant {
	var ptr = gdextension.Callable(pointers.Get(c))
	return pointers.New[Variant]([3]uint64(callBuiltinMethod[gdextension.Variant](unsafe.Pointer(&ptr), builtin.Callable.call_deferred, gdextension.SizeVariant|gdextension.SizeCallable<<4, nil)))
}
func (c Callable) Bind(args ...Variant) Callable {
	var ptr = gdextension.Callable(pointers.Get(c))
	var array = NewArray()
	array.Resize(int64(len(args)))
	for i, arg := range args {
		array.SetIndex(int64(i), arg)
	}
	defer array.Free()
	return pointers.New[Callable]([2]uint64(callBuiltinMethod[gdextension.Callable](unsafe.Pointer(&ptr), builtin.Callable.bindv, gdextension.SizeCallable|gdextension.SizeCallable<<4|gdextension.SizeArray<<8, unsafe.Pointer(&struct {
		gdextension.Array
	}{
		pointers.Get(array),
	}))))
}

func (d Dictionary) Keys() Array {
	var ptr = pointers.Get(d)
	return pointers.New[Array](callBuiltinMethod[gdextension.Array](unsafe.Pointer(&ptr), builtin.Dictionary.keys, gdextension.SizeArray|gdextension.SizeDictionary<<4, nil))
}
func (d Dictionary) Has(key Variant) bool {
	var ptr = pointers.Get(d)
	return callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.has, gdextension.SizeBool|gdextension.SizeDictionary<<4|gdextension.SizeVariant<<8, unsafe.Pointer(&struct {
		gdextension.Variant
	}{
		gdextension.Variant(pointers.Get(key)),
	}))
}
func (d Dictionary) Clear() {
	var ptr = pointers.Get(d)
	callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.clear, 0|gdextension.SizeDictionary<<4, nil)
}
func (d Dictionary) Sort() {
	var ptr = pointers.Get(d)
	callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.sort, 0|gdextension.SizeDictionary<<4, nil)
}
func (d Dictionary) Erase(key Variant) bool {
	var ptr = pointers.Get(d)
	return callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.erase, gdextension.SizeBool|gdextension.SizeDictionary<<4|gdextension.SizeVariant<<8, unsafe.Pointer(&struct {
		gdextension.Variant
	}{
		gdextension.Variant(pointers.Get(key)),
	}))
}
func (d Dictionary) Hash() int64 {
	var ptr = pointers.Get(d)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Dictionary.hash, gdextension.SizeInt|gdextension.SizeDictionary<<4, nil)
}
func (d Dictionary) Size() int64 {
	var ptr = pointers.Get(d)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Dictionary.size, gdextension.SizeInt|gdextension.SizeDictionary<<4, nil)
}
func (d Dictionary) IsReadOnly() bool {
	var ptr = pointers.Get(d)
	return callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.is_read_only, gdextension.SizeBool|gdextension.SizeDictionary<<4, nil)
}
func (d Dictionary) MakeReadOnly() {
	var ptr = pointers.Get(d)
	callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Dictionary.make_read_only, 0|gdextension.SizeDictionary<<4, nil)
}

func (a PackedByteArray) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedByteArray.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedByteArray) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedByteArray.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedByteArray) Duplicate() PackedByteArray {
	var ptr = pointers.Get(a)
	return pointers.New[PackedByteArray](callBuiltinMethod[gdextension.PackedArray[byte]](unsafe.Pointer(&ptr), builtin.PackedByteArray.duplicate, gdextension.SizePackedArray|gdextension.SizePackedArray<<4, nil))
}
func (a PackedColorArray) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedColorArray.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedColorArray) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedColorArray.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedFloat32Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedFloat32Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedFloat32Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedFloat32Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedFloat64Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedFloat64Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedFloat64Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedFloat64Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedInt32Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedInt32Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedInt32Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedInt32Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedStringArray) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedStringArray.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedStringArray) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedStringArray.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedVector2Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector2Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedVector2Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector2Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedVector3Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector3Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedVector3Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector3Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedVector4Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector4Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedVector4Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedVector4Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}
func (a PackedInt64Array) Resize(size Int) Int {
	var ptr = pointers.Get(a)
	defer func() { pointers.Set(a, ptr) }()
	return Int(callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedInt64Array.resize, 0|gdextension.SizePackedArray<<4|gdextension.SizeInt<<8, unsafe.Pointer(&struct {
		Size int64
	}{
		int64(size),
	})))
}
func (a PackedInt64Array) Size() int64 {
	var ptr = pointers.Get(a)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.PackedInt64Array.size, gdextension.SizeInt|gdextension.SizePackedArray<<4, nil)
}

func (s Signal) Emit(args ...Variant) {
	var ptr = gdextension.Signal(pointers.Get(s))
	var converted = make([]gdextension.Variant, len(args))
	for i, arg := range args {
		converted[i] = gdextension.Variant(pointers.Get(arg))
	}
	callBuiltinMethod[struct{}](unsafe.Pointer(&ptr), builtin.Signal.emit, gdextension.SizeSignal<<4|gdextension.ShapeVariants(len(args))<<4, unsafe.Pointer(unsafe.SliceData(converted)))
}

func (s Signal) Connect(callable Callable, flags int64) int64 {
	var ptr = gdextension.Signal(pointers.Get(s))
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.Signal.connect, gdextension.SizeInt|gdextension.SizeSignal<<4|gdextension.SizeCallable<<8|gdextension.SizeInt<<12, unsafe.Pointer(&struct {
		gdextension.Callable
		Flags int64
	}{
		gdextension.Callable(pointers.Get(callable)), flags,
	}))
}
func (s Signal) Disconnect(callable Callable) {
	var ptr = gdextension.Signal(pointers.Get(s))
	callBuiltinMethod[bool](unsafe.Pointer(&ptr), builtin.Signal.disconnect, 0|gdextension.SizeSignal<<4|gdextension.SizeCallable<<8, unsafe.Pointer(&struct {
		gdextension.Callable
	}{
		gdextension.Callable(pointers.Get(callable)),
	}))
}
func (s Signal) GetName() StringName {
	var ptr = gdextension.Signal(pointers.Get(s))
	return pointers.New[StringName](callBuiltinMethod[gdextension.StringName](unsafe.Pointer(&ptr), builtin.Signal.get_name, gdextension.SizeStringName|gdextension.SizeSignal<<4, nil))
}
func (s Signal) GetConnections() Array {
	var ptr = gdextension.Signal(pointers.Get(s))
	return pointers.New[Array](callBuiltinMethod[gdextension.Array](unsafe.Pointer(&ptr), builtin.Signal.get_connections, gdextension.SizeArray|gdextension.SizeSignal<<4, nil))
}
func (s Signal) GetObject() gdreference.Object {
	var ptr = gdextension.Signal(pointers.Get(s))
	return gdreference.OwnObject(callBuiltinMethod[gdextension.Object](unsafe.Pointer(&ptr), builtin.Signal.get_object, gdextension.SizeObject|gdextension.SizeSignal<<4, nil), Free)
}
func (s String) Length() int64 {
	var ptr = pointers.Get(s)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.String.length, gdextension.SizeInt|gdextension.SizeString<<4, nil)
}
func (s String) Substr(begin, end int64) String {
	var ptr = pointers.Get(s)
	return pointers.New[String](callBuiltinMethod[gdextension.String](unsafe.Pointer(&ptr), builtin.String.substr, gdextension.SizeString|gdextension.SizeString<<4|gdextension.SizeInt<<8|gdextension.SizeInt<<12, unsafe.Pointer(&struct {
		Begin int64
		End   int64
	}{
		begin, end,
	})))
}
func (s String) CasecmpTo(other String) int64 {
	var ptr = pointers.Get(s)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.String.casecmp_to, gdextension.SizeInt|gdextension.SizeString<<4|gdextension.SizeString<<8, unsafe.Pointer(&struct {
		Other gdextension.String
	}{
		pointers.Get(other),
	}))
}
func (s StringName) Length() int64 {
	var ptr = pointers.Get(s)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.StringName.length, gdextension.SizeInt|gdextension.SizeStringName<<4, nil)
}
func (s StringName) Substr(begin, end int64) String {
	var ptr = pointers.Get(s)
	return pointers.New[String](callBuiltinMethod[gdextension.String](unsafe.Pointer(&ptr), builtin.StringName.substr, gdextension.SizeString|gdextension.SizeStringName<<4|gdextension.SizeInt<<8|gdextension.SizeInt<<12, unsafe.Pointer(&struct {
		Begin int64
		End   int64
	}{
		begin, end,
	})))
}
func (s StringName) CasecmpTo(other String) int64 {
	var ptr = pointers.Get(s)
	return callBuiltinMethod[int64](unsafe.Pointer(&ptr), builtin.StringName.casecmp_to, gdextension.SizeInt|gdextension.SizeStringName<<4|gdextension.SizeStringName<<8, unsafe.Pointer(&struct {
		Other gdextension.String
	}{
		pointers.Get(other),
	}))
}

var object_methods struct {
	get_class                    gdextension.MethodForClass `hash:"201670096"`
	is_class                     gdextension.MethodForClass `hash:"2619796661"`
	set                          gdextension.MethodForClass `hash:"3776071444"`
	get                          gdextension.MethodForClass `hash:"2760726917"`
	set_indexed                  gdextension.MethodForClass `hash:"3500910842"`
	get_indexed                  gdextension.MethodForClass `hash:"4006125091"`
	get_property_list            gdextension.MethodForClass `hash:"3995934104"`
	get_method_list              gdextension.MethodForClass `hash:"3995934104"`
	property_can_revert          gdextension.MethodForClass `hash:"2619796661"`
	property_get_revert          gdextension.MethodForClass `hash:"2760726917"`
	notification                 gdextension.MethodForClass `hash:"4023243586"`
	to_string                    gdextension.MethodForClass `hash:"2841200299"`
	get_instance_id              gdextension.MethodForClass `hash:"3905245786"`
	set_script                   gdextension.MethodForClass `hash:"1114965689"`
	get_script                   gdextension.MethodForClass `hash:"1214101251"`
	set_meta                     gdextension.MethodForClass `hash:"3776071444"`
	remove_meta                  gdextension.MethodForClass `hash:"3304788590"`
	get_meta                     gdextension.MethodForClass `hash:"3990617847"`
	has_meta                     gdextension.MethodForClass `hash:"2619796661"`
	get_meta_list                gdextension.MethodForClass `hash:"3995934104"`
	add_user_signal              gdextension.MethodForClass `hash:"85656714"`
	has_user_signal              gdextension.MethodForClass `hash:"2619796661"`
	remove_user_signal           gdextension.MethodForClass `hash:"3304788590"`
	emit_signal                  gdextension.MethodForClass `hash:"4047867050"`
	call                         gdextension.MethodForClass `hash:"3400424181"`
	call_deferred                gdextension.MethodForClass `hash:"3400424181"`
	set_deferred                 gdextension.MethodForClass `hash:"3776071444"`
	callv                        gdextension.MethodForClass `hash:"1260104456"`
	has_method                   gdextension.MethodForClass `hash:"2619796661"`
	get_method_argument_count    gdextension.MethodForClass `hash:"2458036349"`
	has_signal                   gdextension.MethodForClass `hash:"2619796661"`
	get_signal_list              gdextension.MethodForClass `hash:"3995934104"`
	get_signal_connection_list   gdextension.MethodForClass `hash:"3147814860"`
	get_incoming_connections     gdextension.MethodForClass `hash:"3995934104"`
	connect                      gdextension.MethodForClass `hash:"1518946055"`
	disconnect                   gdextension.MethodForClass `hash:"1874754934"`
	is_connected                 gdextension.MethodForClass `hash:"768136979"`
	has_connections              gdextension.MethodForClass `hash:"2619796661"`
	set_block_signals            gdextension.MethodForClass `hash:"2586408642"`
	is_blocking_signals          gdextension.MethodForClass `hash:"36873697"`
	notify_property_list_changed gdextension.MethodForClass `hash:"3218959716"`
	set_message_translation      gdextension.MethodForClass `hash:"2586408642"`
	can_translate_messages       gdextension.MethodForClass `hash:"36873697"`
	tr                           gdextension.MethodForClass `hash:"1195764410"`
	tr_n                         gdextension.MethodForClass `hash:"162698058"`
	get_translation_domain       gdextension.MethodForClass `hash:"2002593661"`
	set_translation_domain       gdextension.MethodForClass `hash:"3304788590"`
	is_queued_for_deletion       gdextension.MethodForClass `hash:"36873697"`
	cancel_free                  gdextension.MethodForClass `hash:"3218959716"`
}

var refcounted_methods struct {
	init_ref            gdextension.MethodForClass `hash:"2240911060"`
	reference           gdextension.MethodForClass `hash:"2240911060"`
	unreference         gdextension.MethodForClass `hash:"2240911060"`
	get_reference_count gdextension.MethodForClass `hash:"3905245786"`
}

// Each of the calls below takes raw pointers out of its object and its
// reference-typed arguments and hands them to the engine, which off the main
// thread means recording them in the cross-thread ring. The wrappers those
// pointers came from are dead at that point as far as the collector is
// concerned, and the frees they queue when collected are only ordered behind
// calls that have already been recorded, so each one is held alive across the
// call with [runtime.KeepAlive] — see [gdreference.Object.Anchor].

func ObjectGet(o gdreference.Object, name StringName) Variant {
	var ret = gdcast.To[gdextension.Variant](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.Variant](gdcast.Method(object_methods.get), gdunsafe.Shape(gdextension.SizeVariant|gdextension.SizeStringName<<4), unsafe.Pointer(&struct {
		Name gdextension.StringName
	}{
		pointers.Get(name),
	})))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	return pointers.New[Variant]([3]uint64(ret))
}
func ObjectSet(o gdreference.Object, name StringName, value Variant) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.set), gdunsafe.Shape(0|gdextension.SizeStringName<<4|gdextension.SizeVariant<<8), unsafe.Pointer(&struct {
		Name  gdextension.StringName
		Value gdextension.Variant
	}{
		pointers.Get(name), gdextension.Variant(pointers.Get(value)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	runtime.KeepAlive(value)
}

func ObjectGetMeta(o gdreference.Object, name StringName) Variant {
	// get_meta takes a default too, returned when there is no such entry:
	// left out, the engine read whatever followed the name as a Variant
	// and crashed on a name it did not have. A zero Variant is null.
	var ret = gdcast.To[gdextension.Variant](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.Variant](gdcast.Method(object_methods.get_meta), gdunsafe.Shape(gdextension.SizeVariant|gdextension.SizeStringName<<4|gdextension.SizeVariant<<8), unsafe.Pointer(&struct {
		Name    gdextension.StringName
		Default gdextension.Variant
	}{
		pointers.Get(name), gdextension.Variant{},
	})))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	return pointers.New[Variant]([3]uint64(ret))
}
func ObjectSetMeta(o gdreference.Object, name StringName, value Variant) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.set_meta), gdunsafe.Shape(0|gdextension.SizeStringName<<4|gdextension.SizeVariant<<8), unsafe.Pointer(&struct {
		Name  gdextension.StringName
		Value gdextension.Variant
	}{
		pointers.Get(name), gdextension.Variant(pointers.Get(value)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	runtime.KeepAlive(value)
}

func ObjectHasMeta(o gdreference.Object, name StringName) bool {
	var ret = gdcast.Object(gdreference.GetObject(o)).CallShaped[bool](gdcast.Method(object_methods.has_meta), gdunsafe.Shape(gdextension.SizeBool|gdextension.SizeStringName<<4), unsafe.Pointer(&struct {
		Name gdextension.StringName
	}{
		pointers.Get(name),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	return ret
}

func ObjectHasMethod(o gdreference.Object, name StringName) bool {
	var ret = gdcast.Object(gdreference.GetObject(o)).CallShaped[bool](gdcast.Method(object_methods.has_method), gdunsafe.Shape(gdextension.SizeBool|gdextension.SizeStringName<<4), unsafe.Pointer(&struct {
		Name gdextension.StringName
	}{
		pointers.Get(name),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(name)
	return ret
}
func ObjectCall(o gdreference.Object, method StringName, args ...Variant) (Variant, error) {
	if threadcheck.Main() {
		ring.Main.Flush()
	} else if !threadcheck.Engine() {
		// user goroutine: run the whole call on the main thread, in queue
		// order behind this goroutine's buffered calls. A script method is
		// arbitrary user code (it can touch the scene tree), and Godot's node
		// thread guards are compiled out of release builds, so it must not
		// execute on a user thread. The raw result crosses back and is
		// tracked here on the calling goroutine: a variant tracked inside the
		// drain would be a main-thread frame temporary, freed by the
		// end-of-frame cycle while this goroutine still holds it.
		var raw gdextension.Variant
		var err error
		ring.Threads.Run(func() {
			ring.Main.Flush()
			raw, err = objectCallRaw(o, method, args)
		})
		return pointers.New[Variant]([3]uint64(raw)), err
	}
	raw, err := objectCallRaw(o, method, args)
	return pointers.New[Variant]([3]uint64(raw)), err
}

// objectCallRaw performs the engine crossings of [ObjectCall] on the calling
// thread, returning the result as an untracked raw variant so that a
// cross-thread caller can track it on its own goroutine.
func objectCallRaw(o gdreference.Object, method StringName, args []Variant) (gdextension.Variant, error) {
	self := gdreference.GetObject(o)
	name := pointers.Get(method)
	var converted []gdextension.Variant
	for _, arg := range args {
		converted = append(converted, gdextension.Variant(pointers.Get(arg)))
	}
	if gdcast.Object(self).HasScriptMethod(gdcast.StringName(name)) {
		result, err := gdcast.Object(self).CallScriptMethod(gdcast.StringName(name), gdcast.Variants(converted)...)
		runtime.KeepAlive(o.Anchor())
		runtime.KeepAlive(method)
		runtime.KeepAlive(args)
		return gdextension.Variant(result), gdcast.ErrorWord(err).Err()
	}
	// the call goes through a variant of the object, which is freed as soon
	// as the call returns: it holds a reference to a RefCounted object, which
	// a frame temporary would keep for a frame or two after the call.
	vo := NewVariant(o)
	result, err := gdunsafe.Variant(pointers.Get(vo)).Call(gdcast.StringName(name), gdcast.Variants(converted)...)
	vo.Free()
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(method)
	runtime.KeepAlive(args)
	return gdextension.Variant(result), gdcast.ErrorWord(err).Err()
}

func ObjectCanTranslateMessages(o gdreference.Object) bool {
	var ret = jumponly.Call[bool](gdcast.Object(gdreference.GetObject(o)), gdcast.Method(object_methods.can_translate_messages), gdunsafe.Shape(gdextension.SizeBool), nil)
	runtime.KeepAlive(o.Anchor())
	return ret
}
func ObjectGetScript(o gdreference.Object) Variant {
	var ret = gdcast.To[gdextension.Variant](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.Variant](gdcast.Method(object_methods.get_script), gdunsafe.Shape(gdextension.SizeVariant), nil))
	runtime.KeepAlive(o.Anchor())
	return pointers.New[Variant]([3]uint64(ret))
}
func ObjectNotifyPropertyListChanged(o gdreference.Object) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.notify_property_list_changed), gdunsafe.Shape(0), nil)
	runtime.KeepAlive(o.Anchor())
}
func ObjectSetBlockSignals(o gdreference.Object, blocking bool) {
	jumponly.Call[struct{}](gdcast.Object(gdreference.GetObject(o)), gdcast.Method(object_methods.set_block_signals), gdunsafe.Shape(0|gdextension.SizeBool<<4), unsafe.Pointer(&struct {
		Blocking bool
	}{
		blocking,
	}))
	runtime.KeepAlive(o.Anchor())
}
func ObjectSetScript(o gdreference.Object, script Variant) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.set_script), gdunsafe.Shape(0|gdextension.SizeVariant<<4), unsafe.Pointer(&struct {
		Script gdextension.Variant
	}{
		gdextension.Variant(pointers.Get(script)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(script)
}
func ObjectToString(o gdreference.Object) String {
	var ret = gdcast.To[gdextension.String](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.String](gdcast.Method(object_methods.to_string), gdunsafe.Shape(gdextension.SizeString), nil))
	runtime.KeepAlive(o.Anchor())
	return pointers.New[String](ret)
}
func ObjectTr(o gdreference.Object, message StringName, context StringName) String {
	var ret = gdcast.To[gdextension.String](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.String](gdcast.Method(object_methods.tr), gdunsafe.Shape(gdextension.SizeString|gdextension.SizeStringName<<4|gdextension.SizeStringName<<8), unsafe.Pointer(&struct {
		Message gdextension.StringName
		Context gdextension.StringName
	}{
		pointers.Get(message), pointers.Get(context),
	})))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(message)
	runtime.KeepAlive(context)
	return pointers.New[String](ret)
}
func ObjectTrN(o gdreference.Object, message StringName, plural StringName, n int64, context StringName) String {
	var ret = gdcast.To[gdextension.String](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.String](gdcast.Method(object_methods.tr_n), gdunsafe.Shape(gdextension.SizeString|gdextension.SizeStringName<<4|gdextension.SizeStringName<<8|gdextension.SizeInt<<12|gdextension.SizeStringName<<16), unsafe.Pointer(&struct {
		Message gdextension.StringName
		Plural  gdextension.StringName
		N       int64
		Context gdextension.StringName
	}{
		pointers.Get(message), pointers.Get(plural), n, pointers.Get(context),
	})))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(message)
	runtime.KeepAlive(plural)
	runtime.KeepAlive(context)
	return pointers.New[String](ret)
}
func ObjectSetMessageTranslation(o gdreference.Object, enable bool) {
	jumponly.Call[struct{}](gdcast.Object(gdreference.GetObject(o)), gdcast.Method(object_methods.set_message_translation), gdunsafe.Shape(0|gdextension.SizeBool<<4), unsafe.Pointer(&struct {
		Enable bool
	}{
		enable,
	}))
	runtime.KeepAlive(o.Anchor())
}
func ObjectIsBlockingSignals(o gdreference.Object) bool {
	var ret = jumponly.Call[bool](gdcast.Object(gdreference.GetObject(o)), gdcast.Method(object_methods.is_blocking_signals), gdunsafe.Shape(gdextension.SizeBool), nil)
	runtime.KeepAlive(o.Anchor())
	return ret
}
func ObjectGetClass(o gdreference.Object) String {
	var ret = gdcast.To[gdextension.String](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.String](gdcast.Method(object_methods.get_class), gdunsafe.Shape(gdextension.SizeString), nil))
	runtime.KeepAlive(o.Anchor())
	return pointers.New[String](ret)
}
func ObjectConnect(o gdreference.Object, signal StringName, callable Callable, flags int64) int64 {
	var ret = gdcast.Object(gdreference.GetObject(o)).CallShaped[int64](gdcast.Method(object_methods.connect), gdunsafe.Shape(gdextension.SizeInt|gdextension.SizeStringName<<4|gdextension.SizeCallable<<8|gdextension.SizeInt<<12), unsafe.Pointer(&struct {
		Signal   gdextension.StringName
		Callable gdextension.Callable
		Flags    int64
	}{
		pointers.Get(signal), gdextension.Callable(pointers.Get(callable)), flags,
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(signal)
	runtime.KeepAlive(callable)
	return ret
}
func ObjectIsConnected(o gdreference.Object, signal StringName, callable Callable) bool {
	var ret = gdcast.Object(gdreference.GetObject(o)).CallShaped[bool](gdcast.Method(object_methods.is_connected), gdunsafe.Shape(gdextension.SizeBool|gdextension.SizeStringName<<4|gdextension.SizeCallable<<8), unsafe.Pointer(&struct {
		Signal   gdextension.StringName
		Callable gdextension.Callable
	}{
		pointers.Get(signal), gdextension.Callable(pointers.Get(callable)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(signal)
	runtime.KeepAlive(callable)
	return ret
}
func ObjectDisconnect(o gdreference.Object, signal StringName, callable Callable) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.disconnect), gdunsafe.Shape(0|gdextension.SizeStringName<<4|gdextension.SizeCallable<<8), unsafe.Pointer(&struct {
		Signal   gdextension.StringName
		Callable gdextension.Callable
	}{
		pointers.Get(signal), gdextension.Callable(pointers.Get(callable)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(signal)
	runtime.KeepAlive(callable)
}
func ObjectIsQueuedForDeletion(o gdreference.Object) bool {
	var ret = jumponly.Call[bool](gdcast.Object(gdreference.GetObject(o)), gdcast.Method(object_methods.is_queued_for_deletion), gdunsafe.Shape(gdextension.SizeBool), nil)
	runtime.KeepAlive(o.Anchor())
	return ret
}
func ObjectNotification(o gdreference.Object, what Int, reversed bool) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.notification), gdunsafe.Shape(0|gdextension.SizeInt<<4|gdextension.SizeBool<<8), unsafe.Pointer(&struct {
		What     int64
		Reversed bool
	}{
		int64(what), reversed,
	}))
	runtime.KeepAlive(o.Anchor())
}
func ObjectGetPropertyList(o gdreference.Object) Array {
	var ret = gdcast.To[gdextension.Array](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.Array](gdcast.Method(object_methods.get_property_list), gdunsafe.Shape(gdextension.SizeArray), nil))
	runtime.KeepAlive(o.Anchor())
	return pointers.New[Array](ret)
}

func ObjectSetIndex(o gdreference.Object, i int, v Variant) {
	gdcast.Object(gdreference.GetObject(o)).CallShaped[struct{}](gdcast.Method(object_methods.set_indexed), gdunsafe.Shape(0|gdextension.SizeInt<<4|gdextension.SizeVariant<<8), unsafe.Pointer(&struct {
		Index   int64
		Element gdextension.Variant
	}{
		int64(i), gdextension.Variant(pointers.Get(v)),
	}))
	runtime.KeepAlive(o.Anchor())
	runtime.KeepAlive(v)
}

func ObjectGetIndex(o gdreference.Object, i int) Variant {
	var ret = gdcast.To[gdextension.Variant](gdcast.Object(gdreference.GetObject(o)).CallShaped[gdunsafe.Variant](gdcast.Method(object_methods.get_indexed), gdunsafe.Shape(gdextension.SizeVariant|gdextension.SizeInt<<4), unsafe.Pointer(&struct {
		Index int64
	}{
		int64(i),
	})))
	runtime.KeepAlive(o.Anchor())
	return pointers.New[Variant]([3]uint64(ret))
}

func (rc RefCounted) Reference() {
	gdcast.Object(ObjectChecked(rc.AsObject())).CallShaped[struct{}](gdcast.Method(refcounted_methods.reference), gdunsafe.Shape(0), nil)
	runtime.KeepAlive(rc.AsObject()[0].Anchor())
}
func (rc RefCounted) Unreference() bool {
	raw := ObjectChecked(rc.AsObject())
	if raw == 0 {
		return false
	}
	var ret = gdcast.Object(raw).CallShaped[bool](gdcast.Method(refcounted_methods.unreference), gdunsafe.Shape(gdextension.SizeBool), nil)
	runtime.KeepAlive(rc.AsObject()[0].Anchor())
	return ret
}
func (rc RefCounted) InitRef() bool {
	var ret = gdcast.Object(ObjectChecked(rc.AsObject())).CallShaped[bool](gdcast.Method(refcounted_methods.init_ref), gdunsafe.Shape(gdextension.SizeBool), nil)
	runtime.KeepAlive(rc.AsObject()[0].Anchor())
	return ret
}

func (rc RefCounted) GetReferenceCount() int {
	var ret = gdcast.Object(ObjectChecked(rc.AsObject())).CallShaped[int64](gdcast.Method(refcounted_methods.get_reference_count), gdunsafe.Shape(gdextension.SizeInt), nil)
	runtime.KeepAlive(rc.AsObject()[0].Anchor())
	return int(ret)
}
