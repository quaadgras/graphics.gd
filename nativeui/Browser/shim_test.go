package Browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestShimCalls runs the page's side of bound functions in node, against
// a stand-in for a window, when node is installed.
func TestShimCalls(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node isn't installed")
	}
	script := `
var sent = [];
global.window = {document: {}, top: null, addEventListener() {}};
window.top = window;
global.MessageEvent = function(t, o) { this.data = o.data };
var install = function(window) {` + shim("function(s){sent.push(s)}", true, pageSetup{names: []string{"app.Save", "app.Score"}}) + `};
install(window);
var gd = window.gd, out = [];
function frame(i) { return JSON.parse(sent[i].slice(2)) }
(async function() {
	if (typeof window.app.Save !== "function" || typeof window.app.Score !== "function" || gd.app) throw "not defined";
	var save = window.app.Save("ada", 42), score = window.app.Score();
	var a = frame(0), b = frame(1);
	if (sent[0].slice(0, 2) !== "\u0001c" || a.n !== "app.Save" || JSON.stringify(a.a) !== '["ada",42]') throw "bad frame " + sent[0];
	gd._settle("other session", a.i, true, 1); // ignored
	gd._settle(a.s, a.i, true, {ok: 1});
	gd._settle(b.s, b.i, false, "no score");
	out.push(JSON.stringify(await save));
	try { await score } catch (e) { out.push(e instanceof Error ? e.message : "not an Error") }
	gd._define(["app.Later", "other.Later"]);
	window.app.Later();
	if (typeof window.app.Save !== "function" || typeof window.other.Later !== "function") throw "namespace lost";
	out.push(frame(2).n);
	gd.postMessage("\u0001x");
	out.push(JSON.stringify(sent[3]));
	console.log(out.join("|"));
})().catch(function(e) { console.log("FAIL " + e); });
`
	file := filepath.Join(t.TempDir(), "shim.js")
	if err := os.WriteFile(file, []byte(script), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(node, file).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	want := `{"ok":1}|no score|app.Later|"\u0001\u0001x"`
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}
