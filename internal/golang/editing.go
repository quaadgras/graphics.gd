//go:build editor

package golang

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"graphics.gd/classdb"
	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/ProjectSettings"
	"graphics.gd/classdb/Resource"
	"graphics.gd/classdb/Script"
	"graphics.gd/classdb/ScriptLanguageExtension"
	"graphics.gd/variant/Error"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/String"
)

// This file and the others of the editor build tag are what the language
// does for the editor, which gd builds a project with the tag for: a
// project that is run or exported is not made to carry Go's parser, its
// formatter and its type checker (see editor_off.go).

// registerEditor registers the classes that are the editor's.
func registerEditor() {
	classdb.Register[highlighter]()
	classdb.Register[plugin]()
}

// What the editor asks of the language as a script is written: new scripts
// from templates, the errors of a script, where its functions are, a
// function for a signal to call, how its lines are indented, what a name in
// it is, and what could be written next. They are answered from the text of
// the one file, with Go's parser: nothing here knows the types of the
// project, as the compiler does.

// cursor is the character that the editor puts in the code where the caret
// is, when it asks what is there.
const cursor = "￿"

// parsed is a file of Go source, as much of it as could be parsed.
type parsed struct {
	fset *token.FileSet
	file *ast.File
	err  error
}

func parse(name, code string) parsed {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, code, parser.SkipObjectResolution|parser.ParseComments)
	return parsed{fset, file, err}
}

func (p parsed) line(pos token.Pos) int { return p.fset.Position(pos).Line }

// class returns the name of the script's class and of the class it extends:
// the first struct of the file that embeds another package's Extension.
func (p parsed) class() (name, base string, fields *ast.FieldList) {
	if p.file == nil {
		return "", "", nil
	}
	for _, decl := range p.file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			spec := spec.(*ast.TypeSpec)
			structure, ok := spec.Type.(*ast.StructType)
			if !ok || structure.Fields == nil {
				continue
			}
			for _, field := range structure.Fields.List {
				if len(field.Names) > 0 {
					continue
				}
				embedded := field.Type
				if index, ok := embedded.(*ast.IndexExpr); ok {
					embedded = index.X
				}
				if selector, ok := embedded.(*ast.SelectorExpr); ok && selector.Sel.Name == "Extension" {
					if pkg, ok := selector.X.(*ast.Ident); ok {
						return spec.Name.Name, pkg.Name, structure.Fields
					}
				}
			}
		}
	}
	return "", "", nil
}

