package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The key is the server's: read from its source.
func TestReleaseKeyMatchesServer(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "server", "release_sign.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), `var releasePublicKey = "`)
	key, _, ok2 := strings.Cut(rest, `"`)
	if !ok || !ok2 || key != releasePublicKey {
		t.Fatalf("server key %q, app key %q", key, releasePublicKey)
	}
	// The checks are the server's text too.
	own, err := os.ReadFile("release_key.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"func verifyChecksums(checksums, sig []byte) error {", "func checksumOf(listing []byte, name string) string {"} {
		if a, c := funcBody(string(b), fn), funcBody(string(own), fn); a == "" || a != c {
			t.Errorf("%s differs from the server's", fn)
		}
	}
}

// testReleaseKey makes a key pair, pins its public half for the test, and
// returns the private one.
func testReleaseKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := releasePublicKey
	releasePublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { releasePublicKey = old })
	return priv
}

func TestReleaseKeyVerify(t *testing.T) {
	priv := testReleaseKey(t)
	listing := []byte("abc  termote-desktop-2.40.0-linux-amd64.AppImage\ndef *termote-2.40.0-linux-amd64.tar.gz\n")
	sig := ed25519.Sign(priv, listing)
	if err := verifyChecksums(listing, sig); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksums(listing, []byte(base64.StdEncoding.EncodeToString(sig)+"\n")); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksums(append(listing, 'x'), sig); err != errBadSignature {
		t.Fatal(err)
	}
	if err := verifyChecksums(listing, []byte("short")); err != errBadSignature {
		t.Fatal(err)
	}
	releasePublicKey = "!"
	if err := verifyChecksums(listing, sig); err == nil || err == errBadSignature {
		t.Fatal(err)
	}
	if checksumOf(listing, "termote-desktop-2.40.0-linux-amd64.AppImage") != "abc" || checksumOf(listing, "termote-2.40.0-linux-amd64.tar.gz") != "def" ||
		checksumOf(listing, "termote-desktop-2.40.0-linux-arm64.AppImage") != "" {
		t.Fatal("checksumOf")
	}
}
