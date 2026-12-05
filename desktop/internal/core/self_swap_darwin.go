//go:build darwin

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
// by hand. The new bundle is written by the app itself, so it carries no
// quarantine: it opens without a Gatekeeper prompt, as the copy the user
// already let run did. open gives no process: the new copy is found by
// the nonce on its command line (pgrep), to see it end early or to end it.
//
// Tried on a Mac (Apple Silicon) with the release's own bundles; a switch
// so tests can see the refusal.
var darwinSwapEnabled = true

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
		return "", unwritableBundleDir(filepath.Dir(app))
	}
	return app, nil
}

// unwritableBundleDir says why a bundle in dir, a folder the app cannot
// write, does not update itself. A copy opened on its disk image (the DMG
// carries no quarantine, so it is not translocated) runs from the read-only
// volume under /Volumes: it is told to drag the app out, where a standard
// user needs ~/Applications (only admins write /Applications).
func unwritableBundleDir(dir string) error {
	if strings.HasPrefix(dir, "/Volumes/") {
		return errors.New("Termote runs from its disk image: drag it to Applications (or ~/Applications) and open it from there")
	}
	return fmt.Errorf("the app cannot write in %s, where it is; download the new version from %s", dir, releasesURL)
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
		// On the command line, where the old copy finds it (pgrep);
		// open(1) passes this environment on as it is.
		args = append(args, "--args", nonceFlag+nonce)
	}
	return nil, exec.Command("/usr/bin/open", args...).Run()
}

// noncePattern matches the command line of a copy started with nonce (hex
// only: nothing in it is special to pgrep's regex).
func noncePattern(nonce string) string { return nonceFlag + nonce }

// running is false only on pgrep's "no match" (1): when pgrep itself fails
// the copy counts as running, and the wait's deadline decides.
func (darwinSwap) running(nonce string) bool {
	err := exec.Command("/usr/bin/pgrep", "-U", strconv.Itoa(os.Getuid()), "-f", "--", noncePattern(nonce)).Run()
	var exit *exec.ExitError
	return !errors.As(err, &exit) || exit.ExitCode() != 1
}

func (darwinSwap) kill(nonce string) {
	_ = exec.Command("/usr/bin/pkill", "-KILL", "-U", strconv.Itoa(os.Getuid()), "-f", "--", noncePattern(nonce)).Run()
}