// receiver returns the name of the type that a method is declared on.
func receiver(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	expr := fn.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if index, ok := expr.(*ast.IndexExpr); ok {
		expr = index.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// exported returns the name of the Go method that the engine calls by the
// given name: _on_button_pressed is OnButtonPressed.
func exported(method string) string {
	return String.ToPascalCase(strings.TrimLeft(method, "_"))
}

/* with the types of the project */

// problem is something the compiler would say of a script.
type problem struct {
	line, column int
	message      string
}

// candidate is a name that could be written where the caret is.
type candidate struct {
	kind  ScriptLanguageExtension.CodeCompletionKind
	name  string
	call  bool // it is called, as a function is
	local bool // it is the project's own
}

// definition is where a name is declared.
type definition struct {
	Package string // the path of the package it is declared in
	Name    string // empty for the package itself
	File    string
	Line    int
	Local   bool // in the package of the script
	Func    bool
}

// source returns the file that a script of the project is.
func sourceOf(path string) string {
	if !strings.HasPrefix(path, "res://") {
		return path
	}
	return filepath.FromSlash(ProjectSettings.GlobalizePath(path))
}

// builtin has the packages of graphics.gd/variant that the editor's help
// has a page for, by the same name.
var builtin = map[string]bool{
	"Vector2": true, "Vector2i": true, "Vector3": true, "Vector3i": true, "Vector4": true, "Vector4i": true,
	"Rect2": true, "Rect2i": true, "Transform2D": true, "Transform3D": true, "Basis": true, "Quaternion": true,
	"Plane": true, "AABB": true, "Projection": true, "Color": true, "Callable": true, "Signal": true,
	"Dictionary": true, "Array": true, "NodePath": true, "RID": true, "String": true,
}

// defined returns what the editor is to show for a name that is declared
// somewhere: the line of a script for the project's own, and the engine's
// documentation for what graphics.gd has of the engine's.
func (l *Language) defined(def definition, path string) (ScriptLanguageExtension.Code, bool) {
	result := ScriptLanguageExtension.Code{Location: -1}
	if def.Local {
		result.Type, result.Location = int(ScriptLanguageExtension.LookupResultScriptLocation), def.Line
		if def.File != sourceOf(path) {
			result.ScriptPath = l.resource(def.File)
			if !strings.HasPrefix(result.ScriptPath, "res://") {
				return result, false
			}
			result.Script = Resource.Load[Script.Instance](result.ScriptPath)
		}
		return result, true
	}
	if class, ok := strings.CutPrefix(def.Package, "graphics.gd/variant/"); ok && builtin[class] {
		result.Type, result.ClassName = int(ScriptLanguageExtension.LookupResultClass), class
		return result, true
	}
	class, ok := strings.CutPrefix(def.Package, "graphics.gd/classdb/")
	if !ok {
		return result, false
	}
	class, _, _ = strings.Cut(class, "/")
	result.Type, result.ClassName = int(ScriptLanguageExtension.LookupResultClass), class
	// the generated source says what of the engine's each declaration is,
	// in a comment at the end of its line: //gd:Node2D.set_position
	if data, err := os.ReadFile(def.File); err == nil && def.Name != "" {
		lines := strings.SplitN(string(data), "\n", def.Line+1)
		if len(lines) >= def.Line {
			if _, tag, ok := strings.Cut(lines[def.Line-1], "//gd:"); ok {
				tag, _, _ = strings.Cut(tag, " ")
				if of, member, ok := strings.Cut(strings.TrimSpace(tag), "."); ok && ClassDB.ClassExists(of) {
					result.ClassName, result.ClassMember = of, member
					result.Type = int(ScriptLanguageExtension.LookupResultClassMethod)
					// what gets or sets a property is documented with it.
					for _, prefix := range []string{"set_", "get_", "is_"} {
						if property, ok := strings.CutPrefix(member, prefix); ok && (ClassDB.ClassGetPropertyGetter(of, property) == member || ClassDB.ClassGetPropertySetter(of, property) == member) {
							result.ClassMember, result.Type = property, int(ScriptLanguageExtension.LookupResultClassProperty)
						}
					}
				}
			}
		}
	}
	return result, ClassDB.ClassExists(result.ClassName)
}

/* templates */

const (
	templateNode = `package main

import (
	"graphics.gd/classdb/_BASE_"
	"graphics.gd/variant/Float"
)

type _CLASS_ struct {
	_BASE_.Extension[_CLASS_]
}

// Ready is called when the node enters the scene tree for the first time.
func (self *_CLASS_) Ready() {
}

// Process is called every frame: delta is the time since the previous frame.
func (self *_CLASS_) Process(delta Float.X) {
}
`
	templateEmpty = `package main

import "graphics.gd/classdb/_BASE_"

type _CLASS_ struct {
	_BASE_.Extension[_CLASS_]
}
`
)

func (*Language) IsUsingTemplates() bool { return true }

// GetBuiltInTemplates returns the templates there are for scripts of a
// class, which the editor offers for the classes that inherit it too.
func (*Language) GetBuiltInTemplates(obj string) []ScriptLanguageExtension.Template {
	switch obj {
	case "Node":
		return []ScriptLanguageExtension.Template{{
			Inherit: "Node", Name: "Default", Content: templateNode, ID: 0,
			Description: "Base template for Node with default Godot cycle methods",
		}}
	case "Object":
		return []ScriptLanguageExtension.Template{{
			Inherit: "Object", Name: "Empty", Content: templateEmpty, ID: 0,
			Description: "Empty template suitable for all Objects",
		}}
	}
	return nil
}

func (*Language) MakeTemplate(template string, class_name string, base_class_name string) Script.Instance {
	if template == "" {
		template = templateEmpty
	}
	// the class is named for the file, which need not be a name in Go.
	name := []rune(String.ToPascalCase(class_name))
	name = slices.DeleteFunc(name, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(name) == 0 || !unicode.IsUpper(name[0]) {
		name = append([]rune("Script"), name...)
	}
	script := new(GoScript)
	script.source = strings.NewReplacer("_CLASS_", string(name), "_BASE_", base_class_name).Replace(template)
	return script.AsScript()
}

// ValidatePath returns what is wrong with a path for a new script, if
// anything is: Go leaves some files out of a build for their names.
func (*Language) ValidatePath(file string) string {
	name := path.Base(file)
	switch {
	case strings.HasSuffix(name, "_test.go"):
		return "Go builds files that end with _test.go for its tests only"
	case strings.HasPrefix(name, "_") || strings.HasPrefix(name, "."):
		return "Go ignores files that begin with _ or ."
	}
	return ""
}

/* errors and functions */

// Validate is called by the editor as a script is edited: the errors are
// those of the file's syntax, which the editor marks in the script as they
// are made (what the compiler says of the whole project is in the editor's
// output when the project is built), and the functions are for the list of
// them that the editor keeps beside the script.
func (*Language) Validate(script string, path string, validate_functions bool, validate_errors bool, validate_warnings bool, validate_safe_lines bool) ScriptLanguageExtension.Validation {
	source := parse(path, script)
	result := ScriptLanguageExtension.Validation{Valid: source.err == nil}
	if list, ok := source.err.(scanner.ErrorList); ok {
		for _, e := range list {
			result.Errors = append(result.Errors, ScriptLanguageExtension.ValidationError{
				Line: e.Pos.Line, Column: e.Pos.Column, Message: e.Msg, Path: path,
			})
		}
	}
	if source.err == nil && validate_errors {
		// and what the compiler would say of it, if the project has been
		// built for its types to be known.
		problems, _ := typeErrors(sourceOf(path), script)
		for _, problem := range problems {
			result.Errors = append(result.Errors, ScriptLanguageExtension.ValidationError{
				Line: problem.line, Column: problem.column, Message: problem.message, Path: path,
			})
		}
		result.Valid = len(problems) == 0
	}
	if source.file != nil {
		for _, decl := range source.file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				result.Functions = append(result.Functions, fn.Name.Name+":"+strconv.Itoa(source.line(fn.Pos())))
			}
		}
	}
	return result
}

// FindFunction returns the line of the function that the engine calls by
// the given name, or -1 if the code has none.
func (l *Language) FindFunction(function string, code string) int {
	source := parse("", code)
	// the editor goes on to ask for a function of this script to be made,
	// without saying which script: see MakeFunction.
	l.receiver, _, _ = source.class()
	if source.file == nil {
		return -1
	}
	for _, decl := range source.file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && (fn.Name.Name == function || fn.Name.Name == exported(function)) {
			return source.line(fn.Pos())
		}
	}
	return -1
}

