package tooling

var Godot = toolchain{
	Name:          "godot",
	Version:       "4.8",
	VersionFlags:  []string{"--version"},
	VersionPrefix: "4.8.", // any 4.8.x install is acceptable, see [toolchain.InstalledVersion].
	DownloadHint:  "https://godotengine.org/download",
	DownloadURL:   "https://github.com/godotengine/godot/releases/download/$(VERSION)-stable/Godot_v$(VERSION)-stable_$(OS).zip",
	DownloadOS:    map[string]string{"windows": "win64.exe", "linux": "linux.$(ARCH)", "darwin": "macos.$(ARCH)"}, // one for each architecture since Godot 4.8,
	DownloadARCH:  map[string]string{"amd64": "x86_64", "arm64": "arm64"},
	Unzip:         "Godot_v$(VERSION)-stable_$(OS)",
	IsApp:         true,
	RequiredFor:   "graphics",

	ConvertArguments: map[string]string{
		"-v":       "--verbose",
		"-x":       "",
		"-gcflags": "",
	},
}

var LLVM = toolchain{
	Name:          "llvm",
	Version:       "21.1.8",
	VersionFlags:  []string{"clang", "--version"},
	VersionPrefix: "clang version 21.",
	DownloadURL:   "https://release.graphics.gd/llvm.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:   map[string]string{"linux": "", "windows": ".exe", "darwin": ""},
	RequiredFor:   "linking iOS and macOS builds",
	DownloadHint:  "unset GOTOOLCHAIN=local (or GDTOOLCHAIN=local) to have gd download its build of the LLVM tools",
}

var Zig = toolchain{
	Name:         "zig",
	Version:      "0.17.1",
	VersionFlags: []string{"version"},
	DownloadHint: "https://ziglang.org/download/",
	DownloadURL:  "https://ziglang.org/download/$(VERSION)/zig-$(ARCH)-$(OS)-$(VERSION)$(EXT)",
	// zig's linux binaries are statically linked (musl), so the linux download
	// also runs on the Android kernel under Termux.
	DownloadOS:   map[string]string{"windows": "windows", "darwin": "macos", "linux": "linux", "android": "linux"},
	DownloadARCH: map[string]string{"amd64": "x86_64", "arm64": "aarch64"},
	DownloadEXT:  map[string]string{"windows": ".zip", "darwin": ".tar.xz", "linux": ".tar.xz", "android": ".tar.xz"},
	RequiredFor:  "cross-compiling",
}

var Go = toolchain{
	Name:          "go",
	VersionFlags:  []string{"version"},
	Version:       "1.27.0",
	DownloadHint:  "https://go.dev/dl/",
	VersionPrefix: "go version go1.27.",
	RequiredFor:   "compiling",

	ConvertArguments: map[string]string{
		"--verbose": "-v",
	},
}

// Compiler is compiler.gd (https://compiler.gd), the Go toolchain that
// compiles a program for the engine itself (GOOS=godot): one go command,
// which carries its standard library (unpacked in $GDPATH/std). It is
// installed under another name than the stock go command's.
//
// Its version is the commit of compiler.gd that it was built from, which
// the command reports (go env GDREVISION) and its download is named by: the
// one that this gd was made with, since the program's host is compiled
// from both. One built in a source tree ("devel") is taken as it is.
var Compiler = toolchain{
	Name:          "compiler.gd",
	Alias:         "go",
	VersionFlags:  []string{"env", "GDREVISION"},
	Version:       CompilerRevision,
	VersionPrefix: "devel",
	DownloadHint:  "https://compiler.gd",
	DownloadURL:   "https://download.compiler.gd/gd-$(GOOS)-$(GOARCH)-$(VERSION)$(EXT)",
	DownloadEXT:   map[string]string{"linux": ".tar.gz", "darwin": ".tar.gz", "windows": ".zip"},
	RequiredFor:   "compiling for GOOS=godot",

	// its version is not one that the go command finds a toolchain for.
	Env: []string{"GOTOOLCHAIN=local"},

	ConvertArguments: map[string]string{
		"--verbose": "-v",
	},
}

// CompilerRevision is the commit of compiler.gd's release branch that
// [Compiler] is of. (None with GDREVISION is published yet: until one is
// named here, only a compiler.gd built from source is found.)
var CompilerRevision = ""

