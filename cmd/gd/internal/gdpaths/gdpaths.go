package gdpaths

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	Bin string
	Lib string
)

func init() {
	GDPATH := os.Getenv("GDPATH")
	whoami, err := user.Current()
	if GDPATH == "" && err == nil {
		GDPATH = filepath.Join(whoami.HomeDir, "gd")
	}
	Bin = filepath.Join(GDPATH, "bin")
	Lib = filepath.Join(GDPATH, "lib")
	// The graphics.gd addon installs Go in GDPATH, for a machine that had
	// none: an editor that was started by itself runs gd without it in the
	// PATH, where it goes last, behind any Go that is installed otherwise.
	goBin := filepath.Join(GDPATH, "go", "bin")
	name := "go"
	if runtime.GOOS == "windows" {
		name = "go.exe"
	}
	if _, err := os.Stat(filepath.Join(goBin, name)); err == nil && !slices.Contains(filepath.SplitList(os.Getenv("PATH")), goBin) {
		os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+goBin)
	}
}

// EditorSettings returns the file Godot keeps the editor's settings in,
// for the given version of the engine (which names it by its minor version).
func EditorSettings(version string) (string, bool) {
	if parts := strings.SplitN(version, ".", 3); len(parts) >= 2 {
		version = parts[0] + "." + parts[1]
	}
	name := "editor_settings-" + version + ".tres"
	switch runtime.GOOS {
	case "linux", "android": // on-device (Termux) the editor is the linuxbsd build.
		config := os.Getenv("XDG_CONFIG_HOME")
		if config == "" {
			config = filepath.Join(os.Getenv("HOME"), ".config")
		}
		return filepath.Join(config, "godot", name), true
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), "Godot", name), true
	case "darwin":
		return filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "Godot", name), true
	}
	return "", false
}

// ExportTemplates returns the directory where Godot keeps the export
// templates for the given version of the engine.
func ExportTemplates(version string) (string, bool) {
	switch runtime.GOOS {
	case "linux":
		return filepath.Join(os.Getenv("HOME"), ".local", "share", "godot", "export_templates", version+".stable"), true
	case "android":
		// On-device (Termux) the exporting editor is the static musl
		// (linuxbsd) build, which reads the XDG data dir under Termux's HOME.
		return filepath.Join(os.Getenv("HOME"), ".local", "share", "godot", "export_templates", version+".stable"), true
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), "Godot", "export_templates", version+".stable"), true
	case "darwin":
		return filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "Godot", "export_templates", version+".stable"), true
	}
	return "", false
}

// AndroidSDK returns the directory where Godot expects an Android SDK, when
// neither the editor's settings nor ANDROID_HOME name another (since 4.8, it
// is where Godot installs one itself).
func AndroidSDK() (string, bool) {
	switch runtime.GOOS {
	case "linux", "android": // on-device (Termux) the editor is the linuxbsd build.
		data := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) { // Godot ignores a relative one.
			data = filepath.Join(os.Getenv("HOME"), ".local", "share")
		}
		return filepath.Join(data, "godot", "android-sdk"), true
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), "Godot", "android-sdk"), true
	case "darwin":
		return filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "Godot", "android-sdk"), true
	}
	return "", false
}
