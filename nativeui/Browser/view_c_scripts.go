//go:build (((linux && !android) || freebsd || netbsd || openbsd || dragonfly) && cgo) || (darwin && cgo)

package Browser

// errScripts is non-nil where pages can't run Go's scripts or send it messages.
var errScripts error
