// Command cpplinks writes the classes of classdb for the cpp build (see
// gdunsafe_cpp.go), in which a method of the engine's is called by its C++
// name and not through its method bind.
//
// It reads the engine that the program will be linked with, as cmd/cc has
// translated it, for what each class binds its methods to, and writes an
// overlay for the go command: the class.go files, with the calls replaced, and
// next to them the (empty) assembly that a package needs to declare functions
// that it links to. A method is called as before if there is a type in it that
// has no counterpart here: see argument and result.
//
// Usage:
//
//	go run ./internal/tool/cpplinks -engine dir -out dir [-classdb dir]
//
// The overlay is out/overlay.json. C++ names are read with c++filt. The
// directory of the engine is the one in the build cache that a build of it
// leaves its Go in, $GOCACHE/gd-cc/*, which has that of every configuration that
// was built (the editor, a template): what is bound in one of a file's
// translations only is not called directly, so the overlay is for all of them.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	engineDir  = flag.String("engine", "", "directory of the translated engine")
	classdbDir = flag.String("classdb", "classdb", "directory of the classes")
	outDir     = flag.String("out", "", "directory to write to")
	apiFile    = flag.String("api", "extension_api.json", "the engine's API description")
	explain    = flag.Bool("explain", false, "list what keeps methods from being called directly")
)

// function is a function of the engine's, as it is translated.
type function struct {
	params []string // the types of its parameters
	result string
}

// binding is what a method of a class is bound to.
type binding struct {
	symbol string
	result string // C++ types
	params []string
}

var (
	functions = make(map[string]function)
	bindings  = make(map[string]*binding) // by class and method, as Node3D.set_position
	counted   = make(map[string]bool)     // classes whose objects are reference counted
)

func main() {
	log.SetFlags(0)
	flag.Parse()
	if *engineDir == "" || *outDir == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := readAPI(); err != nil {
		log.Fatal(err)
	}
	if err := readEngine(); err != nil {
		log.Fatal(err)
	}
	if err := writeClasses(); err != nil {
		log.Fatal(err)
	}
}

