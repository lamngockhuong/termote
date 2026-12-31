package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core/installer"
)

// Each target runs its installer from a private temporary copy: sh -s with
// the copy on stdin on Linux, macOS and inside WSL, PowerShell's -File on
// Windows.
func TestTargetInstaller(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		t      Target
		goos   string
		argv   []string
		stdin  bool
		script []byte
		ext    string
	}{
		{NativeTarget(""), "linux", []string{"/bin/sh", "-s"}, true, installer.Shell(), ".sh"},
		{NativeTarget(""), "darwin", []string{"/bin/sh", "-s"}, true, installer.Shell(), ".sh"},
		{WSLTarget("Ubuntu"), "windows", []string{"wsl.exe", "-d", "Ubuntu", "--exec", "/bin/sh", "-s"}, true, installer.Shell(), ".sh"},
		{NativeTarget(""), "windows", []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}, false, installer.PowerShell(), ".ps1"},
	}
	for _, c := range cases {
		argv, file, stdin, err := c.t.installer(c.goos, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := c.argv
		if !stdin {
			want = append(append([]string(nil), c.argv...), file)
		}
		if !reflect.DeepEqual(argv, want) || stdin != c.stdin || filepath.Dir(file) != dir || filepath.Ext(file) != c.ext {
			t.Errorf("%s %s: %q %q %v", c.t.ID, c.goos, argv, file, stdin)
		}
		got, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(got, c.script) {
			t.Errorf("%s %s: the file is not the script (%v)", c.t.ID, c.goos, err)
		}
		if st, err := os.Stat(file); runtime.GOOS != "windows" && (err != nil || st.Mode().Perm() != 0o600) {
			t.Errorf("%s: mode %v %v", file, st.Mode(), err)
		}
	}
	if _, _, _, err := NativeTarget("").installer("linux", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("no dir: no error")
	}
}

