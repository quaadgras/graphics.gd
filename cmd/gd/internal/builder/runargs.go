package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// goBuildFlags are the flags that `go build` accepts and whether each of
// them takes a value (see `go help build`).
var goBuildFlags = map[string]bool{
	"C": true, "a": false, "n": false, "p": true, "race": false, "msan": false,
	"asan": false, "cover": false, "covermode": true, "coverpkg": true,
	"work": false, "x": false, "asmflags": true, "buildmode": true,
	"buildvcs": false, "compiler": true, "gccgoflags": true, "gcflags": true,
	"installsuffix": true, "json": false, "ldflags": true, "linkshared": false,
	"mod": true, "modcacherw": false, "modfile": true, "overlay": true,
	"pgo": true, "pkgdir": true, "tags": true, "trimpath": false,
	"toolexec": true, "o": true,
	"debug-actiongraph": true, "debug-runtime-trace": true, "debug-trace": true,
}

// SplitRunArgs routes the arguments of `gd run` to the command each of them
// is for: the flags of `go build` (along with their values) configure the
// build, everything else is for the engine that runs the project, so that
//
//	gd run -tags debug --quit-after 100 --write-movie out.avi
//
// builds with the debug tag and hands the rest to godot. A package path
// (gd run ./cmd/app) names the main package to build. The set of go build
// flags is small and fixed, the engine's is neither (it grows with each
// release, and a fork may add its own), so the go flags are the ones
// recognised. The two commands share verbosity, which goes to both, and
// where a short flag means something to each (-p) it is the go one. Anything
// from the engine's own "--" (or "++") separator onwards is for the project
// and reaches it untouched.
//
// The build flags come back in the one spelling (-name=value) that the
// builders look for when they fold their own tags and linker flags in.
func SplitRunArgs(args []string) (build, engine []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "++" {
			return build, append(engine, args[i:]...)
		}
		if !strings.HasPrefix(arg, "-") {
			if isPackagePath(arg) {
				// Absolute, so it still names the same package after gd
				// changes directory to the project root to build.
				if abs, err := filepath.Abs(arg); err == nil {
					arg = abs
				}
				build = append(build, arg)
			} else {
				engine = append(engine, arg)
			}
			continue
		}
		// go accepts its flags with either one dash or two.
		name, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if arg == "-v" || arg == "--verbose" {
			build = append(build, "-v")
			engine = append(engine, "--verbose")
			continue
		}
		value, ok := goBuildFlags[name]
		if !ok {
			engine = append(engine, arg)
			continue
		}
		arg = "-" + strings.TrimLeft(arg, "-")
		if value && !inline && i+1 < len(args) {
			i++
			arg += "=" + args[i]
		}
		build = append(build, arg)
	}
	return build, engine
}

// isPackagePath reports whether arg names a package directory for go build
// (gd run ./cmd/app) rather than something for the engine: an existing
// directory named by a relative or absolute path. A path that does not
// exist yet (an engine flag's value, like --write-movie ./out.avi) is not
// one, so it stays with the engine.
func isPackagePath(arg string) bool {
	if !(arg == "." || arg == ".." || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") || filepath.IsAbs(arg)) {
		return false
	}
	info, err := os.Stat(arg)
	return err == nil && info.IsDir()
}

// MainPackage returns the absolute directory of the package that the
// arguments of gd build or gd run name, or "" when they name none.
func MainPackage(args []string) string {
	build, _ := SplitRunArgs(args)
	for _, arg := range build {
		if !strings.HasPrefix(arg, "-") {
			if dir, err := filepath.Abs(arg); err == nil {
				return dir
			}
			return ""
		}
	}
	return ""
}

// AbsolutizePackage rewrites each package-path argument to its absolute
// form, so it still names the same package after gd changes directory to
// the project root to build. Flag values are left alone.
func AbsolutizePackage(args []string) []string {
	out := slices.Clone(args)
	for i := 0; i < len(out); i++ {
		arg := out[i]
		if !strings.HasPrefix(arg, "-") {
			if isPackagePath(arg) {
				if abs, err := filepath.Abs(arg); err == nil {
					out[i] = abs
				}
			}
			continue
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if value, ok := goBuildFlags[name]; ok && value && !inline && i+1 < len(out) {
			i++
		}
	}
	return out
}

// packageLast returns args with the builder's extra flags after the user's
// flags and before any package argument: go build takes flags only before
// the package, so a package named by gd run or gd build must come last.
func packageLast(args []string, extra ...string) []string {
	var flags, packages []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			packages = append(packages, arg)
			continue
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		flags = append(flags, arg)
		if value, ok := goBuildFlags[name]; ok && value && !inline && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(append(flags, extra...), packages...)
}

// userTags takes the -tags flag out of the arguments for go and returns the
// tags with those in base: go keeps only the last -tags that it is given, so
// one that is passed along would replace the tags gd builds with, instead of
// adding to them.
func userTags(base string, args []string) (rest []string, tags string) {
	tags = base
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if name != "-tags" && name != "--tags" {
			rest = append(rest, args[i])
			continue
		}
		if !inline {
			if i++; i == len(args) {
				break
			}
			value = args[i]
		}
		// the last one counts, as it does for go.
		tags = joinTags(base, strings.Join(strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == ' '
		}), ","))
	}
	return rest, tags
}

// splitDeviceRunArgs is [SplitRunArgs] for the targets that `gd run` installs
// and launches on a device, where there is no command line to hand the
// engine's arguments to.
func splitDeviceRunArgs(args []string) (build []string) {
	build, engine := SplitRunArgs(args)
	if len(engine) > 0 {
		fmt.Fprintln(os.Stderr, "gd: ignoring", strings.Join(engine, " "), "— engine arguments cannot be passed to a project launched on a device")
	}
	return build
}
