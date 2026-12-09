//go:build darwin

package core

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestSelfSwapDarwinReal updates a real Termote.app, in a folder of its own,
// the whole way: the release's signature and sha256, ditto, codesign, the
// rename to Termote.app.old, open -n, the new copy's word, and the next
// start's cleanup. It runs only when asked:
//
//	TERMOTE_DESKTOP_TEST_MAC_APP     the Termote.app to update, a copy (never
//	                                 /Applications/Termote.app itself)
//	TERMOTE_DESKTOP_TEST_MAC_TO      the version to update to
//	TERMOTE_DESKTOP_TEST_MAC_EXPECT  ok (the new copy comes up), abandoned (it
//	                                 never says so: the old one comes back) or
//	                                 refused:<text> (the copy cannot update itself)
//	TERMOTE_DESKTOP_TEST_MAC_PKG     optional: a zip of Termote.app served as
//	                                 release TO, signed with a test key, instead
//	                                 of GitHub's release
//
// HOME must not be the user's own: the copies it starts (which inherit this
// environment through open) keep their state under it. Every process run from
// the app's folder is ended when the test ends. Run from that bundle itself
// (the test binary as its executable, started with open) it updates the copy
// LaunchServices started, as the app would.
func TestSelfSwapDarwinReal(t *testing.T) {
	app := os.Getenv("TERMOTE_DESKTOP_TEST_MAC_APP")
	if app == "" {
		t.Skip("TERMOTE_DESKTOP_TEST_MAC_APP is not set")
	}
	to, expect := os.Getenv("TERMOTE_DESKTOP_TEST_MAC_TO"), os.Getenv("TERMOTE_DESKTOP_TEST_MAC_EXPECT")
	app, err := filepath.EvalSymlinks(app)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(app) != "Termote.app" || app == "/Applications/Termote.app" {
		t.Fatalf("%s: a copy of Termote.app only, never the installed one", app)
	}
	if u, err := user.Current(); err != nil || filepath.Clean(os.Getenv("HOME")) == filepath.Clean(u.HomeDir) {
		t.Fatal("set HOME to a directory of the test's own")
	}
	folder := filepath.Dir(app)
	t.Cleanup(func() { endProcessesUnder(t, folder) })
	was := darwinSwapEnabled
	darwinSwapEnabled = true
	t.Cleanup(func() { darwinSwapEnabled = was })

	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		t.Fatal(err)
	}
	// Run from the bundle, or from the read-only copy macOS made of it.
	inBundle := strings.HasPrefix(exe, app+"/") || strings.Contains(exe, "/AppTranslocation/")
	if !inBundle {
		exe = filepath.Join(app, "Contents", "MacOS", "termote-desktop")
	}
	from := plistValue(app, "CFBundleShortVersionString")
	dir, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := OpenInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lock.Close)
	s := &SelfInstaller{
		dir: dir, version: from, exe: exe, lock: lock, fetch: newReleaseFetcher(), plat: darwinSwap{},
		goos: "darwin", goarch: runtime.GOARCH, now: time.Now, wait: 30 * time.Second,
	}
	if pkg := os.Getenv("TERMOTE_DESKTOP_TEST_MAC_PKG"); pkg != "" {
		b, err := os.ReadFile(pkg)
		if err != nil {
			t.Fatal(err)
		}
		rel := newFakeRelease(t)
		rel.publish(to, map[string][]byte{packageName("darwin", runtime.GOARCH, to): b})
		s.fetch = rel.fetcher("/dl/")
	}
	t.Logf("updating %s (v%s, run from %s) to v%s; config in %s", app, from, exe, to, dir)
	logXattrs(t, app)

	if want, ok := strings.CutPrefix(expect, "refused:"); ok {
		supported, why := s.Supported()
		if supported || !strings.Contains(why, want) {
			t.Fatalf("supported %v: %q, want a refusal with %q", supported, why, want)
		}
		if _, err := s.Apply(context.Background(), to, func(string) {}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("apply: %v", err)
		}
		t.Logf("refused: %s", why)
		return
	}
	if ok, why := s.Supported(); !ok {
		t.Fatalf("not supported: %s", why)
	}
	h, err := s.Apply(context.Background(), to, func(step string) { t.Logf("step: %s", step) })
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := plistValue(app, "CFBundleShortVersionString"); got != strings.SplitN(to, "-", 2)[0] {
		t.Fatalf("Termote.app is v%s after the swap", got)
	}
	if got := plistValue(app+".old", "CFBundleShortVersionString"); got != from {
		t.Fatalf("Termote.app.old is v%s", got)
	}
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", "--verbose=2", app).CombinedOutput(); err != nil {
		t.Fatalf("codesign of the new bundle: %v %s", err, out)
	} else {
		t.Logf("codesign: %s", strings.TrimSpace(string(out)))
	}
	logXattrs(t, app)
	if out, _ := exec.Command("/usr/bin/xattr", "-p", "com.apple.quarantine", app).CombinedOutput(); !strings.Contains(string(out), "No such xattr") {
		t.Errorf("the new bundle is quarantined: %s", out)
	}
	out, _ := exec.Command("/usr/sbin/spctl", "-a", "-vv", app).CombinedOutput()
	t.Logf("spctl: %s", strings.TrimSpace(string(out)))

	start := time.Now()
	h.Run()
	result := readResult(dir, h.marker.Nonce)
	t.Logf("handoff: %q after %s", result, time.Since(start).Round(time.Millisecond))
	switch expect {
	case "ok":
		if result != resultOK {
			t.Fatalf("the new copy did not come up: %q", result)
		}
		pids := waitProcesses(t, app+"/Contents/MacOS/", 1)
		args := processArgs(t, pids[0])
		if !strings.Contains(args, nonceFlag+h.marker.Nonce) {
			t.Fatalf("the new copy runs without the nonce: %s", args)
		}
		t.Logf("new copy: pid %d: %s", pids[0], args)
		// Quit it, and end this copy's part (the app quits, its locks go
		// with it), then start it as a user would: that start removes what
		// the update left.
		endProcessesUnder(t, folder)
		lock.Close()
		if _, err := os.Stat(app + ".old"); err != nil {
			t.Fatalf("Termote.app.old went before the next start: %v", err)
		}
		if err := exec.Command("/usr/bin/open", "-n", app).Run(); err != nil {
			t.Fatalf("open: %v", err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			_, oldErr := os.Lstat(app + ".old")
			_, mErr := os.Lstat(filepath.Join(dir, markerName))
			_, tErr := os.Lstat(h.marker.Tmp)
			if os.IsNotExist(oldErr) && os.IsNotExist(mErr) && os.IsNotExist(tErr) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the next start left: .old %v, marker %v, tmp %v", oldErr, mErr, tErr)
			}
			time.Sleep(200 * time.Millisecond)
		}
		waitProcesses(t, app+"/Contents/MacOS/", 1)
		t.Logf("the next start removed Termote.app.old, the marker and %s", filepath.Base(h.marker.Tmp))
	case "abandoned":
		if result != resultAbandoned {
			t.Fatalf("result %q", result)
		}
		if got := plistValue(app, "CFBundleShortVersionString"); got != from {
			t.Fatalf("Termote.app is v%s after giving up", got)
		}
		if got := plistValue(app+".failed", "CFBundleShortVersionString"); got != strings.SplitN(to, "-", 2)[0] {
			t.Fatalf("Termote.app.failed is v%s", got)
		}
		if !inBundle {
			// The old version started again (as the test runs outside it,
			// the one process there is that copy or the new one it left).
			waitProcesses(t, app+"/Contents/MacOS/", 1)
		}
	default:
		t.Fatalf("TERMOTE_DESKTOP_TEST_MAC_EXPECT %q", expect)
	}
	for _, p := range processesUnder(t, folder) {
		t.Logf("running: pid %d: %s", p, processArgs(t, p))
	}
}