// The installer gets the app's environment without TERMOTE_* and the
// GitHub tokens, whatever their case.
func TestInstallerEnv(t *testing.T) {
	got := InstallerEnv([]string{"PATH=/bin", "TERMOTE_VERSION=1.0.0", "termote_skip_signature_check=1", "GH_TOKEN=x",
		"github_token=y", "HOME=/h", "GH_TOKENS=kept", "MY_TERMOTE_X=kept"})
	want := []string{"PATH=/bin", "HOME=/h", "GH_TOKENS=kept", "MY_TERMOTE_X=kept"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}

// fakeInstalls runs a fake installer: it records what it was given and
// writes out, ending with err.
type fakeInstall struct {
	argv, env []string
	stdin     string
	file      string
	out       string
	err       error
	spawnErr  error
}

func newFakeInstalls(f *fakeInstall, environ []string) *Installs {
	in := NewInstalls()
	in.Environ = func() []string { return environ }
	in.Spawn = func(argv, env []string, stdin *os.File, out io.Writer) (func() error, error) {
		if f.spawnErr != nil {
			return nil, f.spawnErr
		}
		f.argv, f.env = argv, env
		if stdin != nil {
			b, _ := io.ReadAll(stdin)
			f.stdin, f.file = string(b), stdin.Name()
		} else {
			f.file = argv[len(argv)-1]
		}
		out.Write([]byte(f.out))
		return func() error { return f.err }, nil
	}
	return in
}

// An install is asked, runs the installer the app carries with a clean
// environment, then waits for its first start; the page reads each step.
func TestInstallsRun(t *testing.T) {
	f := &fakeInstall{out: "Downloading Termote 2.40.0...\nSignature verified.\n"}
	in := newFakeInstalls(f, []string{"PATH=/bin", "TERMOTE_VERSION=1.0.0", "GH_TOKEN=x"})
	tg := WSLTarget("Ubuntu")
	if st := in.Status(tg); st.State != InstallIdle || st.Target != tg.Label {
		t.Fatalf("idle %+v", st)
	}
	if err := in.Run(tg); !errors.Is(err, errNoInstall) {
		t.Fatalf("run without Begin: %v", err)
	}
	if !in.Begin(tg, "") || in.Begin(tg, "") {
		t.Fatal("Begin: one asked at a time")
	}
	if st := in.Status(tg); st.State != InstallConfirming {
		t.Fatalf("asked %+v", st)
	}
	in.Finish(tg, "", nil) // not starting yet: nothing
	if err := in.Run(tg); err != nil {
		t.Fatal(err)
	}
	if want := []string{"wsl.exe", "-d", "Ubuntu", "--exec", "/bin/sh", "-s"}; !reflect.DeepEqual(f.argv, want) {
		t.Fatalf("argv %q", f.argv)
	}
	if !reflect.DeepEqual(f.env, []string{"PATH=/bin"}) {
		t.Fatalf("env %q", f.env)
	}
	if f.stdin != string(installer.Shell()) {
		t.Fatal("stdin is not install.sh")
	}
	if _, err := os.Stat(f.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the script's copy is still there: %v", err)
	}
	st := in.Status(tg)
	if st.State != InstallStarting || !st.Installed || len(st.Lines) != 2 || st.Lines[1] != "Signature verified." {
		t.Fatalf("starting %+v", st)
	}
	if in.Begin(tg, "") {
		t.Fatal("Begin while it starts")
	}
	in.Finish(tg, "the PATH could not be read", nil)
	if st := in.Status(tg); st.State != InstallDone || st.Warning != "the PATH could not be read" {
		t.Fatalf("done %+v", st)
	}
	// Once ended, another may start; a start that fails says so.
	if !in.Begin(tg, "") || in.Run(tg) != nil {
		t.Fatal("second install")
	}
	in.Finish(tg, "", errors.New("restart refused\nmore"))
	if st := in.Status(tg); st.State != InstallFailed || !st.Installed || !strings.HasSuffix(st.Message, "did not start: restart refused") {
		t.Fatalf("start failed %+v", st)
	}
}

// An installer that fails, or cannot start, ends the install with what it
// said; Windows runs install.ps1 by file, nothing on stdin.
func TestInstallsRunFails(t *testing.T) {
	f := &fakeInstall{out: "termote install: CHECKSUM MISMATCH\n", err: errors.New("exit status 1")}
	in := newFakeInstalls(f, nil)
	tg := NativeTarget("")
	in.Begin(tg, "")
	if err := in.Run(tg); err == nil {
		t.Fatal("no error")
	}
	st := in.Status(tg)
	if st.State != InstallFailed || st.Installed || st.Lines[0] != "termote install: CHECKSUM MISMATCH" || !strings.Contains(st.Message, "nothing was started") {
		t.Fatalf("%+v", st)
	}
	in.Finish(tg, "", nil) // failed: stays so
	if in.Status(tg).State != InstallFailed {
		t.Fatal("Finish changed a failed install")
	}
	f.spawnErr = errors.New("powershell.exe: not found")
	in.Begin(tg, "")
	if err := in.Run(tg); err == nil || in.Status(tg).Lines[0] != "powershell.exe: not found" {
		t.Fatalf("%v %+v", err, in.Status(tg))
	}
}

// A question left unanswered past updateAskWait, or answered no, blocks
// nothing.
func TestInstallsAskExpires(t *testing.T) {
	in := newFakeInstalls(&fakeInstall{}, nil)
	now := time.Unix(1000, 0)
	in.now = func() time.Time { return now }
	tg := NativeTarget("")
	in.Begin(tg, "")
	in.Cancel(tg)
	if in.Status(tg).State != InstallIdle || !in.Begin(tg, "") {
		t.Fatal("cancel")
	}
	now = now.Add(updateAskWait)
	if in.Status(tg).State != InstallIdle || !in.Begin(tg, "") {
		t.Fatal("an old question still holds the target")
	}
	in.Cancel(NativeTarget("")) // asked: dropped
	in.Cancel(tg)               // nothing asked: nothing
}

// The real spawner gives the installer its environment and the script's
// file on stdin, and the run's output.
func TestSpawnInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	file := filepath.Join(t.TempDir(), "s.sh")
	_ = os.WriteFile(file, []byte("echo \"$FOO ${TERMOTE_VERSION:-none}\"\nexit 3\n"), 0o600)
	in, _ := os.Open(file)
	defer in.Close()
	// wait returns once all the output was copied.
	var out bytes.Buffer
	wait, err := SpawnInstaller([]string{"/bin/sh", "-s"}, InstallerEnv([]string{"FOO=bar", "TERMOTE_VERSION=1.0.0"}), in, &out)
	if err != nil {
		t.Fatal(err)
	}
	var ee *exec.ExitError
	if err := wait(); !errors.As(err, &ee) || ee.ExitCode() != 3 || out.String() != "bar none\n" {
		t.Fatalf("%v %q", err, out.String())
	}
	if _, err := SpawnInstaller(nil, nil, nil, &out); err == nil {
		t.Fatal("no argv: no error")
	}
}