func (*Language) CanMakeFunction() bool { return true }

// MakeFunction returns the source of a function for a signal to call, as a
// method of the script that the editor last looked for a function in. Each
// of its arguments is "name:Type", in the engine's names for the types.
func (l *Language) MakeFunction(class_name string, function_name string, function_args []string) string {
	if class_name == "" {
		class_name = l.receiver
	}
	if class_name == "" {
		class_name = "Script"
	}
	var params []string
	for i, arg := range function_args {
		name, kind, _ := strings.Cut(arg, ":")
		name = strings.TrimSpace(name)
		if name == "" || token.IsKeyword(name) || !token.IsIdentifier(name) {
			name = "arg" + strconv.Itoa(i)
		}
		params = append(params, name+" "+goType(strings.TrimSpace(kind)))
	}
	return "func (self *" + class_name + ") " + exported(function_name) + "(" + strings.Join(params, ", ") + ") {\n}\n"
}

// goType returns the Go type for a type of the engine's, by its name. The
// classes and the engine's own value types are in packages that the script
// has to import.
func goType(kind string) string {
	switch kind {
	case "", "Variant":
		return "any"
	case "bool":
		return "bool"
	case "int":
		return "int"
	case "float":
		return "float64"
	case "String", "StringName", "NodePath":
		return "string"
	case "Array":
		return "[]any"
	case "Dictionary":
		return "map[any]any"
	case "Vector2", "Vector3", "Vector4":
		return kind + "." + strings.Repeat("XYZW", 1)[:int(kind[len(kind)-1]-'0')]
	case "Color":
		return "Color.RGBA"
	}
	if ClassDB.ClassExists(kind) {
		return kind + ".Instance"
	}
	return "any"
}

