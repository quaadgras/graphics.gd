// The engine's side of gdunsafe's cpp build (see gdunsafe_cpp.go), for what
// takes more than a call of one of the engine's functions: starting it, and
// the classes and callables of the program. cmd/cc translates it with the
// engine, as one more of its files, so there are no Go files here.
//
// The gd_* functions are called by gdunsafe, which links to them. The gd_on_*
// functions are gdunsafe's, which defines them by linking its own to their
// names. Both have the engine's own types: what is given as a reference may
// be memory of the program's, which the engine does not convert a void * to,
// so it is copied before it is given to a function of the extension interface.

#include "core/extension/gdextension.h"
#include "core/extension/gdextension_interface.gen.h"
#include "core/extension/godot_instance.h"
#include "core/extension/libgodot.h"
#include "core/object/method_bind.h"
#include "core/object/ref_counted.h"
#include "core/templates/hash_map.h"
#include "core/variant/callable.h"

extern "C" {

void gd_on_engine_init(uint32_t level);
void gd_on_engine_exit(uint32_t level);
void gd_on_first_frame();
void gd_on_every_frame();
void gd_on_final_frame();

Object *gd_on_class_create(uint64_t id, bool notify);
uint64_t gd_on_class_virtual(uint64_t id, const StringName *method, uint32_t hash);

bool gd_on_instance_set(uint64_t instance, const StringName *property, const Variant *value);
bool gd_on_instance_get(uint64_t instance, const StringName *property, Variant *result);
void *gd_on_instance_property_list(uint64_t instance);
bool gd_on_instance_property_has_default(uint64_t instance, const StringName *property);
bool gd_on_instance_property_get_default(uint64_t instance, const StringName *property, Variant *result);
bool gd_on_instance_property_validation(uint64_t instance, void *info);
void gd_on_instance_notification(uint64_t instance, int32_t what, bool reversed);
bool gd_on_instance_to_string(uint64_t instance, String *result);
void gd_on_instance_reference(uint64_t instance, bool increment);
void gd_on_instance_free(uint64_t instance);
void gd_on_instance_virtual_call(uint64_t instance, uint64_t function, const void *const *args, void *result);
void gd_on_instance_checked_call(uint64_t instance, uint64_t function, const void *const *args, void *result);
void gd_on_instance_dynamic_call(uint64_t instance, uint64_t function, int64_t count, const Variant *const *args, Variant *result, GDExtensionCallError *err);

void gd_on_callable_call(uint64_t id, int64_t count, const Variant **args, Variant *result, Callable::CallError *err);
bool gd_on_callable_is_valid(uint64_t id);
void gd_on_callable_free(uint64_t id);
uint32_t gd_on_callable_hash(uint64_t id);
bool gd_on_callable_equal(uint64_t a, uint64_t b);
bool gd_on_callable_less_than(uint64_t a, uint64_t b);
bool gd_on_callable_to_string(uint64_t id, String *result);
int64_t gd_on_callable_argument_count(uint64_t id);
}

// An id is an integer, which the engine keeps as a pointer.
static void *gd_pointer(uint64_t id) { return (void *)id; }
static uint64_t gd_id(const void *pointer) { return (uint64_t)pointer; }

static GDExtensionClassLibraryPtr gd_library = nullptr;

template <typename T>
static T gd_interface(const char *name) { return (T)GDExtension::get_interface_function(StringName(name)); }

//
// Starting the engine.
//

static void gd_initialize(void *userdata, GDExtensionInitializationLevel level) { gd_on_engine_init((uint32_t)level); }
static void gd_deinitialize(void *userdata, GDExtensionInitializationLevel level) { gd_on_engine_exit((uint32_t)level); }
static void gd_first_frame() { gd_on_first_frame(); }
static void gd_every_frame() { gd_on_every_frame(); }
static void gd_final_frame() { gd_on_final_frame(); }

