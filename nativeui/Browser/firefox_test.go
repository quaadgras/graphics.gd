//go:build linux && !android && cgo

package Browser

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func testFirefoxView() (*firefoxBrowser, *firefoxView, *[]event) {
	events := &[]event{}
	b := newFirefoxBrowser(nil)
	v := &firefoxView{
		compView: compView{cid: 42},
		b:        b,
		report:   func(e event) { *events = append(*events, e) },
		ctx:      "top",
		ready:    true,
	}
	firefoxViews[42] = v
	return b, v, events
}

func TestFirefoxLoadReportsLoadedDomContentLoadedDoesNot(t *testing.T) {
	_, _, events := testFirefoxView()
	defer delete(firefoxViews, 42)
	v := firefoxViews[42]
	v.pageURL = "https://example.com/"
	raw := json.RawMessage(`{"context":"top"}`)
	v.event("browsingContext.domContentLoaded", raw)
	if len(*events) != 0 {
		t.Fatalf("domContentLoaded reported %v, want nothing", *events)
	}
	v.event("browsingContext.load", raw)
	if len(*events) != 1 || (*events)[0].kind != eventLoaded {
		t.Fatalf("load reported %v, want Loaded", *events)
	}
}

func TestFirefoxContextDestroyedReportsFailed(t *testing.T) {
	_, v, events := testFirefoxView()
	defer delete(firefoxViews, 42)
	_ = v
	firefoxEvent(newFirefoxBrowser(nil), ffMessage{
		Method: "browsingContext.contextDestroyed",
		Params: json.RawMessage(`{"context":"top"}`),
	})
	if len(*events) != 1 || (*events)[0].kind != eventFailed {
		t.Fatalf("contextDestroyed reported %v, want Failed", *events)
	}
}

// driveFirefox wires a firefoxBrowser to a net.Pipe: commands the
// view sends are decoded on the far end, replies are queued into
// b.in and delivered by firefoxService, like the reader goroutine.
func driveFirefox(t *testing.T) (*firefoxBrowser, *firefoxView, *[]event, chan map[string]any) {
	t.Helper()
	client, server := net.Pipe()
	b := newFirefoxBrowser(nil)
	b.ws = &wsConn{conn: client, r: bufio.NewReader(client)}
	cmds := make(chan map[string]any, 16)
	go func() {
		srv := &wsConn{conn: server, r: bufio.NewReader(server)}
		for {
			data, err := srv.readMessage()
			if err != nil {
				return
			}
			var m map[string]any
			if json.Unmarshal(data, &m) == nil {
				cmds <- m
			}
		}
	}()
	events := &[]event{}
	v := &firefoxView{
		compView: compView{cid: 42},
		b:        b,
		report:   func(e event) { *events = append(*events, e) },
		ctx:      "top",
		ready:    true,
	}
	firefoxViews[42] = v
	firefoxNow = b
	t.Cleanup(func() {
		delete(firefoxViews, 42)
		firefoxNow = nil
		client.Close()
		server.Close()
	})
	return b, v, events, cmds
}

func nextCmd(t *testing.T, cmds chan map[string]any) map[string]any {
	t.Helper()
	select {
	case m := <-cmds:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("expected a BiDi command, got none")
		return nil
	}
}

func reply(b *firefoxBrowser, id int, errText string) {
	m := ffMessage{ID: id, Type: "success", Result: json.RawMessage(`{}`)}
	if errText != "" {
		m.Type = "error"
		m.Error = errText
	}
	b.mu.Lock()
	b.in = append(b.in, m)
	b.mu.Unlock()
	firefoxService()
}

func failedCount(events *[]event) int {
	n := 0
	for _, e := range *events {
		if e.kind == eventFailed {
			n++
		}
	}
	return n
}

func TestFirefoxQuickLoadsOnlyLatestFails(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://a.invalid/")
	a := nextCmd(t, cmds)
	v.navigate("https://b.invalid/")
	bb := nextCmd(t, cmds)
	reply(b, int(a["id"].(float64)), "NS_ERROR_UNKNOWN_HOST")
	if failedCount(events) != 0 {
		t.Fatalf("stale A reply reported %v, want no Failed", *events)
	}
	reply(b, int(bb["id"].(float64)), "")
	if failedCount(events) != 0 {
		t.Fatalf("B success reported %v, want no Failed", *events)
	}
	if v.pending {
		t.Fatal("still pending after B's reply")
	}
}

