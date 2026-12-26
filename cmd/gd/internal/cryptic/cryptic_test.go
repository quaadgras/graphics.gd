package cryptic_test

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"testing"

	"graphics.gd/cmd/gd/internal/cryptic"
)

// TestUploadCertificate has the certificates that the passphrases of people give. If it
// fails, do not change what is expected: Google would refuse the updates of every app
// that is signed that way. Add another version instead.
func TestUploadCertificate(t *testing.T) {
	for _, test := range []struct {
		version           int
		name              string
		certificate, keys string // the SHA-256 of these, of which the second is that of the public key.
	}{
		// (what gd made at f5c361c19, with crypto/x509.)
		{cryptic.UploadKeyWeak, "my-game", "efa523d2434058180a0cdefb7f93808d6203dfd7c3973953c2702e270ea90650", ""},
		{cryptic.UploadKeyWeak, "My Game (2)", "cac6989e01aef9902739b8d3cae90cf4930e2009034ff62190dd9e3f945b16aa", ""},
		{cryptic.UploadKeyWeak, "Spiel für Zwei", "f3badfc634651f725255472cdf859c9d1e70162fd782eb9e8fa3d7193484542c", ""},
		{cryptic.UploadKeyWeak, "a*b&c@d_e", "eb0026841977ad15a99cbeb615bd02f1c7be535eb68cf407322e191aa3121467", ""},
		{cryptic.UploadKeyWeak, "game_2", "1def3f93a92ffbaa68964a08d629f534e08841ec92a385b27493eac8cdc1973c", ""},
		{cryptic.UploadKeyWeak, "", "e8ca6d4dc363e7325695086cbad51835459bc4fa5f9f4452b701cda93d4074aa", ""},

		// (OpenSSL and a few lines of Python make the same public key of the first.)
		{cryptic.UploadKey, "my-game", "ec7f5d6ef1e67748a11aa7aea8fd34c73889dc620589f8cdaeb9208d8c9576bb", "afa1313fcb41989793549a40264457c8ec3e26f12be4cefd5f30743333db2abc"},
		{cryptic.UploadKey, "Spiel für Zwei", "6e3b383ef0d696e1311eb1905b177c2eaa0ca13f91854451478dbc51b562dead", "cd40d3f5c65648fff401f7b8422631714268f8df59cbed7502213281cf60cc97"},
	} {
		key, cert, err := cryptic.UploadCertificate(test.version, "correct horse", test.name)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(cert.Raw); hex.EncodeToString(sum[:]) != test.certificate {
			t.Errorf("%d %q: the certificate is %x", test.version, test.name, sum)
		}
		if sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo); test.version == cryptic.UploadKey && hex.EncodeToString(sum[:]) != test.keys {
			t.Errorf("%d %q: the public key is %x", test.version, test.name, sum)
		}
		if err := key.Validate(); err != nil || !key.PublicKey.Equal(cert.PublicKey) || key.N.BitLen() != 4096 {
			t.Errorf("%q: %v", test.name, err)
		}
		if err := cert.CheckSignature(x509.SHA256WithRSA, cert.RawTBSCertificate, cert.Signature); err != nil || cert.Subject.CommonName != test.name || cert.NotAfter.Year() != 2055 {
			t.Errorf("%q: %v %v", test.name, cert.Subject, err)
		}
	}
	if _, _, err := cryptic.UploadCertificate(3, "correct horse", "my-game"); err == nil {
		t.Error("there is a key of a kind that is not known")
	}
}
