package project

import (
	"path/filepath"
	"testing"
)

func TestApplyMainDirectory(t *testing.T) {
	wd := t.TempDir()
	restore := func() {
		MainDirectory, Name, GraphicsDirectory, ReleasesDirectory, Shared = "", "", "", "", false
	}
	defer restore()
	for _, test := range []struct {
		main, wantName, wantGraphics, wantReleases string
		wantShared                                 bool
	}{
		{main: "", wantShared: true},
		{main: wd, wantShared: true},
		{main: filepath.Join(wd, "cmd", "app"), wantName: "app", wantGraphics: filepath.Join(wd, "cmd", "app", "graphics"), wantReleases: filepath.Join(wd, "cmd", "app", "releases")},
		{main: filepath.Join(wd, "..", "other"), wantShared: true},
	} {
		MainDirectory, Name, GraphicsDirectory, ReleasesDirectory, Shared = test.main, "", "", "", true
		applyMainDirectory(wd)
		if Name != test.wantName || GraphicsDirectory != test.wantGraphics || ReleasesDirectory != test.wantReleases || Shared != test.wantShared {
			t.Errorf("applyMainDirectory(%q) = %q, %q, %q, %v; want %q, %q, %q, %v", test.main, Name, GraphicsDirectory, ReleasesDirectory, Shared, test.wantName, test.wantGraphics, test.wantReleases, test.wantShared)
		}
	}
}
