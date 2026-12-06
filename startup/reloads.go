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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
	gdunsafe "graphics.gd"
	"graphics.gd/classdb"
	EngineClass "graphics.gd/classdb/Engine"
	"graphics.gd/classdb/Startup"
	gd "graphics.gd/internal"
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

var reloadsAdoptFn api.Function

// reloadsCShared is true when the extension was loaded into a godot
// process (c-shared): the engine drives the main loop and the guest
// session runs inside the main coroutine (see call_main_in_steps in
// startup_cgo.go), parking via pause_main between events instead of
// driving engine iterations from the yield import.
var reloadsCShared bool

var reloadsParked atomic.Bool

var reloadsAwaitingBuild atomic.Bool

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
	return reloadsAwaitingBuild.Load() && reloadsCompiled.Load() != nil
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
// guest's root there, as before.
func reloadsGuestFS() (wazero.FSConfig, bool) {
	if runtime.GOOS == "windows" {
		return wazero.NewFSConfig().WithDirMount(reloadsProjectDir(), "/"), false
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
	compiled, err := reloadsRuntime.CompileModule(reloadsCtx, data)
	if err != nil {
		return err
	}
	reloadsCompiled.Store(&compiled)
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
func reloadsHostBuild(_ context.Context, _ api.Module, stack []uint64) {
	if reloadsSourceStamp(reloadsProjectDir()) != reloadsBuiltStamp.Load() {
		fmt.Fprintln(os.Stderr, "graphics.gd: source change detected, rebuilding...")
		if err := reloadsBuildGuest(); err == nil {
			reloadsExitCode.CompareAndSwap(reloadsKeepRunning, reloadsSwap)
		}
	}
	reloadsReportBuild()
	stack[0] = 0
	if reloadsBuiltOK.Load() {
		stack[0] = 1
	}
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
			if name == "graphics" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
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
	for {
		time.Sleep(500 * time.Millisecond)
		if reloadsExitCode.Load() == reloadsShutdown {
			return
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
// to a fresh Go instance (zero-valued state) of the same class in the
// new module, so live objects keep dispatching into live code.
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
		}
	}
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

func reloadsHostYield(_ context.Context, m api.Module, stack []uint64) {
	reloadsReportBuild()
	reloadsUnwindDeadGuest()
	if code := reloadsExitCode.Load(); code != reloadsKeepRunning {
		if code == reloadsSwap {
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
	if dir, err := os.UserCacheDir(); err == nil {
		// Persist compiled wasm across runs so session startup is fast.
		if cache, err := wazero.NewCompilationCacheWithDir(filepath.Join(dir, "graphics.gd", "reloads")); err == nil {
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
		return reloadsBuildGuest()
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
		LoadingScene()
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
				if slices.Contains(os.Args, "-e") || slices.Contains(os.Args, "--editor") {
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
		compiled := *reloadsCompiled.Load()
		config := wazero.NewModuleConfig().
			WithName(fmt.Sprintf("guest-%d", session)).
			WithStdout(os.Stdout).
			WithStderr(os.Stderr).
			WithStdin(os.Stdin).
			WithArgs("library.wasm").
			WithSysWalltime().
			WithSysNanotime()
		fs, hostRoot := reloadsGuestFS()
		config = config.WithFSConfig(fs)
		for _, env := range os.Environ() {
			// Windows keeps hidden per-drive working directories in entries
			// named "=C:" etc, which wazero rejects as an empty key.
			if k, v, ok := strings.Cut(env, "="); ok && k != "" && !(hostRoot && k == "PWD") {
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
		mod, err := reloadsRuntime.InstantiateModule(reloadsCtx, compiled, config)
		if err != nil && !reloadsGuestDead.Load() {
			if exit, ok := err.(*sys.ExitError); !ok || exit.ExitCode() != 0 {
				fmt.Fprintln(os.Stderr, "graphics.gd: wasm guest failed:", err)
			}
		}
		reloadsGuest.Store(nil)
		clear(reloadsCallPools) // the handles belong to the module going away
		if mod != nil {
			mod.Close(reloadsCtx)
		}
		reloadsGuestLeave(entry)
		if reloadsGuestDead.Load() {
			// The guest exited on its own (see reloadsGuestDied): its
			// build would only die again, so drop it and run host-driven
			// until the watcher's next successful build swaps in.
			reloadsGuestDead.Store(false)
			reloadsGuestExit.Store(nil)
			reloadsCompiled.Store(nil)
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
