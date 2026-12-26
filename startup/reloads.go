//go:build reloads && !wasip1

package startup

// The reloads host: built with -tags reloads, this process owns the
// engine natively but registers no classes of its own — the project is
// also compiled to GOOS=wasip1 wasm and instantiated as a "guest" module
// (see startup_reloads_wasip1.go) that performs every registration
// through the generated "gd" bridge (reloads_wazero.go). When the
// project's source changes, the host rebuilds the guest, asks the
// running one to exit its yield loop, unregisters the classes the old
// module registered and instantiates the new build — while the engine
// (and the editor) keeps running, so new classes become available
// without a restart.
//
// Threading model: the guest's _start runs inside InstantiateModule here,
// on the engine main thread; each engine iteration runs inside the
// guest's yield host-call; engine callbacks forward into the guest as
// nested calls, from whichever thread the engine makes them on. Only one
// thread runs guest code at a time (see reloadsGuestState), and the host's
// own bookkeeping of classes, instances, callables and method tokens is
// guarded by reloadsStateMu. The watcher goroutine touches nothing but
// atomics and the build cache.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	"graphics.gd/classdb/BaseButton"
	"graphics.gd/classdb/Control"
	"graphics.gd/classdb/EditorInterface"
	EngineClass "graphics.gd/classdb/Engine"
	"graphics.gd/classdb/Label"
	"graphics.gd/classdb/PanelContainer"
	"graphics.gd/classdb/ProgressBar"
	"graphics.gd/classdb/Shortcut"
	"graphics.gd/classdb/Startup"
	"graphics.gd/classdb/VBoxContainer"
	gd "graphics.gd/internal"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/Vector2"
)

// reloadsGuestPages is the most memory a guest can have, in 64KiB pages: 2GiB.
const reloadsGuestPages = 32768

var reloadsExitCode atomic.Uint32 // reloadsKeepRunning/reloadsShutdown/reloadsSwap

const (
	reloadsKeepRunning = 0
	reloadsShutdown    = 1
	reloadsSwap        = 2
)

var reloadsCompiled atomic.Pointer[wazero.CompiledModule]

// reloadsRunning is the build that has a module, which is closed after it: any
// other is closed as soon as there is a newer one. Each has 100MB of code.
var (
	reloadsBuildsMu sync.Mutex
	reloadsRunning  *wazero.CompiledModule
)

// reloadsBuilt has the next module made of the build.
func reloadsBuilt(build *wazero.CompiledModule) {
	reloadsBuildsMu.Lock()
	defer reloadsBuildsMu.Unlock()
	if old := reloadsCompiled.Swap(build); old != nil && old != reloadsRunning {
		(*old).Close(reloadsCtx)
	}
}

// reloadsTakeBuild returns the build to make a module of.
func reloadsTakeBuild() *wazero.CompiledModule {
	reloadsBuildsMu.Lock()
	defer reloadsBuildsMu.Unlock()
	reloadsRunning = reloadsCompiled.Load()
	return reloadsRunning
}

// reloadsLeaveBuild follows the end of the module that the build had. One
// that is dead is not to have another.
func reloadsLeaveBuild(build *wazero.CompiledModule, dead bool) {
	reloadsBuildsMu.Lock()
	defer reloadsBuildsMu.Unlock()
	reloadsRunning = nil
	if dead {
		reloadsCompiled.CompareAndSwap(build, nil) // unless there is a newer one.
	}
	if reloadsCompiled.Load() != build {
		(*build).Close(reloadsCtx)
	}
}

var (
	// reloadsStateMu guards reloadsClasses and the session bookkeeping
	// below (reloadsEngineClasses through reloadsListPushes): the guest
	// adds to it from its host calls while engine callbacks consult it,
	// and those can come from any thread. It is only ever held around the
	// bookkeeping itself, never across a call into the engine or the
	// guest, which may come back here on the same thread.
	reloadsStateMu sync.Mutex
	reloadsClasses []string
)

var reloadsInitLevels []gdunsafe.InitializationLevel

var reloadsNeedsStart bool

var reloadsRuntime wazero.Runtime

var reloadsAdoptFn, reloadsAdoptedFn api.Function

// reloadsCShared is true when the extension was loaded into a godot
// process (c-shared): the engine drives the main loop and the guest
// session runs inside the main coroutine (see call_main_in_steps in
// startup_cgo.go), parking via pause_main between events instead of
// driving engine iterations from the yield import.
var reloadsCShared bool

var reloadsParked atomic.Bool

var reloadsAwaitingBuild atomic.Bool

// reloadsWantsFrame is set while the guest waits for the next frame, and not
// for the next event (see reloadsHostFrame). It is the main thread's.
var reloadsWantsFrame bool

// reloadsFirstFrame records that the engine has reached its first frame:
// the main loop exists, so the scene tree is there for the project to use.
var reloadsFirstFrame bool

// reloadsPark yields control from the main coroutine back to the
// engine; the reloads frame chain resumes it when there is something
// for the guest session to do (swap, shutdown, or a fresh build).
func reloadsPark() {
	if pause_main == nil {
		panic("graphics.gd: the reloads host requires the main coroutine (gd test builds must not use -tags reloads)")
	}
	reloadsParked.Store(true)
	pause_main(false)
	reloadsParked.Store(false)
}

// reloadsWakeWanted reports whether a parked guest session has
// something to do.
func reloadsWakeWanted() bool {
	if reloadsExitCode.Load() != reloadsKeepRunning || reloadsGuestDead.Load() {
		return true
	}
	return reloadsWantsFrame || reloadsAwaitingBuild.Load() && reloadsCompiled.Load() != nil
}

func init() {
	reloadsSession = reloadsRun
	reloadsLeaveMain = func() {
		if reloadsCShared {
			panic(mainIsOver{})
		}
		os.Exit(0)
	}
}

// reloadsBase gives the reloads host access to the engine handle shared
// by the library startup variants (shared and static): any startup value
// embedding engineAsLibrary picks this method up. The GDExtension
// (.so-inside-godot) startup mode does not, and is not supported as a
// reloads host.
func (e *engineAsLibrary) reloadsBase() *engineAsLibrary { return e }

func reloadsEngine() *engineAsLibrary {
	base, ok := startup.(interface{ reloadsBase() *engineAsLibrary })
	if !ok {
		panic("graphics.gd: the reloads host requires the engine-as-library startup mode (run the built binary directly, not as a GDExtension)")
	}
	return base.reloadsBase()
}

// reloadsProjectDir locates the Go module being reloaded: the host is
// conventionally started from the project's graphics/ directory (the
// Godot project), with the Go module in its parent.
func reloadsProjectDir() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	if filepath.Base(wd) == "graphics" {
		return filepath.Dir(wd)
	}
	return wd
}

