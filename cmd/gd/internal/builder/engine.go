package builder

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/shim"
	"graphics.gd/cmd/gd/internal/tooling"
)

// engine is a custom build of Godot that a project asks to be exported
// with, configured in the [gd] section of its project.godot:
//
//	[gd]
//
//	engine/repository="https://github.com/example/godot"
//	engine/ref="my-branch"
//	engine/strip_unused_classes=true
//	engine/classes="Label,Sprite2D"
//	engine/options="optimize=size lto=full"
//
// The repository (with its branch, tag or commit) is what gets built, when
// there is none the engine is the stock Godot that the project is exported
// with. A repository that is a directory is built as it stands, with the
// changes that are yet to be committed there (see [engine.uncommitted]). strip_unused_classes leaves out every class the project does not
// use (see [engine.profile]), classes names those that the project does
// use, but in a way that cannot be detected. options are passed to scons,
// and decide whether Godot's deprecated APIs are left out of the project's
// Go code too (see [optimizeTags]).
//
// gd builds the engine from source with zig, no platform SDKs are needed
// beyond the ones gd bundles. Every export of the project is of that
// engine: built as a library that is linked with the Go program where the
// two are one executable (the libgodot [BuildMode], musl, iOS), and as the
// export template that loads the Go code as an extension otherwise (see
// [useEngineTemplate]), unless the export preset names a template of its
// own (custom_template/release), which is then what it exports with.
type engine struct {
	Repository string // git URL, or a directory (relative to the project), built with its uncommitted changes.
	Ref        string // branch, tag or commit, defaults to the remote's HEAD.

	StripUnusedClasses bool
	Classes            []string // kept, regardless of what is detected.
	Options            []string // for scons, last so that they take precedence.
}

// BuildMode of the project, configured in the [gd] section of its
// project.godot:
//
//	[gd]
//
//	build/mode="libgodot"
//
// In the default mode ("c-shared") the Go code is built as a shared
// library that the engine loads as an extension, and exports are the
// stock engine (or the custom one) with that library alongside. In
// libgodot mode the Go program is the entry point, with the engine linked
// into it as a library: exports are one executable, which is what the
// musl builds have always been, so that is what a linux export becomes.
func BuildMode() string {
	if mode := gdSettings()["build/mode"]; mode != "" {
		return mode
	}
	return "c-shared"
}

// optimizeTags returns the build tags for the project's Go code that follow
// from the scons options of its engine (engine/options in the [gd] section
// of its project.godot). A size-optimized engine (optimize=size) leaves the
// classdb APIs that Godot has deprecated out of the Go build too, with the
// gd_omit_deprecated tag: they would otherwise be linked into every binary,
// as classdb's reflection keeps every exported method of the classes that a
// program uses, and a project that still calls them no longer compiles,
// which points it at their replacements. deprecated=yes keeps them, and
// deprecated=no (an engine without them) always leaves them out.
func optimizeTags() string {
	return optimizeTagsFor(gdSettings()["engine/options"])
}

// optimizeTagsFor returns the [optimizeTags] of the given engine/options.
func optimizeTagsFor(options string) string {
	var size bool
	var deprecated *bool // unset, unless the options set it.
	for _, option := range strings.Fields(options) {
		key, value, _ := strings.Cut(option, "=")
		switch key {
		case "optimize":
			size = value == "size" || value == "size_extra"
		case "deprecated":
			// as scons reads a boolean variable.
			yes := slices.Contains([]string{"y", "yes", "t", "true", "1", "on", "all"}, strings.ToLower(value))
			deprecated = &yes
		}
	}
	if deprecated != nil {
		if *deprecated {
			return ""
		}
		return "gd_omit_deprecated"
	}
	if size {
		return "gd_omit_deprecated"
	}
	return ""
}

// pckSection writes the source of an empty "pck" section and returns its
// path. The export embeds the project's data into that section of the
// executable, which the engine's own executable defines and a library
// leaves to whoever links it (only some forks define it in libgodot).
// retain keeps an ELF linker's --gc-sections from dropping it.
func pckSection() (string, error) {
	pck := filepath.Join(project.GraphicsDirectory, ".godot", "pck_section.c")
	if err := os.MkdirAll(filepath.Dir(pck), 0o755); err != nil {
		return "", err
	}
	return pck, os.WriteFile(pck, []byte("static const char gd_pck_section[8] __attribute__((section(\"pck\"), used, retain)) = { 0 };\n"), 0644)
}

// gdSettings returns the [gd] section of the project's project.godot.
func gdSettings() map[string]string {
	return projectSettings("gd")
}

