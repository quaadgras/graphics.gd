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
	static bool
}

var (
	functions = make(map[string]function)
	bindings  = make(map[string]*binding) // by class and method, as Node3D.set_position
	counted   = make(map[string]bool)     // classes whose objects are reference counted
	editor    = make(map[string]bool)     // classes that the editor has, and templates do not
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

// readAPI reads which classes are counted, and which are the editor's, from the engine's API description.
func readAPI() error {
	data, err := os.ReadFile(*apiFile)
	if err != nil {
		return err
	}
	var api struct {
		Classes []struct {
			Name    string `json:"name"`
			Counted bool   `json:"is_refcounted"`
			Type    string `json:"api_type"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(data, &api); err != nil {
		return fmt.Errorf("%s: %w", *apiFile, err)
	}
	for _, class := range api.Classes {
		counted[class.Name] = class.Counted
		editor[class.Name] = class.Type == "editor"
	}
	return nil
}

var (
	funcLine   = regexp.MustCompile(`^func (c_\w+)\((.*)\)( \S+)? \{$`)
	bindLine   = regexp.MustCompile(`(c__ZN7ClassDB11bind_method\w+)\(c23\.String\("(\w+)"\), &(g_\w+)`)
	nameLine   = regexp.MustCompile(`c__Z8D_METHOD\w+\(\w+, c23\.String\("(\w+)"`)
	staticLine = regexp.MustCompile(`(c__ZN7ClassDB18bind_static_methodI\w+)\(.*?, (?:c23\.String\("(\w+)"\)|&\w+), fd_(c_\w+)`)
	debugLine  = regexp.MustCompile(`(c__ZN7ClassDB11bind_methodI16MethodDefinition\w+)\(&\w+, &(g_\w+)`)
	pmfLine    = regexp.MustCompile(`(g_\w+)\.__pfn = fd_(c_\w+)$`)
	adjLine    = regexp.MustCompile(`(g_\w+)\.__adj = c23\.Long\(([^)]*)\)$`)
	inLine     = regexp.MustCompile(`^func c_(_ZN\w+)13_bind_methodsEv\(`)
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
			case class != "" && strings.Contains(line, "bind_static_methodI"):
				if m := staticLine.FindStringSubmatch(line); m != nil {
					if m[2] != "" {
						method = m[2]
					}
					if method != "" {
						found = append(found, bound{class, method, m[1], m[3], source(file)})
					}
					method = ""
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
		// (The name of an enumeration that has none starts with a dot,
		// which c++filt does not take.)
		names = append(names, strings.ReplaceAll(strings.TrimPrefix(b.template, "c_"), "_x2e_", "_"), b.class)
	}
	plain, err := demangle(names)
	if err != nil {
		return err
	}
	for i, b := range found {
		if binds[bound{class: b.class, method: b.method, file: b.file}] < translations[b.file] {
			continue // not in every configuration
		}
		static := strings.HasPrefix(b.template, "c__ZN7ClassDB18bind_static_method")
		symbol, ok := pmfs[b.pmf]
		if static {
			symbol, ok = b.pmf, true // the function itself
		}
		if !ok || adjusted[b.pmf] || strings.HasPrefix(symbol, "c_w_") {
			continue
		}
		of, result, params, ok := pointer(plain[2*i], static)
		if !ok {
			continue
		}
		// A method is one of the class that its pointer is of, whichever
		// binds it.
		class := of[strings.LastIndex(of, ":")+1:]
		if static {
			class = className(b.class)
		}
		bindings[class+"."+b.method] = &binding{symbol: symbol, result: result, params: params, static: static}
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

// pointer returns the class, the result and the parameters of the pointer to a
// function that a bind_method, or a bind_static_method, was instantiated for.
func pointer(name string, static bool) (class, result string, params []string, ok bool) {
	_, rest, ok := strings.Cut(name, "method<")
	if !ok {
		return "", "", nil, false
	}
	args := split(rest, '>')
	if len(args) < 2 {
		return "", "", nil, false
	}
	pointer, star := args[1], "::*)("
	if static {
		star = "(*)("
	}
	at := strings.Index(pointer, star)
	if at < 0 {
		return "", "", nil, false
	}
	open := at
	if !static {
		if open = strings.LastIndex(pointer[:at], " ("); open < 0 {
			return "", "", nil, false
		}
	}
	if !static {
		class = pointer[open+len(" (") : at]
	}
	result = strings.TrimSpace(pointer[:open])
	params = split(pointer[at+len(star):], ')')
	return class, result, params, true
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

// owners are the last part of the names of the functions (package gd's Copy and
// Free) that copy values of a type and free them.
var owners = map[string]string{
	"gdunsafe.String":     "String",
	"gdunsafe.StringName": "StringName",
	"gdunsafe.NodePath":   "NodePath",
	"gdunsafe.Array":      "Array",
	"gdunsafe.Dictionary": "Dictionary",
	"gdunsafe.Variant":    "Variant",
	"gdunsafe.Callable":   "Callable",
	"gdunsafe.Signal":     "Signal",
	"gdunsafe.Object":     "Ref",

	"gdunsafe.PackedArray[byte]":            "Bytes",
	"gdunsafe.PackedArray[int32]":           "Int32s",
	"gdunsafe.PackedArray[int64]":           "Int64s",
	"gdunsafe.PackedArray[float32]":         "Float32s",
	"gdunsafe.PackedArray[float64]":         "Float64s",
	"gdunsafe.PackedArray[gdunsafe.String]": "Strings",
	"gdunsafe.PackedArray[Vector2.XY]":      "Vector2s",
	"gdunsafe.PackedArray[Vector3.XYZ]":     "Vector3s",
	"gdunsafe.PackedArray[Color.RGBA]":      "Colors",
	"gdunsafe.PackedArray[Vector4.XYZW]":    "Vector4s",
}

// variantTypes are the types of variants that the engine's types are, for the
// elements of typed arrays: what is not one is a class.
var variantTypes = map[string]int{
	"Variant": 0, "bool": 1, "int": 2, "long": 2, "unsigned int": 2, "unsigned long": 2, "float": 3, "double": 3, "String": 4,
	"Vector2": 5, "Vector2i": 6, "Rect2": 7, "Rect2i": 8, "Vector3": 9, "Vector3i": 10, "Transform2D": 11,
	"Vector4": 12, "Vector4i": 13, "Plane": 14, "Quaternion": 15, "AABB": 16, "Basis": 17, "Transform3D": 18,
	"Projection": 19, "Color": 20, "StringName": 21, "NodePath": 22, "RID": 23, "Object": 24,
	"Callable": 25, "Signal": 26, "Dictionary": 27, "Array": 28, "Vector<unsigned char>": 29, "Vector<int>": 30,
	"Vector<long>": 31, "Vector<float>": 32, "Vector<double>": 33, "Vector<String>": 34, "Vector<Vector2>": 35,
	"Vector<Vector3>": 36, "Vector<Color>": 37, "Vector<Vector4>": 38,
}

const object = 24

// element returns the arguments that say what a type of elements is.
func element(cppType string) (string, bool) {
	if t, ok := variantTypes[cppType]; ok && t != object {
		return fmt.Sprintf("%d, \"\"", t), true
	}
	class := cppType[strings.LastIndex(cppType, ":")+1:]
	if strings.HasPrefix(cppType, "Array") || strings.HasPrefix(cppType, "Dictionary") || strings.HasPrefix(cppType, "TypedArray<") {
		return "", false
	}
	if _, ok := counted[class]; !ok {
		return "", false // not a class that is known
	}
	return fmt.Sprintf("%d, %q", object, class), true
}

// passing is how an argument is passed.
type passing struct {
	decl string // the type that the parameter is declared as
	expr string // the argument, if it is not an address
	in   string // the type of the value that is in memory
	own  string // the type of that which the method is given, if it is not the value
	make string // the function that makes that of the value,
	args string // what it has for arguments besides,
	free string // and the one that frees it, if any does
}

// argument returns how a value of the type goType is passed.
func argument(goType, cppType, translated, value string) (passing, bool) {
	address := func() (passing, bool) { return passing{decl: "*" + goType, in: goType}, true }
	owned := func(own, make, args, free string) (passing, bool) {
		return passing{decl: "*" + own, in: goType, own: own, make: make, args: args, free: free}, true
	}
	no := func() (passing, bool) { return passing{}, false }
	// An integer, or an enumeration, whose type here is an integer's.
	integer := goType != "bool" && goType != "float64" && !strings.HasPrefix(goType, "gdunsafe.") && counterparts[goType] == nil
	scalar := func(scalar string) bool {
		switch {
		case scalar == "bool":
			return goType == "bool"
		case strings.HasPrefix(scalar, "float"):
			return goType == "float64"
		}
		return integer
	}
	if s, is := scalars[translated]; is {
		if !scalar(s) {
			return no()
		}
		if s == "bool" {
			return passing{decl: s, expr: value}, true
		}
		return passing{decl: s, expr: s + "(" + value + ")"}, true
	}
	if !strings.HasPrefix(translated, "*") {
		return no()
	}
	of, byReference := strings.CutSuffix(cppType, " const&")
	if s, found := scalars[translated[1:]]; found {
		if !byReference || !scalar(s) {
			return no()
		}
		return passing{decl: "*" + s, expr: "new(" + s + "(" + value + "))"}, true
	}
	list, typed := strings.CutPrefix(of, "TypedArray<")
	if !typed {
		list, typed = strings.CutPrefix(of, "TypedDictionary<")
	}
	owner, isOwned := owners[goType]
	switch {
	case typed && (goType == "gdunsafe.Array" || goType == "gdunsafe.Dictionary"):
		// It may be untyped here.
		types := ""
		for _, t := range split(list, '>') {
			e, ok := element(t)
			if !ok {
				return no()
			}
			types += ", " + e
		}
		if goType == "gdunsafe.Dictionary" {
			return owned(goType, "gd.OwnTypedDictionary", types, "gd.FreeDictionary")
		}
		return owned(goType, "gd.OwnTyped", types, "gd.FreeArray")
	case goType == "gdunsafe.String" && of == "IPAddress":
		return owned("gd.Address", "gd.OwnAddress", "", "")
	case goType == "gdunsafe.Array" && of == "Vector<Variant>":
		return owned("gd.Variants", "gd.OwnVariants", "", "gd.FreeVariants")
	case goType == "gdunsafe.Object":
		switch {
		case strings.HasPrefix(of, "Ref<") && byReference, strings.HasPrefix(of, "RequiredParam<"):
			return address()
		case strings.HasPrefix(of, "Ref<"):
			return owned(goType, "gd.CopyRef", "", "gd.FreeRef")
		case strings.HasSuffix(cppType, "*") && !strings.HasSuffix(cppType, "**") && strings.HasPrefix(translated, "*struct_"):
			return passing{decl: "gdunsafe.Object", expr: value}, true
		}
	case goType == "gdunsafe.Pointer" && strings.HasPrefix(of, "GDExtensionConstPtr<"):
		return address()
	case same(goType, of) && (byReference || plain(goType)):
		return address()
	case same(goType, of) && isOwned:
		return owned(goType, "gd.Copy"+owner, "", "gd.Free"+owner)
	case of == "ObjectID" && goType == "int64":
		return address()
	case strings.HasPrefix(of, "BitField<") && integer:
		return address()
	}
	return no()
}

// returning is how a result is returned.
type returning struct {
	decl    string              // the type that is returned, or written
	written bool                // it is, through the first parameter
	convert func(string) string // what is returned to the type here
	make    string              // or the function that makes that, of what is returned or written
}

func result(goType, cppType, translated string) (returning, bool) {
	is := func(v string) string { return v }
	called := func(fn string) func(string) string { return func(v string) string { return fn + "(" + v + ")" } }
	no := returning{}
	if goType == "struct{}" {
		return returning{"", false, is, ""}, cppType == "void" && translated == ""
	}
	if scalar, found := scalars[translated]; found {
		switch {
		case scalar == "bool":
			return returning{"bool", false, is, ""}, goType == "bool"
		case strings.HasPrefix(scalar, "float"):
			return returning{scalar, false, called("float64"), ""}, goType == "float64"
		}
		return returning{scalar, false, called("int64"), ""}, goType == "int64"
	}
	of, byReference := strings.CutSuffix(cppType, " const&")
	owner, isOwned := owners[goType]
	if translated == "" {
		switch {
		case same(goType, cppType):
			return returning{goType, true, is, ""}, true
		case goType == "gdunsafe.Object" && (strings.HasPrefix(of, "Ref<") || strings.HasPrefix(of, "RequiredResult<")):
			// What is in a counted RequiredResult is a Ref, and else a pointer.
			return returning{goType, true, is, ""}, true
		case goType == "gdunsafe.String" && cppType == "IPAddress":
			return returning{"gd.Address", true, nil, "gd.MakeAddress"}, true
		case goType == "gdunsafe.Array" && cppType == "Vector<Variant>":
			return returning{"gd.Variants", true, nil, "gd.MakeVariants"}, true
		case goType == "int64" && (strings.HasPrefix(cppType, "BitField<") || cppType == "ObjectID"):
			return returning{goType, true, is, ""}, true
		}
		return no, false
	}
	if !strings.HasPrefix(translated, "*struct_") {
		return no, false
	}
	switch {
	case byReference && same(goType, of) && plain(goType):
		return returning{"*" + goType, false, func(v string) string { return "*" + v }, ""}, true
	case byReference && isOwned && (same(goType, of) || goType == "gdunsafe.Object" && strings.HasPrefix(of, "Ref<")):
		return returning{"*" + goType, false, nil, "gd.Copy" + owner}, true
	case goType == "gdunsafe.Object" && strings.HasSuffix(cppType, "*"):
		return returning{goType, false, is, ""}, true
	}
	return no, false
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
		contents := map[string][]byte{"class.go": out, "cpplinks.s": []byte("// Declares nothing: class.go has functions that are linked to.\n")}
		if editor[filepath.Base(dir)] {
			// There is nothing to link to in a template.
			const template = "template_release"
			contents["class.go"] = append([]byte("//go:build !"+template+"\n\n"), out...)
			contents["class_template.go"] = append([]byte("//go:build "+template+"\n\n"), src...)
		}
		for name, content := range contents {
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
		log.Print(strings.Join(list, "\n"))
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
		// (Names that mean something to Go have a _ after them, and a
		// class may have another name here.)
		class := m[1]
		if class == "Startup" {
			class = "GodotInstance"
		}
		key := class + "." + m[2]
		if bindings[key] == nil {
			key = class + "." + strings.TrimSuffix(m[2], "_")
		}
		bound := bindings[key]
		if bound == nil {
			reasons["not bound, or not by a pointer to a function with a name: "+key]++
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
		returned, ok := result(goResult, bound.result, engine.result)
		if !ok {
			reasons["result "+goResult+" of "+bound.result+" "+engine.result]++
			continue
		}
		params := engine.params
		var declaration []string
		var passed []passing
		if returned.written {
			if len(params) == 0 {
				continue
			}
			params = params[1:]
			declaration = append(declaration, "*"+returned.decl)
		}
		if !bound.static {
			if len(params) == 0 {
				continue
			}
			params = params[1:]
			declaration = append(declaration, "gdunsafe.Object")
		}
		if len(params) != len(fields) || len(bound.params) != len(fields) {
			reasons["another number of parameters"]++
			continue
		}
		for i, field := range fields {
			var p passing
			p, ok = argument(types[i], bound.params[i], params[i], "r_args."+field)
			if !ok {
				reasons["argument "+types[i]+" for "+bound.params[i]+" "+params[i]]++
				break
			}
			declaration, passed = append(declaration, p.decl), append(passed, p)
		}
		if !ok {
			continue
		}
		direct++
		to := direction{
			link: "cpp_" + m[2], static: bound.static, result: goResult, fields: fields, args: passed,
			returned: returned, kept: kept,
		}
		if !declared[to.link] {
			declared[to.link] = true
			returns := returned.decl
			if returned.written {
				returns = ""
			}
			fmt.Fprintf(&decls, "\n//go:linkname %s github.com/splizard/godot.%s\nfunc %s(%s) %s\n", to.link, bound.symbol, to.link, strings.Join(declaration, ", "), returns)
			if frame := to.frame(); frame != "" {
				fmt.Fprintf(&decls, "\nvar %s gd.Frames[struct{ %s }]\n", to.frames(), frame)
			}
		}
		for _, call := range calls {
			to.self, _, _ = shaped(call, text)
			to.anywhere = anywhere(call)
			edits = append(edits, edit{offset(call.Pos()), offset(call.End()), to.expression()})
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
	static   bool     // there is none
	result   string   // the type of the result
	fields   []string // the names of the arguments
	args     []passing
	returned returning
	anywhere bool     // it is called on the caller's thread, whichever that is
	kept     []string // what has to be alive until it has been called
}

// pointers reports whether values of a type have pointers: it is the engine's,
// or Address, which is made of one.
func pointers(goType string) bool {
	return strings.HasPrefix(goType, "gdunsafe.") || strings.HasPrefix(goType, "gd.")
}

// frame returns the fields of the memory that the method is called with, if any
// of it has pointers (see package gd's Frames).
func (d direction) frame() string {
	var fields []string
	need := d.returned.make != "" || d.returned.written && pointers(d.returned.decl)
	for i, arg := range d.args {
		if arg.in == "" {
			continue
		}
		need = need || pointers(arg.in)
		fields = append(fields, fmt.Sprintf("a%d %s", i, arg.in))
		if arg.own != "" {
			fields = append(fields, fmt.Sprintf("o%d %s", i, arg.own))
		}
	}
	if d.returned.written {
		fields = append(fields, "written "+d.returned.decl)
	}
	if d.returned.make != "" {
		fields = append(fields, "made "+d.result)
	}
	if !need {
		return ""
	}
	return strings.Join(fields, "; ")
}

// frames returns the name of the variable that has the method's frames.
func (d direction) frames() string { return strings.Replace(d.link, "cpp_", "cppframes_", 1) }

// call returns statements that call the method, with the arguments that are the
// fields of args, and assign what it returns to result.
func (d direction) call(object, args, result string) string {
	var list, before, after []string
	framed := d.frame() != ""
	if framed {
		before = append(before, "r_frame := "+d.frames()+".Take()")
	}
	into := "r_into"
	switch {
	case d.returned.written && framed:
		into = "r_frame.written"
		list = append(list, "&"+into)
	case d.returned.written:
		list = append(list, "&"+into)
		before = append(before, "var r_into "+d.returned.decl)
	}
	if !d.static {
		list = append(list, object)
	}
	for i, arg := range d.args {
		value := args + "." + d.fields[i]
		switch {
		case arg.in == "":
			list = append(list, strings.ReplaceAll(arg.expr, "r_args.", args+"."))
			continue
		case !framed:
			list = append(list, "&"+value)
			continue
		}
		in, own := fmt.Sprintf("r_frame.a%d", i), fmt.Sprintf("r_frame.o%d", i)
		before = append(before, in+" = "+value)
		if arg.own == "" {
			list = append(list, "&"+in)
			continue
		}
		before = append(before, arg.make+"(&"+own+", &"+in+arg.args+")")
		list = append(list, "&"+own)
		if arg.free != "" {
			after = append(after, arg.free+"(&"+own+")")
		}
	}
	call := d.link + "(" + strings.Join(list, ", ") + ")"
	switch {
	case d.returned.make != "":
		if d.returned.written {
			after = append([]string{d.returned.make + "(&r_frame.made, &r_frame.written)"}, after...)
		} else {
			call = d.returned.make + "(&r_frame.made, " + call + ")"
		}
		after = append(after, result+" = r_frame.made")
	case d.returned.written:
		after = append([]string{result + " = " + d.returned.convert(into)}, after...)
	case d.result != "struct{}":
		call = result + " = " + d.returned.convert(call)
	}
	if framed {
		after = append(after, d.frames()+".Put(r_frame)")
	}
	return strings.Join(append(append(before, call), after...), "; ")
}

// simple reports whether a call is an expression.
func (d direction) simple() bool { return d.frame() == "" && !d.returned.written }

// expression returns the call. One that a goroutine of the program's own makes
// is the main thread's to make, with arguments and a result that are not on the
// goroutine's stack.
func (d direction) expression() string {
	here := d.call(d.self, "r_args", "r_made")
	if d.anywhere {
		if d.result == "struct{}" {
			return "{ " + here + " }"
		}
		if d.simple() {
			return strings.TrimPrefix(here, "r_made = ")
		}
		return fmt.Sprintf("func() (r_made %s) { %s; return r_made }()", d.result, here)
	}
	names, values := []string{}, []string{}
	if !d.static {
		names, values = append(names, "r_object"), append(values, d.self)
	}
	if len(d.args) > 0 {
		names, values = append(names, "r_away"), append(values, "r_args")
	}
	keep := strings.Join(d.kept, "; ")
	if d.result == "struct{}" {
		later := "gd.Later(r_object, "
		if d.static {
			later = "gd.LaterStatic("
		}
		taken := ""
		if len(names) > 0 {
			taken = strings.Join(names, ", ") + " := " + strings.Join(values, ", ") + "; "
		}
		return fmt.Sprintf("if gd.Elsewhere() { %s%sfunc() { %s; %s }) } else { %s }",
			taken, later, d.call("r_object", "r_away", ""), keep, here)
	}
	names, values = append(names, "r_waited"), append(values, "new("+d.result+")")
	return fmt.Sprintf("func() (r_made %s) { if gd.Elsewhere() { %s := %s; gd.Wait(func() { %s; %s }); return *r_waited }; %s; return r_made }()",
		d.result, strings.Join(names, ", "), strings.Join(values, ", "), d.call("r_object", "r_away", "*r_waited"), keep, here)
}

// anywhere reports whether a call that is shaped is made on the caller's thread.
func anywhere(call *ast.CallExpr) bool {
	index, ok := call.Fun.(*ast.IndexExpr)
	return ok && index.X.(*ast.SelectorExpr).Sel.Name == "CallShapedAnywhere"
}

// shaped returns the object and the result of a call of a method by its shape,
// if that is what call is.
func shaped(call *ast.CallExpr, text func(ast.Node) string) (self, result string, ok bool) {
	if fn, ok := call.Fun.(*ast.SelectorExpr); ok && len(call.Args) == 4 {
		if name := text(fn); name == "gd.CallSetter" || name == "gd.CallSetterVector2" {
			return "gd.ObjectChecked(" + text(call.Args[0]) + ")", "struct{}", strings.HasPrefix(text(call.Args[1]), "methods.")
		}
	}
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
