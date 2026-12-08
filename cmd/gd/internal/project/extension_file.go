package project

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// ExtensionName is the file that tells the engine of a project's Go
	// extension and of its libraries.
	ExtensionName = "go.gdextension"
	// LegacyExtensionName is what the file was called before, which
	// projects set up by an earlier gd have.
	LegacyExtensionName = "library.gdextension"
)

// ExtensionFile returns the name of the extension's file in dir, the
// directory of a Godot project: go.gdextension, which the file of a project
// that has it under its earlier name is renamed to (with the engine's id for
// it), so that the engine knows it for the same file. An editor that is
// running gd has the file loaded under the name it found it by, which it
// keeps: the file is renamed when gd is next run by itself.
func ExtensionFile(dir string) string {
	legacy := filepath.Join(dir, LegacyExtensionName)
	if _, err := os.Stat(legacy); err != nil {
		return ExtensionName
	}
	if _, err := os.Stat(filepath.Join(dir, ExtensionName)); err != nil && os.Getenv("RUNNING_INSIDE_GODOT") != "" {
		return LegacyExtensionName
	}
	if _, err := os.Stat(filepath.Join(dir, ExtensionName)); err != nil {
		if os.Rename(legacy, filepath.Join(dir, ExtensionName)) != nil {
			return LegacyExtensionName
		}
		os.Rename(legacy+".uid", filepath.Join(dir, ExtensionName+".uid"))
		return ExtensionName
	}
	// both: the earlier one is left over.
	os.Remove(legacy)
	os.Remove(legacy + ".uid")
	return ExtensionName
}

// Reloads is set when the library that an editor loads for the project is
// one that reloads the project's Go code (see builder.ForHost).
var Reloads bool

// KeepLibraries is set when gd is building something other than what an
// editor loads for itself (gd run, gd test, an export, the project as an
// editor is about to run it): the extension's file is left saying what it
// says of the libraries for editors, which an editor may have loaded.
var KeepLibraries bool

// editorLibraries returns the go.gdextension template with the entries for
// an editor's engine that apply to the project in dir, of its three kinds:
//
//   - an editor loads the library that reloads the project's Go code, and
//     runs the project as a library of its own, built as it is exported
//     (the template as it is): what gd sets up unless told otherwise.
//   - the project is reloaded as the editor runs it too, which a project
//     asks for with run/hot_reload=true in the [gd] section of its
//     project.godot: the one library, for both.
//   - nothing is reloaded: the library of the project, for both.
func editorLibraries(template, dir string) string {
	const hint = ".editor_hint"
	host, native := Reloads, !Reloads || !hotReloadsRun(dir)
	if existing, err := os.ReadFile(filepath.Join(dir, ExtensionFile(dir))); KeepLibraries && err == nil {
		text := string(existing)
		host = strings.Contains(text, ".host.")
		native = !host || strings.Contains(text, hint)
	}
	if host && native {
		return template
	}
	var lines []string
	for line := range strings.SplitSeq(template, "\n") {
		key, library, ok := strings.Cut(line, "=")
		switch {
		case !ok || !strings.Contains(key, ".editor"):
		case native && strings.Contains(key, hint):
			continue
		case host && !strings.Contains(key, hint):
			continue
		case host:
			line = strings.Replace(key, hint, "", 1) + "=" + library
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// hotReloadsRun reports whether the Godot project in dir asks to be
// reloaded as an editor runs it.
func hotReloadsRun(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "project.godot"))
	if err != nil {
		return false
	}
	section := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && section == "[gd]" && strings.TrimSpace(key) == "run/hot_reload" {
			return strings.TrimSpace(value) == "true"
		}
	}
	return false
}
