//go:build linux && !android && cgo

package Browser

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// startGTK starts the system's own WebKitGTK on a compositor that nothing
// shows, or skips the test without one. GTK is for one thread, so there's
// one test of it, with every page in it.
func startGTK(t *testing.T) {
	if compositor != nil {
		t.Skip("GTK starts once in a program")
	}
	runtime.LockOSThread()
	s, err := newWlServer(fmt.Sprintf("gd-browser-test-%d", os.Getpid()))
	if err != nil {
		t.Skip(err)
	}
	offscreen = true
	runCompositor(s)
	if err := cStart("gd-browser-test", t.TempDir()); err != nil {
		t.Skip(err)
	}
}

// silence is a WAV file of seconds of it, which no codec is needed for.
func silence(seconds int) []byte {
	const rate = 8000
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+2*rate*seconds))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Size           uint32
		Format, Tracks uint16
		Rate, Bytes    uint32
		Block, Bits    uint16
	}{16, 1, 1, rate, 2 * rate, 2, 16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(2*rate*seconds))
	b.Write(make([]byte, 2*rate*seconds))
	return b.Bytes()
}

// mediaPage plays name's media, and reports what came of it.
const mediaPage = `<!doctype html>%s<body>%s<script>
const wait = ms => new Promise(r => setTimeout(r, ms));
const once = (e, t) => Promise.race([new Promise(r => e.addEventListener(t, r, {once: true})), wait(8000).then(() => { throw "no " + t })]);
(async () => {
	const make = () => { %s };
	let m = make() || document.querySelector("audio,video"), seen = [];
	if (m instanceof Promise) m = await m;
	for (const t of ["loadstart", "emptied", "abort", "error", "loadedmetadata"]) m.addEventListener(t, () => seen.push(t));
	try {
		await m.play();
		const sought = once(m, "seeked");
		m.currentTime = 20;
		await sought;
		gd.postMessage(["played", Math.round(m.duration), m.currentTime >= 20 && m.currentTime < 25, m.srcObject, m.currentSrc, "events", seen].join(" "));
	} catch (e) { if (m.error && !seen.includes("error")) await once(m, "error"); gd.postMessage("failed " + (e.name || e) + " " + (m.error && m.error.code) + " events " + seen) }
})()</script>`

func TestServedMedia(t *testing.T) {
	startGTK(t)
	major, minor, micro := webkitVersion()
	t.Logf("WebKitGTK %d.%d.%d, workaround: %v", major, minor, micro, needsMedia())
	const played, failed = "played 30 true  gd://app/media/silence.wav events loadstart,loadedmetadata", "failed NotSupportedError 4 events loadstart,error"
	const self = "default-src 'self' 'unsafe-inline'"
	meta := `<meta http-equiv="Content-Security-Policy" content="` + self + `">`
	const sound = `new Audio("silence.wav").play().then(() => gd.postMessage("plays"), e => gd.postMessage(e.name)); return new Promise(() => {})`
	pages := map[string]struct {
		policy, head, body, script string
		autoplay                   bool // SetAutoplay's
		want                       string
	}{
		"audio":       {body: `<audio muted src="silence.wav"></audio>`, want: played},
		"video":       {body: `<video muted src="/media/silence.wav"></video>`, want: played},
		"source":      {body: `<audio muted><source src="a.nothing" type="audio/nothing"><source src="missing.wav"><source src="silence.wav" type="audio/wav"></audio>`, want: played},
		"script":      {script: `const v = document.createElement("video"); v.muted = true; v.src = "silence.wav"; document.body.append(v); return v`, want: played},
		"attribute":   {script: `const a = document.createElement("audio"); a.muted = true; a.setAttribute("src", "silence.wav"); return a`, want: played},
		"Audio":       {script: `const a = new Audio("silence.wav"); a.muted = true; return a`, want: played},
		"html":        {script: `const d = document.createElement("div"); d.innerHTML = "<audio muted src=silence.wav></audio>"; return d.firstChild`, want: played},
		"base":        {head: `<base href="/media/">`, script: `const a = new Audio("silence.wav"); a.muted = true; return a`, want: played},
		"policy":      {policy: self, body: `<audio muted src="silence.wav"></audio>`, want: played},
		"policy meta": {head: meta, body: `<audio muted src="silence.wav"></audio>`, want: played},
		"no connect":  {policy: "default-src 'none'; script-src 'unsafe-inline'; media-src 'self'", body: `<audio muted src="silence.wav"></audio>`, want: played},
		"missing":     {body: `<audio muted src="missing.wav"></audio>`, want: failed},
		"not media":   {body: `<audio muted src="audio"></audio>`, want: failed},
		"policy no":   {policy: self + "; media-src 'none'", body: `<audio muted src="silence.wav"></audio>`, want: failed},
		"rate":        {script: `const v = document.createElement("video"); v.muted = true; v.src = "silence.wav"; v.playbackRate = 2; v.play().then(() => gd.postMessage("rate " + v.playbackRate)); return new Promise(() => {})`, want: "rate 2"},
		"no sound":    {script: sound, want: "NotAllowedError"},
		"sound":       {script: sound, autoplay: true, want: "plays"},
		// Where this doesn't play either, nothing would.
		"control": {script: `return fetch("silence.wav").then(r => r.blob()).then(b => { const a = new Audio(); a.muted = true; a.srcObject = b; return a })`,
			want: "played 30 true [object Blob]  events loadstart,loadedmetadata"},
		// A WebKitGTK that doesn't need the workaround doesn't get it.
		"gate": {script: `gd.postMessage("" + !!window.__gdMedia); return new Promise(() => {})`, want: fmt.Sprint(needsMedia())},
	}
	wav := silence(30)
	Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if name == "silence.wav" {
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(wav))
			return
		}
		p, ok := pages[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if p.policy != "" {
			w.Header().Set("Content-Security-Policy", p.policy)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, mediaPage, p.head, p.body, p.script)
	}))
	defer Serve(nil)

	got := map[string]string{}
	var open []*Instance
	defer SetAutoplay(false)
	for name, page := range pages {
		b := &Instance{}
		SetAutoplay(page.autoplay)
		allowAutoplay()
		v, err := openOffscreen(func(e event) {
			switch e.kind {
			case eventRequest:
				b.request(e.id)
			case eventMessage:
				got[name] = e.text
			case eventFailed:
				got[name] = "not loaded: " + e.text
			}
		}, shim(cShimSend, true, pageSetup{}))
		if err != nil {
			t.Fatal(err)
		}
		defer v.close()
		b.view = v
		v.place(rect{0, 0, 320, 240}, 320)
		v.show(true)
		v.load(serveURL + "media/" + strings.ReplaceAll(name, " ", "%20"))
		open = append(open, b)
	}
	for end := time.Now().Add(15 * time.Second); len(got) < len(pages) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		service()
		for _, b := range open {
			b.respondAll()
		}
	}
	if got["control"] != pages["control"].want {
		t.Skipf("this WebKitGTK plays no WAV: %q", got["control"])
	}
	for name := range pages {
		if got[name] != pages[name].want {
			t.Errorf("%s:\n got %q\nwant %q", name, got[name], pages[name].want)
		}
	}
}
