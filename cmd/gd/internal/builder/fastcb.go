package builder

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/tooling"
)

// The resident-callback runtime patch ("fastcb"): a replacement
// runtime/cgocall.go, applied as a `go build` overlay, that lets graphics.gd
// keep the engine thread's goroutine _Grunning with its P wired across
// engine->Go callbacks. graphics.gd detects the patch at runtime (see
// graphics.gd/internal/fastcb) and engages it automatically, so applying the
// overlay is all a build needs — no build tags and no application wiring.
//
//go:embed bundled/fastcb/cgocall.go.overlay
var fastcb_cgocall []byte

// The fused resident outbound crossing (see fastcb_callc_amd64.s.overlay):
// three companion files added to package runtime alongside the cgocall.go
// replacement. The .s and its amd64 declaration file are arch-gated by
// filename; the stub keeps fastcbCallCFastPC defined elsewhere. go build
// overlays support adding files that do not exist in the original tree.
//
//go:embed bundled/fastcb/fastcb_callc_amd64.s.overlay
var fastcb_callc_asm []byte

//go:embed bundled/fastcb/fastcb_callc_amd64.go.overlay
var fastcb_callc_decl []byte

//go:embed bundled/fastcb/fastcb_callc_arm64.s.overlay
var fastcb_callc_asm_arm64 []byte

//go:embed bundled/fastcb/fastcb_callc_arm64.go.overlay
var fastcb_callc_decl_arm64 []byte

//go:embed bundled/fastcb/fastcb_callc_windows_amd64.s.overlay
var fastcb_callc_asm_windows []byte

//go:embed bundled/fastcb/fastcb_callc_stub.go.overlay
var fastcb_callc_stub []byte

// What lets others take the resident goroutine to be in a system call while its
// thread is in C (see fastcb_away.go.overlay), along with [fastcbPatches].
//
//go:embed bundled/fastcb/fastcb_away.go.overlay
var fastcb_away []byte

//go:embed bundled/fastcb/fastcb_barrier_linux.go.overlay
var fastcb_barrier_linux []byte

//go:embed bundled/fastcb/fastcb_barrier_windows.go.overlay
var fastcb_barrier_windows []byte

//go:embed bundled/fastcb/fastcb_barrier_other.go.overlay
var fastcb_barrier_other []byte

// fastcbAllowed lists the targets where the fastcb patch is applied. On
// Windows the patch preserves the stock callback path's osPreemptExtEnter/
// Exit pairing and m.winsyscall save/restore across the resident fast path.
var fastcbAllowed = map[string]bool{
	"linux":   true,
	"macos":   true,
	"ios":     true,
	"android": true,
	"musl":    true,
	"windows": true,
}

// fastcbCgocall resolves the runtime/cgocall.go replacement to overlay for a
// target, or "" when the patch must not be applied. The bundled copy is the
// default; environment variables adjust it:
//
//	GD_NO_FASTCB        disable the patch entirely
//	GD_OVERLAY_CGOCALL  path to an alternative replacement cgocall.go
//
// The bundled copy tracks the go1.27 runtime, so any other toolchain builds
// stock rather than overlaying a mismatched file.
func fastcbCgocall(target string) string {
	if os.Getenv("GD_NO_FASTCB") != "" {
		return ""
	}
	if !fastcbAllowed[target] {
		if os.Getenv("GD_OVERLAY_CGOCALL") != "" {
			fmt.Fprintf(os.Stderr, "gd: ignoring GD_OVERLAY_CGOCALL for %v: the resident-callback runtime patch is not applied on this target\n", target)
		}
		return ""
	}
	version, err := tooling.Go.Output("env", "GOVERSION")
	if err != nil || !strings.HasPrefix(strings.TrimSpace(version), "go1.27") {
		fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: it tracks go1.27 and this toolchain is %q\n", strings.TrimSpace(version))
		return ""
	}
	if p := os.Getenv("GD_OVERLAY_CGOCALL"); p != "" {
		return p
	}
	bundled := filepath.Join(gdpaths.Lib, "fastcb", "cgocall.go")
	if err := os.MkdirAll(filepath.Dir(bundled), 0755); err == nil {
		err = os.WriteFile(bundled, fastcb_cgocall, 0644)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: cannot write %v: %v\n", bundled, err)
		return ""
	}
	return bundled
}

