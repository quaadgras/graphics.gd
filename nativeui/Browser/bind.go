package Browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
)

// Bind makes the functions of api callable from the page, as
// namespace.Name(args...), which returns a Promise of the function's
// result. namespace is a global of the page, an object that Bind makes
// (or adds to, when the page has one of that name already). api is a struct, or a pointer to one, whose exported fields are
// funcs:
//
//	b.Bind("scores", struct {
//		Save  func(name string, score int) error
//		Score func(name string) (int, error)
//	}{
//		Save:  save,
//		Score: score,
//	})
//
// and in the page:
//
//	await scores.Save("ada", 42);
//	const score = await scores.Score("ada");
//
// A field's tag `js:"name"` gives the function another name in the page,
// and `js:"-"` leaves it out, as do nil fields. Arguments and results
// pass as JSON (encoding/json), so a parameter can be of any type that a
// JSON value decodes into. Missing arguments are their parameter's zero
// value, extra ones reject the call. A function returns nothing, a value,
// an error, or a value and an error: its error rejects the Promise with
// an Error of the error's text.
//
// Functions run on the main thread between frames, as signals' functions
// do, so they can use the engine freely but hold up the game while they
// run. A function whose first parameter is a [context.Context] runs on a
// goroutine of its own instead, for work that takes a while: its context
// is cancelled when the page that called it is gone, and its result
// reaches the page in a later frame.
//
// The functions are in the page before its own scripts run when Bind is
// called before the Browser enters the tree, as the page's gd is made
// then; otherwise they're added to each page once it's loaded. Calling
// Bind again with another namespace adds another api, and with the same
// one adds its functions to it, replacing those of the same name. Only pages that have gd can call them: on the web, that
// leaves out pages of another origin.
func (b *Instance) Bind(namespace string, api any) error {
	if !validName(namespace) || reservedGlobal(namespace) {
		return fmt.Errorf("Browser.Bind: %q can't be a global of the page", namespace)
	}
	value := reflect.ValueOf(api)
	for value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return fmt.Errorf("Browser.Bind: %T is not a struct of functions", api)
	}
	found := map[string]*binding{}
	t := value.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() || field.Type.Kind() != reflect.Func {
			continue
		}
		name := field.Name
		if tag, ok := field.Tag.Lookup("js"); ok {
			if tag == "-" {
				continue
			}
			name = tag
		}
		if !validName(name) {
			return fmt.Errorf("Browser.Bind: %q can't be the name of a function in the page", name)
		}
		fn := value.Field(i)
		if fn.IsNil() {
			continue
		}
		bound, err := newBinding(fn)
		if err != nil {
			return fmt.Errorf("Browser.Bind: %s: %w", field.Name, err)
		}
		found[namespace+"."+name] = bound
	}
	if b.binds == nil {
		b.binds = map[string]*binding{}
	}
	var added []string
	for name, bound := range found {
		if _, ok := b.binds[name]; !ok {
			b.names = append(b.names, name)
			added = append(added, name)
		}
		b.binds[name] = bound
	}
	if len(added) > 0 && b.view != nil {
		b.view.eval(defineScript(added), 0)
	}
	return nil
}

// reservedGlobal reports whether name is a global of the page that a
// namespace must not take the place of.
func reservedGlobal(name string) bool {
	switch name {
	case "gd", "window", "self", "top", "parent", "frames", "globalThis",
		"document", "location", "navigator", "history", "Object", "Promise", "JSON":
		return true
	}
	return false
}

// validName reports whether name is a JavaScript identifier, as the name of
// a namespace or of one of its functions.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		letter := r == '$' || r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || r > 0x7f
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// binding is a function bound with [Instance.Bind].
type binding struct {
	fn       reflect.Value
	async    bool // takes a context.Context first, so runs on a goroutine
	params   []reflect.Type
	variadic bool
	value    bool // returns a value
	err      bool // returns an error last
}

var (
	contextType = reflect.TypeFor[context.Context]()
	errorType   = reflect.TypeFor[error]()
)

func newBinding(fn reflect.Value) (*binding, error) {
	t := fn.Type()
	bound := &binding{fn: fn, variadic: t.IsVariadic()}
	for i := 0; i < t.NumIn(); i++ {
		in := t.In(i)
		if i == 0 && in == contextType {
			bound.async = true
			continue
		}
		if in == contextType {
			return nil, errors.New("only the first parameter can be a context.Context")
		}
		bound.params = append(bound.params, in)
	}
	switch t.NumOut() {
	case 0:
	case 1:
		if t.Out(0) == errorType {
			bound.err = true
		} else {
			bound.value = true
		}
	case 2:
		if t.Out(1) != errorType {
			return nil, errors.New("a function with two results has to return an error second")
		}
		bound.value, bound.err = true, true
	default:
		return nil, errors.New("a function can return a value and an error, no more")
	}
	return bound, nil
}

