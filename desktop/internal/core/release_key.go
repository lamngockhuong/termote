package core

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// The app's own update trusts a release by its signed checksums, as
// `termote update` does (server/release_sign.go, copied: the desktop is a
// module of its own and cannot import the server's package main). The key
// is the same; a test reads the server's source and compares.

// releasePublicKey is the raw Ed25519 public key, base64. A variable for
// tests.
var releasePublicKey = "Or7k5razFbKPXHHupRqpC3u1QUJ1U6ESJghM9us9PaA="

const (
	checksumsName    = "checksums.txt"
	checksumsSigName = "checksums.txt.sig"
	// maxChecksumsSize caps checksums.txt (a few hundred bytes).
	maxChecksumsSize = 64 << 10
	// maxSigSize caps its signature.
	maxSigSize = 1 << 10
)

var errBadSignature = errors.New("checksums.txt is not signed by the Termote release key")

// verifyChecksums checks sig (base64 or raw, as `openssl pkeyutl -sign`
// writes it raw) over checksums with the pinned key.
func verifyChecksums(checksums, sig []byte) error {
	key, err := base64.StdEncoding.DecodeString(releasePublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("no valid release public key in this build")
	}
	if len(sig) != ed25519.SignatureSize {
		if dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig))); err == nil {
			sig = dec
		}
	}
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(ed25519.PublicKey(key), checksums, sig) {
		return errBadSignature
	}
	return nil
}

// checksumOf finds name in a sha256sum listing; "" if not listed.
func checksumOf(listing []byte, name string) string {
	sc := bufio.NewScanner(bytes.NewReader(listing))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0]
		}
	}
	return ""
}
