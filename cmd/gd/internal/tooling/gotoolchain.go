package tooling

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

// newerGo returns a go command of the version that gd needs, for a machine
// that has an earlier one at path, which gets another version of itself when
// it is asked to (GOTOOLCHAIN, since Go 1.21): go install graphics.gd/cmd/gd
// does, as graphics.gd's go.mod asks it to, and gd is then run by the same
// earlier go, which has no go.mod to go by in a new project. It returns "" if
// the user has go keep to the version that it is.
func (exe *toolchain) newerGo(path string) string {
	setting, err := exec.Command(path, "env", "GOTOOLCHAIN").Output()
	if err != nil {
		return ""
	}
	if mode := strings.TrimSpace(string(setting)); mode != "auto" && !strings.HasSuffix(mode, "+auto") {
		return ""
	}
	// the one that gd was built with is on this machine already.
	version := runtime.Version()
	if !strings.HasPrefix("go version "+version, exe.VersionPrefix) || strings.ContainsAny(version, " -") {
		version = "go" + exe.Version
	}
	was, had := os.LookupEnv("GOTOOLCHAIN")
	os.Setenv("GOTOOLCHAIN", version+"+auto")
	if _, ok, err := exe.reported(path); !ok || err != nil {
		if os.Unsetenv("GOTOOLCHAIN"); had {
			os.Setenv("GOTOOLCHAIN", was)
		}
		return ""
	}
	return path
}

// outsideModuleCache returns the path of the go command that the one at
// path runs, when that is one that it downloaded: those are kept in the module
// cache, and go build refuses to replace a file of anything in there
// (-overlay), which is how gd patches the runtime and the compiler. The
// go command is run through a link to it from gd's own directory instead,
// which it takes for where it is. Any other is returned as it is.
func outsideModuleCache(path string) string {
	out, err := exec.Command(path, "env", "-json", "GOROOT", "GOMODCACHE", "GOVERSION").Output()
	if err != nil {
		return path
	}
	var env struct{ GOROOT, GOMODCACHE, GOVERSION string }
	if json.Unmarshal(out, &env) != nil || env.GOMODCACHE == "" || env.GOVERSION == "" ||
		!strings.HasPrefix(env.GOROOT, env.GOMODCACHE+string(filepath.Separator)) {
		return path
	}
	link := filepath.Join(gdpaths.Lib, "go", filepath.Base(env.GOROOT))
	command := filepath.Join(link, "bin", filepath.Base(path))
	if !sameDirectory(link, env.GOROOT) {
		if os.MkdirAll(filepath.Dir(link), 0o755) != nil {
			return path
		}
		os.Remove(link) // one to a module cache that is gone.
		if linkDirectory(env.GOROOT, link) != nil && !sameDirectory(link, env.GOROOT) {
			return path
		}
	}
	if _, err := os.Stat(command); err != nil {
		return path
	}
	// what runs this gd may have said where its go is (go tool does).
	os.Setenv("GOROOT", link)
	// and what looks for go by itself is to build with the same one.
	os.Setenv("PATH", filepath.Dir(command)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return command
}

func sameDirectory(a, b string) bool {
	one, err := os.Stat(a)
	if err != nil {
		return false
	}
	two, err := os.Stat(b)
	return err == nil && os.SameFile(one, two)
}