func TestFirefoxStopCancelsReply(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://slow.invalid/")
	a := nextCmd(t, cmds)
	v.stop()
	// The stopped navigation starts late: must not set Loading.
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://slow.invalid/","navigation":"nav-a"}`))
	if v.loading() {
		t.Fatal("Loading() true after Stop() for the cancelled navigation")
	}
	reply(b, int(a["id"].(float64)), "NS_BINDING_ABORTED")
	if failedCount(events) != 0 {
		t.Fatalf("cancelled reply reported %v, want no Failed", *events)
	}
	if v.loading() {
		t.Fatal("Loading() true after cancelled reply")
	}
}

func TestFirefoxFailedLoadThenFailedReload(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://dead.invalid/")
	a := nextCmd(t, cmds)
	reply(b, int(a["id"].(float64)), "NS_ERROR_UNKNOWN_HOST")
	if failedCount(events) != 1 {
		t.Fatalf("dead load reported %v, want exactly one Failed", *events)
	}
	if v.loading() {
		t.Fatal("Loading() true after failed load")
	}
	v.reload()
	r := nextCmd(t, cmds)
	reply(b, int(r["id"].(float64)), "NS_ERROR_UNKNOWN_HOST")
	if failedCount(events) != 2 {
		t.Fatalf("dead reload reported %v, want a second Failed", *events)
	}
}

func TestFirefoxNavigationFailedEventForPageNavigation(t *testing.T) {
	_, v, events, _ := driveFirefox(t)
	v.navID = "nav-page"
	v.event("browsingContext.navigationFailed", json.RawMessage(`{"context":"top","navigation":"nav-page","error":{"type":"unknown","message":"boom"}}`))
	if failedCount(events) != 1 {
		t.Fatalf("page navigation failure reported %v, want Failed", *events)
	}
}

func TestFirefoxChannelMessageWithControlPrefix(t *testing.T) {
	_, v, events := testFirefoxView()
	defer delete(firefoxViews, 42)
	_ = v
	v.channel("\x02s100")
	if len(*events) != 1 || (*events)[0].text != "\x02s100" || (*events)[0].kind != eventMessage {
		t.Fatalf("page message %q reported %v, want a message", "\x02s100", *events)
	}
	if v.inner != 0 {
		t.Fatalf("inner became %d, want 0", v.inner)
	}
}

func TestFirefoxMetaSizeAndTitle(t *testing.T) {
	_, v, _ := testFirefoxView()
	defer delete(firefoxViews, 42)
	v.meta("s300")
	if v.inner != 300 {
		t.Fatalf("inner = %d, want 300", v.inner)
	}
	v.meta("tHello")
	if v.pageTitle != "Hello" {
		t.Fatalf("title = %q, want Hello", v.pageTitle)
	}
}

func TestFirefoxScriptMessageRouting(t *testing.T) {
	b, v, events := testFirefoxView()
	defer delete(firefoxViews, 42)
	_ = b
	v.ready = true
	firefoxEvent(newFirefoxBrowser(nil), ffMessage{
		Method: "script.message",
		Params: json.RawMessage(`{"channel":"gd","source":{"context":"top"},"data":{"type":"string","value":"hello"}}`),
	})
	if len(*events) != 1 || (*events)[0].kind != eventMessage || (*events)[0].text != "hello" {
		t.Fatalf("gd channel reported %v, want message hello", *events)
	}
	firefoxEvent(newFirefoxBrowser(nil), ffMessage{
		Method: "script.message",
		Params: json.RawMessage(`{"channel":"gd-meta","source":{"context":"top"},"data":{"type":"string","value":"s250"}}`),
	})
	if v.inner != 250 {
		t.Fatalf("inner = %d, want 250", v.inner)
	}
	if len(*events) != 1 {
		t.Fatalf("meta message reported %v, want no new event", *events)
	}
}

func TestFirefoxStopThenPageNavigationFailure(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://slow.invalid/")
	a := nextCmd(t, cmds)
	v.stop()
	reply(b, int(a["id"].(float64)), "NS_BINDING_ABORTED")
	if v.pending || !v.cancelled {
		t.Fatalf("pending=%v cancelled=%v after reply, want pending=false", v.pending, v.cancelled)
	}
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://dead.invalid/","navigation":"nav-page"}`))
	if v.loading() != true {
		t.Fatal("page navigation did not set Loading()")
	}
	v.event("browsingContext.navigationFailed", json.RawMessage(`{"context":"top","navigation":"nav-page","error":{"type":"unknown","message":"boom"}}`))
	if failedCount(events) != 1 {
		t.Fatalf("page failure after Stop reported %v, want exactly one Failed", *events)
	}
	if v.loading() {
		t.Fatal("Loading() true after page failure")
	}
}

