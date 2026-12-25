package builder

import (
	"archive/zip"
	"embed"
	_ "embed"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/mdp/qrterminal/v3"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

var (
	//go:embed bundled/ios/Info.plist
	info_plist string

	// ios_sdk is a manually prepared "IOS SDK" designed to support cross-compilation of Go/Godot code to arm64-ios targets using "zig cc".
	// the SDK was constructed by adding each undefined symbol / missing library observed from compilation/linking errors into .tbd files
	// placed in the expected location.
	//
	//go:embed bundled/ios
	ios_sdk embed.FS
)

// swiftForceLoadStubs defines Swift FORCE_LOAD symbols for static-only libraries
// that exist in the Xcode toolchain but NOT as dylibs on the iOS device.
// All other Swift overlay FORCE_LOAD symbols are resolved via .tbd stubs in
// bundled/ios/lib/ which create proper LC_LOAD_DYLIB entries.
// platformVersionStub is the compiler-rt builtin that @available() checks
// call, for links that zig's driver (which would supply it) is not part of.
const platformVersionStub = `
// compiler-rt builtin: used by @available() checks in ObjC/Swift code.
// Normally statically linked by the compiler driver from libclang_rt.
#include <stdint.h>
extern int sysctlbyname(const char *, void *, unsigned long *, void *, unsigned long);
extern int32_t __isPlatformVersionAtLeast(uint32_t platform, uint32_t major, uint32_t minor, uint32_t subminor) {
    // Compare the requested version against the device's ACTUAL OS version.
    // Returning 1 unconditionally makes every @available() check pass, so on
    // an older device (e.g. iOS 16) code guarded by @available(iOS 17, *) —
    // as Godot's SwiftUI iOS app shell has — runs and calls symbols absent on
    // that OS, crashing (EXC_BAD_ACCESS at 0x0 in SwiftUI/AttributeGraph).
    (void)platform; (void)subminor;
    char ver[64];
    unsigned long len = sizeof ver;
    if (sysctlbyname("kern.osproductversion", ver, &len, 0, 0) != 0) {
        return 1; // fail open: query failed, assume new enough
    }
    uint32_t dmaj = 0, dmin = 0;
    const char *p = ver;
    while (*p >= '0' && *p <= '9') dmaj = dmaj * 10 + (uint32_t)(*p++ - '0');
    if (*p == '.') { p++; while (*p >= '0' && *p <= '9') dmin = dmin * 10 + (uint32_t)(*p++ - '0'); }
    if (dmaj != major) return dmaj > major;
    return dmin >= minor;
}

`

const swiftForceLoadStubs = `
void* _swift_FORCE_LOAD_$_swiftCompatibility56 = 0;
void* _swift_FORCE_LOAD_$_swiftCompatibilityConcurrency = 0;
void* _swift_FORCE_LOAD_$_swift_Builtin_float = 0;

` + platformVersionStub + `
// SDL device-type helpers: Godot vendors SDL's joypad driver but not the
// Objective-C file that implements these, so provide them here. This build
// only targets iPhone/iPad devices, never Apple TV.
extern int sysctlbyname(const char *, void *, unsigned long *, void *, unsigned long);
int SDL_IsAppleTV(void) { return 0; }
int SDL_IsIPad(void) {
    char model[256];
    unsigned long len = sizeof model;
    if (sysctlbyname("hw.machine", model, &len, 0, 0) != 0) {
        return 0;
    }
    return model[0] == 'i' && model[1] == 'P' && model[2] == 'a' && model[3] == 'd';
}
`

type IOS struct{}

func (IOS) Build(args ...string) error {
	var GOARCH = "arm64"
	if goarch := os.Getenv("GOARCH"); goarch != "" {
		GOARCH = goarch
	}
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return xray.New(err)
	}
	// macos first, then ios: files that exist in both bundles need their
	// ios-specific variant to win (install-names differ between platforms,
	// e.g. Security.framework has no Versions/A directory on iOS).
	project.SetupFiles(macos_sdk, "bundled/macos", filepath.Join(project.ReleasesDirectory, "ios", "sdk"))
	if err := project.SetupFiles(ios_sdk, "bundled/ios", filepath.Join(project.ReleasesDirectory, "ios", "sdk")); err != nil {
		return xray.New(err)
	}
	project.SetupIcon()
	DARWIN_SDK, err := filepath.Abs(filepath.Join(project.ReleasesDirectory, "ios", "sdk"))
	if err != nil {
		return xray.New(err)
	}
	if !project.IncludesGo {
		return nil
	}
	if GOARCH == "thasm" {
		// The program is a file of the project's, which the engine's
		// thasm module runs: the app has no code of it.
		return Godot{}.translate(args...)
	}
	ZIG_INCLUDES := filepath.Join(gdpaths.Bin, "lib", "libc", "include", "any-darwin-any")
	switch GOARCH {
	case "arm64":
		// CC is consumed only by go build's cgo — the iOS export no longer
		// runs xcodebuild (application/export_project_only=true), so nothing
		// else execs it. cgo splits this string itself, so the inline form
		// works on every host, Windows included, like every other builder.
		if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", "aarch64-ios", "-F", DARWIN_SDK+"/Frameworks", "-L"+DARWIN_SDK+"/lib", "-I"+DARWIN_SDK+"/include", "-I"+ZIG_INCLUDES, "-Wno-nullability-completeness")); err != nil {
			return xray.New(err)
		}
		if err := os.Setenv("GOARCH", "arm64"); err != nil {
			return xray.New(err)
		}
	default:
		return fmt.Errorf("gd build: cannot cross-compile ios %v on %v", GOARCH, runtime.GOOS)
	}
	args, tags := userTags("ios", args)
	args, err = archiver(args)
	if err != nil {
		return xray.New(err)
	}
	if err := tooling.Go.Action("build", packageLast(args, append(fastcbFlags("ios", tags), "-buildmode=c-archive", "-o", filepath.Join(project.GraphicsDirectory, fmt.Sprintf("darwin_%v.a", GOARCH)))...)); err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(filepath.Join(project.GraphicsDirectory, "go.xcframework", "ios-arm64"), 0755); err != nil {
		return xray.New(err)
	}
	if err := os.Rename(
		filepath.Join(project.GraphicsDirectory, "darwin_arm64.a"),
		filepath.Join(project.GraphicsDirectory, "go.xcframework", "ios-arm64", "libgo.a"),
	); err != nil {
		return xray.New(err)
	}
	if err := project.SetupFile(true, filepath.Join(project.GraphicsDirectory, "go.xcframework", "Info.plist"), info_plist); err != nil {
		return xray.New(err)
	}
	return nil
}

