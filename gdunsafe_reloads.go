//go:build reloads && cgo && !wasm && !cpp

package gdunsafe

// The reloading host (see graphics.gd/startup) runs the program again as a
// WebAssembly guest, which imports gd.h (see gdunsafe_wasip1.go, where what
// is passed how is described). This is gd.h for such a guest: each function
// takes what the guest passed and calls the engine with it.

import "unsafe"

// What follows is graphics.gd/startup's, which links to it: nothing else
// has a guest.

// guestImport is one of gd.h's functions as a WebAssembly guest imports it.
type guestImport struct {
	// params and results have a letter for each WebAssembly value the
	// function takes and returns: i for an i32, I for an i64.
	params, results string

	call func(m wireMemory, s []uint64)
}

// guestImportsAll calls yield for each of gd.h's functions (see
// guestImports), with its name, its params and results (a letter for each
// WebAssembly value: i for an i32, I for an i64) and a function that calls
// it for a guest whose memory starts at memory, which must stay where it is
// for as long as the guest runs. The stack holds the arguments, and the
// result afterwards.
func guestImportsAll(yield func(name, params, results string, call func(memory unsafe.Pointer, stack []uint64))) {
	for name, fn := range guestImports {
		yield(name, fn.params, fn.results, func(memory unsafe.Pointer, stack []uint64) {
			fn.call(wireMemory{memory}, stack)
		})
	}
}

// wireMemory is where a guest's memory starts.
type wireMemory struct{ base unsafe.Pointer }

// at returns the address in this program of an address in the guest.
func (m wireMemory) at(addr uint64) unsafe.Pointer {
	if uint32(addr) == 0 {
		return nil
	}
	return unsafe.Add(m.base, uint32(addr))
}