// projectSettings reads the named section of the project's project.godot.
func projectSettings(name string) map[string]string {
	settings := map[string]string{}
	data, err := os.ReadFile(filepath.Join(project.GraphicsDirectory, "project.godot"))
	if err != nil {
		return settings
	}
	section := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if section != "["+name+"]" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		settings[key] = value
	}
	return settings
}

// customEngine returns the engine configured for the project, if any.
func customEngine() (engine, bool) {
	var custom engine
	configured := false
	for key, value := range gdSettings() {
		switch key {
		case "engine/repository":
			custom.Repository = value
		case "engine/ref":
			custom.Ref = value
		case "engine/strip_unused_classes":
			custom.StripUnusedClasses = value == "true"
		case "engine/classes":
			custom.Classes = strings.Split(value, ",")
		case "engine/options":
			custom.Options = strings.Fields(value)
		default:
			continue
		}
		configured = true
	}
	if !configured || (custom.Repository == "" && !custom.StripUnusedClasses && len(custom.Options) == 0) {
		return custom, false
	}
	if custom.Repository == "" {
		// the stock engine, at the version everything else about an export
		// (the templates, the editor) comes from.
		version := tooling.Godot.InstalledVersion()
		if version == "" {
			return custom, false
		}
		custom.Repository = "https://github.com/godotengine/godot"
		custom.Ref = version + "-stable"
	}
	return custom, true
}

// directory name for the engine, unique to its repository.
func (custom engine) directory() string {
	name := strings.TrimSuffix(filepath.Base(filepath.ToSlash(custom.Repository)), ".git")
	name = regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(name, "_")
	sum := sha256.Sum256([]byte(custom.Repository))
	return name + "-" + hex.EncodeToString(sum[:4])
}

// source returns where the engine's source code is checked out (gd's own
// clone of it, never the repository it comes from).
func (custom engine) source() string {
	return filepath.Join(filepath.Dir(gdpaths.Lib), "src", custom.directory())
}

// checkout the engine's source code, returning where it is along with
// the commit that has been checked out. The source is given graphics.gd's
// handshake with the engine (see [applyHandshake]) when it does not have it.
func (custom engine) checkout() (dir, commit string, err error) {
	dir, commit, err = custom.checkoutRef()
	if err == nil {
		applyHandshake(dir)
	}
	return dir, commit, err
}

func (custom engine) checkoutRef() (dir, commit string, err error) {
	dir = custom.source()
	repository := custom.Repository
	if !strings.Contains(repository, ":") && !filepath.IsAbs(repository) {
		if repository, err = filepath.Abs(filepath.Join(project.Directory, repository)); err != nil {
			return "", "", err
		}
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", "", err
		}
		if _, err := git("init", "-q"); err != nil {
			return "", "", err
		}
		if _, err := git("remote", "add", "origin", repository); err != nil {
			return "", "", err
		}
	}
	if _, err := git("remote", "set-url", "origin", repository); err != nil {
		return "", "", err
	}
	head, _ := git("rev-parse", "--verify", "-q", "HEAD")
	local := false // a directory, whose uncommitted changes are built too.
	if info, err := os.Stat(repository); err == nil && info.IsDir() {
		local = true
	}
	if head != "" && head == custom.Ref && !local {
		return dir, head, nil // pinned to the commit that is already checked out.
	}
	ref := custom.Ref
	if ref == "" {
		ref = "HEAD"
	}
	fmt.Println("gd: fetching engine", custom.Repository, custom.Ref)
	if _, err := git("fetch", "-q", "--depth", "1", "origin", ref); err != nil {
		if head == "" {
			return "", "", err
		}
		// Most likely offline, the last checkout is the best there is.
		fmt.Fprintln(os.Stderr, "gd: could not update the engine, continuing with", head[:12])
		fmt.Fprintln(os.Stderr, err)
		return dir, head, nil
	}
	// forced, the handshake (and any uncommitted changes) were applied to
	// the files of the last checkout.
	if _, err := git("checkout", "-q", "-f", "--detach", "FETCH_HEAD"); err != nil {
		return "", "", err
	}
	if commit, err = git("rev-parse", "HEAD"); err != nil {
		return "", "", err
	}
	// A directory is built as it stands, with the changes that are yet to
	// be committed there (when it is the commit being built that they are
	// changes to, and not another that engine/ref names).
	var changes string
	if local {
		if changes, err = custom.uncommitted(repository, dir, commit); err != nil {
			return "", "", err
		}
	}
	return dir, commit + changes, nil
}