func TestFirefoxFailedLoadReportsOnceAndNoLoaded(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://dead.invalid/")
	a := nextCmd(t, cmds)
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://dead.invalid/","navigation":"nav-a"}`))
	reply(b, int(a["id"].(float64)), "NS_ERROR_UNKNOWN_HOST")
	v.event("browsingContext.navigationFailed", json.RawMessage(`{"context":"top","navigation":"nav-a","error":{"type":"unknown","message":"boom"}}`))
	v.event("browsingContext.load", json.RawMessage(`{"context":"top","navigation":"nav-a","url":"about:neterror"}`))
	if failedCount(events) != 1 {
		t.Fatalf("reported %v, want exactly one Failed", *events)
	}
	for _, e := range *events {
		if e.kind == eventLoaded {
			t.Fatalf("Loaded reported after Failed: %v", *events)
		}
	}
	if v.loading() {
		t.Fatal("Loading() true after failed load")
	}
}

func TestFirefoxStopThenSlashNormalisedStart(t *testing.T) {
	_, v, _, cmds := driveFirefox(t)
	v.navigate("https://slow.invalid")
	_ = nextCmd(t, cmds)
	v.stop()
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://slow.invalid/","navigation":"nav-a"}`))
	if v.loading() {
		t.Fatal("Loading() true for the cancelled navigation's start")
	}
}

func TestFirefoxBackAtHistoryEndIsSilent(t *testing.T) {
	b, _, events, cmds := driveFirefox(t)
	v := firefoxViews[42]
	v.back()
	m := nextCmd(t, cmds)
	reply(b, int(m["id"].(float64)), "no such history entry")
	if len(*events) != 0 {
		t.Fatalf("Back at history end reported %v, want nothing", *events)
	}
}

func TestFirefoxNeterrorDomContentLoadedIsFailure(t *testing.T) {
	_, v, events, _ := driveFirefox(t)
	v.navID = "nav-page"
	v.event("browsingContext.domContentLoaded", json.RawMessage(`{"context":"top","url":"about:neterror?e=dnsNotFound","navigation":"nav-page"}`))
	if failedCount(events) != 1 {
		t.Fatalf("neterror reported %v, want Failed", *events)
	}
	if v.loading() {
		t.Fatal("Loading() true after neterror")
	}
	// The load for the same navigation must not report Loaded.
	v.event("browsingContext.load", json.RawMessage(`{"context":"top","url":"about:neterror","navigation":"nav-page"}`))
	for _, e := range *events {
		if e.kind == eventLoaded {
			t.Fatalf("Loaded reported after neterror: %v", *events)
		}
	}
}

func TestFirefoxNeterrorEventBeforeReplyReportsOnce(t *testing.T) {
	b, v, events, cmds := driveFirefox(t)
	v.navigate("https://dead.invalid/")
	a := nextCmd(t, cmds)
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://dead.invalid/","navigation":"nav-a"}`))
	// Event first: pending is still true, so the reply reports.
	v.event("browsingContext.domContentLoaded", json.RawMessage(`{"context":"top","url":"about:neterror","navigation":"nav-a"}`))
	if failedCount(events) != 0 {
		t.Fatalf("neterror while pending reported %v, want nothing yet", *events)
	}
	reply(b, int(a["id"].(float64)), "NS_ERROR_UNKNOWN_HOST")
	if failedCount(events) != 1 {
		t.Fatalf("reported %v, want exactly one Failed", *events)
	}
}

// Life and death. A sleep stands in for Firefox's process.

func startSleep(t *testing.T) *firefoxBrowser {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b := newFirefoxBrowser(cmd)
	go b.wait()
	t.Cleanup(func() { b.kill(); <-b.exited })
	return b
}

func waitExited(t *testing.T, b *firefoxBrowser) {
	t.Helper()
	select {
	case <-b.exited:
	case <-time.After(5 * time.Second):
		t.Fatal("the process wasn't killed")
	}
}

// fakeFirefox makes openFirefox start sleeps, and returns those started.
func fakeFirefox(t *testing.T) *[]*firefoxBrowser {
	t.Helper()
	started := &[]*firefoxBrowser{}
	oldStart, oldNow, oldComp := firefoxStart, firefoxNow, compositor
	firefoxNow = nil
	compositor = &wlServer{}
	compositor.comp.s = compositor
	firefoxStart = func() (*firefoxBrowser, error) {
		b := startSleep(t)
		*started = append(*started, b)
		return b, nil
	}
	t.Cleanup(func() {
		firefoxStart, firefoxNow, compositor = oldStart, oldNow, oldComp
		clear(firefoxViews)
	})
	return started
}

