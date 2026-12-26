// Package cryptic makes a private key and its self-signed certificate out of a passphrase, which are the same each time.
//
// Sub-packages for signing .jar files have been primarily sourced from the Go relic signing server.
package cryptic

import (
	"crypto"
	stdrsa "crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	encoding "encoding/asn1"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"math/rand"
	"strings"
	"unicode/utf8"

	"graphics.gd/cmd/gd/internal/cryptic/rsa" // deterministic rsa

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/cryptobyte"
	"golang.org/x/crypto/cryptobyte/asn1"
	"golang.org/x/crypto/pbkdf2"
)

// The ways that the upload key of an app is made of a passphrase and the name of its
// project. Google knows an app by the certificate that comes of it, so what one of these
// returns must never change: another way is another number.
const (
	// UploadKeyWeak is the one of apps that gd signed before there was another. Its keys
	// are weaker than they should be, however good the passphrase is.
	UploadKeyWeak = 1

	// UploadKey is the one of every other app.
	UploadKey = 2
)

// What a guess of a passphrase costs, for UploadKey: the second of the two settings that
// RFC 9106 recommends, which is for where memory is short. The 64 MiB of it are few enough
// for a phone (gd builds on Android as well), and many for each of the cores of a graphics
// card.
const (
	argonPasses  = 3
	argonMemory  = 64 << 10 // KiB
	argonThreads = 4
)

// uploadKeyLabel is what the derivation is for. No other use of a passphrase may have it.
const uploadKeyLabel = "graphics.gd android upload key v2"

// UploadCertificate returns the key that an app is uploaded to Google Play with, and the
// certificate of that. All that comes out of it is made here or fixed by a standard, but
// for the generator of UploadKeyWeak, which Go promises not to change.
func UploadCertificate(version int, passphrase, name string) (*stdrsa.PrivateKey, *x509.Certificate, error) {
	if !utf8.ValidString(name) {
		return nil, nil, fmt.Errorf("the name %q is not text", name)
	}
	var random io.Reader
	switch version {
	case UploadKeyWeak:
		dk := pbkdf2.Key([]byte(passphrase), []byte(name), 100000, 64, sha256.New)
		random = &weak{rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(dk))))}
	case UploadKey:
		// (there is no zero byte in the label, so no two of them with a name are the same.)
		dk := argon2.IDKey([]byte(passphrase), []byte(uploadKeyLabel+"\x00"+name), argonPasses, argonMemory, argonThreads, chacha20.KeySize)
		// (a nonce tells the uses of a key apart, and this one has no other.)
		cipher, err := chacha20.NewUnauthenticatedCipher(dk, make([]byte, chacha20.NonceSize))
		clear(dk)
		if err != nil {
			return nil, nil, err
		}
		random = &stream{cipher}
	default:
		return nil, nil, fmt.Errorf("this version of gd does not know of upload keys of the kind %d", version)
	}
	key, err := rsa.GenerateKey(random, 4096)
	if err != nil {
		return nil, nil, err
	}
	serial := make([]byte, 20)
	if _, err := io.ReadFull(random, serial); err != nil {
		return nil, nil, err
	}
	serial[0] &= 0x7f
	cert, err := selfSigned(name, new(big.Int).SetBytes(serial), (*stdrsa.PrivateKey)(key))
	if err != nil {
		return nil, nil, err
	}
	return (*stdrsa.PrivateKey)(key), cert, nil
}

// weak is the generator of UploadKeyWeak.
type weak struct{ r *rand.Rand }

func (w *weak) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = byte(w.r.Intn(256))
	}
	return len(p), nil
}

// stream is the one of UploadKey: the key stream of ChaCha20 (RFC 8439).
type stream struct{ cipher *chacha20.Cipher }

func (s *stream) Read(p []byte) (n int, err error) {
	clear(p)
	s.cipher.XORKeyStream(p, p)
	return len(p), nil
}

var (
	oidCommonName    = encoding.ObjectIdentifier{2, 5, 4, 3}
	oidSubjectKeyID  = encoding.ObjectIdentifier{2, 5, 29, 14}
	oidRSA           = encoding.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidSHA256WithRSA = encoding.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}
)

// selfSigned makes a certificate byte by byte, as crypto/x509 is free to have something
// else in one some day, which would be another certificate to Google.
func selfSigned(name string, serial *big.Int, key *stdrsa.PrivateKey) (*x509.Certificate, error) {
	algorithm := func(b *cryptobyte.Builder, id encoding.ObjectIdentifier) {
		b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
			b.AddASN1ObjectIdentifier(id)
			b.AddASN1NULL()
		})
	}

	var number cryptobyte.Builder
	number.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
		b.AddASN1BigInt(key.N)
		b.AddASN1Int64(int64(key.E))
	})
	var public cryptobyte.Builder
	public.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
		algorithm(b, oidRSA)
		b.AddASN1BitString(number.BytesOrPanic())
	})
	spki := public.BytesOrPanic()

	who := func(b *cryptobyte.Builder) {
		b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
			if name == "" {
				return
			}
			b.AddASN1(asn1.SET, func(b *cryptobyte.Builder) {
				b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
					b.AddASN1ObjectIdentifier(oidCommonName)
					kind := asn1.UTF8String
					if printable(name) {
						kind = asn1.PrintableString
					}
					b.AddASN1(kind, func(b *cryptobyte.Builder) { b.AddBytes([]byte(name)) })
				})
			})
		})
	}
	var tbs cryptobyte.Builder
	tbs.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
		b.AddASN1(asn1.Tag(0).Constructed().ContextSpecific(), func(b *cryptobyte.Builder) { b.AddASN1Int64(2) }) // v3
		b.AddASN1BigInt(serial)
		algorithm(b, oidSHA256WithRSA)
		who(b)
		b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
			b.AddASN1(asn1.UTCTime, func(b *cryptobyte.Builder) { b.AddBytes([]byte("251209000000Z")) })
			b.AddASN1(asn1.GeneralizedTime, func(b *cryptobyte.Builder) { b.AddBytes([]byte("20550101000000Z")) })
		})
		who(b)
		b.AddBytes(spki)
		b.AddASN1(asn1.Tag(3).Constructed().ContextSpecific(), func(b *cryptobyte.Builder) {
			b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
				b.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
					b.AddASN1ObjectIdentifier(oidSubjectKeyID)
					id := sha1.Sum(spki)
					b.AddASN1(asn1.OCTET_STRING, func(b *cryptobyte.Builder) { b.AddASN1OctetString(id[:]) })
				})
			})
		})
	})
	signed, err := tbs.Bytes()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(signed)
	signature, err := stdrsa.SignPKCS1v15(nil, key, crypto.SHA256, sum[:]) // (which has nothing random in it.)
	if err != nil {
		return nil, err
	}
	var all cryptobyte.Builder
	all.AddASN1(asn1.SEQUENCE, func(b *cryptobyte.Builder) {
		b.AddBytes(signed)
		algorithm(b, oidSHA256WithRSA)
		b.AddASN1BitString(signature)
	})
	der, err := all.Bytes()
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// printable reports whether a name is written as a PrintableString (X.680, 41.4).
func printable(name string) bool {
	return strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789 '()+,-./:=?") == ""
}
