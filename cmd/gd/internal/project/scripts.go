package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/mod/modfile"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/tooling"
)

// A Go file in the Godot project is a script (see classdb/Script.Register)
// when it declares a class: a struct that embeds an Extension of itself, as
// an extension class does, which the program does not register as one.
//
//	type Player struct {
//		CharacterBody2D.Extension[Player]
//	}
//
// The file is the script of its class: of the one named after the file
// (player.go, Player) if it declares several, or else of the first.
//
// What registers each script, and the main function of a project that has
// not written one, is generated on every build. None of it is stored in the
// project: the files are kept with gd's own, and the go command is told to
// build with them as if they were in the project's packages (-overlay).

// scriptsFile is the name that the generated file of a package is built under.
const scriptsFile = "gd_generated_scripts.go"

// scriptPackage is what one directory of Go files has to do with scripts.
type scriptPackage struct {
	name     string   // of the package, empty for a directory with no Go files
	hasMain  bool     // declares func main
	scripts  []script // in the order of their files
	explicit bool     // registers a script itself: nothing is generated for it
}

type script struct {
	class string // the Go type
	path  string // res://...
}

// GenerateScripts returns the generated Go files of the project, by where
// the go command is to take them to be: none of them are there.
func GenerateScripts() (map[string]string, error) {
	modRoot, ok := findUp(Directory, "go.mod")
	if !ok {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(modRoot, "go.mod"))
	if err != nil {
		return nil, err
	}
	modPath := modfile.ModulePath(data)
	if modPath == "" {
		return nil, nil
	}
	out := filepath.Join(gdpaths.Lib, "overlay", overlayName())
	if err := os.RemoveAll(out); err != nil {
		return nil, err
	}
	replace := make(map[string]string)
	write := func(dir, source string) error {
		rel, err := filepath.Rel(Directory, dir)
		if err != nil {
			return err
		}
		file := filepath.Join(out, rel, scriptsFile)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			return err
		}
		replace[filepath.Join(dir, scriptsFile)] = file
		return nil
	}
	var imports []string
	root := scriptPackage{}
	err = filepath.WalkDir(GraphicsDirectory, func(dir string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if dir != GraphicsDirectory {
			if strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") || d.Name() == "addons" || d.Name() == "testdata" {
				return fs.SkipDir
			}
			// not part of the Godot project, nor a module of its own.
			for _, marker := range []string{".gdignore", "go.mod"} {
				if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
					return fs.SkipDir
				}
			}
		}
		rel, err := filepath.Rel(GraphicsDirectory, dir)
		if err != nil {
			return err
		}
		pkg := parseScripts(dir, "res://"+strings.TrimPrefix(filepath.ToSlash(rel)+"/", "./"))
		if dir == Directory {
			root = pkg
			return nil
		}
		if len(pkg.scripts) == 0 {
			return nil
		}
		// A Godot project that had its Go files beside its project.godot,
		// as package main, and was copied into the graphics directory of a
		// module: the files are built as a package that the program (the
		// module's own main package) can import, under another name.
		if pkg.name == "main" {
			pkg.name = importableName(dir)
			if err := renamePackage(dir, pkg.name, func(file, renamed string) error {
				rel, err := filepath.Rel(Directory, file)
				if err != nil {
					return err
				}
				to := filepath.Join(out, rel)
				if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
					return err
				}
				replace[file] = to
				return os.WriteFile(to, []byte(renamed), 0o644)
			}); err != nil {
				return err
			}
		} else if pkg.explicit {
			return nil // which the program imports itself.
		}
		if pkg.explicit {
			pkg.scripts = nil
		}
		if err := write(dir, registrations(pkg, nil, false)); err != nil {
			return err
		}
		inModule, err := filepath.Rel(modRoot, dir)
		if err != nil {
			return err
		}
		imports = append(imports, path.Join(modPath, filepath.ToSlash(inModule)))
		return nil
	})
	if err != nil {
		return nil, err
	}
	if Directory != GraphicsDirectory {
		root = parseScripts(Directory, "")
		root.scripts = nil // not in the Godot project.
	}
	// The project's own directory is its main package: it registers its
	// scripts, has the packages of the others be part of the program, and
	// has a main function if none was written for it.
	if root.name == "" {
		root.name = "main"
	}
	if root.explicit {
		root.scripts = nil
	}
	needsMain := root.name == "main" && !root.hasMain
	if len(root.scripts) > 0 || len(imports) > 0 || needsMain {
		if root.name != "main" && len(imports) > 0 {
			return nil, fmt.Errorf("gd: %s is package %s, not main: the scripts of the project cannot be made part of the program", Directory, root.name)
		}
		if err := write(Directory, registrations(root, imports, needsMain)); err != nil {
			return nil, err
		}
	}
	return replace, nil
}

// registrations returns the Go file that registers the scripts of a package.
func registrations(pkg scriptPackage, imports []string, main bool) string {
	var b strings.Builder
	if len(pkg.scripts) == 0 && len(imports) == 0 && !main {
		return "// Code generated by gd. DO NOT EDIT.\n\npackage " + pkg.name + "\n"
	}
	b.WriteString("// Code generated by gd. DO NOT EDIT.\n\npackage " + pkg.name + "\n\nimport (\n")
	if len(pkg.scripts) > 0 {
		b.WriteString("\t\"graphics.gd/classdb/Script\"\n")
	}
	if main {
		b.WriteString("\t\"graphics.gd/startup\"\n")
	}
	for _, path := range imports {
		fmt.Fprintf(&b, "\t_ %q\n", path)
	}
	b.WriteString(")\n")
	if len(pkg.scripts) > 0 {
		b.WriteString("\nfunc init() {\n")
		for _, script := range pkg.scripts {
			fmt.Fprintf(&b, "\tScript.Register[%s](%q)\n", script.class, script.path)
		}
		b.WriteString("}\n")
	}
	if main {
		b.WriteString("\nfunc main() {\n\tstartup.LoadingScene()\n\tstartup.Scene()\n}\n")
	}
	return b.String()
}

