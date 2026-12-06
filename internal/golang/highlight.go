//go:build editor

package golang

import (
	"go/scanner"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	gdunsafe "graphics.gd"

	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/Engine"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/internal/gdreference"
	"graphics.gd/internal/pointers"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Dictionary"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Packed"
	"graphics.gd/variant/String"
)

// The editor's script editor colours a script with the syntax highlighter
// that names the script's language, and has none for a language it does not
// know: highlighter is the one for Go, which plugin registers as the editor
// opens. Neither imports the editor's classes, which would bring them (and
// every class that their methods mention) into every program: they extend
// stand-ins, with the few virtual methods needed, and call the editor by
// name.

// highlighterClass stands in for EditorSyntaxHighlighter.Instance.
type highlighterClass [1]gdclass.EditorSyntaxHighlighter

func (o highlighterClass) AsObject() [1]gdreference.Object {
	return gdclass.GetEditorSyntaxHighlighter(o[0])
}

func (o highlighterClass) Virtual(name string) reflect.Value {
	switch name {
	case "_get_name":
		return reflect.ValueOf(o._get_name)
	case "_get_supported_languages":
		return reflect.ValueOf(o._get_supported_languages)
	case "_create":
		return reflect.ValueOf(o._create)
	case "_get_line_syntax_highlighting":
		return reflect.ValueOf(o._get_line_syntax_highlighting)
	case "_update_cache":
		return reflect.ValueOf(o._update_cache)
	}
	return reflect.Value{}
}

func (highlighterClass) _get_name(impl func(ptr gdclass.Receiver) string) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		if ptr, ok := gd.EndString(gd.InternalString(String.From(impl(gdclass.ReceiverOf(class))))); ok {
			gd.UnsafeSet(p_back, ptr)
		}
	}
}

func (highlighterClass) _get_supported_languages(impl func(ptr gdclass.Receiver) []string) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		if ptr, ok := pointers.End(gd.InternalPackedStrings(Packed.MakeStrings(impl(gdclass.ReceiverOf(class))...))); ok {
			gd.UnsafeSet(p_back, ptr)
		}
	}
}

func (highlighterClass) _create(impl func(ptr gdclass.Receiver) [1]gdreference.Object) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		gd.UnsafeSetRefCounted(p_back, gdreference.GetObject(impl(gdclass.ReceiverOf(class))[0]))
	}
}

func (highlighterClass) _get_line_syntax_highlighting(impl func(ptr gdclass.Receiver, line int) Dictionary.Map[int, highlight]) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		line := gd.UnsafeGet[int64](p_args, 0)
		if ptr, ok := pointers.End(gd.InternalDictionary(impl(gdclass.ReceiverOf(class), int(line)))); ok {
			gd.UnsafeReplaceDictionary(p_back, ptr)
		}
	}
}

func (highlighterClass) _update_cache(impl func(ptr gdclass.Receiver)) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		impl(gdclass.ReceiverOf(class))
	}
}

// highlight is how the text of a line is coloured from a column on.
type highlight struct {
	Color Color.RGBA `gd:"color"`
}

// What the editor's theme has a colour for.
const (
	colorText = iota
	colorSymbol
	colorKeyword
	colorControlFlow
	colorBaseType
	colorEngineType
	colorUserType
	colorComment
	colorString
	colorNumber
	colorFunction
	colorMember
	colorCount
)

var colorSettings = [colorCount]string{
	colorText:        "text_color",
	colorSymbol:      "symbol_color",
	colorKeyword:     "keyword_color",
	colorControlFlow: "control_flow_keyword_color",
	colorBaseType:    "base_type_color",
	colorEngineType:  "engine_type_color",
	colorUserType:    "user_type_color",
	colorComment:     "comment_color",
	colorString:      "string_color",
	colorNumber:      "number_color",
	colorFunction:    "function_color",
	colorMember:      "member_variable_color",
}

var predeclared = map[string]int{
	"any": colorBaseType, "bool": colorBaseType, "byte": colorBaseType, "comparable": colorBaseType,
	"complex64": colorBaseType, "complex128": colorBaseType, "error": colorBaseType,
	"float32": colorBaseType, "float64": colorBaseType,
	"int": colorBaseType, "int8": colorBaseType, "int16": colorBaseType, "int32": colorBaseType, "int64": colorBaseType,
	"rune": colorBaseType, "string": colorBaseType,
	"uint": colorBaseType, "uint8": colorBaseType, "uint16": colorBaseType, "uint32": colorBaseType, "uint64": colorBaseType,
	"uintptr": colorBaseType,
	"true":    colorKeyword, "false": colorKeyword, "nil": colorKeyword, "iota": colorKeyword,
}

