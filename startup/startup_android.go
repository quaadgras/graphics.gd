//go:build android

package startup

import (
	"os"
	"testing"

	"graphics.gd/startup/internal/testoutput"
)

// prepareTestOutput routes the test binary's stdout/stderr to android logcat via
// the Go runtime's own logging (tag "Go"), which writes straight to logd and so
// is reliable regardless of the (link-time stub) liblog — calling
// __android_log_write directly is unreliable on some images, e.g. Waydroid.
// `gd test` reads the result back with `adb logcat -s Go:E -v raw`.
//
// Called once, before the test main is spawned, with the engine initialised.
func prepareTestOutput() {
	if !testing.Testing() {
		return
	}
	// The app's process args are android's, not test flags; reset to a clean
	// verbose invocation so the whole suite runs.
	os.Args = []string{"gdtest", "-test.v"}

	// println goes to logd (tag "Go") and, on android too, to file
	// descriptor 2, which Redirect therefore keeps open and out of the pipe.
	_ = testoutput.Redirect(func(line string) { println(line) })
}
