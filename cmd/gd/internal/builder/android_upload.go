package builder

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"graphics.gd/cmd/gd/internal/ask"
	"graphics.gd/cmd/gd/internal/cryptic"
	"graphics.gd/cmd/gd/internal/cryptic/certloader"
	"graphics.gd/cmd/gd/internal/cryptic/signjar"
	"graphics.gd/cmd/gd/internal/cryptic/zipslicer"
	"graphics.gd/cmd/gd/internal/project"
)

// settingUploadKey is where a project keeps which kind of upload key its app has, in the
// [gd] section of its project.godot:
//
//	[gd]
//
//	android/upload_key="2"
//
// It is the way that the key is made of a passphrase (see [cryptic.UploadCertificate]). gd
// writes it once it has signed the app, so that no version of gd changes the key of an app
// that there is. Nothing that comes of the passphrase is kept: an export has project.godot
// in it.
const settingUploadKey = "android/upload_key"

// parseUploadKey returns the kind of key that the setting says, or 0 if it says none.
func parseUploadKey(setting string) (int, error) {
	if setting = strings.TrimSpace(setting); setting == "" {
		return 0, nil
	}
	version, err := strconv.Atoi(setting)
	if err != nil {
		return 0, fmt.Errorf("%s in the [gd] section of project.godot is %q, which is not one that gd wrote", settingUploadKey, setting)
	}
	if version != cryptic.UploadKeyWeak && version != cryptic.UploadKey {
		return 0, fmt.Errorf("%s in the [gd] section of project.godot is of the kind %d, which this version of gd does not know: use a newer one", settingUploadKey, version)
	}
	return version, nil
}

// fingerprint returns the SHA-256 of a certificate, as Play Console has it.
func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return strings.ReplaceAll(fmt.Sprintf("% X", sum), " ", ":")
}

// errSkip is returned if whoever is asked has a key of their own.
var errSkip = errors.New("signing skipped, you will need to sign the .aab yourself before uploading to Play Console")

// signForUpload signs an .aab with the upload key of a passphrase that is asked for.
func signForUpload(aab, name string, person *ask.Person) error {
	kept, err := parseUploadKey(gdSettings()[settingUploadKey])
	if err != nil {
		return err
	}
	if person == nil {
		fmt.Println("\n" + errSkip.Error())
		return nil
	}
	person.Say("\nFor the .aab to be eligible for upload to Play Console, gd can sign it with an Upload Key derived from a passphrase.")
	person.Say("This means you don't need to manage any keys, as long as you use Google Play's App Signing and the same passphrase")
	person.Say("(and project name) each build. If you forget this or change the project's name, you'll need Google to reset the Upload Key.")
	person.Say("\nLeave the passphrase blank if you would prefer to manage your own Upload Key / App Signing, ie. keystore/jarsigner.\n")
	key, cert, used, err := askUploadKey(kept, name, person)
	if errors.Is(err, errSkip) || errors.Is(err, io.EOF) {
		person.Say("\n%v", errSkip)
		return nil
	}
	if err != nil {
		return err
	}
	if err := signBundle(aab, key, cert); err != nil {
		return fmt.Errorf("the .aab cannot be signed: %w", err)
	}
	if used != kept {
		if err := project.SetSetting("gd", settingUploadKey, strconv.Itoa(used)); err != nil {
			return err
		}
	}
	person.Say("\nSigned. The SHA-256 fingerprint of the upload certificate, which Play Console shows as well, is\n%s", fingerprint(cert))
	if used == cryptic.UploadKeyWeak {
		return offerNewUploadKey(name, person)
	}
	return nil
}

