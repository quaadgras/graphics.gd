package builder

import (
	"strings"
	"testing"
)

func TestMergeManifest(t *testing.T) {
	apk := `<?xml version="1.0" encoding="utf-8" standalone="no"?><manifest xmlns:android="http://schemas.android.com/apk/res/android" package="nz.one.room">
    <uses-permission android:name="android.permission.INTERNET"/>
    <application android:label="one">
        <activity android:name="com.godot.game.GodotApp"/>
    </application>
</manifest>`
	fragment := `<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android">
    <!-- What a call in the background needs. -->
    <uses-permission android:name="android.permission.INTERNET"/>
    <uses-permission android:name="android.permission.FOREGROUND_SERVICE"/>
    <application>
        <service android:name="nz.one.room.KeepAlive" android:exported="false" android:foregroundServiceType="microphone"/>
        <meta-data android:name="org.godotengine.plugin.v2.OneRoom" android:value="nz.one.room.OneRoomPlugin"/>
        <receiver android:name="nz.one.room.Tapped">
            <intent-filter><action android:name="nz.one.room.OPEN"/></intent-filter>
        </receiver>
    </application>
</manifest>`
	got, err := mergeManifest([]byte(apk), []byte(fragment))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		`<uses-permission android:name="android.permission.FOREGROUND_SERVICE"/>`,
		`<service android:name="nz.one.room.KeepAlive" android:exported="false" android:foregroundServiceType="microphone"/>`,
		`<meta-data android:name="org.godotengine.plugin.v2.OneRoom" android:value="nz.one.room.OneRoomPlugin"/>`,
		`<intent-filter><action android:name="nz.one.room.OPEN"/></intent-filter>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("merged manifest lacks %s:\n%s", want, s)
		}
	}
	if n := strings.Count(s, "android.permission.INTERNET"); n != 1 {
		t.Errorf("INTERNET is there %d times:\n%s", n, s)
	}
	if strings.Contains(s, "What a call") {
		t.Errorf("the fragment's comment came along:\n%s", s)
	}
	if strings.Index(s, "nz.one.room.KeepAlive") > strings.Index(s, "</application>") ||
		strings.Index(s, "FOREGROUND_SERVICE") > strings.Index(s, "<application") {
		t.Errorf("an element is out of its place:\n%s", s)
	}
	if _, err := mergeManifest([]byte(apk), []byte("<application/>")); err == nil {
		t.Error("a fragment with no <manifest> was taken")
	}
}
