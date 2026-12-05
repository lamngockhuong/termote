//go:build darwin

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testBundle makes dir/Termote.app, ad-hoc signed, at version short.
func testBundle(t *testing.T, dir, id, short string) string {
	t.Helper()
	app := filepath.Join(dir, "Termote.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "termote-desktop"), exe, 0o755)
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleExecutable</key><string>termote-desktop</string>
<key>CFBundleIdentifier</key><string>` + id + `</string>
<key>CFBundleVersion</key><string>` + short + `</string>
<key>CFBundleShortVersionString</key><string>` + short + `</string>
</dict></plist>`
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644)
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--deep", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatalf("codesign: %v %s", err, out)
	}
	return app
}

// zipBundle zips app as the release does (ditto --keepParent).
func zipBundle(t *testing.T, app string) string {
	t.Helper()
	z := filepath.Join(t.TempDir(), "p.zip")
	if out, err := exec.Command("/usr/bin/ditto", "-c", "-k", "--keepParent", app, z).CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v %s", err, out)
	}
	return z
}

func TestSelfSwapDarwinPrepare(t *testing.T) {
	d := darwinSwap{}
	app := testBundle(t, t.TempDir(), bundleID, "2.40.0")
	z := zipBundle(t, app)
	// A pre-release's bundle carries X.Y.Z only.
	got, err := d.prepare(z, t.TempDir(), "", "2.40.0-rc.1")
	if err != nil || filepath.Base(got) != "Termote.app" {
		t.Fatal(got, err)
	}
	if _, err := d.prepare(z, t.TempDir(), "", "2.41.0"); err == nil || !strings.Contains(err.Error(), "not v2.41.0") {
		t.Fatalf("version: %v", err)
	}
	other := zipBundle(t, testBundle(t, t.TempDir(), "com.example.other", "2.40.0"))
	if _, err := d.prepare(other, t.TempDir(), "", "2.40.0"); err == nil || !strings.Contains(err.Error(), "not Termote's") {
		t.Fatalf("id: %v", err)
	}
	// Changed after signing: not whole.
	broken := testBundle(t, t.TempDir(), bundleID, "2.40.0")
	os.WriteFile(filepath.Join(broken, "Contents", "MacOS", "termote-desktop"), []byte("#!/bin/sh\n"), 0o755)
	if _, err := d.prepare(zipBundle(t, broken), t.TempDir(), "", "2.40.0"); err == nil || !strings.Contains(err.Error(), "not whole") {
		t.Fatalf("codesign: %v", err)
	}
	if _, err := d.prepare(filepath.Join(t.TempDir(), "none.zip"), t.TempDir(), "", "2.40.0"); err == nil {
		t.Fatal("no zip")
	}
}

func TestSelfSwapDarwinLocate(t *testing.T) {
	d := darwinSwap{}
	app := testBundle(t, t.TempDir(), bundleID, "2.39.0")
	exe := filepath.Join(app, "Contents", "MacOS", "termote-desktop")
	darwinSwapEnabled = false
	t.Cleanup(func() { darwinSwapEnabled = true })
	if _, err := d.locate(exe); err == nil || !strings.Contains(err.Error(), "macOS yet") {
		t.Fatalf("off: %v", err)
	}
	darwinSwapEnabled = true
	if cur, err := d.locate(exe); err != nil || cur != app {
		t.Fatal(cur, err)
	}
	if _, err := d.locate("/usr/local/bin/termote-desktop"); err == nil {
		t.Fatal("not a bundle")
	}
	tr := filepath.Join(t.TempDir(), "AppTranslocation", "X")
	os.MkdirAll(tr, 0o755)
	trApp := testBundle(t, tr, bundleID, "2.39.0")
	if _, err := d.locate(filepath.Join(trApp, "Contents", "MacOS", "termote-desktop")); err == nil || !strings.Contains(err.Error(), "App Translocation") {
		t.Fatalf("translocated: %v", err)
	}
	other := testBundle(t, t.TempDir(), "com.example.other", "2.39.0")
	if _, err := d.locate(filepath.Join(other, "Contents", "MacOS", "termote-desktop")); err == nil {
		t.Fatal("another bundle")
	}
}

// A copy opened on the mounted DMG is told to drag the app out; any other
// folder it cannot write keeps the generic message.
func TestSelfSwapDarwinUnwritable(t *testing.T) {
	for _, c := range []struct{ dir, want string }{
		{"/Volumes/Termote", "drag it to Applications"},
		{"/Volumes/Termote 1", "drag it to Applications"},
		{"/Applications", "cannot write in /Applications"},
		{"/Volumes", "cannot write in /Volumes"},
	} {
		if err := unwritableBundleDir(c.dir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.dir, err)
		}
	}
}

// A running bundle is renamed and put back.
func TestSelfSwapDarwinBundleSwap(t *testing.T) {
	dir := t.TempDir()
	app := testBundle(t, dir, bundleID, "2.39.0")
	next := testBundle(t, t.TempDir(), bundleID, "2.40.0")
	moved := filepath.Join(dir, ".next.app")
	if err := os.Rename(next, moved); err != nil {
		t.Fatal(err)
	}
	if err := swapIn(app, moved); err != nil {
		t.Fatal(err)
	}
	if plistValue(app, "CFBundleShortVersionString") != "2.40.0" || plistValue(app+".old", "CFBundleShortVersionString") != "2.39.0" {
		t.Fatal("not swapped")
	}
	if err := restoreOld(app); err != nil {
		t.Fatal(err)
	}
	if plistValue(app, "CFBundleShortVersionString") != "2.39.0" || plistValue(app+".failed", "CFBundleShortVersionString") != "2.40.0" {
		t.Fatal("not put back")
	}
}

// The copy open started is found, and ended, by its nonce alone.
func TestSelfSwapDarwinNonceProcs(t *testing.T) {
	d := darwinSwap{}
	nonce, other := newNonce(), newNonce()
	cmd := exec.Command("/bin/sh", "-c", "sleep 60; :", "sh", nonceFlag+nonce)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if !d.running(nonce) {
		t.Fatal("not found by its nonce")
	}
	if d.running(other) {
		t.Fatal("found by another nonce")
	}
	d.kill(other)
	if !d.running(nonce) {
		t.Fatal("ended by another nonce")
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	d.kill(nonce)
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("not ended")
	}
	if d.running(nonce) {
		t.Fatal("still found")
	}
}
