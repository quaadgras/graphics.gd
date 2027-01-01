package Browser

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestPlaysServed(t *testing.T) {
	for _, x := range []struct {
		major, minor, micro int
		want                bool
	}{
		{2, 28, 0, false},
		{2, 50, 4, false},
		{2, 53, 92, false}, // from before 2.54
		{2, 54, 0, false},
		{2, 54, 4, false},
		{2, 54, 5, true},
		{2, 54, 6, true},
		{2, 54, 11, true},
		{2, 55, 1, false}, // newer than 2.54.5, but from before the fix
		{2, 55, 2, true},
		{2, 56, 0, true},
		{3, 0, 0, true},
	} {
		if got := playsServed(x.major, x.minor, x.micro); got != x.want {
			t.Errorf("playsServed(%d, %d, %d) = %v", x.major, x.minor, x.micro, got)
		}
	}
}

func TestAllowBlobs(t *testing.T) {
	for _, x := range []struct{ policy, want string }{
		{"", ""},
		{"script-src 'self'", "script-src 'self'"}, // media from anywhere
		{"default-src 'self'", "default-src 'self'; media-src 'self' blob:"},
		{"default-src 'self' ORIGIN; img-src *;", "default-src 'self' ORIGIN; img-src *;; media-src 'self' ORIGIN blob:"},
		{"default-src 'none'; media-src 'self'; img-src *", "default-src 'none'; media-src 'self' blob:; img-src *"},
		{"Media-Src *", " media-src * blob:"},
		{"media-src ORIGIN", " media-src ORIGIN blob:"},
		{"media-src ORIGIN/films/", " media-src ORIGIN/films/ blob:"},
		{"media-src SCHEME:", " media-src SCHEME: blob:"},
		{"media-src 'self' blob:", "media-src 'self' blob:"},
		// Serve's media isn't allowed, so nor are Blobs of it.
		{"default-src 'none'", "default-src 'none'"},
		{"default-src *; media-src 'none'", "default-src *; media-src 'none'"},
		{"media-src https://example.com", "media-src https://example.com"},
		// Two policies, and the second allows it already.
		{"default-src 'self', media-src 'self' blob:", "default-src 'self'; media-src 'self' blob:, media-src 'self' blob:"},
	} {
		origin := strings.TrimSuffix(serveURL, "/")
		scheme, _, _ := strings.Cut(origin, ":")
		real := strings.NewReplacer("ORIGIN", origin, "SCHEME", scheme)
		if got := allowBlobs(real.Replace(x.policy)); got != real.Replace(x.want) {
			t.Errorf("allowBlobs(%q)\n got %q\nwant %q", x.policy, got, real.Replace(x.want))
		}
	}
}

func TestAllowMedia(t *testing.T) {
	page := func(policy string) string {
		return `<!doctype html><meta charset=utf-8><META content="` + policy + `" http-equiv='Content-Security-Policy'><meta name="a>b" content="default-src 'self'"><p>default-src 'self'`
	}
	header := http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Content-Security-Policy": {"default-src 'self'", "media-src 'none'"}}
	body := page("default-src &#39;self&#39;")
	header.Set("Content-Length", strconv.Itoa(len(body)))
	got := string(allowMedia(header, []byte(body)))
	if want := page("default-src &#39;self&#39;; media-src &#39;self&#39; blob:"); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if n := header.Get("Content-Length"); n != strconv.Itoa(len(got)) {
		t.Errorf("Content-Length is %s, not %d", n, len(got))
	}
	if p := header["Content-Security-Policy"]; p[0] != "default-src 'self'; media-src 'self' blob:" || p[1] != "media-src 'none'" {
		t.Errorf("the header's policies are %q", p)
	}
	for _, header := range []http.Header{
		{"Content-Type": {"text/plain"}},
		{"Content-Type": {"text/html"}, "Content-Encoding": {"gzip"}},
		{"Content-Type": {"text/html"}, "Content-Range": {"bytes 0-9/100"}},
	} {
		if got := string(allowMedia(header, []byte(body))); got != body {
			t.Errorf("a response with %v was changed to %s", header, got)
		}
	}
}