func (ios IOS) BuildMain(args ...string) error {
	// GOARCH=thasm: the Go program is translated for the engine's thasm
	// module (see [Godot.translate]), which the project's engine is to
	// have, and is in the app's pack.
	thasm := os.Getenv("GOARCH") == "thasm"
	if thasm {
		if custom, ok := customEngine(); !ok || custom.Repository == "" {
			return fmt.Errorf("gd build: GOARCH=thasm needs the project's engine to be one with the thasm module (engine/repository in the [gd] section of project.godot)")
		}
	}
	if err := ios.Build(args...); err != nil {
		return xray.New(err)
	}
	includesGo := project.IncludesGo && !thasm

	if err := os.MkdirAll(filepath.Join(project.ReleasesDirectory, "ios", "arm64"), 0o755); err != nil {
		return xray.New(err)
	}

	// Check if this is a first build or subsequent build
	xcode_path := filepath.Join(project.ReleasesDirectory, "ios", "arm64", project.Name+".xcodeproj")
	existing_project := false
	if _, err := os.Stat(xcode_path); err == nil {
		existing_project = true
	}

	// the linker flags of the linked packages' C code (see cgoLinkFlags),
	// while the go command still runs in the project, for the link below.
	var cgoFlags []string
	if includesGo {
		_, tags := userTags("ios", args)
		flags, err := cgoLinkFlags(mergeTags("ios", tags))
		if err != nil {
			return xray.New(err)
		}
		cgoFlags = ld64Flags(flags)
	}

	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}

	// gd owns the iOS link (the zig/ld64.lld path below force-loads libgo.a so
	// the Go extension registers; a Godot-driven xcodebuild does not). Force
	// application/export_project_only=true so Godot only scaffolds the Xcode
	// project + .pck and never runs xcodebuild during --export-release. The
	// template default is already true, but SetupFile does not overwrite an
	// existing export_presets.cfg, so enforce it here for older projects too.
	presets := filepath.Join(project.GraphicsDirectory, "export_presets.cfg")
	if data, err := os.ReadFile(presets); err == nil {
		if patched := strings.Replace(string(data), "application/export_project_only=false", "application/export_project_only=true", 1); patched != string(data) {
			if err := os.WriteFile(presets, []byte(patched), 0o644); err != nil {
				return xray.New(err)
			}
		}
	}

	if thasm {
		restore, err := presetFilter("iOS", "include_filter", ThasmLibrary)
		if err != nil {
			return xray.New(err)
		}
		defer restore()
	}
	if existing_project {
		// Subsequent build: only export .pck, preserve Xcode project
		tooling.Godot.Exec("--headless", "--export-pack", "iOS", filepath.Join(project.ReleasesDirectory, "ios", "arm64", project.Name+".pck"))
	} else {
		// First build: full export (scaffolds the Xcode project + .pck only)
		tooling.Godot.Exec("--headless", "--export-release", "iOS")
	}

	// Copy the new go.xcframework
	if includesGo {
		if err := project.CopyDir(filepath.Join(project.GraphicsDirectory, "go.xcframework"), filepath.Join(project.ReleasesDirectory, "ios", "arm64", project.Name, "dylibs", "go.xcframework")); err != nil {
			return xray.New(err)
		}
	}

	apple_name := project.AppleSafePackageName(project.Name)

	if err := os.Chdir(filepath.Join(project.ReleasesDirectory, "ios", "arm64")); err != nil {
		return xray.New(err)
	}
	if err := os.RemoveAll(apple_name + ".app"); err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(apple_name+".app", 0o755); err != nil {
		return xray.New(err)
	}
	// Write a small C file that defines Swift FORCE_LOAD symbols as no-ops.
	// These symbols are linker markers emitted by the Swift compiler to force-link
	// overlay libraries. Some of them (compatibility libs, Builtin_float) are static
	// libraries in the Xcode toolchain and do NOT exist as dylibs on the device,
	// so we must provide them directly rather than via .tbd stubs.
	swiftStubs := filepath.Join(apple_name+".app", "swift_stubs.c")
	stubs := swiftForceLoadStubs
	if thasm {
		// The entry of the extension's library, which the project that the
		// engine's exporter made names (dummy.cpp): there is none in the
		// app, as the extension's entry for thasm is the one the engine
		// takes (go.thasm), and this is never called.
		stubs += "\nunsigned char cgo_extension_init(void *get, void *library, void *initialization) { return 0; }\n"
	}
	if err := os.WriteFile(swiftStubs, []byte(stubs), 0o644); err != nil {
		return xray.New(err)
	}
	// Compile dummy.cpp and swift_stubs.c to .o files using zig cc.
	dummyObj := filepath.Join(apple_name+".app", "dummy.o")
	stubsObj := filepath.Join(apple_name+".app", "swift_stubs.o")
	dummyArgs := append([]string{"cc", "-c", "-target", "aarch64-ios", "-O2"}, tooling.CGOCFlags()...)
	if err := tooling.Zig.Exec(append(dummyArgs, filepath.Join(".", project.Name, "dummy.cpp"), "-o", dummyObj)...); err != nil {
		return xray.New(err)
	}
	stubArgs := append([]string{"cc", "-c", "-target", "aarch64-ios", "-O2"}, tooling.CGOCFlags()...)
	if err := tooling.Zig.Exec(append(stubArgs, swiftStubs, "-o", stubsObj)...); err != nil {
		return xray.New(err)
	}
	// Link with ld64.lld to produce a Mach-O binary with LC_DYLD_CHAINED_FIXUPS.
	// the engine comes with the export template that Godot scaffolded the
	// project from, unless the project asks for an engine of its own.
	libgodot := filepath.Join(".", project.Name+".xcframework", "ios-arm64", "libgodot.a")
	if custom, ok := customEngine(); ok {
		built, err := custom.ios()
		if err != nil {
			return xray.New(err)
		}
		libgodot = built
	}
	var lld_args = []string{
		"-arch", "arm64",
		// the recorded SDK is deliberately pinned: Metal picks its default shading
		// language version from it, which the engine compiles shaders for.
		"-platform_version", "ios", "15.0.0", "18.5",
		"-fixup_chains", "-ignore_auto_link",
		"-syslibroot", "/dev/null",
		"-headerpad", "0x1000",
		filepath.Join(".", "MoltenVK.xcframework", "ios-arm64", "libMoltenVK.a"),
		libgodot,
		dummyObj,
		stubsObj,
	}
	// Godot 4.8's iOS templates come with AccessKit, which the engine's
	// accessibility server calls.
	if accesskit := filepath.Join(".", "AccessKit.xcframework", "ios-arm64", "libaccesskit.a"); exists(accesskit) {
		lld_args = append(lld_args, accesskit)
	}
	if includesGo {
		lld_args = append(lld_args, filepath.Join(".", project.Name, "dylibs", "go.xcframework", "ios-arm64", "libgo.a"))
		lld_args = append(lld_args, cgoFlags...)
	}
	lld_args = append(lld_args,
		"-o", filepath.Join(apple_name+".app", apple_name),
		"-F", filepath.Join("..", "sdk", "Frameworks"), "-L", filepath.Join("..", "sdk", "lib"),
		"-lSystem", "-lobjc", "-lc++", "-lc++abi", "-lresolv",
		"-framework", "IOSurface", "-framework", "OpenGLES", "-framework", "CoreText", "-framework", "CoreGraphics",
		"-framework", "CoreFoundation", "-framework", "QuartzCore", "-framework", "UIKit", "-framework", "Foundation",
		"-framework", "Metal", "-framework", "GameController", "-framework", "CoreMotion",
		"-framework", "CoreHaptics", "-framework", "AVFAudio", "-framework", "AudioToolbox",
		"-framework", "SwiftUI", "-framework", "Security",
		"-lswiftCore", "-lswift_Concurrency", "-lswiftos",
		"-lswiftCoreFoundation", "-lswiftCoreImage", "-lswiftDarwin",
		"-lswiftDispatch", "-lswiftFoundation", "-lswiftMetal",
		"-lswiftOSLog", "-lswiftObjectiveC", "-lswiftQuartzCore",
		"-lswiftSpatial", "-lswiftUIKit", "-lswiftUniformTypeIdentifiers",
		"-lswiftXPC", "-lswiftsimd",
	)
	if err := ld64(lld_args...); err != nil {
		return xray.New(err)
	}
	// Clean up temp files before packaging the .app into an IPA.
	os.Remove(swiftStubs)
	os.Remove(dummyObj)
	os.Remove(stubsObj)
	info, err := os.ReadFile(filepath.Join(".", project.Name, project.Name+"-Info.plist"))
	if err != nil {
		return xray.New(err)
	}
	// The bundle identifier and versions are the iOS preset's, as the
	// engine's own exporter has them: an app installed over one built
	// before (or by Xcode) must have the same identifier. iOS takes
	// versions of numbers and dots alone.
	replacer := strings.NewReplacer(
		"$(INFOPLIST_KEY_CFBundleDisplayName)", project.Name,
		"$(EXECUTABLE_NAME)", project.AppleSafePackageName(project.Name),
		"$(PRODUCT_BUNDLE_IDENTIFIER)", iosBundleID(),
		"$(BUNDLE_NAME)", project.AppleSafePackageName(project.Name),
		"$(PRODUCT_NAME)", project.Name,
		"$(MARKETING_VERSION)", iosOption("application/short_version", "0.1.0"),
		"$(CURRENT_PROJECT_VERSION)", iosOption("application/version", "1"),
	)
	// Honor display/window/handheld/orientation from the project. The
	// engine's own iOS exporter substitutes these arrays from the
	// setting, but gd re-assembles the plist here, so enforce the same
	// mapping directly rather than trust whatever value came through.
	plist := enforceOrientation(replacer.Replace(string(info)), readOrientation(project.GraphicsDirectory))
	plist = applyIOSPreset(plist, func(name string) string { return iosOption(name, "") })
	if err := os.WriteFile(filepath.Join(apple_name+".app", "Info.plist"), []byte(plist), 0o644); err != nil {
		return xray.New(err)
	}
	if err := project.CopyFile(project.Name+".pck", filepath.Join(apple_name+".app", apple_name+".pck")); err != nil {
		return xray.New(err)
	}
	if err := project.CopyFile(filepath.Join(project.Name, "Images.xcassets", "AppIcon.appiconset", "Icon-58.png"), filepath.Join(apple_name+".app", "Icon.png")); err != nil {
		return xray.New(err)
	}
	if err := project.CopyFile(filepath.Join(project.Name, "Images.xcassets", "AppIcon.appiconset", "Icon-114.png"), filepath.Join(apple_name+".app", "Icon@2x.png")); err != nil {
		return xray.New(err)
	}
	// FIXME I don't think the storyboard / splash image is working, probably needs to be compiled on MacOS.
	if err := project.CopyFile(filepath.Join(project.Name, "Launch Screen.storyboard"), filepath.Join(apple_name+".app", "Launch Screen.storyboard")); err != nil {
		return xray.New(err)
	}
	if err := project.CopyFile(filepath.Join(project.Name, "Images.xcassets", "SplashImage.imageset", "splash@2x.png"), filepath.Join(apple_name+".app", "SplashImage@2x.png")); err != nil {
		return xray.New(err)
	}
	if err := os.WriteFile(filepath.Join(apple_name+".app", "PkgInfo"), []byte("APPL????"), 0o644); err != nil {
		return xray.New(err)
	}

	ipa, err := os.Create(apple_name + ".ipa")
	if err != nil {
		return xray.New(err)
	}
	zipped := zip.NewWriter(ipa)
	defer ipa.Close()
	defer zipped.Close()

	filepath.Walk(apple_name+".app", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.Dir(apple_name+".app"), path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		var header = &zip.FileHeader{
			Name:     filepath.ToSlash(filepath.Join("Payload", rel)),
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		header.SetMode(info.Mode())
		header.CreatorVersion = (3 << 8) // Unix
		f, err := zipped.CreateHeader(header)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	})

	if err := zipped.Close(); err != nil {
		return xray.New(err)
	}
	if err := ipa.Close(); err != nil {
		return xray.New(err)
	}

	return nil
}

