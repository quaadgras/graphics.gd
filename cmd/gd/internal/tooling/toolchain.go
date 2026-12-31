package tooling

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/schollz/progressbar/v3"
	"runtime.link/api/xray"
)

var debug = os.Getenv("DEBUG_CMD") != ""

// GOTOOLCHAIN=local will disable automatic toolchain downloads.

// Local reports whether the user has opted out of automatic downloads, they
// install and manage the toolchains (and anything else gd would fetch, such as
// the Godot export templates) themselves.
func Local() bool {
	return os.Getenv("GOTOOLCHAIN") == "local" || os.Getenv("GDTOOLCHAIN") == "local"
}

type toolchain struct {
	Name          string                       // as found in $PATH
	Version       string                       // expected version
	VersionFlags  []string                     // to extract version
	VersionPrefix string                       // version prefix
	Downloads     map[string]map[string]string // specific GOOS/GOARCH download URLs
	DownloadURL   string                       // base Download URL with $(VERSION), $(OS), $(ARCH) variables
	DownloadARCH  map[string]string            // to map GOARCH to $(ARCH)
	DownloadOS    map[string]string            // to map GOOS to $(OS)
	DownloadEXT   map[string]string            // to map GOOS to download file extension.
	DownloadHint  string                       // where to get it
	Unzip         string                       // rename the binary named this inside the zip to Name
	IsApp         bool
	Installations map[string]string // expected installations for specific GOOS (with $(HOME) variable)

	// Alias is the name that the tool has in $PATH and in its download,
	// when that is the name of another tool too (go, which compiler.gd's
	// command also is): it is installed as Name, and one in $PATH is only
	// taken for it by its version.
	Alias string

	Env []string // added to the environment of each invocation

	RequiredFor string // description of why gd needs this toolchain dependency

	ConvertArguments map[string]string

	DarwinUniversal bool

	IsLibrary bool

	// Jar tools are plain java archives executed through a JRE on PATH
	// rather than directly — the android (Termux) aab pipeline runs the
	// stock apktool/bundletool jars this way, since their native-image
	// desktop compilations cannot target bionic. Like a library, a jar is
	// trusted by presence (no version probe: it is not directly executable).
	Jar bool

	Path string // cached by [toolchain.Lookup]
}

// command builds the exec.Cmd for an invocation of the tool at path,
// wrapping jar tools in a `java -jar` launch.
func (exe toolchain) command(path string, args ...string) (*exec.Cmd, error) {
	if !exe.Jar {
		if exe.Name == "go" {
			args = overlaid(args)
		}
		cmd := exec.Command(path, args...)
		if len(exe.Env) > 0 {
			cmd.Env = append(os.Environ(), exe.Env...)
		}
		return cmd, nil
	}
	java, err := exec.LookPath("java")
	if err != nil {
		return nil, fmt.Errorf("'java' not found in $PATH, required to run %v (install a JRE, e.g. in Termux: pkg install openjdk-17)", exe.Name)
	}
	return exec.Command(java, append([]string{"-jar", path}, args...)...), nil
}

// probe is the command that reports the version of the tool at path.
func (exe toolchain) probe(path string) *exec.Cmd {
	cmd := exec.Command(path, exe.VersionFlags...)
	if len(exe.Env) > 0 {
		cmd.Env = append(os.Environ(), exe.Env...)
	}
	return cmd
}

// reported runs [toolchain.probe], and returns the version that the tool
// at path reports, and whether that is one that gd can use. The version may be
// on either output, and only the one that has it counts: Godot, for one, first
// complains on stderr of a library that the machine does not have (fontconfig
// is missing in most containers, on servers and in WSL), which it can do
// without. Read together, its version was not the start of what it printed, and
// gd downloaded the engine again each time it ran.
func (exe toolchain) reported(path string) (version string, ok bool, err error) {
	var stdout, stderr bytes.Buffer
	cmd := exe.probe(path)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	for _, out := range []*bytes.Buffer{&stdout, &stderr} {
		version := strings.TrimSpace(out.String())
		if (exe.Version != "" && version == exe.Version) || (exe.VersionPrefix != "" && strings.HasPrefix(version, exe.VersionPrefix)) {
			return version, true, err
		}
	}
	if version = strings.TrimSpace(stdout.String()); version == "" {
		version = strings.TrimSpace(stderr.String())
	}
	return version, false, err
}