static GDExtensionBool gd_entry(GDExtensionInterfaceGetProcAddress get_proc_address, GDExtensionClassLibraryPtr library, GDExtensionInitialization *initialization) {
	gd_library = library;
	initialization->minimum_initialization_level = GDEXTENSION_INITIALIZATION_CORE;
	initialization->userdata = nullptr;
	initialization->initialize = gd_initialize;
	initialization->deinitialize = gd_deinitialize;
	static GDExtensionMainLoopCallbacks callbacks;
	callbacks.startup_func = gd_first_frame;
	callbacks.frame_func = gd_every_frame;
	callbacks.shutdown_func = gd_final_frame;
	gd_interface<GDExtensionInterfaceRegisterMainLoopCallbacks>("register_main_loop_callbacks")(library, &callbacks);
	return true;
}

extern "C" {

GodotInstance *gd_engine_new(int argc, char **argv) {
	return (GodotInstance *)libgodot_create_godot_instance(argc, argv, gd_entry);
}
bool gd_engine_start(GodotInstance *engine) { return engine->start(); }
bool gd_engine_iteration(GodotInstance *engine) { return engine->iteration(); }
void gd_engine_free(GodotInstance *engine) { libgodot_destroy_godot_instance((GDExtensionObjectPtr)engine); }
}

//
// Property and method lists.
//

struct gd_properties {
	int count = 0;
	int capacity = 0;
	GDExtensionPropertyInfo *info = nullptr;
	GDExtensionClassMethodArgumentMetadata *meta = nullptr;
	StringName *names = nullptr;
	StringName *classes = nullptr;
	String *hints = nullptr;
};

// the lists whose descriptions the engine has been handed, by those.
static HashMap<const GDExtensionPropertyInfo *, gd_properties *> gd_handed;

extern "C" {

gd_properties *gd_properties_new(int64_t capacity) {
	gd_properties *list = memnew(gd_properties);
	list->capacity = capacity;
	if (capacity > 0) {
		list->info = memnew_arr(GDExtensionPropertyInfo, capacity);
		list->meta = memnew_arr(GDExtensionClassMethodArgumentMetadata, capacity);
		list->names = memnew_arr(StringName, capacity);
		list->classes = memnew_arr(StringName, capacity);
		list->hints = memnew_arr(String, capacity);
	}
	return list;
}

void gd_properties_push(gd_properties *list, uint32_t type, const StringName *name, const StringName *class_name, uint32_t hint, const String *hint_string, uint32_t usage, uint32_t meta) {
	if (!list || list->count >= list->capacity) {
		return;
	}
	int i = list->count++;
	list->names[i] = *name;
	list->classes[i] = *class_name;
	list->hints[i] = *hint_string;
	GDExtensionPropertyInfo &info = list->info[i];
	info.type = (GDExtensionVariantType)type;
	info.name = (GDExtensionStringNamePtr)&list->names[i];
	info.class_name = (GDExtensionStringNamePtr)&list->classes[i];
	info.hint = hint;
	info.hint_string = (GDExtensionStringPtr)&list->hints[i];
	info.usage = usage;
	list->meta[i] = (GDExtensionClassMethodArgumentMetadata)meta;
}

void gd_properties_free(gd_properties *list) {
	if (!list) {
		return;
	}
	if (list->capacity > 0) {
		memdelete_arr(list->info);
		memdelete_arr(list->meta);
		memdelete_arr(list->names);
		memdelete_arr(list->classes);
		memdelete_arr(list->hints);
	}
	memdelete(list);
}

// The last property of a list.
uint32_t gd_properties_type(gd_properties *list) {
	return list && list->count > 0 ? (uint32_t)list->info[list->count - 1].type : 0;
}
uint32_t gd_properties_hint(gd_properties *list) {
	return list && list->count > 0 ? list->info[list->count - 1].hint : 0;
}
uint32_t gd_properties_usage(gd_properties *list) {
	return list && list->count > 0 ? list->info[list->count - 1].usage : 0;
}
void gd_properties_text(gd_properties *list, StringName *name, StringName *class_name, String *hint_string) {
	if (list && list->count > 0) {
		*name = list->names[list->count - 1];
		*class_name = list->classes[list->count - 1];
		*hint_string = list->hints[list->count - 1];
	}
}
void gd_properties_set(gd_properties *list, uint32_t type, const StringName *name, const StringName *class_name, uint32_t hint, const String *hint_string, uint32_t usage) {
	if (!list || list->count <= 0) {
		return;
	}
	int i = list->count - 1;
	list->names[i] = *name;
	list->classes[i] = *class_name;
	list->hints[i] = *hint_string;
	list->info[i].type = (GDExtensionVariantType)type;
	list->info[i].hint = hint;
	list->info[i].usage = usage;
}
}

