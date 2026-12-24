//go:build android

package startup

import (
	"os"
	"testing"

	"graphics.gd/startup/internal/testoutput"
)

// androidTestTimeout bounds the suite once the test main runs. A good run
// takes seconds; without a bound, a frozen suite printed nothing for the
// runner's whole 8 minutes and left no goroutine stacks behind. With one,
// testing's own alarm panics ("test timed out after …") and the runtime
// dumps every goroutine to stderr, which the pipe below forwards to logcat
// like any other test output — `gd test` then reports the freeze with its
// stacks instead of waiting for the deadline. Keep in sync with
// androidTestTimeout in cmd/gd/internal/builder/android.go, which reports
// the same value when it sees the panic. A freeze before the test main
// runs (engine startup, FirstFrame) never starts the alarm; the runner's
// deadline path covers that with a native thread dump.
const androidTestTimeout = "3m"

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
	os.Args = []string{"gdtest", "-test.v", "-test.timeout=" + androidTestTimeout}

	// println goes to logd (tag "Go") and, on android too, to file
	// descriptor 2, which Redirect therefore keeps open and out of the pipe.
	_ = testoutput.Redirect(func(line string) { println(line) })
}