func wireBool(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// guestVariants returns where the engine has the arguments of a call, and
// how many there are, to pass them on to a guest.
func guestVariants(args Variants) (first uint64, count int) { return uint64(args.first), args.count }

// guestPropertyList returns the property list that a guest returned.
func guestPropertyList(raw uint64) PropertyList { return PropertyList{raw: word(raw)} }

// guestMethodList returns the method list that a guest returned.
func guestMethodList(raw uint64) MethodList { return MethodList{raw: word(raw)} }

// guestPropertyListWord returns a property list as a guest is passed it.
func guestPropertyListWord(list PropertyList) uint64 { return uint64(list.raw) }

// guestImports is gd.h for a guest, by the name of each function.
var guestImports = map[string]guestImport{
	// The engine's memory is this program's.
	"gd_memory_load_u8":  {"I", "i", func(m wireMemory, s []uint64) { s[0] = uint64(*(*uint8)(addr(Pointer(s[0])))) }},
	"gd_memory_load_u64": {"I", "I", func(m wireMemory, s []uint64) { s[0] = *(*uint64)(addr(Pointer(s[0]))) }},
	"gd_memory_load_u64_at": {"II", "I", func(m wireMemory, s []uint64) {
		s[0] = *(*uint64)(addr(*(*Pointer)(addr(Pointer(s[0]) + Pointer(s[1])*8))))
	}},
	"gd_memory_store_u8":  {"Ii", "", func(m wireMemory, s []uint64) { *(*uint8)(addr(Pointer(s[0]))) = uint8(s[1]) }},
	"gd_memory_store_u64": {"II", "", func(m wireMemory, s []uint64) { *(*uint64)(addr(Pointer(s[0]))) = s[1] }},

	"gd_version_major":     {"", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_version_major())) }},
	"gd_version_minor":     {"", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_version_minor())) }},
	"gd_version_patch":     {"", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_version_patch())) }},
	"gd_version_hex":       {"", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_version_hex())) }},
	"gd_version_timestamp": {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_version_timestamp()) }},
	"gd_version_string":    {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_version_string()) }},
	"gd_version_status":    {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_version_status()) }},
	"gd_version_build":     {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_version_build()) }},
	"gd_version_hash":      {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_version_hash()) }},
	"gd_library_location":  {"", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_library_location()) }},
	"gd_thread_is_main":    {"", "i", func(m wireMemory, s []uint64) { s[0] = uint64(wireBool(gd_thread_is_main())) }},
	"gd_log": {"iiIiIiIiIii", "", func(m wireMemory, s []uint64) {
		gd_log(uint32(s[0]), unsafe.String((*byte)(m.at(s[1])), int(s[2])), unsafe.String((*byte)(m.at(s[3])), int(s[4])), unsafe.String((*byte)(m.at(s[5])), int(s[6])), unsafe.String((*byte)(m.at(s[7])), int(s[8])), int32(uint32(s[9])), uint32(s[10]) != 0)
	}},
	"gd_memory_alloc": {"Ii", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_memory_alloc(int64(s[0]), uint32(s[1]) != 0)) }},
	"gd_memory_resize": {"IIi", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_memory_resize(MutablePointer(s[0]), int64(s[1]), uint32(s[2]) != 0))
	}},
	"gd_memory_free":   {"Ii", "", func(m wireMemory, s []uint64) { gd_memory_free(MutablePointer(s[0]), uint32(s[1]) != 0) }},
	"gd_memory_clear":  {"II", "", func(m wireMemory, s []uint64) { gd_memory_clear(MutablePointer(s[0]), int64(s[1])) }},
	"gd_memory_sizeof": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_memory_sizeof(word(s[0]))) }},
	"gd_string_decode": {"iiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_string_decode(uint32(s[0]), m.at(s[1]), int(int64(s[2]))))
	}},
	"gd_string_encode": {"iIiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_string_encode(uint32(s[0]), word(s[1]), m.at(s[2]), int(int64(s[3]))))
	}},
	"gd_string_intern": {"iiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_string_intern(uint32(s[0]), m.at(s[1]), int(int64(s[2]))))
	}},
	"gd_string_at":          {"II", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_string_at(word(s[0]), int64(s[1])))) }},
	"gd_string_data":        {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_string_data(word(s[0]))) }},
	"gd_string_edit":        {"iI", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_string_edit((*word)(m.at(s[0])), int64(s[1]))) }},
	"gd_string_resize":      {"II", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_string_resize(word(s[0]), int64(s[1]))) }},
	"gd_string_append":      {"II", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_string_append(word(s[0]), word(s[1]))) }},
	"gd_string_append_rune": {"Ii", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_string_append_rune(word(s[0]), rune(uint32(s[1])))) }},
	"gd_variant_nil":        {"i", "", func(m wireMemory, s []uint64) { gd_variant_nil((*Variant)(m.at(s[0]))) }},
	"gd_variant_type":       {"i", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_variant_type(*(*Variant)(m.at(s[0]))))) }},
	"gd_variant_copy": {"iii", "", func(m wireMemory, s []uint64) {
		gd_variant_copy(*(*Variant)(m.at(s[0])), uint32(s[1]) != 0, (*Variant)(m.at(s[2])))
	}},
	"gd_variant_free":      {"i", "", func(m wireMemory, s []uint64) { gd_variant_free(*(*Variant)(m.at(s[0]))) }},
	"gd_variant_from":      {"iii", "", func(m wireMemory, s []uint64) { gd_variant_from(uint32(s[0]), m.at(s[1]), (*Variant)(m.at(s[2]))) }},
	"gd_variant_into":      {"iii", "", func(m wireMemory, s []uint64) { gd_variant_into(uint32(s[0]), *(*Variant)(m.at(s[1])), m.at(s[2])) }},
	"gd_variant_data":      {"ii", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_variant_data(uint32(s[0]), *(*Variant)(m.at(s[1])))) }},
	"gd_variant_object_id": {"i", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_variant_object_id(*(*Variant)(m.at(s[0])))) }},
	"gd_variant_bool":      {"i", "i", func(m wireMemory, s []uint64) { s[0] = uint64(wireBool(gd_variant_bool(*(*Variant)(m.at(s[0]))))) }},
	"gd_variant_text":      {"i", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_variant_text(*(*Variant)(m.at(s[0])))) }},
	"gd_variant_hash":      {"iI", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_variant_hash(*(*Variant)(m.at(s[0])), int64(s[1]))) }},
	"gd_variant_call": {"iIiIii", "", func(m wireMemory, s []uint64) {
		gd_variant_call(*(*Variant)(m.at(s[0])), word(s[1]), unsafe.Slice((*Variant)(m.at(s[2])), int(s[3])), (*Variant)(m.at(s[4])), (*Error)(m.at(s[5])))
	}},
	"gd_variant_evaluate": {"iiii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_evaluate(uint32(s[0]), *(*Variant)(m.at(s[1])), *(*Variant)(m.at(s[2])), (*Variant)(m.at(s[3])))))
	}},
	"gd_variant_has_method": {"iI", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_has_method(*(*Variant)(m.at(s[0])), word(s[1]))))
	}},
	"gd_variant_hash_compare": {"ii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_hash_compare(*(*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])))))
	}},
	"gd_variant_get": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_get(*(*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), (*Variant)(m.at(s[2])))))
	}},
	"gd_variant_set": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_set((*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), *(*Variant)(m.at(s[2])))))
	}},
	"gd_variant_get_named": {"iIi", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_get_named(*(*Variant)(m.at(s[0])), word(s[1]), (*Variant)(m.at(s[2])))))
	}},
	"gd_variant_set_named": {"iIi", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_set_named((*Variant)(m.at(s[0])), word(s[1]), *(*Variant)(m.at(s[2])))))
	}},
	"gd_variant_get_keyed": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_get_keyed(*(*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), (*Variant)(m.at(s[2])))))
	}},
	"gd_variant_set_keyed": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_set_keyed((*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), *(*Variant)(m.at(s[2])))))
	}},
	"gd_variant_has_key": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_has_key(*(*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), (*bool)(m.at(s[2])))))
	}},
	"gd_variant_get_indexed": {"iIii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_get_indexed(*(*Variant)(m.at(s[0])), int64(s[1]), (*Variant)(m.at(s[2])), (*bool)(m.at(s[3])))))
	}},
	"gd_variant_set_indexed": {"iIii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_set_indexed((*Variant)(m.at(s[0])), int64(s[1]), *(*Variant)(m.at(s[2])), (*bool)(m.at(s[3])))))
	}},
	"gd_variant_iter_init": {"ii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_iter_init(*(*Variant)(m.at(s[0])), (*Variant)(m.at(s[1])))))
	}},
	"gd_variant_iter_next": {"ii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_iter_next(*(*Variant)(m.at(s[0])), (*Variant)(m.at(s[1])))))
	}},
	"gd_variant_iter_get": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_variant_iter_get(*(*Variant)(m.at(s[0])), *(*Variant)(m.at(s[1])), (*Variant)(m.at(s[2])))))
	}},
	"gd_type_name": {"i", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_type_name(uint32(s[0]))) }},
	"gd_type_find": {"I", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_type_find(word(s[0])))) }},
	"gd_type_convertible": {"iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_type_convertible(uint32(s[0]), uint32(s[1]), uint32(s[2]) != 0)))
	}},
	"gd_type_has_member": {"iI", "i", func(m wireMemory, s []uint64) { s[0] = uint64(wireBool(gd_type_has_member(uint32(s[0]), word(s[1])))) }},
	"gd_type_constant":   {"iIi", "", func(m wireMemory, s []uint64) { gd_type_constant(uint32(s[0]), word(s[1]), (*Variant)(m.at(s[2]))) }},
	"gd_type_construct": {"iiIii", "", func(m wireMemory, s []uint64) {
		gd_type_construct(uint32(s[0]), unsafe.Slice((*Variant)(m.at(s[1])), int(s[2])), (*Variant)(m.at(s[3])), (*Error)(m.at(s[4])))
	}},
	"gd_type_call": {"iIiIii", "", func(m wireMemory, s []uint64) {
		gd_type_call(uint32(s[0]), word(s[1]), unsafe.Slice((*Variant)(m.at(s[2])), int(s[3])), (*Variant)(m.at(s[4])), (*Error)(m.at(s[5])))
	}},
	"gd_builtin_constructor_find": {"iI", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_builtin_constructor_find(uint32(s[0]), int64(s[1]))) }},
	"gd_builtin_method_find": {"iII", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_builtin_method_find(uint32(s[0]), word(s[1]), int64(s[2])))
	}},
	"gd_builtin_operator_find": {"iii", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_builtin_operator_find(uint32(s[0]), uint32(s[1]), uint32(s[2])))
	}},
	"gd_builtin_getter_find": {"iI", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_builtin_getter_find(uint32(s[0]), word(s[1]))) }},
	"gd_builtin_setter_find": {"iI", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_builtin_setter_find(uint32(s[0]), word(s[1]))) }},
	"gd_utility_find":        {"II", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_utility_find(word(s[0]), int64(s[1]))) }},
	"gd_builtin_construct":   {"IIii", "", func(m wireMemory, s []uint64) { gd_builtin_construct(word(s[0]), Shape(s[1]), m.at(s[2]), m.at(s[3])) }},
	"gd_builtin_call": {"IiIii", "", func(m wireMemory, s []uint64) {
		gd_builtin_call(word(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3]), m.at(s[4]))
	}},
	"gd_builtin_operate": {"IIii", "", func(m wireMemory, s []uint64) { gd_builtin_operate(word(s[0]), Shape(s[1]), m.at(s[2]), m.at(s[3])) }},
	"gd_builtin_get":     {"IiIi", "", func(m wireMemory, s []uint64) { gd_builtin_get(word(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3])) }},
	"gd_builtin_set":     {"IiIi", "", func(m wireMemory, s []uint64) { gd_builtin_set(word(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3])) }},
	"gd_builtin_get_indexed": {"iiIIi", "", func(m wireMemory, s []uint64) {
		gd_builtin_get_indexed(uint32(s[0]), m.at(s[1]), int64(s[2]), Shape(s[3]), m.at(s[4]))
	}},
	"gd_builtin_set_indexed": {"iiIIi", "", func(m wireMemory, s []uint64) {
		gd_builtin_set_indexed(uint32(s[0]), m.at(s[1]), int64(s[2]), Shape(s[3]), m.at(s[4]))
	}},
	"gd_builtin_get_keyed": {"iiIii", "", func(m wireMemory, s []uint64) {
		gd_builtin_get_keyed(uint32(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3]), m.at(s[4]))
	}},
	"gd_builtin_set_keyed": {"iiIi", "", func(m wireMemory, s []uint64) {
		gd_builtin_set_keyed(uint32(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3]))
	}},
	"gd_builtin_has_key": {"iiIi", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_builtin_has_key(uint32(s[0]), m.at(s[1]), Shape(s[2]), m.at(s[3]))))
	}},
	"gd_builtin_free": {"ii", "", func(m wireMemory, s []uint64) { gd_builtin_free(uint32(s[0]), m.at(s[1])) }},
	"gd_utility_call": {"IIii", "", func(m wireMemory, s []uint64) { gd_utility_call(word(s[0]), Shape(s[1]), m.at(s[2]), m.at(s[3])) }},
	"gd_array_get":    {"IIi", "", func(m wireMemory, s []uint64) { gd_array_get(word(s[0]), int64(s[1]), (*Variant)(m.at(s[2]))) }},
	"gd_array_set":    {"IIi", "", func(m wireMemory, s []uint64) { gd_array_set(word(s[0]), int64(s[1]), *(*Variant)(m.at(s[2]))) }},
	"gd_array_ref":    {"iI", "", func(m wireMemory, s []uint64) { gd_array_ref((*word)(m.at(s[0])), word(s[1])) }},
	"gd_array_set_typed": {"IiIi", "", func(m wireMemory, s []uint64) {
		gd_array_set_typed(word(s[0]), uint32(s[1]), word(s[2]), *(*Variant)(m.at(s[3])))
	}},
	"gd_dictionary_get": {"Iii", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_dictionary_get(word(s[0]), *(*Variant)(m.at(s[1])), (*Variant)(m.at(s[2])))))
	}},
	"gd_dictionary_set": {"Iii", "", func(m wireMemory, s []uint64) {
		gd_dictionary_set(word(s[0]), *(*Variant)(m.at(s[1])), *(*Variant)(m.at(s[2])))
	}},
	"gd_dictionary_set_typed": {"IiIiiIi", "", func(m wireMemory, s []uint64) {
		gd_dictionary_set_typed(word(s[0]), uint32(s[1]), word(s[2]), *(*Variant)(m.at(s[3])), uint32(s[4]), word(s[5]), *(*Variant)(m.at(s[6])))
	}},
	"gd_packed_array_data": {"iiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_packed_array_data(uint32(s[0]), *(*packed)(m.at(s[1])), int64(s[2])))
	}},
	"gd_packed_array_edit": {"iiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_packed_array_edit(uint32(s[0]), (*packed)(m.at(s[1])), int64(s[2])))
	}},
	"gd_class_find":       {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_class_find(word(s[0]))) }},
	"gd_method_find":      {"III", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_method_find(word(s[0]), word(s[1]), int64(s[2]))) }},
	"gd_object_new":       {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_new(word(s[0]))) }},
	"gd_object_free":      {"I", "", func(m wireMemory, s []uint64) { gd_object_free(word(s[0])) }},
	"gd_object_class":     {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_class(word(s[0]))) }},
	"gd_object_cast":      {"II", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_cast(word(s[0]), word(s[1]))) }},
	"gd_object_id":        {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_id(word(s[0]))) }},
	"gd_object_from_id":   {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_from_id(s[0])) }},
	"gd_object_singleton": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_singleton(word(s[0]))) }},
	"gd_method_send":      {"IIIi", "", func(m wireMemory, s []uint64) { gd_method_send(word(s[0]), word(s[1]), Shape(s[2]), m.at(s[3])) }},
	"gd_method_call": {"IIIii", "", func(m wireMemory, s []uint64) {
		gd_method_call(word(s[0]), word(s[1]), Shape(s[2]), m.at(s[3]), m.at(s[4]))
	}},
	"gd_method_call_now": {"IIIii", "", func(m wireMemory, s []uint64) {
		gd_method_call_now(word(s[0]), word(s[1]), Shape(s[2]), m.at(s[3]), m.at(s[4]))
	}},
	"gd_object_call": {"IIiIii", "", func(m wireMemory, s []uint64) {
		gd_object_call(word(s[0]), word(s[1]), unsafe.Slice((*Variant)(m.at(s[2])), int(s[3])), (*Variant)(m.at(s[4])), (*Error)(m.at(s[5])))
	}},
	"gd_ref_get":           {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_ref_get(Pointer(s[0]))) }},
	"gd_ref_set":           {"II", "", func(m wireMemory, s []uint64) { gd_ref_set(MutablePointer(s[0]), word(s[1])) }},
	"gd_callable_new":      {"IIi", "", func(m wireMemory, s []uint64) { gd_callable_new(word(s[0]), s[1], (*Callable)(m.at(s[2]))) }},
	"gd_callable_get_id":   {"i", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_callable_get_id(*(*[2]uint64)(m.at(s[0])))) }},
	"gd_property_list_new": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_property_list_new(int64(s[0]))) }},
	"gd_property_list_push": {"IiIIiIii", "", func(m wireMemory, s []uint64) {
		gd_property_list_push(word(s[0]), uint32(s[1]), word(s[2]), word(s[3]), uint32(s[4]), word(s[5]), uint32(s[6]), uint32(s[7]))
	}},
	"gd_property_list_free":        {"I", "", func(m wireMemory, s []uint64) { gd_property_list_free(word(s[0])) }},
	"gd_property_info_type":        {"I", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_property_info_type(word(s[0])))) }},
	"gd_property_info_name":        {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_property_info_name(word(s[0]))) }},
	"gd_property_info_class_name":  {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_property_info_class_name(word(s[0]))) }},
	"gd_property_info_hint":        {"I", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_property_info_hint(word(s[0])))) }},
	"gd_property_info_hint_string": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_property_info_hint_string(word(s[0]))) }},
	"gd_property_info_usage":       {"I", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_property_info_usage(word(s[0])))) }},
	"gd_property_info_set": {"IiIIiIi", "", func(m wireMemory, s []uint64) {
		gd_property_info_set(word(s[0]), uint32(s[1]), word(s[2]), word(s[3]), uint32(s[4]), word(s[5]), uint32(s[6]))
	}},
	"gd_method_list_new": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_method_list_new(int64(s[0]))) }},
	"gd_method_list_push": {"IIIiIIII", "", func(m wireMemory, s []uint64) {
		gd_method_list_push(word(s[0]), word(s[1]), word(s[2]), uint32(s[3]), word(s[4]), word(s[5]), int64(s[6]), Pointer(s[7]))
	}},
	"gd_method_list_free": {"I", "", func(m wireMemory, s []uint64) { gd_method_list_free(word(s[0])) }},
	"gd_class_register": {"IIIiiiiI", "", func(m wireMemory, s []uint64) {
		gd_class_register(word(s[0]), word(s[1]), word(s[2]), uint32(s[3]) != 0, uint32(s[4]) != 0, uint32(s[5]) != 0, uint32(s[6]) != 0, word(s[7]))
	}},
	"gd_class_unregister":       {"I", "", func(m wireMemory, s []uint64) { gd_class_unregister(word(s[0])) }},
	"gd_class_register_methods": {"II", "", func(m wireMemory, s []uint64) { gd_class_register_methods(word(s[0]), word(s[1])) }},
	"gd_class_register_virtual": {"IIiII", "", func(m wireMemory, s []uint64) {
		gd_class_register_virtual(word(s[0]), word(s[1]), uint32(s[2]), word(s[3]), word(s[4]))
	}},
	"gd_class_register_constant": {"IIIIi", "", func(m wireMemory, s []uint64) {
		gd_class_register_constant(word(s[0]), word(s[1]), word(s[2]), int64(s[3]), uint32(s[4]) != 0)
	}},
	"gd_class_register_property": {"IIII", "", func(m wireMemory, s []uint64) {
		gd_class_register_property(word(s[0]), word(s[1]), word(s[2]), word(s[3]))
	}},
	"gd_class_register_property_indexed": {"IIIII", "", func(m wireMemory, s []uint64) {
		gd_class_register_property_indexed(word(s[0]), word(s[1]), word(s[2]), word(s[3]), int64(s[4]))
	}},
	"gd_class_register_property_group": {"III", "", func(m wireMemory, s []uint64) { gd_class_register_property_group(word(s[0]), word(s[1]), word(s[2])) }},
	"gd_class_register_property_subgroup": {"III", "", func(m wireMemory, s []uint64) {
		gd_class_register_property_subgroup(word(s[0]), word(s[1]), word(s[2]))
	}},
	"gd_class_register_signal":  {"III", "", func(m wireMemory, s []uint64) { gd_class_register_signal(word(s[0]), word(s[1]), word(s[2])) }},
	"gd_object_set_instance":    {"III", "", func(m wireMemory, s []uint64) { gd_object_set_instance(word(s[0]), word(s[1]), word(s[2])) }},
	"gd_object_set_instance_id": {"III", "", func(m wireMemory, s []uint64) { gd_object_set_instance_id(word(s[0]), word(s[1]), word(s[2])) }},
	"gd_object_associate":       {"II", "", func(m wireMemory, s []uint64) { gd_object_associate(word(s[0]), word(s[1])) }},
	"gd_object_association":     {"Ii", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_association(word(s[0]), uint32(s[1]) != 0)) }},
	"gd_object_dissociate":      {"I", "", func(m wireMemory, s []uint64) { gd_object_dissociate(word(s[0])) }},
	"gd_script_instance_new":    {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_script_instance_new(word(s[0]))) }},
	"gd_script_placeholder_new": {"III", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_script_placeholder_new(word(s[0]), word(s[1]), word(s[2])))
	}},
	"gd_script_placeholder_update":  {"III", "", func(m wireMemory, s []uint64) { gd_script_placeholder_update(word(s[0]), word(s[1]), word(s[2])) }},
	"gd_object_set_script_instance": {"II", "", func(m wireMemory, s []uint64) { gd_object_set_script_instance(word(s[0]), word(s[1])) }},
	"gd_object_get_script_instance": {"II", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_object_get_script_instance(word(s[0]), word(s[1]))) }},
	"gd_object_has_script_method": {"II", "i", func(m wireMemory, s []uint64) {
		s[0] = uint64(wireBool(gd_object_has_script_method(word(s[0]), word(s[1]))))
	}},
	"gd_object_call_script_method": {"IIiIii", "", func(m wireMemory, s []uint64) {
		gd_object_call_script_method(word(s[0]), word(s[1]), unsafe.Slice((*Variant)(m.at(s[2])), int(s[3])), (*Variant)(m.at(s[4])), (*Error)(m.at(s[5])))
	}},
	"gd_script_property_add": {"IIIi", "", func(m wireMemory, s []uint64) {
		gd_script_property_add(word(s[0]), Pointer(s[1]), word(s[2]), *(*Variant)(m.at(s[3])))
	}},
	"gd_editor_add_documentation": {"iI", "", func(m wireMemory, s []uint64) {
		gd_editor_add_documentation(unsafe.String((*byte)(m.at(s[0])), int(s[1])))
	}},
	"gd_editor_add_plugin":    {"I", "", func(m wireMemory, s []uint64) { gd_editor_add_plugin(word(s[0])) }},
	"gd_editor_remove_plugin": {"I", "", func(m wireMemory, s []uint64) { gd_editor_remove_plugin(word(s[0])) }},
	"gd_file_access_write": {"IiI", "", func(m wireMemory, s []uint64) {
		gd_file_access_write(word(s[0]), unsafe.Slice((*byte)(m.at(s[1])), int(s[2])))
	}},
	"gd_file_access_read": {"IiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_file_access_read(word(s[0]), unsafe.Slice((*byte)(m.at(s[1])), int(s[2]))))
	}},
	"gd_image_data": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_image_data(word(s[0]))) }},
	"gd_image_byte": {"II", "i", func(m wireMemory, s []uint64) { s[0] = uint64(uint32(gd_image_byte(word(s[0]), int64(s[1])))) }},
	"gd_image_edit": {"I", "I", func(m wireMemory, s []uint64) { s[0] = uint64(gd_image_edit(word(s[0]))) }},
	"gd_xml_parser_load": {"IiI", "I", func(m wireMemory, s []uint64) {
		s[0] = uint64(gd_xml_parser_load(word(s[0]), m.at(s[1]), int(int64(s[2]))))
	}},
	"gd_worker_thread_pool_add_task": {"IIiI", "", func(m wireMemory, s []uint64) {
		gd_worker_thread_pool_add_task(word(s[0]), word(s[1]), uint32(s[2]) != 0, word(s[3]))
	}},
	"gd_worker_thread_pool_add_group_task": {"IIiiiI", "", func(m wireMemory, s []uint64) {
		gd_worker_thread_pool_add_group_task(word(s[0]), word(s[1]), int32(uint32(s[2])), int32(uint32(s[3])), uint32(s[4]) != 0, word(s[5]))
	}},
}
