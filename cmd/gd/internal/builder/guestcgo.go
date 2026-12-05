package builder

import (
	"os"
	"strings"

	"graphics.gd/cmd/gd/internal/tooling"
)

// CgoPackages lists the packages the project at dir depends on, outside the
// Go standard library and graphics.gd itself, that have cgo files when cgo
// is enabled for the hot-reload guest's target (GOOS=wasip1 GOARCH=wasm).
//
// The guest is compiled with CGO_ENABLED=0, where a package with cgo files
// keeps only its non-cgo ones: for go-sqlite3 those are a stub that fails at
// runtime ("Binary was compiled with 'CGO_ENABLED=0', go-sqlite3 requires
// cgo to work"), and for packages without a stub the guest fails to build at
// all. A project that depends on one of them cannot hot reload, so gd builds
// it natively instead.
//
// The function runs go list twice: once with CGO_ENABLED=0 (the guest's actual
// config) to see which packages the guest builds, and once with CGO_ENABLED=1
// (detection config) to see which of those have cgo files. It returns the
// intersection: packages that are in the guest's graph but would have cgo
// files if cgo were enabled. This avoids false positives for projects that
// guard cgo imports with //go:build cgo — those imports are not in the guest's
// graph at all, so the guest builds fine.
//
// graphics.gd's own packages have cgo files too, but every one of them has a
// wasip1 or non-cgo implementation the guest runs instead, so neither they
// nor the standard library count here.
func CgoPackages(dir string) ([]string, error) {
	restore := restoreEnv("GOOS", "GOARCH", "CGO_ENABLED")
	defer restore()
	os.Setenv("GOOS", "wasip1")
	os.Setenv("GOARCH", "wasm")
	list := func(cgo, format string) ([]string, error) {
		os.Setenv("CGO_ENABLED", cgo)
		out, err := tooling.Go.Output("-C", dir, "list", "-deps", "-e", "-f", format, ".")
		if err != nil {
			return nil, err
		}
		var paths []string
		for _, line := range strings.Split(out, "\n") {
			if path := strings.TrimSpace(line); path != "" {
				paths = append(paths, path)
			}
		}
		return paths, nil
	}
	guest, err := list("0", `{{if not .Standard}}{{.ImportPath}}{{end}}`)
	if err != nil {
		return nil, err
	}
	withCgo, err := list("1", `{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}`)
	if err != nil {
		return nil, err
	}
	inGuest := make(map[string]bool, len(guest))
	for _, path := range guest {
		inGuest[path] = true
	}
	var found []string
	for _, path := range withCgo {
		if !inGuest[path] || path == "graphics.gd" || strings.HasPrefix(path, "graphics.gd/") {
			continue
		}
		found = append(found, path)
	}
	return found, nil
}