package gd_test

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"graphics.gd/internal/fastcb"
)

// TestFastcbPatch verifies, when the binary carries the fastcb runtime patch
// (gd build/test applies the cgocall.go overlay), that the hook PCs the
// patched runtime published really are the runtime's fastcb hooks — read-only
// evidence the resident-callback machinery is wired on this platform. Skips
// under plain `go test`, which builds without the overlay.
func TestFastcbPatch(t *testing.T) {
	if !fastcb.Available() {
		t.Skip("fastcb runtime patch not present in this binary")
	}
	want := [4]string{
		"runtime.fastcbSetResident",
		"runtime.fastcbClearResident",
		"runtime.fastcbYield",
		"runtime.fastcbCallC",
	}
	for i, pc := range fastcb.PCs() {
		f := runtime.FuncForPC(pc)
		if f == nil {
			t.Fatalf("hook %d (%s): PC %#x resolves to no function", i, want[i], pc)
		}
		if f.Name() != want[i] || f.Entry() != pc {
			t.Fatalf("hook %d: PC %#x resolves to %s (entry %#x), want %s", i, pc, f.Name(), f.Entry(), want[i])
		}
		t.Logf("fastcb hook %s at %#x (%s/%s)", want[i], pc, runtime.GOOS, runtime.GOARCH)
	}
}

// TestFastcbDirect verifies that both crossings that are written in assembly are
// in use on each platform that has them. Nothing else notices when they are not:
// Android went without for months, at the generic crossing's speed.
func TestFastcbDirect(t *testing.T) {
	if !fastcb.Available() {
		t.Skip("fastcb runtime patch not present in this binary")
	}
	if os.Getenv("GD_NO_FASTENTRY") != "" {
		t.Skip("GD_NO_FASTENTRY is set")
	}
	if strings.HasPrefix(runtime.Version(), "gd") {
		t.Skip("compiler.gd has both in its own runtime, which switches them on by itself")
	}
	var out, in bool
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64", "darwin/arm64", "ios/arm64", "android/arm64":
		out, in = true, true
	case "windows/amd64":
		in = true
	default:
		t.Skipf("not written for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	runOnMain(t, func(t testing.TB) {
		if gotOut, gotIn := fastcb.Direct(); gotOut != out || gotIn != in {
			t.Errorf("calls out are direct: %v, want %v; virtual calls in are direct: %v, want %v", gotOut, out, gotIn, in)
		}
	})
}
