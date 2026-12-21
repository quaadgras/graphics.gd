//go:build !(windows || (linux && !android) || freebsd || netbsd || openbsd || dragonfly || (darwin && !ios))

package Browser

const overlayWindows = false
