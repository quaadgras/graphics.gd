//go:build android

package Browser

import (
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"graphics.gd/classdb/Engine"
	"graphics.gd/classdb/JavaClassWrapper"
	"graphics.gd/classdb/JavaObject"
	"graphics.gd/variant/Object"
)

// The system WebView, through a Java helper (internal/android) that is
// embedded as a dex file and loaded from memory, so that an export needs
// no plugin. See Browser.java for how Go and Java talk: a line of text in,
// a line of text out, through Godot's Java bridge.

//go:generate go run ./internal/android/gendex
//go:embed browser.dex
var dex []byte

const pumpedByFrames = false

// bridgeMeta is where the helper is kept, on Godot's AndroidRuntime
// singleton: objects the Java bridge returns are only borrowed, and are
// freed unless the engine holds them.
const bridgeMeta = "graphics_gd_browser"

var android struct {
	tried bool
	err   error
	views map[int]*androidView
}

type androidView struct {
	id      int
	report  func(event)
	uri     string
	name    string
	isBusy  bool
	pending string // the URL asked for, until the page reports one
	script  string // run in each page, before its own scripts where it can be
}

func open(report func(event), page pageSetup) (view, error) {
	if !android.tried {
		android.tried = true
		android.err = startAndroid()
		android.views = map[int]*androidView{}
	}
	if android.err != nil {
		return nil, android.err
	}
	page.saves, page.prints = true, true
	script := shim("function(s){window.gdbrowser.postMessage(s)}", true, page) + "\n" + bodiesScript
	reply, err := call("new", escape(script))
	if err != nil {
		return nil, err
	}
	id, err := strconv.Atoi(reply)
	if err != nil {
		return nil, fmt.Errorf("Browser: the Android WebView could not be made (%q)", reply)
	}
	v := &androidView{id: id, report: report, script: script}
	android.views[id] = v
	return v, nil
}

// startAndroid loads the helper, unless an earlier run of the program in
// the same process (the editor's) already did.
func startAndroid() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Browser: the Android WebView could not be loaded: %v", r)
		}
	}()
	if !Engine.HasSingleton("AndroidRuntime") {
		return errors.New("Browser: Godot's AndroidRuntime is missing")
	}
	runtime := Engine.GetSingleton("AndroidRuntime")
	if has, _ := Object.Call(runtime, "has_meta", bridgeMeta).(bool); has {
		return nil
	}
	object := func(v any, what string) (Object.Any, error) {
		if err := javaException(); err != nil {
			return nil, err
		}
		o, ok := v.(Object.Any)
		if !ok || o == nil {
			return nil, fmt.Errorf("Browser: the Android WebView could not be loaded (no %s)", what)
		}
		return o, nil
	}
	activity, err := object(Object.Call(runtime, "getActivity"), "activity")
	if err != nil {
		return err
	}
	parent, err := object(Object.Call(activity, "getClassLoader"), "class loader")
	if err != nil {
		return err
	}
	buffer, err := object(Object.Call(JavaClassWrapper.Wrap("java.nio.ByteBuffer"), "wrap", dex), "dex buffer")
	if err != nil {
		return err
	}
	// Android 8 (API 26) and later.
	loader, err := object(Object.Call(JavaClassWrapper.Wrap("dalvik.system.InMemoryDexClassLoader"), "InMemoryDexClassLoader", buffer, parent), "dex class loader")
	if err != nil {
		return errors.New("Browser: needs Android 8 or later")
	}
	class, err := object(Object.Call(loader, "loadClass", "graphics.gd.browser.Browser"), "helper class")
	if err != nil {
		return err
	}
	// Godot's bridge can't name a class of another class loader, so the
	// helper's entry point is called by reflection.
	methods, _ := Object.Call(class, "getMethods").([]any)
	for _, m := range methods {
		method, ok := m.(Object.Any)
		if !ok {
			continue
		}
		if name, _ := Object.Call(method, "getName").(string); name != "start" {
			continue
		}
		bridge, err := object(Object.Call(method, "invoke", nil, []any{activity}), "helper")
		if err != nil {
			return err
		}
		Object.Call(runtime, "set_meta", bridgeMeta, bridge)
		return nil
	}
	return errors.New("Browser: the Android WebView helper has no entry point")
}

func javaException() error {
	if e := JavaClassWrapper.GetException(); e != JavaObject.Nil {
		text, _ := Object.Call(e, "toString").(string)
		return errors.New("Browser: " + text)
	}
	return nil
}

