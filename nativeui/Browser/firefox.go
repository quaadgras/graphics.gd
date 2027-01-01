//go:build linux && !android && cgo

package Browser

// Firefox, where WebKitGTK and Chromium are both missing: the browser
// runs as a program of its own, with its windows on the Browser's
// compositor, and Go drives it through WebDriver BiDi over a WebSocket
// (ws.go). Each view is one of its windows, drawn as GTK's, without the
// browser's UI above the page (hidden with userChrome.css, cropped
// with compView's cut as a fallback).

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/Input"
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/classdb/InputEventKey"
	gd "graphics.gd/internal"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
)

var firefoxNames = []string{"firefox", "firefox-nightly", "firefox-esr"}

func firefoxFind() string {
	for _, name := range firefoxNames {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

var (
	firefoxNow   *firefoxBrowser // the one new views open in, if it runs
	firefoxViews = map[int]*firefoxView{}
	firefoxIDs   int
)

// firefoxBrowser is a Firefox process and Go's connection to it.
//
// It either runs or has exited: whatever else goes wrong (it doesn't
// start, the connection breaks) kills the process, so that every failure
// ends in exited. Its views are then lost, for good, and the next view
// opened starts another Firefox.
type firefoxBrowser struct {
	cmd      *exec.Cmd
	exited   chan struct{}           // closed once the process has exited
	children map[string]*firefoxView // frames' contexts -> their page's view
	windows  map[string]string       // windows' contexts that no view has (yet) -> their openers'

	mu        sync.Mutex
	ws        *wsConn // nil until connected
	next      int
	calls     map[int]func(result json.RawMessage, err error)
	in        []ffMessage
	ready     bool   // session made, preload and intercept set
	initial   string // the first window's context, until a view takes it
	collector string
	quitting  bool // asked to close: its connection ends before it has
}

func newFirefoxBrowser(cmd *exec.Cmd) *firefoxBrowser {
	return &firefoxBrowser{
		cmd:      cmd,
		exited:   make(chan struct{}),
		calls:    map[int]func(json.RawMessage, error){},
		children: map[string]*firefoxView{},
		windows:  map[string]string{},
	}
}

// wait waits for the process, which has started, to exit.
func (b *firefoxBrowser) wait() {
	_ = b.cmd.Wait()
	close(b.exited)
}

func (b *firefoxBrowser) dead() bool {
	select {
	case <-b.exited:
		return true
	default:
		return false
	}
}

// quit has it close as the game ends, and waits until it has: it writes
// what the pages stored a few seconds late, and dies with the game.
func (b *firefoxBrowser) quit() {
	b.mu.Lock()
	ready := b.ready
	b.quitting = true
	b.mu.Unlock()
	if ready && !b.dead() {
		b.call("browser.close", map[string]any{}, nil)
		select {
		case <-b.exited:
		case <-time.After(3 * time.Second):
		}
	}
	b.kill()
}

func (b *firefoxBrowser) kill() { _ = b.cmd.Process.Kill() }

type ffMessage struct {
	ID      int             `json:"id,omitempty"`
	Type    string          `json:"type,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
	Message string          `json:"message,omitempty"`
}

// call sends a command, and calls done with its result from a later
// service, if done isn't nil. If Firefox exits first, that's an error.
func (b *firefoxBrowser) call(method string, params any, done func(json.RawMessage, error)) {
	b.mu.Lock()
	b.next++
	id, ws := b.next, b.ws
	if done != nil {
		b.calls[id] = done // before writing: the reply may be fast
	}
	b.mu.Unlock()
	data, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err == nil {
		err = ws.writeText(data)
	}
	if err != nil {
		b.kill()
	}
}

// read queues Firefox's messages, for service to deliver.
func (b *firefoxBrowser) read(ws *wsConn) {
	defer ws.close()
	for {
		data, err := ws.readMessage()
		if err != nil {
			b.mu.Lock()
			quitting := b.quitting
			b.mu.Unlock()
			if !quitting {
				b.kill()
			}
			return
		}
		var m ffMessage
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		b.mu.Lock()
		b.in = append(b.in, m)
		b.mu.Unlock()
	}
}

var firefoxAtExit sync.Once

// firefoxStart runs Firefox (a variable for the tests).
var firefoxStart = func() (*firefoxBrowser, error) {
	path := firefoxFind()
	if path == "" {
		return nil, errors.New("Browser: neither WebKitGTK, a Chromium-family browser nor Firefox is installed")
	}
	home := browserHome()
	dir := filepath.Join(home, "firefox")
	if err := os.MkdirAll(filepath.Join(dir, "chrome"), 0o700); err != nil {
		return nil, errors.New("Browser: " + err.Error())
	}
	// First-run pages, default-browser checks, telemetry, session
	// restore and update prompts off; the popup blocker on, which Firefox
	// turns off when driven.
	userjs := `user_pref("toolkit.legacyUserProfileCustomizations.stylesheets", true);
user_pref("browser.shell.checkDefaultBrowser", false);
user_pref("browser.startup.homepage_override.mstone", "ignore");
user_pref("browser.startup.homepage", "about:blank");
user_pref("browser.startup.page", 0);
user_pref("browser.startup.upgradeDialog.lastShown", 0);
user_pref("browser.link.open_newwindow", 2);
user_pref("browser.link.open_newwindow.restriction", 0);
user_pref("dom.disable_open_during_load", true);
user_pref("datareporting.policy.dataSubmissionEnabled", false);
user_pref("toolkit.startup.max_resumed_crashes", -1);
user_pref("app.shield.optoutStudies", true);
user_pref("browser.aboutwelcome.enabled", false);
user_pref("browser.newtabpage.enabled", false);
user_pref("browser.newtabpage.activity-stream.feeds.section.topstories", false);
user_pref("app.update.enabled", false);
user_pref("browser.download.useDownloadDir", true);
user_pref("browser.download.folderList", 2);
user_pref("browser.download.always_ask_before_handling_new_types", false);
user_pref("browser.download.alwaysOpenPanel", false);
user_pref("browser.download.dir", ` + strconv.Quote(downloadDir()) + `);
`
	userjs += firefoxAutoplay()
	if err := os.WriteFile(filepath.Join(dir, "user.js"), []byte(userjs), 0o600); err != nil {
		return nil, errors.New("Browser: " + err.Error())
	}
	// Hide the browser's UI: if this works, no crop is needed. The
	// compView crop remains as a fallback for infobars etc.
	// #tabbrowser-tabbox holds the content itself: collapsing it
	// shrinks the page to a minimum-size box (25x25).
	usercss := `#navigator-toolbox, #TabsToolbar, #nav-bar, #titlebar, #sidebar-main,
#sidebar-box, #PersonalToolbar { visibility: collapse !important; }
#browser { margin-top: 0 !important; }
`
	if err := os.WriteFile(filepath.Join(dir, "chrome", "userChrome.css"), []byte(usercss), 0o600); err != nil {
		return nil, errors.New("Browser: " + err.Error())
	}
	cmd := exec.Command(path,
		"--no-remote", "--new-instance",
		"--profile", dir,
		"--remote-debugging-port=0",
		"about:blank",
	)
	cmd.Env = append(browserEnv(home), "MOZ_ENABLE_WAYLAND=1", "MOZ_DISABLE_AUTO_SAFE_MODE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	// A file of Go's, not a writer: Wait would wait for Firefox's own
	// child processes to close a writer's pipe too.
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, errors.New("Browser: " + err.Error())
	}
	cmd.Stderr = pw
	err = cmd.Start()
	_ = pw.Close()
	if err != nil {
		_ = pr.Close()
		return nil, errors.New("Browser: " + err.Error())
	}
	b := newFirefoxBrowser(cmd)
	go b.wait()
	go b.setup(pr)
	firefoxAtExit.Do(func() {
		gd.RegisterCleanup(func() {
			if firefoxNow != nil {
				firefoxNow.quit()
			}
		})
	})
	return b, nil
}

// setup waits for Firefox's BiDi address on its stderr, connects, and
// makes the session. It runs in a goroutine; views wait for ready.
func (b *firefoxBrowser) setup(stderr io.ReadCloser) {
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	var wsurl string
	timeout := time.AfterFunc(30*time.Second, b.kill)
	defer timeout.Stop()
	for sc.Scan() {
		if i := strings.Index(sc.Text(), "WebDriver BiDi listening on ws://"); i >= 0 {
			wsurl = strings.Fields(sc.Text()[i+len("WebDriver BiDi listening on "):])[0]
			// Path /session is where this Firefox serves BiDi; the
			// printed root returns 200 instead of an upgrade.
			if !strings.HasSuffix(wsurl, "/session") {
				wsurl += "/session"
			}
			break
		}
	}
	// Keep draining stderr so the pipe never fills.
	go func() {
		defer stderr.Close()
		_, _ = io.Copy(io.Discard, stderr)
	}()
	if wsurl == "" {
		b.kill()
		return
	}
	ws, err := wsDial(wsurl)
	if err != nil {
		b.kill()
		return
	}
	b.mu.Lock()
	b.ws = ws
	b.mu.Unlock()
	go b.read(ws)
	wait := func(method string, params any) (json.RawMessage, error) {
		type reply struct {
			r   json.RawMessage
			err error
		}
		done := make(chan reply, 1)
		b.call(method, params, func(r json.RawMessage, err error) { done <- reply{r, err} })
		select {
		case got := <-done:
			return got.r, got.err
		case <-b.exited:
			return nil, errFirefoxClosed
		}
	}
	if _, err := wait("session.new", map[string]any{"capabilities": map[string]any{"alwaysMatch": map[string]any{
		// It shows its own dialogs, but for files, which Go asks for.
		"unhandledPromptBehavior": map[string]any{"default": "ignore", "file": "dismiss"},
	}}}); err != nil {
		b.kill()
		return
	}
	if _, err := wait("session.subscribe", map[string]any{"events": []string{
		"browsingContext.navigationStarted", "browsingContext.load",
		"browsingContext.domContentLoaded",
		"browsingContext.fragmentNavigated", "browsingContext.historyUpdated",
		"browsingContext.navigationFailed",
		"browsingContext.contextCreated", "browsingContext.contextDestroyed",
		"script.message", "network.beforeRequestSent",
	}}); err != nil {
		b.kill()
		return
	}
	// Where it can say that a page wants files.
	_, _ = wait("session.subscribe", map[string]any{"events": []string{"input.fileDialogOpened"}})
	// Serve's pages may use anything; it asks the user for the others.
	for _, name := range []string{"camera", "microphone", "geolocation", "notifications", "persistent-storage", "screen-wake-lock", "midi", "clipboard-read", "clipboard-write"} {
		_, _ = wait("permissions.setPermission", map[string]any{
			"descriptor": map[string]any{"name": name}, "state": "granted", "origin": strings.TrimSuffix(firefoxServeURL, "/"),
		}) // one it doesn't know is an error
	}
	// Preload script, registered once for all contexts, with two
	// channel arguments: send() for page messages, report() for the
	// page's size and title, routed by script.message's channel.
	if _, err := wait("script.addPreloadScript", map[string]any{
		"functionDeclaration": firefoxPreload(),
		"arguments": []map[string]any{
			{"type": "channel", "value": map[string]any{"channel": "gd"}},
			{"type": "channel", "value": map[string]any{"channel": "gd-meta"}},
		},
	}); err != nil {
		b.kill()
		return
	}
	if _, err := wait("network.addIntercept", map[string]any{
		"phases": []string{"beforeRequestSent"},
		"urlPatterns": []map[string]any{
			{"type": "pattern", "protocol": "https", "hostname": "app.localhost"},
		},
	}); err != nil {
		b.kill()
		return
	}
	// Requests' bodies, for Serve's handler.
	if r, err := wait("network.addDataCollector", map[string]any{
		"dataTypes":          []string{"request"},
		"maxEncodedDataSize": 100 << 20,
	}); err == nil {
		var c struct {
			Collector string `json:"collector"`
		}
		if json.Unmarshal(r, &c) == nil {
			b.collector = c.Collector
		}
	}
	// The window Firefox opens with, for the first view.
	r, err := wait("browsingContext.getTree", map[string]any{"maxDepth": 0})
	if err != nil {
		b.kill()
		return
	}
	var tree struct {
		Contexts []struct {
			Context string `json:"context"`
		} `json:"contexts"`
	}
	_ = json.Unmarshal(r, &tree)
	b.mu.Lock()
	if len(tree.Contexts) > 0 {
		b.initial = tree.Contexts[0].Context
	}
	b.ready = true
	b.mu.Unlock()
}

var errFirefoxClosed = errors.New("Browser: Firefox closed the page")

func firefoxPreload() string {
	return `function(send, report){
` + shim(`function(s){send(s)}`, true, pageSetup{}) + `
(function(w){if(w!==w.top)return;var d=w.document,t=null;
function r(){report("s"+w.innerHeight)}
function n(){if(d.title!==t){t=d.title;report("t"+t)}}
w.addEventListener("resize",r);r();
w.addEventListener("focusin",function(e){var t=e.composedPath()[0];report("p"+(t&&t.type==="password"?1:0))},true);
new MutationObserver(n).observe(d,{subtree:true,childList:true,characterData:true});n()})(window);
` + firefoxNoMenuScript + `}`
}

// firefoxSetupPreload defines this view's bound functions, and its
// domains, in a preload script for its context only.
func firefoxSetupPreload(page pageSetup) string {
	return `function(){window.gd&&window.gd._define&&window.gd._define(` + mustJSONList(page.names) + `);` + domainsScript(page.domains, page.key) + `}`
}

func mustJSONList(names []string) string {
	if names == nil {
		return "[]"
	}
	b, _ := json.Marshal(names)
	return string(b)
}

const firefoxNoMenuScript = `window.addEventListener("contextmenu",function(e){e.preventDefault()});`

func firefoxActive() bool { return len(firefoxViews) > 0 }

// firefoxService delivers the messages of the views' browsers, once a frame.
func firefoxService() {
	for _, v := range firefoxViews {
		v.b.service() // again for each of its views, with nothing left to do
	}
	for _, v := range firefoxViews {
		v.poll()
	}
}

func (b *firefoxBrowser) service() {
	dead := b.dead() // before taking its last messages
	b.mu.Lock()
	in, ready := b.in, b.ready
	b.in = nil
	b.mu.Unlock()
	for _, m := range in {
		if m.ID == 0 {
			firefoxEvent(b, m)
			continue
		}
		b.mu.Lock()
		done, ok := b.calls[m.ID]
		delete(b.calls, m.ID)
		b.mu.Unlock()
		if !ok {
			continue
		}
		if m.Type == "error" || m.Error != "" {
			text := m.Error
			if m.Message != "" {
				text += ": " + m.Message
			}
			done(nil, errors.New("Browser: "+text))
		} else {
			done(m.Result, nil)
		}
	}
	if !dead {
		return
	}
	err := errFirefoxClosed
	if !ready {
		err = errors.New("Browser: Firefox could not be started")
	}
	// The views first: their calls' errors are then no news to them.
	for _, v := range firefoxViews {
		if v.b == b {
			v.lost(err)
		}
	}
	b.mu.Lock()
	calls := b.calls
	b.calls = map[int]func(json.RawMessage, error){}
	b.mu.Unlock()
	for _, done := range calls {
		done(nil, err)
	}
}

func firefoxEvent(b *firefoxBrowser, m ffMessage) {
	var p struct {
		Context string  `json:"context"`
		Parent  *string `json:"parent"`
		Opener  string  `json:"originalOpener"`
	}
	// Handle network events before the empty-context return, so a
	// request with a null context is still failed rather than hung.
	if m.Method == "network.beforeRequestSent" {
		var rq struct {
			Context string `json:"context"`
		}
		_ = json.Unmarshal(m.Params, &rq)
		if v := firefoxViewOf(b, rq.Context); v != nil {
			v.event(m.Method, m.Params)
		} else if isBlocked(m.Params) {
			var rr struct {
				Request struct {
					Request string `json:"request"`
				} `json:"request"`
			}
			if json.Unmarshal(m.Params, &rr) == nil && rr.Request.Request != "" {
				b.call("network.failRequest", map[string]any{"request": rr.Request.Request, "status": "failed"}, nil)
			}
		}
		return
	}
	if json.Unmarshal(m.Params, &p) == nil && m.Method == "browsingContext.contextCreated" && p.Parent != nil {
		if v := firefoxViewOf(b, *p.Parent); v != nil {
			b.children[p.Context] = v
		}
	} else if m.Method == "browsingContext.contextCreated" && p.Context != "" {
		b.windows[p.Context] = p.Opener
	}
	if m.Method == "browsingContext.contextDestroyed" {
		delete(b.children, p.Context)
		delete(b.windows, p.Context)
		for _, v := range firefoxViews {
			if v.ctx == p.Context {
				v.lost(errFirefoxClosed)
				break
			}
		}
		return
	}
	if m.Method == "script.message" {
		var sm struct {
			Channel string `json:"channel"`
			Source  struct {
				Context string `json:"context"`
			} `json:"source"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(m.Params, &sm) != nil {
			return
		}
		text := ""
		if len(sm.Data) > 0 && sm.Data[0] == '"' {
			_ = json.Unmarshal(sm.Data, &text)
		} else {
			var rv struct {
				Type  string          `json:"type"`
				Value json.RawMessage `json:"value"`
			}
			if json.Unmarshal(sm.Data, &rv) == nil && rv.Type == "string" {
				_ = json.Unmarshal(rv.Value, &text)
			}
		}
		for _, v := range firefoxViews {
			if v.ctx == sm.Source.Context {
				if sm.Channel == "gd-meta" {
					v.meta(text)
				} else {
					v.channel(text)
				}
				break
			}
		}
		return
	}
	if json.Unmarshal(m.Params, &p) != nil || p.Context == "" {
		return
	}
	for _, v := range firefoxViews {
		if v.ctx == p.Context {
			v.event(m.Method, m.Params)
			return
		}
	}
	if opener, ok := b.windows[p.Context]; ok && m.Method == "browsingContext.navigationStarted" {
		// A window that a page opened: only those go anywhere before a
		// view has them.
		var n struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(m.Params, &n) != nil || n.URL == "" || n.URL == "about:blank" {
			return
		}
		delete(b.windows, p.Context)
		b.call("browsingContext.close", map[string]any{"context": p.Context}, nil)
		for _, v := range firefoxViews {
			if v.b == b && (v.ctx == opener || opener == "" && len(firefoxViews) == 1) {
				v.report(event{kind: eventOpen, text: fromFirefox(n.URL)})
				return
			}
		}
		openOutside(n.URL)
	}
}

func isBlocked(params json.RawMessage) bool {
	var p struct {
		IsBlocked bool `json:"isBlocked"`
	}
	return json.Unmarshal(params, &p) == nil && p.IsBlocked
}

// firefoxViewOf finds the view a context belongs to, top-level or frame.
func firefoxViewOf(b *firefoxBrowser, ctx string) *firefoxView {
	if ctx == "" {
		return nil
	}
	for _, v := range firefoxViews {
		if v.ctx == ctx {
			return v
		}
	}
	return b.children[ctx]
}

type firefoxView struct {
	compView
	b           *firefoxBrowser // the browser it's in
	report      func(event)
	page        pageSetup
	asked       bool   // for its window
	ctx         string // its page's context, once known
	preloadDone bool
	ready       bool // shown on the compositor, its first page left
	gone        bool // lost, or closed by Go
	want        string
	pageURL     string
	pageTitle   string
	isLoading   bool
	navID       string
	navSeq      int
	pending     bool
	cancelled   bool
	failedNav   string
	clear       bool
	hitRects    []rect
	hitAll      bool
	requests    map[int]string // Go request id -> BiDi request id
	paused      map[int]pageRequest
	inputs      map[int]map[string]any // <input>s that wait for files
}

func openFirefox(report func(event), page pageSetup) (view, error) {
	if compositor == nil {
		startCompositor()
		if compositor == nil {
			return nil, errors.New(gpuWhy)
		}
	}
	id := firefoxIDs
	firefoxIDs++
	v := &firefoxView{
		compView: compView{cid: id},
		report:   report,
		page:     page,
		hitAll:   true,
		requests: map[int]string{},
		paused:   map[int]pageRequest{},
	}
	// The global preload script defines gd without binds; adopt()
	// adds a per-view preload with this view's.
	if firefoxNow == nil || firefoxNow.dead() {
		b, err := firefoxStart()
		if err != nil {
			return nil, err
		}
		firefoxNow = b
	}
	v.b = firefoxNow
	firefoxViews[id] = v
	return v, nil
}

const firefoxServeURL = "https://app.localhost/"

func toFirefox(u string) string {
	if rest, ok := strings.CutPrefix(u, serveURL); ok {
		return firefoxServeURL + rest
	}
	return u
}

func fromFirefox(u string) string {
	if rest, ok := strings.CutPrefix(u, firefoxServeURL); ok {
		return serveURL + rest
	}
	return u
}

func (v *firefoxView) fail(err error) {
	if !v.gone {
		v.report(event{kind: eventFailed, text: err.Error()})
	}
}

// lost is the view's page gone, for err. It never comes back.
func (v *firefoxView) lost(err error) {
	if v.gone {
		return
	}
	v.gone = true // first: the game may use the view as it's told
	v.report(event{kind: eventFailed, text: err.Error()})
}

// poll asks for the view's window once Firefox is ready, then loads the
// page wanted once the window is on the compositor.
func (v *firefoxView) poll() {
	switch {
	case v.gone || v.ready:
	case !v.asked:
		v.b.mu.Lock()
		ready, ctx := v.b.ready, v.b.initial
		if ready {
			v.b.initial = ""
		}
		v.b.mu.Unlock()
		if !ready {
			return
		}
		v.asked = true
		if ctx != "" {
			v.adopt(ctx)
			return
		}
		v.b.call("browsingContext.create", map[string]any{"type": "window"}, func(r json.RawMessage, err error) {
			var c struct {
				Context string `json:"context"`
			}
			if err == nil {
				err = json.Unmarshal(r, &c)
			}
			if err != nil {
				v.lost(err)
				return
			}
			v.adopt(c.Context)
		})
	case v.preloadDone && compositor.comp.hasWindow(v.cid):
		v.ready = true
		if v.want != "" {
			v.navigate(v.want)
		}
	}
}

func (v *firefoxView) adopt(ctx string) {
	delete(v.b.windows, ctx)
	if v.gone {
		v.b.call("browsingContext.close", map[string]any{"context": ctx}, nil)
		return
	}
	v.ctx = ctx
	v.b.call("browsingContext.activate", map[string]any{"context": ctx}, nil)
	// Title the blank document so titled() matches this window.
	v.evaluate("document.title='gd-browser-"+strconv.Itoa(v.cid)+"'", 0)
	// This view's part of the shim, before the page's scripts run.
	v.b.call("script.addPreloadScript", map[string]any{
		"functionDeclaration": firefoxSetupPreload(v.page),
		"contexts":            []string{ctx},
	}, func(_ json.RawMessage, err error) {
		if err != nil {
			v.fail(err)
		}
		v.preloadDone = true
	})
}

func (v *firefoxView) channel(text string) {
	v.report(event{kind: eventMessage, text: text})
}

func (v *firefoxView) meta(text string) {
	if rest, ok := strings.CutPrefix(text, "s"); ok {
		// As chrome.go: layers() waits for the window and page
		// sizes to settle before cutting.
		if inner, err := strconv.Atoi(rest); err == nil {
			v.inner = inner
		}
		return
	}
	if rest, ok := strings.CutPrefix(text, "p"); ok {
		v.secret = rest == "1" // which it doesn't tell the compositor
		return
	}
	if rest, ok := strings.CutPrefix(text, "t"); ok && v.ready {
		v.pageTitle = rest
	}
}

func (v *firefoxView) event(method string, params json.RawMessage) {
	switch method {
	case "browsingContext.navigationStarted":
		var p struct {
			URL        string `json:"url"`
			Navigation string `json:"navigation"`
		}
		if json.Unmarshal(params, &p) == nil && p.URL != "" {
			// A start for the navigation stop() cancelled does
			// not undo the stop.
			if v.pending && v.cancelled {
				return
			}
			v.cancelled = false
			v.pageURL = fromFirefox(p.URL)
			v.isLoading = true
			v.navID = p.Navigation
		}
	case "browsingContext.load":
		v.isLoading = false
		if v.clear {
			v.applyKey()
		}
		var lp struct {
			Navigation string `json:"navigation"`
			URL        string `json:"url"`
		}
		// A failed navigation still loads its error page.
		if json.Unmarshal(params, &lp) == nil && ((lp.Navigation != "" && lp.Navigation == v.failedNav) || strings.HasPrefix(lp.URL, "about:neterror")) {
			v.failedNav = ""
			return
		}
		if lp.URL != "" && lp.Navigation != "" && lp.Navigation == v.navID {
			v.pageURL = fromFirefox(lp.URL) // where it was redirected
		}
		if v.ready && v.pageURL != "" {
			v.report(event{kind: eventLoaded})
		}
	case "browsingContext.domContentLoaded":
		if v.clear {
			v.applyKey()
		}
		var dp struct {
			URL        string `json:"url"`
			Navigation string `json:"navigation"`
		}
		// A failed navigation loads its error page; this is the
		// only failure signal for page-started navigations
		// (probed: no navigationFailed event arrives).
		if json.Unmarshal(params, &dp) == nil && strings.HasPrefix(dp.URL, "about:neterror") && !v.pending && !v.cancelled && dp.Navigation != "" && dp.Navigation != v.failedNav && (v.navID == "" || dp.Navigation == v.navID) {
			v.failedNav = dp.Navigation
			v.isLoading = false
			v.fail(errors.New("Browser: navigation failed"))
		}
	case "input.fileDialogOpened":
		var p struct {
			Element struct {
				ID string `json:"sharedId"`
			} `json:"element"`
			Multiple bool `json:"multiple"`
		}
		if json.Unmarshal(params, &p) != nil || p.Element.ID == "" {
			return
		}
		element := map[string]any{"sharedId": p.Element.ID}
		several := "0"
		if p.Multiple {
			several = "1"
		}
		v.b.call("script.callFunction", map[string]any{
			"functionDeclaration": "function(e){return e.accept}", "arguments": []any{element},
			"target": map[string]any{"context": v.ctx}, "awaitPromise": false,
		}, func(r json.RawMessage, err error) {
			var a struct {
				Result struct {
					Value string `json:"value"`
				} `json:"result"`
			}
			_ = json.Unmarshal(r, &a)
			firefoxRequests++
			if v.inputs == nil {
				v.inputs = map[int]map[string]any{}
			}
			v.inputs[firefoxRequests] = element
			v.report(event{kind: eventFiles, id: firefoxRequests, text: several + "\n" + a.Result.Value})
		})
	case "browsingContext.fragmentNavigated":
		var p struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(params, &p) == nil && p.URL != "" {
			v.pageURL = fromFirefox(p.URL)
		}
	case "browsingContext.historyUpdated":
		var p struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(params, &p) == nil && p.URL != "" {
			v.pageURL = fromFirefox(p.URL)
		}
	case "browsingContext.navigationFailed":
		var p struct {
			URL        string `json:"url"`
			Navigation string `json:"navigation"`
			Error      struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		// The navigate reply is the only reporter while a
		// commanded navigation is outstanding. Failures for
		// page-started navigations (and Reload/Back/Forward
		// once their reply has arrived) report here.
		if v.pending || v.cancelled {
			return
		}
		if p.Navigation != "" && v.navID != "" && p.Navigation != v.navID {
			return
		}
		if p.Navigation != "" && p.Navigation == v.failedNav {
			return
		}
		v.failedNav = p.Navigation
		v.isLoading = false
		text := p.Error.Message
		if text == "" {
			text = p.Error.Type
		}
		if text == "" {
			text = "navigation failed"
		}
		v.fail(errors.New("Browser: " + text))
	case "network.beforeRequestSent":
		if !isBlocked(params) {
			return // not intercepted: an ordinary request
		}
		var p struct {
			Request struct {
				Request string `json:"request"`
				URL     string `json:"url"`
				Method  string `json:"method"`
				Headers []struct {
					Name  string `json:"name"`
					Value struct {
						Type  string          `json:"type"`
						Value json.RawMessage `json:"value"`
					} `json:"value"`
				} `json:"headers"`
				BodySize int `json:"bodySize"`
			} `json:"request"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		r := pageRequest{method: p.Request.Method, url: fromFirefox(p.Request.URL), header: http.Header{}}
		for _, h := range p.Request.Headers {
			if h.Value.Type == "string" {
				var s string
				_ = json.Unmarshal(h.Value.Value, &s)
				r.header.Set(h.Name, s)
			}
		}
		firefoxRequests++
		id := firefoxRequests
		v.requests[id] = p.Request.Request
		v.paused[id] = r
		if p.Request.BodySize > 0 {
			params := map[string]any{"request": p.Request.Request, "dataType": "request"}
			if v.b.collector != "" {
				params["collector"] = v.b.collector
			}
			v.b.call("network.getData", params, func(gr json.RawMessage, err error) {
				body, err := firefoxBody(gr, err)
				if err != nil { // the handler mustn't take it for an empty one
					v.respond(id, http.StatusInternalServerError, http.Header{"Content-Type": {"text/plain"}}, []byte("Browser: no request body: "+err.Error()))
					return
				}
				if pr, ok := v.paused[id]; ok {
					pr.body = body
					v.paused[id] = pr
				}
				v.report(event{kind: eventRequest, id: id})
			})
			return
		}
		v.report(event{kind: eventRequest, id: id})
	}
}

var firefoxRequests int

// firefoxBody is a network.getData's result: text if it can be, or base64.
func firefoxBody(result json.RawMessage, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	var data struct {
		Bytes struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"bytes"`
	}
	if err := json.Unmarshal(result, &data); err != nil {
		return nil, err
	}
	switch data.Bytes.Type {
	case "string":
		return []byte(data.Bytes.Value), nil
	case "base64":
		return base64.StdEncoding.DecodeString(data.Bytes.Value)
	}
	return nil, errors.New("Firefox sent it as " + data.Bytes.Type)
}

func (v *firefoxView) navCall(method string, params map[string]any) {
	v.navSeq++
	seq := v.navSeq
	v.pending = true
	v.cancelled = false
	v.b.call(method, params, func(_ json.RawMessage, err error) {
		// Only the latest command's reply counts. A cancelled
		// (stopped) command's error is not a failure.
		if seq != v.navSeq {
			return
		}
		v.pending = false
		if err != nil {
			v.isLoading = false
			if !v.cancelled {
				v.failedNav = v.navID
				v.fail(err)
			}
		}
	})
}

func (v *firefoxView) navigate(u string) {
	v.pageURL = u
	v.navCall("browsingContext.navigate", map[string]any{"context": v.ctx, "url": toFirefox(u)})
}

func (v *firefoxView) evaluate(script string, id int) {
	if !v.live() {
		if id != 0 {
			v.report(event{kind: eventError, id: id, text: "Browser: the page isn't loaded"})
		}
		return
	}
	v.b.call("script.evaluate", map[string]any{
		"expression":      script,
		"target":          map[string]any{"context": v.ctx},
		"awaitPromise":    false,
		"resultOwnership": "none",
	}, func(r json.RawMessage, err error) {
		if id == 0 {
			return
		}
		var e struct {
			Type             string          `json:"type"`
			Result           json.RawMessage `json:"result"`
			ExceptionDetails *struct {
				Text      string          `json:"text"`
				Exception json.RawMessage `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if err == nil {
			err = json.Unmarshal(r, &e)
		}
		switch {
		case err != nil:
			v.report(event{kind: eventError, id: id, text: err.Error()})
		case e.Type == "exception":
			text := ""
			if e.ExceptionDetails != nil {
				text = e.ExceptionDetails.Text
			}
			v.report(event{kind: eventError, id: id, text: text})
		case e.Type == "success":
			converted, _ := remoteToJSON(e.Result)
			v.report(event{kind: eventResult, id: id, text: converted})
		default:
			v.report(event{kind: eventResult, id: id, text: "null"})
		}
	})
}

func (v *firefoxView) live() bool {
	return v.ctx != "" && !v.gone && !v.b.dead()
}

func (v *firefoxView) load(u string) {
	if v.ready && v.live() {
		v.navigate(u)
		return
	}
	v.want = u
}

func (v *firefoxView) place(r rect, windowWidth int) { v.configure(r.w, r.h) }
func (v *firefoxView) show(visible bool)             { v.shown(visible) }
func (v *firefoxView) script(s string) {
	if v.live() {
		v.evaluate(s, 0)
	}
}
func (v *firefoxView) traverse(delta int) {
	if !v.live() {
		return
	}
	// No navSeq bump: a no-op Back/Forward must not discard an
	// outstanding Load's reply, and "no such history entry" is
	// not a failure.
	v.b.call("browsingContext.traverseHistory", map[string]any{"context": v.ctx, "delta": delta}, func(_ json.RawMessage, err error) {
		if err != nil && strings.Contains(err.Error(), "no such history entry") {
			return
		}
		if err != nil {
			v.fail(err)
		}
	})
}
func (v *firefoxView) back()    { v.traverse(-1) }
func (v *firefoxView) forward() { v.traverse(1) }
func (v *firefoxView) reload() {
	if v.live() {
		v.navCall("browsingContext.reload", map[string]any{"context": v.ctx})
	}
}
func (v *firefoxView) stop() {
	v.isLoading = false
	if v.live() {
		v.cancelled = true
		v.evaluate("window.stop()", 0)
	}
}
func (v *firefoxView) url() string {
	if v.pageURL == "" {
		return v.want
	}
	return v.pageURL
}
func (v *firefoxView) title() string    { return v.pageTitle }
func (v *firefoxView) loading() bool    { return v.isLoading }
func (v *firefoxView) post(data string) { v.script(postScript(data)) }

func (v *firefoxView) eval(script string, id int) { v.evaluate(script, id) }

// applyKey paints the chroma key behind the page, only for views
// that asked to be transparent and only while the page's html and
// body backgrounds are both transparent (a background on either
// would otherwise stop the body's from spreading to the canvas).
// The key goes in a constructed stylesheet, with no !important, so
// the page's own backgrounds win.
func (v *firefoxView) applyKey() {
	if !v.live() {
		return
	}
	v.evaluate(`(function(){var clear="rgba(0, 0, 0, 0)";
function clearBg(el){return !el||(getComputedStyle(el).backgroundColor===clear&&getComputedStyle(el).backgroundImage==="none")}
function ok(){return clearBg(document.documentElement)&&clearBg(document.body)}
function set(on){var sheets=document.adoptedStyleSheets.filter(function(x){return !x._gdKey});
document.adoptedStyleSheets=sheets;
if(on&&ok()){var s=new CSSStyleSheet();s._gdKey=true;s.replaceSync(':root{background-color:rgb(1,2,3)}');document.adoptedStyleSheets=sheets.concat([s])}}
set(`+strconv.FormatBool(v.clear)+`)})()`, 0)
}

func (v *firefoxView) transparent(on bool) {
	v.clear = on
	v.applyKey()
}
func (v *firefoxView) chromaKey() (Vector3.XYZ, bool) {
	return Vector3.XYZ{X: Float.X(chromeKey[0]) / 255, Y: Float.X(chromeKey[1]) / 255, Z: Float.X(chromeKey[2]) / 255}, v.clear
}
func (v *firefoxView) hits(rs []rect, all bool, width int) { v.hitRects, v.hitAll = rs, all }
func (v *firefoxView) takes(x, y float64) bool {
	if v.hitAll {
		return true
	}
	x, y = x/v.pixels(), y/v.pixels() // hitRects are in CSS pixels
	for _, r := range v.hitRects {
		if x >= float64(r.x) && y >= float64(r.y) && x < float64(r.x+r.w) && y < float64(r.y+r.h) {
			return true
		}
	}
	return false
}
func (v *firefoxView) request(id int) (pageRequest, bool) {
	r, ok := v.paused[id]
	delete(v.paused, id)
	return r, ok
}
func (v *firefoxView) respond(id int, status int, header http.Header, body []byte) {
	reqID, ok := v.requests[id]
	delete(v.requests, id)
	delete(v.paused, id)
	if !ok || !v.live() {
		return
	}
	headers := []map[string]any{}
	for k, vals := range header {
		for _, val := range vals {
			headers = append(headers, map[string]any{"name": k, "value": map[string]any{"type": "string", "value": val}})
		}
	}
	v.b.call("network.provideResponse", map[string]any{
		"request":    reqID,
		"statusCode": status,
		"headers":    headers,
		"body":       map[string]any{"type": "base64", "value": base64.StdEncoding.EncodeToString(body)},
	}, func(_ json.RawMessage, err error) {
		if err != nil && !strings.Contains(err.Error(), "no such request") {
			v.fail(err)
		}
	})
}
func (v *firefoxView) answerAll() {
	for id := range v.requests {
		v.respond(id, http.StatusServiceUnavailable, nil, nil)
	}
}
func (v *firefoxView) close() {
	v.answerAll()
	if v.live() {
		// Firefox keeps its last window open, whatever it's asked, which
		// keeps it running for the next view. The page must not run on
		// in it, unseen.
		v.b.call("browsingContext.navigate", map[string]any{"context": v.ctx, "url": "about:blank"}, nil)
		v.b.call("browsingContext.close", map[string]any{"context": v.ctx}, nil)
	}
	v.gone = true
	v.closeLayers()
	for ctx, owner := range v.b.children {
		if owner == v {
			delete(v.b.children, ctx)
		}
	}
	delete(firefoxViews, v.cid)
}

func (v *firefoxView) zoom(z float64) { v.rescale(z) }
func (v *firefoxView) frame(pix []byte) (w, h int, out []byte, ok bool) {
	return 0, 0, pix, false
}
func (v *firefoxView) input(event InputEvent.Instance, scale Vector2.XY) bool {
	// Firefox-reserved combinations act on the hidden tab strip or
	// the devtools, so the page would change behind Go's back.
	// Swallow them; editing keys (A, C, V, X, Z, Y) pass through.
	if key, ok := Object.As[InputEventKey.Instance](event); ok {
		mod := key.AsInputEventWithModifiers()
		if mod.CtrlPressed() {
			switch key.Keycode() {
			case Input.KeyT, Input.KeyN, Input.KeyW, Input.KeyQ, Input.KeyP,
				Input.KeyTab, Input.KeyU, Input.KeyL, Input.KeyK, Input.KeyO,
				Input.KeyS, Input.KeyH, Input.KeyB, Input.KeyJ, Input.KeyF4:
				return true
			}
		}
		if mod.CtrlPressed() && mod.ShiftPressed() {
			switch key.Keycode() {
			case Input.KeyT, Input.KeyN, Input.KeyI, Input.KeyJ, Input.KeyK,
				Input.KeyC, Input.KeyTab:
				return true
			}
		}
		if key.Keycode() == Input.KeyF12 || key.Keycode() == Input.KeyF6 {
			return true
		}
		if mod.AltPressed() && key.Keycode() == Input.KeyD {
			return true
		}
		if mod.CtrlPressed() && mod.ShiftPressed() {
			switch key.Keycode() {
			case Input.KeyE, Input.KeyM:
				return true
			}
		}
	}
	return v.wlInput(event, scale)
}
func (v *firefoxView) focus(in bool)               { v.wlFocus(in) }
func (v *firefoxView) leave()                      { v.wlLeave() }
func (v *firefoxView) cursor() Control.CursorShape { return Control.CursorArrow }
func (v *firefoxView) menu() (items []menuItem, at rect, state int) {
	return nil, rect{}, 0
}
func (v *firefoxView) choose(i int) {}

// asker's: Firefox asks the user for permissions itself.

func (v *firefoxView) allow(id int, yes bool) {}

func (v *firefoxView) files(id int, paths []string) {
	element, ok := v.inputs[id]
	delete(v.inputs, id)
	if ok && v.live() && len(paths) > 0 {
		v.b.call("input.setFiles", map[string]any{"context": v.ctx, "element": element, "files": paths}, nil)
	}
}

// firefoxAutoplay is the preferences for SetAutoplay.
func firefoxAutoplay() string {
	if !autoplay {
		return ""
	}
	return `user_pref("media.autoplay.default", 0);
user_pref("media.autoplay.blocking_policy", 0);
`
}
