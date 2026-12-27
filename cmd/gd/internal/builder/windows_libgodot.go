package builder

import (
	"fmt"
	"os"
	"path/filepath"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// windowsSystemLibraries the engine links, as platform/windows/detect.py
// lists them for MinGW (mincore and the accesskit ones aside, which zig's
// mingw-w64 has no import libraries for).
var windowsSystemLibraries = []string{
	"mingw32", "dsound", "ole32", "d3d9", "winmm", "gdi32", "iphlpapi", "shell32", "shlwapi", "shcore",
	"wsock32", "ws2_32", "kernel32", "oleaut32", "sapi", "dinput8", "dxguid", "ksuser", "imm32", "bcrypt",
	"crypt32", "avrt", "uuid", "dwmapi", "dwrite", "wbemuuid", "ntdll", "hid", "user32", "psapi", "dbghelp",
	// (the strings of the Windows Runtime, which the engine has of mincore
	// since 4.8.)
	"api-ms-win-core-winrt-string-l1-1-0",
}

// buildMainLibgodot exports the project as one executable: the Go program
// with the engine linked into it, the way the musl build does for linux.
func (windows Windows) buildMainLibgodot(GOARCH string, args ...string) error {
	custom, ok := customEngine()
	if !ok {
		return fmt.Errorf("gd: build/mode=libgodot needs an engine to link, set engine/repository or engine/strip_unused_classes in project.godot")
	}
	var arch, target string
	switch GOARCH {
	case "amd64":
		arch, target = "x86_64", "x86_64-windows-gnu"
	case "arm64":
		arch, target = "arm64", "aarch64-windows-gnu"
	default:
		return fmt.Errorf("gd build: cannot cross-compile windows %v", GOARCH)
	}
	libgodot, err := custom.windows(GOARCH)
	if err != nil {
		return xray.New(err)
	}
	zig, err := tooling.Zig.Lookup()
	if err != nil {
		return xray.New(err)
	}
	if err := os.Setenv("CC", tooling.Words(zig, "cc", "-target", target)); err != nil {
		return xray.New(err)
	}
	if err := os.Setenv("CXX", tooling.Words(zig, "c++", "-target", target)); err != nil { // a package's C++ too
		return xray.New(err)
	}
	args, tags := userTags(mergeTags("windows", "archive"), args)
	libgo := filepath.Join(project.GraphicsDirectory, fmt.Sprintf("windows_%v.a", GOARCH))
	args, err = archiver(args)
	if err != nil {
		return xray.New(err)
	}
	if err := tooling.Go.Action("build", packageLast(args, append(fastcbFlags("windows", ""), "-tags", tags, "-buildmode=c-archive", "-o", libgo)...)); err != nil {
		return xray.New(err)
	}
	// The final link is zig's, so the #cgo LDFLAGS of every linked package
	// have to be forwarded by hand (as the musl build does). The subsystem
	// is windows (no console), with the C runtime's entry for a main().
	out := filepath.Join(project.GraphicsDirectory, ".godot", "godot.windows.template_release."+arch+".exe")
	pck, err := pckSection()
	if err != nil {
		return xray.New(err)
	}
	link := []string{"c++", "-target", target, "-o", out, pck, filepath.Join(filepath.Dir(libgodot), "godot_res.o"), libgodot, libgo}
	cgoFlags, err := cgoLinkFlags(tags)
	if err != nil {
		return xray.New(err)
	}
	link = append(link, cgoFlags...)
	link = append(link, tooling.CGOLDFlags()...)
	// the import libraries the engine's build was given in place of the
	// ones zig's mingw-w64 lacks (see windows_engine.go).
	link = append(link, "-L", filepath.Join(gdpaths.Lib, "windows", "toolchain", target, "lib"))
	for _, library := range windowsSystemLibraries {
		link = append(link, "-l"+library)
	}
	// -s: a release has no use for its symbols and debug information,
	// which are tens of megabytes of it.
	link = append(link, "-static", "-Wl,--subsystem,windows", "-Wl,-e,mainCRTStartup", "-s")
	if err := tooling.Zig.Exec(link...); err != nil {
		return xray.New(err)
	}
	preset := "Windows " + arch
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	// the template is the program itself here, one that the preset names
	// by itself cannot be exported with in its place.
	if set, err := presetTemplate(preset, "custom_template/release", ".godot/"+filepath.Base(out), ""); err != nil {
		return xray.New(err)
	} else if !set {
		return fmt.Errorf("gd: the export preset %q has a template of its own (custom_template/release), which build/mode=libgodot cannot export with: the Go program is the executable. Clear it, or export in the default build mode", preset)
	}
	if err := setPresetOption(preset, "binary_format/architecture", arch); err != nil {
		return xray.New(err)
	}
	// the Go code is in the executable, nothing is to be loaded as an
	// extension: an engine with the handshake (see handshake.go) is told so
	// by the program, others need the extension files out of the way.
	handshake := linkedHandshake(custom.source())
	restoreExtensions, err := ignoreEnabledExtensions(handshake, "The default build/mode makes a release that loads them.")
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	if handshake && project.IncludesGo {
		restorePreset, err := excludeFromExport(preset, project.ExtensionFile(project.GraphicsDirectory))
		if err != nil {
			return xray.New(err)
		}
		defer restorePreset()
	}
	exportPath, err := presetExportPath(preset)
	if err != nil {
		return xray.New(err)
	}
	if err := os.MkdirAll(filepath.Dir(exportPath), 0755); err != nil {
		return xray.New(err)
	}
	os.Remove(exportPath)
	if err := tooling.Godot.Exec("--headless", "--export-release", preset); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", preset, exportPath)
	}
	fmt.Println("gd: exported", exportPath)
	return nil
}

// presetExportPath returns where the named export preset exports to.
func presetExportPath(presetName string) (string, error) {
	presets, err := loadAndroidPresets() // reads every preset, android or not.
	if err != nil {
		return "", err
	}
	for _, preset := range presets {
		if preset.name == presetName {
			return filepath.Join(project.GraphicsDirectory, filepath.FromSlash(preset.exportPath)), nil
		}
	}
	return "", fmt.Errorf("preset %q not found in export_presets.cfg", presetName)
}
