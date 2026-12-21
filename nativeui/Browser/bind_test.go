package Browser

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func bindingOf(t *testing.T, fn any) *binding {
	t.Helper()
	bound, err := newBinding(reflect.ValueOf(fn))
	if err != nil {
		t.Fatal(err)
	}
	return bound
}

func callOf(name string, args ...string) pageCall {
	c := pageCall{Session: "s", ID: 7, Name: name}
	for _, arg := range args {
		c.Args = append(c.Args, json.RawMessage(arg))
	}
	return c
}

func settled(t *testing.T, bound *binding, c pageCall) settlement {
	t.Helper()
	args, err := bound.arguments(c)
	if err != nil {
		return rejected(c, err.Error())
	}
	if bound.async {
		args = append([]reflect.Value{reflect.ValueOf(context.Background())}, args...)
	}
	return bound.run(c, args)
}

func TestBindingResults(t *testing.T) {
	type point struct{ X, Y int }
	for _, test := range []struct {
		name  string
		fn    any
		args  []string
		ok    bool
		value string
	}{
		{"nothing", func() {}, nil, true, "null"},
		{"value", func(a, b int) int { return a + b }, []string{"2", "3"}, true, "5"},
		{"struct", func(p point) point { return point{p.Y, p.X} }, []string{`{"X":1,"Y":2}`}, true, `{"X":2,"Y":1}`},
		{"error", func() error { return errors.New("no") }, nil, false, `"no"`},
		{"nil error", func() error { return nil }, nil, true, "null"},
		{"value and error", func(s string) (string, error) { return strings.ToUpper(s), nil }, []string{`"hi"`}, true, `"HI"`},
		{"value and failure", func() (int, error) { return 0, errors.New("bad") }, nil, false, `"bad"`},
		{"missing argument", func(a int, s string) string { return s }, []string{"1"}, true, `""`},
		{"extra argument", func(a int) int { return a }, []string{"1", "2"}, false, ""},
		{"wrong type", func(a int) int { return a }, []string{`"x"`}, false, ""},
		{"variadic", func(prefix string, n ...int) int { return len(prefix) + len(n) }, []string{`"ab"`, "1", "2", "3"}, true, "5"},
		{"context", func(ctx context.Context, a int) int { return a * 2 }, []string{"4"}, true, "8"},
		{"unencodable", func() func() { return func() {} }, nil, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := settled(t, bindingOf(t, test.fn), callOf(test.name, test.args...))
			if s.ok != test.ok {
				t.Fatalf("ok = %v, want %v (value %s)", s.ok, test.ok, s.value)
			}
			if test.value != "" && s.value != test.value {
				t.Fatalf("value = %s, want %s", s.value, test.value)
			}
			if s.session != "s" || s.id != 7 {
				t.Fatalf("settles %q %d, not the call's", s.session, s.id)
			}
		})
	}
}

func TestBindingSignatures(t *testing.T) {
	for _, fn := range []any{
		func() (int, int) { return 0, 0 },
		func() (int, string, error) { return 0, "", nil },
		func(a int, ctx context.Context) {},
	} {
		if _, err := newBinding(reflect.ValueOf(fn)); err == nil {
			t.Errorf("%T is bound, want an error", fn)
		}
	}
	if !bindingOf(t, func(context.Context) {}).async {
		t.Error("a function with a context isn't async")
	}
}

func TestBind(t *testing.T) {
	var b Instance
	type api struct {
		Save    func(string) error
		Renamed func() int `js:"score"`
		Skipped func()     `js:"-"`
		Nil     func()
		NotFunc int
		private func()
	}
	if err := b.Bind("app", &api{Save: func(string) error { return nil }, Renamed: func() int { return 1 }, Skipped: func() {}, private: func() {}}); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(b.names, ","), "app.Save,app.score"; got != want && got != "app.score,app.Save" {
		t.Fatalf("bound %s, want %s", got, want)
	}
	if err := b.Bind("gd", struct{ Save func() }{func() {}}); err == nil {
		t.Error("a namespace took the place of gd")
	}
	if err := b.Bind("app", struct {
		Save func() `js:"a-b"`
	}{func() {}}); err == nil {
		t.Error("a function had a name that isn't an identifier")
	}
	if err := b.Bind("app", 42); err == nil {
		t.Error("42 is bound")
	}
	// Binding a name again replaces it without adding it twice.
	if err := b.Bind("app", struct{ Save func() }{func() {}}); err != nil {
		t.Fatal(err)
	}
	if len(b.names) != 2 {
		t.Fatalf("names %v after binding Save again", b.names)
	}
	// The same name in another namespace is another function.
	if err := b.Bind("other", struct{ Save func() }{func() {}}); err != nil {
		t.Fatal(err)
	}
	if len(b.names) != 3 {
		t.Fatalf("names %v after binding Save again", b.names)
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"Save": true, "save2": true, "$x": true, "_hidden": true, "2go": false,
		"a-b": false, "": false, "naïve": true,
	} {
		if validName(name) != want {
			t.Errorf("validName(%q) = %v", name, !want)
		}
	}
}

func TestSettlementScript(t *testing.T) {
	s := settlement{session: `a"b`, id: 3, ok: true, value: `{"x":1}`}
	if got, want := s.script(), `window.gd&&window.gd._settle&&window.gd._settle("a\"b",3,true,{"x":1})`; got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}
