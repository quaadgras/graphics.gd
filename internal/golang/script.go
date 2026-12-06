package golang

import (
	"reflect"

	gdunsafe "graphics.gd"

	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/FileAccess"
	"graphics.gd/classdb/Script"
	"graphics.gd/classdb/ScriptExtension"
	"graphics.gd/classdb/ScriptLanguage"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Array"
	"graphics.gd/variant/Dictionary"
	"graphics.gd/variant/Object"
)

// GoScript is the resource of a .go file.
type GoScript struct {
	ScriptExtension.Extension[GoScript] `gd:"GoScript"`

	path   string
	source string
	rtype  reflect.Type
}

func scriptFor(path string) *GoScript {
	if script, ok := loaded[path]; ok {
		return script
	}
	script := &GoScript{path: path, rtype: gdclass.Scripts[path]}
	if FileAccess.FileExists(path) {
		script.source = FileAccess.GetFileAsString(path)
	}
	loaded[path] = script
	return script
}

// resolved returns the script with what it is the script of. A GoScript
// that the loader did not make is one that a build of the program made,
// which this one took over from: it is found by the path of its resource.
func (s *GoScript) resolved() *GoScript {
	if s.path == "" {
		if path := s.AsResource().ResourcePath(); path != "" {
			s.path = path
			s.rtype = gdclass.Scripts[path]
			if FileAccess.FileExists(path) {
				s.source = FileAccess.GetFileAsString(path)
			}
			if _, ok := loaded[path]; !ok {
				loaded[path] = s
			}
		}
	}
	return s
}

func (s *GoScript) info() gdclass.ScriptInfo {
	if s.resolved().rtype == nil {
		return gdclass.ScriptInfo{}
	}
	return gdclass.ScriptDescribe(s.rtype)
}

func (s *GoScript) EditorCanReloadFromFile() bool         { return false }
func (s *GoScript) PlaceholderErased(placeholder uintptr) {}
func (s *GoScript) CanInstantiate() bool {
	return s.resolved().rtype != nil && (!Engine.IsEditorHint() || s.info().Tool)
}
func (s *GoScript) GetBaseScript() Script.Instance             { return Script.Nil }
func (s *GoScript) GetGlobalName() string                      { return s.info().Name }
func (s *GoScript) InheritsScript(script Script.Instance) bool { return false }
func (s *GoScript) GetInstanceBaseType() string                { return s.info().Base }
func (s *GoScript) InstanceCreate(for_object Object.Instance) uintptr {
	if s.resolved().rtype == nil {
		return 0
	}
	return gdcast.To[uintptr](gdclass.ScriptAttach(s.rtype, raw(for_object), raw(s.AsObject()), raw(current().AsObject())))
}

// PlaceholderInstanceCreate is what the editor attaches to a node in place
// of a script that does not run there: it holds the values of the script's
// properties, for the inspector to edit and the scene to be saved with.
func (s *GoScript) PlaceholderInstanceCreate(for_object Object.Instance) uintptr {
	placeholder := gdunsafe.NewPlaceholder(raw(current().AsObject()), raw(s.AsObject()), raw(for_object))
	properties := gd.InternalArray(gd.ArrayFromSlice[Array.Contains[Dictionary.Any]](s.GetScriptPropertyList()))
	values := gd.InternalDictionary(gd.DictionaryFromMap(s.defaults()))
	placeholder.UpdatePlaceholder(pointers.Get(properties), pointers.Get(values))
	return gdcast.To[uintptr](placeholder)
}

// defaults returns the value that each property of the script starts with.
func (s *GoScript) defaults() map[string]any {
	defaults := make(map[string]any)
	for _, field := range s.info().Properties {
		defaults[field.Name] = reflect.Zero(field.Type).Interface()
	}
	return defaults
}
func (s *GoScript) HasSourceCode() bool          { return s.resolved().source != "" }
func (s *GoScript) GetSourceCode() string        { return s.resolved().source }
func (s *GoScript) SetSourceCode(code string)    { s.resolved().source = code }
func (s *GoScript) Reload(keep_state bool) error { return nil }
func (s *GoScript) GetDocClassName() string      { return s.info().Name }
func (s *GoScript) GetDocumentation() []ScriptExtension.ClassDoc {
	return documentation(s.resolved().path, s.source, s.info())
}
func (s *GoScript) GetClassIconPath() string { return "" }
func (s *GoScript) HasMethod(method string) bool {
	for _, name := range s.info().Methods {
		// a method is also known with an underscore before its name, as the
		// editor names the one it connects a signal to.
		if name == method || "_"+name == method {
			return true
		}
	}
	return false
}
func (s *GoScript) HasStaticMethod(method string) bool             { return false }
func (s *GoScript) GetScriptMethodArgumentCount(method string) any { return nil }
func (s *GoScript) GetMethodInfo(method string) Object.MethodInfo {
	return Object.MethodInfo{Name: method}
}
func (s *GoScript) IsTool() bool                         { return s.info().Tool }
func (s *GoScript) IsValid() bool                        { return s.resolved().rtype != nil }
func (s *GoScript) IsAbstract() bool                     { return false }
func (s *GoScript) GetLanguage() ScriptLanguage.Instance { return current() }
func (s *GoScript) HasScriptSignal(signal string) bool {
	for _, name := range s.info().Signals {
		if name == signal {
			return true
		}
	}
	return false
}
func (s *GoScript) GetScriptSignalList() []Object.MethodInfo {
	var list []Object.MethodInfo
	for _, name := range s.info().Signals {
		list = append(list, Object.MethodInfo{Name: name})
	}
	return list
}
func (s *GoScript) HasPropertyDefaultValue(property string) bool {
	_, ok := s.defaults()[property]
	return ok
}
func (s *GoScript) GetPropertyDefaultValue(property string) any { return s.defaults()[property] }
func (s *GoScript) UpdateExports()                              {}
func (s *GoScript) GetScriptMethodList() []Object.MethodInfo {
	var list []Object.MethodInfo
	for _, name := range s.info().Methods {
		list = append(list, Object.MethodInfo{Name: name})
	}
	return list
}
func (s *GoScript) GetScriptPropertyList() []Object.PropertyInfo {
	var list []Object.PropertyInfo
	for _, field := range s.info().Properties {
		list = append(list, Object.PropertyInfo{Name: field.Name, Type: field.Type, Usage: 2 | 4}) // storage, editor
	}
	return list
}
func (s *GoScript) GetMemberLine(member string) int      { return -1 }
func (s *GoScript) GetConstants() map[string]any         { return nil }
func (s *GoScript) GetMembers() []string                 { return nil }
func (s *GoScript) IsPlaceholderFallbackEnabled() bool   { return false }
func (s *GoScript) GetRpcConfig() any                    { return nil }
func (s *GoScript) InstanceHas(obj Object.Instance) bool { return false }