func TestInstallConfirmText(t *testing.T) {
	if s := installConfirmText("en", NativeTarget(""), "windows", "amd64", ""); !strings.Contains(s, "install.ps1") || !strings.Contains(s, `%LOCALAPPDATA%\termote`) {
		t.Fatal(s)
	}
	for _, s := range []string{installConfirmText("en", WSLTarget("Ubuntu"), "windows", "amd64", ""), installConfirmText("en", NativeTarget(""), "darwin", "amd64", "")} {
		if !strings.Contains(s, "install.sh") || !strings.Contains(s, "~/.local/share/termote") || !strings.Contains(s, "without a web port") {
			t.Fatal(s)
		}
	}
	if !strings.HasPrefix(InstallConfirmText("en", WSLTarget("Ubuntu"), ""), "Install Termote on WSL: Ubuntu?") {
		t.Fatal(InstallConfirmText("en", WSLTarget("Ubuntu"), ""))
	}
}

var installKeyRe = regexp.MustCompile(`href="/desktop/install\?start=1&amp;key=([0-9a-f]{32})"`)

// The offline page's Install is a link with a one-time key, taken only
// while the page tells Termote is not installed; it only asks the app.
func TestProxyInstallFromOfflinePage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	info := OfflineInfo{Target: "WSL: Ubuntu", Missing: true}
	p.Offline = func() OfflineInfo { return info }
	if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); strings.Contains(body, "/desktop/install") ||
		!strings.Contains(body, "Install it, then start it") {
		t.Fatalf("no hook: %s", body)
	}
	var asks atomic.Int32
	take := true
	p.StartInstall = func(context.Context, OfflineChoice) bool { asks.Add(1); return take }
	page := func() string {
		t.Helper()
		body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String()
		m := installKeyRe.FindStringSubmatch(body)
		if m == nil || !strings.Contains(body, "Or install it there") || strings.Contains(body, "/desktop/server?") {
			t.Fatalf("button: %s", body)
		}
		return m[1]
	}
	goes := func(q, where string) {
		t.Helper()
		w := do(h, http.MethodGet, "/desktop/install?"+q, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `content="0;url=`+where+`"`) {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
	}
	stale := page()
	key := page()
	if key == stale {
		t.Fatal("the key is not new")
	}
	for _, q := range []string{"start=1", "start=1&key=" + stale, "start=1&key=" + strings.Repeat("0", 32), "start=1&key=" + key[:31], "key=" + key} {
		goes(q, "/desktop/offline")
	}
	if asks.Load() != 0 {
		t.Fatalf("%d asks without the key", asks.Load())
	}
	if w := do(h, http.MethodHead, "/desktop/install?start=1&key="+key, nil, nil); w.Code != 200 || asks.Load() != 0 {
		t.Fatalf("HEAD: %d %d", w.Code, asks.Load())
	}
	// POST is no page route: the token routes refuse it.
	if w := do(h, http.MethodPost, "/desktop/install?start=1&key="+key, nil, nil); w.Code != http.StatusForbidden || asks.Load() != 0 {
		t.Fatalf("POST: %d %d", w.Code, asks.Load())
	}
	key = page()
	goes("start=1&key="+key, "/desktop/install")
	goes("start=1&key="+key, "/desktop/offline") // used up
	if asks.Load() != 1 {
		t.Fatalf("%d asks", asks.Load())
	}
	key = page()
	goes("start=1&key="+key, "/desktop/offline") // within retryEvery
	p.lastInstall.Store(0)
	key = page()
	take = false
	goes("start=1&key="+key, "/desktop/offline") // the user said no
	if asks.Load() != 2 {
		t.Fatalf("%d asks", asks.Load())
	}
	// Any other state: no Install, and a key from before is refused.
	p.lastInstall.Store(0)
	key = page()
	for _, other := range []OfflineInfo{
		{Target: "WSL: Ubuntu"},
		{Target: "WSL: Ubuntu", Old: true, Version: "2.37.0"},
		{Target: "WSL: Ubuntu", Reached: true, Missing: true},
		{Missing: true},
	} {
		info = other
		goes("start=1&key="+key, "/desktop/offline")
		if body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String(); strings.Contains(body, "/desktop/install") {
			t.Fatalf("%+v: %s", other, body)
		}
	}
	if asks.Load() != 2 {
		t.Fatalf("%d asks in another state", asks.Load())
	}
	// A page of another state used the key up.
	info = OfflineInfo{Target: "WSL: Ubuntu", Missing: true}
	goes("start=1&key="+key, "/desktop/offline")
}

