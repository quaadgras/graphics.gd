package Browser

import (
	"net/http"
	"testing"
)

func TestPlainBody(t *testing.T) {
	marked := http.Header{bodyHeader: {"1"}}
	if !plainBody(marked, true) {
		t.Error("a marked body isn't read")
	}
	// Each of these could have a Blob, which ends the program if it's read.
	for _, h := range []http.Header{{}, {"Content-Type": {"application/json"}}, {"Accept": {"text/html"}, "Content-Type": {"multipart/form-data"}}} {
		if plainBody(h, true) {
			t.Errorf("reads %v", h)
		}
	}
	if plainBody(marked, false) {
		t.Error("another site's page can mark its own")
	}
}

func TestBodiesSentAhead(t *testing.T) {
	b := &Instance{}
	post := func(address, accept string) pageRequest {
		r := pageRequest{method: "POST", url: address, header: http.Header{"Accept": {accept}}, lost: true}
		b.takeBody(&r)
		return r
	}
	b.bodySent("gd://app/a fetch application%2Fjson MQ==")
	b.bodySent("gd://app/a fetch  Mg==")
	b.bodySent("gd://app/a form text%2Fplain b2xk")
	b.bodySent("gd://app/a form text%2Fplain Zm9ybQ==") // the one before never went
	b.bodySent("garbage")
	options := pageRequest{method: "OPTIONS", url: "gd://app/a", header: http.Header{}}
	if b.takeBody(&options); options.body != nil {
		t.Error("OPTIONS took a body")
	}
	if r := post("gd://app/b", "*/*"); !r.lost {
		t.Error("another address's body was taken")
	}
	if r := post("gd://app/a", "*/*"); string(r.body) != "1" || r.lost || r.header.Get("Content-Type") != "application/json" {
		t.Errorf("first: %q %v", r.body, r)
	}
	if r := post("gd://app/a#x", "text/html,*/*"); string(r.body) != "form" {
		t.Errorf("form: %q", r.body)
	}
	if r := post("gd://app/a", "*/*"); string(r.body) != "2" {
		t.Errorf("second: %q", r.body)
	}
	if r := post("gd://app/a", "*/*"); !r.lost || len(b.bodies) != 0 {
		t.Errorf("a body was used twice: %q", r.body)
	}
}

func TestLostBody(t *testing.T) {
	for _, x := range []struct {
		r    pageRequest
		want bool
	}{
		{pageRequest{method: "GET", header: http.Header{}}, false},
		{pageRequest{method: "DELETE", header: http.Header{}}, false},
		{pageRequest{method: "DELETE", header: http.Header{"Content-Type": {"text/plain"}}}, true},
		{pageRequest{method: "POST", header: http.Header{}}, true},
		{pageRequest{method: "POST", header: http.Header{bodyHeader: {"1"}}}, false}, // empty, and known to be
		{pageRequest{method: "POST", header: http.Header{}, body: []byte("x")}, false},
	} {
		if got := lostBody(x.r); got != x.want {
			t.Errorf("lostBody(%v) = %v", x.r, got)
		}
	}
}