struct gd_methods {
	int count = 0;
	int capacity = 0;
	GDExtensionClassMethodInfo *info = nullptr;
	StringName *names = nullptr;
	Variant **defaults = nullptr; // an array of the default arguments of each
	GDExtensionVariantPtr **points = nullptr; // and of the pointers to them
};

static void gd_dynamic_call(void *function, GDExtensionClassInstancePtr instance, const GDExtensionConstVariantPtr *args, GDExtensionInt count, GDExtensionVariantPtr result, GDExtensionCallError *err) {
	gd_on_instance_dynamic_call(gd_id(instance), gd_id(function), count, (const Variant *const *)args, (Variant *)result, err);
}
static void gd_checked_call(void *function, GDExtensionClassInstancePtr instance, const GDExtensionConstTypePtr *args, GDExtensionTypePtr result) {
	gd_on_instance_checked_call(gd_id(instance), gd_id(function), args, result);
}

extern "C" {

gd_methods *gd_methods_new(int64_t capacity) {
	gd_methods *list = memnew(gd_methods);
	list->capacity = capacity;
	if (capacity > 0) {
		list->info = memnew_arr(GDExtensionClassMethodInfo, capacity);
		list->names = memnew_arr(StringName, capacity);
		list->defaults = memnew_arr(Variant *, capacity);
		list->points = memnew_arr(GDExtensionVariantPtr *, capacity);
	}
	return list;
}

void gd_methods_push(gd_methods *list, const StringName *name, uint64_t function, uint32_t flags, gd_properties *result, gd_properties *args, int64_t default_count, const Variant **defaults) {
	if (!list || list->count >= list->capacity) {
		return;
	}
	int i = list->count++;
	list->names[i] = *name;
	list->defaults[i] = nullptr;
	list->points[i] = nullptr;
	GDExtensionClassMethodInfo info = {};
	info.name = (GDExtensionStringNamePtr)&list->names[i];
	info.method_userdata = gd_pointer(function);
	info.call_func = gd_dynamic_call;
	info.ptrcall_func = gd_checked_call;
	info.method_flags = flags;
	if (result && result->count > 0) {
		info.has_return_value = true;
		info.return_value_info = result->info;
		info.return_value_metadata = result->meta[0];
	}
	if (args && args->count > 0) {
		info.argument_count = args->count;
		info.arguments_info = args->info;
		info.arguments_metadata = args->meta;
	}
	if (default_count > 0) {
		list->defaults[i] = memnew_arr(Variant, default_count);
		list->points[i] = memnew_arr(GDExtensionVariantPtr, default_count);
		for (int64_t d = 0; d < default_count; d++) {
			list->defaults[i][d] = *defaults[d];
			list->points[i][d] = (GDExtensionVariantPtr)&list->defaults[i][d];
		}
		info.default_argument_count = default_count;
		info.default_arguments = list->points[i];
	}
	list->info[i] = info;
}

void gd_methods_free(gd_methods *list) {
	if (!list) {
		return;
	}
	for (int i = 0; i < list->count; i++) {
		if (list->defaults[i]) {
			memdelete_arr(list->defaults[i]);
			memdelete_arr(list->points[i]);
		}
	}
	if (list->capacity > 0) {
		memdelete_arr(list->info);
		memdelete_arr(list->names);
		memdelete_arr(list->defaults);
		memdelete_arr(list->points);
	}
	memdelete(list);
}
}

//
// Classes.
//