// UseCompiler has every go command from here on be compiler.gd's, for a
// target that only it compiles.
func UseCompiler() error {
	if _, err := Compiler.Lookup(); err != nil {
		return err
	}
	Go = Compiler
	return nil
}

func (exe toolchain) PathToCommand() string {
	if exe.Path == "" {
		panic("toolchain.PathToCommand: toolchain not yet looked up")
	}
	// A tool found on $PATH is already the binary inside the bundle
	// (ie. Godot.app/Contents/MacOS/godot), so only descend into the
	// bundle when the path is the .app itself.
	if exe.IsApp && runtime.GOOS == "darwin" && strings.HasSuffix(exe.Path, ".app") {
		return filepath.Join(exe.Path, "Contents", "MacOS", exe.Name)
	}
	return exe.Path
}

// Failed is the error of a go command, or of the engine running the project,
// that ran and said that it did not succeed (code that does not compile, a
// test that fails, a program that calls os.Exit): it has said why itself, and
// it is not gd that failed.
type Failed struct{ Status *exec.ExitError }

func (err Failed) Error() string { return err.Status.Error() }
func (err Failed) Unwrap() error { return err.Status }

// failed returns err, of running the tool, as [Failed] if it is that. A tool
// that crashed (on a signal, or as Windows reports one) is not.
func (exe toolchain) failed(err error) error {
	status, ok := err.(*exec.ExitError)
	if !ok || (exe.Name != "go" && exe.Name != "godot") {
		return err
	}
	if code := status.ExitCode(); code < 1 || code > 255 || code == 128+6 || code == 128+11 {
		return err
	}
	return Failed{status}
}

func (exe toolchain) Exec(args ...string) error {
	var converted []string
	for _, arg := range args {
		// Only the key portion (before "=") participates in the
		// ConvertArguments lookup; the full original arg is what
		// reaches the command. Truncating unconditionally would
		// strip the value half of long-form flags like
		// "--output=/path/to/file" before exec.
		key := arg
		if i := strings.Index(arg, "="); i >= 0 {
			key = arg[:i]
		}
		if newarg, ok := exe.ConvertArguments[key]; ok {
			if newarg == "" {
				continue
			}
			converted = append(converted, newarg)
		} else {
			converted = append(converted, arg)
		}
	}
	args = converted
	path, err := exe.Lookup()
	if err != nil {
		return xray.New(err)
	}
	cmd, err := exe.command(path, args...)
	if err != nil {
		return xray.New(err)
	}
	if debug {
		fmt.Println(path, strings.Join(args, " "))
	}
	exe.clearDocCache(path, args)
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	cmd.Stdin = os.Stdin
	return exe.failed(cmd.Run())
}

func (exe toolchain) Action(name string, suffix_args []string, args ...string) error {
	var suffix = make([]string, 0, len(suffix_args))
	for _, arg := range suffix_args {
		suffix = append(suffix, arg)
	}
	for i, arg := range args {
		if newarg, ok := exe.ConvertArguments[arg]; ok {
			args[i] = newarg
		}
	}
	for i, arg := range suffix {
		if newarg, ok := exe.ConvertArguments[arg]; ok {
			suffix[i] = newarg
		}
	}
	path, err := exe.Lookup()
	if err != nil {
		return xray.New(err)
	}
	args = append(append([]string{name}, args...), suffix...)
	cmd, err := exe.command(path, args...)
	if err != nil {
		return xray.New(err)
	}
	if debug {
		fmt.Println(path, strings.Join(args, " "))
	}
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	cmd.Stdin = os.Stdin
	if exe.Name == "go" {
		// go says nothing as it compiles, which the first time is a lot.
		if i := slices.Index(args, "-o"); i >= 0 && i+1 < len(args) {
			if runtime.GOOS == "windows" {
				freeOutput(args[i+1])
			}
			// (an archive is built under a name of its own each time.)
			if _, err := os.Stat(args[i+1]); os.IsNotExist(err) && filepath.Ext(args[i+1]) != ".a" {
				fmt.Fprintln(os.Stderr, "gd: compiling "+filepath.Base(args[i+1])+", which can take a few minutes the first time")
			}
		}
	}
	if err := exe.failed(cmd.Run()); err != nil {
		return err
	}
	if exe.Name == "go" && name == "build" {
		Built = buildFlags(cmd.Args[2:])
	}
	return nil
}

