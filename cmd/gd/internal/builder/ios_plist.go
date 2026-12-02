package builder

import (
	"encoding/xml"
	"regexp"
	"strings"
)

// The Xcode project the engine's iOS exporter scaffolds, with its
// Info.plist, is made on the first build and kept after (only the .pck is
// exported again), so what the iOS preset says of the plist is applied
// here, as the plist is assembled on every build: what the system tells
// the person when the app asks for the microphone, the camera or the photo
// library (without which iOS refuses it the device), and the preset's
// additional plist content (background modes, say).

// iosUsageDescriptions are the plist's keys for what the app may ask for,
// by the iOS preset's options that say why.
var iosUsageDescriptions = []struct{ key, option string }{
	{"NSMicrophoneUsageDescription", "privacy/microphone_usage_description"},
	{"NSCameraUsageDescription", "privacy/camera_usage_description"},
	{"NSPhotoLibraryUsageDescription", "privacy/photolibrary_usage_description"},
}

// applyIOSPreset is plist with what option (the iOS preset's options, ""
// for one not set) says of it: each usage description set, and the
// additional plist content added, but for keys plist has already.
func applyIOSPreset(plist string, option func(name string) string) string {
	for _, u := range iosUsageDescriptions {
		why := presetString(option(u.option))
		if why == "" {
			continue
		}
		value := "<string>" + xmlEscape(why) + "</string>"
		re := regexp.MustCompile(`(<key>` + u.key + `</key>\s*)(?:<string>[^<]*</string>|<string/>)`)
		if loc := re.FindStringSubmatchIndex(plist); loc != nil {
			plist = plist[:loc[3]] + value + plist[loc[1]:] // in its place
			continue
		}
		plist = insertPlist(plist, "\t<key>"+u.key+"</key>\n\t"+value+"\n")
	}
	if extra := presetString(option("application/additional_plist_content")); strings.TrimSpace(extra) != "" {
		for _, entry := range plistEntries(extra) {
			if !strings.Contains(plist, "<key>"+entry.key+"</key>") {
				plist = insertPlist(plist, "\t"+entry.text+"\n")
			}
		}
	}
	return plist
}

// presetString is an export preset's string option as the engine reads it:
// its escapes undone.
func presetString(v string) string {
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\n`, "\n", `\t`, "\t").Replace(v)
}

func xmlEscape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// insertPlist puts entry at the end of plist's top-level dictionary.
func insertPlist(plist, entry string) string {
	end := strings.LastIndex(plist, "</dict>")
	if end < 0 {
		return plist
	}
	return plist[:end] + entry + plist[end:]
}

// plistEntry is a key of a dictionary's, with its value, as written.
type plistEntry struct{ key, text string }

var plistKey = regexp.MustCompile(`<key>([^<]+)</key>`)

// plistEntries is each key of content, a run of a dictionary's keys and
// values, with its value: up to the next key at the same depth.
func plistEntries(content string) []plistEntry {
	var entries []plistEntry
	for content = strings.TrimSpace(content); content != ""; {
		m := plistKey.FindStringSubmatchIndex(content)
		if m == nil || m[0] != 0 {
			break
		}
		key := content[m[2]:m[3]]
		// The value ends where the next key begins at depth zero.
		depth, i, next := 0, m[1], len(content)
		for i < len(content) {
			switch {
			case strings.HasPrefix(content[i:], "<key>") && depth == 0:
				next = i
				i = len(content)
				continue
			case strings.HasPrefix(content[i:], "</"):
				depth--
			case strings.HasPrefix(content[i:], "<") && !strings.HasPrefix(content[i:], "<!") && !strings.HasPrefix(content[i:], "<?"):
				if j := strings.IndexByte(content[i:], '>'); j > 0 && content[i+j-1] != '/' {
					depth++
				}
			}
			i++
		}
		entries = append(entries, plistEntry{key: key, text: strings.TrimSpace(content[:next])})
		content = strings.TrimSpace(content[next:])
	}
	return entries
}
