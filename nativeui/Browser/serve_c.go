//go:build ((linux && !android) || freebsd || netbsd || openbsd || dragonfly || darwin) && cgo

package Browser

// Serve's origin: WebKit's views have a scheme of their own.
func serveRoot() string { return "gd://app/" }
