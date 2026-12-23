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
	t.Setenv("XDG_DATA_HOME", "")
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
	t.Setenv("XDG_DATA_HOME", "")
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

// Godot 4.8 looks for an SDK in its own data directory, unless its settings
// or ANDROID_HOME name another: on a machine without any SDK the faux one has
// to be there, and still where Godot looked before 4.8, which is what the
// settings carried over from an older Godot name.
func TestFauxSDKWhereGodotLooks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the paths are those of linux")
	}
	for name, xdg := range map[string]string{"HOME": "", "XDG_DATA_HOME": t.TempDir(), "relative XDG_DATA_HOME": "data"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GDPATH", filepath.Join(home, "gd"))
			t.Setenv("XDG_DATA_HOME", xdg)
			data := filepath.Join(home, ".local", "share")
			if filepath.IsAbs(xdg) {
				data = xdg
			}
			for range 2 { // again, as for a second build.
				if err := setupHostExportTools(filepath.Join(home, "debug.keystore")); err != nil {
					t.Fatal(err)
				}
				for _, sdk := range []string{filepath.Join(data, "godot", "android-sdk"), filepath.Join(home, "Android", "Sdk")} {
					for _, pkg := range append([]string{fauxSDKMarker}, androidSDKRequiredPackages...) {
						if _, err := os.Stat(filepath.Join(sdk, pkg)); err != nil {
							t.Errorf("faux SDK missing %q: %v", pkg, err)
						}
					}
					for _, tool := range []string{"platform-tools/adb", "build-tools/36.1.0/apksigner"} {
						if _, err := os.Lstat(filepath.Join(sdk, tool)); err != nil {
							t.Errorf("faux SDK missing %q: %v", tool, err)
						}
					}
				}
			}
		})
	}
}

// A real SDK is left as it is, wherever it is, and does not keep the faux one
// from the other place.
func TestFauxSDKLeavesRealSDK(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the paths are those of linux")
	}
	places := []string{".local/share/godot/android-sdk", "Android/Sdk"}
	for i, place := range places {
		t.Run(place, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GDPATH", filepath.Join(home, "gd"))
			t.Setenv("XDG_DATA_HOME", "")
			tools := filepath.Join(home, place, "platform-tools")
			if err := os.MkdirAll(tools, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tools, "adb"), []byte("real"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := setupHostExportTools(filepath.Join(home, "debug.keystore")); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(tools, "adb")); err != nil || string(data) != "real" {
				t.Errorf("adb of a real SDK was replaced: %q, %v", data, err)
			}
			if entries, _ := os.ReadDir(filepath.Join(home, place)); len(entries) != 1 {
				t.Errorf("a real SDK was added to: %v", entries)
			}
			if _, err := os.Stat(filepath.Join(home, places[1-i], fauxSDKMarker)); err != nil {
				t.Errorf("no faux SDK beside a real one: %v", err)
			}
		})
	}
}
