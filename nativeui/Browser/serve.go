package Browser

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// Serve answers the requests that pages make to the program's own origin
// with handler, and returns the URL of that origin's root, for Load:
//
//	//go:embed ui
//	var ui embed.FS
//
//	sub, _ := fs.Sub(ui, "ui")
//	page.Load(Browser.Serve(http.FileServerFS(sub)))
//
// The origin is the program's alone: no server listens for it, and only
// the program's Browsers can reach it, so its pages work without a network
// and keep their storage from one run to the next. It is a secure context,
// so pages can use what browsers keep for https. Its URL differs by
// platform (gd://app/ where the browser is WebKit, https://app.localhost/
// on Windows and Android, and gd-app/ beside the game's page on the web),
// so take it from Serve rather than writing it out; relative URLs need no
// change.
//
// Requests have their bodies, whatever sends them, but for some of a
// worker's: none do on Android and with WebKitGTK, nor those with a Blob
// on macOS and iOS. Such a request is answered with an error, and
// doesn't reach the handler: send it from the page instead.
//
// On Android, redirects become a page that goes to their Location. On the web, the origin is the game's own,
// and its pages are answered by gd.serviceworker.js, which gd's web build
// puts beside the game's page: browsers only run service workers on https
// (and localhost), and the handler sees paths from the gd-app/ directory.
//
// Pages can play video and audio from it. Give http.ServeContent or a file
// server the files, which answer requests for a part of one, as seeking
// needs. The package's platform notes say what differs with an older
// WebKitGTK.
//
// handler runs on a goroutine of its own for each request, as in a server
// from net/http, so it must not touch the engine. Its response reaches the
// page whole, once the handler returns, in a later frame. Calling Serve
// again replaces the handler, and a nil handler stops serving: until Serve
// is called, and after that, requests are answered 404 Not Found.
func Serve(handler http.Handler) string {
	handlerMutex.Lock()
	theHandler = handler
	handlerMutex.Unlock()
	return serveURL
}

var (
	handlerMutex sync.Mutex
	theHandler   http.Handler
)

// handlerFor is Serve's handler, if url is of its origin.
func handlerFor(raw string) http.Handler {
	u, err := url.Parse(raw)
	if err != nil || !ofOrigin(u) {
		return nil
	}
	handlerMutex.Lock()
	defer handlerMutex.Unlock()
	return theHandler
}

// pageRequest is a request the page made to the Browser's origin, as the
// view reports it.
type pageRequest struct {
	method string
	url    string
	header http.Header
	body   []byte
	lost   bool // it had a body, which the view couldn't read (lostBody)
}

// served is a response that a handler has finished, for the view that
// asked.
type served struct {
	view   view
	id     int
	status int
	header http.Header
	body   []byte
	save   string // the name of a download that Go saves, if not ""
}

// request runs the handler for the request that an eventRequest names.
func (b *Instance) request(id int) {
	v := b.view
	if v == nil {
		return
	}
	pr, ok := v.request(id)
	if !ok {
		return
	}
	b.takeBody(&pr)
	if pr.lost {
		v.respond(id, http.StatusInternalServerError, http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
			[]byte("Browser: the browser doesn't give the body of this request: send it from the page, not a worker\n"))
		return
	}
	pr.header.Del(bodyHeader)
	handler := handlerFor(pr.url)
	if handler == nil {
		v.respond(id, http.StatusNotFound, http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, []byte("404 page not found\n"))
		return
	}
	go func() {
		s := run(handler, pr)
		s.view, s.id = v, id
		if _, ok := v.(saver); ok && isNavigation(pr.header) {
			if name, ok := attachment(s.header, pr.url); ok {
				s.save = name
			}
		}
		b.mutex.Lock()
		b.served = append(b.served, s)
		b.mutex.Unlock()
	}()
}

// run answers a request with handler.
func run(handler http.Handler, pr pageRequest) (s served) {
	req, err := http.NewRequest(pr.method, pr.url, bytes.NewReader(pr.body))
	if err != nil {
		return served{status: http.StatusBadRequest, header: http.Header{}, body: []byte(err.Error())}
	}
	// The handler sees paths from the origin's root, which on the web is
	// a directory beside the game's page.
	if root, err := url.Parse(serveURL); err == nil && root.Path != "/" {
		if rest, ok := strings.CutPrefix(req.URL.Path, root.Path); ok {
			req.URL.Path, req.URL.RawPath = "/"+rest, ""
		}
	}
	req.Header = pr.header
	if req.Header == nil {
		req.Header = http.Header{}
	}
	req.RequestURI = req.URL.RequestURI()
	req.RemoteAddr = "page"
	req.ContentLength = int64(len(pr.body))
	w := &recorder{header: http.Header{}}
	defer func() {
		if r := recover(); r != nil {
			if r == http.ErrAbortHandler {
				s = served{status: http.StatusInternalServerError, header: http.Header{}}
				return
			}
			s = served{status: http.StatusInternalServerError, header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
				body: []byte(fmt.Sprint("Browser: the handler panicked: ", r))}
		}
	}()
	handler.ServeHTTP(w, req)
	return w.result(pr.method)
}

// recorder keeps a handler's response.
type recorder struct {
	header  http.Header
	status  int
	body    bytes.Buffer
	written http.Header // the header as it was when it was written
}

func (w *recorder) Header() http.Header { return w.header }

func (w *recorder) WriteHeader(status int) {
	if w.status != 0 || status < 200 && status != 0 { // informational: not kept
		return
	}
	w.status = status
	w.written = w.header.Clone()
}

func (w *recorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.body.Write(p)
}

func (w *recorder) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
}

// result is the response, with the header a server would add.
func (w *recorder) result(method string) served {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	header := w.written
	body := w.body.Bytes()
	if method == http.MethodHead {
		body = nil
	}
	if header.Get("Content-Type") == "" && len(body) > 0 && header["Content-Type"] == nil {
		header.Set("Content-Type", http.DetectContentType(body))
	}
	if method != http.MethodHead {
		header.Set("Content-Length", strconv.Itoa(len(body)))
	}
	return served{status: w.status, header: header, body: body}
}

// respondAll sends the responses the handlers have finished.
func (b *Instance) respondAll() {
	b.mutex.Lock()
	done := b.served
	b.served = nil
	b.mutex.Unlock()
	for _, s := range done {
		if s.view == b.view && s.view != nil {
			if s.save != "" {
				b.save(s.save, s.body)
				s.status, s.header, s.body = 0, http.Header{}, nil
			}
			s.view.respond(s.id, s.status, s.header, s.body)
		}
	}
}

// headerText is header as lines of "Name: value", for the platforms that
// take it as text.
func headerText(header http.Header) string {
	var text strings.Builder
	for name, values := range header {
		for _, value := range values {
			text.WriteString(name)
			text.WriteString(": ")
			text.WriteString(strings.NewReplacer("\r", " ", "\n", " ").Replace(value))
			text.WriteByte('\n')
		}
	}
	return text.String()
}

// parseHeader reads headerText's lines.
func parseHeader(text string) http.Header {
	header := http.Header{}
	for line := range strings.SplitSeq(text, "\n") {
		name, value, ok := strings.Cut(line, ":")
		if ok && name != "" {
			header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
		}
	}
	return header
}

// serveURL is the root of Serve's origin.
var serveURL = serveRoot()

// ofOrigin reports whether u is under serveURL.
func ofOrigin(u *url.URL) bool {
	root, err := url.Parse(serveURL)
	return err == nil && u.Scheme == root.Scheme && strings.EqualFold(u.Host, root.Host) && strings.HasPrefix(u.Path, root.Path)
}
