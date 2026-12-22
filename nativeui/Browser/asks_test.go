package Browser

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveDownload(t *testing.T) {
	dir := t.TempDir()
	for _, x := range []struct{ name, want string }{
		{"a.txt", "a.txt"}, {"a.txt", "a (1).txt"}, {"a.txt", "a (2).txt"},
		{"../../etc/passwd", "_.._etc_passwd"}, {`c:\x`, "c__x"}, {"..", "download"}, {"", "download (1)"}, {".bashrc", "bashrc"},
	} {
		if err := saveDownload(dir, x.name, []byte(x.name)); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(filepath.Join(dir, x.want)); err != nil || string(data) != x.name {
			t.Errorf("%q: %q, %v", x.name, data, err)
		}
	}
}

func TestAttachment(t *testing.T) {
	for _, x := range []struct {
		disposition, name string
		ok                bool
	}{
		{"", "", false}, {"inline", "", false}, {"attachment", "report", true},
		{`attachment; filename="a b.pdf"`, "a b.pdf", true}, {`attachment; filename*=UTF-8''%C3%A9.txt`, "é.txt", true},
	} {
		name, ok := attachment(http.Header{"Content-Disposition": {x.disposition}}, "gd://app/files/report?x=1")
		if name != x.name || ok != x.ok {
			t.Errorf("%q: %q, %v", x.disposition, name, ok)
		}
	}
}

func TestFileFilters(t *testing.T) {
	for accept, want := range map[string][]string{
		"": nil, "*/*": nil, "image/*,*/*": nil,
		".PDF, .txt": {"*.pdf,*.txt", "*;All files"},
	} {
		if got := fileFilters(accept); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q", accept, got)
		}
	}
}

// Only Serve's pages may use anything without the user being asked.
func TestOwnPage(t *testing.T) {
	for address, want := range map[string]bool{
		serveURL: true, serveURL + "a/b?c": true, "https://example.com/": false, "": false, "about:blank": false,
		"http://127.0.0.1/": false, "https://app.localhost.evil.net/": false, "https://evil.net/" + serveURL: false,
	} {
		if ownPage(address) != want {
			t.Errorf("ownPage(%q) = %v", address, !want)
		}
	}
}
