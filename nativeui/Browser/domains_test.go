package Browser

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

var stayTests = []struct {
	address string
	want    bool
}{
	{"https://example.com/a", true}, {"http://EXAMPLE.com:8080/", true}, {"https://www.example.com/", false},
	{"https://a.example.org/", true}, {"https://a.b.example.org/", true}, {"https://example.org/", false},
	{"https://badexample.org/", false}, {"https://example.com.evil.net/", false}, {"https://evil.net/example.com", false},
	{"https://example.com@evil.net/", false}, {"https://evil.net/?https://example.com/", false},
	{"https://app.localhost/x", true}, {"gd://app/x", true},
}

var stayDomains = []string{"example.com", "*.example.org"}

func TestStays(t *testing.T) {
	for _, test := range stayTests {
		if got := stays(test.address, stayDomains); got != test.want {
			t.Errorf("stays(%q) = %v", test.address, got)
		}
	}
	if stays("https://example.com/", []string{}) || !stays("gd://app/", []string{}) {
		t.Error("with no domains, only Serve's pages stay")
	}
}

// TestDomainsShim clicks links in node, on a stand-in for a page.
func TestDomainsShim(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node isn't installed")
	}
	type test struct {
		name, href, target string
		page               string // JavaScript of the page's, as the link is clicked (e, a)
		untrusted          bool
		download           bool
		want               string // "", "out:..." or "in:..."
	}
	var tests []test
	for _, s := range stayTests {
		want := ""
		if !s.want {
			want = "out"
		}
		tests = append(tests, test{name: s.address, href: s.address, want: want})
	}
	tests = append(tests,
		test{name: "blank stays", href: "https://example.com/b", target: "_blank", want: "in:https://example.com/b"},
		test{name: "blank to Serve", href: "gd://app/b", target: "_blank", want: "in:gd://app/b"},
		test{name: "blank out", href: "https://other.net/", target: "_blank", want: "out"},
		test{name: "named frame", href: "https://other.net/", target: "frame"},
		test{name: "mail", href: "mailto:a@b.c"},
		test{name: "script", href: "javascript:void 0"},
		test{name: "download", href: "https://other.net/", download: true},
		test{name: "the page's own hash", href: "https://page.net/x#part"},
		test{name: "the page takes it", href: "https://other.net/", page: "e.preventDefault()"},
		test{name: "the page stops it", href: "https://other.net/", page: "e.stopPropagation()", want: "out"},
		test{name: "the page stops and takes it", href: "https://other.net/", page: "e.stopPropagation();e.preventDefault()"},
		test{name: "a script's click", href: "https://other.net/", untrusted: true},
	)
	type page struct {
		Name, Href, Target, Page string
		Untrusted, Download      bool
	}
	var pages []page
	for _, x := range tests {
		pages = append(pages, page{x.name, x.href, x.target, x.page, x.untrusted, x.download})
	}
	data, _ := json.Marshal(pages)
	script := `
var out = [];
for (const t of ` + string(data) + `) {
	const sent = [], went = [], on = {};
	const location = {origin: "https://page.net", get href() { return "https://page.net/x" }, set href(u) { went.push(u) }};
	const window = {document: {}, location, navigator: {}, addEventListener(n, f, c) { if (n === "click") (on[!!c] ||= []).push(f) }};
	window.top = window;
	(function(window) {` + shim("function(s){sent.push(s)}", true, pageSetup{domains: stayDomains, key: "KEY"}) + `})(window);
	const mine = [e => Function("e", t.Page)(e)];
	const a = {tagName: "A", href: new URL(t.Href).href, target: t.Target, hasAttribute: n => n === "download" && t.Download, addEventListener(n, f) { mine.push(f) }};
	const e = {button: 0, isTrusted: !t.Untrusted, defaultPrevented: false, cancelBubble: false, composedPath: () => [{}, a, window],
		preventDefault() { this.defaultPrevented = true }, stopPropagation() { this.cancelBubble = true }};
	for (const f of on[true]) f(e);
	for (const f of mine) f(e);
	if (!e.cancelBubble) for (const f of on[false]) f(e);
	out.push(sent.length === 1 && sent[0] === "\u0001oKEY" + a.href && e.defaultPrevented ? "out" : went.length ? "in:" + went : sent.join());
}
console.log(JSON.stringify(out));`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	var got []string
	if err := json.Unmarshal(b, &got); err != nil || len(got) != len(tests) {
		t.Fatalf("%v: %s", err, b)
	}
	for i, x := range tests {
		if got[i] != x.want {
			t.Errorf("%s: %q, want %q", x.name, got[i], x.want)
		}
	}
}

// A page can't have the Browser open addresses that no one clicked.
func TestClickedNeedsKey(t *testing.T) {
	b := &Instance{}
	page := b.setup()
	if len(page.key) < 20 || b.setup().key != page.key {
		t.Fatalf("key %q", page.key)
	}
	if strings.Contains(domainsScript([]string{"a.b"}, ""), page.key) {
		t.Fatal("the key is given away")
	}
}
