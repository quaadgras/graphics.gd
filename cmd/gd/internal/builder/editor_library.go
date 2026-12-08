package builder

import (
	"path/filepath"
	"strings"
)

// ForEditor is set when the library being built is the project, for the
// engine on this machine to run it, which is an editor: the one that gd run
// and gd test run the project in, and the one that runs it when Play is
// pressed. Such a library has a name of its own (linux_amd64.editor.so) and
// an entry in go.gdextension that only an editor's engine matches, so that
// building it leaves the library of the project's exports (linux_amd64.so)
// as it is, and the other way around. It is built with the editor tag (see
// mergeTags).
var ForEditor bool

// ForHost is set when the library being built is the one that an editor
// loads for itself, which reloads the project's Go code as it changes
// (linux_amd64.host.so): the entry of go.gdextension for it is matched by
// an editor alone (editor_hint), and not by a project that an editor runs,
// which is the library above unless the project is to be reloaded as it
// runs too (see project.Libraries).
var ForHost bool

// library returns the file name of a library: name, or the one of that
// name for an editor.
func library(name string) string {
	kind := ""
	switch {
	case ForHost:
		kind = ".host"
	case ForEditor:
		kind = ".editor"
	}
	ext := filepath.Ext(name)
	return strings.TrimSuffix(name, ext) + kind + ext
}
