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
	androidRequests[id] = pr
	v.report(event{kind: eventRequest, id: id})
}

func (v *androidView) request(id int) (pageRequest, bool) {
	pr, ok := androidRequests[id]
	delete(androidRequests, id)
	return pr, ok
}

func (v *androidView) respond(id int, status int, header http.Header, body []byte) {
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

// fetchBodies sends the bodies of the pages' fetches to Serve's origin to
// the helper first, as WebView doesn't give them to its interceptor, which
// takes them by their key, in an X-Gd-Body header.
var fetchBodies = `(function(w){if(w.__gdFetch||!w.gdbrowser||!w.fetch||!w.Request)return;w.__gdFetch=1;
var f=w.fetch,n=0,origin=` + strconv.Quote(serveURL) + `;
w.fetch=function(input,init){var r;try{r=new Request(input,init)}catch(e){return f.apply(w,arguments)}
if(r.method==="GET"||r.method==="HEAD"||r.url.indexOf(origin)!==0)return f.apply(w,arguments);
return r.arrayBuffer().then(function(b){var a=new Uint8Array(b),s="";
for(var i=0;i<a.length;i+=32768)s+=String.fromCharCode.apply(null,a.subarray(i,i+32768));
var k=Date.now().toString(36)+"-"+(++n);w.gdbrowser.putBody(k,btoa(s));
var h=new Headers(r.headers);h.set("X-Gd-Body",k);
return f.call(w,r.url,{method:r.method,headers:h,credentials:r.credentials,cache:r.cache,redirect:r.redirect,referrer:r.referrer,integrity:r.integrity,signal:r.signal})})}})(window);`