/* indentation */

// AutoIndentCode returns the code with its lines from one to another (both
// counted from zero) indented as gofmt indents them. The editor takes the
// lines back by their numbers, so no line is added or taken away: gofmt's
// own result is what is returned when it has as many lines.
func (*Language) AutoIndentCode(code string, from_line int, to_line int) string {
	lines := strings.Split(code, "\n")
	if formatted, err := format.Source([]byte(code)); err == nil {
		if strings.Count(string(formatted), "\n") == len(lines)-1 || strings.Count(strings.TrimSuffix(string(formatted), "\n"), "\n") == len(lines)-1 {
			result := strings.Split(strings.TrimSuffix(string(formatted), "\n"), "\n")
			for len(result) < len(lines) {
				result = append(result, "")
			}
			for i := max(from_line, 0); i <= to_line && i < len(lines); i++ {
				lines[i] = result[i]
			}
			return strings.Join(lines, "\n")
		}
	}
	// by how deep in brackets each line starts.
	var (
		lexer  scanner.Scanner
		fset   = token.NewFileSet()
		file   = fset.AddFile("", fset.Base(), len(code))
		depth  = make([]int, len(lines)+1)
		inside = make([]bool, len(lines)+1) // a line that starts inside a string or a comment
		level  = 0
		last   = 0
	)
	lexer.Init(file, []byte(code), nil, scanner.ScanComments)
	for {
		pos, tok, lit := lexer.Scan()
		if tok == token.EOF {
			break
		}
		line := file.Line(pos) - 1
		for last < line && last < len(lines) {
			last++
			depth[last] = level
		}
		switch tok {
		case token.LBRACE, token.LPAREN, token.LBRACK:
			level++
		case token.RBRACE, token.RPAREN, token.RBRACK:
			level = max(level-1, 0)
			if strings.TrimSpace(lines[line])[0] == tok.String()[0] && strings.HasPrefix(strings.TrimSpace(lines[line]), tok.String()) && file.Offset(pos) == lineStart(lines, line)+len(lines[line])-len(strings.TrimLeft(lines[line], " \t")) {
				depth[line] = level // a line that begins by closing is at the level it closes to.
			}
		case token.CASE, token.DEFAULT:
			if file.Offset(pos) == lineStart(lines, line)+len(lines[line])-len(strings.TrimLeft(lines[line], " \t")) {
				depth[line] = max(level-1, 0)
			}
		case token.STRING, token.COMMENT:
			for more := 1; more <= strings.Count(lit, "\n") && line+more < len(lines); more++ {
				inside[line+more] = true
			}
		}
	}
	for last < len(lines)-1 {
		last++
		depth[last] = level
	}
	for i := max(from_line, 0); i <= to_line && i < len(lines); i++ {
		if trimmed := strings.TrimLeft(lines[i], " \t"); !inside[i] {
			lines[i] = ""
			if trimmed != "" {
				lines[i] = strings.Repeat("\t", depth[i]) + trimmed
			}
		}
	}
	return strings.Join(lines, "\n")
}

func lineStart(lines []string, line int) int {
	offset := 0
	for _, text := range lines[:line] {
		offset += len(text) + 1
	}
	return offset
}

/* what a name is */

