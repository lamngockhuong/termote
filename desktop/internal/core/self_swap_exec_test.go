//go:build !darwin

package core

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// copyTestBinary copies this test binary to dir/name, a stand-in for the
// app's own file.
func copyTestBinary(t *testing.T, dir, name string) string {
	t.Helper()
	src, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	p := filepath.Join(dir, name)
	dst, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

// The update renames the file of a running copy, starts the new one with
// the nonce, which comes up (its window would stay: not hidden), and puts
// the old one back when asked: real processes, on this OS's own launch.
func TestSelfSwapRunningProcess(t *testing.T) {
	dir := t.TempDir()
	name := "termote-desktop"
	if runtime.GOOS == "windows" {
		name = "termote-desktop.exe"
	}
	cur := copyTestBinary(t, dir, name)
	running := exec.Command(cur)
	running.Env = append(os.Environ(), fakeLinkEnv+"=hold")
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = running.Process.Kill(); _ = running.Wait() })
	next := copyTestBinary(t, t.TempDir(), "next")
	moved := filepath.Join(dir, "next")
	if err := os.Rename(next, moved); err != nil {
		t.Fatal(err)
	}
	if err := swapIn(cur, moved); err != nil {
		t.Fatalf("swap while running: %v", err)
	}
	if _, err := os.Stat(cur + ".old"); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	t.Setenv(fakeLinkEnv, "self-app")
	t.Setenv("CORE_FAKE_APP_DIR", state)
	nonce := newNonce()
	proc, err := newSwapPlatform().launch(cur, nonce)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for readResult(state, nonce) != resultOK {
		if time.Now().After(deadline) {
			t.Fatal("the new copy never came up")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if proc == nil {
		t.Fatal("no process")
	}
	_, _ = proc.Wait()
	if err := restoreOld(cur); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if _, err := os.Stat(cur + ".failed"); err != nil {
		t.Fatal(err)
	}
}