// reloadsGuestFS is the filesystem the guest sees. The guest runs the
// project's own code, which reaches files the way the native build does:
// through engine paths that ProjectSettings.GlobalizePath turns into
// absolute host paths (a ResourceFormatLoader opening its file with the
// os package, say), and through paths relative to the working directory.
// The host's root is therefore mounted as the guest's root — this is the
// developer's own project in a development session — and reports true,
// so the caller also hands the guest the host's working directory.
// Windows has no single root to mount: the project directory stays the
// guest's root there, as before, and the volume it is on is mounted under
// its name (/C:), which is where the guest, for which C:/Users is a path
// relative to its root, looks for an absolute path of the host's.
func reloadsGuestFS() (wazero.FSConfig, bool) {
	if runtime.GOOS == "windows" {
		dir := reloadsProjectDir()
		config := wazero.NewFSConfig().WithDirMount(dir, "/")
		if abs, err := filepath.Abs(dir); err == nil {
			if volume := filepath.VolumeName(abs); len(volume) == 2 {
				config = config.WithDirMount(volume+`\`, "/"+volume)
			}
		}
		return config, false
	}
	return wazero.NewFSConfig().WithDirMount("/", "/"), true
}

func reloadsBuildGuest() (err error) {
	reloadsBuilding.Lock()
	defer reloadsBuilding.Unlock()
	dir := reloadsProjectDir()
	stamp := reloadsSourceStamp(dir)
	defer func() {
		reloadsBuiltStamp.Store(stamp)
		reloadsBuiltOK.Store(err == nil)
	}()
	out := filepath.Join(dir, "graphics", "library.wasm")
	if _, err := os.Stat(filepath.Join(dir, "project.godot")); err == nil {
		// the Go module is the Godot project: there is no graphics directory.
		out = filepath.Join(dir, ".godot", "library.wasm")
		os.MkdirAll(filepath.Dir(out), 0o755)
	}
	var failure bytes.Buffer
	cmd := reloadsGo(dir, "build", "-tags="+reloadsGuestTags(), "-o", out, ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = io.MultiWriter(os.Stderr, &failure)
	err = cmd.Run()
	go reloadsListExports(dir, out)
	if err != nil {
		// what the compiler said is shown in the editor too, by the engine's
		// main thread (see reloadsReportBuild).
		report := "Go build failed:\n" + strings.TrimSpace(failure.String())
		reloadsBuildFailure.Store(&report)
		return err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	// most of the time a reload takes, on one core.
	workers := min(runtime.GOMAXPROCS(0), 8)
	compiled, err := reloadsRuntime.CompileModule(experimental.WithCompilationWorkers(reloadsCtx, workers), data)
	if err != nil {
		return err
	}
	if dir := reloadsCacheDir(); dir != "" {
		reloadsTrimCache(dir, reloadsCacheKeeps)
	}
	reloadsBuilt(&compiled)
	return nil
}

// reloadsListExports writes, beside the guest, where the compiler left what
// each package of the project exports (a line for each: its import path, =,
// and the file), as the build that was just run left them: the Go script
// language reads the types of what a script imports from them, to tell the
// editor about the script as it is written (see internal/golang). It is
// written after a build that failed too, for what did build.
func reloadsListExports(dir, out string) {
	reloadsListing.Lock()
	defer reloadsListing.Unlock()
	cmd := reloadsGo(dir, "list", "-tags="+reloadsGuestTags(), "-e", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}}={{.Export}}{{end}}", ".")
	list, _ := cmd.Output()
	if len(list) == 0 {
		return
	}
	if err := os.WriteFile(out+".exports.tmp", list, 0o644); err == nil {
		os.Rename(out+".exports.tmp", out+".exports")
	}
}

var reloadsListing sync.Mutex

// reloadsGo returns a go command that builds the guest of the project in
// dir, to be run. It is run by gd (gd go ...), which has go build with what
// is not stored in the project (the registration of its scripts, which may
// be new, or gone) and with gd's compiler, when there is a gd to run it:
// the one that started this process, or else the one that is installed, as
// an editor that was started by itself (the extension loaded into it) has
// nothing of gd in its environment, and may not have go in its PATH either.
func reloadsGo(dir string, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if gd := reloadsInstalled("GD_COMMAND", "bin", "gd"); gd != "" {
		cmd = exec.Command(gd, append([]string{"go"}, args...)...)
	} else {
		cmd = exec.Command(reloadsInstalled("", filepath.Join("go", "bin"), "go"), args...)
	}
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	cmd.Dir = dir
	return cmd
}

// reloadsInstalled returns the path of a command: what the environment
// variable says, if it is set, or else the command as it is installed in a
// directory of GDPATH (~/gd unless the environment says otherwise), or in
// the PATH. With neither it is the name, for a variable that has none, and
// nothing for one that does.
func reloadsInstalled(variable, directory, name string) string {
	if variable != "" {
		if set := os.Getenv(variable); set != "" {
			return set
		}
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	gdpath := os.Getenv("GDPATH")
	if home, err := os.UserHomeDir(); gdpath == "" && err == nil {
		gdpath = filepath.Join(home, "gd")
	}
	if installed := filepath.Join(gdpath, directory, name); gdpath != "" {
		if info, err := os.Stat(installed); err == nil && !info.IsDir() {
			return installed
		}
	}
	if found, err := exec.LookPath(name); err == nil {
		return found
	}
	if variable != "" {
		return ""
	}
	return name
}

// reloadsGuestTags returns the build tags of the guest: those that GOFLAGS
// has, which the flag would otherwise replace, and editor, as the guest is
// what the editor runs of the project (the tag is for what a project has
// for the editor alone, like what graphics.gd tells the editor of a Go
// script as it is written, which an exported project does not carry).
func reloadsGuestTags() string {
	tags := "editor"
	for _, flag := range strings.Fields(os.Getenv("GOFLAGS")) {
		if given, ok := strings.CutPrefix(strings.TrimPrefix(flag, "-"), "-tags="); ok && given != "" {
			tags = given + "," + tags
		}
	}
	return tags
}

// What the last build of the guest was of (see reloadsSourceStamp) and
// whether it succeeded: one build runs at a time, for the watcher or for
// the editor when it is about to run the project (see reloadsHostBuild).
var (
	reloadsBuilding     sync.Mutex
	reloadsBuiltStamp   atomic.Uint64
	reloadsBuiltOK      atomic.Bool
	reloadsBuildFailure atomic.Pointer[string] // what is yet to be shown of a failed build
)

// reloadsReportBuild has the engine show what the compiler said of a build
// that failed, where the engine shows its errors (the editor's output). It
// is called on the engine's main thread.
func reloadsReportBuild() {
	if failure := reloadsBuildFailure.Swap(nil); failure != nil && gd.Linked {
		EngineClass.Raise(errors.New(*failure))
	}
}

// reloadsHostBuild is called by the guest when the editor is about to run
// the project: the guest is built now if the source has changed since it
// was last built, and whether the project builds is reported, so that a
// project that does not is not run as it was.
//
// A project that the editor runs with a library of its own (see
// reloadsRunsNatively) is not run either while that library is behind the
// source, when it is known how the editor was asked to run it (see
// reloadsRunButtons): the library is built in the background, with the
// editor still answering, and the editor is asked again when it is built
// (see reloadsRunLater). The engine reports the run that was put off as a
// build callback that failed, which is all it knows of it.
func reloadsHostBuild(_ context.Context, _ api.Module, stack []uint64) {
	how := reloadsRunNot
	if reloadsRunAsked.frame == EngineClass.GetProcessFrames() {
		how = reloadsRunAsked.how
	}
	if reloadsSourceStamp(reloadsProjectDir()) != reloadsBuiltStamp.Load() {
		fmt.Fprintln(os.Stderr, "graphics.gd: source change detected, rebuilding...")
		if err := reloadsBuildGuest(); err == nil {
			reloadsExitCode.CompareAndSwap(reloadsKeepRunning, reloadsSwap)
		}
	}
	ok := reloadsBuiltOK.Load()
	if ok && reloadsRunsNatively() {
		if how != reloadsRunNot && reloadsRunStale() {
			if reloadsRunWanted.Swap(how) == reloadsRunNot {
				reloadsRunResult.Store(reloadsRunBuilding)
				go func() {
					result := reloadsRunBuilt
					if reloadsBuildRun(true) != nil {
						result = reloadsRunFailed
					}
					reloadsRunResult.Store(result)
				}()
			}
			ok = false
		} else {
			ok = reloadsBuildRun(true) == nil
		}
	}
	reloadsReportBuild()
	stack[0] = 0
	if ok {
		stack[0] = 1
	}
}

// How the editor was asked to run the project, and what became of the
// library that is built for it to run.
const (
	reloadsRunNot uint32 = iota
	reloadsRunMain
	reloadsRunCurrent
)
const (
	reloadsRunBuilding uint32 = iota
	reloadsRunBuilt
	reloadsRunFailed
)

var (
	// reloadsRunAsked is the button of the editor that was last pressed to
	// run the project, and the frame it was pressed in: the editor asks
	// for a build in the same frame. They are the main thread's.
	reloadsRunAsked struct {
		how   uint32
		frame int
	}
	reloadsRunHooked bool             // reloadsRunButtons has found the buttons.
	reloadsRunNotice Control.Instance // shown while the library is built.

	reloadsRunWanted atomic.Uint32 // how to run the project once its library is built.
	reloadsRunResult atomic.Uint32
)

// reloadsRunButtons has the editor's buttons that run the project say that
// they were pressed, before the editor acts on it (a button that toggles
// says so first): how the project is to be run is not something the editor
// tells a build, so it is only known for these, which are named after
// their shortcuts. Any other way of running the project (another plugin, a
// scene that is picked) waits for its build.
func reloadsRunButtons() {
	reloadsRunHooked = true
	for _, bar := range EditorInterface.GetBaseControl().AsNode().MoreArgs().FindChildren("*", "EditorRunBar", true, false) {
		for _, node := range bar.MoreArgs().FindChildren("*", "BaseButton", true, false) {
			button, ok := Object.As[BaseButton.Instance](node)
			if !ok || button.Shortcut() == Shortcut.Nil {
				continue
			}
			var how uint32
			switch button.Shortcut().AsResource().ResourceName() {
			case "Run Project":
				how = reloadsRunMain
			case "Run Current Scene":
				how = reloadsRunCurrent
			default:
				continue
			}
			button.OnToggled(func(bool) {
				reloadsRunAsked.how, reloadsRunAsked.frame = how, EngineClass.GetProcessFrames()
			})
		}
	}
}

// reloadsRunLater is called every frame of an editor: it shows that the
// project is being built to run, while it is, and has the editor run the
// project when it is built, the way it was asked to.
func reloadsRunLater() {
	if !reloadsRunHooked {
		reloadsRunButtons()
	}
	how := reloadsRunWanted.Load()
	if how == reloadsRunNot {
		return
	}
	if reloadsRunNotice == Control.Nil {
		bar := ProgressBar.New()
		bar.SetIndeterminate(true).SetShowPercentage(false)
		bar.AsControl().SetCustomMinimumSize(Vector2.New(320, 0))
		box := VBoxContainer.New()
		box.AsNode().AddChild(Label.New().SetText("Building the Go project: it runs when it is built.").AsNode())
		box.AsNode().AddChild(bar.AsNode())
		panel := PanelContainer.New()
		panel.AsNode().AddChild(box.AsNode())
		reloadsRunNotice = panel.AsControl()
		base := EditorInterface.GetBaseControl()
		base.AsNode().AddChild(panel.AsNode())
		// over the editor, as its popups are.
		reloadsRunNotice.AddThemeStyleboxOverride("panel", base.MoreArgs().GetThemeStylebox("panel", "PopupPanel"))
		reloadsRunNotice.MoreArgs().SetAnchorsAndOffsetsPreset(Control.PresetCenterTop, Control.PresetModeMinsize, 48)
	}
	result := reloadsRunResult.Load()
	if result == reloadsRunBuilding {
		return
	}
	reloadsRunNotice.AsNode().QueueFree()
	reloadsRunNotice = Control.Nil
	reloadsRunWanted.Store(reloadsRunNot)
	reloadsReportBuild()
	if result == reloadsRunBuilt {
		switch how {
		case reloadsRunMain:
			EditorInterface.PlayMainScene()
		case reloadsRunCurrent:
			EditorInterface.PlayCurrentScene()
		}
	}
}

// reloadsRunsNatively reports whether the editor runs the project with a
// library other than this one, which the project's go.gdextension says: an
// entry that the editor alone matches (editor_hint) is this library's, and
// the project as it runs has another (see gd's project.editorLibraries),
// which is the project built for this machine, as it is when exported.
func reloadsRunsNatively() bool {
	dir := reloadsProjectDir()
	if _, err := os.Stat(filepath.Join(dir, "project.godot")); err != nil {
		dir = filepath.Join(dir, "graphics")
	}
	data, err := os.ReadFile(filepath.Join(dir, "go.gdextension"))
	if err != nil {
		data, err = os.ReadFile(filepath.Join(dir, "library.gdextension"))
	}
	if err != nil {
		return false
	}
	platform := map[string]string{"darwin": "macos"}[runtime.GOOS]
	if platform == "" {
		platform = runtime.GOOS
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if strings.HasPrefix(strings.TrimSpace(key), platform+".") && strings.Contains(key, ".editor_hint") {
			return true
		}
	}
	return false
}

// reloadsRunLock is held while the project's library for running is
// built: by the editor's main thread, which is about to run it, or in the
// background, after the source changed. It guards reloadsRunBuilt, the
// stamp of the source (see reloadsSourceStamp) that the library was last
// built from by this editor.
var (
	reloadsRunLock    sync.Mutex
	reloadsRunStamp   atomic.Uint64
	reloadsRunStamped atomic.Bool
)

// reloadsRunStale reports whether the library that the editor runs the
// project with is yet to be built from the source as it is.
func reloadsRunStale() bool {
	dir := reloadsProjectDir()
	godot := dir
	if _, err := os.Stat(filepath.Join(dir, "project.godot")); err != nil {
		godot = filepath.Join(dir, "graphics")
	}
	if reloadsRunStamped.Load() && reloadsRunStamp.Load() == reloadsSourceStamp(dir) {
		if libraries, _ := filepath.Glob(filepath.Join(godot, "*.editor.*")); len(libraries) > 0 {
			return false
		}
	}
	return true
}

// reloadsBuildRun has gd build the project as the library that the editor
// runs it with, unless this editor built it from the source as it is: the
// library is built in the background as the editor starts and each time
// the source changes (see reloadsWatch), so an editor that is about to run
// the project, and waits here, usually has nothing to wait for. A build in
// the background that fails says so to the terminal alone: what is wrong
// with the source is reported already, by the build of what the editor
// reloads, and anything else (the library of a project that is running
// cannot be written on Windows) is reported when the editor next runs the
// project.
func reloadsBuildRun(report bool) error {
	reloadsRunLock.Lock()
	defer reloadsRunLock.Unlock()
	dir := reloadsProjectDir()
	stamp := reloadsSourceStamp(dir)
	if !reloadsRunStale() {
		return nil
	}
	gd := reloadsInstalled("GD_COMMAND", "bin", "gd")
	if gd == "" {
		return nil // no gd: the project runs with what there is.
	}
	fmt.Fprintln(os.Stderr, "graphics.gd: building the project to run...")
	var failure bytes.Buffer
	cmd := exec.Command(gd)
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(env string) bool {
		return strings.HasPrefix(env, "GOOS=") || strings.HasPrefix(env, "GOARCH=") || strings.HasPrefix(env, "RUNNING_INSIDE_GODOT=")
	}), "RUNNING_INSIDE_GODOT=play")
	cmd.Stdout = os.Stdout
	cmd.Stderr = io.MultiWriter(os.Stderr, &failure)
	if err := cmd.Run(); err != nil {
		if report {
			text := "Go build failed:\n" + strings.TrimSpace(failure.String())
			reloadsBuildFailure.Store(&text)
		}
		return err
	}
	// built from the source as it was when the build began: a change since
	// is another build.
	reloadsRunStamp.Store(stamp)
	reloadsRunStamped.Store(true)
	return nil
}

// reloadsSourceStamp hashes the name, size and mtime of every .go file
// (plus go.mod/go.sum) under the project directory.
func reloadsSourceStamp(dir string) uint64 {
	sum := fnv.New64a()
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != dir && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		// what is generated from the assets changes with them, as they are
		// saved: it is built with the next change to the code.
		if strings.HasSuffix(path, ".gen.go") {
			return nil
		}
		if !strings.HasSuffix(path, ".go") && d.Name() != "go.mod" && d.Name() != "go.sum" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		fmt.Fprintf(sum, "%s %d %d\n", path, info.Size(), info.ModTime().UnixNano())
		return nil
	})
	return sum.Sum64()
}

func reloadsWatch() {
	dir := reloadsProjectDir()
	// the library that an editor runs the project with is built behind
	// it, now and as the source changes, to be there when it is run.
	runs := func() {
		if reloadsRunsNatively() && gd.Linked && EngineClass.IsEditorHint() {
			go reloadsBuildRun(false)
		}
	}
	started := false
	for {
		time.Sleep(500 * time.Millisecond)
		if reloadsExitCode.Load() == reloadsShutdown {
			return
		}
		if !started && gd.Linked {
			started = true
			runs()
		}
		if reloadsSourceStamp(dir) == reloadsBuiltStamp.Load() {
			continue
		}
		fmt.Fprintln(os.Stderr, "graphics.gd: source change detected, rebuilding...")
		if err := reloadsBuildGuest(); err != nil {
			fmt.Fprintln(os.Stderr, "graphics.gd: reload build failed, keeping the running build:", err)
			continue
		}
		reloadsExitCode.CompareAndSwap(reloadsKeepRunning, reloadsSwap)
		runs()
	}
}

// State that survives module swaps. Godot's unregister_extension_class
// frees method binds with no live-instance protection, so classes are
// never unregistered on a swap: the engine keeps the registration from
// the session that first introduced each class, duplicate registrations
// from later sessions are skipped, and their fresh ExtensionClassIDs
// are remapped so engine callbacks land in the current module. Anything
// referring to per-module state that died with a swapped-out module
// (extension instances, wrapper bindings, callables) is answered
// inertly instead of being forwarded (see reloadsGuardStale).
type reloadsInstanceInfo struct {
	obj   uint64 // engine object the instance is bound to
	class string // engine-registered class name
	epoch uint32 // module epoch that owns the binding
}

type reloadsMethodKey struct {
	class  string
	method string
	hash   uint32
	kind   uint8 // reloadsTokenRegistered / reloadsTokenVirtual
}

const (
	reloadsTokenRegistered = iota
	reloadsTokenVirtual
)

var reloadsEpoch atomic.Uint32 // current module epoch, bumped on swap

var (
	reloadsEngineClasses    = map[string]uint64{}              // name -> id the engine was registered with
	reloadsEngineClassNames = map[uint64]string{}              // reverse of the above
	reloadsClassRemap       = map[uint64]uint64{}              // engine id -> current module's id
	reloadsEngineClassID    uint64                             // last engine id handed out
	reloadsDeduped          = map[string]bool{}                // classes whose re-registration was skipped this session
	reloadsInstances        = map[uint64]reloadsInstanceInfo{} // extension instances by id
	reloadsInstanceOf       = map[uint64]uint64{}              // the id of an object's instance
	reloadsEngineTokens     = map[uint64]reloadsMethodKey{}    // engine token -> the method it stands for
	reloadsEngineTokenOf    = map[reloadsMethodKey]uint64{}    // and back, a method keeps its engine token across modules
	reloadsModuleTokens     = map[reloadsMethodKey]uint64{}    // current module's token for each method (0: it has none)
	reloadsEngineToken      uint64                             // last engine token handed out
	reloadsListPushes       = map[uint64][]reloadsListPush{}   // method-list handle -> pushed methods
)

type reloadsListPush struct {
	name   string
	engine uint64 // token the engine was given
	module uint64 // the module's own
}

// reloadsClassToken resolves the current module's class token for an
// engine-registered class name, if the current module has the class.
// The caller holds reloadsStateMu.
func reloadsClassToken(name string) (uint64, bool) {
	engineID, ok := reloadsEngineClasses[name]
	if !ok {
		return 0, false
	}
	token, ok := reloadsClassRemap[engineID]
	return token, ok
}

// reloadsMarkSessionStale invalidates everything owned by the module
// that just exited: its extension instances become adoption candidates
// (see reloadsAdoptInstances), and callbacks referring to bindings or
// callables it owned are answered inertly from now on. Classes stay
// registered (see reloadsTrackRegistrations).
func reloadsMarkSessionStale() {
	reloadsStateMu.Lock()
	defer reloadsStateMu.Unlock()
	reloadsEpoch.Add(1)
	clear(reloadsDeduped)
	// The next module's registrations map each engine id to its token;
	// classes it no longer has are left unmapped (answered inertly).
	clear(reloadsClassRemap)
	clear(reloadsModuleTokens)
}

// reloadsInstanceLive reports whether the extension instance id belongs
// to the current module.
func reloadsInstanceLive(id uint64) bool {
	reloadsStateMu.Lock()
	info, ok := reloadsInstances[id]
	reloadsStateMu.Unlock()
	return ok && info.epoch == reloadsEpoch.Load()
}

// reloadsAdoptInstances hands engine objects that outlived the previous
// module over to the current one: each surviving instance is re-bound
// to a fresh Go instance of the same class in the new module, so live
// objects keep dispatching into live code, with the properties that the
// engine had set (see reloads_keep.go).
func reloadsAdoptInstances() {
	if reloadsAdoptFn == nil {
		return
	}
	current := reloadsEpoch.Load()
	type pending struct {
		id   uint64
		info reloadsInstanceInfo
	}
	var stale []pending
	reloadsStateMu.Lock()
	for id, info := range reloadsInstances {
		if info.epoch != current {
			stale = append(stale, pending{id, info})
		}
	}
	// Drop every stale entry before adopting: the new module mints its
	// instance ids from 1 again, so an adopted instance's new id can equal
	// the old id of a stale entry still waiting in this loop, and deleting
	// that entry afterwards would untrack the instance just adopted.
	for _, p := range stale {
		delete(reloadsInstances, p.id)
	}
	reloadsStateMu.Unlock()
	var adopted []uint64
	for _, p := range stale {
		reloadsStateMu.Lock()
		token, ok := reloadsClassToken(p.info.class)
		reloadsStateMu.Unlock()
		if !ok {
			continue // class no longer exists; the object stays inert
		}
		stack := []uint64{uint64(token), p.info.obj}
		entry := reloadsGuestEnter()
		err := reloadsAdoptFn.CallWithStack(reloadsCtx, stack)
		reloadsGuestLeave(entry)
		if err != nil {
			fmt.Fprintln(os.Stderr, "graphics.gd: failed to adopt instance of", p.info.class+":", err)
			continue
		}
		if reloadsTrace {
			fmt.Fprintf(os.Stderr, "graphics.gd: handed over %s %x: id %d\n", p.info.class, p.info.obj, stack[0])
		}
		if newID := stack[0]; newID != 0 {
			reloadsStateMu.Lock()
			reloadsInstances[newID] = reloadsInstanceInfo{obj: p.info.obj, class: p.info.class, epoch: current}
			reloadsInstanceOf[p.info.obj] = newID
			reloadsStateMu.Unlock()
			adopted = append(adopted, newID)
		}
	}
	// Only now that there is an instance for each: they can be in the
	// properties of one another, and be the children of one another.
	if reloadsAdoptedFn != nil {
		for _, id := range adopted {
			entry := reloadsGuestEnter()
			err := reloadsAdoptedFn.CallWithStack(reloadsCtx, []uint64{id})
			reloadsGuestLeave(entry)
			if err != nil {
				fmt.Fprintln(os.Stderr, "graphics.gd: failed to hand over the children of an instance:", err)
			}
		}
	}
	reloadsRestoreInstances(adopted)
	if len(stale) > 0 {
		fmt.Fprintln(os.Stderr, "graphics.gd: handed", len(stale), "instances over to the new build")
	}
}

// reloadsEngineTokenFor returns the token the engine is given for a
// method (a method function or virtual call data), recording the current
// module's token for it. The engine caches these from the module that was
// live at the time, and every module mints its own from scratch (ids from
// 1, call data at the same addresses), so the engine only ever sees tokens
// of the host's own, one per method for the life of the process.
func reloadsEngineTokenFor(key reloadsMethodKey, module uint64) uint64 {
	reloadsStateMu.Lock()
	defer reloadsStateMu.Unlock()
	reloadsModuleTokens[key] = module
	if token, ok := reloadsEngineTokenOf[key]; ok {
		return token
	}
	reloadsEngineToken += 2
	reloadsEngineTokens[reloadsEngineToken] = key
	reloadsEngineTokenOf[key] = reloadsEngineToken
	return reloadsEngineToken
}

// reloadsModuleToken translates a token the engine holds into the current
// module's token for the same method, 0 when the module has no such method.
func reloadsModuleToken(token uint64) uint64 {
	reloadsStateMu.Lock()
	key, ok := reloadsEngineTokens[token]
	module, known := reloadsModuleTokens[key]
	engineID, registered := reloadsEngineClasses[key.class]
	reloadsStateMu.Unlock()
	if !ok {
		return 0
	}
	if known {
		return module
	}
	// A virtual the current module has not been asked for yet: ask it,
	// through the class callbacks that record the answer.
	if !registered {
		return 0
	}
	if key.kind == reloadsTokenVirtual {
		name := gdunsafe.UTF8.DecodeName(key.method)
		reloadsExtension{}.ClassVirtual(uintptr(engineID), name, key.hash)
		gdunsafe.Free(name)
	}
	reloadsStateMu.Lock()
	defer reloadsStateMu.Unlock()
	return reloadsModuleTokens[key]
}

// reloadsForwardCallbacks chains the host's own engine/main-loop
// callbacks (which keep the host runtime linked and pumping) with
// forwards into the live guest module.
func reloadsForwardCallbacks() {
	if !reloadsCShared && reloadsEngine().Library != (Startup.Instance{}) {
		// Static startup path: the core/servers initialization levels
		// fired during process initialization, before this chain
		// existed. The scene (and editor) levels fire later, inside
		// startup.Start(), and are recorded (and forwarded) live.
		reloadsInitLevels = []gdunsafe.InitializationLevel{0, 1}
	}
	engineInit := lifecycle.Engine.Init
	lifecycle.Engine.Init = func(level gdunsafe.InitializationLevel) {
		reloadsInitLevels = append(reloadsInitLevels, gdunsafe.InitializationLevel(level))
		engineInit(level)
		// Forward live to the guest: the scene level must reach it only
		// once the engine has its own scene classes registered, which is
		// exactly when this callback fires.
		if g := reloadsGuest.Load(); g != nil {
			reloadsCall(g.on_engine_init, []uint64{uint64(level)})
		}
	}
	engineExit := lifecycle.Engine.Exit
	lifecycle.Engine.Exit = func(level gdunsafe.InitializationLevel) {
		if reloadsCShared && level == 2 && reloadsExitCode.Load() != reloadsShutdown {
			// The engine is shutting down: unwind the guest session (its
			// cleanups need the engine alive) before the host's own exit
			// handling runs.
			reloadsExitCode.Store(reloadsShutdown)
			if reloadsParked.Load() {
				resume_main()
			}
		}
		if !reloadsCShared && level == 2 {
			// Static path: the engine is being destroyed from inside
			// reloads_yield (see reloadsHostYield), so the guest is
			// still live and runs its cleanups here, after the scene
			// tree has been finalized. Earlier, and the engine would
			// call into classes the guest had already unregistered.
			if g := reloadsGuest.Load(); g != nil {
				reloadsCall(g.on_engine_exit, []uint64{uint64(level)})
			}
		}
		engineExit(level)
	}
	firstFrame := lifecycle.MainLoop.FirstFrame
	lifecycle.MainLoop.FirstFrame = func() {
		gd.LinkPlatform() // the platform API classes exist now (see internal.PlatformLinks)
		// The host's own first frame resumes the main coroutine, which
		// is how a guest waiting in reloadsHostReady gets going.
		reloadsFirstFrame = true
		firstFrame()
		if g := reloadsGuest.Load(); g != nil {
			reloadsCall(g.on_first_frame, nil)
		}
	}
	everyFrame := lifecycle.MainLoop.EveryFrame
	lifecycle.MainLoop.EveryFrame = func() {
		everyFrame()
		if g := reloadsGuest.Load(); g != nil {
			reloadsCall(g.on_every_frame, nil)
		}
		if reloadsCShared && reloadsParked.Load() && reloadsWakeWanted() {
			resume_main()
		}
		reloadsReportBuild() // of a build in the background, as the source changed.
		if gd.Linked && EngineClass.IsEditorHint() && reloadsRunsNativelyNow() {
			reloadsRunLater()
		}
	}
	finalFrame := lifecycle.MainLoop.FinalFrame
	lifecycle.MainLoop.FinalFrame = func() {
		finalFrame()
		if g := reloadsGuest.Load(); g != nil {
			reloadsCall(g.on_final_frame, nil)
		}
	}
}

func reloadsInstantiateControl() error {
	_, err := reloadsRuntime.NewHostModuleBuilder("reloads").
		NewFunctionBuilder().WithGoModuleFunction(reloadsOutsideGuest(reloadsHostReady), nil, nil).Export("ready").
		NewFunctionBuilder().WithGoModuleFunction(reloadsOutsideGuest(reloadsHostYield), nil, []api.ValueType{api.ValueTypeI32}).Export("yield").
		NewFunctionBuilder().WithGoModuleFunction(reloadsOutsideGuest(reloadsHostFrame), nil, []api.ValueType{api.ValueTypeI32}).Export("frame").
		NewFunctionBuilder().WithGoModuleFunction(reloadsOutsideGuest(reloadsHostBuild), nil, []api.ValueType{api.ValueTypeI32}).Export("build").
		Instantiate(reloadsCtx)
	return err
}

func reloadsHostReady(_ context.Context, m api.Module, stack []uint64) {
	g := reloadsBindGuest(m)
	reloadsGuest.Store(g)
	// Replay the initialization levels the engine has fired so far, so
	// the guest links itself exactly like a natively-started extension
	// would. On the first static-path session only core/servers have
	// fired; the scene level reaches the guest live, via the Engine.Init
	// chain, when startup.Start() below completes engine setup. On later
	// sessions (and the shared path) all levels replay here and the
	// guest's queued class registrations flush at the scene level.
	for _, level := range reloadsInitLevels {
		reloadsCall(g.on_engine_init, []uint64{uint64(level)})
	}
	reloadsUnwindDeadGuest()
	reloadsAdoptFn = m.ExportedFunction("reloads_adopt")
	reloadsAdoptedFn = m.ExportedFunction("reloads_adopted")
	if reloadsNeedsStart {
		reloadsNeedsStart = false
		// Static startup path: complete engine scene setup now that the
		// first guest has registered its classes (the project's main
		// loop type may be one of them).
		startup.Start()
	}
	// Hand engine objects that survived a module swap over to this
	// module, now that its classes are registered.
	reloadsAdoptInstances()
	if adopt := m.ExportedFunction("reloads_adopt_script"); adopt != nil {
		reloadsScriptAdoptFn = func(script, owner uint64) {
			entry := reloadsGuestEnter()
			err := adopt.CallWithStack(reloadsCtx, []uint64{script, owner})
			reloadsGuestLeave(entry)
			if err != nil {
				fmt.Fprintln(os.Stderr, "graphics.gd: failed to hand over a script instance:", err)
			}
		}
		reloadsAdoptScripts()
	}
	reloadsStateMu.Lock()
	fmt.Fprintln(os.Stderr, "graphics.gd: serving classes:", reloadsClasses)
	reloadsStateMu.Unlock()
	if reloadsCShared && !EngineClass.IsEditorHint() {
		// The guest's startup.LoadingScene is this call, and it promises
		// the project a running engine. Loaded into a godot process, the
		// first session gets here from the scene-level initialization
		// callback, before the main loop exists: wait for the first
		// frame, where a native build resumes its main, or the project's
		// SceneTree.Add finds no tree and drops the node. The editor
		// keeps going: nothing there should end up in its scene tree.
		for !reloadsFirstFrame && !reloadsWakeWanted() {
			reloadsPark()
		}
		reloadsUnwindDeadGuest()
	}
}

// reloadsHostFrame is reloadsHostYield for a guest that does something each
// frame (startup.Rendering): it returns after one, in a godot process too.
//
// Such a game is not reloaded as it runs: what it draws with is of the
// engine's servers, which nothing would free once the module that made it is
// gone, and the engine crashes as it closes with a viewport left.
func reloadsHostFrame(ctx context.Context, m api.Module, stack []uint64) {
	keep := func() {
		if reloadsExitCode.CompareAndSwap(reloadsSwap, reloadsKeepRunning) {
			fmt.Fprintln(os.Stderr, "graphics.gd: the source has changed, and builds: a project that uses startup.Rendering is not reloaded as it runs, so run it again")
		}
	}
	keep()
	reloadsWantsFrame = true
	defer func() { reloadsWantsFrame = false }()
	reloadsHostYield(ctx, m, stack)
	if stack[0] == reloadsSwap {
		keep()
		stack[0] = reloadsKeepRunning
	}
}

func reloadsHostYield(_ context.Context, m api.Module, stack []uint64) {
	reloadsReportBuild()
	reloadsUnwindDeadGuest()
	if code := reloadsExitCode.Load(); code != reloadsKeepRunning {
		if code == reloadsSwap {
			reloadsKeepInstances()
			reloadsKeepScripts() // while the module can still be asked.
		}
		stack[0] = uint64(code)
		return
	}
	if reloadsCShared {
		// The engine drives its own loop: park the main coroutine until
		// the frame chain wakes us with something to do.
		reloadsPark()
		reloadsUnwindDeadGuest()
		if reloadsExitCode.Load() == reloadsSwap {
			reloadsKeepInstances()
			reloadsKeepScripts()
		}
		stack[0] = uint64(reloadsExitCode.Load())
		return
	}
	iterate := func() bool {
		// A thread that is inside the guest on top of its _start has to be
		// done before _start goes on, and may be waiting on this one for
		// that (the engine's main thread): the frames keep coming.
		for {
			if reloadsEngine().Library.Iteration() {
				return true
			}
			if !reloadsGuestEnteredAbove() || reloadsExitCode.Load() != reloadsKeepRunning {
				return false
			}
		}
	}
	if iterate() {
		reloadsExitCode.Store(reloadsShutdown)
		// Tear the engine down before handing control back: the guest
		// must outlive the scene tree (its nodes call into the guest's
		// classes as they exit), and gets its cleanups in via the scene
		// level exit callback.
		reloadsDestroyEngine()
		stack[0] = reloadsShutdown
		return
	}
	reloadsUnwindDeadGuest()
	stack[0] = reloadsKeepRunning
}

// reloadsOpensEditor reports whether the engine was asked for its editor, which
// also is what imports the assets of a project: it is to go on without a
// project that does not compile, or that panics as it starts.
func reloadsOpensEditor() bool {
	return slices.Contains(os.Args, "-e") || slices.Contains(os.Args, "--editor") || importOnly
}

// reloadsHostAlone reports whether this host is gd's own (cmd/gdhost), which
// has nothing of the project in it: it is what an editor has when the project
// did not compile as it was opened. There are no classes to fall back on, so
// a guest that does not build is waited for: the watcher builds it again once
// the source is fixed.
func reloadsHostAlone() bool {
	info, ok := debug.ReadBuildInfo()
	return ok && info.Path == "graphics.gd/cmd/gdhost"
}

// reloadsPrepareRuntime brings up the wasm runtime and builds the first
// guest, leaving reloadsRuntime closed and nil if anything fails. It
// touches nothing engine-side, so a failure can still be recovered from
// by running the project natively.
func reloadsPrepareRuntime() error {
	// The guest's memory is allocated in one piece, up to the most a guest
	// can have, so that it never moves: the engine is handed addresses in it
	// (see gdunsafe's guestImports), and what it calls can make the guest
	// grow before it is done with them.
	runtimeConfig := wazero.NewRuntimeConfig().WithMemoryLimitPages(reloadsGuestPages).WithMemoryCapacityFromMax(true)
	if dir := reloadsCacheDir(); dir != "" {
		// Persist compiled wasm across runs so session startup is fast.
		if cache, err := wazero.NewCompilationCacheWithDir(dir); err == nil {
			runtimeConfig = runtimeConfig.WithCompilationCache(cache)
		}
	}
	reloadsRuntime = wazero.NewRuntimeWithConfig(reloadsCtx, runtimeConfig)
	prepare := func() error {
		if _, err := wasi_snapshot_preview1.Instantiate(reloadsCtx, reloadsRuntime); err != nil {
			return fmt.Errorf("failed to instantiate wasi: %w", err)
		}
		if err := reloadsInstantiateHostModule(reloadsCtx, reloadsRuntime); err != nil {
			return fmt.Errorf("failed to instantiate gd bridge: %w", err)
		}
		if err := reloadsInstantiateControl(); err != nil {
			return fmt.Errorf("failed to instantiate reloads control: %w", err)
		}
		fmt.Fprintln(os.Stderr, "graphics.gd: building wasm guest...")
		if err := reloadsBuildGuest(); err != nil && !reloadsHostAlone() {
			return err
		}
		return nil // with no guest yet, if there is only one to wait for.
	}
	if err := prepare(); err != nil {
		reloadsRuntime.Close(reloadsCtx)
		reloadsRuntime = nil
		return err
	}
	return nil
}

// reloadsFallback gives up on hot reloading and finishes the run the way
// a build without the reloads tag would. Nothing engine-side has been
// touched at this point, and the host binary is the project itself, so
// every class the project defines is compiled in: the Register calls it
// made so far were recorded (registration is disabled in a reloads host)
// and are replayed now, so the editor (or the game) stays completely
// usable — only live swapping is lost.
func reloadsFallback(reason string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "graphics.gd: hot reloading is off (%s):\n%v\n", reason, err)
	} else {
		fmt.Fprintf(os.Stderr, "graphics.gd: hot reloading is off (%s)\n", reason)
	}
	reloadsSession = nil // Scene takes the ordinary path from here on.
	reloadsFellBack = reloadsNative != nil
	classdb.ReloadsFallback()
	if reloadsLoading && !engineStarted {
		// The project is in its LoadingScene call, which returns to it with
		// the engine started: what it does next (adding nodes to the tree,
		// say) is part of the project too, and its Scene call runs it.
		reloadsGaveUp = true
		if !reloadsRendering {
			LoadingScene()
		}
		return
	}
	Scene()
}

func reloadsRun() {
	if startup == nil {
		startup = new(engineAsSharedLibrary)
	}
	_, isLibrary := startup.(interface{ reloadsBase() *engineAsLibrary })
	reloadsCShared = !isLibrary
	if engineStarted {
		// The project called startup.LoadingScene() before Scene(), which
		// is its documented right: the engine is already all the way up.
		// The host has therefore missed the scene-level initialization it
		// has to link each guest against, and has already registered its
		// own classes under the names the guest would claim. There is no
		// way to install hot reloading after the fact, so run the host
		// build, which is the whole project anyway.
		reloadsFallback("startup.LoadingScene starts the engine before the reloads host can take it over", nil)
		return
	}
	// The host binary is the project itself, compiled with the reloads
	// tag, so its sources are known to build for this platform: a guest
	// build that fails does so for wasip1/wasm specifically (a cgo
	// dependency, a build constraint) and no later save will clear it.
	// Probe it before touching the engine, so that a project which
	// cannot target wasm runs the host's classes instead of opening an
	// editor with none of them.
	if err := reloadsPrepareRuntime(); err != nil {
		reloadsFallback("the project does not build for wasip1/wasm, so it runs as it was when gd last built it", err)
		return
	}
	defer reloadsRuntime.Close(reloadsCtx)
	if reloadsCShared {
		// Frame-driven fastcb residency permanently locks the engine
		// thread on the first frame, which changes the OS-thread-lock
		// state between the main coroutine's creation and later resumes
		// — a fatal mismatch for runtime.coroswitch. The reloads host
		// gains nothing from residency (all project code runs in the
		// wasm guest), so keep the stock callback path. Runs before the
		// first frame, so fastcbFrame never engages.
		fastcbFrameDriving = false
	}
	loadingSceneWasCalled = true
	reloadsForwardCallbacks()
	switch {
	case reloadsCShared:
		// The extension was loaded into a godot process: we are running
		// as the main coroutine, on the engine main thread, inside the
		// scene-level initialization callback — so levels 0..2 have
		// already fired natively and the engine is mid-initialization.
		// Sessions replay them into each guest; later levels (editor)
		// reach the guest live via the Engine.Init chain.
		reloadsInitLevels = []gdunsafe.InitializationLevel{0, 1, 2}
	case reloadsEngine().Library == (Startup.Instance{}):
		// Shared library path: the engine does not exist until Start(),
		// so it runs up front and the guest registers as soon as the
		// engine is live.
		startup.Start()
	default:
		// Static startup path: the engine instance is created during
		// process initialization and startup.Start() completes scene
		// setup — which resolves the project's main loop type. The
		// guest's classes (including GoMainLoop) must be registered
		// first, so Start() is deferred into reloadsHostReady, which
		// runs right after the first guest's registrations flush.
		reloadsNeedsStart = true
	}

	go reloadsWatch()

	var memory reloadsMemory
	for session := 0; ; session++ {
		reloadsExitCode.Store(reloadsKeepRunning)
		if reloadsCompiled.Load() == nil {
			// No build has succeeded yet. If engine scene setup is still
			// pending (static path), it waits for the first successful
			// build — the project's main loop class comes from the
			// guest. Otherwise the engine runs host-driven so the editor
			// stays usable while the project is broken. Either way the
			// watcher keeps rebuilding on source changes.
			if reloadsCShared {
				// The engine drives itself; park the coroutine until a
				// build succeeds or the engine shuts down.
				fmt.Fprintln(os.Stderr, "graphics.gd: waiting for the project to compile...")
				reloadsAwaitingBuild.Store(true)
				for reloadsCompiled.Load() == nil && reloadsExitCode.Load() != reloadsShutdown {
					reloadsPark()
				}
				reloadsAwaitingBuild.Store(false)
				if reloadsExitCode.Load() == reloadsShutdown {
					break
				}
				continue
			}
			if reloadsNeedsStart {
				// The editor can open without the project's Go classes
				// (they hot-add once the project compiles), but a game
				// run cannot: its main loop class comes from the guest.
				if reloadsOpensEditor() {
					reloadsNeedsStart = false
					startup.Start()
				} else {
					fmt.Fprintln(os.Stderr, "graphics.gd: waiting for the project to compile...")
					for reloadsCompiled.Load() == nil {
						time.Sleep(100 * time.Millisecond)
					}
					continue
				}
			}
			for reloadsCompiled.Load() == nil {
				if reloadsEngine().Library.Iteration() {
					reloadsExitCode.Store(reloadsShutdown)
					break
				}
			}
			if reloadsExitCode.Load() == reloadsShutdown {
				break
			}
			continue
		}
		build := reloadsTakeBuild()
		compiled := *build
		config := wazero.NewModuleConfig().
			WithName(fmt.Sprintf("guest-%d", session)).
			WithStdout(writerFunc(func(p []byte) (int, error) { return os.Stdout.Write(p) })).
			WithStderr(writerFunc(func(p []byte) (int, error) { return os.Stderr.Write(p) })).
			WithStdin(os.Stdin).
			WithArgs("library.wasm").
			WithSysWalltime().
			WithSysNanotime()
		fs, hostRoot := reloadsGuestFS()
		config = config.WithFSConfig(fs)
		for _, env := range os.Environ() {
			// Windows keeps hidden per-drive working directories in entries
			// named "=C:" etc, which wazero rejects as an empty key. PWD is
			// the guest's working directory, which is not where the shell
			// was (Git Bash on Windows has a PWD, of the folder that gd was
			// run in): without one it is the root, the project's own.
			if k, v, ok := strings.Cut(env, "="); ok && k != "" && k != "PWD" {
				config = config.WithEnv(k, v)
			}
		}
		if hostRoot {
			// Go's wasip1 port takes its working directory from PWD, so
			// hand it the host's actual one (the editor launches the game
			// with the terminal's PWD, which is not necessarily where the
			// process runs) and relative paths resolve as they do natively.
			if wd, err := os.Getwd(); err == nil {
				config = config.WithEnv("PWD", wd)
			}
		}
		// The module's _start runs the project's main inside this call,
		// and leaves it only when the module exits, so the guest is
		// entered here (see reloadsGuestState) and only let go once the
		// module is closed.
		entry := reloadsGuestEnter()
		mod, err := reloadsRuntime.InstantiateModule(experimental.WithMemoryAllocator(reloadsCtx, &memory), compiled, config)
		dead := reloadsGuestDead.Load()
		if !dead {
			exit, exited := err.(*sys.ExitError)
			failed := err != nil && (!exited || exit.ExitCode() != 0)
			switch {
			case reloadsExitCode.Load() == reloadsKeepRunning && (reloadsCShared || reloadsOpensEditor()):
				// The project's main ended, and the engine goes on without
				// it: so does the host, for the next build.
				dead = true
				if failed {
					fmt.Fprintf(os.Stderr, "graphics.gd: the project's main failed (%s), see above for why; the next build that compiles is loaded\n", err)
				} else {
					fmt.Fprintln(os.Stderr, "graphics.gd: the project's main returned, or called os.Exit, so its classes are gone: end main with startup.Scene(), which returns when the project is closed; the next build that compiles is loaded")
				}
			case failed:
				fmt.Fprintln(os.Stderr, "graphics.gd: wasm guest failed:", err)
			}
		}
		reloadsGuest.Store(nil)
		clear(reloadsCallPools) // the handles belong to the module going away
		if mod != nil {
			mod.Close(reloadsCtx)
		}
		reloadsGuestLeave(entry)
		reloadsLeaveBuild(build, dead)
		if dead {
			// The guest exited on its own (see reloadsGuestDied): its
			// build would only die again, so drop it and run host-driven
			// until the watcher's next successful build swaps in.
			reloadsGuestDead.Store(false)
			reloadsGuestExit.Store(nil)
			reloadsMarkSessionStale()
			continue
		}
		if reloadsExitCode.Load() != reloadsSwap {
			break
		}
		reloadsMarkSessionStale()
		fmt.Fprintln(os.Stderr, "graphics.gd: reloaded")
	}

	if !reloadsCShared {
		reloadsDestroyEngine()
	}
}

// reloadsDestroyEngine destroys the engine instance on the static path, at
// most once.
func reloadsDestroyEngine() {
	lib := reloadsEngine()
	if destroy := lib.destroy; destroy != nil {
		lib.destroy = nil
		destroy()
	}
}

// writerFunc is a writer that calls the function: the guest writes to what
// os.Stdout and os.Stderr are as it writes, which change (see output.go).
type writerFunc func(p []byte) (int, error)

func (fn writerFunc) Write(p []byte) (int, error) { return fn(p) }

// reloadsRunsNativelyNow is reloadsRunsNatively as the editor started,
// which is when the engine read the file that says so.
var reloadsRunsNativelyNow = sync.OnceValue(reloadsRunsNatively)
