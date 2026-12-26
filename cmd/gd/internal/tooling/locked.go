package tooling

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// freeOutput has go be able to replace what it is about to build at path.
// Windows does not let a library that a program has open be written to or
// deleted, only renamed, so go renames it to path~ first, which it cannot do
// when a program has that one open as well: a game that is still running from
// the build before the last. That one is given a name that nothing has, and
// those that no program has open any more are deleted.
func freeOutput(path string) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	// still named as what git ignores (*.dll~).
	aside := func(i int) string { return fmt.Sprintf("%s.%d%s~", base, i, ext) }
	const most = 32
	for i := range most {
		os.Remove(aside(i))
	}
	if err := os.Remove(path + "~"); err == nil || os.IsNotExist(err) {
		return
	}
	for i := range most {
		if _, err := os.Lstat(aside(i)); os.IsNotExist(err) {
			os.Rename(path+"~", aside(i)) // go says what is wrong if this fails.
			return
		}
	}
}
