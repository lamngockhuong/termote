//go:build darwin

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// On macOS the running Termote.app is renamed to Termote.app.old (a
// running bundle can be) and the new one, unpacked by ditto from the zip
// whose sha256 was checked (ditto keeps the bundle's symlinks, modes and
// signature, which Go's archive/zip loses), takes its name; open -n starts
// it. codesign --verify only checks the bundle is whole: the trust is the
// release's Ed25519 signature. A copy run from App Translocation (a
// read-only copy macOS makes of an app opened where it was downloaded), from
// a folder the user cannot write, or of another bundle id is told to update
// by hand.
//
// Off until the whole update has been tried on a real Mac: the app then
// only says a new version exists.
var darwinSwapEnabled = false

const bundleID = "app.ohnice.termote"

type darwinSwap struct{}

func newSwapPlatform() swapPlatform { return darwinSwap{} }

// bundleOf is the .app the exe runs from.
func bundleOf(exe string) (string, bool) {
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	app := filepath.Dir(contents)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(app, ".app") {
		return "", false
	}
	return app, true
}

// plistValue reads key of the bundle's Info.plist.
func plistValue(app, key string) string {
	out, err := exec.Command("/usr/bin/plutil", "-extract", key, "raw", "-o", "-", filepath.Join(app, "Contents", "Info.plist")).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (darwinSwap) locate(exe string) (string, error) {
	if !darwinSwapEnabled {
		return "", errors.New("the app does not update itself on macOS yet; download the new version from " + releasesURL)
	}
	app, ok := bundleOf(exe)
	if !ok {
		return "", errors.New("the app updates itself only when it runs from Termote.app; download the new version from " + releasesURL)
	}
	if strings.Contains(app, "/AppTranslocation/") {
		return "", errors.New("macOS runs the app from a read-only copy (App Translocation): move Termote.app to Applications, open it from there, then update")
	}
	if plistValue(app, "CFBundleIdentifier") != bundleID {
		return "", errors.New("this is not Termote's app bundle; download the new version from " + releasesURL)
	}
	if !writableDir(filepath.Dir(app)) {
		return "", fmt.Errorf("the app cannot write in %s, where it is; download the new version from %s", filepath.Dir(app), releasesURL)
	}
	return app, nil
}

func (darwinSwap) checkCurrent(context.Context, string, string, func(context.Context, string) ([]byte, error)) error {
	return nil
}

func (darwinSwap) prepare(pkg, tmp, _, version string) (string, error) {
	unpacked := filepath.Join(tmp, "unpacked")
	if err := os.Mkdir(unpacked, 0o700); err != nil {
		return "", err
	}
	if out, err := exec.Command("/usr/bin/ditto", "-x", "-k", pkg, unpacked).CombinedOutput(); err != nil {
		return "", fmt.Errorf("cannot unpack the package: %v: %s", err, strings.TrimSpace(string(out)))
	}
	entries, err := os.ReadDir(unpacked)
	if err != nil {
		return "", err
	}
	if len(entries) != 1 || entries[0].Name() != "Termote.app" || !entries[0].IsDir() {
		return "", errors.New("the package does not hold exactly Termote.app")
	}
	app := filepath.Join(unpacked, "Termote.app")
	if plistValue(app, "CFBundleIdentifier") != bundleID {
		return "", errors.New("the package's bundle is not Termote's")
	}
	// The bundle's versions take X.Y.Z only (scripts/package-desktop.sh).
	short, _, _ := strings.Cut(version, "-")
	if got := plistValue(app, "CFBundleShortVersionString"); got != short {
		return "", fmt.Errorf("the package's bundle is v%s, not v%s", got, short)
	}
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", app).CombinedOutput(); err != nil {
		return "", fmt.Errorf("the package's bundle is not whole: %s", strings.TrimSpace(string(out)))
	}
	return app, nil
}

func (darwinSwap) launch(path, nonce string) (*os.Process, error) {
	args := []string{"-n", path}
	if nonce != "" {
		// open(1) passes no environment to the app.
		args = append(args, "--args", nonceFlag+nonce)
	}
	return nil, exec.Command("/usr/bin/open", args...).Run()
}