func (exe toolchain) Output(args ...string) (string, error) {
	path, err := exe.Lookup()
	if err != nil {
		return "", err
	}
	if debug {
		fmt.Println(path, strings.Join(args, " "))
	}
	cmd, err := exe.command(path, args...)
	if err != nil {
		return "", err
	}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (exe toolchain) CombinedOutput(args ...string) (string, error) {
	path, err := exe.Lookup()
	if err != nil {
		return "", err
	}
	if debug {
		fmt.Println(path, strings.Join(args, " "))
	}
	cmd, err := exe.command(path, args...)
	if err != nil {
		return "", err
	}
	out, err := cmd.CombinedOutput()
	if debug {
		fmt.Println(string(out))
	}
	return strings.TrimSpace(string(out)), err
}

func (exe *toolchain) Lookup() (string, error) {
	return exe.LookupPlatform(runtime.GOOS, runtime.GOARCH)
}

// InstalledVersion returns the dotted numeric version reported by the toolchain
// that will actually be used, ie. "4.7.1" for a `godot --version` of
// "4.7.1.stable.official.abcdef123". [toolchain.Version] is only what gd would
// download; when a user brings their own install (GDTOOLCHAIN=local, or any
// build matching VersionPrefix) it can be a different patch release, and things
// keyed by version — such as where Godot keeps its export templates — have to
// follow the engine in use rather than the version gd wanted. Falls back to
// [toolchain.Version] when the toolchain cannot be found or does not report a
// version.
func (exe *toolchain) InstalledVersion() string {
	path, err := exe.Lookup()
	if err != nil {
		return exe.Version
	}
	out, _, err := exe.reported(path)
	if err != nil {
		return exe.Version
	}
	if version := dottedVersionPrefix(out); version != "" {
		return version
	}
	return exe.Version
}

// dottedVersionPrefix keeps the leading numeric, dot-separated components of a
// reported version, dropping the trailing labels ("4.7.1.stable.official.abc"
// becomes "4.7.1"). Returns "" when there is no leading number.
func dottedVersionPrefix(reported string) string {
	var numbers []string
	for _, field := range strings.Split(strings.TrimSpace(reported), ".") {
		if field == "" || strings.TrimLeft(field, "0123456789") != "" {
			break
		}
		numbers = append(numbers, field)
	}
	return strings.Join(numbers, ".")
}

func (exe *toolchain) LookupPlatform(GOOS, GOARCH string) (string, error) {
	if exe.Path != "" {
		return exe.PathToCommand(), nil // Path is the .app of a darwin app.
	}
	my, err := user.Current()
	if err != nil {
		return "", xray.New(err)
	}
	HOME := my.HomeDir
	GDPATH := os.Getenv("GDPATH")
	if GDPATH == "" && HOME != "" {
		GDPATH = filepath.Join(HOME, "gd")
	}
	ARCH := exe.DownloadARCH[GOARCH]
	if ARCH == "" {
		ARCH = "$(MISSING)"
	}
	OS := strings.ReplaceAll(exe.DownloadOS[GOOS], "$(ARCH)", ARCH)
	if OS == "" {
		OS = "$(MISSING)"
	}
	EXT, ok := exe.DownloadEXT[GOOS]
	if !ok {
		EXT = "$(MISSING)"
	}
	var MaybeUniversal = GOARCH
	if GOOS == "darwin" && exe.DarwinUniversal {
		MaybeUniversal = "universal"
	}
	var variables = strings.NewReplacer(
		"$(VERSION)", exe.Version, "$(ARCH)", ARCH, "$(OS)", OS, "$(GOARCH)", MaybeUniversal, "$(GOOS)", GOOS, "$(HOME)", HOME, "$(GDPATH)", GDPATH, "$(EXT)", EXT,
	)
	var install_dir = filepath.Join(GDPATH, "bin")
	if exe.IsLibrary {
		install_dir = filepath.Join(GDPATH, "lib")
	}
	if dir, ok := exe.Installations[GOOS]; ok {
		install_dir = variables.Replace(dir)
	}
	var name = variables.Replace(exe.Name)
	var install_path = filepath.Join(install_dir, name)
	var EXE string
	if runtime.GOOS == "windows" {
		EXE = ".exe"
	}
	var found = name // in $PATH
	if exe.Alias != "" {
		found = exe.Alias
	}
	if runtime.GOOS == "windows" {
		install_path += ".exe"
	}
	if exe.IsApp && runtime.GOOS == "darwin" {
		install_path += ".app"
	}
	// always prefer the GDPATH-installed version if it matches the expected version.
	if _, err := os.Stat(install_path); err == nil {
		if exe.IsLibrary || exe.Jar {
			exe.Path = install_path
			return install_path, nil
		}
		var exe_path = install_path
		if exe.IsApp && runtime.GOOS == "darwin" {
			exe_path = filepath.Join(install_path, "Contents", "MacOS", name)
		}
		if exe.Name == "godot" && os.Getenv("RUNNING_INSIDE_GODOT") != "" {
			exe.Path = install_path
			return exe.PathToCommand(), nil
		}
		if _, ok, err := exe.reported(exe_path); ok && err == nil {
			exe.Path = install_path
			return exe.PathToCommand(), nil
		}
	}
	// some users (ie. NixOS) don't want things to be automatically installed, they
	// can set their toolchain to local and download/install everything themselves.
	if Local() || GDPATH == "" {
		path, err := exec.LookPath(found)
		if err == nil && exe.Alias != "" {
			// the name is another tool's too (go), which this is not.
			if _, ok, _ := exe.reported(path); !ok {
				err = exec.ErrNotFound
			}
		}
		if err != nil {
			return "", fmt.Errorf(
				"'%v' %s not found in $PATH (required for %v) and automatic-downloads are disabled, please install it, ie. %v",
				name, exe.Version, exe.RequiredFor, exe.DownloadHint,
			)
		}
		exe.Path = path
		return exe.PathToCommand(), nil
	}
	if !exe.IsLibrary && !exe.Jar {
		// if the expected version of the tool is already installed in $PATH, then we can
		// just use it.
		if path, err := exec.LookPath(found); err == nil {
			if _, ok, _ := exe.reported(path); ok || (exe.Version == "" && exe.VersionPrefix == "") {
				if exe.Name == "go" {
					path = outsideModuleCache(path)
				}
				exe.Path = path
				return exe.PathToCommand(), nil
			}
			if exe.Name == "go" {
				if newer := exe.newerGo(path); newer != "" {
					exe.Path = outsideModuleCache(newer)
					return exe.PathToCommand(), nil
				}
			}
		}
	}
	// attempt to automatically download and install the toolchain.
	if exe.Alias != "" && exe.Version == "" {
		return "", fmt.Errorf(
			"'%v' not found in $PATH (required for %v) and gd has no version of it to download yet, please install it, ie. %v",
			found, exe.RequiredFor, exe.DownloadHint,
		)
	}
	url, ok := exe.Downloads[GOOS][GOARCH]
	if !ok {
		url = variables.Replace(exe.DownloadURL)
	}
	if url == "" || strings.Contains(url, "$(MISSING)") {
		if exe.Name == "go" {
			// not one that may get the version that is needed (see newerGo).
			if path, err := exec.LookPath(found); err == nil {
				version, _, _ := exe.reported(path)
				return "", fmt.Errorf("gd: Go %s is needed, and %s is %q, which GOTOOLCHAIN (see go env GOTOOLCHAIN) keeps from downloading a newer one: set that to auto, or install Go %s from %s",
					exe.Version, path, version, exe.Version, "https://go.dev/dl")
			}
		}
		return "", fmt.Errorf(
			"'%v' %s not found in $PATH (required for %v) and no automatic-download is available, please install it, ie. %v",
			name, exe.Version, exe.RequiredFor, exe.DownloadHint,
		)
	}
	if err := os.MkdirAll(install_dir, 0755); err != nil {
		return "", xray.New(err)
	}
	var dest = install_path
	dest += "." + exe.Version + ".download"
	if err := download(name, exe.Version, exe.RequiredFor, exe.DownloadHint, url, dest); err != nil {
		return "", xray.New(err)
	}
	var unzip = variables.Replace(exe.Unzip)
	if exe.Alias != "" {
		unzip = exe.Alias + EXE // the one file of its archive.
	}
	if exe.IsApp && runtime.GOOS == "darwin" {
		unzip = ""
	}
	var kind string
	switch {
	case strings.HasSuffix(url, ".zip"):
		kind = "zip"
	case strings.HasSuffix(url, ".tar.gz"):
		kind = "tar.gz"
	case strings.HasSuffix(url, ".tar.xz"):
		kind = "tar.xz"
	}
	if kind != "" {
		// (Windows looks into each file as it is written, of which zig has 20000.)
		fmt.Fprintf(os.Stderr, "\ngd: installing %s v%s, which can take a few minutes\n", name, exe.Version)
	}
	switch {
	case kind != "" && unzip == "" && !exe.IsApp:
		// the whole archive is the tool (zig is its binary next to its lib
		// directory), which replaces whatever an older version left.
		if err := installArchive(dest, install_dir, kind, install_path+".previous"); err != nil {
			return "", xray.New(err)
		}
		if err := os.Remove(dest); err != nil {
			return "", xray.New(err)
		}
	case kind != "":
		if err := ExtractArchive(dest, install_dir, kind, unzip, kind != "zip" || runtime.GOOS != "darwin" || !exe.IsApp); err != nil {
			return "", xray.New(err)
		}
		if err := os.Remove(dest); err != nil {
			return "", xray.New(err)
		}
	default:
		if err := os.Rename(dest, install_path); err != nil {
			return "", xray.New(err)
		}
	}
	if unzip != "" {
		if err := os.Rename(filepath.Join(install_dir, unzip), install_path); err != nil {
			return "", xray.New(err)
		}
	}
	exe.Path = install_path
	return exe.PathToCommand(), nil
}

// download the named tool from url to dest, resuming whatever an earlier
// attempt left there. required and hint are for the error message, what
// the tool is needed for and where a user could get it themselves.
func download(name, version, required, hint, url, dest string) error {
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY, 0755)
	if err != nil {
		return xray.New(err)
	}
	defer out.Close()
	stat, err := out.Stat()
	if err != nil {
		return xray.New(err)
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return xray.New(err)
	}
	if stat.Size() > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", stat.Size()))
	}
	req.Header.Set("User-Agent", "graphics.gd/cmd/gd")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if stat.Size() == 0 {
			os.Remove(dest) // nothing of it to resume.
		}
		return fmt.Errorf("gd: cannot download %v %v, which is needed for %v: %w\nCheck the internet connection and run gd again, or install it yourself and have it in $PATH: %v", name, version, required, err, hint)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 206:
		if _, err := out.Seek(stat.Size(), io.SeekStart); err != nil {
			return xray.New(err)
		}
	case 416:
		contentRange := resp.Header.Get("Content-Range")
		if contentRange != fmt.Sprintf("bytes */%d", stat.Size()) {
			return fmt.Errorf("unable to resume download of '%v' (required for %v), please delete %v and try again\nGET %s HTTP status: %v", name, required, dest, url, resp.StatusCode)
		}
	default:
		if stat.Size() == 0 {
			os.Remove(dest) // nothing of it to resume.
		}
		return fmt.Errorf(
			"unable to download '%v' (required for %v) and not found in $PATH, please install it, ie. %v\nGET %s HTTP status: %v",
			name, required, hint, url, resp.StatusCode,
		)
	}
	if resp.StatusCode != 416 {
		bar := progressbar.DefaultBytes(
			resp.ContentLength,
			fmt.Sprintf("gd: downloading %s v%s", name, version),
		)
		if _, err := io.Copy(io.MultiWriter(out, bar), resp.Body); err != nil {
			return fmt.Errorf("gd: the download of %v %v stopped: %w\nRun gd again to continue it from where it got to", name, version, err)
		}
	}
	return nil
}
