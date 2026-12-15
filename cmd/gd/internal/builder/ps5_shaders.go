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
// own engine: an export that needs what only that engine's editor has (the
// compiled form of a console's shaders) is made with it.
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
	if err := scons(src, nil, "platform="+platform, "arch="+arch, "target=editor", "debug_symbols=no"); err != nil {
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

var renderingMethod = regexp.MustCompile(`(?m)^renderer/rendering_method\s*=\s*"([^"]+)"`)

// ps5Export exports the project's pack for the PlayStation 5. A console has
// no compiler of shaders: they are compiled here, by the engine's own editor
// as it exports (its shader baker) with the compiler that the environment
// names (GODOT_AGC_SHADER_COMPILER, the engine's drivers/agc/compiler built,
// and AGCSC_ICD, the Mesa driver that it compiles with). Without one the
// pack has none, and the program draws nothing.
func ps5Export(custom engine, pack string) error {
	if os.Getenv("GODOT_AGC_SHADER_COMPILER") == "" {
		fmt.Println("gd: no compiler of the PS5's shaders is named (GODOT_AGC_SHADER_COMPILER), the program will run and draw nothing")
		return consolePack(ps5Preset, pack)
	}
	if os.Getenv("AGCSC_ICD") == "" {
		return fmt.Errorf("gd: the compiler of the PS5's shaders needs the Mesa driver it compiles with (AGCSC_ICD)")
	}
	editor, err := custom.editor()
	if err != nil {
		return err
	}
	if err := os.Chdir(project.GraphicsDirectory); err != nil {
		return xray.New(err)
	}
	restoreExtensions, err := ignoreEnabledExtensions(true)
	if err != nil {
		return xray.New(err)
	}
	defer restoreExtensions()
	restoreFilter, err := excludeFromExport(ps5Preset, project.ExtensionFile(project.GraphicsDirectory))
	if err != nil {
		return xray.New(err)
	}
	defer restoreFilter()
	// The preset is one for a desktop: the feature tells the export that
	// its shaders are the console's.
	restoreFeature, err := presetSet(ps5Preset, false, "custom_features", strconv.Quote("ps5"))
	if err != nil {
		return xray.New(err)
	}
	defer restoreFeature()
	restoreBaker, err := presetSet(ps5Preset, true, "shader_baker/enabled", "true")
	if err != nil {
		return xray.New(err)
	}
	defer restoreBaker()
	// The shaders that are compiled are those of the renderer that the
	// editor runs with, which is to be the project's.
	method := "forward_plus"
	if settings, err := os.ReadFile("project.godot"); err == nil {
		if match := renderingMethod.FindSubmatch(settings); match != nil {
			method = string(match[1])
		}
	}
	os.Remove(pack)
	cmd := exec.Command(editor, "--headless", "--rendering-driver", "vulkan", "--rendering-method", method, "--export-pack", ps5Preset, pack)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// An engine for an emulator of the console (ps5_emulator=yes in the
	// project's engine options) has its shaders compiled without what the
	// emulator has not of the GPU.
	if slices.Contains(custom.Options, "ps5_emulator=yes") {
		cmd.Env = append(os.Environ(), "RADV_EMULATED_GPU=1")
	}
	if err := cmd.Run(); err != nil {
		return xray.New(err)
	}
	if _, err := os.Stat(pack); err != nil {
		return fmt.Errorf("gd: the export of preset %q did not produce %s", ps5Preset, pack)
	}
	return nil
}
