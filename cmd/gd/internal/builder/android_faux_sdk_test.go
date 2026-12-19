package builder

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Godot 4.8's AndroidSDKManager::_is_android_sdk_setup requires every
// ANDROID_SDK_PACKAGES entry with required=true to exist, and export
// validation fails without them. The faux SDK must provide all of them,
// with apksigner under build-tools/36.1.0.
func TestFauxSDKBuildToolsVersion(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("default SDK path is only HOME/Android/Sdk on linux")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GDPATH", filepath.Join(home, "gd"))
	if err := setupHostExportTools(filepath.Join(home, "debug.keystore")); err != nil {
		t.Fatal(err)
	}
	sdk := filepath.Join(home, "Android", "Sdk")
	for _, pkg := range androidSDKRequiredPackages {
		if _, err := os.Stat(filepath.Join(sdk, pkg)); err != nil {
			t.Errorf("faux SDK missing required package %q: %v", pkg, err)
		}
	}
	// Lstat: the entry is a symlink to GDPATH/bin/apksigner, which is only
	// populated by a real export, so Stat would follow a dangling link.
	if _, err := os.Lstat(filepath.Join(sdk, "build-tools", "36.1.0", "apksigner")); err != nil {
		t.Errorf("faux SDK has no build-tools/36.1.0/apksigner: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sdk, "build-tools", "35")); !os.IsNotExist(err) {
		t.Errorf("faux SDK still creates build-tools/35")
	}
}

// A faux SDK created before the required packages were added (only
// platform-tools and build-tools/35) must be upgraded in place.
func TestFauxSDKUpgradesOldLayout(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("default SDK path is only HOME/Android/Sdk on linux")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	gdpath := filepath.Join(home, "gd")
	t.Setenv("GDPATH", gdpath)
	sdk := filepath.Join(home, "Android", "Sdk")
	if err := os.MkdirAll(filepath.Join(sdk, "platform-tools"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sdk, "build-tools", "35"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(gdpath, "bin", "adb"), filepath.Join(sdk, "platform-tools", "adb")); err != nil {
		t.Fatal(err)
	}
	if err := setupHostExportTools(filepath.Join(home, "debug.keystore")); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range androidSDKRequiredPackages {
		if _, err := os.Stat(filepath.Join(sdk, pkg)); err != nil {
			t.Errorf("upgraded faux SDK missing required package %q: %v", pkg, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(sdk, "build-tools", "36.1.0", "apksigner")); err != nil {
		t.Errorf("upgraded faux SDK has no build-tools/36.1.0/apksigner: %v", err)
	}
}