// pageCall is what the page sends for a call of a bound function.
type pageCall struct {
	Session string            `json:"s"`
	ID      int               `json:"i"`
	Name    string            `json:"n"`
	Args    []json.RawMessage `json:"a"`
}

// settlement is the outcome of a call, for the page's Promise.
type settlement struct {
	session string
	id      int
	ok      bool
	value   string // JSON
}

// script settles the call's Promise in the page that made it.
func (s settlement) script() string {
	session, _ := json.Marshal(s.session)
	return "window.gd&&window.gd._settle&&window.gd._settle(" + string(session) + "," + strconv.Itoa(s.id) + "," + strconv.FormatBool(s.ok) + "," + s.value + ")"
}

func defineScript(names []string) string {
	list, _ := json.Marshal(names)
	return "window.gd&&window.gd._define&&window.gd._define(" + string(list) + ")"
}

// rejected is the settlement of a call that failed with message.
func rejected(c pageCall, message string) settlement {
	text, _ := json.Marshal(message)
	return settlement{session: c.Session, id: c.ID, value: string(text)}
}

// called runs a call the page sent, as the text of its frame.
func (b *Instance) called(text string) {
	var c pageCall
	if err := json.Unmarshal([]byte(text), &c); err != nil {
		return // not from the shim
	}
	if c.Session != b.session {
		// A new page: the calls of the one before can stop.
		if b.cancel != nil {
			b.cancel()
		}
		b.session = c.Session
		b.ctx, b.cancel = context.WithCancel(context.Background())
	}
	bound, ok := b.binds[c.Name]
	if !ok {
		b.settle(rejected(c, "Browser: "+c.Name+" isn't bound"))
		return
	}
	args, err := bound.arguments(c)
	if err != nil {
		b.settle(rejected(c, err.Error()))
		return
	}
	if !bound.async {
		b.settle(bound.run(c, args))
		return
	}
	args = append([]reflect.Value{reflect.ValueOf(b.ctx)}, args...)
	go func() {
		s := bound.run(c, args)
		b.mutex.Lock()
		b.settled = append(b.settled, s)
		b.mutex.Unlock()
	}()
}

// arguments decodes the call's arguments for the function's parameters.
func (bound *binding) arguments(c pageCall) ([]reflect.Value, error) {
	fixed := len(bound.params)
	if bound.variadic {
		fixed--
	}
	if !bound.variadic && len(c.Args) > fixed {
		return nil, fmt.Errorf("Browser: %s takes %d arguments, not %d", c.Name, fixed, len(c.Args))
	}
	var args []reflect.Value
	for i, t := range bound.params[:fixed] {
		arg := reflect.New(t)
		if i < len(c.Args) {
			if err := json.Unmarshal(c.Args[i], arg.Interface()); err != nil {
				return nil, fmt.Errorf("Browser: %s's argument %d: %w", c.Name, i+1, err)
			}
		}
		args = append(args, arg.Elem())
	}
	if bound.variadic {
		elem := bound.params[fixed].Elem()
		for i := fixed; i < len(c.Args); i++ {
			arg := reflect.New(elem)
			if err := json.Unmarshal(c.Args[i], arg.Interface()); err != nil {
				return nil, fmt.Errorf("Browser: %s's argument %d: %w", c.Name, i+1, err)
			}
			args = append(args, arg.Elem())
		}
	}
	return args, nil
}

// run calls the function and settles with its results.
func (bound *binding) run(c pageCall, args []reflect.Value) settlement {
	results := bound.fn.Call(args)
	if bound.err {
		if err, _ := results[len(results)-1].Interface().(error); err != nil {
			return rejected(c, err.Error())
		}
	}
	value := "null"
	if bound.value {
		data, err := json.Marshal(results[0].Interface())
		if err != nil {
			return rejected(c, "Browser: "+c.Name+"'s result: "+err.Error())
		}
		value = string(data)
	}
	return settlement{session: c.Session, id: c.ID, ok: true, value: value}
}

// settle sends the outcome of a call to the page.
func (b *Instance) settle(s settlement) {
	if b.view != nil && s.session == b.session {
		b.view.eval(s.script(), 0)
	}
}

// settleAsync settles the calls that goroutines have finished.
func (b *Instance) settleAsync() {
	b.mutex.Lock()
	settled := b.settled
	b.settled = nil
	b.mutex.Unlock()
	for _, s := range settled {
		b.settle(s)
	}
}

// stopCalls cancels the context of the calls still running.
func (b *Instance) stopCalls() {
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	b.session = ""
}
