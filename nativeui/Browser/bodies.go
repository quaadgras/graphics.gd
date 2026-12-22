package Browser

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// WebKit and Android's WebView don't give Go every request's body: WebKit
// loses those with a Blob in them (a file made by a script), and in
// WebKitGTK, asking for one ends the program; it doesn't send beacons
// either. WebView gives none at all. So their pages send bodies as plain
// bytes, which bodiesScript makes of any kind, and WebView's ahead of the
// request, by window.gdbrowser. Such requests have a bodyHeader, that the
// handler doesn't see.
//
// What the script doesn't reach is a worker's requests: whose bodies may
// be lost gets an error instead of the handler (lostBody).
const bodyHeader = "X-Gd-Body"

// plainBody reports whether WebKitGTK can be asked for the request's body,
// which is only if the script marked it as having no Blob, on Serve's own
// pages: any other might have one, whatever it says it is.
func plainBody(header http.Header, ofServe bool) bool {
	return ofServe && header.Get(bodyHeader) != ""
}

// bodyFrame is a frame with a body that WebKit's pages send ahead of its
// request, where they can't mark it: a form's, and another site's, whose
// browser would ask the handler to allow the header. It has the request's
// address, whether it's a form's, its type, and the body in base64,
// separated by spaces, escaped as in a URL.
const bodyFrame = frameMark + "b"

type sentBody struct {
	address string
	form    bool
	kind    string
	body    []byte
}

// bodySent keeps a bodyFrame's body for its request.
func (b *Instance) bodySent(text string) {
	f := strings.Split(text, " ")
	if len(f) != 4 {
		return
	}
	kind, err := url.QueryUnescape(f[2])
	if err != nil {
		return
	}
	body, err := base64.StdEncoding.DecodeString(f[3])
	if err != nil {
		return
	}
	sent := sentBody{address: f[0], form: f[1] == "form", kind: kind, body: body}
	// A form sent before may never have been requested.
	b.bodies = slices.DeleteFunc(b.bodies, func(old sentBody) bool { return sent.form && old.form })
	if len(b.bodies) >= 64 {
		b.bodies = b.bodies[1:]
	}
	b.bodies = append(b.bodies, sent)
}

// takeBody gives a request the body sent ahead of it, if any.
func (b *Instance) takeBody(r *pageRequest) {
	if r.method == "GET" || r.method == "HEAD" || r.method == "OPTIONS" || len(b.bodies) == 0 {
		return
	}
	address, _, _ := strings.Cut(r.url, "#")
	for i, sent := range b.bodies {
		if sent.address == address && sent.form == isNavigation(r.header) {
			b.bodies = slices.Delete(b.bodies, i, i+1)
			r.body, r.lost = sent.body, false
			if sent.kind != "" {
				r.header.Set("Content-Type", sent.kind)
			}
			return
		}
	}
}

// isNavigation reports whether the request is for a page, as a form's is.
func isNavigation(header http.Header) bool {
	return strings.Contains(header.Get("Accept"), "text/html")
}

// lostBody reports whether a request, read by a view that may lose bodies,
// had one that isn't there.
func lostBody(r pageRequest) bool {
	if len(r.body) > 0 || r.header.Get(bodyHeader) != "" {
		return false
	}
	switch r.method {
	case "POST", "PUT", "PATCH":
		return true
	}
	return r.header.Get("Content-Type") != ""
}