// uncommitted copies the changes that the working tree of the repository
// has to the commit (files that are modified, added, deleted or not yet
// tracked, ignored files aside) into gd's checkout of that commit at dir,
// and returns a suffix for the commit that identifies them: empty when
// there are none, or when the repository has another commit checked out.
// The files that were added to dir are remembered, to be removed when
// they are no longer in the repository.
func (custom engine) uncommitted(repository, dir, commit string) (string, error) {
	git := func(args ...string) ([]string, error) {
		cmd := exec.Command("git", append([]string{"-C", repository}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
		}
		return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
	}
	record := filepath.Join(dir, ".git", "gd-uncommitted")
	if added, err := os.ReadFile(record); err == nil {
		for name := range strings.SplitSeq(string(added), "\x00") {
			if name != "" {
				os.Remove(filepath.Join(dir, filepath.FromSlash(name)))
			}
		}
		os.Remove(record)
	}
	// A file that an earlier build added may be one of the commit's now (the
	// changes were committed since), and was removed just now or by that
	// build: the checkout has it back.
	restore := exec.Command("git", "-C", dir, "ls-files", "--deleted", "-z")
	if deleted, err := restore.Output(); err == nil && len(deleted) > 0 {
		args := []string{"-C", dir, "checkout", "--"}
		for name := range strings.SplitSeq(string(deleted), "\x00") {
			if name != "" {
				args = append(args, name)
			}
		}
		if err := exec.Command("git", args...).Run(); err != nil {
			return "", fmt.Errorf("gd: could not restore the files of %s that an earlier build's changes replaced: %w", dir, err)
		}
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil || len(head) != 1 || strings.TrimSpace(head[0]) != commit {
		return "", nil
	}
	// deleted files are listed too, there is nothing of them to copy.
	changed, err := git("diff", "--name-only", "--no-renames", "-z", "HEAD")
	if err != nil {
		return "", err
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	names := append(changed, untracked...)
	if len(names) == 0 {
		return "", nil
	}
	slices.Sort(names)
	names = slices.Compact(names)
	hash := sha256.New()
	var added []string
	for _, name := range names {
		from, to := filepath.Join(repository, filepath.FromSlash(name)), filepath.Join(dir, filepath.FromSlash(name))
		info, err := os.Lstat(from)
		if err != nil || !info.Mode().IsRegular() {
			// deleted (a directory is a repository nested in this one,
			// which is not one of its files).
			if err != nil {
				fmt.Fprintln(hash, "D", name)
				os.Remove(to)
			}
			continue
		}
		data, err := os.ReadFile(from)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(hash, "M", name, len(data), info.Mode().Perm())
		hash.Write(data)
		if _, err := os.Lstat(to); err != nil {
			added = append(added, name)
		}
		// files that are the same already keep their modification time.
		if existing, err := os.ReadFile(to); err == nil && bytes.Equal(existing, data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return "", err
		}
		if err := os.WriteFile(to, data, info.Mode().Perm()); err != nil {
			return "", err
		}
	}
	if len(added) > 0 {
		if err := os.WriteFile(record, []byte(strings.Join(added, "\x00")), 0644); err != nil {
			return "", err
		}
	}
	fmt.Printf("gd: building the engine with the %d uncommitted changes of %s\n", len(names), repository)
	return "+" + hex.EncodeToString(hash.Sum(nil))[:8], nil
}

// version of the engine's source code, ie. "4.7.2"
func engineVersion(src string) string {
	data, err := os.ReadFile(filepath.Join(src, "version.py"))
	if err != nil {
		return ""
	}
	var parts []string
	for _, key := range []string{"major", "minor", "patch"} {
		match := regexp.MustCompile(`(?m)^` + key + `\s*=\s*(\d+)`).FindSubmatch(data)
		if match == nil {
			return ""
		}
		parts = append(parts, string(match[1]))
	}
	return strings.TrimSuffix(strings.Join(parts, "."), ".0")
}

// scons runs the engine's build system inside of src, with the project's
// build profile and options on top of the given arguments.
func (custom engine) scons(src string, env []string, args ...string) error {
	if err := thasmSet(src, args); err != nil {
		return err
	}
	if custom.StripUnusedClasses {
		profile, err := custom.profile(src)
		if err != nil {
			return err
		}
		args = append(args, "build_profile="+profile)
	}
	return scons(src, env, append(args, custom.Options...)...)
}

// scons_site is the SCons site file every engine build is given, which
// lets a build configure on a host its build system does not expect.
//
//go:embed bundled/scons
var scons_site embed.FS

// scons runs the engine's build system inside of src.
func scons(src string, env []string, args ...string) error {
	name, prefix, python, err := tooling.SCons()
	if err != nil {
		return err
	}
	site := filepath.Join(gdpaths.Lib, "scons", "site_scons")
	if err := project.SetupFiles(scons_site, "bundled/scons", site); err != nil {
		return err
	}
	args = append(args, "--site-dir="+site, "-j"+strconv.Itoa(runtime.NumCPU()))
	cmd := exec.Command(name, append(prefix, args...)...)
	cmd.Dir = src
	cmd.Env = append(append(os.Environ(), python...), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// engineTarget returns the scons target to build.
func engineTarget(debug bool) string {
	if debug {
		return "template_debug"
	}
	return "template_release"
}

// engineRecipe is incremented whenever gd changes how it builds an engine
// (flags, SDKs), so that engines built any other way are not reused.
const engineRecipe = "r3"

// sdkSum is a hash of the SDKs gd bundles, which an engine is built against.
var sdkSum = sync.OnceValue(func() string {
	hash := sha256.New()
	for _, bundle := range []struct {
		fs   embed.FS
		root string
	}{{android_sdk, "bundled/android"}, {swappy_src, "bundled/swappy"}, {ios_sdk, "bundled/ios"}, {macos_sdk, "bundled/macos"}} {
		fs.WalkDir(bundle.fs, bundle.root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, _ := bundle.fs.ReadFile(path)
			fmt.Fprintln(hash, path, len(data))
			hash.Write(data)
			return nil
		})
	}
	return hex.EncodeToString(hash.Sum(nil))
})

// artifact returns where a built file of the engine is kept, builds are
// only ever made once for each commit and way of building it (which the
// bundled SDKs are part of).
func (custom engine) artifact(src, commit, platform, arch string, debug bool, name string) (string, error) {
	hash := sha256.New()
	fmt.Fprintln(hash, engineRecipe, custom.Options, sdkSum())
	if hasHandshake(src) {
		hash.Write(handshake_patch)
	}
	if scons, ok := map[string]string{"darwin": "macos", "ios": "ios", "linux": "linuxbsd"}[platform]; ok && thasmModule(src, scons, arch) {
		set, err := thasmStandardSet()
		if err != nil {
			return "", err
		}
		fmt.Fprintln(hash, "thasm", set.sum)
	}
	if custom.StripUnusedClasses {
		profile, err := custom.profile(src)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(profile)
		if err != nil {
			return "", err
		}
		hash.Write(data)
	}
	variant := commit + "-" + hex.EncodeToString(hash.Sum(nil))[:8]
	return filepath.Join(gdpaths.Lib, "engine", custom.directory(), variant, platform, arch, engineTarget(debug), name), nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0755); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// warnEngineVersion when the engine is not the version of the Godot that
// everything else about an export (templates, the editor) comes from.
func warnEngineVersion(src string) {
	stock, custom := tooling.Godot.InstalledVersion(), engineVersion(src)
	if stock != "" && custom != "" && stock != custom {
		fmt.Fprintf(os.Stderr, "gd: warning: the custom engine is Godot %s but gd is exporting with Godot %s, these should match\n", custom, stock)
	}
}

// archiver returns the go build arguments, with `-buildmode=c-archive`
// told to pack its archive with zig's ar (through gd's shim) instead of
// the host's: macOS's ar leaves the objects of other systems out of the
// archive's index, and their linkers then find nothing in it.
func archiver(args []string) ([]string, error) {
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(gdpaths.Lib, "ar")
	if err := shim.Install(bin, shim.Config{Zig: zig, Cache: filepath.Join(gdpaths.Lib, "cache")}, "ar"); err != nil {
		return nil, err
	}
	return withLinkerFlag(args, "-extar="+filepath.Join(bin, "ar")), nil
}

// withLinkerFlag returns the go build arguments with a flag for the linker
// added to them. go only takes the last -ldflags that it is given, so the
// flag is folded into that one: gd's own when it is the only one, and the
// user's when they pass theirs after it.
func withLinkerFlag(args []string, flag string) []string {
	args = slices.Clone(args)
	for i := len(args) - 1; i >= 0; i-- {
		name, _, inline := strings.Cut(args[i], "=")
		if name != "-ldflags" && name != "--ldflags" {
			continue
		}
		if inline {
			args[i] += " " + flag
			return args
		}
		if i+1 < len(args) {
			args[i+1] += " " + flag
			return args
		}
	}
	return append(args, "-ldflags="+flag)
}
