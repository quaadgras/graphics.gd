//go:build windows

package Browser

import (
	"net/http"
	"runtime"
	"strings"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// Serve's origin: WebView2 answers a custom scheme only when it's
// registered as the environment is made, and doesn't make its pages
// secure contexts, so the views intercept an https host instead, which no
// request for leaves the program.
func serveRoot() string { return "https://app.localhost/" }

var (
	iidWebResourceRequested = mustGUID("{ab00b74c-15f1-4646-80e8-e76341d25d71}")

	procSHCreateMemStream = win.NewLazySystemDLL("shlwapi.dll").NewProc("SHCreateMemStream")
)

// Vtable indices, from WebView2.h.
const (
	webviewAddWebResourceRequested       = 55
	webviewAddWebResourceRequestedFilter = 57

	environmentCreateWebResourceResponse = 4

	resourceArgsGetRequest  = 3
	resourceArgsPutResponse = 5
	resourceArgsGetDeferral = 6

	resourceRequestGetUri     = 3
	resourceRequestGetMethod  = 5
	resourceRequestGetContent = 7
	resourceRequestGetHeaders = 9

	headersGetIterator = 8

	iteratorGetCurrentHeader    = 3
	iteratorGetHasCurrentHeader = 4
	iteratorMoveNext            = 5

	deferralComplete = 3

	streamRead = 3 // ISequentialStream
)

// edgeRequest is a request to Serve's origin, waiting for its response:
// its event's arguments and deferral, each referenced.
type edgeRequest struct {
	view     *edgeView
	args     unsafe.Pointer
	deferral unsafe.Pointer
}

var (
	edgeRequests = map[int]*edgeRequest{}
	edgeRequestN int
)

// serveFrom makes the view's web view pass Serve's requests to Go.
func (v *edgeView) serveFrom(webview unsafe.Pointer) {
	filter, _ := win.UTF16PtrFromString(serveURL + "*")
	comCall(webview, webviewAddWebResourceRequestedFilter, uintptr(unsafe.Pointer(filter)), 0 /* COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL */)
	runtime.KeepAlive(filter)
	var token int64
	requested := newHandler(iidWebResourceRequested, func(sender, args uintptr) uintptr {
		a := asPointer(args)
		var deferral unsafe.Pointer
		if comCall(a, resourceArgsGetDeferral, uintptr(unsafe.Pointer(&deferral))) != sOK || deferral == nil {
			return sOK
		}
		comAddRef(a)
		edgeRequestN++
		edgeRequests[edgeRequestN] = &edgeRequest{view: v, args: a, deferral: deferral}
		v.queue(event{kind: eventRequest, id: edgeRequestN})
		return sOK
	})
	comCall(webview, webviewAddWebResourceRequested, requested.ptr(), uintptr(unsafe.Pointer(&token)))
	v.handlers = append(v.handlers, requested)
}

func (v *edgeView) request(id int) (pageRequest, bool) {
	r, ok := edgeRequests[id]
	if !ok || r.view != v {
		return pageRequest{}, false
	}
	var req unsafe.Pointer
	if comCall(r.args, resourceArgsGetRequest, uintptr(unsafe.Pointer(&req))) != sOK || req == nil {
		return pageRequest{}, false
	}
	defer comRelease(req)
	var uri, method *uint16
	comCall(req, resourceRequestGetUri, uintptr(unsafe.Pointer(&uri)))
	comCall(req, resourceRequestGetMethod, uintptr(unsafe.Pointer(&method)))
	pr := pageRequest{url: comString(uri), method: comString(method), header: http.Header{}}
	if pr.method == "" {
		pr.method = "GET"
	}
	var headers unsafe.Pointer
	if comCall(req, resourceRequestGetHeaders, uintptr(unsafe.Pointer(&headers))) == sOK && headers != nil {
		var it unsafe.Pointer
		if comCall(headers, headersGetIterator, uintptr(unsafe.Pointer(&it))) == sOK && it != nil {
			for {
				var has int32
				if comCall(it, iteratorGetHasCurrentHeader, uintptr(unsafe.Pointer(&has))) != sOK || has == 0 {
					break
				}
				var name, value *uint16
				comCall(it, iteratorGetCurrentHeader, uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&value)))
				pr.header.Add(comString(name), comString(value))
				var more int32
				if comCall(it, iteratorMoveNext, uintptr(unsafe.Pointer(&more))) != sOK || more == 0 {
					break
				}
			}
			comRelease(it)
		}
		comRelease(headers)
	}
	var content unsafe.Pointer
	if comCall(req, resourceRequestGetContent, uintptr(unsafe.Pointer(&content))) == sOK && content != nil {
		var buf [32 << 10]byte
		for {
			var n uint32
			hr := comCall(content, streamRead, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)))
			pr.body = append(pr.body, buf[:n]...)
			if hr != sOK || n == 0 {
				break
			}
		}
		comRelease(content)
	}
	return pr, true
}

func (v *edgeView) respond(id int, status int, header http.Header, body []byte) {
	r, ok := edgeRequests[id]
	if !ok || r.view != v {
		return
	}
	delete(edgeRequests, id)
	defer r.finish()
	var p uintptr
	if len(body) > 0 {
		p = uintptr(unsafe.Pointer(&body[0]))
	}
	stream, _, _ := procSHCreateMemStream.Call(p, uintptr(len(body)))
	runtime.KeepAlive(body)
	if stream == 0 {
		return
	}
	defer comRelease(asPointer(stream))
	reason, _ := win.UTF16PtrFromString(http.StatusText(status))
	text, _ := win.UTF16PtrFromString(strings.ReplaceAll(strings.TrimSuffix(headerText(header), "\n"), "\n", "\r\n"))
	var response unsafe.Pointer
	if comCall(webview2.env, environmentCreateWebResourceResponse, stream, uintptr(status), uintptr(unsafe.Pointer(reason)), uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(&response))) != sOK || response == nil {
		return
	}
	comCall(r.args, resourceArgsPutResponse, uintptr(response))
	comRelease(response)
	runtime.KeepAlive(reason)
	runtime.KeepAlive(text)
}

// finish lets WebView2 go on with the request, answered or not.
func (r *edgeRequest) finish() {
	comCall(r.deferral, deferralComplete)
	comRelease(r.deferral)
	comRelease(r.args)
}

// closeRequests lets go of the requests of a view that's closed.
func (v *edgeView) closeRequests() {
	for id, r := range edgeRequests {
		if r.view == v {
			delete(edgeRequests, id)
			r.finish()
		}
	}
}