// LookupCode says what a name in the code is, for the editor to go to: a
// class of the engine's and a method of the class that the script extends
// are in the editor's documentation, and what the file declares is a line
// of it.
func (l *Language) LookupCode(code string, symbol string, path string, owner Object.Instance) ScriptLanguageExtension.Code {
	if offset := strings.Index(code, cursor); offset >= 0 {
		if def, ok := typeLookup(sourceOf(path), strings.Replace(code, cursor, "", 1), offset); ok {
			if result, ok := l.defined(def, path); ok {
				return result
			}
		}
	}
	if ClassDB.ClassExists(symbol) {
		return ScriptLanguageExtension.Code{Type: int(ScriptLanguageExtension.LookupResultClass), ClassName: symbol, Location: -1}
	}
	source := parse(path, strings.ReplaceAll(code, cursor, ""))
	if source.file != nil {
		for _, decl := range source.file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Name.Name == symbol {
					return ScriptLanguageExtension.Code{Type: int(ScriptLanguageExtension.LookupResultScriptLocation), ScriptPath: path, Location: source.line(decl.Pos())}
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					var names []*ast.Ident
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						names = []*ast.Ident{spec.Name}
					case *ast.ValueSpec:
						names = spec.Names
					}
					for _, name := range names {
						if name.Name == symbol {
							return ScriptLanguageExtension.Code{Type: int(ScriptLanguageExtension.LookupResultScriptLocation), ScriptPath: path, Location: source.line(name.Pos())}
						}
					}
				}
			}
		}
	}
	// a method of the class the script extends, or of one that it inherits:
	// SetPosition is set_position.
	if _, base, _ := source.class(); base != "" {
		method := String.ToSnakeCase(symbol)
		for class := base; class != ""; class = ClassDB.GetParentClass(class) {
			for _, name := range []string{method, "get_" + method, "is_" + method} {
				if ClassDB.ClassHasMethod(class, name, true) {
					return ScriptLanguageExtension.Code{Type: int(ScriptLanguageExtension.LookupResultClassMethod), ClassName: class, ClassMember: name, Location: -1}
				}
			}
		}
	}
	return ScriptLanguageExtension.Code{Result: Error.Unavailable, Location: -1}
}

/* what could be written next */

var keywords = []string{"break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var"}