func logXattrs(t *testing.T, app string) {
	t.Helper()
	out, _ := exec.Command("/usr/bin/xattr", "-l", app).CombinedOutput()
	t.Logf("xattr %s: %q", filepath.Base(app), strings.TrimSpace(string(out)))
}

// processesUnder is the pids, other than this one, whose command starts
// with prefix.
func processesUnder(t *testing.T, prefix string) []int {
	t.Helper()
	out, err := exec.Command("/bin/ps", "-axww", "-o", "pid=,command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid == os.Getpid() || !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), f[0])), prefix) {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

func processArgs(t *testing.T, pid int) string {
	t.Helper()
	out, _ := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}

// waitProcesses waits until n processes run under prefix.
func waitProcesses(t *testing.T, prefix string, n int) []int {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if pids := processesUnder(t, prefix); len(pids) >= n {
			return pids
		}
		if time.Now().After(deadline) {
			t.Fatalf("no process runs from %s", prefix)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// endProcessesUnder ends every process, but this one, run from folder.
func endProcessesUnder(t *testing.T, folder string) {
	t.Helper()
	prefix := folder + "/"
	for _, p := range processesUnder(t, prefix) {
		_ = syscall.Kill(p, syscall.SIGTERM)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(processesUnder(t, prefix)) > 0 && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	for _, p := range processesUnder(t, prefix) {
		t.Logf("killing pid %d", p)
		_ = syscall.Kill(p, syscall.SIGKILL)
	}
}
