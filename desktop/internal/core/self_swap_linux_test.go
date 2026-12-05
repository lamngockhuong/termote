//go:build linux

package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linuxHarness is an AppImage as the runtime mounts it: $APPDIR a FUSE
// mount whose usr/bin/termote-desktop is the running exe, $APPIMAGE the
// file.
func linuxHarness(t *testing.T) (*linuxSwap, map[string]string, string) {
	t.Helper()
	dir := t.TempDir()
	appdir := filepath.Join(dir, ".mount_Termote abc")
	appimage := filepath.Join(dir, "Termote.AppImage")
	os.WriteFile(appimage, []byte("the AppImage"), 0o755)
	mountinfo := filepath.Join(dir, "mountinfo")
	os.WriteFile(mountinfo, []byte("22 1 0:21 / /proc rw - proc proc rw\n"+
		"90 30 0:50 / "+strings.ReplaceAll(appdir, " ", `\040`)+" ro,nosuid,nodev - fuse.Termote.AppImage Termote.AppImage ro,user_id=1000\n"), 0o600)
	env := map[string]string{"APPDIR": appdir, "APPIMAGE": appimage}
	l := &linuxSwap{
		getenv:    func(k string) string { return env[k] },
		selfExe:   func() (string, error) { return filepath.Join(env["APPDIR"], "usr", "bin", "termote-desktop"), nil },
		mountinfo: mountinfo,
		goarch:    "amd64",
	}
	return l, env, appimage
}

func TestSelfSwapLinuxLocate(t *testing.T) {
	l, env, appimage := linuxHarness(t)
	if cur, err := l.locate(""); err != nil || cur != appimage {
		t.Fatalf("%s %v", cur, err)
	}
	refused := func(what string) {
		t.Helper()
		if _, err := l.locate(""); err == nil {
			t.Fatalf("%s: located", what)
		}
	}
	// Inherited from another AppImage: the exe is not under $APPDIR.
	exe := l.selfExe
	l.selfExe = func() (string, error) { return "/usr/bin/termote-desktop", nil }
	refused("another exe")
	l.selfExe = func() (string, error) { return "", errors.New("no") }
	refused("no exe")
	l.selfExe = exe
	// --appimage-extract-and-run: $APPDIR is no mount.
	env["APPDIR"] = filepath.Join(filepath.Dir(appimage), "squashfs-root")
	refused("not a mount")
	env["APPDIR"] = "/proc"
	refused("not FUSE")
	env["APPDIR"] = "relative"
	refused("relative")
	_, env2, _ := linuxHarness(t)
	env["APPDIR"] = ""
	refused("no APPDIR")
	env["APPDIR"] = env2["APPDIR"]
	// $APPIMAGE not a regular file.
	l2, env3, _ := linuxHarness(t)
	env3["APPIMAGE"] = filepath.Dir(env3["APPIMAGE"])
	if _, err := l2.locate(""); err == nil {
		t.Fatal("a directory")
	}
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(appimage, link)
	env3["APPIMAGE"] = link
	if _, err := l2.locate(""); err == nil {
		t.Fatal("a symlink")
	}
	if fuseMount(filepath.Join(t.TempDir(), "none"), "/x") {
		t.Fatal("no mountinfo")
	}
	// A line mountinfo would never hold is skipped.
	bad := filepath.Join(t.TempDir(), "mountinfo")
	os.WriteFile(bad, []byte("garbage\n1 2 3\n"), 0o600)
	if fuseMount(bad, "/x") {
		t.Fatal("a broken line read as a mount")
	}
	// A folder the user cannot write: told to update by hand.
	if os.Geteuid() != 0 {
		l3, _, appimage3 := linuxHarness(t)
		os.Chmod(filepath.Dir(appimage3), 0o555)
		t.Cleanup(func() { os.Chmod(filepath.Dir(appimage3), 0o755) })
		if _, err := l3.locate(""); err == nil || !strings.Contains(err.Error(), "cannot write") {
			t.Fatalf("read-only folder: %v", err)
		}
	}
}

// The release's .deb/.rpm puts the app at /usr/bin/termote-desktop: that
// exact path is told to download the new package, whatever $APPIMAGE holds.
func TestSelfSwapLinuxLocatePackaged(t *testing.T) {
	for _, c := range []struct {
		name, exe string
		inherit   bool
		want      error
	}{
		{"package", "/usr/bin/termote-desktop", false, errPackaged},
		{"package, inherited APPIMAGE", "/usr/bin/termote-desktop", true, errPackaged},
		{"elsewhere", "/usr/local/bin/termote-desktop", false, errNotAppImage},
		{"elsewhere, inherited APPIMAGE", "/usr/local/bin/termote-desktop", true, errNotAppImage},
		{"another name in /usr/bin", "/usr/bin/termote-desktop2", true, errNotAppImage},
	} {
		l, env, _ := linuxHarness(t)
		if !c.inherit {
			delete(env, "APPDIR")
			delete(env, "APPIMAGE")
		}
		exe := c.exe
		l.selfExe = func() (string, error) { return exe, nil }
		if _, err := l.locate(""); err != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// The AppImage's own exe keeps the AppImage's rules.
	l, _, appimage := linuxHarness(t)
	if cur, err := l.locate(""); err != nil || cur != appimage {
		t.Fatalf("AppImage: %s %v", cur, err)
	}
}

func TestSelfSwapLinuxCheckCurrent(t *testing.T) {
	l, _, appimage := linuxHarness(t)
	sum := sha256.Sum256([]byte("the AppImage"))
	listing := []byte(hex.EncodeToString(sum[:]) + "  termote-desktop-2.39.0-linux-amd64.AppImage\n")
	sums := func(_ context.Context, v string) ([]byte, error) {
		if v != "2.39.0" {
			return nil, errors.New("asked for v" + v)
		}
		return listing, nil
	}
	ctx := context.Background()
	if err := l.checkCurrent(ctx, appimage, "2.39.0", sums); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(appimage, []byte("another AppImage"), 0o755)
	if err := l.checkCurrent(ctx, appimage, "2.39.0", sums); err == nil || !strings.Contains(err.Error(), "is not the AppImage of v2.39.0") {
		t.Fatal(err)
	}
	l.goarch = "arm64"
	if err := l.checkCurrent(ctx, appimage, "2.39.0", sums); err == nil {
		t.Fatal("no line for arm64")
	}
	if err := l.checkCurrent(ctx, appimage, "2.38.0", sums); err == nil || !strings.Contains(err.Error(), "cannot check") {
		t.Fatal(err)
	}
	pkg := filepath.Join(t.TempDir(), "p.AppImage")
	os.WriteFile(pkg, []byte("x"), 0o600)
	if p, err := l.prepare(pkg, "", "", ""); err != nil || p != pkg {
		t.Fatal(err)
	}
	if st, _ := os.Stat(pkg); st.Mode().Perm() != 0o755 {
		t.Fatalf("%v", st.Mode())
	}
	if newSwapPlatform() == nil {
		t.Fatal("no platform")
	}
	if unescapeMount(`a\040b\\x`) != `a b\\x` {
		t.Fatal(unescapeMount(`a\040b\\x`))
	}
}
