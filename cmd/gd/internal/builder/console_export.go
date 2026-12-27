package builder

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"graphics.gd/cmd/gd/internal/project"
	"runtime.link/api/xray"
)

// editor is the engine's editor for this machine, built from the project's
// own engine: an export for a console is made with it, as Godot's own editor
// has no export platforms for them (nor the compiler of a console's shaders).
func (custom engine) editor() (string, error) {
	src, commit, err := custom.checkout()
	if err != nil {
		return "", err
	}
	platform, ok := map[string]string{"linux": "linuxbsd", "darwin": "macos", "windows": "windows"}[runtime.GOOS]
	arch, known := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH]
	if !ok || !known {
		return "", fmt.Errorf("gd: the engine's editor is not built on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	editor, err := custom.artifact(src, commit, "editor", runtime.GOARCH, false, "godot"+suffix)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(editor); err == nil {
		return editor, nil
	}
	fmt.Printf("gd: building the editor of engine %s, this will take a while\n", commit[:12])
	// (with none of the project's options for the engine, which are its
	// program's: an editor is whole.)
	options := []string{"platform=" + platform, "arch=" + arch, "target=editor", "debug_symbols=no"}
	if runtime.GOOS == "darwin" {
		// Vulkan and these others are SDKs that the build would have to be
		// pointed at, and an export needs none of them.
		options = append(options, "vulkan=no", "accesskit=no", "angle=no")
	}
	if err := scons(src, nil, options...); err != nil {
		return "", fmt.Errorf("gd: failed to build the custom engine's editor: %w", err)
	}
	return editor, copyFile(filepath.Join(src, "bin", "godot."+platform+".editor."+arch+suffix), editor)
}

// presetSet gives a key of the named export preset the value (as it is
// written in export_presets.cfg), in the preset's own section or, for an
// option, in its options, and returns what puts the file back.
func presetSet(presetName string, option bool, key, value string) (restore func(), err error) {
	path := filepath.Join(project.GraphicsDirectory, "export_presets.cfg")
	data, err := os.ReadFile(path)
	if err != nil {
		return func() {}, err
	}
	section, last := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			last = trimmed
		}
		if trimmed == "name="+strconv.Quote(presetName) && strings.HasPrefix(last, "[preset.") {
			section = last
			if option {
				section = strings.TrimSuffix(last, "]") + ".options]"
			}
			break
		}
	}
	if section == "" {
		return func() {}, fmt.Errorf("no preset %q in %s", presetName, path)
	}
	lines := strings.Split(string(data), "\n")
	inside, done := false, false
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			if inside && !done {
				out = append(out, key+"="+value)
				done = true
			}
			inside = trimmed == section
		}
		if inside && strings.HasPrefix(trimmed, key+"=") {
			line, done = key+"="+value, true
		}
		out = append(out, line)
	}
	if !done {
		if !inside {
			return func() {}, fmt.Errorf("no section %s for preset %q in %s", section, presetName, path)
		}
		out = append(out, key+"="+value)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return func() {}, err
	}
	return func() { os.WriteFile(path, data, 0o644) }, nil
}

// consolePreset is the name of the project's export preset for the console
// that the engine's editor has as platform. A project with none is given one
// for as long as the export takes: restore puts the presets back.
func consolePreset(platform string) (name string, restore func(), err error) {
	path := filepath.Join(project.GraphicsDirectory, "export_presets.cfg")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", func() {}, err
	}
	missing := err != nil
	section, next := "", 0
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if match := presetSection.FindStringSubmatch(line); match != nil {
			section, name = match[1], ""
			if n, err := strconv.Atoi(match[1]); err == nil {
				next = max(next, n+1)
			}
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = ""
		}
		if section == "" {
			continue
		}
		if value, ok := strings.CutPrefix(line, "name="); ok {
			if name, err = strconv.Unquote(value); err != nil {
				return "", func() {}, fmt.Errorf("the name of preset %s in %s: %w", section, path, err)
			}
		}
		if line == "platform="+strconv.Quote(platform) && name != "" {
			return name, func() {}, nil
		}
	}
	name = "gd (" + platform + ")"
	added := fmt.Sprintf(`
[preset.%[1]d]

name=%[2]q
platform=%[3]q
runnable=false
advanced_options=true
dedicated_server=false
custom_features=""
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
script_export_mode=2

[preset.%[1]d.options]

texture_format/s3tc_bptc=true
texture_format/etc2_astc=false
`, next, name, platform)
	if err := os.WriteFile(path, append(slices.Clone(data), added...), 0o644); err != nil {
		return "", func() {}, err
	}
	return name, func() {
		if missing {
			os.Remove(path)
			return
		}
		os.WriteFile(path, data, 0o644)
	}, nil
}

var presetSection = regexp.MustCompile(`^\[preset\.(\d+)\]$`)

// consoleExport exports the project's pack for a console, by the name that
// the engine's editor has its platform under, with that editor. It goes
// without the extension's libraries, as the program is in the executable.
// Each of options is set in the preset for this export, and args are given
// to the editor.
func consoleExport(custom engine, platform, pack string, options map[string]string, args ...string) error {
	editor, err := custom.editor()
	if err != nil {
		return err
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	restoreExtensions, err := ignoreEnabledExtensions(true, "")
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	preset, restorePreset, err := consolePreset(platform)
	if err != nil {
		return xray.New(err)
	}
	defer restorePreset()
	restoreFilter, err := excludeFromExport(preset, project.ExtensionFile(project.GraphicsDirectory))
	if err != nil {
		return xray.New(err)
	}
	defer restoreFilter()
	for key, value := range options {
		restoreOption, err := presetSet(preset, true, key, value)
		if err != nil {
			return xray.New(err)
		}
		defer restoreOption()
	}
	os.Remove(pack)
	cmd := exec.Command(editor, append(append([]string{"--headless"}, args...), "--export-pack", preset, pack)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(pack); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", preset, pack)
	}
	return nil
}

// renderingMethod is the renderer that the project has on a console, whose
// feature the setting may have a value of its own for.
func renderingMethod(feature string) string {
	settings, err := os.ReadFile(filepath.Join(project.GraphicsDirectory, "project.godot"))
	if err != nil {
		return "forward_plus"
	}
	for _, setting := range []string{"rendering_method." + feature, "rendering_method"} {
		match := regexp.MustCompile(`(?m)^renderer/` + regexp.QuoteMeta(setting) + `\s*=\s*"([^"]+)"`).FindSubmatch(settings)
		if match != nil {
			return string(match[1])
		}
	}
	return "forward_plus"
}

// ps5Export exports the project's pack for the PlayStation 5. The editor
// compiles the project's shaders, and those of the renderer that it runs
// (which is to be the project's), for the console's GPU as it exports: it runs
// with the console's own driver, which takes no GPU of this machine's. The
// console can compile a shader too, which is for those that the program makes
// as it runs: one that is in the pack is there at once.
func ps5Export(custom engine, pack string) error {
	// An engine for an emulator of the console (ps5_emulator=yes in the
	// project's engine options) has its shaders compiled without what the
	// emulator has not of the GPU.
	options := map[string]string{
		"shader_baker/emulator": strconv.FormatBool(slices.Contains(custom.Options, "ps5_emulator=yes")),
	}
	return consoleExport(custom, "PlayStation 5", pack, options, "--rendering-driver", "agc", "--rendering-method", renderingMethod("ps5"))
}
