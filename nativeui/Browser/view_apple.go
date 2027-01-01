//go:build darwin && cgo

package Browser

// #cgo ios CFLAGS: -DBV_IOS
import "C"

// AppKit and UIKit run on the main thread's run loop, which Godot runs.
const pumpedByFrames = false

func platformCheck() error { return nil }

// Apple's views are always windows of their own.
const offscreen = false

func startCompositor() {}
func tickCompositor()  {}

// macOS has WKWebView: no browser of the Chromium family is run.

func useChrome() bool {
	if !cTried {
		cTried = true
		cErr = cInit()
	}
	return false
}
func chromeActive() bool { return false }
func chromeService()     {}

var firefoxChosen bool

func firefoxFind() string { return "" }
func firefoxActive() bool { return false }
func firefoxService()     {}
func openFirefox(report func(event), page pageSetup) (view, error) {
	return nil, errUnavailable
}
func openChrome(report func(event), page pageSetup) (view, error) {
	return nil, errUnavailable
}

func openOffscreen(func(event), string) (view, error) { panic("unreachable") }

// On Apple's systems WebKit loads media itself, whatever its URL's scheme.
func needsMedia() bool { return false }
func addMedia(C.int)   {}

// bodiesCrash is whether asking for a body with a Blob in it ends the
// program: here it has none.
const bodiesCrash = false

// printsItself is whether window.print does something: WebKit leaves it to the program.
const printsItself = false