// exists reports whether there's a file at path.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ld64 runs LLD's Mach-O linker. Desktops use gd's bundled multi-tool llvm
// build (invoked as `llvm ld64.lld ...`), which has no bionic compilation —
// on-device (Termux) the distro's lld package provides ld64.lld directly, so
// install and exec that instead.
func ld64(args ...string) error {
	if runtime.GOOS != "android" {
		return tooling.LLVM.Exec(append([]string{"ld64.lld"}, args...)...)
	}
	path, err := exec.LookPath("ld64.lld")
	if err != nil {
		if err := termuxPkgInstall("lld"); err != nil {
			return fmt.Errorf("ld64.lld is required to link iOS builds on-device: %w", err)
		}
		if path, err = exec.LookPath("ld64.lld"); err != nil {
			return xray.New(err)
		}
	}
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func GetLocalIP() (net.IP, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		// Android denies unprivileged processes the netlink interface dumps
		// ("route ip+net: netlinkrib: permission denied").
		return androidLocalIP()
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil { // Check if it's an IPv4 address
				return ipnet.IP, nil
			}
		}
	}
	return nil, fmt.Errorf("no non-loopback IPv4 address found")
}

// androidLocalIP resolves a serving address without the netlink dumps
// android denies to apps. When this device hosts the network (a hotspot with
// the iOS device as a client — the topology that keeps SideStore happy, since
// an active iOS Personal Hotspot interferes with its install VPN), the
// access-point interface is never the default route, so the common AP
// interface names are probed first through the still-permitted SIOCGIFADDR
// ioctl. Otherwise a connected UDP socket — which sends nothing, and only
// needs a route to exist — reveals the default route's source address.
func androidLocalIP() (net.IP, error) {
	for _, name := range []string{"swlan0", "ap0", "softap0"} {
		if ip := interfaceIPv4(name); ip != nil && !ip.IsLoopback() {
			return ip, nil
		}
	}
	if conn, err := net.Dial("udp4", "8.8.8.8:53"); err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP.To4() != nil && !addr.IP.IsLoopback() {
			return addr.IP, nil
		}
	}
	for _, name := range []string{"wlan1", "wlan0"} {
		if ip := interfaceIPv4(name); ip != nil && !ip.IsLoopback() {
			return ip, nil
		}
	}
	return nil, fmt.Errorf("no non-loopback IPv4 address found")
}