// bodiesScript is run before the page's own scripts, in every frame.
var bodiesScript = `(function(w){var P=w.gdbrowser,f=w.fetch,X=w.XMLHttpRequest&&w.XMLHttpRequest.prototype,N=w.navigator,F=w.HTMLFormElement&&w.HTMLFormElement.prototype;
if(w.__gdBodies||!f||!w.Request||!X)return;Object.defineProperty(w,"__gdBodies",{value:true});
var origin=` + strconv.Quote(serveURL) + `,here=w.location.href.indexOf(origin)===0,n=0,enc=new TextEncoder(),G=!P&&w.webkit&&w.webkit.messageHandlers&&w.webkit.messageHandlers.gd;
var open=X.open,send=X.send,set=X.setRequestHeader,abort=X.abort,beacon=N.sendBeacon,submit=F&&F.submit;
function abs(u){try{return new URL(u,w.document.baseURI).href}catch(e){return ""}}
function ours(u){return u.indexOf(origin)===0}
function b64(b){var a=new Uint8Array(b),s="";for(var i=0;i<a.length;i+=32768)s+=String.fromCharCode.apply(null,a.subarray(i,i+32768));return btoa(s)}
function mark(b,h,u,t){if(P){var k=Date.now().toString(36)+Math.random().toString(36).slice(2)+(++n);P.putBody(k,b64(b));h("` + bodyHeader + `",k)}else if(here)h("` + bodyHeader + `","1");else if(G)ahead(u,"fetch",t,b)}
function ahead(u,k,t,b){G.postMessage("\u0001b"+u.split("#")[0]+" "+k+" "+encodeURIComponent(t||"")+" "+b64(b))}
function lines(s){return String(s).replace(/\r\n|\r|\n/g,"\r\n")}
function esc(s){return lines(s).replace(/\r/g,"%0D").replace(/\n/g,"%0A").replace(/"/g,"%22")}
function multipart(d){var b="----gd"+Math.random().toString(36).slice(2)+Math.random().toString(36).slice(2),p=[];
d.forEach(function(v,k){p.push("--"+b+"\r\nContent-Disposition: form-data; name=\""+esc(k)+"\"");
if(typeof v==="string")p.push("\r\n\r\n"+lines(v)+"\r\n");
else p.push("; filename=\""+esc(v.name)+"\"\r\nContent-Type: "+(v.type||"application/octet-stream")+"\r\n\r\n",v,"\r\n")});
p.push("--"+b+"--\r\n");return[new Blob(p),"multipart/form-data; boundary="+b]}
// The body's bytes, or a Blob of them, and its type; null for what's left as it is.
function parts(b){if(typeof b==="string")return[enc.encode(b).buffer,"text/plain;charset=UTF-8"];
if(b instanceof URLSearchParams)return[enc.encode(String(b)).buffer,"application/x-www-form-urlencoded;charset=UTF-8"];
if(b instanceof FormData)return multipart(b);
if(b instanceof Blob)return[b,b.type];
if(b instanceof ArrayBuffer)return[b,""];
if(ArrayBuffer.isView(b))return[b.buffer.slice(b.byteOffset,b.byteOffset+b.byteLength),""];
if(b&&b.nodeType===9)return[enc.encode(new XMLSerializer().serializeToString(b)).buffer,"application/xml;charset=UTF-8"];
return typeof b==="object"&&w.ReadableStream&&b instanceof ReadableStream?null:[enc.encode(String(b)).buffer,"text/plain;charset=UTF-8"]}
function readNow(b){if(!(b instanceof Blob))return b;var u=URL.createObjectURL(b),x=new XMLHttpRequest();
try{open.call(x,"GET",u,false);x.overrideMimeType("text/plain; charset=x-user-defined");send.call(x);
var t=x.responseText,a=new Uint8Array(t.length);for(var i=0;i<a.length;i++)a[i]=t.charCodeAt(i)&255;return a.buffer}finally{URL.revokeObjectURL(u)}}
w.fetch=function(input,init){var r;try{r=new Request(input,init)}catch(e){return f.apply(w,arguments)}
if(r.method==="GET"||r.method==="HEAD"||!ours(r.url))return f.apply(w,arguments);
return r.arrayBuffer().then(function(b){var h=new Headers(r.headers);if(!(r.signal&&r.signal.aborted))mark(b,function(k,v){h.set(k,v)},r.url,h.get("Content-Type"));
var o={method:r.method,headers:h,mode:r.mode==="navigate"?"same-origin":r.mode,credentials:r.credentials,cache:r.cache,redirect:r.redirect,referrer:r.referrer,integrity:r.integrity,signal:r.signal};
if(!P&&b.byteLength)o.body=b;return f.call(w,r.url,o)})};
X.open=function(m,u,a){this.__gd={m:String(m).toUpperCase(),u:abs(u),a:arguments.length<3||!!a,t:false,n:0};return open.apply(this,arguments)};
X.setRequestHeader=function(k,v){if(this.__gd&&String(k).toLowerCase()==="content-type")this.__gd.t=String(v);return set.apply(this,arguments)};
X.abort=function(){if(this.__gd)this.__gd.n++;return abort.apply(this,arguments)};
X.send=function(body){var x=this,s=x.__gd,p;
if(!s||s.m==="GET"||s.m==="HEAD"||!ours(s.u)||!(p=parts(body==null?new ArrayBuffer(0):body)))return send.apply(x,arguments);
function go(b){if(p[1]&&!s.t)set.call(x,"Content-Type",p[1]);mark(b,function(k,v){set.call(x,k,v)},s.u,s.t||p[1]);send.call(x,P||!b.byteLength?null:b)}
if(!(p[0] instanceof Blob))go(p[0]);else if(!s.a)go(readNow(p[0]));else{var k=s.n;
new Response(p[0]).arrayBuffer().then(function(b){if(x.__gd===s&&s.n===k)go(b)},function(){if(x.__gd===s&&s.n===k)x.dispatchEvent(new ProgressEvent("error"))})}};
if(beacon)N.sendBeacon=function(u,d){var a=abs(u);if(!ours(a))return beacon.apply(N,arguments);
w.fetch(a,{method:"POST",body:d==null?"":d,credentials:"include"}).catch(function(){});return true};
// Forms' bodies are kept by their addresses, for the next request to them.
if((P||G)&&F){var form=function(e,by){var at=function(k,d){return by&&by.hasAttribute("form"+k)?by.getAttribute("form"+k):e.hasAttribute(k)?e.getAttribute(k):d};
if(at("method","get").toLowerCase()!=="post")return;var u=abs(at("action","")||w.location.href).split("#")[0];if(!ours(u))return;
var d;try{d=new FormData(e,by||undefined)}catch(x){d=new FormData(e);if(by&&by.name)d.append(by.name,by.value)}
var t=at("enctype","").toLowerCase(),p;
if(t==="multipart/form-data")p=multipart(d);else{var q=new URLSearchParams(),l="";
d.forEach(function(v,k){v=lines(typeof v==="string"?v:v.name);k=lines(k);q.append(k,v);l+=k+"="+v+"\r\n"});
p=t==="text/plain"?[enc.encode(l).buffer,t]:[enc.encode(String(q)).buffer,"application/x-www-form-urlencoded"]}
var b=readNow(p[0]);if(P)P.putForm(u,p[1],b64(b));else ahead(u,"form",p[1],b)};
w.addEventListener("submit",function(e){if(!e.defaultPrevented)form(e.target,e.submitter)});
F.submit=function(){form(this);return submit.apply(this,arguments)}}
})(window);`
