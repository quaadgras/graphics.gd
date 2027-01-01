//go:build !generate

package gd_test

import (
	"fmt"
	"runtime"
	"testing"

	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/DirAccess"
	"graphics.gd/classdb/Expression"
	"graphics.gd/classdb/FileAccess"
	"graphics.gd/classdb/GDExtensionManager"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/PackedScene"
	"graphics.gd/classdb/Resource"
	"graphics.gd/classdb/ResourceLoader"
	gd "graphics.gd/internal"
	"graphics.gd/internal/threadcheck"
	"graphics.gd/variant/Object"
)

const sceneWithNothing = "[gd_scene format=3]\n\n[node name=\"A\" type=\"Node\"]\n"

// sceneWithScript is a scene whose node has the script at the path.
func sceneWithScript(path string) string {
	return "[gd_scene format=3]\n\n[ext_resource type=\"Script\" path=\"" + path + "\" id=\"1\"]\n\n" +
		"[node name=\"A\" type=\"Node\"]\nscript = ExtResource(\"1\")\n"
}

var scriptFiles int

// scriptFile makes a file that the engine hasn't loaded before.
func scriptFile(t *testing.T, where, ext, data string) string {
	scriptFiles++
	name := fmt.Sprint(where, "neighbour_", scriptFiles, ext)
	file := FileAccess.Open(name, FileAccess.Write)
	if file == FileAccess.Nil {
		t.Fatalf("can't write %s: %v", name, FileAccess.GetOpenError())
	}
	file.StoreBuffer([]byte(data)) // (a string ends at the first zero)
	FileAccess.Advanced(file).Close()
	// A goroutine has the main thread do all of this, but it loads what is in the
	// file by itself, so it has to wait for that.
	if got := FileAccess.GetFileAsBytes(name); string(got) != data {
		t.Errorf("%s has %d bytes, instead of %d", name, len(got), len(data))
	}
	return name
}

// TestNeighboursScripts checks that there is no list once a script was loaded, or
// anything else that may use the processing of a node from elsewhere than Go, and
// that there is one otherwise.
func TestNeighboursScripts(t *testing.T) {
	uses := gd.UsesGDScript
	defer func() { gd.UsesGDScript = uses }()
	defer gd.NodeProcessing.Test(false, 256, 64, 1024)
	find := func(act func()) (found string) {
		runOnMain(t, func(t testing.TB) {
			gd.NodeProcessing.Test(true, 1<<30, 64, 1024)
			act()
			found = gd.NodeProcessing.Search()
		})
		return found
	}
	gd.UsesGDScript = true
	if found := find(func() {}); found != "the GDScript package in the program" {
		t.Errorf("found %q with the GDScript package", found)
	}
	gd.UsesGDScript = false
	if found := find(func() {}); found != "" {
		t.Skipf("the program already has %s", found)
	}
	places := []string{"user://"}
	switch runtime.GOOS {
	case "js", "android", "ios": // there is no writing to the project's files in a browser, or in an app
	default:
		places = append(places, "res://")
	}
	load := func(name string) {
		if ResourceLoader.Load(name, "") == Resource.Nil {
			t.Errorf("%s can't be loaded", name)
		}
	}
	threaded := func(name string) {
		if err := ResourceLoader.LoadThreadedRequest(name, "", false); err != nil {
			t.Error(err)
		}
		if ResourceLoader.LoadThreadedGet(name) == Resource.Nil {
			t.Errorf("%s can't be loaded", name)
		}
	}
	// what is loaded has the script, or may have one if it isn't known in a browser.
	from := func(loaded, script string) string {
		if runtime.GOOS == "js" {
			return "what may be in " + loaded
		}
		return script
	}
	for _, where := range places {
		for name, act := range map[string]func(script, scene, other string) (want string){
			"none of them":               func(script, scene, other string) string { return "" },
			"a script":                   func(script, scene, other string) string { load(script); return from(script, script) },
			"a scene with a script":      func(script, scene, other string) string { load(scene); return from(scene, script) },
			"a scene without one":        func(script, scene, other string) string { load(other); return from(other, "") },
			"a script, from elsewhere":   func(script, scene, other string) string { threaded(script); return from(script, script) },
			"that scene, from elsewhere": func(script, scene, other string) string { threaded(scene); return from(scene, script) },
			"the other, from elsewhere":  func(script, scene, other string) string { threaded(other); return from(other, "") },
			"what isn't there": func(script, scene, other string) string {
				if ResourceLoader.Exists(where+"neighbour_none.tscn", "") {
					t.Error("there is such a scene")
				}
				return ""
			},
		} {
			script := scriptFile(t, where, ".gd", "extends Node\n")
			scene, other := scriptFile(t, where, ".tscn", sceneWithScript(script)), scriptFile(t, where, ".tscn", sceneWithNothing)
			var want string
			if found := find(func() { want = act(script, scene, other) }); found != want {
				t.Errorf("%s, loading %s: found %q, not %q", where, name, found, want)
			}
			for _, file := range []string{script, scene, other} {
				if err := DirAccess.RemoveAbsolute(file); err != nil {
					t.Errorf("%s: %v", file, err)
				}
			}
		}
	}
	for text, want := range map[string]string{
		"1 + offset * 2":             "",
		"set_process(false)":         "the expression set_process(false)",
		"set ('process_mode', 4)":    "the expression set ('process_mode', 4)",
		"get_parent().call(method)":  "the expression get_parent().call(method)",
		"is_processing() and others": "the expression is_processing() and others",
	} {
		if found := find(func() { Expression.New().Parse(text) }); found != want {
			t.Errorf("found %q in the expression %q", found, text)
		}
	}
	for how, act := range map[string]func(){
		"": func() { GDExtensionManager.LoadExtension("user://neighbour_none.gdextension") },
		" by name": func() {
			Object.Call(GDExtensionManager.Advanced(), "load_extension", "user://neighbour_none.gdextension")
		},
	} {
		if found := find(act); found != "another extension being loaded" {
			t.Errorf("found %q as an extension is loaded%s", found, how)
		}
	}
}

