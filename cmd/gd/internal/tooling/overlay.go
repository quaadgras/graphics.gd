package tooling

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
)

// Overlay names Go files for the go command to build with that are not where
// they are named (see go help build, -overlay): the generated files of the
// project, which are not stored in it. They are added to whatever overlay a
// build has of its own.
var Overlay map[string]string

// overlaid returns the arguments of a go command with the files of Overlay
// added: to the overlay the arguments name, or else as one of their own.
func overlaid(args []string) []string {
	if len(Overlay) == 0 || len(args) == 0 {
		return args
	}
	switch args[0] {
	case "build", "test", "run", "install", "list", "vet":
	default:
		return args
	}
	replace := maps.Clone(Overlay)
	result := make([]string, 0, len(args)+1)
	var kept []string // the arguments, with "" where the overlay goes
	found := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var given string
		switch {
		case strings.HasPrefix(arg, "-overlay="):
			given = strings.TrimPrefix(arg, "-overlay=")
		case arg == "-overlay" && i+1 < len(args):
			i++
			given = args[i]
		default:
			kept = append(kept, arg)
			continue
		}
		var theirs struct{ Replace map[string]string }
		if data, err := os.ReadFile(given); err == nil && json.Unmarshal(data, &theirs) == nil {
			maps.Copy(replace, theirs.Replace)
		}
		if !found {
			kept = append(kept, "")
			found = true
		}
	}
	if !found {
		kept = append([]string{args[0], ""}, kept[1:]...)
	}
	blob, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return args
	}
	// named after what it says: a build that runs beside this one has its
	// own, and the same build again has this one.
	sum := sha256.Sum256(blob)
	file := filepath.Join(gdpaths.Lib, "overlay", "merged."+hex.EncodeToString(sum[:8])+".json")
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil || os.WriteFile(file, blob, 0o644) != nil {
		return args
	}
	for _, arg := range kept {
		if arg == "" {
			arg = "-overlay=" + file
		}
		result = append(result, arg)
	}
	return result
}

// SetOverlay has the go commands that gd runs from now on, and those of the
// programs it starts (an editor that builds the project again), build with
// the files of the overlay, which is kept under the name: one for each
// project. A project with none has an empty one, for the files that it may
// have later.
func SetOverlay(name string, replace map[string]string) {
	Overlay = replace
	if replace == nil {
		replace = map[string]string{}
	}
	blob, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return
	}
	path := filepath.Join(gdpaths.Lib, "overlay", name+".json")
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil || os.WriteFile(path, blob, 0o644) != nil {
		return
	}
	// GOFLAGS is not for a flag it has already.
	if !strings.Contains(os.Getenv("GOFLAGS"), "-overlay") {
		AddGoFlag("-overlay=" + path)
	}
}

// Built has the flags of the last go build that succeeded, for a go list that
// is to find what it compiled in the build cache.
var Built []string

// buildFlags returns the flags among the arguments of a go build, but for
// the one that names its output, which is not one of go list's.
func buildFlags(args []string) []string {
	var flags []string
	for i := 0; i < len(args); i++ {
		name, _, inline := strings.Cut(args[i], "=")
		if !strings.HasPrefix(name, "-") {
			continue // the package.
		}
		name = "-" + strings.TrimLeft(name, "-")
		flag := args[i]
		if !inline {
			switch name {
			case "-o", "-tags", "-overlay", "-gcflags", "-ldflags", "-asmflags", "-buildmode", "-mod", "-modfile", "-p", "-pgo", "-pkgdir", "-toolexec":
				if i++; i == len(args) {
					return flags
				}
				flag += "=" + args[i]
			}
		}
		if name != "-o" {
			flags = append(flags, flag)
		}
	}
	return flags
}
