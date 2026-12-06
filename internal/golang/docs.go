//go:build editor

package golang

import (
	"go/ast"
	"go/printer"
	"reflect"
	"slices"
	"strings"

	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/ScriptExtension"
	"graphics.gd/classdb/ScriptLanguageExtension"
	"graphics.gd/internal/gdclass"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/String"
)

// documentation returns what the source of a script says of its class, for
// the editor's help and for the tooltips of its inspector: the comments on
// the script's struct, on its exported fields (the properties) and on its
// exported methods, as go doc has them. The members are named as the engine
// knows them, which info has for a script that has been built.
func documentation(file, code string, info gdclass.ScriptInfo) []ScriptExtension.ClassDoc {
	source := parse(file, code)
	if source.file == nil {
		return nil
	}
	name, base, fields := source.class()
	if name == "" {
		return nil
	}
	doc := ScriptExtension.ClassDoc{Name: name, Inherits: base, IsScriptDoc: true, ScriptPath: file}
	if info.Name != "" {
		doc.Name, doc.Inherits = info.Name, info.Base
	}
	// the comment of the type, which may be on the declaration it is in.
	for _, decl := range source.file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			if spec, ok := spec.(*ast.TypeSpec); ok && spec.Name.Name == name {
				text := spec.Doc.Text()
				if text == "" && len(gen.Specs) == 1 {
					text = gen.Doc.Text()
				}
				// the help has the first paragraph above the rest.
				doc.BriefDescription, doc.Description, _ = strings.Cut(described(text), "\n")
			}
		}
	}
	written := func(expr ast.Expr) string {
		var text strings.Builder
		printer.Fprint(&text, source.fset, expr)
		return text.String()
	}
	for _, field := range fields.List {
		text := field.Doc.Text()
		if text == "" {
			text = field.Comment.Text()
		}
		for _, name := range field.Names {
			if !name.IsExported() {
				continue
			}
			doc.Properties = append(doc.Properties, ScriptExtension.PropertyDoc{
				Name: String.ToSnakeCase(name.Name), Type: engineType(written(field.Type)), Description: described(text),
			})
		}
	}
	for _, decl := range source.file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || receiver(fn) != name || !fn.Name.IsExported() {
			continue
		}
		method := ScriptExtension.MethodDoc{Name: String.ToSnakeCase(fn.Name.Name), Description: described(fn.Doc.Text()), ReturnType: "void"}
		if slices.Contains(info.Methods, "_"+method.Name) || lifecycle[fn.Name.Name] {
			method.Name = "_" + method.Name // one that the engine calls.
			method.Qualifiers = "virtual"
		}
		if fn.Type.Params != nil {
			for _, param := range fn.Type.Params.List {
				for _, name := range param.Names {
					method.Arguments = append(method.Arguments, ScriptExtension.ArgumentDoc{Name: name.Name, Type: engineType(written(param.Type))})
				}
			}
		}
		if results := fn.Type.Results; results != nil && len(results.List) > 0 {
			method.ReturnType = engineType(written(results.List[0].Type))
		}
		doc.Methods = append(doc.Methods, method)
	}
	return []ScriptExtension.ClassDoc{doc}
}

// lifecycle has the methods that the engine calls of any node, for a script
// that is yet to be built.
var lifecycle = map[string]bool{
	"Ready": true, "Process": true, "PhysicsProcess": true, "EnterTree": true, "ExitTree": true,
	"Input": true, "UnhandledInput": true, "UnhandledKeyInput": true, "ShortcutInput": true, "Draw": true,
}

// described returns a comment as the editor's help shows it: a paragraph to
// a line, with nothing in it taken for the help's own markup.
func described(comment string) string {
	var paragraphs []string
	for paragraph := range strings.SplitSeq(strings.TrimSpace(comment), "\n\n") {
		paragraphs = append(paragraphs, strings.Join(strings.Fields(paragraph), " "))
	}
	return strings.ReplaceAll(strings.Join(paragraphs, "\n"), "[", "[lb]")
}