func openTest(t *testing.T, report func(event)) *firefoxView {
	t.Helper()
	v, err := openFirefox(report, pageSetup{})
	if err != nil {
		t.Fatal(err)
	}
	return v.(*firefoxView)
}

func TestFirefoxDeathFailsEveryViewOnce(t *testing.T) {
	started := fakeFirefox(t)
	var a, b, c []event
	va := openTest(t, func(e event) { a = append(a, e) })
	openTest(t, func(e event) { b = append(b, e) })
	if len(*started) != 1 {
		t.Fatalf("two views started Firefox %d times", len(*started))
	}
	first := (*started)[0]
	first.ready = true
	first.calls[7] = func(_ json.RawMessage, err error) {
		if err == nil {
			t.Error("a call waiting at the death got no error")
		}
		va.fail(err) // as a navigation's reply does
	}
	first.kill()
	waitExited(t, first)
	vc := openTest(t, func(e event) { c = append(c, e) }) // before anyone is told
	for range 3 {
		firefoxService()
	}
	if failedCount(&a) != 1 || failedCount(&b) != 1 || len(c) != 0 {
		t.Fatalf("reported %v, %v and, of the view opened after, %v", a, b, c)
	}
	if len(*started) != 2 || vc.b != (*started)[1] || va.b != first || va.live() {
		t.Fatalf("started %d times", len(*started))
	}
	if len(first.calls) != 0 {
		t.Fatal("calls left waiting")
	}
}

func TestFirefoxFailedStartIsNotRetried(t *testing.T) {
	started := fakeFirefox(t)
	var events []event
	openTest(t, func(e event) { events = append(events, e) })
	(*started)[0].kill()
	waitExited(t, (*started)[0])
	for range 3 {
		firefoxService()
	}
	if failedCount(&events) != 1 || len(*started) != 1 {
		t.Fatalf("reported %v, started %d times", events, len(*started))
	}
	openTest(t, func(event) {})
	if len(*started) != 2 {
		t.Fatalf("the next view started Firefox %d times", len(*started)-1)
	}
}

func TestFirefoxNoStartIsAnError(t *testing.T) {
	fakeFirefox(t)
	firefoxStart = func() (*firefoxBrowser, error) { return nil, errFirefoxClosed }
	if _, err := openFirefox(func(event) { t.Error("reported an event too") }, pageSetup{}); err == nil {
		t.Fatal("no error")
	}
	firefoxService()
	if len(firefoxViews) != 0 {
		t.Fatal("the view was kept")
	}
}

func TestFirefoxFailedHandlerMayLoadAndOpen(t *testing.T) {
	started := fakeFirefox(t)
	fails := 0
	var v *firefoxView
	v = openTest(t, func(e event) {
		if e.kind == eventFailed {
			fails++
			v.load("https://example.com/")
			openTest(t, func(event) {})
		}
	})
	(*started)[0].kill()
	waitExited(t, (*started)[0])
	firefoxService()
	firefoxService()
	if fails != 1 || len(*started) != 2 {
		t.Fatalf("Failed %d times, started %d times", fails, len(*started))
	}
}

func TestFirefoxBrokenConnectionKillsIt(t *testing.T) {
	b := startSleep(t)
	client, server := net.Pipe()
	b.ws = &wsConn{conn: client, r: bufio.NewReader(client)}
	server.Close()
	b.read(b.ws)
	waitExited(t, b)

	b = startSleep(t)
	b.ws = &wsConn{conn: client, r: bufio.NewReader(client)}
	b.call("session.status", nil, nil) // the write fails
	waitExited(t, b)
}

func TestFirefoxSetupBadAddressKillsIt(t *testing.T) {
	b := startSleep(t)
	b.setup(io.NopCloser(strings.NewReader("WebDriver BiDi listening on ws://127.0.0.1:1\n")))
	waitExited(t, b)
}

// The first view takes the window Firefox opened with, and only it: the
// others make theirs, whichever is polled first.
func TestFirefoxViewsTakeTheirOwnWindows(t *testing.T) {
	started := fakeFirefox(t)
	v1 := openTest(t, func(event) {})
	v2 := openTest(t, func(event) {})
	b := (*started)[0]
	client, server := net.Pipe()
	defer server.Close()
	go io.Copy(io.Discard, server)
	b.ws = &wsConn{conn: client, r: bufio.NewReader(client)}
	b.initial, b.ready = "initial", true
	v1.poll()
	v2.poll()
	if v1.ctx != "initial" || v2.ctx != "" || !v2.asked {
		t.Fatalf("contexts %q and %q", v1.ctx, v2.ctx)
	}
	b.mu.Lock()
	b.in = append(b.in, ffMessage{ID: b.next, Type: "success", Result: json.RawMessage(`{"context":"second"}`)})
	b.mu.Unlock()
	b.service()
	if v2.ctx != "second" {
		t.Fatalf("the second view's context is %q", v2.ctx)
	}
}

