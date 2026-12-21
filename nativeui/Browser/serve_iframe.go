//go:build js

package Browser

import (
	"errors"
	"net/http"
	"strings"
	"syscall/js"
)

// Serve's origin, on the web, is the game's own: its pages are under
// gd-app/ beside the game's page, and gd's service worker, which gd's web
// build puts beside it (gd.serviceworker.js), asks this window for them.

func serveRoot() string {
	document := js.Global().Get("document")
	if !document.Truthy() {
		return "/gd-app/"
	}
	return js.Global().Get("URL").New("gd-app/", document.Get("baseURI")).Get("href").String()
}

var web struct {
	state     int // of the service worker: 0 not asked for, 1 starting, 2 ready, 3 failed
	err       error
	waiting   []func() // loads, until it's ready
	listener  js.Func  // of the service worker's messages
	requests  map[int]webRequest
	requestID int
}

type webRequest struct {
	pageRequest
	port js.Value // for the answer
}

// startServing registers gd's service worker, and calls then once it
// answers for the pages (or failed to start: web.err says why).
func startServing(then func()) {
	switch web.state {
	case 2, 3:
		then()
		return
	case 1:
		web.waiting = append(web.waiting, then)
		return
	}
	web.state = 1
	web.waiting = append(web.waiting, then)
	web.requests = map[int]webRequest{}
	finish := func(err error) {
		web.err = err
		web.state = 2
		if err != nil {
			web.state = 3
		}
		waiting := web.waiting
		web.waiting = nil
		for _, f := range waiting {
			f()
		}
	}
	workers := js.Global().Get("navigator").Get("serviceWorker")
	if !workers.Truthy() {
		finish(errors.New("Browser: Serve needs service workers, which browsers only allow on https (or localhost)"))
		return
	}
	web.listener = js.FuncOf(func(this js.Value, args []js.Value) any {
		e := args[0]
		data := e.Get("data")
		ports := e.Get("ports")
		if !data.Truthy() || !data.Get("gdServe").Truthy() || ports.Length() == 0 {
			return nil
		}
		port := ports.Index(0)
		if handlerFor(data.Get("url").String()) == nil {
			port.Call("postMessage", js.Null()) // not this window's
			return nil
		}
		pr := pageRequest{method: data.Get("method").String(), url: data.Get("url").String(), header: http.Header{}}
		headers := data.Get("headers")
		for i := 0; i < headers.Length(); i++ {
			pr.header.Add(headers.Index(i).Index(0).String(), headers.Index(i).Index(1).String())
		}
		if body := data.Get("body"); body.Truthy() {
			array := js.Global().Get("Uint8Array").New(body)
			pr.body = make([]byte, array.Length())
			js.CopyBytesToGo(pr.body, array)
		}
		web.requestID++
		id := web.requestID
		web.requests[id] = webRequest{pageRequest: pr, port: port}
		// The handler is the program's, so any view can run it.
		webEvents = append(webEvents, func() {
			for v := range webViews {
				v.report(event{kind: eventRequest, id: id})
				return
			}
			delete(web.requests, id)
			port.Call("postMessage", js.Null())
		})
		return nil
	})
	workers.Call("addEventListener", "message", web.listener)
	script := js.Global().Get("URL").New("gd.serviceworker.js", js.Global().Get("document").Get("baseURI")).Get("href")
	var ready, failed js.Func
	ready = js.FuncOf(func(this js.Value, args []js.Value) any {
		webEvents = append(webEvents, func() { finish(nil) })
		ready.Release()
		failed.Release()
		return nil
	})
	failed = js.FuncOf(func(this js.Value, args []js.Value) any {
		reason := "the service worker could not be registered"
		if len(args) > 0 && args[0].Truthy() {
			reason = args[0].Call("toString").String()
		}
		webEvents = append(webEvents, func() {
			finish(errors.New("Browser: Serve needs gd.serviceworker.js beside the game's page, from gd's web build: " + reason))
		})
		ready.Release()
		failed.Release()
		return nil
	})
	workers.Call("register", script).Call("then", js.FuncOf(func(this js.Value, args []js.Value) any {
		return workers.Get("ready")
	})).Call("then", ready, failed)
}

// isServed is true if url is one of Serve's, which loads once its service
// worker is ready.
func isServed(url string) bool {
	return strings.HasPrefix(url, serveURL)
}

func (v *iframeView) request(id int) (pageRequest, bool) {
	r, ok := web.requests[id]
	return r.pageRequest, ok
}

func (v *iframeView) respond(id int, status int, header http.Header, body []byte) {
	r, ok := web.requests[id]
	if !ok {
		return
	}
	delete(web.requests, id)
	headers := js.Global().Get("Array").New()
	for name, values := range header {
		for _, value := range values {
			headers.Call("push", js.ValueOf([]any{name, value}))
		}
	}
	array := js.Global().Get("Uint8Array").New(len(body))
	js.CopyBytesToJS(array, body)
	reply := js.Global().Get("Object").New()
	reply.Set("status", status)
	reply.Set("statusText", http.StatusText(status))
	reply.Set("headers", headers)
	reply.Set("body", array.Get("buffer"))
	r.port.Call("postMessage", reply, js.ValueOf([]any{array.Get("buffer")}))
}