var Velopack = toolchain{
	Name:          "vpk",
	Version:       "0.0.1298",
	VersionFlags:  []string{"--help"},
	VersionPrefix: "Description:\n  Velopack CLI 0.0.1298,",
	RequiredFor:   "self-updating-bundles",
}

var AndroidPackageSigner = toolchain{
	Name:         "apksigner",
	Version:      "0.9",
	VersionFlags: []string{"--version"},
	DownloadURL:  "https://release.graphics.gd/apksigner.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:  map[string]string{"linux": "", "windows": ".exe", "darwin": ""},
	RequiredFor:  "building the .apk",
}

var AndroidDebugBridge = toolchain{
	Name:            "adb",
	Version:         "1.0.41",
	VersionFlags:    []string{"--version"},
	VersionPrefix:   "Android Debug Bridge version 1.0.41",
	DownloadURL:     "https://release.graphics.gd/adb.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:     map[string]string{"linux": "", "windows": ".zip", "darwin": ""},
	RequiredFor:     "launching the project on a connected android device",
	DarwinUniversal: true,
}

var UltimatePackerForExecutables = toolchain{
	Name:          "upx",
	Version:       "5.0.2",
	VersionFlags:  []string{"--version"},
	VersionPrefix: "upx 5.0.2",
	DownloadHint:  "https://github.com/upx/upx/releases/latest",
	Downloads: map[string]map[string]string{
		"windows": {
			"amd64": "https://github.com/upx/upx/releases/download/v$(VERSION)/upx-$(VERSION)-win64.zip",
		},
	},
	DownloadURL:  "https://github.com/upx/upx/releases/download/v$(VERSION)/upx-$(VERSION)-$(ARCH)_$(OS).zip",
	DownloadOS:   map[string]string{"linux": "linux"},
	DownloadARCH: map[string]string{"amd64": "amd64", "arm64": "arm64"},
	RequiredFor:  "minifying builds",
}

var AndroidPackageKitTool = toolchain{
	Name:          "apktool",
	Version:       "2.12.1",
	VersionPrefix: "2.12.1-",
	VersionFlags:  []string{"v"},
	DownloadURL:   "https://release.graphics.gd/apktool.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:   map[string]string{"linux": "", "windows": ".exe", "darwin": ""},
	RequiredFor:   "converting the exported .apk into an .aab",
}

var AndroidAssetPackagingTool = toolchain{
	Name:            "aapt2",
	Version:         "2.19-android-13.0.0_r6",
	VersionPrefix:   "Android Asset Packaging Tool (aapt) 2.",
	VersionFlags:    []string{"version"},
	DownloadURL:     "https://release.graphics.gd/aapt2.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:     map[string]string{"linux": "", "windows": ".exe", "darwin": ""},
	RequiredFor:     "converting the exported .apk into an .aab",
	DarwinUniversal: true,
}

var BundleTool = toolchain{
	Name:         "bundletool",
	Version:      "1.18.3",
	VersionFlags: []string{"version"},
	DownloadURL:  "https://release.graphics.gd/bundletool.$(GOOS).$(GOARCH)$(EXT)",
	DownloadEXT:  map[string]string{"linux": "", "windows": ".exe", "darwin": ""},
	RequiredFor:  "converting the exported .apk into an .aab",
}

var Android = toolchain{
	Name:        "android.jar",
	DownloadURL: "https://release.graphics.gd/android.jar",
	RequiredFor: "converting the exported .apk into an .aab",
	IsLibrary:   true,
}

var LibGodotEditor = toolchain{
	Name:        "libgodot.$(GOOS).editor.$(GOARCH).$(EXT)",
	DownloadURL: "https://release.graphics.gd/libgodot.$(GOOS).editor.$(GOARCH).$(EXT)",
	DownloadEXT: map[string]string{"glibc": "a", "linux": "a", "windows": "lib", "darwin": "a"},
	RequiredFor: "launching the editor on musl systems",
	IsLibrary:   true,
}

var LibGodot = toolchain{
	Name:        "libgodot.$(GOOS).$(GOARCH).$(EXT)",
	DownloadURL: "https://release.graphics.gd/libgodot.$(GOOS).$(GOARCH).$(EXT)",
	DownloadEXT: map[string]string{"glibc": "a", "linux": "a", "windows": "lib", "darwin": "a"},
	RequiredFor: "musl systems & single binaries",
	IsLibrary:   true,
}

var ListDynamicDependencies = toolchain{
	Name:        "ldd",
	RequiredFor: "musl detection",
}