// Only the windows a page opens go to the user's browser: not a view's
// own, not one a closed view leaves, and not frames.
func TestFirefoxPageWindows(t *testing.T) {
	started := fakeFirefox(t)
	v := openTest(t, func(event) {})
	b := (*started)[0]
	client, server := net.Pipe()
	defer server.Close()
	go io.Copy(io.Discard, server)
	b.ws = &wsConn{conn: client, r: bufio.NewReader(client)}
	send := func(method, params string) {
		firefoxEvent(b, ffMessage{Method: "browsingContext." + method, Params: json.RawMessage(params)})
	}
	send("contextCreated", `{"context":"own","parent":null}`)
	v.adopt("own")
	v.close()
	if _, ok := b.windows["own"]; ok {
		t.Fatal("a closed view's window is taken for a page's")
	}
	send("contextCreated", `{"context":"popup","parent":null}`)
	send("contextCreated", `{"context":"frame","parent":"popup"}`)
	if !has(b.windows, "popup") || has(b.windows, "frame") {
		t.Fatalf("windows %v", b.windows)
	}
	send("navigationStarted", `{"context":"popup","url":"about:blank"}`)
	if !has(b.windows, "popup") {
		t.Fatal("closed before it had an address")
	}
	before := b.next
	send("navigationStarted", `{"context":"popup","url":"https://app.localhost/x"}`) // not opened, but closed
	if has(b.windows, "popup") || b.next != before+1 {
		t.Fatal("the page's window wasn't closed")
	}
}

func TestIsOutside(t *testing.T) {
	for address, want := range map[string]bool{
		"https://example.com/a?b": true, "http://127.0.0.1:80/": true, "HTTPS://example.com": true,
		"file:///etc/passwd": false, "javascript:1": false, "steam://run/1": false, "mailto:a@b.c": false,
		"--help": false, "": false, "https:": false, "gd://app/": false, "https://app.localhost/x": false,
	} {
		if isOutside(address) != want {
			t.Errorf("isOutside(%q) = %v", address, !want)
		}
	}
}

func has(m map[string]string, key string) bool {
	_, ok := m[key]
	return ok
}

func TestFirefoxURLAfterRedirect(t *testing.T) {
	_, v, _, _ := driveFirefox(t)
	v.event("browsingContext.navigationStarted", json.RawMessage(`{"context":"top","url":"https://a.example/","navigation":"n"}`))
	v.event("browsingContext.load", json.RawMessage(`{"context":"top","url":"https://b.example/","navigation":"n"}`))
	if v.url() != "https://b.example/" {
		t.Fatalf("URL is %q", v.url())
	}
}

// Asked to close, Firefox ends the connection first: it's left to write
// what it has before it exits.
func TestFirefoxQuitLetsItFinish(t *testing.T) {
	out := t.TempDir() + "/written"
	cmd := exec.Command("sh", "-c", "sleep 0.4; echo ok > "+out)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b := newFirefoxBrowser(cmd)
	go b.wait()
	client, server := net.Pipe()
	b.ws, b.ready = &wsConn{conn: client, r: bufio.NewReader(client)}, true
	go b.read(b.ws)
	go func() {
		srv := &wsConn{conn: server, r: bufio.NewReader(server)}
		if data, err := srv.readMessage(); err != nil || !strings.Contains(string(data), "browser.close") {
			t.Errorf("got %s, %v", data, err)
		}
		server.Close()
	}()
	b.quit()
	if _, err := os.Stat(out); err != nil || !b.dead() {
		t.Fatal("it was killed as it closed")
	}
}

func TestFirefoxBody(t *testing.T) {
	for result, want := range map[string]string{
		`{"bytes":{"type":"string","value":"h\u00e9llo"}}`: "h\u00e9llo",
		`{"bytes":{"type":"base64","value":"AAH/"}}`:       "\x00\x01\xff",
	} {
		if got, err := firefoxBody(json.RawMessage(result), nil); string(got) != want || err != nil {
			t.Errorf("%s: %q, %v", result, got, err)
		}
	}
	if _, err := firefoxBody(json.RawMessage(`{"bytes":{"type":"new"}}`), nil); err == nil {
		t.Error("an unknown kind is taken for an empty body")
	}
}
