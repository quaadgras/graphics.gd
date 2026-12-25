package builder

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateDownload(t *testing.T) {
	var (
		status   = http.StatusInternalServerError
		body     = "not a template"
		length   = ""
		modified = time.Now().Add(-time.Hour)
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", modified.UTC().Format(http.TimeFormat))
		if length != "" {
			w.Header().Set("Content-Length", length)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "graphics", "template.zip")
	is := func(want string) {
		t.Helper()
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Fatalf("the file has %q, not %q", got, want)
		}
		if parts, _ := filepath.Glob(path + ".*"); len(parts) > 0 {
			t.Fatal("left behind: ", parts)
		}
	}
	if err := updateDownload(server.URL, path); err == nil || !strings.Contains(err.Error(), "run gd again") {
		t.Fatal("an error of the server's: ", err)
	}
	is("")
	status, body, length = http.StatusOK, "hal", "10"
	if err := updateDownload(server.URL, path); err == nil {
		t.Fatal("half of a file is no error")
	}
	is("")
	body, length = "first", ""
	if err := updateDownload(server.URL, path); err != nil {
		t.Fatal(err)
	}
	is("first")
	body = "same age"
	if err := updateDownload(server.URL, path); err != nil {
		t.Fatal(err)
	}
	is("first")
	body, modified = "second", time.Now().Add(time.Hour)
	if err := updateDownload(server.URL, path); err != nil {
		t.Fatal(err)
	}
	is("second")
	server.Close()
	if err := updateDownload(server.URL, path); err != nil {
		t.Fatal("without a connection: ", err)
	}
	is("second")
}
