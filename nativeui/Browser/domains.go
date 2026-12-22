package Browser

import (
	"crypto/rand"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
)

// SetDomains keeps the Browser to the given domains: a link that the user
// clicks to a page of any other opens in their default browser instead. A
// domain is a host name ("example.com"), or any subdomain of one
// ("*.example.com", which example.com itself isn't). Serve's pages always
// stay, so with no domains, only they do.
//
// A link that would open a new window (target=_blank), or window.open,
// loads its page in this Browser if it stays. Without SetDomains, links
// load in the Browser, and new windows open in the default browser.
//
// Only the links clicked count: Load, redirects, forms and scripts go to
// any domain, as signing in on another site needs, and the page's images,
// scripts and frames come from any. So it's a convenience for the user,
// and doesn't keep a page from going elsewhere. Call it before adding the
// Browser to the tree, for the first page's links to follow it from the
// start.
func (b *Instance) SetDomains(domains ...string) {
	b.domains = make([]string, len(domains)) // not nil: they're set
	for i, domain := range domains {
		b.domains[i] = strings.ToLower(strings.TrimSpace(domain))
	}
	if b.view != nil {
		b.view.eval(domainsScript(b.domains, ""), 0)
	}
}

// openFrame is a frame of the page's with the address of a link clicked
// that doesn't stay, after the Browser's key: the page's own scripts can
// send frames too, and mustn't open what the user didn't click.
const openFrame = frameMark + "o"

// pageSetup is what the shim of a Browser's pages starts with.
type pageSetup struct {
	names   []string // bound functions
	domains []string // SetDomains', nil if it wasn't called
	key     string   // openFrame's
	saves   bool     // the page sends its downloads to Go (savesShim)
	prints  bool     // the page has Go print it (printFrame)
}

func (b *Instance) setup() pageSetup {
	if b.key == "" {
		b.key = rand.Text()
	}
	return pageSetup{names: b.names, domains: b.domains, key: b.key}
}

// domainsScript tells a page the domains that stay, and the key if it isn't
// "", which is only for before the page's own scripts could see it.
func domainsScript(domains []string, key string) string {
	list, _ := json.Marshal(domains)
	quoted, _ := json.Marshal(key)
	return "window.gd&&window.gd._domains&&window.gd._domains(" + string(list) + "," + string(quoted) + ")"
}

// clicked is an openFrame's text after its mark.
func (b *Instance) clicked(text string) {
	if address, ok := strings.CutPrefix(text, b.key); ok && b.key != "" && b.domains != nil {
		openOutside(address)
	}
}

// opened is the page opening a new window at address.
func (b *Instance) opened(address string) {
	if b.domains != nil && b.view != nil && stays(address, b.domains) {
		b.view.load(address)
		return
	}
	openOutside(address)
}

// stays reports whether address is a page of Serve's or of the domains,
// as the shim's does.
func stays(address string, domains []string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "gd" || host == "app.localhost" || strings.HasPrefix(address, serveURL) {
		return true
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return slices.ContainsFunc(domains, func(domain string) bool {
		if parent, ok := strings.CutPrefix(domain, "*"); ok && strings.HasPrefix(parent, ".") {
			return len(host) > len(parent) && strings.HasSuffix(host, parent)
		}
		return host == domain
	})
}

// domainsShim is the shim's part for SetDomains: it takes the clicks on
// links that don't stay, unless the page did. It sees them last, at the
// window, or at the link if the page stops them there. On the web, where
// openHere is true, the page's browser is the user's, and opens them.
func domainsShim(openHere bool, page pageSetup) string {
	list, _ := json.Marshal(page.domains)
	quoted, _ := json.Marshal(page.key)
	here := "false"
	if openHere {
		here = "true"
	}
	return `var doms=null,key="",here=` + here + `;
Object.defineProperty(gd,"_domains",{value:function(list,k){doms=list;if(k&&!key)key=k}});
function stays(u){var h=u.hostname;if(!/^https?:$/.test(u.protocol)||h==="app.localhost"||(here&&u.origin===w.location.origin))return true;
return doms.some(function(p){return p.slice(0,2)==="*."?h.length>=p.length&&h.slice(1-p.length)===p.slice(1):h===p})}
function linkOf(e){var path=e.composedPath?e.composedPath():[];
for(var i=0;i<path.length;i++){var a=path[i];if((a.tagName==="A"||a.tagName==="AREA")&&a.href)return a}return null}
function clicked(e){if(!doms||e.defaultPrevented||e.gdSeen||e.button)return;
if(!e.isTrusted&&!(w.navigator.userActivation&&w.navigator.userActivation.isActive))return;
var a=linkOf(e);if(!a||a.hasAttribute("download"))return;
var t=(a.target||"").toLowerCase(),u;if(["","_self","_top","_parent","_blank"].indexOf(t)<0)return;
try{u=new URL(a.href)}catch(x){return}
if(stays(u)){if(t!=="_blank"||!/^(https?|gd):$/.test(u.protocol))return;
e.gdSeen=true;e.preventDefault();w.location.href=u.href;return}
if(t!=="_blank"&&u.hash&&u.href.split("#")[0]===w.location.href.split("#")[0])return;
e.gdSeen=true;e.preventDefault();
if(here)w.open(u.href,"_blank","noopener");else toGo("\u0001o"+key+u.href)}
w.addEventListener("click",function(e){var a=doms&&linkOf(e);
if(a)a.addEventListener("click",function(e){if(e.cancelBubble)clicked(e)},{once:true})},true);
w.addEventListener("click",clicked);
gd._domains(` + string(list) + `,` + string(quoted) + `);
`
}