var builtins = []string{"append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "panic", "print", "println", "real", "recover"}

// CompleteCode returns what could be written where the caret is. After the
// name of the method's receiver it is the fields and methods of the script,
// and the classes it can be taken as; anywhere else that is not after a dot,
// it is the names in the file and Go's own.
func (*Language) CompleteCode(code string, path string, owner Object.Instance) ScriptLanguageExtension.Completion {
	var result ScriptLanguageExtension.Completion
	before, after, found := strings.Cut(code, cursor)
	if !found {
		return result
	}
	option := func(kind ScriptLanguageExtension.CodeCompletionKind, text string, location ScriptLanguageExtension.CodeCompletionLocation) {
		for _, existing := range result.Options {
			if existing.Display == text {
				return
			}
		}
		choice := ScriptLanguageExtension.CompletionOption{Kind: kind, Display: text, InsertText: text, Location: location}
		choice.FontColor.R, choice.FontColor.G, choice.FontColor.B, choice.FontColor.A = 1, 1, 1, 1
		result.Options = append(result.Options, choice)
	}
	// the word being written, and what is before it.
	word := len(before)
	for word > 0 {
		r, size := utf8.DecodeLastRuneInString(before[:word])
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		word -= size
	}
	if candidates, hint, ok := typeComplete(sourceOf(path), before, after); ok {
		result.CallHint = hint
		for _, candidate := range candidates {
			location := ScriptLanguageExtension.LocationOther
			if candidate.local {
				location = ScriptLanguageExtension.LocationLocal
			}
			option(candidate.kind, candidate.name, location)
			if candidate.call && !strings.HasPrefix(after, "(") {
				result.Options[len(result.Options)-1].InsertText += "("
			}
		}
		if strings.HasSuffix(before[:word], ".") {
			return result
		}
		for _, keyword := range keywords {
			option(ScriptLanguageExtension.CodeCompletionKindKeyword, keyword, ScriptLanguageExtension.LocationOther)
		}
		return result
	}
	// the caret is where a name goes, for the parser.
	source := parse(path, before+"_"+after)
	name, base, fields := source.class()
	if strings.HasSuffix(before[:word], ".") {
		object := strings.TrimSuffix(before[:word], ".")
		start := len(object)
		for start > 0 {
			r, size := utf8.DecodeLastRuneInString(object[:start])
			if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				break
			}
			start -= size
		}
		object = object[start:]
		if object == "" || source.file == nil || (start > 0 && object != "" && strings.HasSuffix(before[:len(before[:word])-1-len(object)], ".")) {
			return result
		}
		// is it the receiver of the method that the caret is in?
		offset := token.Pos(source.fset.File(source.file.Pos()).Base() + len(before))
		for _, decl := range source.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Pos() > offset || offset > fn.End() || receiver(fn) != name || name == "" {
				continue
			}
			if names := fn.Recv.List[0].Names; len(names) != 1 || names[0].Name != object {
				continue
			}
			for _, field := range fields.List {
				for _, name := range field.Names {
					option(ScriptLanguageExtension.CodeCompletionKindMember, name.Name, ScriptLanguageExtension.LocationLocal)
				}
			}
			for _, decl := range source.file.Decls {
				if method, ok := decl.(*ast.FuncDecl); ok && receiver(method) == name {
					option(ScriptLanguageExtension.CodeCompletionKindFunction, method.Name.Name, ScriptLanguageExtension.LocationLocal)
				}
			}
			for class := base; class != "" && ClassDB.ClassExists(class); class = ClassDB.GetParentClass(class) {
				option(ScriptLanguageExtension.CodeCompletionKindFunction, "As"+class, ScriptLanguageExtension.LocationParentMask)
			}
		}
		return result
	}
	if source.file != nil {
		// names that are not written by themselves: the package's, those
		// of methods and fields, and the one that stands for the caret.
		apart := map[*ast.Ident]bool{source.file.Name: true}
		ast.Inspect(source.file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.FuncDecl:
				if node.Recv == nil {
					option(ScriptLanguageExtension.CodeCompletionKindFunction, node.Name.Name, ScriptLanguageExtension.LocationLocal)
				}
				apart[node.Name] = true
			case *ast.StructType:
				for _, field := range node.Fields.List {
					for _, name := range field.Names {
						apart[name] = true
					}
				}
			case *ast.TypeSpec:
				option(ScriptLanguageExtension.CodeCompletionKindClass, node.Name.Name, ScriptLanguageExtension.LocationLocal)
			case *ast.ImportSpec:
				pkg := ""
				if node.Name != nil {
					pkg = node.Name.Name
				} else if unquoted, err := strconv.Unquote(node.Path.Value); err == nil {
					pkg = unquoted[strings.LastIndex(unquoted, "/")+1:]
				}
				if token.IsIdentifier(pkg) && pkg != "_" {
					option(ScriptLanguageExtension.CodeCompletionKindClass, pkg, ScriptLanguageExtension.LocationOtherUserCode)
				}
			case *ast.SelectorExpr:
				ast.Inspect(node.X, func(inner ast.Node) bool {
					if ident, ok := inner.(*ast.Ident); ok && ident.Name != "_" {
						option(ScriptLanguageExtension.CodeCompletionKindVariable, ident.Name, ScriptLanguageExtension.LocationLocal)
					}
					return true
				})
				return false // what is after a dot is not a name by itself.
			case *ast.Ident:
				if node.Name != "_" && !apart[node] && node.Name != before[word:]+"_" {
					option(ScriptLanguageExtension.CodeCompletionKindVariable, node.Name, ScriptLanguageExtension.LocationLocal)
				}
			}
			return true
		})
	}
	for _, keyword := range keywords {
		option(ScriptLanguageExtension.CodeCompletionKindKeyword, keyword, ScriptLanguageExtension.LocationOther)
	}
	for name, color := range predeclared {
		kind := ScriptLanguageExtension.CodeCompletionKindClass
		if color == colorKeyword {
			kind = ScriptLanguageExtension.CodeCompletionKindConstant
		}
		option(kind, name, ScriptLanguageExtension.LocationOther)
	}
	for _, builtin := range builtins {
		option(ScriptLanguageExtension.CodeCompletionKindFunction, builtin, ScriptLanguageExtension.LocationOther)
	}
	return result
}
