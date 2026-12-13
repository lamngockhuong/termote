//go:build windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// The pipe is named after this user and the config dir: the Store's copy
// and a zip install's have one each.
func TestPrimaryPipeName(t *testing.T) {
	a, err := instancePipeName(`C:\a\termote-desktop`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := instancePipeName(`C:\a\Termote-Store`)
	u, _ := windows.GetCurrentProcessToken().GetTokenUser()
	if !strings.HasPrefix(a, `\\.\pipe\termote-desktop-`+u.User.Sid.String()+"-") || a == b {
		t.Fatalf("%s %s", a, b)
	}
}

// The usual name taken (another user made it first): the primary listens on
// another name, written to instance.pipe, which a launch follows; the file
// goes with the listener.
func TestPrimaryPipeNameTaken(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	pipe, err := instancePipeName(dir)
	if err != nil {
		t.Fatal(err)
	}
	squat, err := winio.ListenPipe(pipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer squat.Close()
	a := openLock(t, dir)
	shown := servePrimary(t, a)
	file := filepath.Join(dir, instancePipeFile)
	if instancePipeFromFile(dir) == "" {
		t.Fatal("no name file")
	}
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimShown {
		t.Fatalf("second copy: %v", got)
	}
	waitShown(t, shown, 1)
	a.ReleaseRunning()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("name file left: %v", err)
	}
	// A primary on the usual name removes a name file left behind.
	squat.Close()
	if err := os.WriteFile(file, []byte(pipe+"-"+newNonce()), 0o600); err != nil {
		t.Fatal(err)
	}
	c := openLock(t, dir)
	servePrimary(t, c)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("old name file kept: %v", err)
	}
}

// Only a name of the usual name's form is followed.
func TestPrimaryPipeFromFile(t *testing.T) {
	dir := t.TempDir()
	pipe, _ := instancePipeName(dir)
	file := filepath.Join(dir, instancePipeFile)
	for _, s := range []string{`\\.\pipe\other-` + newNonce(), pipe + "-" + "xyz", pipe + "-" + strings.ToUpper(newNonce()), pipe} {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := instancePipeFromFile(dir); got != "" {
			t.Fatalf("%q followed", s)
		}
	}
	good := pipe + "-" + newNonce()
	if err := os.WriteFile(file, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if instancePipeFromFile(dir) != good {
		t.Fatal("a good name not followed")
	}
}

// A pipe another user owns is never sent to.
func TestPrimaryPipeUntrusted(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	servePrimary(t, openLock(t, dir))
	orig := pipeOwner
	t.Cleanup(func() { pipeOwner = orig })
	pipeOwner = func(windows.Handle) (*windows.SID, error) {
		return windows.StringToSid("S-1-5-21-1-2-3-1001")
	}
	if err := sendShow(dir); err == nil {
		t.Fatal("sent to another user's pipe")
	}
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimNoAnswer {
		t.Fatalf("with another user's pipe: %v", got)
	}
	pipeOwner = func(windows.Handle) (*windows.SID, error) {
		return windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	}
	if err := sendShow(dir); err != nil {
		t.Fatalf("SYSTEM's pipe: %v", err)
	}
}
