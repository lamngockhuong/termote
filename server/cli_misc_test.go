package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestLogsTailAndClean(t *testing.T) {
	tc := newTestCLI(t, "linux")
	var lines []string
	for i := 1; i <= 60; i++ {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	writeFile(t, filepath.Join(tc.logDir(), "termote.log"), strings.Join(lines, "\n")+"\n")
	writeFile(t, filepath.Join(tc.logDir(), "other.log"), "other service\n")

	if code := tc.main([]string{"logs", "server", "3"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "line 58\nline 59\nline 60") || strings.Contains(out, "line 57") || strings.Contains(out, "other service") {
		t.Fatalf("tail output:\n%s", out)
	}
	tc.stdout.Reset()
	tc.main([]string{"logs", "clean"})
	assertLogsEmpty(t, tc)
	if code := tc.main([]string{"logs", "bogus"}); code != 2 {
		t.Fatalf("unknown service code %d", code)
	}
}

// assertLogsEmpty checks logs clean emptied every log and removed none.
func assertLogsEmpty(t *testing.T, tc *testCLI) {
	t.Helper()
	files := tc.logFiles("*.log")
	if len(files) == 0 {
		t.Fatal("logs clean removed the logs")
	}
	for _, f := range files {
		if st, err := os.Stat(f); err != nil || st.Size() != 0 {
			t.Errorf("%s after clean: %v %v", f, st, err)
		}
	}
}

// --max-bytes keeps the end of each log, read from its end: a line cut by
// the limit is left out.
func TestLogsMaxBytesKeepsTheEnd(t *testing.T) {
	tc := newTestCLI(t, "linux")
	var lines []string
	for i := 1; i <= 20000; i++ {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	path := filepath.Join(tc.logDir(), "termote.log")
	writeFile(t, path, strings.Join(lines, "\n")+"\n")
	if code := tc.main([]string{"logs", "server", "--lines=1000", "--max-bytes=50"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	// The last 50 bytes: "19996\n" (a cut line, left out), then four lines.
	out := tc.stdout.String()
	if !strings.Contains(out, "line 19997\nline 19998\nline 19999\nline 20000\n") || strings.Contains(out, "19996") {
		t.Fatalf("max-bytes:\n%s", out)
	}
	for _, tt := range []struct {
		n    int
		max  int64
		want string
	}{
		{2, 0, "line 19999\nline 20000"},
		{3, 1 << 20, "line 19998\nline 19999\nline 20000"},
		{5000, 0, strings.Join(lines[15000:], "\n")},
		{1, 6, "20000"},
		{1, 11, "line 20000"},
	} {
		if got := tailFileMax(path, tt.n, tt.max); got != tt.want {
			t.Errorf("tail %d max %d: %q", tt.n, tt.max, got[:min(len(got), 80)])
		}
	}
	writeFile(t, path, "")
	if got := tailFileMax(path, 3, 0); got != "" {
		t.Errorf("empty: %q", got)
	}
	if got := tailFileMax(filepath.Join(tc.logDir(), "none.log"), 3, 0); got != "(no log)" {
		t.Errorf("missing: %q", got)
	}
	for _, args := range [][]string{{"logs", "--lines=0"}, {"logs", "--max-bytes=-1"}, {"logs", "server", "--json"}} {
		if code := tc.main(args); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

// logs clean --json says how each log went; one it cannot empty fails it.
func TestLogsCleanJSON(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"logs", "clean", "--json"}); code != 0 || !strings.Contains(tc.stdout.String(), `"files": []`) {
		t.Fatalf("none: %d %s", code, tc.stdout)
	}
	writeFile(t, filepath.Join(tc.logDir(), "termote.log"), "12345")
	writeFile(t, filepath.Join(tc.logDir(), "herdr-autostart.log"), "123")
	tc.stdout.Reset()
	if code := tc.main([]string{"logs", "clean", "--json"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	var res struct {
		Files []cleanedLog `json:"files"`
		Bytes int64        `json:"bytes"`
	}
	if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil || res.Bytes != 8 || len(res.Files) != 2 ||
		res.Files[0] != (cleanedLog{Name: "herdr-autostart.log", Bytes: 3}) || res.Files[1] != (cleanedLog{Name: "termote.log", Bytes: 5}) {
		t.Fatalf("%+v %v", res, err)
	}
	assertLogsEmpty(t, tc)
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	// A log it may not write to.
	locked := filepath.Join(tc.logDir(), "termote.log")
	writeFile(t, locked, "x")
	os.Chmod(locked, 0o400)
	tc.stdout.Reset()
	if code := tc.main([]string{"logs", "clean", "--json"}); code != 1 || !strings.Contains(tc.stdout.String(), `"error"`) {
		t.Fatalf("locked: %d %s", code, tc.stdout)
	}
	if code := tc.main([]string{"logs", "clean"}); code != 1 || !strings.Contains(tc.stdout.String()+tc.stderr.String(), "Could not empty") {
		t.Fatalf("locked, text: %d %s %s", code, tc.stdout, tc.stderr)
	}
}

// The output of a herdr server Termote starts is one more log: shown by
// "logs all", not by "logs server", and removed by "logs clean".
func TestLogsHerdrAutostart(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeFile(t, filepath.Join(tc.logDir(), "termote.log"), "server line\n")
	writeFile(t, filepath.Join(tc.logDir(), "herdr-autostart.log"), "herdr line\n")
	tc.main([]string{"logs", "server"})
	if out := tc.stdout.String(); strings.Contains(out, "herdr line") {
		t.Fatalf("logs server shows herdr's output:\n%s", out)
	}
	tc.stdout.Reset()
	tc.main([]string{"logs", "all"})
	if out := tc.stdout.String(); !strings.Contains(out, "herdr line") || !strings.Contains(out, "server line") {
		t.Fatalf("logs all:\n%s", out)
	}
	tc.main([]string{"logs", "clean"})
	assertLogsEmpty(t, tc)
}

func TestDegradedBackendMsg(t *testing.T) {
	if msg := degradedBackendMsg("herdr"); !strings.Contains(msg, "Termote starts it when you open the page") {
		t.Error(msg)
	}
	if msg := degradedBackendMsg("zellij"); !strings.Contains(msg, "its zellij backend does not answer yet; it connects once that runs") {
		t.Error(msg)
	}
}

// syncBuffer is a goroutine-safe writer for followLogs output.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestFollowLogsPrintsAppendedLines(t *testing.T) {
	tc := newTestCLI(t, "linux")
	out := &syncBuffer{}
	tc.out = out
	log := filepath.Join(tc.logDir(), "termote.log")
	writeFile(t, log, "first\n")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { tc.followLogs(ctx, 10, 10*time.Millisecond); close(done) }()

	waitFor(t, func() bool { return strings.Contains(out.String(), "[termote] first") })
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("second\nthi")
	f.Close()
	waitFor(t, func() bool { return strings.Contains(out.String(), "[termote] second") })
	if strings.Contains(out.String(), "thi") {
		t.Fatal("partial line printed before its newline")
	}
	f, _ = os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("rd\n")
	f.Close()
	waitFor(t, func() bool { return strings.Contains(out.String(), "[termote] third") })
	// A new log file is picked up too.
	writeFile(t, filepath.Join(tc.logDir(), "other.log"), "hello\n")
	waitFor(t, func() bool { return strings.Contains(out.String(), "[other] hello") })
	cancel()
	<-done
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLinkAndUnlinkUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	tc := newTestCLI(t, "linux")
	link := filepath.Join(tc.userBinDir(), "termote")
	if code := tc.main([]string{"link"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	if target, err := os.Readlink(link); err != nil || target != tc.shimPath() {
		t.Fatalf("link -> %q, %v", target, err)
	}
	tc.stdout.Reset()
	tc.main([]string{"link"})
	if out := tc.stdout.String(); !strings.Contains(out, "Already linked") || !strings.Contains(out, "is not in PATH") {
		t.Fatalf("relink output %q", out)
	}

	// An install links its current version, and relinking moves the link.
	tc.exe = filepath.Join(tc.versionsDir(), "1.0.0", "bin", "termote")
	tc.main([]string{"link"})
	if target, _ := os.Readlink(link); target != tc.currentExe() {
		t.Fatalf("install link -> %q", target)
	}
	tc.main([]string{"unlink"})
	if _, err := os.Lstat(link); err == nil {
		t.Fatal("symlink not removed")
	}

	// A regular file in the way is never replaced nor removed.
	writeFile(t, link, "user file")
	if code := tc.main([]string{"link"}); code == 0 {
		t.Fatal("link replaced a regular file")
	}
	tc.main([]string{"unlink"})
	if b, _ := os.ReadFile(link); string(b) != "user file" {
		t.Fatal("unlink removed a file that is not ours")
	}
}

func TestLinkWindowsInstallAddsBinToPath(t *testing.T) {
	tc := newTestCLI(t, "windows")
	tc.exe = filepath.Join(tc.versionsDir(), "1.0.0", "bin", "termote.exe")
	if code := tc.main([]string{"link"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	if b, _ := os.ReadFile(tc.currentExe()); string(b) != windowsLauncher {
		t.Fatal("termote.cmd launcher not written")
	}
	if !tc.runner.called("powershell -NoProfile -Command $d='" + filepath.Dir(tc.currentExe())) {
		t.Fatalf("PATH not updated: %v", tc.runner.calls)
	}
	if s := userPathScript(`C:\a'b`, false); strings.Contains(s, "$parts += $d") || !strings.Contains(s, "C:\\a''b") {
		t.Fatalf("remove script %q", s)
	}
}

func TestLinkWindowsWritesCmd(t *testing.T) {
	tc := newTestCLI(t, "windows")
	cmdFile := tc.windowsLinkFile()
	if code := tc.main([]string{"link"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	b, err := os.ReadFile(cmdFile)
	if err != nil || !strings.Contains(string(b), `-File "`+tc.shimPath()+`" %*`) {
		t.Fatalf("cmd wrapper %q %v", b, err)
	}
	tc.main([]string{"unlink"})
	if fileExists(cmdFile) {
		t.Fatal("termote.cmd not removed")
	}
}

func TestStatus(t *testing.T) {
	tc := newTestCLI(t, "linux")
	port, srv := serveHealth(t, "p", `{"status":"ok","version":"1.0.0","backend":"herdr","pid":4242}`)
	// withoutSocket makes the server's local socket not answer, until the
	// function it returns runs.
	withoutSocket := func() func() {
		prev := dialLocalServer
		dialLocalServer = func(string, int) (net.Conn, error) { return nil, errors.New("no local socket") }
		return func() { dialLocalServer = prev }
	}
	tc.saveConfig(savedConfig{Port: port, Mux: "herdr", LAN: true, Tailscale: "box.ts.net", PasswordHash: testHash("p")})

	if code := tc.main([]string{"status"}); code != 0 {
		t.Fatalf("code %d\n%s", code, tc.stdout.String())
	}
	out := tc.stdout.String()
	for _, want := range []string{"Version: v1.0.0", "Backend: herdr", "PID: 4242", "Bind: 0.0.0.0 (LAN)", "Auth: on", "Tailscale: https://box.ts.net:443", "Supervisor: none"} {
		if !strings.Contains(out, want) {
			t.Errorf("status misses %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "Via: socket (no password sent)") {
		t.Errorf("status does not say it went over the socket:\n%s", out)
	}
	// A server whose local socket does not answer still shows as running,
	// and the CLI sends it no password over TCP.
	restore := withoutSocket()
	tc.stdout.Reset()
	if code := tc.main([]string{"health"}); code != 0 || !strings.Contains(tc.stdout.String(), noSocketMsg) ||
		!strings.Contains(tc.stdout.String(), "Via: TCP (no password sent)") {
		t.Fatalf("no socket: code %d\n%s", code, tc.stdout.String())
	}
	// Another user's process on the port: nothing sent, and it says so.
	old := listenerOwnerOf
	listenerOwnerOf = func(int) listenerOwner { return listenerOtherOwner }
	tc.stdout.Reset()
	code := tc.main([]string{"status"})
	r := tc.statusReport(&savedConfig{Port: port, PasswordHash: testHash("p")}, port)
	listenerOwnerOf = func(int) listenerOwner { return listenerNoneSeen }
	unseen := tc.statusReport(&savedConfig{Port: port, PasswordHash: testHash("p")}, port)
	listenerOwnerOf = old
	if unseen.Running || unseen.Status != "unverified listener" {
		t.Errorf("report with an unseen listener = %+v", unseen)
	}
	if code != 1 || !strings.Contains(tc.stdout.String(), untrustedListenerMsg) {
		t.Fatalf("untrusted listener: code %d\n%s", code, tc.stdout.String())
	}
	if r.Running || r.Status != "untrusted listener" {
		t.Errorf("report with an untrusted listener = %+v", r)
	}
	restore()
	srv.Close()
	tc.stdout.Reset()
	if code := tc.main([]string{"status"}); code != 1 || !strings.Contains(tc.stdout.String(), "not running") {
		t.Fatalf("stopped server: code %d\n%s", code, tc.stdout.String())
	}
}

func TestMenu(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"menu"}); code != 2 {
		t.Fatalf("non-interactive menu code %d", code)
	}
	tc.interactive = true
	tc.saveConfig(savedConfig{PasswordHash: testHash("From-Menu")})
	// Bad answers are asked again; the menu offers no password to show:
	// Termote keeps only its hash.
	tc.in = bufio.NewReader(strings.NewReader("x\n99\n11\n"))
	tc.stdout.Reset()
	tc.stderr.Reset()
	if code := tc.main([]string{"menu"}); code != 0 || strings.Contains(tc.stdout.String(), "Show password") ||
		!strings.Contains(tc.stdout.String(), "[11] Exit") || tc.stderr.Len() != 0 {
		t.Fatalf("code %d\n%s%s", code, tc.stdout.String(), tc.stderr.String())
	}
}

func TestMenuOwl(t *testing.T) {
	width := utf8.RuneCountInString(menuOwl[0])
	for i, line := range menuOwl {
		if n := utf8.RuneCountInString(line); n != width {
			t.Fatalf("line %d is %d wide, not %d", i, n, width)
		}
		// Symmetric about the face's centre.
		core := strings.Trim(line, " ")
		lead := len(line) - len(strings.TrimLeft(line, " "))
		r := []rune(core)
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		if string(r) != core || 2*lead+utf8.RuneCountInString(core) != width {
			t.Fatalf("line %d is not symmetric: %q", i, line)
		}
	}

	tc := newTestCLI(t, "linux")
	tc.interactive = true
	tc.in = bufio.NewReader(strings.NewReader("11\n"))
	tc.main([]string{"menu"})
	out := tc.stdout.String()
	if !strings.Contains(out, "███▄ ▀▓██████████████▓▀ ▄███   TERMOTE - Terminal + Remote\n") ||
		!strings.Contains(out, "████▀ ░▓████████████▓░ ▀████   v"+tc.version+"\n") {
		t.Fatalf("menu header:\n%s", out)
	}
	header, _, _ := strings.Cut(out, "Select action:")
	for _, line := range strings.Split(header, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Fatalf("trailing space in %q", line)
		}
	}
}

func TestMenuStartPassesEveryAnswer(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.interactive = true
	// start, herdr, LAN yes, no-auth yes, confirm herdr no-auth, Tailscale no
	tc.in = bufio.NewReader(strings.NewReader("1\n3\ny\ny\ny\nn\n"))
	tc.procs = func() ([]procInfo, error) { t.Fatal("services stopped before preflight"); return nil, nil }
	tc.main([]string{"menu"})
	// herdr is missing from PATH, so start stops in preflight, which runs
	// only once the herdr + no-auth combination passed validation.
	if !strings.Contains(tc.stderr.String(), "herdr not found") {
		t.Fatalf("stderr %q\nstdout %s", tc.stderr.String(), tc.stdout.String())
	}
}
