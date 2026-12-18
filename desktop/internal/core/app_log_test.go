package core

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestLog is a log in a temporary config dir, with a clock the test
// moves.
func newTestLog(t *testing.T) (*AppLog, *time.Time) {
	t.Helper()
	l, err := OpenAppLog(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	t.Cleanup(func() { l.Close() })
	return l, &now
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := readShared(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAppLogWritesAndKeepsItPrivate(t *testing.T) {
	l, _ := newTestLog(t)
	fmt.Fprintln(l, "one")
	l.SetRotator(true)
	fmt.Fprintln(l, "two")
	if got := readFile(t, filepath.Join(l.Dir(), AppLogName)); got != "one\ntwo\n" {
		t.Fatalf("%q", got)
	}
	if runtime.GOOS == "windows" {
		return // the folder's ACL, the user's own %LOCALAPPDATA%
	}
	for name, want := range map[string]fs.FileMode{l.Dir(): 0o700, filepath.Join(l.Dir(), AppLogName): 0o600} {
		fi, err := os.Stat(name)
		if err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v %v", name, fi.Mode(), err)
		}
	}
}

// The rotator makes the folder again when the user removed it.
func TestAppLogFolderRemoved(t *testing.T) {
	l, _ := newTestLog(t)
	l.SetRotator(true)
	fmt.Fprintln(l, "one")
	l.SetRotator(false)
	if err := os.RemoveAll(l.Dir()); err != nil {
		t.Fatal(err)
	}
	l.SetRotator(true)
	fmt.Fprintln(l, "two")
	if got := readFile(t, filepath.Join(l.Dir(), AppLogName)); got != "two\n" {
		t.Fatalf("%q", got)
	}
}

// A copy without the rotator role holds no file between lines.
func TestAppLogWithoutRoleHoldsNoFile(t *testing.T) {
	l, _ := newTestLog(t)
	fmt.Fprintln(l, "line")
	if l.f != nil {
		t.Fatal("the file stayed open")
	}
	l.SetRotator(true)
	fmt.Fprintln(l, "line")
	if l.f == nil {
		t.Fatal("the rotator holds no file")
	}
	l.SetRotator(false)
	if l.f != nil {
		t.Fatal("the file stayed open after the role was dropped")
	}
}

// Past appLogMax the log becomes desktop.log.1, while another copy holds
// its own handle on it.
func TestAppLogRotatesWithAnotherHandleOpen(t *testing.T) {
	l, _ := newTestLog(t)
	l.SetRotator(true)
	other, err := openAppend(filepath.Join(l.Dir(), AppLogName))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	line := strings.Repeat("x", 1023) + "\n"
	for range appLogMax/len(line) + 10 {
		_, _ = l.Write([]byte(line))
	}
	old, err := os.Stat(filepath.Join(l.Dir(), AppLogOld))
	if err != nil {
		t.Fatalf("no rotated log: %v", err)
	}
	cur, _ := os.Stat(filepath.Join(l.Dir(), AppLogName))
	if old.Size() > appLogMax || cur.Size() >= appLogMax || cur.Size() == 0 {
		t.Fatalf("old %d, current %d", old.Size(), cur.Size())
	}
}

// A rename that fails keeps the lines, and past appLogHard empties the log
// with a line that says so.
func TestAppLogRenameFailsKeepsLines(t *testing.T) {
	l, _ := newTestLog(t)
	// A folder that is not empty in the rotated log's place: no rename
	// replaces it.
	if err := os.MkdirAll(filepath.Join(l.Dir(), AppLogOld, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	l.SetRotator(true)
	line := strings.Repeat("y", 1023) + "\n"
	for range appLogMax/len(line) + 10 {
		_, _ = l.Write([]byte(line))
	}
	fi, _ := os.Stat(filepath.Join(l.Dir(), AppLogName))
	if fi.Size() <= appLogMax {
		t.Fatalf("lines dropped: %d", fi.Size())
	}
	for range appLogMax/len(line) + 10 {
		_, _ = l.Write([]byte(line))
	}
	got := readFile(t, filepath.Join(l.Dir(), AppLogName))
	if len(got) > appLogHard || !strings.Contains(got, "log: emptied: it could not be rotated") {
		t.Fatalf("%d bytes, %q", len(got), got[:min(len(got), 120)])
	}
}

// A write that fails is counted; once writing works again the count is
// written first.
func TestAppLogCountsDroppedLines(t *testing.T) {
	l, now := newTestLog(t)
	real := l.dir
	l.dir = filepath.Join(real, "gone", "deeper")
	fmt.Fprintln(l, "lost one")
	fmt.Fprintln(l, "lost two")
	l.dir = real
	fmt.Fprintln(l, "lost three") // within appLogRetry: not tried
	*now = now.Add(appLogRetry + time.Second)
	fmt.Fprintln(l, "kept")
	got := readFile(t, filepath.Join(l.Dir(), AppLogName))
	if !strings.Contains(got, "log: 3 lines dropped") || !strings.HasSuffix(got, "kept\n") || strings.Contains(got, "lost") {
		t.Fatalf("%q", got)
	}
}

// Two writers on one folder, one losing the role while both write: every
// line is kept, whole.
func TestAppLogTwoWritersRoleChange(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenAppLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := OpenAppLog(dir)
	defer a.Close()
	defer b.Close()
	a.SetRotator(true)
	var wg sync.WaitGroup
	for i, l := range []*AppLog{a, b} {
		wg.Go(func() {
			for n := range 200 {
				fmt.Fprintf(l, "w%d %d\n", i, n)
				if i == 0 && n == 100 {
					l.SetRotator(false)
					b.SetRotator(true)
				}
			}
		})
	}
	wg.Wait()
	got, err := ReadAppLog(LogsDir(dir), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(got.Text), "\n")
	if len(lines) != 400 {
		t.Fatalf("%d lines", len(lines))
	}
	for _, ln := range lines {
		if !strings.HasPrefix(ln, "w0 ") && !strings.HasPrefix(ln, "w1 ") {
			t.Fatalf("cut line %q", ln)
		}
	}
}

func TestReadAppLog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AppLogOld), []byte("old one\nold two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, AppLogName), []byte("new one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAppLog(dir, 1<<20)
	if err != nil || got.Text != "old one\nold two\nnew one\n" || got.Cut || got.Crash != "" || got.Dir != dir {
		t.Fatalf("%+v %v", got, err)
	}
	// The end only, from a whole line.
	got, _ = ReadAppLog(dir, 12)
	if got.Text != "new one\n" || !got.Cut {
		t.Fatalf("%+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, CrashLogName), []byte("panic: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ = ReadAppLog(dir, 1<<20); got.Crash != CrashLogName {
		t.Fatalf("crash: %q", got.Crash)
	}
	// The crash kept before the file grew too large counts too.
	if err := os.Rename(filepath.Join(dir, CrashLogName), filepath.Join(dir, CrashLogName+".1")); err != nil {
		t.Fatal(err)
	}
	// It names the file that holds the trace.
	if got, _ = ReadAppLog(dir, 1<<20); got.Crash != CrashLogName+".1" {
		t.Fatalf("kept crash: %q", got.Crash)
	}
	if err := os.WriteFile(filepath.Join(dir, CrashLogName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ = ReadAppLog(dir, 1<<20); got.Crash != CrashLogName+".1" {
		t.Fatalf("an empty crash.txt: %q", got.Crash)
	}
	// A limit that falls right after a newline keeps that whole line.
	if got, _ = ReadAppLog(dir, 16); got.Text != "old two\nnew one\n" || !got.Cut {
		t.Fatalf("%+v", got)
	}
	// No log yet is an empty one.
	if got, err = ReadAppLog(t.TempDir(), 100); err != nil || got.Text != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

// The crash output goes to crash.txt; only a rotating copy (the primary)
// keeps a file past the limit as crash.txt.1; a crash.txt removed or moved
// is pointed at again.
func TestCrashLog(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, CrashLogName)
	if err := os.WriteFile(name, bytes.Repeat([]byte("p"), crashLogMax+1), 0o600); err != nil {
		t.Fatal(err)
	}
	var set []string
	c := NewCrashLog(dir, func(f *os.File) error {
		set = append(set, f.Name())
		_, err := f.WriteString("x")
		return err
	})
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name + ".1"); err == nil {
		t.Fatal("rotated without the role")
	}
	if err := c.Open(true); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(name + ".1"); err != nil || fi.Size() != crashLogMax+2 {
		t.Fatalf("%v", err)
	}
	if fi, _ := os.Stat(name); fi.Size() != 1 {
		t.Fatalf("%d", fi.Size())
	}
	if err := c.Recheck(); err != nil || len(set) != 2 {
		t.Fatalf("set again for the same file: %v %d", err, len(set))
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := c.Recheck(); err != nil || len(set) != 3 || readFile(t, name) != "x" {
		t.Fatalf("not set again: %v %d", err, len(set))
	}
	bad := NewCrashLog(dir, func(*os.File) error { return errors.New("refused") })
	if err := bad.Recheck(); err == nil {
		t.Fatal("no error")
	}
	var none *CrashLog
	if none.Open(true) != nil || none.Recheck() != nil {
		t.Fatal("a nil crash log")
	}
}

// The rotator lets go of a file the user removed, and the next line makes
// it again; it rotates by the file's size, others' lines included.
func TestAppLogRecheck(t *testing.T) {
	l, _ := newTestLog(t)
	l.SetRotator(true)
	fmt.Fprintln(l, "one")
	l.Recheck()
	if l.f == nil {
		t.Fatal("let go of the file it names")
	}
	if err := os.Remove(filepath.Join(l.Dir(), AppLogName)); err != nil {
		t.Fatal(err)
	}
	l.Recheck()
	fmt.Fprintln(l, "two")
	if got := readFile(t, filepath.Join(l.Dir(), AppLogName)); got != "two\n" {
		t.Fatalf("%q", got)
	}
	other := &AppLog{dir: l.Dir(), now: time.Now}
	big := bytes.Repeat([]byte("o"), appLogMax)
	big[len(big)-1] = '\n'
	if _, err := other.Write(big); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(l, "three")
	if got := readFile(t, filepath.Join(l.Dir(), AppLogName)); got != "three\n" {
		t.Fatalf("not rotated by the file's size: %d bytes", len(got))
	}
	var none *AppLog
	none.Recheck()
}

// A rotator whose file was removed, then made again small by another copy,
// opens it again instead of renaming that small file over the kept one.
func TestAppLogRotateOnlyTheHeldFile(t *testing.T) {
	l, _ := newTestLog(t)
	cur := filepath.Join(l.Dir(), AppLogName)
	old := filepath.Join(l.Dir(), AppLogOld)
	if err := os.WriteFile(old, []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.SetRotator(true)
	big := bytes.Repeat([]byte("b"), appLogMax-2)
	big[len(big)-1] = '\n'
	if _, err := l.Write(big); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cur); err != nil {
		t.Fatal(err)
	}
	other := &AppLog{dir: l.Dir(), now: time.Now}
	fmt.Fprintln(other, "small")
	fmt.Fprintln(l, "next")
	if got := readFile(t, old); got != "kept\n" {
		t.Fatalf("the kept log was replaced: %q", got)
	}
	if got := readFile(t, cur); got != "small\nnext\n" {
		t.Fatalf("%q", got)
	}
}

// A line of a copy without the role goes to the file the name holds, not to
// one renamed away from it.
func TestNames(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, AppLogName)
	f, err := openAppend(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !names(f, name) {
		t.Fatal("the same file")
	}
	if err := os.Rename(name, filepath.Join(dir, AppLogOld)); err != nil {
		t.Fatal(err)
	}
	if names(f, name) {
		t.Fatal("a renamed file")
	}
}

// A rotation while the log is read makes it read again: no line twice.
func TestReadAppLogRotatedWhileRead(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, AppLogName)
	if err := os.WriteFile(cur, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rotations := 0
	orig := afterAppLogRead
	t.Cleanup(func() { afterAppLogRead = orig })
	afterAppLogRead = func() {
		if rotations > 0 {
			return
		}
		rotations++
		if err := os.Rename(cur, filepath.Join(dir, AppLogOld)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cur, []byte("two\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadAppLog(dir, 1<<20)
	if err != nil || got.Text != "one\ntwo\n" {
		t.Fatalf("%q %v", got.Text, err)
	}
	// A log that appeared while it was read is read again.
	if err := os.Remove(filepath.Join(dir, AppLogOld)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cur); err != nil {
		t.Fatal(err)
	}
	appeared := false
	afterAppLogRead = func() {
		if appeared {
			return
		}
		appeared = true
		_ = os.WriteFile(filepath.Join(dir, AppLogOld), []byte("old\n"), 0o600)
		_ = os.WriteFile(cur, []byte("new\n"), 0o600)
	}
	if got, err = ReadAppLog(dir, 1<<20); err != nil || got.Text != "old\nnew\n" {
		t.Fatalf("%q %v", got.Text, err)
	}
	// One that keeps rotating is read a few times at most.
	afterAppLogRead = func() {
		_ = os.Rename(cur, filepath.Join(dir, AppLogOld))
		_ = os.WriteFile(cur, []byte("again\n"), 0o600)
	}
	if _, err := ReadAppLog(dir, 1<<20); err != nil {
		t.Fatal(err)
	}
}

func TestLogOutputScrubsAndIgnoresStderr(t *testing.T) {
	l, _ := newTestLog(t)
	home, _ := os.UserHomeDir()
	out := LogOutput(l, failingWriter{})
	if n, err := fmt.Fprintf(out, "open %s/secret-project/a.txt https://example.com/x?token=marker\n", home); err != nil || n == 0 {
		t.Fatal(err)
	}
	got := readFile(t, filepath.Join(l.Dir(), AppLogName))
	if strings.Contains(got, "secret-project") || strings.Contains(got, "marker") || !strings.Contains(got, "open <path>") {
		t.Fatalf("%q", got)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no stderr") }

func TestScrubLogLine(t *testing.T) {
	for in, want := range map[string]string{
		`read /home/alice/work/acme/plan.md: denied`:              `read <path>: denied`,
		`stat /Users/bob/Library/x: no such file`:                 `stat <path>: no such file`,
		`open C:\Users\carol\AppData\x.json: denied`:              `open <path>: denied`,
		`open \\wsl.localhost\Ubuntu\srv\a: no`:                   `open <path>: no`,
		`get "https://h.example/a?b=marker": EOF`:                 `get "<url>": EOF`,
		`termote://open?target=local&pane=marker failed`:          `<url> failed`,
		`window 3: its page stopped`:                              `window 3: its page stopped`,
		`open /home/u/My Projects/client-x/f: denied`:             `open <path>: denied`,
		`uri='https://h.example/?q=it's-marker' bad`:              `uri='<url>' bad`,
		`mailto:someone@example.com failed`:                       `<url> failed`,
		`cannot remove C:\Users\alice\My Secret Project`:          `cannot remove <path>`,
		`read /home/u/My Secret Project/notes.md: denied (retry)`: `read <path>: denied (retry)`,
	} {
		if got := ScrubLogLine(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The user's own home is found whatever comes before it, and a line whose
// lower case is longer than itself never cuts it wrongly.
func TestScrubLogLineOwnHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for _, before := range []string{"", "ȺȺȺ ", "\xff\xfe ", strings.Repeat("Ⱥ", 30) + " "} {
		got := ScrubLogLine(before + filepath.Join(home, "secret-marker", "a.txt") + ": denied")
		if strings.Contains(got, "secret-marker") || !strings.HasSuffix(got, "<path>: denied") {
			t.Errorf("%q", got)
		}
	}
}

func TestErrKind(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home-marker")
	_, perr := os.Open(filepath.Join(home, "notes-marker.txt"))
	uerr := &url.Error{Op: "Get", URL: "https://h.example/?q=marker", Err: errors.New("EOF")}
	cerr := &CommandError{Message: "marker on stderr", Stderr: "marker", Err: &exec.ExitError{}}
	lerr := &os.LinkError{Op: "rename", Old: home, New: home + ".1", Err: fs.ErrPermission}
	// The proxy's errors carry the request's URL, which may hold the token.
	tokenErr := &url.Error{Op: "Post", URL: "termote://local/api/x?token=marker", Err: errors.New("refused")}
	dnsErr := &url.Error{Op: "Get", URL: "https://marker.example/a.png", Err: &net.OpError{Op: "dial", Net: "tcp",
		Err: &net.DNSError{Err: "no such host", Name: "marker.example", IsNotFound: true}}}
	dialErr := &net.OpError{Op: "dial", Net: "tcp4", Addr: &net.TCPAddr{IP: net.IPv4(10, 1, 2, 3), Port: 443}, Err: errors.New("connect: connection refused")}
	tlsErr := &url.Error{Op: "Get", URL: "https://x/", Err: x509.HostnameError{Host: "marker.example", Certificate: &x509.Certificate{}}}
	protoErr := &url.Error{Op: "Get", URL: "https://x/", Err: textproto.ProtocolError("malformed MIME header line: marker-host/secret")}
	for _, err := range []error{perr, fmt.Errorf("save: %w", perr), uerr, cerr, lerr, &exec.Error{Name: home, Err: exec.ErrNotFound}, tokenErr, dnsErr, tlsErr, protoErr} {
		if got := ErrKind(err); strings.Contains(got, "marker") || got == "" {
			t.Errorf("%v: %q", err, got)
		}
	}
	if got := ErrKind(dialErr); got != "dial: connect: connection refused" {
		t.Errorf("%q", got)
	}
	if got := ErrKind(dnsErr); got != "Get: lookup: no such host" {
		t.Errorf("%q", got)
	}
	if got := ErrKind(perr); !strings.HasPrefix(got, "open: ") {
		t.Errorf("%q", got)
	}
	if got := ErrKind(nil); got != "<nil>" {
		t.Errorf("%q", got)
	}
}

// wailsLines runs log through a Wails logger at level, as Wails' own code
// writes them, and returns what reached the log.
func wailsLines(level slog.Level, log func(*slog.Logger)) string {
	var lv slog.LevelVar
	lv.Set(level)
	var out []string
	var mu sync.Mutex
	log(NewWailsLogger(&lv, func(s string) {
		mu.Lock()
		out = append(out, s)
		mu.Unlock()
	}))
	return strings.Join(out, "\n")
}

// Wails' own lines that carry a payload never reach the log: clipboard
// text in a runtime call's args, a request's URL, launch arguments, a file
// name. Warn and Error pass without those attributes; at Debug only tray
// lines pass.
func TestWailsLoggerFilter(t *testing.T) {
	const marker = "MARKER-7f3a"
	got := wailsLines(slog.LevelDebug, func(l *slog.Logger) {
		l.Debug("Runtime call:", "method", "Clipboard.SetText", "args", `{"text":"`+marker+`"}`)
		l.Info("Handling request url", "url", "/assets/a.js?q="+marker)
		l.Debug("Asset Request:", "path", "/x?"+marker, "code", 200)
		l.Info("Build Info:", "os.Args", []string{"termote-desktop", "termote://open?pane=" + marker})
		l.Error("Error writing response data.", "uri", "/api/x?"+marker, "error", &url.Error{Op: "Get", URL: "https://h/?" + marker, Err: io.EOF})
		l.Warn("cannot open", "filename", "/home/u/"+marker, "count", 2)
		l.With("payload", marker).WithGroup("g").Warn("grouped", "details", marker, "n", 1)
		l.Debug("tray: right click", "window", "0x10")
	})
	if strings.Contains(got, marker) {
		t.Fatalf("a payload reached the log:\n%s", got)
	}
	for _, want := range []string{
		`wails: level=ERROR msg="Error writing response data." uri=<dropped> error="Get: connection closed"`,
		`wails: level=WARN msg="cannot open" filename=<dropped> count=2`,
		`wails: level=WARN msg=grouped payload=<dropped> g.details=<dropped> g.n=1`,
		`wails: level=DEBUG msg="tray: right click" window=0x10`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "Runtime call") || strings.Contains(got, "Handling request") || strings.Contains(got, "Asset Request") || strings.Contains(got, "Build Info") {
		t.Fatalf("a Debug or Info line not of the tray passed:\n%s", got)
	}
	// At Info, a tray Debug line stays out; a tray Info line passes.
	got = wailsLines(slog.LevelInfo, func(l *slog.Logger) {
		l.Debug("tray: right click")
		l.Info("tray: menu did not open", "reason", "foreground")
	})
	if strings.Contains(got, "right click") || !strings.Contains(got, "menu did not open") {
		t.Fatalf("%s", got)
	}
	var lv slog.LevelVar
	h := NewWailsLogger(&lv, func(string) {}).Handler()
	if h.Enabled(context.Background(), slog.LevelDebug) || !h.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("Enabled ignores the level")
	}
}

// A host answering a malformed status line or header gets its kind in the
// log, never its text.
func TestRemoteErrKindMalformedAnswer(t *testing.T) {
	for _, answer := range []string{
		"HTTP/1.1 marker-token\r\n\r\n",
		"HTTP/9 200 OK\r\n\r\n",
		"marker-token\r\n\r\n",
		"HTTP/1.1 200 OK\r\nmarker-token\r\n\r\n",
	} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			_, _ = c.Read(make([]byte, 4096))
			_, _ = c.Write([]byte(answer))
		}()
		_, err = http.Get("http://" + ln.Addr().String() + "/x?t=marker-query")
		ln.Close()
		if err == nil {
			t.Fatalf("%q: no error", answer)
		}
		var ue *url.Error
		inner := err
		if errors.As(err, &ue) {
			inner = ue.Err
		}
		for _, got := range []string{ErrKind(err), RemoteErrKind(inner)} {
			if strings.Contains(got, "marker") || strings.Contains(got, "HTTP/9") {
				t.Fatalf("%q: %q", answer, got)
			}
		}
	}
	for err, want := range map[error]string{
		context.Canceled:                "canceled",
		context.DeadlineExceeded:        "timeout",
		io.ErrUnexpectedEOF:             "connection closed",
		errors.New("marker-other text"): "failed",
	} {
		if got := RemoteErrKind(err); got != want {
			t.Fatalf("%v: %q", err, got)
		}
	}
	if got := RemoteErrKind(&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}); got != "open: failed" {
		t.Fatalf("%q", got)
	}
}
