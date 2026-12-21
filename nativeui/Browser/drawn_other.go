//go:build !(((linux && !android) || freebsd || netbsd || openbsd || dragonfly) && cgo)

package Browser

// drawnPlatform reports whether pages are drawn by Godot here.
func drawnPlatform() bool { return false }