static GDExtensionBool gd_instance_set(GDExtensionClassInstancePtr instance, GDExtensionConstStringNamePtr name, GDExtensionConstVariantPtr value) {
	return gd_on_instance_set(gd_id(instance), (const StringName *)name, (const Variant *)value);
}
static GDExtensionBool gd_instance_get(GDExtensionClassInstancePtr instance, GDExtensionConstStringNamePtr name, GDExtensionVariantPtr result) {
	return gd_on_instance_get(gd_id(instance), (const StringName *)name, (Variant *)result);
}
static const GDExtensionPropertyInfo *gd_instance_property_list(GDExtensionClassInstancePtr instance, uint32_t *count) {
	gd_properties *list = (gd_properties *)gd_on_instance_property_list(gd_id(instance));
	*count = 0;
	if (!list) {
		return nullptr;
	}
	*count = list->count;
	gd_handed[list->info] = list;
	return list->info;
}
static void gd_instance_free_property_list(GDExtensionClassInstancePtr instance, const GDExtensionPropertyInfo *info, uint32_t count) {
	HashMap<const GDExtensionPropertyInfo *, gd_properties *>::Iterator found = gd_handed.find(info);
	if (found) {
		gd_properties *list = found->value;
		gd_handed.remove(found);
		gd_properties_free(list);
	}
}
static GDExtensionBool gd_instance_property_has_default(GDExtensionClassInstancePtr instance, GDExtensionConstStringNamePtr name) {
	return gd_on_instance_property_has_default(gd_id(instance), (const StringName *)name);
}
static GDExtensionBool gd_instance_property_get_default(GDExtensionClassInstancePtr instance, GDExtensionConstStringNamePtr name, GDExtensionVariantPtr result) {
	return gd_on_instance_property_get_default(gd_id(instance), (const StringName *)name, (Variant *)result);
}
static GDExtensionBool gd_instance_property_validation(GDExtensionClassInstancePtr instance, GDExtensionPropertyInfo *info) {
	// a list of the one property, which is what changes are made to.
	gd_properties *list = gd_properties_new(1);
	gd_properties_push(list, info->type, (const StringName *)info->name, (const StringName *)info->class_name, info->hint, (const String *)info->hint_string, info->usage, 0);
	bool valid = gd_on_instance_property_validation(gd_id(instance), list);
	if (valid) {
		info->type = list->info[0].type;
		info->hint = list->info[0].hint;
		info->usage = list->info[0].usage;
		*(StringName *)info->name = list->names[0];
		*(StringName *)info->class_name = list->classes[0];
		*(String *)info->hint_string = list->hints[0];
	}
	gd_properties_free(list);
	return valid;
}
static void gd_instance_notification(GDExtensionClassInstancePtr instance, int32_t what, GDExtensionBool reversed) {
	gd_on_instance_notification(gd_id(instance), what, reversed);
}
static void gd_instance_to_string(GDExtensionClassInstancePtr instance, GDExtensionBool *valid, GDExtensionStringPtr result) {
	*valid = gd_on_instance_to_string(gd_id(instance), (String *)result);
}
static void gd_instance_reference(GDExtensionClassInstancePtr instance) { gd_on_instance_reference(gd_id(instance), true); }
static void gd_instance_unreference(GDExtensionClassInstancePtr instance) { gd_on_instance_reference(gd_id(instance), false); }
static GDExtensionObjectPtr gd_class_create(void *id, GDExtensionBool notify) {
	return (GDExtensionObjectPtr)gd_on_class_create(gd_id(id), notify);
}
static void gd_instance_free(void *id, GDExtensionClassInstancePtr instance) { gd_on_instance_free(gd_id(instance)); }
static void *gd_class_virtual(void *id, GDExtensionConstStringNamePtr name, uint32_t hash) {
	return gd_pointer(gd_on_class_virtual(gd_id(id), (const StringName *)name, hash));
}
static void gd_instance_virtual_call(GDExtensionClassInstancePtr instance, GDExtensionConstStringNamePtr name, void *function, const GDExtensionConstTypePtr *args, GDExtensionTypePtr result) {
	gd_on_instance_virtual_call(gd_id(instance), gd_id(function), args, result);
}

