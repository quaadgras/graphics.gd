package builder

import (
	"strings"
	"testing"
)

func TestApplyIOSPreset(t *testing.T) {
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>one</string>
	<key>NSMicrophoneUsageDescription</key>
	<string></string>
	<key>UIFileSharingEnabled</key>
	<true/>
</dict>
</plist>
`
	options := map[string]string{
		"privacy/microphone_usage_description": `For "huddles" & calls`,
		"privacy/camera_usage_description":     "For the camera",
		"application/additional_plist_content": `<key>UIBackgroundModes</key><array><string>audio</string></array><key>UIFileSharingEnabled</key><false/>`,
	}
	got := applyIOSPreset(plist, func(name string) string { return options[name] })
	for _, want := range []string{
		"<key>NSMicrophoneUsageDescription</key>\n\t<string>For &#34;huddles&#34; &amp; calls</string>\n\t<key>UIFileSharingEnabled</key>", // in its place
		"<key>NSCameraUsageDescription</key>\n\t<string>For the camera</string>",
		"<key>UIBackgroundModes</key><array><string>audio</string></array>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plist lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "<key>NSMicrophoneUsageDescription</key>"); n != 1 {
		t.Errorf("the microphone's description is there %d times:\n%s", n, got)
	}
	if strings.Contains(got, "<false/>") {
		t.Errorf("a key the plist has was added again:\n%s", got)
	}
	if !strings.HasSuffix(got, "</dict>\n</plist>\n") {
		t.Errorf("the plist's end moved:\n%s", got)
	}
	if again := applyIOSPreset(got, func(name string) string { return options[name] }); again != got {
		t.Errorf("applied twice, it changed again:\n%s", again)
	}
}