// readAPI reads which classes are counted from the engine's API description.
func readAPI() error {
	data, err := os.ReadFile(*apiFile)
	if err != nil {
		return err
	}
	var api struct {
		Classes []struct {
			Name    string `json:"name"`
			Counted bool   `json:"is_refcounted"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(data, &api); err != nil {
		return fmt.Errorf("%s: %w", *apiFile, err)
	}
	for _, class := range api.Classes {
		counted[class.Name] = class.Counted
	}
	return nil
}

var (
	funcLine  = regexp.MustCompile(`^func (c_\w+)\((.*)\)( \S+)? \{$`)
	bindLine  = regexp.MustCompile(`(c__ZN7ClassDB11bind_method\w+)\(c23\.String\("(\w+)"\), &(g_\w+)`)
	nameLine  = regexp.MustCompile(`c__Z8D_METHOD\w+\(\w+, c23\.String\("(\w+)"`)
	debugLine = regexp.MustCompile(`(c__ZN7ClassDB11bind_methodI16MethodDefinition\w+)\(&\w+, &(g_\w+)`)
	pmfLine   = regexp.MustCompile(`(g_\w+)\.__pfn = fd_(c_\w+)$`)
	adjLine   = regexp.MustCompile(`(g_\w+)\.__adj = c23\.Long\(([^)]*)\)$`)
	inLine    = regexp.MustCompile(`^func c_(_ZN\w+)13_bind_methodsEv\(`)
)

// readEngine reads the translated engine's files.
func readEngine() error {
	files, err := filepath.Glob(filepath.Join(*engineDir, "*.go"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s has no translated files", *engineDir)
	}
	type bound struct{ class, method, template, pmf, file string }
	var found []bound
	pmfs := make(map[string]string)
	adjusted := make(map[string]bool)
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		lines := bufio.NewScanner(f)
		lines.Buffer(make([]byte, 1<<20), 1<<28)
		class, method := "", ""
		for lines.Scan() {
			line := lines.Text()
			switch {
			case strings.HasPrefix(line, "func "):
				class, method = "", ""
				if m := inLine.FindStringSubmatch(line); m != nil {
					class = m[1] + "E"
				}
				if m := funcLine.FindStringSubmatch(line); m != nil {
					functions[m[1]] = function{params: paramTypes(m[2]), result: strings.TrimSpace(m[3])}
				}
			case class != "" && strings.Contains(line, "c__Z8D_METHOD"):
				// The name of the method that is bound next, in a debug build.
				if m := nameLine.FindStringSubmatch(line); m != nil {
					method = m[1]
				}
			case class != "" && strings.Contains(line, "bind_methodI"):
				if m := debugLine.FindStringSubmatch(line); m != nil && method != "" {
					found = append(found, bound{class, method, m[1], m[2], source(file)})
					method = ""
				} else if m := bindLine.FindStringSubmatch(line); m != nil {
					found = append(found, bound{class, m[2], m[1], m[3], source(file)})
				}
			case strings.Contains(line, ".__pfn = fd_"):
				if m := pmfLine.FindStringSubmatch(line); m != nil {
					pmfs[m[1]] = m[2]
				}
			case strings.Contains(line, ".__adj = "):
				if m := adjLine.FindStringSubmatch(line); m != nil && m[2] != "0" {
					adjusted[m[1]] = true
				}
			}
		}
		f.Close()
		if err := lines.Err(); err != nil {
			return err
		}
	}
	// How many translations there are of each file, and bind each method.
	translations, binds := make(map[string]int), make(map[bound]int)
	for _, file := range files {
		translations[source(file)]++
	}
	for _, b := range found {
		binds[bound{class: b.class, method: b.method, file: b.file}]++
	}
	var names []string
	for _, b := range found {
		names = append(names, strings.TrimPrefix(b.template, "c_"), b.class)
	}
	plain, err := demangle(names)
	if err != nil {
		return err
	}
	for i, b := range found {
		if binds[bound{class: b.class, method: b.method, file: b.file}] < translations[b.file] {
			continue // not in every configuration
		}
		symbol, ok := pmfs[b.pmf]
		if !ok || adjusted[b.pmf] || strings.HasPrefix(symbol, "c_w_") {
			continue
		}
		result, params, ok := memberPointer(plain[2*i])
		if !ok {
			continue
		}
		class := className(b.class)
		bindings[class+"."+b.method] = &binding{symbol: symbol, result: result, params: params}
	}
	return nil
}

// source returns what the translations of a file have in common in their names,
// which end with a hash of what they were translated with.
func source(file string) string {
	name := strings.TrimSuffix(filepath.Base(file), ".go")
	if i := strings.LastIndexByte(name, '_'); i >= 0 {
		name = name[:i]
	}
	return name
}

// className returns the last part of a mangled class name.
func className(mangled string) string {
	rest := strings.TrimSuffix(strings.TrimPrefix(mangled, "_ZN"), "E")
	name := ""
	for rest != "" {
		n := 0
		for rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			n = n*10 + int(rest[0]-'0')
			rest = rest[1:]
		}
		if n == 0 || n > len(rest) {
			return ""
		}
		name, rest = rest[:n], rest[n:]
	}
	return name
}

// paramTypes returns the types of a function's parameters.
func paramTypes(list string) (types []string) {
	for param := range strings.SplitSeq(list, ", ") {
		if _, t, ok := strings.Cut(param, " "); ok {
			types = append(types, t)
		}
	}
	return types
}

func demangle(names []string) ([]string, error) {
	cmd := exec.Command("c++filt")
	cmd.Stdin = strings.NewReader(strings.Join(names, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("c++filt: %w", err)
	}
	plain := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(plain) != len(names) {
		return nil, fmt.Errorf("c++filt: %d names for %d", len(plain), len(names))
	}
	return plain, nil
}

// memberPointer returns the result and the parameters of the pointer to a
// member function that a bind_method was instantiated for.
func memberPointer(name string) (result string, params []string, ok bool) {
	_, rest, ok := strings.Cut(name, "bind_method<")
	if !ok {
		return "", nil, false
	}
	args := split(rest, '>')
	if len(args) < 2 {
		return "", nil, false
	}
	pointer := args[1]
	at := strings.Index(pointer, "::*)(")
	if at < 0 {
		return "", nil, false
	}
	open := strings.LastIndex(pointer[:at], " (")
	if open < 0 {
		return "", nil, false
	}
	result = strings.TrimSpace(pointer[:open])
	params = split(pointer[at+len("::*)("):], ')')
	return result, params, true
}

// split returns the items of a list that ends with end, without it.
func split(list string, end byte) (items []string) {
	depth, start := 0, 0
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case depth == 0 && c == end:
			if item := strings.TrimSpace(list[start:i]); item != "" {
				items = append(items, item)
			}
			return items
		case c == '<' || c == '(':
			depth++
		case c == '>' || c == ')':
			depth--
		case c == ',' && depth == 0:
			items = append(items, strings.TrimSpace(list[start:i]))
			start = i + 1
		}
	}
	return items
}

// The types that the engine has for a type here, and passes in memory.
var counterparts = map[string][]string{
	"Vector2.XY":              {"Vector2"},
	"Vector2i.XY":             {"Vector2i"},
	"Rect2.PositionSize":      {"Rect2"},
	"Rect2i.PositionSize":     {"Rect2i"},
	"Vector3.XYZ":             {"Vector3"},
	"Vector3i.XYZ":            {"Vector3i"},
	"Transform2D.OriginXY":    {"Transform2D"},
	"Vector4.XYZW":            {"Vector4"},
	"Vector4i.XYZW":           {"Vector4i"},
	"Plane.NormalD":           {"Plane"},
	"Quaternion.IJKX":         {"Quaternion"},
	"AABB.PositionSize":       {"AABB"},
	"Basis.XYZ":               {"Basis"},
	"Transform3D.BasisOrigin": {"Transform3D"},
	"Projection.XYZW":         {"Projection"},
	"Color.RGBA":              {"Color"},
	"RID.Any":                 {"RID"},

	"gdunsafe.String":     {"String"},
	"gdunsafe.StringName": {"StringName"},
	"gdunsafe.NodePath":   {"NodePath"},
	"gdunsafe.Array":      {"Array", "TypedArray<"},
	"gdunsafe.Dictionary": {"Dictionary", "TypedDictionary<"},
	"gdunsafe.Variant":    {"Variant"},
	"gdunsafe.Callable":   {"Callable"},
	"gdunsafe.Signal":     {"Signal"},

	"gdunsafe.PackedArray[byte]":            {"Vector<unsigned char>"},
	"gdunsafe.PackedArray[int32]":           {"Vector<int>"},
	"gdunsafe.PackedArray[int64]":           {"Vector<long>"},
	"gdunsafe.PackedArray[float32]":         {"Vector<float>"},
	"gdunsafe.PackedArray[float64]":         {"Vector<double>"},
	"gdunsafe.PackedArray[gdunsafe.String]": {"Vector<String>"},
	"gdunsafe.PackedArray[Vector2.XY]":      {"Vector<Vector2>"},
	"gdunsafe.PackedArray[Vector3.XYZ]":     {"Vector<Vector3>"},
	"gdunsafe.PackedArray[Color.RGBA]":      {"Vector<Color>"},
	"gdunsafe.PackedArray[Vector4.XYZW]":    {"Vector<Vector4>"},
}

// plain reports whether the engine has no constructors or destructors to call
// for a type.
func plain(goType string) bool { return !strings.HasPrefix(goType, "gdunsafe.") }

// scalars are the translated types of integers and floats.
var scalars = map[string]string{
	"c23.Bool": "bool", "c23.Char": "int8", "c23.SChar": "int8", "c23.UChar": "uint8",
	"c23.Short": "int16", "c23.UShort": "uint16", "c23.Int": "int32", "c23.UInt": "uint32",
	"c23.Long": "int64", "c23.ULong": "uint64", "c23.LongLong": "int64", "c23.ULongLong": "uint64",
	"c23.Float": "float32", "c23.Double": "float64", "c23.Char32": "uint32",
}

// same reports whether the engine's type is the counterpart of one here.
func same(goType, cppType string) bool {
	for _, c := range counterparts[goType] {
		if c == cppType || strings.HasSuffix(c, "<") && strings.HasPrefix(cppType, c) {
			return true
		}
	}
	return false
}

// argument returns the type that a parameter is declared as, and the
// expression that passes a value to it, which is of the type goType.
func argument(goType, cppType, translated, value string) (decl, expr string, ok bool) {
	if scalar, is := scalars[translated]; is {
		switch {
		case scalar == "bool":
			return "bool", value, goType == "bool"
		case strings.HasPrefix(scalar, "float"):
			return scalar, scalar + "(" + value + ")", goType == "float64"
		}
		// An integer, or an enumeration, whose type here is an integer's.
		if goType == "bool" || goType == "float64" || strings.HasPrefix(goType, "gdunsafe.") || counterparts[goType] != nil {
			return "", "", false
		}
		return scalar, scalar + "(" + value + ")", true
	}
	if !strings.HasPrefix(translated, "*") {
		return "", "", false
	}
	of, byReference := strings.CutSuffix(cppType, " const&")
	switch {
	case goType == "gdunsafe.Object":
		switch {
		case strings.HasPrefix(of, "Ref<") && byReference:
			return "*gdunsafe.Object", "&" + value, true
		case strings.HasPrefix(of, "RequiredParam<"):
			// The engine has the address of what is in it as that of a Ref, if
			// the class is counted: the memory here is not one.
			class := strings.TrimSuffix(strings.TrimPrefix(of, "RequiredParam<"), ">")
			return "*gdunsafe.Object", "&" + value, !counted[class]
		case strings.HasSuffix(cppType, "*") && !strings.HasSuffix(cppType, "**") && strings.HasPrefix(translated, "*struct_"):
			return "gdunsafe.Object", value, true
		}
	case same(goType, of) && (byReference || plain(goType)):
		return "*" + goType, "&" + value, true
	case of == "ObjectID" && goType == "int64":
		return "*" + goType, "&" + value, true
	case strings.HasPrefix(of, "BitField<") && !strings.HasPrefix(goType, "gdunsafe.") && counterparts[goType] == nil && goType != "bool" && goType != "float64":
		return "*" + goType, "&" + value, true
	}
	return "", "", false
}

// result returns how a result is declared: its type if it is returned, and
// whether it is written through the first parameter. convert converts what is
// returned to the type here.
func result(goType, cppType, translated string) (decl string, written bool, convert func(string) string, ok bool) {
	is := func(v string) string { return v }
	if goType == "struct{}" {
		return "", false, is, cppType == "void" && translated == ""
	}
	if scalar, found := scalars[translated]; found {
		switch {
		case scalar == "bool":
			return "bool", false, is, goType == "bool"
		case strings.HasPrefix(scalar, "float"):
			return scalar, false, func(v string) string { return "float64(" + v + ")" }, goType == "float64"
		}
		return scalar, false, func(v string) string { return "int64(" + v + ")" }, goType == "int64"
	}
	of, byReference := strings.CutSuffix(cppType, " const&")
	switch {
	case strings.HasPrefix(goType, "gdunsafe.PackedArray["):
		// what makes one may write it through Vector's write, which takes
		// its own address for that of the Vector it is in: that is refused
		// of memory that is a type of Go's.
		return "", false, nil, false
	case translated == "" && same(goType, cppType):
		return goType, true, is, true
	case translated == "" && goType == "gdunsafe.Object" && strings.HasPrefix(cppType, "Ref<"):
		return goType, true, is, true
	case translated == "" && goType == "int64" && (strings.HasPrefix(cppType, "BitField<") || cppType == "ObjectID"):
		return goType, true, is, true
	case byReference && same(goType, of) && plain(goType) && strings.HasPrefix(translated, "*struct_"):
		return "*" + goType, false, func(v string) string { return "*" + v }, true
	case goType == "gdunsafe.Object" && strings.HasSuffix(cppType, "*") && strings.HasPrefix(translated, "*struct_"):
		return goType, false, is, true
	}
	return "", false, nil, false
}

var reasons = make(map[string]int)

func writeClasses() error {
	files, err := filepath.Glob(filepath.Join(*classdbDir, "*", "class.go"))
	if err != nil {
		return err
	}
	overlay := make(map[string]string)
	var direct, total int
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		out, d, n, err := rewrite(file, src)
		if err != nil {
			return err
		}
		direct, total = direct+d, total+n
		if d == 0 {
			continue
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			return err
		}
		dir := filepath.Join(*outDir, filepath.Base(filepath.Dir(file)))
		if err := os.MkdirAll(dir, 0o777); err != nil {
			return err
		}
		for name, content := range map[string][]byte{"class.go": out, "cpplinks.s": []byte("// Declares nothing: class.go has functions that are linked to.\n")} {
			path, err := filepath.Abs(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if old, err := os.ReadFile(path); err != nil || !bytes.Equal(old, content) {
				if err := os.WriteFile(path, content, 0o666); err != nil {
					return err
				}
			}
			overlay[filepath.Join(filepath.Dir(abs), name)] = path
		}
	}
	data, err := json.MarshalIndent(map[string]any{"Replace": overlay}, "", "\t")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*outDir, "overlay.json"), data, 0o666); err != nil {
		return err
	}
	log.Printf("%d of %d methods are called directly (%d are bound in this engine)", direct, total, len(bindings))
	if *explain {
		var list []string
		for reason, n := range reasons {
			list = append(list, fmt.Sprintf("%6d %s", n, reason))
		}
		sort.Sort(sort.Reverse(sort.StringSlice(list)))
		log.Print(strings.Join(list[:min(len(list), 60)], "\n"))
	}
	return nil
}

// edit replaces a part of a file.
type edit struct {
	start, end int
	text       string
}

var gdComment = regexp.MustCompile(`//gd:(\w+)\.(\w+)`)

// rewrite returns a class.go with the calls of methods replaced, and how many
// of its methods were and how many there are.
func rewrite(name string, src []byte) (out []byte, direct, total int, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return nil, 0, 0, err
	}
	offset := func(p token.Pos) int { return fset.Position(p).Offset }
	text := func(n ast.Node) string { return string(src[offset(n.Pos()):offset(n.End())]) }
	var edits []edit
	var decls strings.Builder
	declared := make(map[string]bool)
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Body == nil || text(fn.Recv.List[0].Type) != "class" {
			continue
		}
		line, _, _ := strings.Cut(string(src[offset(fn.Pos()):]), "\n")
		m := gdComment.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var calls []*ast.CallExpr
		var args *ast.AssignStmt
		var kept []string // what the method keeps alive
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == 1 && text(n.Lhs[0]) == "r_args" {
					args = n
				}
			case *ast.CallExpr:
				if text(n.Fun) == "runtime.KeepAlive" {
					kept = append(kept, text(n))
				}
				if _, _, ok := shaped(n, text); ok {
					calls = append(calls, n)
				}
			}
			return true
		})
		if len(calls) == 0 || args == nil {
			continue
		}
		total++
		key := m[1] + "." + m[2]
		bound := bindings[key]
		if bound == nil {
			reasons["not bound, or not by a pointer to a function with a name"]++
			continue
		}
		engine, ok := functions[bound.symbol]
		if !ok {
			reasons["no such function"]++
			continue
		}
		lit, ok := args.Rhs[0].(*ast.CompositeLit)
		if !ok {
			continue
		}
		var fields, types []string
		for _, f := range lit.Type.(*ast.StructType).Fields.List {
			for _, n := range f.Names {
				fields, types = append(fields, n.Name), append(types, text(f.Type))
			}
		}
		_, goResult, _ := shaped(calls[0], text)
		decl, written, convert, ok := result(goResult, bound.result, engine.result)
		if !ok {
			reasons["result "+goResult+" of "+bound.result+" "+engine.result]++
			continue
		}
		params := engine.params
		var declaration, passed []string
		if written {
			if len(params) == 0 {
				continue
			}
			params = params[1:]
			declaration = append(declaration, "*"+decl)
		}
		if len(params) != 1+len(fields) || len(bound.params) != len(fields) {
			reasons["another number of parameters"]++
			continue
		}
		declaration = append(declaration, "gdunsafe.Object")
		for i, field := range fields {
			var d, e string
			d, e, ok = argument(types[i], bound.params[i], params[1+i], "r_args."+field)
			if !ok {
				reasons["argument "+types[i]+" for "+bound.params[i]+" "+params[1+i]]++
				break
			}
			declaration, passed = append(declaration, d), append(passed, e)
		}
		if !ok {
			continue
		}
		direct++
		link := "cpp_" + m[2]
		if !declared[link] {
			declared[link] = true
			returns := decl
			if written {
				returns = ""
			}
			fmt.Fprintf(&decls, "\n//go:linkname %s github.com/splizard/godot.%s\nfunc %s(%s) %s\n", link, bound.symbol, link, strings.Join(declaration, ", "), returns)
		}
		for _, call := range calls {
			self, _, _ := shaped(call, text)
			edits = append(edits, edit{offset(call.Pos()), offset(call.End()), direction{
				link: link, self: self, result: goResult, args: passed,
				written: written, convert: convert,
				anywhere: anywhere(call), kept: kept,
			}.expression()})
		}
		if len(fields) == 0 {
			edits = append(edits, edit{offset(args.Pos()), offset(args.End()), ""})
		}
	}
	if direct == 0 {
		return nil, 0, total, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out = src
	for _, e := range edits {
		out = append(out[:e.start:e.start], append([]byte(e.text), out[e.end:]...)...)
	}
	out = append(out, decls.String()...)
	out, err = format.Source(out)
	return out, direct, total, err
}

// direction is a call of a method by its C++ name.
type direction struct {
	link     string
	self     string   // the object
	result   string   // the type of the result
	args     []string // what is passed, of r_args
	written  bool     // the result is, where the first argument points
	convert  func(string) string
	anywhere bool     // it is called on the caller's thread, whichever that is
	kept     []string // what has to be alive until it has been called
}

// expression returns the call. One that a goroutine of the program's own makes
// is the main thread's to make, with arguments and a result that are not on the
// goroutine's stack.
func (d direction) expression() string {
	call := func(result, object string, args []string) string {
		list := append([]string{object}, args...)
		if d.written {
			list = append([]string{result}, list...)
		}
		return d.link + "(" + strings.Join(list, ", ") + ")"
	}
	names, values := "r_object", d.self
	var away []string
	if len(d.args) > 0 {
		names, values = names+", r_away", values+", r_args"
		for _, arg := range d.args {
			away = append(away, strings.ReplaceAll(arg, "r_args.", "r_away."))
		}
	}
	keep := strings.Join(d.kept, "; ")
	switch {
	case d.result == "struct{}" && d.anywhere:
		return call("", d.self, d.args)
	case d.result == "struct{}":
		return fmt.Sprintf("if gd.Elsewhere() { %s := %s; gd.Later(r_object, func() { %s; %s }) } else { %s }",
			names, values, call("", "r_object", away), keep, call("", d.self, d.args))
	case d.anywhere && !d.written:
		return d.convert(call("", d.self, d.args))
	case d.anywhere:
		return fmt.Sprintf("func() (r_made %s) { %s; return r_made }()", d.result, call("&r_made", d.self, d.args))
	case d.written:
		return fmt.Sprintf("func() (r_made %s) { if gd.Elsewhere() { %s, r_into := %s, new(%s); gd.Wait(func() { %s; %s }); return *r_into }; %s; return r_made }()",
			d.result, names, values, d.result, call("r_into", "r_object", away), keep, call("&r_made", d.self, d.args))
	}
	return fmt.Sprintf("func() (r_made %s) { if gd.Elsewhere() { %s, r_into := %s, new(%s); gd.Wait(func() { *r_into = %s; %s }); return *r_into }; return %s }()",
		d.result, names, values, d.result, d.convert(call("", "r_object", away)), keep, d.convert(call("", d.self, d.args)))
}

// anywhere reports whether a call that is shaped is made on the caller's thread.
func anywhere(call *ast.CallExpr) bool {
	fn := call.Fun.(*ast.IndexExpr).X.(*ast.SelectorExpr)
	return fn.Sel.Name == "CallShapedAnywhere"
}

// shaped returns the object and the result of a call of a method by its shape,
// if that is what call is.
func shaped(call *ast.CallExpr, text func(ast.Node) string) (self, result string, ok bool) {
	index, ok := call.Fun.(*ast.IndexExpr)
	if !ok {
		return "", "", false
	}
	fn, ok := index.X.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	result = text(index.Index)
	switch {
	case (fn.Sel.Name == "CallShaped" || fn.Sel.Name == "CallShapedAnywhere") && len(call.Args) == 3:
		return text(fn.X), result, strings.HasPrefix(text(call.Args[0]), "methods.")
	case text(fn) == "jumponly.Call" && len(call.Args) == 4:
		return text(call.Args[0]), result, strings.HasPrefix(text(call.Args[1]), "methods.")
	}
	return "", "", false
}
