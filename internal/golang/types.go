//go:build editor

package golang

import (
	"bufio"
	"errors"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"graphics.gd/classdb/ScriptLanguageExtension"
)

// What the editor is told of a script with the types of the project known:
// the errors the compiler would report, what a value has to select, and
// where a name is declared. The package of the script is checked from its
// source, with the file the editor has open as it is in the editor, and what
// it imports is read as the compiler left it when the project was last
// built: gd lists where (see reloadsListExports in the startup package), for
// the build that the editor reloads.

// checker reads the packages that a project imports. They are kept until
// the project is built again.
var checker struct {
	sync.Mutex

	list     string    // the file that lists the export data of each package
	modified time.Time // when it was written
	exports  map[string]string
	fset     *token.FileSet
	packages types.Importer
	checks   int
}

var errNotBuilt = errors.New("not built yet")

// exportsFor returns the list of export data that gd wrote for the project
// that has the given directory.
func exportsFor(dir string) string {
	for {
		for _, name := range []string{".godot/library.wasm.exports", "library.wasm.exports", "graphics/library.wasm.exports"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return filepath.Join(dir, name)
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// importerFor returns what reads the packages imported in a directory, and
// the file set that has their positions, or nil if the project is yet to be
// built.
func importerFor(dir string) (types.Importer, *token.FileSet) {
	list := exportsFor(dir)
	if list == "" {
		return nil, nil
	}
	stat, err := os.Stat(list)
	if err != nil {
		return nil, nil
	}
	// the positions of every file that is checked are added to the file set:
	// it is begun again every so often.
	if checker.checks++; checker.list != list || !checker.modified.Equal(stat.ModTime()) || checker.checks > 500 {
		file, err := os.Open(list)
		if err != nil {
			return nil, nil
		}
		defer file.Close()
		exports := make(map[string]string)
		for lines := bufio.NewScanner(file); lines.Scan(); {
			if pkg, data, ok := strings.Cut(lines.Text(), "="); ok && data != "" {
				exports[pkg] = data
			}
		}
		checker.list, checker.modified, checker.exports, checker.checks = list, stat.ModTime(), exports, 0
		checker.fset = token.NewFileSet()
		checker.packages = importer.ForCompiler(checker.fset, "gc", func(path string) (io.ReadCloser, error) {
			data, ok := exports[path]
			if !ok {
				return nil, errNotBuilt
			}
			return os.Open(data)
		})
	}
	return checker.packages, checker.fset
}

// analysis is a package that has been checked, for one of its files.
type analysis struct {
	fset *token.FileSet
	pkg  *types.Package
	info *types.Info
	file *ast.File // the one that was asked about
	name string
	errs []types.Error
}

// analyse checks the package that the named file is in, with the given code
// as that file. It returns nil if that can not be done.
func analyse(name, code string) *analysis {
	dir := filepath.Dir(name)
	packages, fset := importerFor(dir)
	if packages == nil {
		return nil
	}
	a := &analysis{fset: fset, name: name}
	a.file, _ = parser.ParseFile(fset, name, code, parser.SkipObjectResolution)
	if a.file == nil || !a.file.FileStart.IsValid() {
		return nil
	}
	files := []*ast.File{a.file}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		other := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(other, ".go") || strings.HasSuffix(other, "_test.go") || other == filepath.Base(name) {
			continue
		}
		if match, err := build.Default.MatchFile(dir, other); err != nil || !match {
			continue
		}
		if file, _ := parser.ParseFile(fset, filepath.Join(dir, other), nil, parser.SkipObjectResolution); file != nil && file.Name.Name == a.file.Name.Name {
			files = append(files, file)
		}
	}
	a.info = &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Defs:  make(map[*ast.Ident]types.Object),
		Uses:  make(map[*ast.Ident]types.Object),
	}
	config := types.Config{Importer: packages, Error: func(err error) {
		if err, ok := err.(types.Error); ok {
			a.errs = append(a.errs, err)
		}
	}}
	a.pkg, _ = config.Check(a.file.Name.Name, fset, files, a.info)
	if a.pkg == nil {
		return nil
	}
	return a
}

// at returns the position of an offset in the file that was asked about.
func (a *analysis) at(offset int) token.Pos { return a.file.FileStart + token.Pos(offset) }

// typeErrors returns what the compiler would say of the named file.
func typeErrors(name, code string) ([]problem, bool) {
	checker.Lock()
	defer checker.Unlock()
	a := analyse(name, code)
	if a == nil {
		return nil, false
	}
	var problems []problem
	for _, err := range a.errs {
		// a package that is imported for the first time is read once the
		// project has been built with it.
		if strings.Contains(err.Msg, errNotBuilt.Error()) {
			continue
		}
		if position := a.fset.Position(err.Pos); position.Filename == name {
			problems = append(problems, problem{position.Line, position.Column, err.Msg})
		}
	}
	return problems, true
}

func kindOf(obj types.Object) ScriptLanguageExtension.CodeCompletionKind {
	switch obj := obj.(type) {
	case *types.Func, *types.Builtin:
		return ScriptLanguageExtension.CodeCompletionKindFunction
	case *types.Const, *types.Nil:
		return ScriptLanguageExtension.CodeCompletionKindConstant
	case *types.TypeName, *types.PkgName:
		return ScriptLanguageExtension.CodeCompletionKindClass
	case *types.Var:
		if obj.IsField() {
			return ScriptLanguageExtension.CodeCompletionKindMember
		}
	}
	return ScriptLanguageExtension.CodeCompletionKindVariable
}

// typeComplete returns what could be written where the code is cut in two,
// and the function whose arguments are being written there, if one is.
func typeComplete(name, before, after string) (candidates []candidate, hint string, ok bool) {
	checker.Lock()
	defer checker.Unlock()
	// a name stands where the caret is, to be found again.
	a := analyse(name, before+"_"+after)
	if a == nil {
		return nil, "", false
	}
	at := a.at(len(before))
	var (
		stack, parents []ast.Node
		target         *ast.Ident
	)
	ast.Inspect(a.file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, node)
		if ident, ok := node.(*ast.Ident); ok && ident.End() == at+1 && target == nil {
			target, parents = ident, slices.Clone(stack)
		}
		return true
	})
	if target == nil {
		return nil, "", false
	}
	short := func(pkg *types.Package) string { return pkg.Name() }
	for _, parent := range slices.Backward(parents) {
		call, ok := parent.(*ast.CallExpr)
		if !ok || call.Lparen >= at || (call.Rparen.IsValid() && call.Rparen < at) {
			continue
		}
		if signature, ok := a.info.Types[call.Fun].Type.(*types.Signature); ok {
			var text strings.Builder
			ast.Inspect(call.Fun, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.SelectorExpr:
					text.WriteString(node.Sel.Name)
					return false
				case *ast.Ident:
					text.WriteString(node.Name)
				}
				return true
			})
			hint = text.String() + strings.TrimPrefix(types.TypeString(signature, short), "func")
		}
		break
	}
	seen := map[string]bool{target.Name: true, "_": true}
	add := func(obj types.Object, local bool) {
		if seen[obj.Name()] || (!obj.Exported() && obj.Pkg() != a.pkg && obj.Pkg() != nil) {
			return
		}
		seen[obj.Name()] = true
		_, call := obj.Type().Underlying().(*types.Signature)
		if _, builtin := obj.(*types.Builtin); builtin {
			call = true
		}
		if _, isType := obj.(*types.TypeName); isType {
			call = false
		}
		candidates = append(candidates, candidate{kindOf(obj), obj.Name(), call, local})
	}
	if selector, ok := parents[max(len(parents)-2, 0)].(*ast.SelectorExpr); ok && selector.Sel == target {
		if ident, ok := selector.X.(*ast.Ident); ok {
			if pkg, ok := a.info.Uses[ident].(*types.PkgName); ok {
				scope := pkg.Imported().Scope()
				for _, name := range scope.Names() {
					add(scope.Lookup(name), false)
				}
				return candidates, hint, true
			}
		}
		selected := a.info.Types[selector.X].Type
		if selected == nil || selected == types.Typ[types.Invalid] {
			return nil, hint, false
		}
		// the fields, those of what is embedded after its own.
		visited := make(map[types.Type]bool)
		level := []types.Type{selected}
		for len(level) > 0 {
			var next []types.Type
			for _, t := range level {
				if pointer, ok := t.Underlying().(*types.Pointer); ok {
					t = pointer.Elem()
				}
				if visited[t] {
					continue
				}
				visited[t] = true
				if structure, ok := t.Underlying().(*types.Struct); ok {
					for field := range structure.Fields() {
						add(field, field.Pkg() == a.pkg)
						if field.Embedded() {
							next = append(next, field.Type())
						}
					}
				}
			}
			level = next
		}
		for _, t := range []types.Type{selected, types.NewPointer(selected)} {
			if _, pointer := selected.Underlying().(*types.Pointer); pointer && t != selected {
				continue
			}
			if _, iface := selected.Underlying().(*types.Interface); iface && t != selected {
				continue
			}
			for method := range types.NewMethodSet(t).Methods() {
				add(method.Obj(), method.Obj().Pkg() == a.pkg)
			}
		}
		return candidates, hint, true
	}
	// every name that can be seen from here.
	scope := a.pkg.Scope().Innermost(at)
	if scope == nil {
		scope = a.pkg.Scope()
	}
	for ; scope != nil; scope = scope.Parent() {
		inside := scope != types.Universe && scope != a.pkg.Scope() && scope.Parent() != a.pkg.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			if inside && obj.Pos() > at {
				continue // declared further on.
			}
			add(obj, scope != types.Universe)
		}
	}
	return candidates, hint, len(candidates) > 0
}

// typeLookup returns where the name at an offset of the code is declared.
func typeLookup(name, code string, offset int) (definition, bool) {
	checker.Lock()
	defer checker.Unlock()
	a := analyse(name, code)
	if a == nil {
		return definition{}, false
	}
	at := a.at(offset)
	var target *ast.Ident
	ast.Inspect(a.file, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && ident.Pos() <= at && at <= ident.End() {
			target = ident
		}
		return target == nil
	})
	if target == nil {
		return definition{}, false
	}
	obj := a.info.Uses[target]
	if obj == nil {
		obj = a.info.Defs[target]
	}
	if obj == nil {
		return definition{}, false
	}
	if pkg, ok := obj.(*types.PkgName); ok {
		return definition{Package: pkg.Imported().Path()}, true
	}
	if obj.Pkg() == nil {
		return definition{}, false
	}
	position := a.fset.Position(obj.Pos())
	_, function := obj.(*types.Func)
	return definition{
		Package: obj.Pkg().Path(), Name: obj.Name(), File: position.Filename, Line: position.Line,
		Local: obj.Pkg() == a.pkg, Func: function,
	}, true
}