extern "C" {

void gd_class_register(const StringName *p_name, const StringName *p_parent, uint64_t id, bool is_virtual, bool is_abstract, bool is_exposed, bool is_runtime, const String *p_icon) {
	StringName name = *p_name;
	StringName parent = *p_parent;
	String icon = *p_icon;
	GDExtensionClassCreationInfo6 info = {};
	info.is_virtual = is_virtual;
	info.is_abstract = is_abstract;
	info.is_exposed = is_exposed;
	info.is_runtime = is_runtime;
	info.icon_path = (GDExtensionConstStringPtr)&icon;
	info.set_func = gd_instance_set;
	info.get_func = gd_instance_get;
	info.get_property_list_func = gd_instance_property_list;
	info.free_property_list_func = gd_instance_free_property_list;
	info.property_can_revert_func = gd_instance_property_has_default;
	info.property_get_revert_func = gd_instance_property_get_default;
	info.validate_property_func = gd_instance_property_validation;
	info.notification_func = gd_instance_notification;
	info.to_string_func = gd_instance_to_string;
	info.reference_func = gd_instance_reference;
	info.unreference_func = gd_instance_unreference;
	info.create_instance_func = gd_class_create;
	info.free_instance_func = gd_instance_free;
	info.get_virtual_call_data_func = gd_class_virtual;
	info.call_virtual_with_data_func = gd_instance_virtual_call;
	info.class_userdata = gd_pointer(id);
	gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClass6>("classdb_register_extension_class6")(gd_library, &name, &parent, &info);
}
void gd_class_unregister(const StringName *p_name) {
	StringName name = *p_name;
	gd_interface<GDExtensionInterfaceClassdbUnregisterExtensionClass>("classdb_unregister_extension_class")(gd_library, &name);
}
void gd_class_register_methods(const StringName *p_name, gd_methods *list) {
	if (!list) {
		return;
	}
	StringName name = *p_name;
	GDExtensionInterfaceClassdbRegisterExtensionClassMethod add = gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassMethod>("classdb_register_extension_class_method");
	for (int i = 0; i < list->count; i++) {
		add(gd_library, &name, &list->info[i]);
	}
}
void gd_class_register_virtual(const StringName *p_name, const StringName *p_method, uint32_t flags, gd_properties *result, gd_properties *args) {
	StringName name = *p_name;
	StringName method = *p_method;
	StringName none;
	String nothing;
	GDExtensionClassVirtualMethodInfo info = {};
	info.name = (GDExtensionStringNamePtr)&method;
	info.method_flags = flags;
	info.return_value.name = (GDExtensionStringNamePtr)&none;
	info.return_value.class_name = (GDExtensionStringNamePtr)&none;
	info.return_value.hint_string = (GDExtensionStringPtr)&nothing;
	info.return_value.usage = PROPERTY_USAGE_DEFAULT;
	if (result && result->count > 0) {
		info.return_value = result->info[0];
		info.return_value_metadata = result->meta[0];
	}
	if (args && args->count > 0) {
		info.argument_count = args->count;
		info.arguments = args->info;
		info.arguments_metadata = args->meta;
	}
	gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassVirtualMethod>("classdb_register_extension_class_virtual_method")(gd_library, &name, &info);
}
void gd_class_register_constant(const StringName *p_name, const StringName *p_enum, const StringName *p_constant, int64_t value, bool bitfield) {
	StringName name = *p_name;
	StringName of = *p_enum;
	StringName constant = *p_constant;
	gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassIntegerConstant>("classdb_register_extension_class_integer_constant")(gd_library, &name, &of, &constant, value, bitfield);
}
void gd_class_register_property(const StringName *p_name, gd_properties *property, const StringName *p_setter, const StringName *p_getter, int64_t index) {
	if (!property || property->count <= 0) {
		return;
	}
	StringName name = *p_name;
	StringName setter = *p_setter;
	StringName getter = *p_getter;
	gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassPropertyIndexed>("classdb_register_extension_class_property_indexed")(gd_library, &name, property->info, &setter, &getter, index);
}
void gd_class_register_group(const StringName *p_name, const String *p_group, const String *p_prefix, bool sub) {
	StringName name = *p_name;
	String group = *p_group;
	String prefix = *p_prefix;
	if (sub) {
		gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassPropertySubgroup>("classdb_register_extension_class_property_subgroup")(gd_library, &name, &group, &prefix);
	} else {
		gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassPropertyGroup>("classdb_register_extension_class_property_group")(gd_library, &name, &group, &prefix);
	}
}
void gd_class_register_signal(const StringName *p_name, const StringName *p_signal, gd_properties *args) {
	StringName name = *p_name;
	StringName signal = *p_signal;
	gd_interface<GDExtensionInterfaceClassdbRegisterExtensionClassSignal>("classdb_register_extension_class_signal")(gd_library, &name, &signal, args ? args->info : nullptr, args ? args->count : 0);
}

// The instance's id, which an object of one of the program's classes has.
void gd_instance_assign(Object *object, const StringName *p_class, uint64_t id) {
	StringName name = *p_class;
	gd_interface<GDExtensionInterfaceObjectSetInstance>("object_set_instance")((GDExtensionObjectPtr)object, &name, gd_pointer(id));
}
uint64_t gd_instance_id(const Object *object) {
	return object ? gd_id(object->_get_extension_instance()) : 0;
}

void gd_method_call(const MethodBind *method, Object *object, const Variant **args, int32_t count, Variant *result, Callable::CallError *err) {
	*result = method->call(object, args, count, *err);
}

// What is inline in the engine is only in the program if the engine uses it.
uint32_t gd_method_argument(const MethodBind *method, int32_t argument) {
	return (uint32_t)method->get_argument_type(argument);
}

void gd_ref_assign(Ref<RefCounted> *ref, Object *object) { ref->reference_ptr(object); }
}

