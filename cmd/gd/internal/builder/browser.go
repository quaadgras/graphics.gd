package builder

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

type Browser struct {
	testing bool
	handler http.Handler
}

func (browser Browser) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	browser.handler.ServeHTTP(w, r)
}

func (browser Browser) Build(args ...string) error {
	if err := os.MkdirAll(filepath.Join(project.ReleasesDirectory, "js", "wasm"), 0755); err != nil {
		return xray.New(err)
	}
	if !project.IncludesGo {
		return nil
	}
	if err := browser.AssertExportTemplate(); err != nil {
		return xray.New(err)
	}
	if err := os.Setenv("GOARCH", "wasm"); err != nil {
		return xray.New(err)
	}
	var flags []string
	args, tags := userTags(optimizeTags(), args)
	if tags != "" {
		flags = append(flags, "-tags="+tags)
	}
	if browser.testing {
		return tooling.Go.Action("test", args, append(flags, "-c", "-o", filepath.Join(project.ReleasesDirectory, "js", "wasm", "library.wasm"))...)
	}
	return tooling.Go.Action("build", packageLast(args, append(flags, "-o", filepath.Join(project.ReleasesDirectory, "js", "wasm", "library.wasm"))...))
}

func (browser Browser) Run(args ...string) error {
	build, engine := SplitRunArgs(args)
	if err := browser.Build(build...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	if err := browser.export(); err != nil {
		return xray.New(err)
	}
	PORT := os.Getenv("PORT")
	if PORT == "" {
		PORT = "8080"
	}
	if project.IncludesGo {
		wasm_exec_path := filepath.Join(project.ReleasesDirectory, "js", "wasm", "wasm_exec.js")
		wasm_exec, err := os.ReadFile(wasm_exec_path)
		if err != nil {
			return xray.New(err)
		}
		var argsQuoted = []string{`"js"`}
		for _, arg := range engine {
			argsQuoted = append(argsQuoted, strconv.Quote(arg))
		}
		wasm_exec = bytes.ReplaceAll(wasm_exec, []byte("this.argv = [\"js\"]"), []byte("this.argv = ["+strings.Join(argsQuoted, ", ")+"]"))
		if err := os.WriteFile(wasm_exec_path, wasm_exec, 0644); err != nil {
			return xray.New(err)
		}
	}
	fmt.Println("gd: serving wasm/js on http://localhost:" + PORT)
	browser.handler = http.FileServer(http.Dir(filepath.Join(project.ReleasesDirectory, "js", "wasm")))
	http.Handle("/", browser)
	return xray.New(http.ListenAndServe(":"+PORT, nil))
}

func (browser Browser) BuildMain(args ...string) error {
	if err := browser.Build(args...); err != nil {
		return xray.New(err)
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	return browser.export()
}

// export the project with the Web preset. The Go program runs beside the
// engine in the browser and connects to it itself, so graphics.gd's
// go.gdextension is left out of the export (which then leaves it out of
// the exported extension_list.cfg too): the engine has nothing to load for it.
func (browser Browser) export() error {
	if project.IncludesGo {
		restore, err := excludeFromExport("Web", project.ExtensionFile(project.GraphicsDirectory))
		if err != nil {
			return xray.New(err)
		}
		defer restore()
	}
	return tooling.Godot.Exec("--headless", "--export-release", "Web")
}

func (browser Browser) Test(args ...string) error {
	browser.testing = true
	converted := []string{}
	for _, arg := range os.Args[2:] {
		switch arg {
		case "-bench", "-benchmem", "-benchtime", "blockprofile",
			"-blockprofilerate", "-count", "-coverprofile", "-cpu",
			"-cpuprofile", "-failfast", "-fullpath", "-fuzz", "-fuzzcachedir",
			"-fuzzminimizetime", "-fuzztime", "-fuzzworker", "-gocoverdir",
			"-list", "-memprofile", "-memprofilerate", "-mutexprofile",
			"-mutexprofilefraction", "-outputdir", "-paniconexit0",
			"-parallel", "-run", "-short", "-shuffle", "-skip", "-testlogfile",
			"-timeout", "-trace", "-v":
			converted = append(converted, "-test."+strings.TrimPrefix(arg, "-"))
		default:
			converted = append(converted, arg)
		}
	}
	return browser.Run(converted...)
}

func (Browser) AssertExportTemplate() error {
	if err := os.MkdirAll(filepath.Join(project.GraphicsDirectory, ".godot", "public"), 0o755); err != nil {
		return xray.New(err)
	}
	path := filepath.Join(project.ReleasesDirectory, "js", "wasm", "wasm_exec.js")
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		return xray.New(err)
	}
	wasm_exec, err := os.Open(filepath.Join(GOROOT, "lib", "wasm", "wasm_exec.js"))
	if err != nil && !os.IsNotExist(err) {
		return xray.New(err)
	}
	err1 := err
	if err != nil {
		wasm_exec, err = os.Open(filepath.Join(GOROOT, "misc", "wasm", "wasm_exec.js"))
		if err != nil {
			return xray.New(errors.Join(err1, err))
		}
	}
	defer wasm_exec.Close()
	out, err := os.Create(path)
	if err != nil {
		return xray.New(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, wasm_exec); err != nil {
		return xray.New(err)
	}
	worker := filepath.Join(project.ReleasesDirectory, "js", "wasm", "gd.serviceworker.js")
	if err := os.WriteFile(worker, []byte(serviceWorker), 0o644); err != nil {
		return xray.New(err)
	}
	template_path := filepath.Join(project.GraphicsDirectory, ".godot", "godot.web.template_release.wasm32.zip")
	return updateDownload("https://release.graphics.gd/godot.web.template_release.wasm32.zip", template_path)
}

// updateDownload has the file at the path be what is at the URL, unless it is
// as new. One that is there already is used as it is if there is no reaching
// the URL: only the first build needs a connection.
func updateDownload(url, path string) error {
	stat, statErr := os.Stat(path)
	failed := func(err error) error {
		if statErr == nil {
			fmt.Fprintf(os.Stderr, "gd: using the %s from before, as there is no checking for a newer one: %v\n", filepath.Base(path), err)
			return nil
		}
		return fmt.Errorf("gd: cannot download %s, which is needed for the web: %w\nCheck the internet connection and run gd again, or put what is at %s in %s yourself", filepath.Base(path), err, url, path)
	}
	resp, err := http.Get(url)
	if err != nil {
		return failed(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return failed(fmt.Errorf("%v (is your gd command out of date?)", resp.Status))
	}
	if statErr == nil {
		modified, err := time.Parse(http.TimeFormat, resp.Header.Get("Last-Modified"))
		if err != nil || !modified.After(stat.ModTime()) {
			return nil
		}
	}
	fmt.Println("gd: downloading latest", url)
	// beside it first, so that there is never half of one.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return xray.New(err)
	}
	part, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.part")
	if err != nil {
		return xray.New(err)
	}
	defer os.Remove(part.Name())
	_, err = io.Copy(part, resp.Body)
	if closing := part.Close(); err == nil {
		err = closing
	}
	if err != nil {
		return failed(err)
	}
	return xray.New(os.Rename(part.Name(), path))
}

// serviceWorker is written beside the game's index.html, for
// graphics.gd/nativeui/Browser.Serve: it answers the requests for the
// pages under gd-app/ beside it with the Go program of a window of the
// game, which registers it when Serve is used.
const serviceWorker = `// graphics.gd's service worker (graphics.gd/nativeui/Browser.Serve): the
// requests for pages under gd-app/ beside it are answered by the Go
// program in a window of the game.
const root = new URL("gd-app/", self.registration.scope).href;
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
self.addEventListener("fetch", (e) => {
	if (e.request.url.startsWith(root)) e.respondWith(answer(e.request));
});
// ask sends the request to a window, which answers if its program serves.
function ask(w, request) {
	return new Promise((resolve, reject) => {
		const channel = new MessageChannel();
		channel.port1.onmessage = (e) => (e.data ? resolve(e.data) : reject());
		w.postMessage(request, [channel.port2]);
	});
}
async function answer(request) {
	const method = request.method;
	const body = method === "GET" || method === "HEAD" ? null : await request.arrayBuffer();
	const headers = [];
	request.headers.forEach((value, name) => headers.push([name, value]));
	const asked = { gdServe: true, method, url: request.url, headers, body };
	const windows = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
	let reply;
	try {
		reply = await Promise.any([
			...windows.map((w) => ask(w, asked)),
			new Promise((_, reject) => setTimeout(reject, 60000)),
		]);
	} catch (e) {
		return new Response("no window of the game answered", { status: 504 });
	}
	const out = new Headers(reply.headers);
	// For a game that is cross-origin isolated, as threads need.
	out.set("Cross-Origin-Embedder-Policy", "require-corp");
	out.set("Cross-Origin-Resource-Policy", "same-origin");
	const empty = method === "HEAD" || [101, 204, 205, 304].includes(reply.status);
	return new Response(empty ? null : reply.body, { status: reply.status, statusText: reply.statusText || "", headers: out });
}
`
