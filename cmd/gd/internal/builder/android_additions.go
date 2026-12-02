package builder

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"graphics.gd/cmd/gd/internal/project"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

// A project adds to its Android exports what the engine's stock template
// has no place for (a service, a receiver, a Godot plugin of its own), with
// no Android SDK and no gradle build, configured in the [gd] section of its
// project.godot:
//
//	[gd]
//
//	android/manifest="res://android/AndroidManifest.xml"
//	android/smali="res://android/smali"
//
// The manifest is a fragment of one, as a library's: its own elements
// (uses-permission, queries, ...) are added to the exported APK's
// manifest, and the children of its <application> to the APK's
// application, each but those the APK already names. The smali directory
// is Dalvik classes, as smali (one class a file, in their packages'
// directories), assembled into the APK as a dex of their own by apktool,
// which graphics.gd already brings. Neither is in the project's pack: the
// engine exports only the resources it knows, and these are not.

// androidAdditions is the project's manifest fragment and smali directory,
// "" for either it has not.
func androidAdditions() (manifest, smali string) {
	settings := gdSettings()
	resolve := func(path string) string {
		if path == "" {
			return ""
		}
		if rel, ok := strings.CutPrefix(path, "res://"); ok {
			return filepath.Join(project.GraphicsDirectory, filepath.FromSlash(rel))
		}
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(project.GraphicsDirectory, filepath.FromSlash(path))
	}
	return resolve(settings["android/manifest"]), resolve(settings["android/smali"])
}

// addToAndroidExport adds the project's additions to the APK the export
// made, if it has any. The APK is left unsigned: whoever signs exports
// signs it after.
func addToAndroidExport(apkPath string) error {
	manifest, smali := androidAdditions()
	if manifest == "" && smali == "" {
		return nil
	}
	var fragment []byte
	if manifest != "" {
		var err error
		if fragment, err = os.ReadFile(manifest); err != nil {
			return xray.New(fmt.Errorf("gd: android/manifest: %w", err))
		}
	}
	if smali != "" {
		if info, err := os.Stat(smali); err != nil || !info.IsDir() {
			return xray.New(fmt.Errorf("gd: android/smali: %s is not a directory", smali))
		}
	}
	fmt.Println("gd: adding the project's android/ to", filepath.Base(apkPath))
	return reworkAPK(apkPath, "additions", func(decompiled string) error {
		if fragment != nil {
			path := filepath.Join(decompiled, "AndroidManifest.xml")
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			merged, err := mergeManifest(src, fragment)
			if err != nil {
				return fmt.Errorf("gd: android/manifest: %w", err)
			}
			if err := os.WriteFile(path, merged, 0644); err != nil {
				return err
			}
		}
		if smali != "" {
			// A dex of its own, in the next slot: Android's loader wants
			// them numbered without gaps, and each holds what it holds.
			n := 2
			for {
				_, dex := os.Stat(filepath.Join(decompiled, fmt.Sprintf("classes%d.dex", n)))
				_, src := os.Stat(filepath.Join(decompiled, fmt.Sprintf("smali_classes%d", n)))
				if os.IsNotExist(dex) && os.IsNotExist(src) {
					break
				}
				n++
			}
			if err := copyTree(smali, filepath.Join(decompiled, fmt.Sprintf("smali_classes%d", n))); err != nil {
				return err
			}
		}
		return nil
	})
}

// mergeManifest is the APK's decompiled manifest with fragment's elements
// added: those of its <manifest> after the APK's <manifest> tag, and those
// of its <application> before the APK's </application>, each but those
// whose android:name the APK has already.
func mergeManifest(apk, fragment []byte) ([]byte, error) {
	top, app, err := fragmentElements(fragment)
	if err != nil {
		return nil, err
	}
	missing := func(elements []string) string {
		var b strings.Builder
		for _, e := range elements {
			if name := xmlNameAttr(e); name != "" && bytes.Contains(apk, []byte(`android:name="`+name+`"`)) {
				continue
			}
			b.WriteString("    " + e + "\n")
		}
		return b.String()
	}
	if add := missing(app); add != "" {
		end := bytes.LastIndex(apk, []byte("</application>"))
		if end < 0 {
			return nil, fmt.Errorf("the APK's manifest has no </application>")
		}
		apk = append(apk[:end:end], append([]byte(add), apk[end:]...)...)
	}
	if add := missing(top); add != "" {
		start := bytes.Index(apk, []byte("<manifest"))
		close := findTagEnd(apk, start)
		if start < 0 || close < 0 {
			return nil, fmt.Errorf("the APK's manifest has no <manifest> tag")
		}
		apk = append(apk[:close+1:close+1], append([]byte("\n"+add), apk[close+1:]...)...)
	}
	return apk, nil
}

// fragmentElements is the elements of a manifest fragment: its
// <manifest>'s own (but its <application>), and its <application>'s, each
// as written, whole.
func fragmentElements(fragment []byte) (top, app []string, err error) {
	start := bytes.Index(fragment, []byte("<manifest"))
	open := findTagEnd(fragment, start)
	end := bytes.LastIndex(fragment, []byte("</manifest>"))
	if start < 0 || open < 0 || end < open {
		return nil, nil, fmt.Errorf("no <manifest> element")
	}
	body := fragment[open+1 : end]
	if a := bytes.Index(body, []byte("<application")); a >= 0 {
		aopen := findTagEnd(body, a)
		aend := bytes.LastIndex(body, []byte("</application>"))
		if aopen < 0 || aend < aopen {
			return nil, nil, fmt.Errorf("an <application> with no </application>")
		}
		app = elements(body[aopen+1 : aend])
		body = append(append([]byte{}, body[:a]...), body[aend+len("</application>"):]...)
	}
	return elements(body), app, nil
}

