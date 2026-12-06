package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// useTestReleaseKey pins a key made for the test and returns its private
// half, which signs the fake releases.
func useTestReleaseKey(t *testing.T) ed25519.PrivateKey {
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

// publishSigned publishes version with a checksums.txt and its signature by
// priv: mode "good", "nosig", "otherkey", "unlisted" (the archive left out
// of checksums.txt), "wrongsum", "base64" (the signature as base64 text).
func (g *fakeReleases) publishSigned(t *testing.T, version string, priv ed25519.PrivateKey, mode string) {
	t.Helper()
	g.publish(t, version, "none")
	name := "termote-" + version + "-linux-amd64.tar.gz"
	if g.goos == "windows" {
		name = "termote-" + version + "-windows-amd64.zip"
	}
	sum := sha(g.assets["v"+version+"/"+name])
	switch mode {
	case "unlisted":
		name = "termote-" + version + "-darwin-arm64.tar.gz"
	case "wrongsum":
		sum = strings.Repeat("0", 64)
	}
	listing := []byte(sum + "  " + name + "\n" + strings.Repeat("1", 64) + "  other.zip\n")
	g.assets["v"+version+"/"+checksumsName] = listing
	if mode == "otherkey" {
		_, priv, _ = ed25519.GenerateKey(rand.Reader)
	}
	sig := ed25519.Sign(priv, listing)
	switch mode {
	case "nosig":
		return
	case "base64":
		sig = []byte(base64.StdEncoding.EncodeToString(sig) + "\n")
	}
	g.assets["v"+version+"/"+checksumsSigName] = sig
}

func TestUpdateChecksTheReleaseSignature(t *testing.T) {
	for _, mode := range []string{"good", "base64"} {
		t.Run(mode, func(t *testing.T) {
			tc, gh, _ := setupUpdate(t)
			gh.publishSigned(t, "1.10.0", useTestReleaseKey(t), mode)
			if code := tc.main([]string{"update", "--version", "1.10.0"}); code != 0 {
				t.Fatalf("code %d stderr %s", code, tc.stderr.String())
			}
			if tc.currentVersion() != "1.10.0" || !strings.Contains(tc.stdout.String(), "Signature and checksum verified") {
				t.Fatalf("current %s\n%s", tc.currentVersion(), tc.stdout.String())
			}
		})
	}
}

// A signed release whose signature is missing or made by another key (a
// release from a pushed tag, an asset replaced later), or whose signed
// listing does not vouch for the archive, installs nothing.
func TestUpdateRefusesUnsignedReleases(t *testing.T) {
	for mode, want := range map[string]string{
		"nosig":    "cannot download checksums.txt.sig",
		"otherkey": "not signed by the Termote release key",
		"unlisted": "does not list",
		"wrongsum": "checksum mismatch",
	} {
		t.Run(mode, func(t *testing.T) {
			tc, gh, svc := setupUpdate(t)
			gh.publishSigned(t, "1.10.0", useTestReleaseKey(t), mode)
			// The .sha256 file matching does not make up for it.
			gh.assets["v1.10.0/termote-1.10.0-linux-amd64.tar.gz.sha256"] = []byte(sha(gh.assets["v1.10.0/termote-1.10.0-linux-amd64.tar.gz"]) + "  termote-1.10.0-linux-amd64.tar.gz\n")
			if code := tc.main([]string{"update", "--version", "1.10.0"}); code != 1 || !strings.Contains(tc.stderr.String(), want) {
				t.Fatalf("code %d stderr %s", code, tc.stderr.String())
			}
			if fileExists(filepath.Join(tc.versionsDir(), "1.10.0")) || tc.currentVersion() != "1.0.0" || len(svc.calls) != 0 {
				t.Fatalf("an unsigned release changed the install (calls %v)", svc.calls)
			}
		})
	}
	// No checksums.txt at all.
	tc, gh, _ := setupUpdate(t)
	priv := useTestReleaseKey(t)
	gh.publishSigned(t, "1.10.0", priv, "good")
	delete(gh.assets, "v1.10.0/"+checksumsName)
	if code := tc.main([]string{"update", "--version", "1.10.0"}); code != 1 || !strings.Contains(tc.stderr.String(), "cannot download checksums.txt") {
		t.Fatalf("code %d stderr %s", code, tc.stderr.String())
	}
}

// A release before firstSignedVersion is checked against its sha256 alone,
// and the user is told so.
func TestUpdateToAnOlderUnsignedRelease(t *testing.T) {
	tc, _, _ := setupUpdate(t)
	if code := tc.main([]string{"update"}); code != 0 {
		t.Fatalf("code %d stderr %s", code, tc.stderr.String())
	}
	if !strings.Contains(tc.stdout.String()+tc.stderr.String(), "v1.0.1 predates signed releases") {
		t.Fatalf("not told:\n%s%s", tc.stdout.String(), tc.stderr.String())
	}
}

// Whoever controls the release list cannot lead an install on a signed
// release back to an unsigned one: without --version the update refuses,
// and nothing is downloaded.
func TestUpdateWillNotLeaveSignedReleasesUnpinned(t *testing.T) {
	tc, gh, svc := setupUpdate(t)
	tc.version = "2.0.0"
	writeFile(t, tc.versionBinary("2.0.0"), "ELF 2.0.0")
	if err := tc.setPointer("current", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	tc.exe = tc.versionBinary("2.0.0")
	gh.tags = []string{"v2.0.0:pre", "v1.9.99"}
	gh.publish(t, "1.9.99", "good")
	if code := tc.main([]string{"update"}); code != 1 || !strings.Contains(tc.stderr.String(), "termote update --version 1.9.99") {
		t.Fatalf("code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
	if fileExists(filepath.Join(tc.versionsDir(), "1.9.99")) || tc.currentVersion() != "2.0.0" || len(svc.calls) != 0 {
		t.Fatalf("an unpinned update left signed releases (calls %v)", svc.calls)
	}
	// Named on purpose, it installs, checked against its sha256.
	if code := tc.main([]string{"update", "--version", "1.9.99"}); code != 0 || tc.currentVersion() != "1.9.99" {
		t.Fatalf("code %d current %s\n%s", code, tc.currentVersion(), tc.stderr.String())
	}
}

// Nor back to an older signed release: whoever marks the newer ones as
// pre-releases would pick one with a fixed flaw. Without --version the
// update refuses and downloads nothing; named, it installs.
func TestUpdateWillNotGoBackUnpinned(t *testing.T) {
	tc, gh, svc := setupUpdate(t)
	tc.version = "2.1.0"
	writeFile(t, tc.versionBinary("2.1.0"), "ELF 2.1.0")
	if err := tc.setPointer("current", "2.1.0"); err != nil {
		t.Fatal(err)
	}
	tc.exe = tc.versionBinary("2.1.0")
	gh.tags = []string{"v2.1.0:pre", "v2.0.0"}
	gh.publishSigned(t, "2.0.0", useTestReleaseKey(t), "good")
	if code := tc.main([]string{"update"}); code != 1 || !strings.Contains(tc.stderr.String(), "termote update --version 2.0.0") {
		t.Fatalf("code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
	if fileExists(filepath.Join(tc.versionsDir(), "2.0.0")) || tc.currentVersion() != "2.1.0" || len(svc.calls) != 0 {
		t.Fatalf("an unpinned update went back (calls %v)", svc.calls)
	}
	if code := tc.main([]string{"update", "--version", "2.0.0"}); code != 0 || tc.currentVersion() != "2.0.0" ||
		!strings.Contains(tc.stdout.String()+tc.stderr.String(), "Downgrading from v2.1.0 to v2.0.0") {
		t.Fatalf("code %d current %s\n%s%s", code, tc.currentVersion(), tc.stdout.String(), tc.stderr.String())
	}
}

// A pre-release install goes back to the newest stable without a pin, as
// the docs tell its user to.
func TestUpdateFromAPreReleaseToStable(t *testing.T) {
	tc, gh, _ := setupUpdate(t)
	tc.version = "2.1.0-rc.1"
	writeFile(t, tc.versionBinary("2.1.0-rc.1"), "ELF 2.1.0-rc.1")
	if err := tc.setPointer("current", "2.1.0-rc.1"); err != nil {
		t.Fatal(err)
	}
	tc.exe = tc.versionBinary("2.1.0-rc.1")
	gh.tags = []string{"v2.1.0-rc.1:pre", "v2.0.0"}
	gh.publishSigned(t, "2.0.0", useTestReleaseKey(t), "good")
	if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "2.0.0" {
		t.Fatalf("code %d current %s\n%s%s", code, tc.currentVersion(), tc.stdout.String(), tc.stderr.String())
	}
}

func TestVerifyChecksums(t *testing.T) {
	priv := useTestReleaseKey(t)
	msg := []byte("abc  termote.tar.gz\n")
	if err := verifyChecksums(msg, ed25519.Sign(priv, msg)); err != nil {
		t.Fatal(err)
	}
	for name, sig := range map[string][]byte{
		"short":     []byte("abc"),
		"other msg": ed25519.Sign(priv, []byte("x")),
		"not b64":   []byte(strings.Repeat("!", 88)),
	} {
		if err := verifyChecksums(msg, sig); err != errBadSignature {
			t.Errorf("%s: %v", name, err)
		}
	}
	releasePublicKey = "not a key"
	if err := verifyChecksums(msg, ed25519.Sign(priv, msg)); err == nil || err == errBadSignature {
		t.Errorf("bad pinned key: %v", err)
	}
	if !releaseSigned(firstSignedVersion) || !releaseSigned("2.0.0") || releaseSigned("1.9.0") {
		t.Error("releaseSigned")
	}
	if checksumOf([]byte("x  *a.zip\nbroken\n"), "a.zip") != "x" || checksumOf(nil, "a.zip") != "" {
		t.Error("checksumOf")
	}
}

func TestFetchSmallRefusesLargeFiles(t *testing.T) {
	tc, gh, _ := setupUpdate(t)
	gh.assets["big"] = []byte(strings.Repeat("a", 2048))
	if _, err := tc.fetchSmall(tc.downloadBase+"/"+updateRepo+"/releases/download/big", 1024); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err %v", err)
	}
}

// signedImageRelease serves release 1.10.0 to cc with checksums.txt signed
// by priv, listing image-digest.txt (holding ref) unless listed is false.
func signedImageRelease(t *testing.T, cc *containerCLI, ref string, listed bool, priv ed25519.PrivateKey) {
	t.Helper()
	gh := &fakeReleases{assets: map[string][]byte{}, goos: "linux"}
	listing := strings.Repeat("1", 64) + "  termote-1.10.0-linux-amd64.tar.gz\n"
	if listed {
		listing += sha([]byte(ref+"\n")) + "  " + imageDigestName + "\n"
	}
	gh.assets["v1.10.0/"+checksumsName] = []byte(listing)
	gh.assets["v1.10.0/"+checksumsSigName] = ed25519.Sign(priv, []byte(listing))
	gh.assets["v1.10.0/"+imageDigestName] = []byte(ref + "\n")
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)
	cc.http, cc.downloadBase = srv.Client(), srv.URL
	cc.version = "1.10.0"
}

// A signed release runs its image by the digest its signed checksums vouch
// for, never by the tag, which the registry lets anyone with push rights move.
func TestContainerUpRunsTheSignedDigest(t *testing.T) {
	cc := newContainerCLI(t)
	ref := containerImage + "@sha256:" + strings.Repeat("ab", 32)
	signedImageRelease(t, cc, ref, true, useTestReleaseKey(t))
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--workspace", t.TempDir()}); code != 0 {
		t.Fatalf("code %d\n%s%s", code, cc.stdout.String(), cc.stderr.String())
	}
	if !cc.runner.called("docker pull "+ref) || cc.runArgs[len(cc.runArgs)-1] != ref {
		t.Fatalf("not run by digest: calls %v, run %v", cc.runner.calls, cc.runArgs)
	}
}

func TestContainerUpRefusesAnUnvouchedImage(t *testing.T) {
	digest := containerImage + "@sha256:" + strings.Repeat("ab", 32)
	for name, c := range map[string]struct {
		ref, want string
		listed    bool
		otherKey  bool
	}{
		"bad signature": {digest, "not signed by the Termote release key", true, true},
		"unlisted":      {digest, "does not match the signed checksums.txt", false, false},
		"a tag":         {containerImage + ":latest", "not a digest of", true, false},
		"other image":   {"docker.io/evil/termote@sha256:" + strings.Repeat("ab", 32), "not a digest of", true, false},
		"short digest":  {containerImage + "@sha256:abc", "not a digest of", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			cc := newContainerCLI(t)
			priv := useTestReleaseKey(t)
			if c.otherKey {
				_, priv, _ = ed25519.GenerateKey(rand.Reader)
			}
			signedImageRelease(t, cc, c.ref, c.listed, priv)
			if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--workspace", t.TempDir()}); code != 1 || !strings.Contains(cc.stderr.String(), c.want) {
				t.Fatalf("code %d stderr %s", code, cc.stderr.String())
			}
			if cc.runArgs != nil || slices.ContainsFunc(cc.runner.calls, func(s string) bool { return strings.HasPrefix(s, "docker pull") }) {
				t.Fatalf("pulled or ran: %v", cc.runner.calls)
			}
		})
	}
}

// The digest file itself missing from a signed release: nothing runs.
func TestContainerUpWithoutImageDigest(t *testing.T) {
	cc := newContainerCLI(t)
	priv := useTestReleaseKey(t)
	gh := &fakeReleases{assets: map[string][]byte{}, goos: "linux"}
	listing := []byte(strings.Repeat("1", 64) + "  termote-1.10.0-linux-amd64.tar.gz\n")
	gh.assets["v1.10.0/"+checksumsName] = listing
	gh.assets["v1.10.0/"+checksumsSigName] = ed25519.Sign(priv, listing)
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)
	cc.http, cc.downloadBase, cc.version = srv.Client(), srv.URL, "1.10.0"
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--workspace", t.TempDir()}); code != 1 || !strings.Contains(cc.stderr.String(), "cannot download image-digest.txt") {
		t.Fatalf("code %d stderr %s", code, cc.stderr.String())
	}
}

