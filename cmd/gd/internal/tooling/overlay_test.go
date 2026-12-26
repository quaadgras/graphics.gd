package tooling

import (
	"slices"
	"testing"
)

func TestBuildFlags(t *testing.T) {
	got := buildFlags([]string{"-gcflags=a/...=-N -l", "-tags", "editor,reloads", "-overlay=x.json", "-v", "-buildmode=c-shared", "-o", "out dir/x.dll", "./cmd/app"})
	want := []string{"-gcflags=a/...=-N -l", "-tags=editor,reloads", "-overlay=x.json", "-v", "-buildmode=c-shared"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
