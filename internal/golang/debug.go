package golang

import (
	"path/filepath"
	"strings"

	"graphics.gd/classdb/ProjectSettings"
	"graphics.gd/classdb/ScriptLanguageExtension"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
)

// DebugGetCurrentStackInfo is called by the engine as it reports an error to
// the editor's debugger: the Go calls that led to the error are shown with
// it there, and the editor opens the line of a call that is clicked on.
func (l *Language) DebugGetCurrentStackInfo() []ScriptLanguageExtension.StackInfo {
	var stack []ScriptLanguageExtension.StackInfo
	for _, frame := range gd.ErrorFrames() {
		if strings.HasPrefix(filepath.Base(frame.File), "gd_generated") {
			continue // the main function that gd writes for a project of scripts.
		}
		name := frame.Function
		if slash := strings.LastIndex(name, "/"); slash >= 0 {
			name = name[slash+1:]
		}
		stack = append(stack, ScriptLanguageExtension.StackInfo{File: l.resource(frame.File), Func: name, Line: frame.Line})
	}
	return stack
}

// resource returns the path in the project of a Go source file, as the
// compiler recorded where it was built from, or the path as it is for a
// file that is not in the project.
func (l *Language) resource(file string) string {
	if l.project == "" {
		l.project = filepath.ToSlash(ProjectSettings.GlobalizePath("res://"))
	}
	file = filepath.ToSlash(file)
	if rel, ok := strings.CutPrefix(file, l.project); ok && l.project != "" {
		return "res://" + strings.TrimPrefix(rel, "/")
	}
	// built somewhere else, or with its paths trimmed.
	for path := range gdclass.Scripts {
		if strings.HasSuffix(file, "/"+strings.TrimPrefix(path, "res://")) {
			return path
		}
	}
	return file
}
