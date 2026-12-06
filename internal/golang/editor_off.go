//go:build !editor

package golang

import (
	"graphics.gd/classdb/Script"
	"graphics.gd/classdb/ScriptExtension"
	"graphics.gd/classdb/ScriptLanguageExtension"
	"graphics.gd/internal/gdclass"
	"graphics.gd/variant/Error"
	"graphics.gd/variant/Object"
)

// What the language does for the editor is in the files of the editor build
// tag, which gd builds a project with when it opens the editor: without the
// tag (a project that is run by itself, or exported) the scripts run just
// the same, and the editor, if such a build is loaded into one, is told
// nothing of them as they are written.

func registerEditor() {}
func themeIcon()      {}

func documentation(file, code string, info gdclass.ScriptInfo) []ScriptExtension.ClassDoc { return nil }

func (*Language) IsUsingTemplates() bool { return false }
func (*Language) GetBuiltInTemplates(obj string) []ScriptLanguageExtension.Template {
	return nil
}
func (*Language) MakeTemplate(template string, class_name string, base_class_name string) Script.Instance {
	return new(GoScript).AsScript()
}
func (*Language) ValidatePath(path string) string { return "" }
func (*Language) Validate(script string, path string, validate_functions bool, validate_errors bool, validate_warnings bool, validate_safe_lines bool) ScriptLanguageExtension.Validation {
	return ScriptLanguageExtension.Validation{Valid: true}
}
func (*Language) FindFunction(function string, code string) int { return -1 }
func (*Language) CanMakeFunction() bool                         { return false }
func (*Language) MakeFunction(class_name string, function_name string, function_args []string) string {
	return ""
}
func (*Language) AutoIndentCode(code string, from_line int, to_line int) string { return code }
func (*Language) LookupCode(code string, symbol string, path string, owner Object.Instance) ScriptLanguageExtension.Code {
	return ScriptLanguageExtension.Code{Result: Error.Unavailable, Location: -1}
}
func (*Language) CompleteCode(code string, path string, owner Object.Instance) ScriptLanguageExtension.Completion {
	return ScriptLanguageExtension.Completion{}
}
func (*Language) GetPublicFunctions() []Object.MethodInfo                { return nil }
func (*Language) GetPublicConstants() []ScriptLanguageExtension.Constant { return nil }
func (*Language) GetPublicAnnotations() []Object.MethodInfo              { return nil }