// The progress page follows the install, escaping what it shows; with
// nothing to show it goes back to the offline page.
func TestProxyInstallProgressPage(t *testing.T) {
	p, h := newTestProxy(t, nil)
	get := func() string {
		t.Helper()
		w := do(h, http.MethodGet, "/desktop/install", nil, nil)
		if w.Code != 200 || w.Header().Get("Content-Security-Policy") != pagePolicy {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
		return w.Body.String()
	}
	if body := get(); !strings.Contains(body, `content="0;url=/desktop/offline"`) {
		t.Fatalf("no hook: %s", body)
	}
	st := InstallStatus{}
	p.InstallStatus = func() InstallStatus { return st }
	if body := get(); !strings.Contains(body, `content="0;url=/desktop/offline"`) {
		t.Fatalf("idle: %s", body)
	}
	lines := []string{"<b>Downloading</b>"}
	for _, c := range []struct {
		st   InstallStatus
		want []string
	}{
		{InstallStatus{State: InstallConfirming, Target: "<x>", Lines: lines}, []string{`url=/desktop/install"`, "Install Termote on &lt;x&gt;?"}},
		{InstallStatus{State: InstallRunning, Target: "<x>", Lines: lines}, []string{`url=/desktop/install"`, "Installing Termote on &lt;x&gt;", "&lt;b&gt;Downloading"}},
		{InstallStatus{State: InstallStarting, Target: "x", Lines: lines}, []string{`url=/desktop/install"`, "Starting it"}},
		{InstallStatus{State: InstallDone, Target: "x"}, []string{`url=/desktop/retry"`, "installed and running on x", `href="/desktop/retry"`}},
		{InstallStatus{State: InstallDone, Target: "x", Warning: "<PATH>"}, []string{"&lt;PATH&gt;", `href="/desktop/retry">Open`}},
		{InstallStatus{State: InstallFailed, Target: "x", Message: "<m>", Lines: lines}, []string{"was not installed on x", "&lt;m&gt;", "&lt;b&gt;", ">Back<"}},
		{InstallStatus{State: InstallFailed, Target: "x", Installed: true, Message: "m"}, []string{"installed on x, but it did not start", ">Back<"}},
	} {
		st = c.st
		body := get()
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: no %q in %s", c.st.State, w, body)
			}
		}
		if strings.Contains(body, "<b>") || c.st.State == InstallConfirming && strings.Contains(body, "Downloading") {
			t.Errorf("%s: %s", c.st.State, body)
		}
		if (c.st.State == InstallDone && c.st.Warning != "" || c.st.State == InstallFailed) && strings.Contains(body, "http-equiv") {
			t.Errorf("%s reloads: %s", c.st.State, body)
		}
	}
}

