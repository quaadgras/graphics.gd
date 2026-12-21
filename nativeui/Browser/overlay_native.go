//go:build windows || (linux && !android) || freebsd || netbsd || openbsd || dragonfly || (darwin && !ios)

package Browser

// overlayWindows is true where the overlay is a window of its own over
// the page.
const overlayWindows = true
