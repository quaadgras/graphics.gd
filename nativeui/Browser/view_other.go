//go:build !(((linux && !android) || freebsd || netbsd || openbsd || dragonfly) && cgo) && !windows && !(darwin && cgo) && !android && !js

package Browser

const pumpedByFrames = false

func open(func(event), pageSetup) (view, error) { return nil, errUnavailable }

func service() {}

// Serve's origin, which nothing serves here.
func serveRoot() string { return "https://app.localhost/" }