// installerReleaseKey is the public key install.sh pins, from its RELEASE_KEY
// block, as raw base64.
func installerReleaseKey(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "RELEASE_KEY='")
	pemText, _, ok2 := strings.Cut(rest, "'")
	block, _ := pem.Decode([]byte(pemText))
	if !ok || !ok2 || block == nil {
		t.Fatalf("install.sh holds no RELEASE_KEY PEM: %q", pemText)
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	pub, isEd := key.(ed25519.PublicKey)
	if err != nil || !isEd {
		t.Fatalf("install.sh RELEASE_KEY is not an Ed25519 public key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(pub)
}

// The CLI and install.sh pin one key (the release workflow checks its
// signature against install.sh's): a placeholder or a mismatch fails here,
// before a build could ship it.
func TestReleaseKeyMatchesInstaller(t *testing.T) {
	if got := installerReleaseKey(t); got != releasePublicKey {
		t.Fatalf("install.sh pins %s, the CLI %s", got, releasePublicKey)
	}
}

// Both installers pin the same key as an allowed-signers line for
// ssh-keygen -Y verify (the release workflow checks checksums.txt.sshsig
// against install.sh's): the ssh-ed25519 blob holds the CLI's key.
func TestReleaseSignerMatchesInstallers(t *testing.T) {
	for file, prefix := range map[string]string{"install.sh": "RELEASE_SIGNER='", "install.ps1": "$ReleaseSigner = '"} {
		b, err := os.ReadFile(filepath.Join("..", "scripts", file))
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(string(b), "\n"+prefix)
		line, _, ok2 := strings.Cut(rest, "'")
		f := strings.Fields(line)
		if !ok || !ok2 || len(f) != 3 || f[0] != "termote-release" || f[1] != "ssh-ed25519" {
			t.Fatalf("%s holds no allowed-signers line: %q", file, line)
		}
		blob, err := base64.StdEncoding.DecodeString(f[2])
		want := append([]byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"), mustDecode(t, releasePublicKey)...)
		if err != nil || !bytes.Equal(blob, want) {
			t.Errorf("%s pins %s, not the CLI's key %s", file, f[2], releasePublicKey)
		}
	}
}

// The download page shows how to check checksums.txt by hand, with the key
// written out (website/src/download-commands.mjs): it must be the one
// install.sh pins, as an allowed-signers line and as PEM.
func TestDownloadPageReleaseKeyMatchesInstaller(t *testing.T) {
	sh, err := os.ReadFile(filepath.Join("..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join("..", "website", "src", "download-commands.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(sh), "\nRELEASE_SIGNER='")
	signer, _, _ := strings.Cut(rest, "'")
	_, rest, _ = strings.Cut(string(sh), "-----BEGIN PUBLIC KEY-----\n")
	pemBody, _, _ := strings.Cut(rest, "\n")
	if signer == "" || pemBody == "" {
		t.Fatalf("install.sh holds no release key: signer %q, PEM %q", signer, pemBody)
	}
	for _, want := range []string{"'" + signer + "'", "'" + pemBody + "'"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("download-commands.mjs does not hold %s, the key install.sh pins", want)
		}
	}
	// every key line of the page is that key
	for _, line := range strings.Split(string(page), "\n") {
		if strings.Contains(line, "ssh-ed25519 ") && !strings.Contains(line, "'"+signer+"'") {
			t.Errorf("download-commands.mjs has another key: %s", line)
		}
	}
}

func mustDecode(t *testing.T, b64 string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A signature made the way the release workflow makes it (openssl pkeyutl,
// raw output) verifies here.
func TestVerifyChecksumsAcceptsOpenSSLSignatures(t *testing.T) {
	if out, err := exec.Command("openssl", "version").Output(); err != nil || !strings.HasPrefix(string(out), "OpenSSL 3") {
		t.Skip("needs OpenSSL 3")
	}
	dir := t.TempDir()
	key, msg, sig := filepath.Join(dir, "k.pem"), filepath.Join(dir, "checksums.txt"), filepath.Join(dir, "checksums.txt.sig")
	if err := os.WriteFile(msg, []byte("abc  termote-1.10.0-linux-amd64.tar.gz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"genpkey", "-algorithm", "ed25519", "-out", key},
		{"pkeyutl", "-sign", "-inkey", key, "-rawin", "-in", msg, "-out", sig},
	} {
		if out, err := exec.Command("openssl", args...).CombinedOutput(); err != nil {
			t.Fatalf("openssl %v: %v %s", args, err, out)
		}
	}
	pubPEM, err := exec.Command("openssl", "pkey", "-in", key, "-pubout").Output()
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(pubPEM)
	pub, _ := x509.ParsePKIXPublicKey(block.Bytes)
	old := releasePublicKey
	releasePublicKey = base64.StdEncoding.EncodeToString(pub.(ed25519.PublicKey))
	t.Cleanup(func() { releasePublicKey = old })
	m, _ := os.ReadFile(msg)
	s, _ := os.ReadFile(sig)
	if err := verifyChecksums(m, s); err != nil {
		t.Fatal(err)
	}
}

// A reply cut short (the connection drops) is an error, never a shorter file.
func TestFetchSmallCutShort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("short"))
	}))
	t.Cleanup(srv.Close)
	tc := newTestCLI(t, "linux")
	tc.http = srv.Client()
	if _, err := tc.fetchSmall(srv.URL+"/checksums.txt", 1024); err == nil {
		t.Fatal("cut-short reply accepted")
	}
}

// A genuine signed list and image of another release, copied into this
// version's assets, runs nothing: the list must name this version's
// archives. A pre-release's list does not count for its stable version.
func TestContainerUpRefusesAnotherVersionsList(t *testing.T) {
	ref := containerImage + "@sha256:" + strings.Repeat("ab", 32)
	for _, other := range []string{"1.9.0", "1.10.0-rc.1", "1.10.01"} {
		cc := newContainerCLI(t)
		priv := useTestReleaseKey(t)
		gh := &fakeReleases{assets: map[string][]byte{}, goos: "linux"}
		listing := []byte(strings.Repeat("1", 64) + "  termote-" + other + "-linux-amd64.tar.gz\n" +
			sha([]byte(ref+"\n")) + "  " + imageDigestName + "\n")
		gh.assets["v1.10.0/"+checksumsName] = listing
		gh.assets["v1.10.0/"+checksumsSigName] = ed25519.Sign(priv, listing)
		gh.assets["v1.10.0/"+imageDigestName] = []byte(ref + "\n")
		srv := httptest.NewServer(gh)
		cc.http, cc.downloadBase, cc.version = srv.Client(), srv.URL, "1.10.0"
		if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--workspace", t.TempDir()}); code != 1 ||
			!strings.Contains(cc.stderr.String(), "is not v1.10.0's") {
			t.Errorf("%s's list: code %d stderr %s", other, code, cc.stderr.String())
		}
		if slices.ContainsFunc(cc.runner.calls, func(s string) bool { return strings.HasPrefix(s, "docker pull") }) {
			t.Errorf("%s's list: pulled %v", other, cc.runner.calls)
		}
		srv.Close()
	}
}

// Every archive name the release job lists counts, the Windows .zip too; a
// name that only starts like one does not.
func TestListsVersion(t *testing.T) {
	sum := strings.Repeat("1", 64)
	for name, want := range map[string]bool{
		"termote-2.13.0-linux-amd64.tar.gz":        true,
		"*termote-2.13.0-windows-amd64.zip":        true,
		"termote-2.13.0-darwin-arm64.tar.gz":       true,
		"termote-2.13.0-rc.1-linux-amd64.tar.gz":   false,
		"termote-2.13.0-linux-amd64.tar.gz.sha256": false,
		"termote-2.13.0-linux.tar.gz":              false,
		"termote-2.13.01-linux-amd64.tar.gz":       false,
		"image-digest.txt":                         false,
	} {
		if got := listsVersion([]byte(sum+"  "+name+"\n"), "2.13.0"); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