// askUploadKey asks for the passphrase of the key that the app has, or of a new one if it
// has none yet, and returns which kind of key that is.
func askUploadKey(version int, name string, person *ask.Person) (*rsa.PrivateKey, *x509.Certificate, int, error) {
	for {
		passphrase, err := person.Secret("Provide passphrase: ")
		if err != nil {
			return nil, nil, 0, err
		}
		if len(passphrase) == 0 {
			return nil, nil, 0, errSkip
		}
		if ok, err := confirmPassphrase(passphrase, person); err != nil {
			return nil, nil, 0, err
		} else if !ok {
			continue
		}
		if version == 0 {
			person.Say("\nThis project does not say yet which key its app has. If Google Play has an .aab of it already that gd signed with")
			person.Say("a passphrase, it has to be signed with the same key again, which is of an older kind.")
			person.Say("(If you get this wrong, Google refuses the upload and nothing else happens: remove %s", settingUploadKey)
			person.Say("from project.godot, and gd asks again.)")
			uploaded, err := person.Yes("Was this app uploaded to Google Play before, signed by gd?", false)
			if err != nil {
				return nil, nil, 0, err
			}
			version = cryptic.UploadKey
			if uploaded {
				version = cryptic.UploadKeyWeak
			}
		}
		key, cert, err := cryptic.UploadCertificate(version, string(passphrase), name)
		clear(passphrase)
		if err != nil {
			return nil, nil, 0, err
		}
		return key, cert, version, nil
	}
}

// confirmPassphrase has a passphrase typed again.
func confirmPassphrase(passphrase []byte, person *ask.Person) (bool, error) {
	again, err := person.Secret("Confirm passphrase: ")
	if err != nil {
		return false, err
	}
	defer clear(again)
	if string(passphrase) != string(again) {
		person.Say("passphrases do not match, please try again\n")
		return false, nil
	}
	return true, nil
}

// offerNewUploadKey says what to do about a key of the older kind, and makes what Google
// asks for to have another in its place.
func offerNewUploadKey(name string, person *ask.Person) error {
	person.Say("\nWarning: the upload key of this app is of an older kind, which is weaker than it should be, whatever the passphrase is.")
	person.Say("It still works, but have Google replace it when you can. Nothing changes for the people who have the app.")
	yes, err := person.Yes("Make a new key now, to give to Google?", true)
	if err != nil || !yes {
		return nil
	}
	person.Say("\nChoose a new passphrase for it.")
	var passphrase []byte
	for {
		if passphrase, err = person.Secret("New passphrase: "); err != nil || len(passphrase) == 0 {
			person.Say("\nNo new key was made.")
			return nil
		}
		if ok, err := confirmPassphrase(passphrase, person); err != nil {
			return nil
		} else if ok {
			break
		}
	}
	_, cert, err := cryptic.UploadCertificate(cryptic.UploadKey, string(passphrase), name)
	clear(passphrase)
	if err != nil {
		return err
	}
	file := filepath.Join(project.ReleasesDirectory, "android", "upload_certificate.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o644); err != nil {
		return err
	}
	person.Say("\n1. In Play Console, open the app, and in that the page Play app signing (under Protected with Play).")
	person.Say("   At Upload key certificate, choose Request upload key reset, and give it this file, which is not a secret:")
	person.Say("   %s", file)
	person.Say("2. Google tells you from when it takes the new key. Until then, go on as you did.")
	person.Say("3. From then on, have this in the [gd] section of project.godot, in the place of the one that is there,")
	person.Say("   and give gd the new passphrase:")
	person.Say("   %s=\"%s\"", settingUploadKey, strconv.Itoa(cryptic.UploadKey))
	return nil
}

// signBundle signs an .aab, which is a .jar to who signs it.
func signBundle(name string, key *rsa.PrivateKey, cert *x509.Certificate) error {
	aab, err := os.Open(name)
	if err != nil {
		return err
	}
	defer aab.Close()
	r, w := io.Pipe()
	go func() {
		_ = w.CloseWithError(zipslicer.ZipToTar(aab, w))
	}()
	digest, err := signjar.DigestJarStream(r, crypto.SHA256)
	if err == nil {
		// (what is left of it, so that nothing reads the file anymore.)
		_, err = io.Copy(io.Discard, r)
	}
	r.CloseWithError(err)
	if err != nil {
		return err
	}
	patch, _, err := digest.Sign(context.Background(), &certloader.Certificate{
		Leaf:       cert,
		PrivateKey: key,
	}, "upload", false, false, false)
	if err != nil {
		return err
	}
	if _, err := aab.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return patch.Apply(aab, name)
}
