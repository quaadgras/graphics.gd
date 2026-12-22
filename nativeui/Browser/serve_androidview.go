//go:build android

package Browser

import (
	"encoding/base64"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// Serve's origin: an Android WebView intercepts any URL, but a page of a
// scheme of the app's own isn't a proper origin (its storage and fetch
// fail), so the views intercept an https host instead, which no request
// for leaves the app.
func serveRoot() string { return "https://app.localhost/" }

// androidRequests are the requests the helper has reported, for request.
var androidRequests = map[int]pageRequest{}

// requested reads a request the helper reported: its id, method, URL,
// header and base64 body.
func (v *androidView) requested(f []string) {
	if len(f) < 7 {
		return
	}
	id, err := strconv.Atoi(f[2])
	if err != nil {
		return
	}
	pr := pageRequest{method: unescape(f[3]), url: unescape(f[4]), header: parseHeader(unescape(f[5]))}
	if f[6] != "" {
		pr.body, _ = base64.StdEncoding.DecodeString(f[6])
	}
	pr.lost = lostBody(pr)
	androidRequests[id] = pr
	v.report(event{kind: eventRequest, id: id})
}

func (v *androidView) request(id int) (pageRequest, bool) {
	pr, ok := androidRequests[id]
	delete(androidRequests, id)
	return pr, ok
}

func (v *androidView) respond(id int, status int, header http.Header, body []byte) {
	if status == 0 {
		status = http.StatusNoContent
	}
	// Android has no way to run a script before a page's own, but a page
	// of Serve's can have it first in its HTML.
	if media, _, _ := mime.ParseMediaType(header.Get("Content-Type")); media == "text/html" && v.script != "" {
		script := "<script>" + strings.ReplaceAll(v.script, "</", `<\/`) + "</script>"
		body = append([]byte(script), body...)
		header.Set("Content-Length", strconv.Itoa(len(body)))
	}
	call("respond", strconv.Itoa(v.id), strconv.Itoa(id), strconv.Itoa(status), escape(headerText(header)),
		base64.StdEncoding.EncodeToString(body), escape(http.StatusText(status)))
}
