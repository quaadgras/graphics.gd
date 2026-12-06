package golang

import (
	"graphics.gd/classdb/Script"
	"graphics.gd/classdb/ScriptLanguage"
	"graphics.gd/classdb/ScriptLanguageExtension"
	"graphics.gd/internal/gdclass"
	"graphics.gd/variant/Object"
)

// Language is the "Go" script language.
type Language struct {
	ScriptLanguageExtension.Extension[Language] `gd:"GoLanguage"`

	frames   int
	receiver string // the class of the script that FindFunction was last asked of
	project  string // the directory of the project, for resource
	profiler profiler
}

func (*Language) GetName() string      { return "Go" }
func (*Language) Init()                {}
func (*Language) GetType() string      { return "GoScript" }
func (*Language) GetExtension() string { return "go" }
func (*Language) Finish()              {}
func (*Language) IsControlFlowKeyword(keyword string) bool {
	switch keyword {
	case "break", "case", "continue", "default", "defer", "else", "fallthrough", "for", "go", "goto", "if", "range", "return", "select", "switch":
		return true
	}
	return false
}
func (*Language) GetReservedWords() []string {
	return []string{"break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var"}
}
func (*Language) GetCommentDelimiters() []string    { return []string{"//", "/* */"} }
func (*Language) GetDocCommentDelimiters() []string { return nil }
func (*Language) GetStringDelimiters() []string     { return []string{`" "`, "` `", "' '"} }

func (*Language) CreateScript() Object.Instance { return new(GoScript).AsObject() }
func (*Language) HasNamedClasses() bool         { return true }
func (*Language) SupportsBuiltinMode() bool     { return false }
func (*Language) SupportsDocumentation() bool   { return true }
func (*Language) CanInheritFromFile() bool      { return false }
func (*Language) OpenInExternalEditor(script Script.Instance, line int, column int) error {
	return nil
}
func (*Language) OverridesExternalEditor() bool { return false }
func (*Language) PreferredFileNameCasing() ScriptLanguage.ScriptNameCasing {
	return ScriptLanguage.ScriptNameCasingSnakeCase
}
func (*Language) AddGlobalConstant(name string, value any)      {}
func (*Language) AddNamedGlobalConstant(name string, value any) {}
func (*Language) RemoveNamedGlobalConstant(name string)         {}
func (*Language) ThreadEnter()                                  {}
func (*Language) ThreadExit()                                   {}
func (*Language) DebugGetError() string                         { return "" }
func (*Language) DebugGetStackLevelCount() int                  { return 0 }
func (*Language) DebugGetStackLevelLine(level int) int          { return 0 }
func (*Language) DebugGetStackLevelFunction(level int) string   { return "" }
func (*Language) DebugGetStackLevelSource(level int) string     { return "" }
func (*Language) DebugGetStackLevelLocals(level int, max_subitems int, max_depth int) ScriptLanguageExtension.StackLevelLocals {
	return ScriptLanguageExtension.StackLevelLocals{}
}
func (*Language) DebugGetStackLevelMembers(level int, max_subitems int, max_depth int) ScriptLanguageExtension.StackLevelMembers {
	return ScriptLanguageExtension.StackLevelMembers{}
}
func (*Language) DebugGetStackLevelInstance(level int) uintptr { return 0 }
func (*Language) DebugGetGlobals(max_subitems int, max_depth int) ScriptLanguageExtension.Globals {
	return ScriptLanguageExtension.Globals{}
}
func (*Language) DebugParseStackLevelExpression(level int, expression string, max_subitems int, max_depth int) string {
	return ""
}
func (*Language) ReloadAllScripts()                                         {}
func (*Language) ReloadScripts(scripts []Script.Instance, soft_reload bool) {}
func (*Language) ReloadToolScript(script Script.Instance, soft_reload bool) {}
func (*Language) GetRecognizedExtensions() []string                         { return []string{"go"} }

// Frame is called by the engine every frame: every so often, in the editor,
// it sees to it that the editor's theme has the icon of a Go script.
func (l *Language) Frame() {
	if l.frames++; l.frames%120 == 1 {
		themeIcon()
	}
}
func (*Language) HandlesGlobalClassType(atype string) bool { return atype == "GoScript" }
func (*Language) GetGlobalClassName(path string) ScriptLanguageExtension.ClassName {
	rtype, ok := gdclass.Scripts[path]
	if !ok {
		return ScriptLanguageExtension.ClassName{}
	}
	info := gdclass.ScriptDescribe(rtype)
	return ScriptLanguageExtension.ClassName{Name: info.Name, BaseType: info.Base, IsTool: info.Tool}
}
