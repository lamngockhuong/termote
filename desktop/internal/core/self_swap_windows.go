//go:build windows

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// On Windows the running termote-desktop.exe is renamed to .old (Windows
// lets a running exe be renamed, not replaced) and the new one takes its
// exact name: WebView2 keeps the app's data under the exe's name
// (%AppData%\termote-desktop.exe), so a renamed exe would start without
// it. An exe of another name, a folder the user cannot write (Program
// Files), or Smart App Control turned on (it may refuse an unsigned exe the
// app wrote itself) is told to update by hand.

const exeName = "termote-desktop.exe"

// exeMax bounds the exe taken from the zip.
const exeMax = 100 << 20

type windowsSwap struct {
	goarch string
	sac    func() bool
}

func newSwapPlatform() swapPlatform {
	return &windowsSwap{goarch: runtime.GOARCH, sac: smartAppControlOn}
}

func init() {
	renameFile = func(from, to string) error { return renameRetry(from, to, 20) }
	// About a second in all, for a quit.
	quickRenameFile = func(from, to string) error { return renameRetry(from, to, 4) }
}

// renameRetry is os.Rename (MoveFileEx, replacing), tried again up to tries
// times, 250 ms apart, when another program holds the file (Defender
// scanning the new exe).
func renameRetry(from, to string, tries int) error {
	var err error
	for range tries {
		err = os.Rename(from, to)
		if err == nil || !inUse(err) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func (w *windowsSwap) locate(exe string) (string, error) {
	if !strings.EqualFold(filepath.Base(exe), exeName) {
		return "", fmt.Errorf("the app updates itself only when its file is named %s (renamed, it would lose its data); download the new version from %s", exeName, releasesURL)
	}
	if !writableDir(filepath.Dir(exe)) {
		return "", fmt.Errorf("the app cannot write in %s, where it is; download the new version from %s", filepath.Dir(exe), releasesURL)
	}
	if w.sac() {
		return "", errors.New("Smart App Control is on, and it may block an unsigned app; download the new version from " + releasesURL)
	}
	return exe, nil
}

// smartAppControlOn reports Smart App Control on or evaluating.
func smartAppControlOn() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\CI\Policy`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("VerifiedAndReputablePolicyState")
	return err == nil && (v == 1 || v == 2)
}

func (w *windowsSwap) checkCurrent(context.Context, string, string, func(context.Context, string) ([]byte, error)) error {
	return nil
}

func (w *windowsSwap) prepare(pkg, tmp, _, version string) (string, error) {
	dst := filepath.Join(tmp, exeName)
	entry := "termote-desktop-" + version + "-windows-" + w.goarch + "/" + exeName
	if err := extractOne(pkg, entry, dst, 0o755, exeMax); err != nil {
		return "", err
	}
	return dst, nil
}

// detachedProcess and createNewProcessGroup start the new copy apart from
// this one; never hideWindow, which hides a window of its own (SW_HIDE).
const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

func (w *windowsSwap) launch(path, nonce string) (*os.Process, error) {
	cmd := exec.Command(path)
	cmd.Env = launchEnv(nonce)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcessGroup}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}
