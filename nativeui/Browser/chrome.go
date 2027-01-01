//go:build linux && !android && cgo

package Browser

// Chromium (or Chrome, Edge, Brave...), where WebKitGTK isn't installed:
// the browser runs as a program of its own, with its windows on the
// Browser's compositor, and Go drives it through its DevTools protocol,
// over a pipe (--remote-debugging-pipe). Each view is one of its windows,
// which Godot draws as GTK's, without the browser's UI above the page.

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/classdb/OS"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
)

// chromeNames are the programs tried, in order.
var chromeNames = []string{
	"chromium", "chromium-browser", "google-chrome-stable", "google-chrome", "chrome",
	"microsoft-edge-stable", "microsoft-edge", "brave-browser", "brave",
}

// chromeChosen is whether views are the browser's: when WebKitGTK can't
// be opened, or GD_BROWSER=chromium asks for it.
var chromeChosen bool

// firefoxChosen is whether views are Firefox's, when WebKitGTK can't
// be opened and no Chromium-family browser is installed, or
// GD_BROWSER=firefox asks for it.
var firefoxChosen bool

// useChrome decides between WebKitGTK and a browser of its own, the
// first time: Chromium first, then Firefox.
func useChrome() bool {
	if !cTried {
		cTried = true
		want := os.Getenv("GD_BROWSER")
		switch want {
		case "chromium", "firefox":
			cErr = errors.New("Browser: GD_BROWSER=" + want)
		default:
			cErr = cInit()
		}
		if cErr != nil {
			chromeChosen = want != "firefox" && chromeFind() != ""
			firefoxChosen = !chromeChosen && firefoxFind() != ""
		}
	}
	return chromeChosen || firefoxChosen
}

func chromeActive() bool { return len(chromeViews) > 0 }