// fastcbFlags returns the extra `go build` flags for a target: the merged
// -tags list (baseTags plus the optional GD_EXTRA_TAGS) and, on targets where
// the fastcb runtime patch applies, the -overlay flag mapping
// runtime/cgocall.go to the patched copy.
func fastcbFlags(target, baseTags string) []string {
	var flags []string
	if tags := mergeTags(target, baseTags); tags != "" {
		flags = append(flags, "-tags="+tags)
	}
	cgocall := fastcbCgocall(target)
	if cgocall == "" {
		return flags
	}
	GOROOT, err := tooling.Go.Output("env", "GOROOT")
	if err != nil {
		fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: cannot resolve GOROOT: %v\n", err)
		return flags
	}
	// An auto-downloaded toolchain (go.mod requiring a newer point release
	// than the installed go) lives beneath GOMODCACHE, where `go build`
	// refuses -overlay replacements outright — skip the patch rather than
	// fail the whole build.
	GOMODCACHE, err := tooling.Go.Output("env", "GOMODCACHE")
	if err == nil {
		if cache := strings.TrimSpace(GOMODCACHE); cache != "" && strings.HasPrefix(strings.TrimSpace(GOROOT), cache+string(filepath.Separator)) {
			fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: the selected toolchain was auto-downloaded into the module cache, where overlays are not permitted — install a toolchain matching go.mod to enable the patch\n")
			return flags
		}
	}
	goroot := strings.TrimSpace(GOROOT)
	replace := map[string]string{
		filepath.Join(goroot, "src", "runtime", "cgocall.go"): cgocall,
	}
	// The rest of package runtime's files, which cgocall.go needs all of.
	if companions, err := fastcbFiles(goroot); err == nil {
		for name, path := range companions {
			replace[filepath.Join(goroot, "src", "runtime", name)] = path
		}
	} else {
		fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: %v\n", err)
		return flags
	}
	// Windows needs two more runtime replacements for extra-M retention: see
	// fastcbWindowsRetention. Without them every C->Go callback pays a
	// needm/dropm cycle, which both defeats resident-callback mode and races
	// the garbage collector's scan of the extra M's goroutine (dropm's
	// casgstatus spin) — deadlocking or killing the engine mid-frame.
	if target == "windows" {
		if libinit, cgoWindows, ok := fastcbWindowsRetention(); ok {
			replace[filepath.Join(goroot, "src", "runtime", "cgo", "gcc_libinit_windows.c")] = libinit
			replace[filepath.Join(goroot, "src", "runtime", "cgo", "windows.go")] = cgoWindows
		} else {
			fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: cannot write the windows extra-M retention files\n")
			return flags
		}
	}
	overlay, err := writeOverlay("fastcb.json", replace)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gd: building without the resident-callback runtime patch: cannot write overlay: %v\n", err)
		return flags
	}
	return append(flags, "-overlay="+overlay)
}

// fastcbFiles writes what goes along with cgocall.go under gdpaths.Lib/fastcb,
// which is added to package runtime or replaces a file of it (see [fastcbPatches]),
// and returns the names of those mapped to the written paths.
func fastcbFiles(goroot string) (map[string]string, error) {
	dir := filepath.Join(gdpaths.Lib, "fastcb")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	files := map[string][]byte{
		"fastcb_callc_amd64.s":         fastcb_callc_asm,
		"fastcb_callc_amd64.go":        fastcb_callc_decl,
		"fastcb_callc_arm64.s":         fastcb_callc_asm_arm64,
		"fastcb_callc_arm64.go":        fastcb_callc_decl_arm64,
		"fastcb_callc_windows_amd64.s": fastcb_callc_asm_windows,
		"fastcb_callc_stub.go":         fastcb_callc_stub,
		"fastcb_away.go":               fastcb_away,
		"fastcb_barrier_linux.go":      fastcb_barrier_linux,
		"fastcb_barrier_windows.go":    fastcb_barrier_windows,
		"fastcb_barrier_other.go":      fastcb_barrier_other,
	}
	out, err := fastcbPatched(goroot)
	if err != nil {
		return nil, err
	}
	for name, blob := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, blob, 0644); err != nil {
			return nil, err
		}
		out[name] = path
	}
	return out, nil
}

// mergeTags returns base plus the project's [optimizeTags] and the
// GD_EXTRA_TAGS additions (comma-separated), warning and ignoring the latter
// on targets where the fastcb patch does not apply.
func mergeTags(target, base string) string {
	tags := joinTags(base, optimizeTags())
	extra := os.Getenv("GD_EXTRA_TAGS")
	// a library that editors load is built with what the project has for
	// the editor (see ForEditor): the two go together.
	if (ForEditor || ForHost) && !slices.Contains(strings.Split(extra, ","), "editor") {
		extra = joinTags(extra, "editor")
	}
	if extra == "" {
		return tags
	}
	if !fastcbAllowed[target] {
		fmt.Fprintf(os.Stderr, "gd: ignoring GD_EXTRA_TAGS for %v\n", target)
		return tags
	}
	return joinTags(tags, extra)
}

// joinTags joins two comma-separated tag lists, either of which may be empty.
func joinTags(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "," + b
}

