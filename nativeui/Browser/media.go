package Browser

import (
	"html"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// WebKitGTK played no video or audio from a scheme of the program's own,
// Serve's among them, until mediaFixed: GStreamer, which plays it, was only
// let have http, https and blob addresses. There, and only there, the pages
// get mediaScript, which has them play what they fetch from Serve as a
// Blob. All of this file, and what calls it, can go once no WebKitGTK that
// old is worth supporting.
//
// The fix is in 2.54.5, and in the development series from 2.55.2, as
// 2.55.1 was released before it was made:
// https://webkitgtk.org/2026/12/14/webkitgtk2.54.5-released.html
// https://github.com/WebKit/WebKit/pull/78293
const (
	mediaFixed       = 2_54_05
	mediaFixedDevel  = 2_55_02
	mediaFixedDevels = 2_55_00 // the series that mediaFixedDevel is of
)

// playsServed reports whether that version of WebKitGTK plays media from
// Serve by itself.
func playsServed(major, minor, micro int) bool {
	version := major*1_00_00 + minor*1_00 + micro
	if version >= mediaFixedDevels {
		return version >= mediaFixedDevel
	}
	return version >= mediaFixed
}

// mediaFetchScript fetches what mediaScript asks for, and answers with a
// Blob, or null. It runs in a world of its own, which the page's policy on
// what its scripts may connect to isn't for: what the page's elements play
// isn't either. Its port comes in a message that the page doesn't see.
// The Blob has no type, as a page's own src has none that WebKit looks at.
const mediaFetchScript = `(function(w){w.addEventListener("message",function first(e){
if(e.data!=="gd-media"||e.source!==w||!e.ports[0])return;
e.stopImmediatePropagation();w.removeEventListener("message",first,true);var port=e.ports[0];
port.onmessage=function(m){var id=m.data[0];
fetch(m.data[1]).then(function(r){if(!r.ok)throw 0;return r.blob()}).then(function(b){port.postMessage([id,b.slice(0,b.size)])})
.catch(function(){port.postMessage([id,null])})}},true)})(window);`

// mediaScript is run before the page's own scripts, in every frame. An
// element whose media is Serve's is given an empty MediaSource as its
// srcObject, before WebKit looks at its src or sources: it's loading, and
// can be told to play. Once the media is fetched, its Blob takes the
// MediaSource's place. WebKit frees the Blob with the element, or as it
// loads something else. The page sees neither: srcObject stays null,
// currentSrc is the address, and the events of the second load that the
// page has had from the first are kept from it. What can't be fetched is
// left to WebKit, which reports it as it does any media that fails.
//
// An element is found as it's made, as it's put in the page or its src is
// set (which a MutationObserver hears of before WebKit looks at it), and as
// it's told to play or load.
var mediaScript = `(function(w){var M=w.HTMLMediaElement&&w.HTMLMediaElement.prototype;
if(!M||!w.MediaSource||!w.MessageChannel||w.__gdMedia)return;Object.defineProperty(w,"__gdMedia",{value:true});
var origin=` + strconv.Quote(serveURL) + `,own=Object.getOwnPropertyDescriptor,src=own(M,"src").get,object=own(M,"srcObject"),current=own(M,"currentSrc").get,rate=own(M,"playbackRate"),
play=M.play,pause=M.pause,load=M.load,known=new WeakMap(),untried=new Set(),waiting={},n=0,ch=new MessageChannel(),port=ch.port1;
w.postMessage("gd-media","*",[ch.port2]);
port.onmessage=function(m){var f=waiting[m.data[0]];delete waiting[m.data[0]];f(m.data[1])};
function ours(u){return u.slice(0,origin.length)===origin}
// An element's state: "held" by a MediaSource, playing what's "mine", "left" to WebKit, or "off", as its media isn't Serve's.
function of(el){var s=known.get(el);return s&&s.stage!=="off"?s:null}
// What el would load, if that's Serve's: its src, or the first of its sources (after one that failed) that it can play.
function choose(el,after){if(el.hasAttribute("src")){var u=src.call(el);return ours(u)?{u:u}:null}
for(var c=after?after.nextElementSibling:el.firstElementChild;c;c=c.nextElementSibling){
if(c.localName!=="source"||!c.hasAttribute("src")||c.type&&!el.canPlayType(c.type)||c.media&&!w.matchMedia(c.media).matches)continue;
return ours(c.src)?{u:c.src,from:c}:null}
return null}
// Has el load what it should by now, or once more, and returns its state unless it's WebKit's to load.
function take(el,again){var s=of(el),c;
if(!s&&object.get.call(el))return null;
if(s&&!again&&s.stage!=="left"&&!el.hasAttribute("src"))return s; // neither its sources changing nor its src going is a new load
c=choose(el);
if(!c){if(s){var was=s.stage;s.stage="off";if(was!=="left")object.set.call(el,null)}return null}
if(s&&!again&&s.u===c.u)return s.stage==="left"?null:s;
return begin(el,c,again)}
function begin(el,c,again){var s=known.get(el);
if(!s){s={el:el,stage:"off"};known.set(el,s);
["loadstart","abort","emptied","play","waiting","error","loadedmetadata"].forEach(function(t){el.addEventListener(t,function(e){if(e.isTrusted&&s.stage!=="off")heard(s,e)},true)})}
if(s.stage==="off")s.open=current.call(el)!=="";
s.stage="held";s.drop={};s.saw={};s.plays=[];s.paused=false;untried.delete(s);next(s,c);
s.rate=again?el.defaultPlaybackRate:rate.get.call(el);give(s,new MediaSource());want(s);return s}
// Gives el other media, which would put its rate back to the default.
function give(s,o){object.set.call(s.el,o);if(rate.get.call(s.el)!==s.rate)rate.set.call(s.el,s.rate)}
function next(s,c){s.u=c.u;s.from=c.from;s.id=++n;s.asked=false}
function want(s){var el=s.el,id=s.id;if(s.stage!=="held"||s.asked||el.preload==="none"&&!el.autoplay&&el.paused)return;
s.asked=true;waiting[id]=function(b){if(s.id!==id||s.stage!=="held")return;
var f=s.from,c=!b&&f&&choose(el,f);
if(!c)return swap(s,b);
next(s,c);f.dispatchEvent(new Event("error"));want(s)};
port.postMessage([id,s.u.split("#")[0]])}
function swap(s,b){var el=s.el,by={},plays=s.plays,playing=!el.paused,net=el.networkState;
s.drop={abort:net===1||net===2,emptied:net!==0,loadstart:s.saw.loadstart,play:playing&&s.saw.play,waiting:playing&&s.saw.waiting};
s.plays=[];s.sent=plays;if(b){s.stage="mine";untried.add(s)}else s.stage="left";
plays.forEach(function(p){p.by=by});
function settle(k,v){plays.forEach(function(p){if(p.by===by)p[k](v)})}
give(s,b);
if(playing)return void play.call(el).then(function(){settle("ok")},function(e){
if(s.stage!=="mine"||e.name!=="NotSupportedError"||!s.from||!choose(el,s.from))settle("no",e)}); // else the next source may play
settle("no",new DOMException("The operation was aborted.","AbortError"));
if(s.paused)pause.call(el)}
function heard(s,e){var t=e.type,el=s.el,f=s.from,c,m;
if(s.drop[t]){s.drop[t]=false;e.stopImmediatePropagation();return}
s.saw[t]=true;
if(t==="loadstart")s.open=true;
if(t==="emptied"){if(!s.open)e.stopImmediatePropagation();s.open=false}
if(s.stage!=="mine"||t!=="loadedmetadata"&&t!=="error")return;
untried.delete(s);
if(t==="loadedmetadata"){if((m=/[#&]t=(?:npt:)?([\d.]+)/.exec(s.u))&&!el.currentTime)el.currentTime=+m[1];return}
if(!f||el.readyState||!(c=choose(el,f)))return;
e.stopImmediatePropagation();var plays=s.sent,playing=s.saw.play&&!s.paused;plays.forEach(function(p){p.by=null});begin(el,c);s.plays=plays;
f.dispatchEvent(new Event("error"));if(playing)el.play().catch(function(){})}
// Media that the page's policy keeps from being a Blob would wait forever: it's left to WebKit, and fails.
w.document.addEventListener("securitypolicyviolation",function(e){if(e.isTrusted&&e.effectiveDirective==="media-src"&&e.blockedURI.slice(0,4)==="blob"){
var all=Array.from(untried);untried.clear();all.forEach(function(s){if(s.stage==="mine"){s.plays=s.sent;swap(s,null)}})}},true);
function define(k,g,f){Object.defineProperty(M,k,{configurable:true,enumerable:true,get:g,set:f})}
define("currentSrc",function(){var s=of(this);return s&&s.stage!=="left"?s.u:current.call(this)});
define("srcObject",function(){return of(this)?null:object.get.call(this)},function(o){var s=of(this);if(s)s.stage="off";object.set.call(this,o);if(!object.get.call(this))take(this)});
define("playbackRate",rate.get,function(x){var s=of(this);rate.set.call(this,x);if(s)s.rate=+x});
M.play=function(){var s=take(this),el=this,p={},r;if(!s)return play.apply(el,arguments);
s.paused=false;if(s.stage!=="held")return play.call(el);
r=new Promise(function(ok,no){p.ok=ok;p.no=no});s.plays.push(p);
play.call(el).catch(function(e){if(!p.by)p.no(e)});want(s);return r};
M.pause=function(){var s=of(this);if(s)s.paused=true;return pause.apply(this,arguments)};
M.load=function(){if(!take(this,true))load.call(this)};
function one(e){if(e.localName==="source")e=e.parentNode;if(e instanceof w.HTMLMediaElement)take(e)}
var look=new MutationObserver(function(list){list.forEach(function(r){var e=r.target,s;
if(r.type==="attributes"&&r.attributeName!=="src"){if(s=of(e))want(s);return}
one(e);r.addedNodes.forEach(function(e){if(e.nodeType===1){one(e);e.querySelectorAll("video,audio").forEach(one)}})})});
function watch(e){look.observe(e,{childList:true,subtree:true,attributes:true,attributeFilter:["src","preload","autoplay"]});return e}
function made(e){if(e instanceof w.HTMLMediaElement){watch(e);take(e)}return e}
watch(w.document);
["createElement","createElementNS"].forEach(function(k){var f=w.Document.prototype[k];w.Document.prototype[k]=function(){return made(f.apply(this,arguments))}});
w.Audio=new Proxy(w.Audio,{construct:function(t,a,by){return made(Reflect.construct(t,a,by))}});
var shadow=w.Element.prototype.attachShadow;w.Element.prototype.attachShadow=function(){return watch(shadow.apply(this,arguments))};
})(window);`

// allowMedia lets a response of Serve's that is a page play the Blobs of
// mediaScript, where its policy lets it play media of Serve's: a policy
// names blob: apart from the page's own origin. The policy is in the
// response's header, or in a <meta> of the page.
func allowMedia(header http.Header, body []byte) []byte {
	const name = "Content-Security-Policy"
	media, _, _ := mime.ParseMediaType(header.Get("Content-Type"))
	if media != "text/html" && media != "application/xhtml+xml" {
		return body
	}
	for i, policy := range header[name] {
		header[name][i] = allowBlobs(policy)
	}
	if header.Get("Content-Encoding") != "" || header.Get("Content-Range") != "" {
		return body
	}
	changed := metaTag.ReplaceAllFunc(body, func(tag []byte) []byte {
		if !metaPolicy.Match(tag) {
			return tag
		}
		at := metaContent.FindSubmatchIndex(tag)
		if at == nil {
			return tag
		}
		value := tag[at[2]:at[3]] // with its quotes
		policy := html.UnescapeString(string(value[1 : len(value)-1]))
		allowed := allowBlobs(policy)
		if allowed == policy {
			return tag
		}
		return slices.Concat(tag[:at[2]], []byte(`"`+html.EscapeString(allowed)+`"`), tag[at[3]:])
	})
	if len(changed) != len(body) && header.Get("Content-Length") != "" {
		header.Set("Content-Length", strconv.Itoa(len(changed)))
	}
	return changed
}

var (
	metaTag     = regexp.MustCompile(`(?i)<meta\s(?:"[^"]*"|'[^']*'|[^'">])*>`)
	metaPolicy  = regexp.MustCompile(`(?i)\shttp-equiv\s*=\s*["']?content-security-policy["'\s/>]`)
	metaContent = regexp.MustCompile(`(?i)\scontent\s*=\s*("[^"]*"|'[^']*')`)
)

// allowBlobs is the content policy of a page of Serve's, which may play
// Blobs too if it may play what's Serve's.
func allowBlobs(policy string) string {
	policies := strings.Split(policy, ",") // each of which must allow it
	for i, policy := range policies {
		var media, others []string
		directives := strings.Split(policy, ";")
		at := -1
		for j, directive := range directives {
			fields := strings.Fields(directive)
			if len(fields) == 0 {
				continue
			}
			switch name := strings.ToLower(fields[0]); {
			case name == "media-src" && at < 0:
				media, at = fields[1:], j
			case name == "default-src" && others == nil:
				others = fields[1:]
			}
		}
		sources := media
		if at < 0 {
			sources = others
		}
		if !slices.ContainsFunc(sources, allowsServed) || slices.Contains(sources, "blob:") {
			continue
		}
		directive := " media-src " + strings.Join(sources, " ") + " blob:"
		if at < 0 {
			directives = append(directives, directive)
		} else {
			directives[at] = directive
		}
		policies[i] = strings.Join(directives, ";")
	}
	return strings.Join(policies, ",")
}

// allowsServed reports whether a source in a policy of Serve's page is
// Serve's origin, or all or part of it.
func allowsServed(source string) bool {
	root, _ := url.Parse(serveURL)
	source = strings.ToLower(source)
	scheme := root.Scheme + ":"
	return source == "'self'" || source == "*" || source == scheme || source+"/" == serveURL || strings.HasPrefix(source, serveURL)
}