// TestNeighboursScriptNames checks that the scripts of a project are found by their
// names in a browser, in any of its folders, and that none are in this one.
func TestNeighboursScriptNames(t *testing.T) {
	if gd.NodeProcessing.Named == nil {
		t.Skip("scripts are heard of as they are loaded")
	}
	if found := gd.NodeProcessing.Named("res://"); found != "" {
		t.Errorf("found %q in the project", found)
	}
	const folder = "user://neighbour_names/deeper"
	if err := DirAccess.MakeDirRecursiveAbsolute(folder); err != nil {
		t.Fatal(err)
	}
	defer DirAccess.RemoveAbsolute("user://neighbour_names")
	defer DirAccess.RemoveAbsolute(folder)
	for ext, is := range map[string]bool{".tscn": false, ".gd.txt": false, ".gd": true, ".gdc": true, ".gd.remap": true, ".GD": true, ".scn.remap": false} {
		name, want := scriptFile(t, folder+"/", ext, "nothing"), ""
		if is {
			want = name
		}
		if found := gd.NodeProcessing.Named("user://neighbour_names"); found != want {
			t.Errorf("found %q with %s", found, name)
		}
		if err := DirAccess.RemoveAbsolute(name); err != nil {
			t.Error(err)
		}
	}
}

// TestNeighboursScriptRuns checks that a script has its way with a node that is
// next to others, as the first thing that it does once it has been loaded.
func TestNeighboursScriptRuns(t *testing.T) {
	if !ClassDB.ClassExists("GDScript") {
		t.Skip("the engine has no GDScript")
	}
	add := func(above Node.Instance, scene Resource.Instance) {
		above.AddChild(Object.To[PackedScene.Instance](scene).Instantiate())
	}
	for how, act := range map[string]func(above Node.Instance, name string){
		"loaded": func(above Node.Instance, name string) { add(above, ResourceLoader.Load(name, "")) },
		"loaded by another thread": func(above Node.Instance, name string) {
			ResourceLoader.LoadThreadedRequest(name, "", true)
			add(above, ResourceLoader.LoadThreadedGet(name))
		},
		"loaded by a goroutine": func(above Node.Instance, name string) {
			go func() { add(above, ResourceLoader.Load(name, "")) }()
		},
		"loaded by a goroutine for this one": func(above Node.Instance, name string) {
			if runtime.GOARCH == "wasm" { // there is one thread, for it to load with
				add(above, ResourceLoader.Load(name, ""))
				return
			}
			loaded := make(chan Resource.Instance)
			go func() { loaded <- ResourceLoader.Load(name, "") }()
			add(above, <-loaded)
		},
	} {
		for _, allowed := range []bool{true, false} {
			script := scriptFile(t, "user://", ".gd", "extends Node\nfunc _ready(): get_node('../stop').set_process(false)\n")
			scene := scriptFile(t, "user://", ".tscn", sceneWithScript(script))
			counts := neighbourThreads(t, allowed, func(above Node.Instance, nodes map[string]*NeighbourCount) {
				nodes["stop"].AsNode().SetName("stop")
				act(above, scene)
			}, "stop")
			DirAccess.RemoveAbsolute(scene)
			DirAccess.RemoveAbsolute(script)
			if counts["stop"] != 0 || counts["other"] != 20 {
				t.Errorf("%s, with a list: %v: processed %d times after a script stopped it, another %d times", how, allowed, counts["stop"], counts["other"])
			}
		}
	}
}

// TestGoroutineLoads checks that the thread of a goroutine isn't taken to be one of
// the engine's after that has called Go on it, to ask about a file that the goroutine
// loads: what it does to nodes has to be done by the main thread.
func TestGoroutineLoads(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Skip("there is one thread")
	}
	path := scriptFile(t, "user://", ".tscn", sceneWithNothing)
	defer DirAccess.RemoveAbsolute(path)
	done := make(chan string)
	go func() {
		runtime.LockOSThread() // for as long as the goroutine is there
		before := threadcheck.Engine()
		ResourceLoader.Load(path, "")
		done <- fmt.Sprint(before, threadcheck.Engine())
	}()
	if got := <-done; got != "false false" {
		t.Errorf("the thread of a goroutine is one of the engine's before and after it loads something: %s", got)
	}
}
