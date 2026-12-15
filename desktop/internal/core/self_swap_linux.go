//go:build linux

package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// On Linux the app updates itself only when it surely runs from the
// AppImage of Termote it was released as: its exe is $APPDIR/usr/bin/
// termote-desktop, $APPDIR is a FUSE mount, and $APPIMAGE is a regular file
// whose sha256 is the one the running version's signed checksums list for
// its AppImage. A process that only inherited those variables (an editor's
// terminal started from another AppImage), --appimage-extract-and-run, the
// release's .deb or .rpm (/usr/bin) or a build from source is told to update
// by hand.
// The AppImage keeps the name the user gave it: their launcher points there.

type linuxSwap struct {
	getenv    func(string) string
	selfExe   func() (string, error)
	mountinfo string
	goarch    string
}

func newSwapPlatform() swapPlatform {
	return &linuxSwap{
		getenv:    os.Getenv,
		selfExe:   func() (string, error) { return filepath.EvalSymlinks("/proc/self/exe") },
		mountinfo: "/proc/self/mountinfo",
		goarch:    runtime.GOARCH,
	}
}

var errNotAppImage = errors.New("the app updates itself only when it runs from its AppImage; download the new version from " + releasesURL)

// packagedExe is where the release's .deb and .rpm put the app. Decided by
// this exact path alone (no dpkg or rpm is asked), before $APPIMAGE, which a
// copy may have inherited from another AppImage's terminal.
const packagedExe = "/usr/bin/termote-desktop"

var errPackaged = errors.New("installed from a .deb/.rpm package: download the new package from " + releasesURL)

func (l *linuxSwap) locate(string) (string, error) {
	cur, err := l.appLocation()
	if err != nil {
		return "", err
	}
	if !writableDir(filepath.Dir(cur)) {
		return "", fmt.Errorf("the app cannot write in %s, where its AppImage is; download the new version from %s", filepath.Dir(cur), releasesURL)
	}
	return cur, nil
}

// appLocation is what the OS runs this copy from: packagedExe for the
// .deb or .rpm (errPackaged), else the AppImage file, only when the exe is
// $APPDIR/usr/bin/termote-desktop, $APPDIR a FUSE mount and $APPIMAGE a
// regular file (the variables may be inherited from another AppImage's
// terminal). Self-update and opening at login both find the app here.
func (l *linuxSwap) appLocation() (string, error) {
	if exe, err := l.selfExe(); err == nil && exe == packagedExe {
		return packagedExe, errPackaged
	}
	appdir, appimage := l.getenv("APPDIR"), l.getenv("APPIMAGE")
	if appdir == "" || appimage == "" || !filepath.IsAbs(appdir) || !filepath.IsAbs(appimage) {
		return "", errNotAppImage
	}
	exe, err := l.selfExe()
	if err != nil || exe != filepath.Join(appdir, "usr", "bin", "termote-desktop") {
		return "", errNotAppImage
	}
	if !fuseMount(l.mountinfo, filepath.Clean(appdir)) {
		return "", errNotAppImage
	}
	st, err := os.Lstat(appimage)
	if err != nil || !st.Mode().IsRegular() {
		return "", errNotAppImage
	}
	return appimage, nil
}

// fuseMount reports whether dir is a mount point of a FUSE file system in
// the mountinfo file.
func fuseMount(mountinfo, dir string) bool {
	f, err := os.Open(mountinfo)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// id parent major:minor root mountpoint options [optional...] - fstype source superoptions
		pre, post, ok := strings.Cut(sc.Text(), " - ")
		fields, after := strings.Fields(pre), strings.Fields(post)
		if !ok || len(fields) < 5 || len(after) < 1 {
			continue
		}
		if unescapeMount(fields[4]) == dir && (after[0] == "fuse" || strings.HasPrefix(after[0], "fuse.")) {
			return true
		}
	}
	return false
}

// unescapeMount undoes mountinfo's octal escapes (\040 for a space).
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			var n int
			if _, err := fmt.Sscanf(s[i+1:i+4], "%03o", &n); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (l *linuxSwap) checkCurrent(ctx context.Context, cur, version string, sums func(context.Context, string) ([]byte, error)) error {
	listing, err := sums(ctx, version)
	if err != nil {
		return fmt.Errorf("cannot check this AppImage against v%s: %w", version, err)
	}
	want := checksumOf(listing, packageName("linux", l.goarch, version))
	got, err := fileSHA256(cur)
	if err != nil || want == "" || !strings.EqualFold(got, want) {
		return fmt.Errorf("%s is not the AppImage of v%s; download the new version from %s", cur, version, releasesURL)
	}
	return nil
}

func (l *linuxSwap) prepare(pkg, _, _, _ string) (string, error) {
	return pkg, os.Chmod(pkg, 0o755)
}

func (l *linuxSwap) launch(path, nonce string) (*os.Process, error) {
	cmd := exec.Command(path)
	cmd.Env = launchEnv(nonce)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}
