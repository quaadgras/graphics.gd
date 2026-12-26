package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

// What graphics.gd imports, in a file of any build tag, is of a module that
// its go.mod requires: go mod tidy and go get have a project that uses
// graphics.gd download anything else, whatever tags it is built with, and add
// it to the project's go.mod (Godot's source was, 100MB of it).
func TestImportsAreRequired(t *testing.T) {
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatal(err)
	}
	required := func(path string) bool {
		if domain, _, _ := strings.Cut(path, "/"); !strings.Contains(domain, ".") {
			return true // the standard library, or "C".
		}
		if path == "graphics.gd" || strings.HasPrefix(path, "graphics.gd/") {
			return true
		}
		for _, req := range mod.Require {
			if path == req.Mod.Path || strings.HasPrefix(path, req.Mod.Path+"/") {
				return true
			}
		}
		return false
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			if name := d.Name(); strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir // a module of its own.
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return nil
		}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if comment.Text == "//go:build ignore" {
					return nil // the one tag that go mod tidy looks at.
				}
			}
		}
		for _, spec := range file.Imports {
			if name, err := strconv.Unquote(spec.Path.Value); err == nil && !required(name) {
				t.Errorf("%s imports %s, which go.mod does not require", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