// chromeFind is the path of a Chromium-family browser, or "".
func chromeFind() string {
	for _, name := range chromeNames {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

// The running browser, if any, and its views by their ids on the
// compositor.
var (
	chromeNow   *chromeBrowser
	chromeViews = map[int]*chromeView{}
	chromeIDs   int
)

// chromeBrowser is a browser program, and the pipe Go talks to it on.
type chromeBrowser struct {
	cmd  *exec.Cmd
	out  *os.File // Go's commands (the browser's fd 3)
	next int
	// calls are the results Go waits for, by command id.
	calls map[int]func(result json.RawMessage, err error)
	// windows are the targets of windows that no view has (yet), and those
	// that opened them.
	windows map[string]string

	mu   sync.Mutex
	in   []chromeMessage // the browser's messages, for service to deliver
	dead bool
}

// chromeMessage is one of the protocol's messages: a command's result (id
// set) or an event (method set), of a session (a page's) or the browser's.
type chromeMessage struct {
	ID        int             `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *chromeError    `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type chromeError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// browserHome is the home directory of the browsers run, in the game's
// own data (user://browser), or SetDataDir's. The user's real one has their own browser's
// data, which other programs have no business in, and mightn't be allowed
// to open.
func browserHome() string {
	if dir := dataFolder(); dir != "" {
		return dir
	}
	return filepath.Join(OS.GetUserDataDir(), "browser")
}

// browserEnv is the environment of a browser run on the compositor, with
// home as its home directory.
func browserEnv(home string) []string {
	env := []string{"HOME=" + home,
		"GTK_IM_MODULE=wayland", // input methods are the compositor's, from Godot
		"WAYLAND_DISPLAY=" + compositor.path, "XDG_SESSION_TYPE=wayland"}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "HOME", "GTK_IM_MODULE", "WAYLAND_DISPLAY", "DISPLAY", "XDG_SESSION_TYPE",
			// These come before HOME, where they're set.
			"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// chromeStart runs the browser, with its first window that of view id.
func chromeStart(id int) (*chromeBrowser, error) {
	path := chromeFind()
	if path == "" {
		return nil, errors.New("Browser: neither WebKitGTK nor a Chromium-family browser (" + strings.Join(chromeNames[:3], ", ") + "...) nor Firefox is installed")
	}
	home := browserHome()
	dir := filepath.Join(home, "chromium")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.New("Browser: " + err.Error())
	}
	cmdIn, out, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	in, cmdOut, err := os.Pipe()
	if err != nil {
		cmdIn.Close()
		out.Close()
		return nil, err
	}
	args := []string{
		"--ozone-platform=wayland",
		"--enable-wayland-ime", "--wayland-text-input-version=3",
		"--remote-debugging-pipe",
		"--user-data-dir=" + dir,
		"--password-store=basic", // not the desktop's, which may ask to be unlocked, or not answer
		"--no-first-run",
		"--no-default-browser-check",
		"--hide-crash-restore-bubble",
		"--disable-features=Translate,MediaRouter",
		"--app=" + chromeBlank(id),
	}
	if autoplay {
		args = append(args, chromeAutoplay)
	}
	cmd := exec.Command(path, args...)
	env := append(browserEnv(home),
		// Chromium's own builds want keys for Google's services, and say so
		// in a bar above the page otherwise.
		"GOOGLE_API_KEY=no", "GOOGLE_DEFAULT_CLIENT_ID=no", "GOOGLE_DEFAULT_CLIENT_SECRET=no")
	cmd.Env = env
	cmd.ExtraFiles = []*os.File{cmdIn, cmdOut}
	if err := cmd.Start(); err != nil {
		cmdIn.Close()
		cmdOut.Close()
		out.Close()
		in.Close()
		return nil, errors.New("Browser: " + err.Error())
	}
	cmdIn.Close()
	cmdOut.Close()
	b := &chromeBrowser{cmd: cmd, out: out, calls: map[int]func(json.RawMessage, error){}, windows: map[string]string{}}
	go b.read(in)
	go func() {
		cmd.Wait()
		b.mu.Lock()
		b.dead = true
		b.mu.Unlock()
	}()
	b.call("", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil)
	// Serve's pages may use anything; it asks the user for the others.
	b.call("", "Browser.grantPermissions", map[string]any{"origin": strings.TrimSuffix(chromeServeURL, "/"), "permissions": []string{
		"audioCapture", "videoCapture", "displayCapture", "geolocation", "notifications", "clipboardReadWrite", "clipboardSanitizedWrite",
		"midi", "midiSysex", "idleDetection", "sensors", "wakeLockScreen", "durableStorage", "storageAccess", "automaticFullscreen", "localFonts", "windowManagement", "speakerSelection",
	}}, func(_ json.RawMessage, err error) {
		if err != nil { // an older browser doesn't know them all
			b.call("", "Browser.grantPermissions", map[string]any{"origin": strings.TrimSuffix(chromeServeURL, "/"), "permissions": []string{
				"audioCapture", "videoCapture", "geolocation", "notifications", "clipboardReadWrite", "clipboardSanitizedWrite"}}, nil)
		}
	})
	b.call("", "Browser.setDownloadBehavior", map[string]any{"behavior": "allow", "downloadPath": downloadDir()}, nil)
	return b, nil
}

// read queues the browser's messages, each ended by a NUL.
func (b *chromeBrowser) read(in *os.File) {
	defer in.Close()
	r := bufio.NewReaderSize(in, 1<<16)
	for {
		msg, err := r.ReadBytes(0)
		if err != nil {
			b.mu.Lock()
			b.dead = true
			b.mu.Unlock()
			return
		}
		var m chromeMessage
		if json.Unmarshal(msg[:len(msg)-1], &m) != nil {
			continue
		}
		b.mu.Lock()
		b.in = append(b.in, m)
		b.mu.Unlock()
	}
}

// call sends a command, of a page's session if not "", and calls done
// with its result from a later service, if done isn't nil.
func (b *chromeBrowser) call(session, method string, params any, done func(json.RawMessage, error)) {
	b.next++
	msg := map[string]any{"id": b.next, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if session != "" {
		msg["sessionId"] = session
	}
	data, err := json.Marshal(msg)
	if err == nil {
		_, err = b.out.Write(append(data, 0))
	}
	if err != nil {
		if done != nil {
			done(nil, errors.New("Browser: the browser has closed"))
		}
		return
	}
	if done != nil {
		b.calls[b.next] = done
	}
}

// chromeBlank is the page each window starts with, whose title tells the
// compositor which view's window it is.
func chromeBlank(id int) string {
	return "data:text/html,<title>gd-browser-" + strconv.Itoa(id) + "</title><body style='background:transparent'>"
}

// chromeIsBlank reports whether u is chromeBlank(id), as the browser
// reports it (maybe escaped).
func chromeIsBlank(u string, id int) bool {
	if plain, err := url.PathUnescape(u); err == nil {
		u = plain
	}
	return strings.HasPrefix(u, "data:") && strings.Contains(u, "<title>gd-browser-"+strconv.Itoa(id)+"</title>")
}

// chromeService delivers the browser's messages, once a frame.
func chromeService() {
	b := chromeNow
	if b == nil {
		return
	}
	b.mu.Lock()
	in, dead := b.in, b.dead
	b.in = nil
	b.mu.Unlock()
	for _, m := range in {
		if m.ID != 0 {
			done, ok := b.calls[m.ID]
			if !ok {
				continue
			}
			delete(b.calls, m.ID)
			if m.Error != nil {
				done(nil, errors.New("Browser: "+m.Error.Message))
			} else {
				done(m.Result, nil)
			}
			continue
		}
		chromeEvent(m)
	}
	if dead && len(b.in) == 0 {
		// It's gone (closed by its user, or crashed): its views fail, and
		// the next view starts it again.
		chromeNow = nil
		for id, done := range b.calls {
			delete(b.calls, id)
			done(nil, errors.New("Browser: the browser has closed"))
		}
		for _, v := range chromeViews {
			v.lost()
		}
	}
	for _, v := range chromeViews {
		v.poll()
	}
}

// chromeEvent hands an event to its view.
func chromeEvent(m chromeMessage) {
	switch m.Method {
	case "Target.targetCreated", "Target.targetInfoChanged":
		var p struct {
			TargetInfo struct {
				TargetID string `json:"targetId"`
				Type     string `json:"type"`
				Title    string `json:"title"`
				URL      string `json:"url"`
				OpenerID string `json:"openerId"`
			} `json:"targetInfo"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.TargetInfo.Type != "page" {
			return
		}
		t := p.TargetInfo
		if m.Method == "Target.targetCreated" {
			chromeNow.windows[t.TargetID] = t.OpenerID
		}
		for _, v := range chromeViews {
			if v.target == "" && v.first && chromeIsBlank(t.URL, v.cid) {
				v.attach(t.TargetID)
			}
			if v.target == t.TargetID && v.ready {
				v.pageTitle = t.Title
			}
		}
		if opener, ok := chromeNow.windows[t.TargetID]; ok && t.URL != "" && t.URL != "about:blank" && !strings.HasPrefix(t.URL, "data:") {
			// A window that a page opened: a view's own are blank until
			// it has them.
			delete(chromeNow.windows, t.TargetID)
			chromeNow.call("", "Target.closeTarget", map[string]any{"targetId": t.TargetID}, nil)
			for _, v := range chromeViews {
				if v.target == opener || opener == "" && len(chromeViews) == 1 {
					v.report(event{kind: eventOpen, text: fromChrome(t.URL)})
					return
				}
			}
			openOutside(t.URL)
		}
		return
	case "Target.targetDestroyed":
		var p struct {
			TargetID string `json:"targetId"`
		}
		json.Unmarshal(m.Params, &p)
		delete(chromeNow.windows, p.TargetID)
		for _, v := range chromeViews {
			if v.target == p.TargetID {
				v.lost()
			}
		}
		return
	}
	if m.SessionID == "" {
		return
	}
	for _, v := range chromeViews {
		if v.session == m.SessionID {
			v.event(m.Method, m.Params)
			return
		}
	}
}

// chromeView is a page in one of the browser's windows.
type chromeView struct {
	compView
	report func(event)
	shim   string

	first   bool   // the browser's first window, whose target it finds itself
	target  string // its page's target, once known
	session string // Go's session with it, once attached
	ready   bool   // shown on the compositor, its first page left
	gone    bool   // closed by the browser

	want      string // the page to load once ready
	pageURL   string
	pageTitle string
	isLoading bool
	clear     bool // transparent

	hitRects []rect
	hitAll   bool

	requests map[int]string // Fetch's paused requests' ids, by Go's
	paused   map[int]pageRequest
}

func openChrome(report func(event), page pageSetup) (view, error) {
	if compositor == nil {
		startCompositor()
		if compositor == nil {
			return nil, errors.New(gpuWhy)
		}
	}
	id := chromeIDs
	chromeIDs++
	v := &chromeView{
		compView: compView{cid: id},
		report:   report,
		shim:     shim(chromeShimSend, true, page) + chromeSizeScript + chromeNoMenuScript,
		hitAll:   true,
		requests: map[int]string{},
		paused:   map[int]pageRequest{},
	}
	chromeViews[id] = v
	if chromeNow == nil {
		b, err := chromeStart(id)
		if err != nil {
			delete(chromeViews, id)
			return nil, err
		}
		chromeNow = b
		v.first = true
		return v, nil
	}
	chromeNow.call("", "Target.createTarget", map[string]any{"url": chromeBlank(id), "newWindow": true}, func(r json.RawMessage, err error) {
		var t struct {
			TargetID string `json:"targetId"`
		}
		if err == nil {
			err = json.Unmarshal(r, &t)
		}
		if err != nil {
			v.fail(err)
			return
		}
		v.attach(t.TargetID)
	})
	return v, nil
}

// The page's messages come to Go as calls of a binding of the protocol's.
const chromeShimSend = `function(s){window.gdChromeSend(s)}`

// chromeSizeScript reports the page's size to Go as it changes, by which
// Go finds the height of the browser's UI above it, and its title (which
// the browser reports only as it navigates).
const chromeSizeScript = `(function(w){if(w!==w.top||!w.gdChromeSize)return;
var d=w.document,t=null;
function r(){w.gdChromeSize(w.innerWidth+","+w.innerHeight)}
function n(){if(d.title!==t){t=d.title;w.gdChromeTitle(t)}}
w.addEventListener("resize",r);r();
new MutationObserver(n).observe(d,{subtree:true,childList:true,characterData:true});n()})(window);`

// chromeNoMenuScript keeps the browser's context menu from showing, in
// every frame: its items (Inspect, View page source...) open windows of
// the browser's, which the game doesn't show. The page's own menus still
// get the event, before the browser's turn.
const chromeNoMenuScript = `window.addEventListener("contextmenu",function(e){e.preventDefault()});`

func (v *chromeView) attach(target string) {
	v.target = target
	delete(chromeNow.windows, target)
	chromeNow.call("", "Target.attachToTarget", map[string]any{"targetId": target, "flatten": true}, func(r json.RawMessage, err error) {
		var a struct {
			SessionID string `json:"sessionId"`
		}
		if err == nil {
			err = json.Unmarshal(r, &a)
		}
		if err != nil {
			v.fail(err)
			return
		}
		v.session = a.SessionID
		b := chromeNow
		b.call(v.session, "Runtime.addBinding", map[string]any{"name": "gdChromeSend"}, nil)
		b.call(v.session, "Runtime.addBinding", map[string]any{"name": "gdChromeSize"}, nil)
		b.call(v.session, "Runtime.addBinding", map[string]any{"name": "gdChromeTitle"}, nil)
		b.call(v.session, "Runtime.enable", nil, nil) // for its bindings' calls
		b.call(v.session, "Page.enable", nil, nil)
		b.call(v.session, "Page.setInterceptFileChooserDialog", map[string]any{"enabled": true}, nil)
		b.call(v.session, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": v.shim}, nil)
		b.call(v.session, "Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": chromeServeURL + "*", "requestStage": "Request"}}}, nil)
		if v.clear {
			v.transparent(true)
		}
		b.call(v.session, "Runtime.runIfWaitingForDebugger", nil, nil)
	})
}

// poll loads the page wanted, once the view's window is on the
// compositor.
func (v *chromeView) poll() {
	if v.ready || v.session == "" || v.gone || !compositor.comp.hasWindow(v.cid) {
		return
	}
	v.ready = true
	if v.want != "" {
		v.navigate(v.want)
	}
}

func (v *chromeView) fail(err error) {
	if !v.gone {
		v.report(event{kind: eventFailed, text: err.Error()})
	}
}

// lost is the view's window closed by the browser.
func (v *chromeView) lost() {
	if v.gone {
		return
	}
	v.gone = true
	v.fail(errors.New("Browser: the browser closed the page"))
	v.answerAll()
}

// Serve's origin, in the browser: it can't load gd://, so its pages are
// of a name the browser takes for a secure origin, whose requests Go
// answers before they leave.
const chromeServeURL = "https://app.localhost/"

func toChrome(u string) string {
	if rest, ok := strings.CutPrefix(u, serveURL); ok {
		return chromeServeURL + rest
	}
	return u
}

func fromChrome(u string) string {
	if rest, ok := strings.CutPrefix(u, chromeServeURL); ok {
		return serveURL + rest
	}
	return u
}

func (v *chromeView) event(method string, params json.RawMessage) {
	switch method {
	case "Runtime.bindingCalled":
		var p struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		json.Unmarshal(params, &p)
		switch p.Name {
		case "gdChromeSend":
			v.report(event{kind: eventMessage, text: p.Payload})
		case "gdChromeTitle":
			v.pageTitle = p.Payload
		case "gdChromeSize":
			w, h, _ := strings.Cut(p.Payload, ",")
			if _, err := strconv.Atoi(w); err == nil {
				if inner, err := strconv.Atoi(h); err == nil {
					v.inner = inner
				}
			}
		}
	case "Page.frameNavigated":
		var p struct {
			Frame struct {
				ID       string `json:"id"`
				ParentID string `json:"parentId"`
				URL      string `json:"url"`
				Fragment string `json:"urlFragment"`
			} `json:"frame"`
		}
		json.Unmarshal(params, &p)
		if p.Frame.ParentID == "" && v.ready {
			v.pageURL = fromChrome(p.Frame.URL + p.Frame.Fragment)
		}
	case "Page.navigatedWithinDocument":
		var p struct {
			FrameID string `json:"frameId"`
			URL     string `json:"url"`
		}
		json.Unmarshal(params, &p)
		if p.FrameID == v.target && v.ready {
			v.pageURL = fromChrome(p.URL)
		}
	case "Page.frameStartedLoading", "Page.frameStoppedLoading":
		var p struct {
			FrameID string `json:"frameId"`
		}
		json.Unmarshal(params, &p)
		if p.FrameID == v.target {
			v.isLoading = method == "Page.frameStartedLoading"
		}
	case "Page.fileChooserOpened":
		var p struct {
			Mode string `json:"mode"`
			Node int    `json:"backendNodeId"`
		}
		if json.Unmarshal(params, &p) != nil || p.Node == 0 {
			return // showOpenFilePicker's, which can't be answered
		}
		several := "0"
		if p.Mode == "selectMultiple" {
			several = "1"
		}
		chromeNow.call(v.session, "DOM.describeNode", map[string]any{"backendNodeId": p.Node}, func(r json.RawMessage, err error) {
			var d struct {
				Node struct {
					Attributes []string `json:"attributes"`
				} `json:"node"`
			}
			json.Unmarshal(r, &d)
			accept := ""
			for i := 0; i+1 < len(d.Node.Attributes); i += 2 {
				if d.Node.Attributes[i] == "accept" {
					accept = d.Node.Attributes[i+1]
				}
			}
			v.report(event{kind: eventFiles, id: p.Node, text: several + "\n" + accept})
		})
	case "Page.loadEventFired":
		if v.ready && v.pageURL != "" {
			v.report(event{kind: eventLoaded})
		}
	case "Fetch.requestPaused":
		var p struct {
			RequestID string `json:"requestId"`
			Request   struct {
				URL      string            `json:"url"`
				Fragment string            `json:"urlFragment"`
				Method   string            `json:"method"`
				Headers  map[string]string `json:"headers"`
				PostData string            `json:"postData"`
				Entries  []struct {
					Bytes string `json:"bytes"`
				} `json:"postDataEntries"`
			} `json:"request"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		r := pageRequest{method: p.Request.Method, url: fromChrome(p.Request.URL), header: http.Header{}}
		for k, val := range p.Request.Headers {
			r.header.Set(k, val)
		}
		if len(p.Request.Entries) > 0 {
			for _, e := range p.Request.Entries {
				b, _ := base64.StdEncoding.DecodeString(e.Bytes)
				r.body = append(r.body, b...)
			}
		} else if p.Request.PostData != "" {
			r.body = []byte(p.Request.PostData)
		}
		chromeRequests++
		v.requests[chromeRequests] = p.RequestID
		v.paused[chromeRequests] = r
		v.report(event{kind: eventRequest, id: chromeRequests})
	}
}

var chromeRequests int

func (v *chromeView) navigate(u string) {
	v.pageURL = u
	chromeNow.call(v.session, "Page.navigate", map[string]any{"url": toChrome(u)}, func(r json.RawMessage, err error) {
		var n struct {
			ErrorText string `json:"errorText"`
		}
		if err == nil {
			json.Unmarshal(r, &n)
			if n.ErrorText != "" && n.ErrorText != "net::ERR_ABORTED" {
				err = errors.New("Browser: " + n.ErrorText)
			}
		}
		if err != nil {
			v.fail(err)
		}
	})
}

// The view.

func (v *chromeView) live() bool { return chromeNow != nil && v.session != "" && !v.gone }

func (v *chromeView) load(u string) {
	if v.ready && v.live() {
		v.navigate(u)
		return
	}
	v.want = u
}

func (v *chromeView) place(r rect, windowWidth int) { v.configure(r.w, r.h) }

func (v *chromeView) show(visible bool) { v.shown(visible) }

func (v *chromeView) script(s string) {
	if v.live() {
		chromeNow.call(v.session, "Runtime.evaluate", map[string]any{"expression": s}, nil)
	}
}

func (v *chromeView) back()    { v.script("history.back()") }
func (v *chromeView) forward() { v.script("history.forward()") }

func (v *chromeView) reload() {
	if v.live() {
		chromeNow.call(v.session, "Page.reload", nil, nil)
	}
}

func (v *chromeView) stop() {
	if v.live() {
		chromeNow.call(v.session, "Page.stopLoading", nil, nil)
	}
}

func (v *chromeView) url() string {
	if v.pageURL == "" {
		return v.want
	}
	return v.pageURL
}

func (v *chromeView) title() string    { return v.pageTitle }
func (v *chromeView) loading() bool    { return v.isLoading }
func (v *chromeView) post(data string) { v.script(postScript(data)) }

func (v *chromeView) eval(script string, id int) {
	if !v.live() {
		if id != 0 {
			v.report(event{kind: eventError, id: id, text: "Browser: the page isn't loaded"})
		}
		return
	}
	var done func(json.RawMessage, error)
	if id != 0 {
		done = func(r json.RawMessage, err error) {
			var e struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
				Exception *struct {
					Text      string `json:"text"`
					Exception struct {
						Description string `json:"description"`
					} `json:"exception"`
				} `json:"exceptionDetails"`
			}
			if err == nil {
				err = json.Unmarshal(r, &e)
			}
			switch {
			case err != nil:
				v.report(event{kind: eventError, id: id, text: err.Error()})
			case e.Exception != nil:
				text := e.Exception.Exception.Description
				if text == "" {
					text = e.Exception.Text
				}
				v.report(event{kind: eventError, id: id, text: text})
			default:
				value := string(e.Result.Value)
				if value == "" {
					value = "null"
				}
				v.report(event{kind: eventResult, id: id, text: value})
			}
		}
	}
	chromeNow.call(v.session, "Runtime.evaluate", map[string]any{"expression": script, "returnByValue": true}, done)
}

// chromeKey is the color that a transparent page is drawn over, as the
// browser fills its windows behind the page: Godot takes it as
// transparent. Only what's wholly transparent is: the page's translucent
// colors are drawn over the key (a near black one, so that the edges of
// what's drawn on nothing look like a shadow, not a halo).
var chromeKey = [3]int{1, 2, 3}

func (v *chromeView) transparent(on bool) {
	v.clear = on
	if !v.live() {
		return
	}
	params := map[string]any{}
	if on {
		params["color"] = map[string]any{"r": chromeKey[0], "g": chromeKey[1], "b": chromeKey[2], "a": 1}
	}
	chromeNow.call(v.session, "Emulation.setDefaultBackgroundColorOverride", params, nil)
}

func (v *chromeView) chromaKey() (Vector3.XYZ, bool) {
	return Vector3.XYZ{X: Float.X(chromeKey[0]) / 255, Y: Float.X(chromeKey[1]) / 255, Z: Float.X(chromeKey[2]) / 255}, v.clear
}

func (v *chromeView) hits(rs []rect, all bool, width int) { v.hitRects, v.hitAll = rs, all }

func (v *chromeView) takes(x, y float64) bool {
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

func (v *chromeView) request(id int) (pageRequest, bool) {
	r, ok := v.paused[id]
	delete(v.paused, id)
	return r, ok
}

func (v *chromeView) respond(id int, status int, header http.Header, body []byte) {
	rid, ok := v.requests[id]
	if !ok {
		return
	}
	delete(v.requests, id)
	delete(v.paused, id)
	if !v.live() {
		return
	}
	headers := []map[string]string{}
	for k, vals := range header {
		for _, val := range vals {
			headers = append(headers, map[string]string{"name": k, "value": val})
		}
	}
	chromeNow.call(v.session, "Fetch.fulfillRequest", map[string]any{
		"requestId":       rid,
		"responseCode":    status,
		"responseHeaders": headers,
		"body":            base64.StdEncoding.EncodeToString(body),
	}, nil)
}

// answerAll answers the requests that are still waiting.
func (v *chromeView) answerAll() {
	for id := range v.requests {
		v.respond(id, http.StatusServiceUnavailable, nil, nil)
	}
}

func (v *chromeView) close() {
	v.answerAll()
	if v.live() || (chromeNow != nil && v.target != "") {
		chromeNow.call("", "Target.closeTarget", map[string]any{"targetId": v.target}, nil)
	}
	v.gone = true
	v.closeLayers()
	delete(chromeViews, v.cid)
}

// drawnView's, of a view drawn only as layers.

func (v *chromeView) zoom(z float64) { v.rescale(z) }

func (v *chromeView) frame(pix []byte) (w, h int, out []byte, ok bool) { return 0, 0, pix, false }

func (v *chromeView) input(event InputEvent.Instance, scale Vector2.XY) bool {
	return v.wlInput(event, scale)
}

func (v *chromeView) focus(in bool) { v.wlFocus(in) }
func (v *chromeView) leave()        { v.wlLeave() }

func (v *chromeView) cursor() Control.CursorShape { return Control.CursorArrow }

func (v *chromeView) menu() (items []menuItem, at rect, state int) { return nil, rect{}, 0 }
func (v *chromeView) choose(i int)                                 {}

// asker's: the browser asks the user for permissions itself.

func (v *chromeView) allow(id int, yes bool) {}

func (v *chromeView) files(id int, paths []string) {
	if v.live() && len(paths) > 0 {
		chromeNow.call(v.session, "DOM.setFileInputFiles", map[string]any{"backendNodeId": id, "files": paths}, nil)
	}
}