// elements splits xml, a run of sibling elements, into each, comments
// left out.
func elements(xml []byte) []string {
	var out []string
	for i := 0; i < len(xml); {
		lt := bytes.IndexByte(xml[i:], '<')
		if lt < 0 {
			break
		}
		i += lt
		if bytes.HasPrefix(xml[i:], []byte("<!--")) {
			end := bytes.Index(xml[i:], []byte("-->"))
			if end < 0 {
				break
			}
			i += end + 3
			continue
		}
		// The element's name, and where it ends: its tag self-closed, or
		// the matching close tag at the same depth.
		nameEnd := i + 1
		for nameEnd < len(xml) && !strings.ContainsRune(" \t\r\n/>", rune(xml[nameEnd])) {
			nameEnd++
		}
		name := string(xml[i+1 : nameEnd])
		tagEnd := findTagEnd(xml, i)
		if tagEnd < 0 {
			break
		}
		if xml[tagEnd-1] == '/' {
			out = append(out, string(xml[i:tagEnd+1]))
			i = tagEnd + 1
			continue
		}
		depth, j := 1, tagEnd+1
		for depth > 0 && j < len(xml) {
			switch {
			case bytes.HasPrefix(xml[j:], []byte("</"+name+">")):
				depth--
				if depth == 0 {
					j += len("</" + name + ">")
					continue
				}
			case bytes.HasPrefix(xml[j:], []byte("<"+name)) && j+len(name)+1 < len(xml) && strings.ContainsRune(" \t\r\n/>", rune(xml[j+len(name)+1])):
				if e := findTagEnd(xml, j); e > 0 && xml[e-1] != '/' {
					depth++
				}
			}
			j++
		}
		out = append(out, strings.TrimSpace(string(xml[i:j])))
		i = j
	}
	return out
}

// reworkAPK decompiles the APK at apkPath (its dex left as it is), lets edit
// change it, and builds it again in its place, aligned as Android installs
// it and unsigned. what names it in the work's files.
func reworkAPK(apkPath, what string, edit func(decompiled string) error) error {
	work, err := os.MkdirTemp("", "apk-"+what+"-")
	if err != nil {
		return xray.New(err)
	}
	defer os.RemoveAll(work)
	decompiled := filepath.Join(work, "decompiled")
	if err := tooling.AndroidPackageKitTool.Exec("d", apkPath, "-s", "-o", decompiled, "-f"); err != nil {
		return xray.New(err)
	}
	// Godot's APK ships a themed_icon mipmap entry that aapt2 cannot
	// recompile (it decodes as a non-reference value): its mipmaps.xml and
	// the matching public.xml row go.
	if err := os.Remove(filepath.Join(decompiled, "res", "values-anydpi-v26", "mipmaps.xml")); err != nil && !os.IsNotExist(err) {
		return xray.New(err)
	}
	publicPath := filepath.Join(decompiled, "res", "values", "public.xml")
	if public, err := os.ReadFile(publicPath); err == nil {
		public = bytes.Replace(public, []byte(`<public type="mipmap" name="themed_icon" id="0x7f0a0004" />`), nil, 1)
		if err := os.WriteFile(publicPath, public, 0644); err != nil {
			return xray.New(err)
		}
	}
	// apktool decodes some integer attributes as a literal `\1`, and the
	// manifest with the template's package, com.godot.game, not the
	// project's: aapt2 refuses both as it packs again.
	packageName, err := tooling.AndroidAssetPackagingTool.Output("dump", "packagename", apkPath)
	if err != nil {
		return xray.New(err)
	}
	packageName = strings.TrimSpace(packageName)
	manifestPath := filepath.Join(decompiled, "AndroidManifest.xml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return xray.New(err)
	}
	manifest = bytes.Replace(manifest, []byte(`package="com.godot.game"`), []byte(`package="`+packageName+`"`), 1)
	manifest = bytes.Replace(manifest, []byte(`android:name="com.godot.game"`), []byte(`android:name="`+packageName+`"`), 1)
	manifest = bytes.Replace(manifest, []byte(`android:version="\1"`), []byte(`android:version="1"`), 1)
	if err := os.WriteFile(manifestPath, manifest, 0644); err != nil {
		return xray.New(err)
	}
	if err := edit(decompiled); err != nil {
		return xray.New(err)
	}
	aapt2, err := tooling.AndroidAssetPackagingTool.Lookup()
	if err != nil {
		return xray.New(err)
	}
	repacked := apkPath + "." + what + "-unsigned.apk"
	if err := tooling.AndroidPackageKitTool.Exec("b", decompiled, "--aapt", aapt2, "-o", repacked); err != nil {
		return xray.New(err)
	}
	aligned := apkPath + "." + what + "-aligned.apk"
	if err := zipalignAPK(repacked, aligned); err != nil {
		return xray.New(err)
	}
	os.Remove(repacked)
	return os.Rename(aligned, apkPath)
}