// call sends the helper one operation, fields separated by tabs.
func call(fields ...string) (reply string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Browser: %v", r)
		}
	}()
	bridge, ok := Object.Call(Engine.GetSingleton("AndroidRuntime"), "get_meta", bridgeMeta).(Object.Any)
	if !ok {
		return "", errors.New("Browser: the Android WebView helper is gone")
	}
	reply, _ = Object.Call(bridge, "getNamespaceURI", strings.Join(fields, "\t")).(string)
	return reply, javaException()
}

func service() {
	if len(android.views) == 0 {
		return
	}
	reply, err := call("poll")
	if err != nil {
		return
	}
	lines := strings.Split(reply, "\n")
	// The pages' state comes after their events, but is read first, so
	// that the URL and title are the new page's when it's loaded.
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if f[0] != "S" || len(f) < 5 {
			continue
		}
		id, _ := strconv.Atoi(f[1])
		if v := android.views[id]; v != nil {
			v.uri, v.name, v.isBusy = f[2], f[3], f[4] == "1"
			if v.uri != "" {
				v.pending = ""
			}
		}
	}
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			continue
		}
		id, _ := strconv.Atoi(f[1])
		v := android.views[id]
		if v == nil {
			continue
		}
		switch {
		case f[0] == "E" && len(f) >= 4:
			if f[2] == "failed" {
				v.report(event{kind: eventFailed, text: f[3]})
			} else {
				v.report(event{kind: eventLoaded})
			}
		case f[0] == "M" && len(f) >= 3:
			v.report(event{kind: eventMessage, text: unescape(f[2])})
		case f[0] == "W" && len(f) >= 3:
			v.report(event{kind: eventOpen, text: unescape(f[2])})
		case (f[0] == "A" || f[0] == "F") && len(f) >= 4:
			kind := eventAsk
			if f[0] == "F" {
				kind = eventFiles
			}
			id, _ := strconv.Atoi(f[2])
			v.report(event{kind: kind, id: id, text: unescape(f[3])})
		case f[0] == "Q":
			v.requested(f)
		case f[0] == "R" && len(f) >= 4:
			id, _ := strconv.Atoi(f[2])
			v.report(event{kind: eventResult, id: id, text: unescape(f[3])})
		}
	}
}

func (v *androidView) send(fields ...string) {
	call(append([]string{fields[0], strconv.Itoa(v.id)}, fields[1:]...)...)
}

func (v *androidView) load(url string) {
	v.pending, v.isBusy = url, true
	v.send("load", url)
}

func (v *androidView) place(r rect, windowWidth int) {
	v.send("place", strconv.Itoa(r.x), strconv.Itoa(r.y), strconv.Itoa(r.w), strconv.Itoa(r.h), strconv.Itoa(windowWidth))
}

func (v *androidView) show(visible bool) {
	on := "0"
	if visible {
		on = "1"
	}
	v.send("show", on)
}

func (v *androidView) back()         { v.send("back") }
func (v *androidView) forward()      { v.send("forward") }
func (v *androidView) reload()       { v.send("reload") }
func (v *androidView) stop()         { v.send("stop") }
func (v *androidView) title() string { return v.name }
func (v *androidView) loading() bool { return v.isBusy }

func (v *androidView) url() string {
	if v.pending != "" {
		return v.pending
	}
	return v.uri
}

func (v *androidView) post(data string) { v.eval(postScript(data), 0) }

func (v *androidView) eval(script string, id int) {
	v.send("eval", strconv.Itoa(id), escape(script))
}

// escape and unescape the fields that may hold any text, as Browser.java
// does.
var (
	escaper   = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`)
	unescaper = strings.NewReplacer(`\\`, `\`, `\t`, "\t", `\n`, "\n")
)

func escape(s string) string   { return escaper.Replace(s) }
func unescape(s string) string { return unescaper.Replace(s) }

func (v *androidView) transparent(on bool) {
	clear := "0"
	if on {
		clear = "1"
	}
	v.send("clear", clear)
}

func (v *androidView) hits(rs []rect, all bool, width int) {
	if all {
		v.send("hits", "all")
		return
	}
	text := make([]string, 0, 4*len(rs))
	for _, r := range rs {
		text = append(text, strconv.Itoa(r.x), strconv.Itoa(r.y), strconv.Itoa(r.w), strconv.Itoa(r.h))
	}
	v.send("hits", strings.Join(text, ","))
}

func (v *androidView) close() {
	v.send("close")
	delete(android.views, v.id)
}

func (v *androidView) allow(id int, yes bool) {
	on := "0"
	if yes {
		on = "1"
	}
	v.send("allow", strconv.Itoa(id), on)
}

func (v *androidView) files(id int, paths []string) {
	v.send("files", strconv.Itoa(id), escape(strings.Join(paths, "\n")))
}

func (v *androidView) saves() {}
func (v *androidView) print() { v.send("print") }
