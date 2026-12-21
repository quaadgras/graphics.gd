package Browser

import (
	"io"
	"net/http"
	"net/url"
	"testing"
)

func TestServeRun(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Reply", r.Header.Get("X-Test"))
		w.WriteHeader(http.StatusTeapot)
		w.Header().Set("X-Late", "ignored") // after WriteHeader
		w.Write([]byte(r.Method + " " + r.URL.RequestURI() + " " + string(body)))
	})
	s := run(handler, pageRequest{method: "POST", url: serveURL + "x?y=1", header: http.Header{"X-Test": {"yes"}}, body: []byte("hi")})
	if s.status != http.StatusTeapot || s.header.Get("X-Reply") != "yes" || s.header.Get("X-Late") != "" || string(s.body) != "POST /x?y=1 hi" {
		t.Fatalf("%d %v %q", s.status, s.header, s.body)
	}
	if s.header.Get("Content-Length") != "14" || s.header.Get("Content-Type") == "" {
		t.Fatalf("header %v", s.header)
	}
	s = run(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("oops") }), pageRequest{method: "GET", url: serveURL})
	if s.status != http.StatusInternalServerError {
		t.Fatalf("a panic gave %d", s.status)
	}
}

func TestServeOrigin(t *testing.T) {
	u, _ := url.Parse(serveURL + "index.html")
	if !ofOrigin(u) {
		t.Fatalf("%s isn't of the origin", u)
	}
	if ofOrigin(&url.URL{Scheme: "https", Host: "example.com"}) {
		t.Fatal("example.com is of the origin")
	}
	Serve(http.NotFoundHandler())
	if handlerFor(serveURL+"x") == nil || handlerFor("https://example.com/") != nil {
		t.Fatal("handlerFor")
	}
	Serve(nil)
	if handlerFor(serveURL) != nil {
		t.Fatal("a nil handler still serves")
	}
}

func TestHeaderText(t *testing.T) {
	h := parseHeader(headerText(http.Header{"A": {"1", "2"}, "B": {"x\ny"}}))
	if len(h["A"]) != 2 || h.Get("B") != "x y" {
		t.Fatalf("%v", h)
	}
}
