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
// graphics.gd's own packages have cgo files too, but every one of them has a
// wasip1 or non-cgo implementation the guest runs instead, so neither they
// nor the standard library count here.
func CgoPackages(dir string) ([]string, error) {
	restore := restoreEnv("GOOS", "GOARCH", "CGO_ENABLED")
	defer restore()
	os.Setenv("GOOS", "wasip1")
	os.Setenv("GOARCH", "wasm")
	os.Setenv("CGO_ENABLED", "1")
	out, err := tooling.Go.Output("-C", dir, "list", "-deps", "-e", "-f", `{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}`, ".")
	if err != nil {
		return nil, err
	}
	var found []string
	for _, line := range strings.Split(out, "\n") {
		path := strings.TrimSpace(line)
		if path == "" || path == "graphics.gd" || strings.HasPrefix(path, "graphics.gd/") {
			continue
		}
		found = append(found, path)
	}
	return found, nil
}