// highlighter colours Go source in the editor's script editor.
type highlighter struct {
	gdclass.Extension[highlighter, highlighterClass] `gd:"GoSyntaxHighlighter"`

	colors [colorCount]Color.RGBA
	themed bool

	// The text as it was last scanned, a line at a time, with the colours
	// of each line and the lines the editor has asked for since. The editor
	// keeps what it is told about a line until the text changes there, so
	// that it asks again for a line means that the text has changed.
	scanned bool
	text    []string
	lines   []map[int]highlight
	asked   map[int]bool
	engine  map[string]bool // whether a name is a class of the engine's
}

func (*highlighter) GetName() string                 { return "Go" }
func (*highlighter) GetSupportedLanguages() []string { return []string{"Go"} }
func (*highlighter) Create() [1]gdreference.Object   { return new(highlighter).AsObject() }

// UpdateCache is called when the editor's theme may have changed.
func (h *highlighter) UpdateCache() {
	h.themed = false
	h.scanned = false
}

func (h *highlighter) theme() {
	h.themed = true
	settings, ok := Object.Call(Engine.GetSingleton("EditorInterface"), "get_editor_settings").(Object.Any)
	for i, name := range colorSettings {
		h.colors[i] = Color.RGBA{R: 1, G: 1, B: 1, A: 1}
		if ok {
			if c, ok := Object.Call(settings, "get_setting", "text_editor/theme/highlighting/"+name).(Color.RGBA); ok {
				h.colors[i] = c
			}
		}
	}
}

// GetLineSyntaxHighlighting returns the colours of a line by the column each
// starts at, in the order of the columns: the editor applies them in the
// order they are in, and stops at the first that starts further on.
func (h *highlighter) GetLineSyntaxHighlighting(line int) Dictionary.Map[int, highlight] {
	ordered := Dictionary.New[int, highlight]()
	colors := h.line(line)
	for _, column := range slices.Sorted(maps.Keys(colors)) {
		ordered.SetIndex(column, colors[column])
	}
	return ordered
}

func (h *highlighter) line(line int) map[int]highlight {
	if !h.themed {
		h.theme()
	}
	edit, ok := Object.Call(Object.Instance(h.AsObject()), "get_text_edit").(Object.Any)
	if !ok {
		return nil
	}
	if h.scanned && !h.asked[line] && line < len(h.text) {
		// a line the editor has yet to ask for: what was scanned stands,
		// if the line is as it was then.
		if current, _ := Object.Call(edit, "get_line", line).(string); current != h.text[line] {
			h.scanned = false
		}
	} else {
		h.scanned = false
	}
	if !h.scanned {
		source, _ := Object.Call(edit, "get_text").(string)
		h.scan(source)
	}
	h.asked[line] = true
	if line < 0 || line >= len(h.lines) {
		return nil
	}
	return h.lines[line]
}