// iosOption is the iOS preset's option, or otherwise if it has none.
func iosOption(name, otherwise string) string {
	if v, _ := presetOption("iOS", name); v != "" {
		return v
	}
	return otherwise
}

// iosBundleID is the app's bundle identifier.
func iosBundleID() string { return iosOption("application/bundle_identifier", "gd.graphics") }

func (ios IOS) Run(args ...string) error {
	if err := ios.BuildMain(splitDeviceRunArgs(args)...); err != nil {
		return xray.New(err)
	}

	host, err := GetLocalIP()
	if err != nil {
		return xray.New(err)
	}

	// SideStore takes the app the file at the URL is for by its name: it is
	// served as the bundle's identifier, an install over the app before
	// otherwise refused as the bundle not matching its source.
	served := iosBundleID() + ".ipa"
	values := url.Values{}
	values.Add("url", "http://"+host.String()+":4431/"+served)
	sidestore_url := url.URL{
		Scheme:   "sidestore",
		Path:     "install",
		RawQuery: values.Encode(),
	}

	fmt.Println("Scan the following QRCode with your iOS device to install the app: (you will need SideStore installed: https://sidestore.io)")
	fmt.Println(sidestore_url.String())

	if runtime.GOOS == "android" {
		// The standard rendering spends two terminal columns per QR module,
		// which wraps into an unscannable mess at phone-terminal widths —
		// half-blocks pack a module per column and two rows per line.
		qrterminal.GenerateHalfBlock(sidestore_url.String(), qrterminal.L, os.Stdout)
	} else {
		qrterminal.Generate(sidestore_url.String(), qrterminal.L, os.Stdout)
	}
	fmt.Println("(no QR? in SideStore: + > Add via URL >", values.Get("url"), ")")

	return http.ListenAndServe(":4431", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("Serving", served, "to", r.RemoteAddr)
		http.ServeFile(w, r, filepath.Join(project.ReleasesDirectory, "ios", "arm64", project.AppleSafePackageName(project.Name)+".ipa"))
	}))
}