// writeOverlay marshals a runtime-overlay replacement map to a JSON file named
// name under gdpaths.Lib and returns its path. encoding/json (rather than
// hand-assembled JSON) is required: on a windows host the paths contain
// backslashes, which hand-assembled JSON turns into invalid escapes.
func writeOverlay(name string, replace map[string]string) (string, error) {
	blob, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(gdpaths.Lib, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(gdpaths.Lib, name)
	if err := os.WriteFile(path, blob, 0644); err != nil {
		return "", err
	}
	return path, nil
}

// The windows halves of the resident-callback patch: extra-M retention.
//
// Upstream Go retains a C thread's extra M between callbacks only on pthread
// platforms (a pthread key destructor performs the deferred dropm at thread
// exit); on Windows the retention flag is never set, so every callback runs
// needm/dropm. gcc_libinit_windows.c.overlay implements the identical
// mechanism with fiber-local storage and publishes the retention flag, and the
// patched copy of proc.go drops cgoBindM's "bindm in unexpected GOOS"
// windows guard (the only reason bindm is 'unexpected' there is that the flag
// was assumed impossible to set). Since go1.27 runtime/cgo declares the
// windows _cgo_bindm as a nil pointer in its own windows.go, so that file is
// replaced too, importing the C x_cgo_bindm the way callbacks_unix.go does.
//
//go:embed bundled/fastcb/gcc_libinit_windows.c.overlay
var fastcb_libinit_windows []byte

//go:embed bundled/fastcb/windows.go.overlay
var fastcb_cgo_windows []byte

// fastcbWindowsRetention writes the replacements of runtime/cgo's files. (The guard
// is in [fastcbPatches].)
func fastcbWindowsRetention() (libinit, cgoWindows string, ok bool) {
	dir := filepath.Join(gdpaths.Lib, "fastcb")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", false
	}
	libinit = filepath.Join(dir, "gcc_libinit_windows.c")
	cgoWindows = filepath.Join(dir, "cgo_windows.go")
	if os.WriteFile(libinit, fastcb_libinit_windows, 0644) != nil ||
		os.WriteFile(cgoWindows, fastcb_cgo_windows, 0644) != nil {
		return "", "", false
	}
	return libinit, cgoWindows, true
}

// fastcbPatches has what is changed in files of the runtime that are otherwise the
// toolchain's own, by file: each text is there once, and replaced.
var fastcbPatches = map[string][][2]string{
	"proc.go": {
		// cgoBindM, which is for windows too: see fastcb_libinit_windows.
		{`if GOOS == "windows" || GOOS == "plan9" {`, `if GOOS == "plan9" {`},
		// preemptone asks a goroutine to stop, unless it is in a system call: see
		// fastcbTakeAway.
		{"\tif readgstatus(gp)&^_Gscan == _Gsyscall {\n\t\t// Don't bother trying to preempt a goroutine in a syscall.\n",
			"\tfastcbTakeAway(gp)\n\tif readgstatus(gp)&^_Gscan == _Gsyscall {\n\t\t// Don't bother trying to preempt a goroutine in a syscall.\n"},
		// stopTheWorldWithSema and forEachP, which ask again while they wait, but not
		// for the Ps of system calls: see fastcbStopPs.
		{"\t\t\tif notetsleep(&sched.stopnote, 100*1000) {\n\t\t\t\tnoteclear(&sched.stopnote)\n\t\t\t\tbreak\n\t\t\t}\n\t\t\tpreemptall()\n",
			"\t\t\tif notetsleep(&sched.stopnote, 100*1000) {\n\t\t\t\tnoteclear(&sched.stopnote)\n\t\t\t\tbreak\n\t\t\t}\n\t\t\tpreemptall()\n\t\t\tfastcbStopPs()\n"},
		{"\t\t\tif notetsleep(&sched.safePointNote, 100*1000) {\n\t\t\t\tnoteclear(&sched.safePointNote)\n\t\t\t\tbreak\n\t\t\t}\n\t\t\tpreemptall()\n",
			"\t\t\tif notetsleep(&sched.safePointNote, 100*1000) {\n\t\t\t\tnoteclear(&sched.safePointNote)\n\t\t\t\tbreak\n\t\t\t}\n\t\t\tpreemptall()\n\t\t\tfastcbHandoffPs()\n"},
	},
	"preempt.go": {
		// suspendG, which waits for a goroutine to scan its stack.
		{"\t\tcase _Grunning:\n\t\t\t// Optimization: if there is already a pending preemption request\n",
			"\t\tcase _Grunning:\n\t\t\tfastcbTakeAway(gp)\n\t\t\tif readgstatus(gp) == _Gsyscall {\n\t\t\t\tbreak\n\t\t\t}\n\t\t\t// Optimization: if there is already a pending preemption request\n"},
	},
}

// fastcbPatched writes the files of [fastcbPatches], made from the active
// toolchain's own so that they track its point releases, and returns where. It
// fails if any text has changed.
func fastcbPatched(goroot string) (map[string]string, error) {
	dir := filepath.Join(gdpaths.Lib, "fastcb")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(fastcbPatches))
	for name, edits := range fastcbPatches {
		src, err := os.ReadFile(filepath.Join(goroot, "src", "runtime", name))
		if err != nil {
			return nil, err
		}
		patched := strings.ReplaceAll(string(src), "\r\n", "\n")
		for _, edit := range edits {
			if strings.Count(patched, edit[0]) != 1 {
				return nil, fmt.Errorf("it does not apply to runtime/%v of this toolchain", name)
			}
			patched = strings.Replace(patched, edit[0], edit[1], 1)
		}
		out[name] = filepath.Join(dir, name)
		if err := os.WriteFile(out[name], []byte(patched), 0644); err != nil {
			return nil, err
		}
	}
	return out, nil
}
