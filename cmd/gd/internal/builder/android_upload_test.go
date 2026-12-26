//go:build linux

package builder

import (
	"archive/zip"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"graphics.gd/cmd/gd/internal/ask"
	"graphics.gd/cmd/gd/internal/ask/asktest"
	"graphics.gd/cmd/gd/internal/cryptic"
	"graphics.gd/cmd/gd/internal/cryptic/signjar"
	"graphics.gd/cmd/gd/internal/project"
)

func TestSignForUpload(t *testing.T) {
	dir := t.TempDir()
	was, wasReleases := project.GraphicsDirectory, project.ReleasesDirectory
	defer func() { project.GraphicsDirectory, project.ReleasesDirectory = was, wasReleases }()
	project.GraphicsDirectory, project.ReleasesDirectory = dir, filepath.Join(dir, "releases")
	os.MkdirAll(filepath.Join(dir, "releases", "android"), 0o755)
	aab := filepath.Join(dir, "releases", "android", "my-game.aab")
	settings := func(gd string) {
		os.WriteFile(filepath.Join(dir, "project.godot"), []byte("[application]\n\nconfig/name=\"x\"\n"+gd), 0o644)
	}
	const (
		weak = "my old one"
		good = "four words are enough"
	)
	// sign has the conversation of a build, and returns who signed the .aab.
	sign := func(name string, talk func(*asktest.Terminal)) string {
		t.Helper()
		file, err := os.Create(aab)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(file)
		for _, name := range []string{"BundleConfig.pb", "base/manifest/AndroidManifest.xml", "base/dex/classes.dex"} {
			w, _ := z.Create(name)
			w.Write([]byte(strings.Repeat(name, 1000)))
		}
		z.Close()
		file.Close()
		terminal := asktest.New(t)
		done := make(chan error, 1)
		go func() { done <- signForUpload(aab, name, ask.At(terminal.Side, terminal.Side)) }()
		talk(terminal)
		if err := <-done; err != nil {
			t.Fatalf("%v\n%s", err, terminal.Screen())
		}
		for _, secret := range []string{weak, good} {
			if strings.Contains(terminal.Screen(), secret) {
				t.Errorf("%q is shown\n%s", secret, terminal.Screen())
			}
		}
		r, err := zip.OpenReader(aab)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		signatures, err := signjar.Verify(&r.Reader, false)
		if err != nil || len(signatures) == 0 {
			return ""
		}
		return fingerprint(signatures[0].Certificate)
	}
	gd := func() string { return gdSettings()[settingUploadKey] }

	// a new app has a key of the new kind.
	settings("")
	first := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good+"!")
		s.Expect("do not match")
		s.Hidden("Provide passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good)
		s.Type("signed by gd? [y/n] ", "")
		s.Type("Please answer y or n.", "n")
		s.Expect("Signed.")
	})
	if first == "" || gd() != "2" {
		t.Fatalf("%q signed it, and the project has %q", first, gd())
	}
	if jarsigner, err := exec.LookPath("jarsigner"); err == nil {
		if text, err := exec.Command(jarsigner, "-verify", aab).CombinedOutput(); err != nil || !strings.Contains(string(text), "jar verified") {
			t.Errorf("%v\n%s", err, text)
		}
	}
	// the next time it is not asked which kind it is, and has the same one.
	if again := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good)
		s.Expect("Signed.")
	}); again != first || gd() != "2" {
		t.Errorf("%q signed it, and the project has %q", again, gd())
	}
	// a project of another name has another key.
	if who := sign("my-game-2", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good)
		s.Expect("Signed.")
	}); who == "" || who == first {
		t.Errorf("%q signed it", who)
	}
	// without a passphrase it is not signed.
	if who := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", "")
		s.Expect("signing skipped")
	}); who != "" {
		t.Errorf("%q signed it", who)
	}

	// an app that Google has keeps its key.
	settings("\n[gd]\n\nengine/options=\"lto=full\"\n")
	_, old, err := cryptic.UploadCertificate(cryptic.UploadKeyWeak, weak, "my-game")
	if err != nil {
		t.Fatal(err)
	}
	if who := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", weak)
		s.Hidden("Confirm passphrase: ", weak)
		s.Type("signed by gd? [y/n] ", "y")
		s.Expect("Warning: ")
		s.Type("[y/N] ", "")
	}); who != fingerprint(old) || gd() != "1" || gdSettings()["engine/options"] != "lto=full" {
		t.Errorf("%q signed it, and the project has %q", who, gd())
	}
	// and is told of it, until there is another.
	if who := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", weak)
		s.Hidden("Confirm passphrase: ", weak)
		s.Type("[y/N] ", "y")
		s.Hidden("New passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good)
		s.Expect("Request upload key reset")
		s.Expect(settingUploadKey + `="2"`)
	}); who != fingerprint(old) {
		t.Errorf("%q signed it", who)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "releases", "android", "upload_certificate.pem"))
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("there is no certificate for Google")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || fingerprint(cert) != first {
		t.Errorf("Google gets %v %v", fingerprint(cert), err)
	}
	settings("\n[gd]\n\n" + settingUploadKey + "=\"2\"\n")
	if who := sign("my-game", func(s *asktest.Terminal) {
		s.Hidden("Provide passphrase: ", good)
		s.Hidden("Confirm passphrase: ", good)
	}); who != first {
		t.Errorf("%q signed it", who)
	}

	// nobody is asked if there is no terminal, and what is not known is not guessed.
	if err := signForUpload(aab, "my-game", ask.At(nil, nil)); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"0", "3", "x", "2:4E"} {
		if _, err := parseUploadKey(bad); err == nil {
			t.Errorf("%q is one", bad)
		}
	}
}

// TestSignBundle has what cannot be signed told of, and left as it is.
func TestSignBundle(t *testing.T) {
	name := filepath.Join(t.TempDir(), "x.aab")
	os.WriteFile(name, []byte("not a bundle"), 0o644)
	key, cert, err := cryptic.UploadCertificate(cryptic.UploadKey, "four words are enough", "x")
	if err != nil {
		t.Fatal(err)
	}
	if signBundle(name, key, cert) == nil || signBundle(name+"x", key, cert) == nil {
		t.Error("it is signed")
	}
	if data, _ := os.ReadFile(name); string(data) != "not a bundle" {
		t.Errorf("it is %q", data)
	}
}
