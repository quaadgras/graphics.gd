//go:build !windows

package tooling

import "os"

func linkDirectory(target, link string) error { return os.Symlink(target, link) }
