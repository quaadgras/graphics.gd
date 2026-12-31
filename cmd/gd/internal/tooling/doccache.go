package tooling

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// clearDocCache removes the engine's cache of its class reference before the
// engine at path imports or exports a project, without which it can crash when
// it is done.
//
// Every editor of one version of Godot has the same file for it, and replaces
// it when another build wrote it (the .NET editor, or the one from before an
// update). An import or export is over before that is, and what is left of it
// then runs without an editor: Godot aborts, after it exported everything, and
// gd reported a build that failed. It happened once for each change of editor,
// as the file is replaced by then. With no file at all the engine starts on a
// new one at once, and has it well before it is done.
//
// Not needed once Godot itself has the fix (EditorHelp's deferred calls must do
// nothing when the editor is gone): 4.8 does not.
func (exe toolchain) clearDocCache(path string, args []string) {
	if exe.Name != "godot" || !slices.ContainsFunc(args, func(arg string) bool {
		return arg == "--import" || strings.HasPrefix(arg, "--export-")
	}) {
		return
	}
	major, minor, _ := strings.Cut(exe.Version, ".")
	minor, _, _ = strings.Cut(minor, ".")
	if dir := editorCacheDir(path); dir != "" {
		os.Remove(filepath.Join(dir, "editor_doc_cache-"+major+"."+minor+".res"))
	}
}

// editorCacheDir returns where the editor at path keeps its caches, as Godot's
// EditorPaths has it, or "" if there is no such place.
func editorCacheDir(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	beside := []string{filepath.Dir(path)}
	if app := filepath.Dir(filepath.Dir(beside[0])); runtime.GOOS == "darwin" && strings.HasSuffix(app, ".app") {
		beside = append(beside, filepath.Dir(app))
	}
	for _, dir := range beside {
		for _, name := range []string{"._sc_", "_sc_"} { // self-contained
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return filepath.Join(dir, "editor_data", "cache")
			}
		}
	}
	caches, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return filepath.Join(caches, "Godot")
	}
	return filepath.Join(caches, "godot")
}