// engineType returns the engine's name for a type that is written in Go, so
// that the help links to it: Node2D.Instance is Node2D, Vector2.XY Vector2.
func engineType(written string) string {
	switch written {
	case "bool":
		return "bool"
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return "int"
	case "float32", "float64", "Float.X", "Angle.Radians":
		return "float"
	case "string", "String.Readable":
		return "String"
	case "String.Name":
		return "StringName"
	case "any":
		return "Variant"
	case "error":
		return "Error"
	case "Color.RGBA":
		return "Color"
	}
	if pkg, name, ok := strings.Cut(written, "."); ok {
		switch {
		case name == "Instance", pkg == "Vector2" || pkg == "Vector3" || pkg == "Vector4",
			pkg == "Vector2i" || pkg == "Vector3i" || pkg == "Vector4i", pkg == "Rect2" || pkg == "Transform2D":
			return pkg
		}
	}
	return written
}

/* the language's own page of the editor's help: @Go */

// builtin is one of Go's built-in functions, as the help is to list it: the
// names of its arguments (the last of them any number of times, if it ends
// with ...) and the type of what it returns, int, float or any, if it
// returns anything.
type builtinFunction struct {
	name    string
	args    []string
	returns string
}

var builtinFunctions = []builtinFunction{
	{"append", []string{"slice", "elems..."}, "any"},
	{"cap", []string{"v"}, "int"},
	{"clear", []string{"t"}, ""},
	{"close", []string{"c"}, ""},
	{"complex", []string{"r", "i"}, "any"},
	{"copy", []string{"dst", "src"}, "int"},
	{"delete", []string{"m", "key"}, ""},
	{"imag", []string{"c"}, "float"},
	{"len", []string{"v"}, "int"},
	{"make", []string{"t", "size..."}, "any"},
	{"max", []string{"x", "y..."}, "any"},
	{"min", []string{"x", "y..."}, "any"},
	{"new", []string{"t"}, "any"},
	{"panic", []string{"v"}, ""},
	{"print", []string{"args..."}, ""},
	{"println", []string{"args..."}, ""},
	{"real", []string{"c"}, "float"},
	{"recover", nil, "any"},
}

// variant is a value of any type, as the engine is told of one.
func variantInfo(name string) Object.PropertyInfo {
	return Object.PropertyInfo{Name: name, Type: reflect.TypeFor[any](), Usage: int(ClassDB.PropertyUsageDefault | ClassDB.PropertyUsageNilIsVariant)}
}

// GetPublicFunctions returns the functions that are built into Go, which
// the editor's help lists on the page of the language.
func (*Language) GetPublicFunctions() []Object.MethodInfo {
	var functions []Object.MethodInfo
	for _, builtin := range builtinFunctions {
		function := Object.MethodInfo{Name: builtin.name}
		for _, arg := range builtin.args {
			if strings.HasSuffix(arg, "...") {
				function.Flags |= int(ClassDB.MethodFlagVararg)
				continue // the help has what any number of arguments are itself.
			}
			function.Args = append(function.Args, variantInfo(arg))
		}
		switch builtin.returns {
		case "int":
			function.ReturnValue.Type = reflect.TypeFor[int]()
		case "float":
			function.ReturnValue.Type = reflect.TypeFor[float64]()
		case "any":
			function.ReturnValue = variantInfo("")
		}
		functions = append(functions, function)
	}
	return functions
}

// GetPublicConstants returns the constants that are built into Go.
func (*Language) GetPublicConstants() []ScriptLanguageExtension.Constant {
	return []ScriptLanguageExtension.Constant{
		{Name: "true", Value: true}, {Name: "false", Value: false}, {Name: "iota", Value: 0}, {Name: "nil", Value: nil},
	}
}

// GetPublicAnnotations returns what Go has for the annotations of other
// languages, for a script: the gd tag of a field, which names the property
// the field is (or with - has it be no property).
func (*Language) GetPublicAnnotations() []Object.MethodInfo {
	return []Object.MethodInfo{{
		Name: "gd", Args: []Object.PropertyInfo{{Name: "name", Type: reflect.TypeFor[string]()}},
	}}
}