// parseScripts reads the Go files of a directory for the classes that are
// scripts, each by its path, which follows prefix.
func parseScripts(dir, prefix string) scriptPackage {
	var pkg scriptPackage
	entries, err := os.ReadDir(dir)
	if err != nil {
		return pkg
	}
	type candidate struct{ file, class string }
	var candidates []candidate
	registered := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			// the build reports it, and nothing else: a main function that
			// was generated for want of the one that may be in this file
			// would have it report that there are two instead.
			pkg.hasMain = true
			if file != nil && file.Name != nil && pkg.name == "" {
				pkg.name = file.Name.Name
			}
			continue
		}
		if pkg.name == "" {
			pkg.name = file.Name.Name
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.Name == "main" {
					pkg.hasMain = true
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if spec, ok := spec.(*ast.TypeSpec); ok && extendsItself(spec) {
						candidates = append(candidates, candidate{name, spec.Name.Name})
					}
				}
			}
		}
		// classdb.Register[T]() has T be an extension class instead, and
		// Script.Register[T](path) is the package registering its scripts.
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			index, ok := call.Fun.(*ast.IndexExpr)
			if !ok {
				return true
			}
			fn, ok := index.X.(*ast.SelectorExpr)
			if !ok || fn.Sel.Name != "Register" {
				return true
			}
			if from, ok := fn.X.(*ast.Ident); ok && from.Name == "Script" {
				pkg.explicit = true
			}
			if class, ok := index.Index.(*ast.Ident); ok {
				registered[class.Name] = true
			}
			return true
		})
	}
	chosen := make(map[string]string) // class by file
	var files []string
	for _, c := range candidates {
		if registered[c.class] {
			continue
		}
		was, ok := chosen[c.file]
		if !ok {
			files = append(files, c.file)
		}
		stem := strings.TrimSuffix(c.file, ".go")
		if !ok || (snakeCase(c.class) == stem && snakeCase(was) != stem) {
			chosen[c.file] = c.class
		}
	}
	slices.Sort(files)
	for _, file := range files {
		pkg.scripts = append(pkg.scripts, script{class: chosen[file], path: prefix + file})
	}
	return pkg
}

// extendsItself reports whether the type is a struct that embeds, first of
// all, an Extension of itself: CharacterBody2D.Extension[Player] in Player.
func extendsItself(spec *ast.TypeSpec) bool {
	structure, ok := spec.Type.(*ast.StructType)
	if !ok || spec.TypeParams != nil || len(structure.Fields.List) == 0 {
		return false
	}
	first := structure.Fields.List[0]
	if len(first.Names) != 0 {
		return false
	}
	index, ok := first.Type.(*ast.IndexExpr)
	if !ok {
		return false
	}
	extension, ok := index.X.(*ast.SelectorExpr)
	if !ok || extension.Sel.Name != "Extension" {
		return false
	}
	of, ok := index.Index.(*ast.Ident)
	return ok && of.Name == spec.Name.Name
}

// snakeCase returns PlayerShip as player_ship, as files are named.
func snakeCase(name string) string {
	var b strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// importableName returns the name that the Go files of a directory are built
// under when they say package main, which cannot be imported: the name of
// the directory, as far as it is one for a package.
func importableName(dir string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(filepath.Base(dir)) {
		if unicode.IsLetter(r) || r == '_' || (unicode.IsDigit(r) && b.Len() > 0) {
			b.WriteRune(r)
		}
	}
	if name := b.String(); name != "" && name != "main" && !token.IsKeyword(name) {
		return name
	}
	return "graphics"
}

// renamePackage calls write for each Go file of the directory, with what it
// says once its package clause names the package name: nothing else of the
// file changes, so that what the compiler reports is where it is.
func renamePackage(dir, name string, write func(file, renamed string) error) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, data, parser.PackageClauseOnly)
		if err != nil {
			continue // the build reports it.
		}
		was := file.Name.Name
		if was != "main" && was != "main_test" {
			continue
		}
		at := fset.Position(file.Name.Pos()).Offset
		renamed := string(data[:at]) + name + strings.TrimPrefix(was, "main") + string(data[at+len(was):])
		if err := write(path, renamed); err != nil {
			return err
		}
	}
	return nil
}

// overlayName is the name of the project's overlay, among those of others.
func overlayName() string {
	sum := sha256.Sum256([]byte(Directory))
	return hex.EncodeToString(sum[:8])
}

// RefreshScripts generates the Go files of the project in the directory
// again, for a build that is told of them already (see tooling.SetOverlay).
func RefreshScripts(wd string) error {
	Directory = wd
	GraphicsDirectory = filepath.Join(wd, "graphics")
	if sharedLayout(wd) {
		GraphicsDirectory = wd
	}
	generated, err := GenerateScripts()
	if err != nil {
		return err
	}
	tooling.SetOverlay(overlayName(), generated)
	return nil
}