func (IOS) Test(args ...string) error {
	return fmt.Errorf("gd test: ios not supported")
}

// readOrientation returns display/window/handheld/orientation from the
// project's project.godot, defaulting to 0 (SCREEN_LANDSCAPE, the
// engine default) when unset or unreadable.
func readOrientation(graphicsDir string) int {
	data, err := os.ReadFile(filepath.Join(graphicsDir, "project.godot"))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "window/handheld/orientation="); ok {
			var v int
			if _, err := fmt.Sscanf(strings.TrimSpace(rest), "%d", &v); err == nil {
				return v
			}
		}
	}
	return 0
}

var (
	iphoneOrientationsRe = regexp.MustCompile(`(?s)(<key>UISupportedInterfaceOrientations</key>\s*<array>).*?(</array>)`)
	ipadOrientationsRe   = regexp.MustCompile(`(?s)(<key>UISupportedInterfaceOrientations~ipad</key>\s*<array>).*?(</array>)`)
)

// enforceOrientation rewrites the plist's supported-orientation arrays
// to match the project's handheld orientation setting, mirroring the
// engine's own iOS exporter (SCREEN_* enum → UIInterfaceOrientation*).
// iPhone and iPad differ only in which single landscape edge they pick.
func enforceOrientation(plist string, orientation int) string {
	const (
		left  = "\t\t<string>UIInterfaceOrientationLandscapeLeft</string>\n"
		right = "\t\t<string>UIInterfaceOrientationLandscapeRight</string>\n"
		up    = "\t\t<string>UIInterfaceOrientationPortrait</string>\n"
		down  = "\t\t<string>UIInterfaceOrientationPortraitUpsideDown</string>\n"
	)
	var iphone, ipad string
	switch orientation {
	case 1: // SCREEN_PORTRAIT
		iphone, ipad = up, up
	case 2: // SCREEN_REVERSE_LANDSCAPE
		iphone, ipad = right, left
	case 3: // SCREEN_REVERSE_PORTRAIT
		iphone, ipad = down, down
	case 4: // SCREEN_SENSOR_LANDSCAPE
		iphone, ipad = left+right, left+right
	case 5: // SCREEN_SENSOR_PORTRAIT
		iphone, ipad = up+down, up+down
	case 6: // SCREEN_SENSOR
		iphone, ipad = left+right+up+down, left+right+up+down
	default: // 0 SCREEN_LANDSCAPE
		iphone, ipad = left, right
	}
	plist = iphoneOrientationsRe.ReplaceAllString(plist, "${1}\n"+iphone+"\t${2}")
	plist = ipadOrientationsRe.ReplaceAllString(plist, "${1}\n"+ipad+"\t${2}")
	return plist
}