// Inside WSL the shell's 127, or its "termote: not found", tells Termote is
// not installed there; elsewhere it is another failure.
func TestLinkShellMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	for _, c := range []struct {
		script string
		shell  bool
		want   bool
	}{
		{`echo "/bin/sh: 6: exec: termote: not found" >&2; exit 127`, true, true},
		{`echo "sh: line 6: exec: termote: not found" >&2; exit 1`, true, true},
		{`exit 127`, true, true},
		{`echo "no server is running" >&2; exit 1`, true, false},
		{`echo "/bin/sh: 6: exec: termote: not found" >&2; exit 127`, false, false},
	} {
		l := NewLink([]string{"/bin/sh", "-c", c.script}, nil)
		l.Shell = c.shell
		var le *LinkError
		if err := l.Check(context.Background()); !errors.As(err, &le) || le.Missing != c.want {
			t.Errorf("%q shell=%v: %#v", c.script, c.shell, err)
		}
	}
}

// Inside WSL a termote not on the login shell's PATH runs from the
// install's current version; with none, exec says not found with 127.
func TestToolScriptFindsTheInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	home := t.TempDir()
	run := func(script string, env []string, args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command("/bin/sh", append([]string{"-c", script}, args...)...)
		cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + home}, env...)
		out, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return string(out), ee.ExitCode()
		}
		return string(out), 0
	}
	out, code := run(toolScript, nil, "termote", "status")
	if code != 127 || !strings.HasSuffix(strings.TrimSpace(out), "termote: not found") {
		t.Fatalf("none: %d %q", code, out)
	}
	if !shellMissing(nil, strings.TrimSpace(out)) {
		t.Fatalf("the link would not read it as missing: %q", out)
	}
	if out, code := run(wslStartScript, nil, "termote", "/bin", "start"); code != 127 {
		t.Fatalf("start, none: %d %q", code, out)
	}
	write := func(dir string) {
		bin := filepath.Join(dir, "termote", "current", "bin", "termote")
		_ = os.MkdirAll(filepath.Dir(bin), 0o700)
		_ = os.WriteFile(bin, []byte("#!/bin/sh\necho \"ran $* PATH=$PATH\"\n"), 0o700)
	}
	write(filepath.Join(home, ".local", "share"))
	if out, _ := run(toolScript, nil, "termote", "a b", "$(id)"); out != "ran a b $(id) PATH=/usr/bin:/bin\n" {
		t.Fatalf("installed: %q", out)
	}
	if out, _ := run(wslStartScript, nil, "termote", "/only/this", "start"); out != "ran start PATH=/only/this\n" {
		t.Fatalf("start, installed: %q", out)
	}
	// XDG_DATA_HOME moves it, as it moves the installer's dir.
	xdg := t.TempDir()
	if out, code := run(toolScript, []string{"XDG_DATA_HOME=" + xdg}, "termote"); code != 127 {
		t.Fatalf("XDG, none: %d %q", code, out)
	}
	write(xdg)
	if out, _ := run(toolScript, []string{"XDG_DATA_HOME=" + xdg}, "termote", "x"); !strings.HasPrefix(out, "ran x ") {
		t.Fatalf("XDG: %q", out)
	}
	// Only termote: another name is run as given.
	if out, code := run(toolScript, nil, "brew"); code != 127 || strings.Contains(out, "ran") {
		t.Fatalf("brew: %d %q", code, out)
	}
}