//
// Callables.
//

class gd_callable_custom : public CallableCustom {
public:
	uint64_t id = 0;
	ObjectID object;

	static bool equal(const CallableCustom *a, const CallableCustom *b) {
		return gd_on_callable_equal(((const gd_callable_custom *)a)->id, ((const gd_callable_custom *)b)->id);
	}
	static bool less(const CallableCustom *a, const CallableCustom *b) {
		return gd_on_callable_less_than(((const gd_callable_custom *)a)->id, ((const gd_callable_custom *)b)->id);
	}
	uint32_t hash() const override { return gd_on_callable_hash(id); }
	String get_as_text() const override {
		String text;
		gd_on_callable_to_string(id, &text);
		return text;
	}
	CompareEqualFunc get_compare_equal_func() const override { return equal; }
	CompareLessFunc get_compare_less_func() const override { return less; }
	bool is_valid() const override { return gd_on_callable_is_valid(id); }
	ObjectID get_object() const override { return object; }
	int get_argument_count(bool &r_is_valid) const override {
		int64_t count = gd_on_callable_argument_count(id);
		r_is_valid = count >= 0;
		return count >= 0 ? count : 0;
	}
	void call(const Variant **p_arguments, int p_argcount, Variant &r_return_value, Callable::CallError &r_call_error) const override {
		gd_on_callable_call(id, p_argcount, p_arguments, &r_return_value, &r_call_error);
	}
	~gd_callable_custom() override { gd_on_callable_free(id); }
};

extern "C" {

void gd_callable_make(Callable *result, uint64_t id, uint64_t object) {
	gd_callable_custom *custom = memnew(gd_callable_custom);
	custom->id = id;
	custom->object = ObjectID(object);
	*result = Callable(custom);
}
uint64_t gd_callable_id(const Callable *callable) {
	if (!callable->is_custom() || callable->get_custom()->get_compare_equal_func() != gd_callable_custom::equal) {
		return 0;
	}
	return ((const gd_callable_custom *)callable->get_custom())->id;
}
}