// scan works out the colours of every line of the source.
func (h *highlighter) scan(source string) {
	h.scanned = true
	h.text = strings.Split(source, "\n")
	h.lines = make([]map[int]highlight, len(h.text))
	h.asked = make(map[int]bool)
	if h.engine == nil {
		h.engine = make(map[string]bool)
	}
	type lexeme struct {
		offset int
		tok    token.Token
		lit    string
	}
	var (
		lexemes []lexeme
		lexer   scanner.Scanner
		fset    = token.NewFileSet()
		file    = fset.AddFile("", fset.Base(), len(source))
	)
	lexer.Init(file, []byte(source), nil, scanner.ScanComments)
	for {
		pos, tok, lit := lexer.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit != ";" {
			continue // one that the scanner put in at the end of a line.
		}
		lexemes = append(lexemes, lexeme{file.Offset(pos), tok, lit})
	}
	// code is the lexeme before or after one, comments aside.
	code := func(i, step int) token.Token {
		for i += step; i >= 0 && i < len(lexemes); i += step {
			if lexemes[i].tok != token.COMMENT {
				return lexemes[i].tok
			}
		}
		return token.ILLEGAL
	}
	line, start := 0, 0 // the line a lexeme starts on, and where that line starts.
	for i, lex := range lexemes {
		for line+1 < len(h.text) && start+len(h.text[line])+1 <= lex.offset {
			start += len(h.text[line]) + 1
			line++
		}
		color := colorText
		switch {
		case lex.tok == token.COMMENT:
			color = colorComment
		case lex.tok == token.STRING, lex.tok == token.CHAR:
			color = colorString
		case lex.tok == token.INT, lex.tok == token.FLOAT, lex.tok == token.IMAG:
			color = colorNumber
		case lex.tok == token.IDENT:
			before, after := code(i, -1), code(i, +1)
			switch {
			case after == token.LPAREN && before != token.TYPE:
				color = colorFunction
			case before == token.PERIOD:
				color = colorMember
			case before == token.TYPE:
				color = colorUserType
			default:
				if c, ok := predeclared[lex.lit]; ok {
					color = c
					break
				}
				known, ok := h.engine[lex.lit]
				if !ok {
					known = ClassDB.ClassExists(lex.lit)
					h.engine[lex.lit] = known
				}
				if known {
					color = colorEngineType
				}
			}
		case lex.tok.IsKeyword():
			color = colorKeyword
			switch lex.tok {
			case token.BREAK, token.CASE, token.CONTINUE, token.DEFAULT, token.DEFER, token.ELSE, token.FALLTHROUGH,
				token.FOR, token.GO, token.GOTO, token.IF, token.RANGE, token.RETURN, token.SELECT, token.SWITCH:
				color = colorControlFlow
			}
		case lex.tok.IsOperator():
			color = colorSymbol
		}
		entry := highlight{Color: h.colors[color]}
		column := min(max(lex.offset-start, 0), len(h.text[line]))
		h.mark(line, utf8.RuneCountInString(h.text[line][:column]), entry)
		// a comment or a string in backquotes can go on for lines.
		for more := 1; more <= strings.Count(lex.lit, "\n") && line+more < len(h.text); more++ {
			h.mark(line+more, 0, entry)
		}
	}
}

func (h *highlighter) mark(line, column int, entry highlight) {
	if h.lines[line] == nil {
		h.lines[line] = make(map[int]highlight)
	}
	h.lines[line][column] = entry
}

// pluginClass stands in for EditorPlugin.Instance.
type pluginClass [1]gdclass.EditorPlugin

func (o pluginClass) AsObject() [1]gdreference.Object { return gdclass.GetEditorPlugin(o[0]) }
func (o pluginClass) AsEditorPlugin() pluginClass     { return o }

func (o pluginClass) Virtual(name string) reflect.Value {
	switch name {
	case "_enter_tree", "_exit_tree":
		return reflect.ValueOf(o.notified)
	}
	return reflect.Value{}
}

func (pluginClass) notified(impl func(ptr gdclass.Receiver)) (cb gd.ExtensionClassCallVirtualFunc) {
	return func(class any, p_args, p_back gdunsafe.Pointer) {
		impl(gdclass.ReceiverOf(class))
	}
}

// plugin has the editor's script editor colour Go scripts.
type plugin struct {
	gdclass.Extension[plugin, pluginClass] `gd:"GoScriptPlugin"`

	highlighter Object.Instance
}

func scriptEditor() (Object.Any, bool) {
	// a game has the singleton by name too, and no object for it.
	if !Engine.IsEditorHint() || !Engine.HasSingleton("EditorInterface") {
		return nil, false
	}
	editor, ok := Object.Call(Engine.GetSingleton("EditorInterface"), "get_script_editor").(Object.Any)
	return editor, ok
}

func (p *plugin) EnterTree() {
	themeIcon()
	if editor, ok := scriptEditor(); ok {
		p.highlighter = Object.Instance(new(highlighter).AsObject())
		Object.Call(editor, "register_syntax_highlighter", p.highlighter)
	}
}

func (p *plugin) ExitTree() {
	if editor, ok := scriptEditor(); ok && p.highlighter != Object.Nil {
		Object.Call(editor, "unregister_syntax_highlighter", p.highlighter)
		p.highlighter = Object.Nil
	}
}
