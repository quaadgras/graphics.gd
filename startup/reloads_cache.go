//go:build reloads && !wasip1

package startup

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// reloadsCacheKeeps is how many builds the cache of compiled guests keeps, of
// more than 100MB each.
const reloadsCacheKeeps = 8

// reloadsCacheDir is where guests are kept as they were compiled, so that a
// project that has not changed since opens quickly: "" if there is nowhere.
func reloadsCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "graphics.gd", "reloads")
}

// reloadsTrimCache removes all but the latest builds: nothing else does, and
// each reload adds one.
func reloadsTrimCache(dir string, keep int) {
	type build struct {
		path string
		info fs.FileInfo
	}
	var builds []build
	paths, _ := filepath.Glob(filepath.Join(dir, "wazero-*", "*"))
	for _, path := range paths {
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			builds = append(builds, build{path, info})
		}
	}
	slices.SortFunc(builds, func(a, b build) int { return b.info.ModTime().Compare(a.info.ModTime()) })
	for _, old := range builds[min(keep, len(builds)):] {
		os.Remove(old.path)
	}
}
