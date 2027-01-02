package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestLinkServesAndReportsVersion(t *testing.T) {
	b := newFakeBackend(t, "serve")
	if v := b.Link.Version(); v != "" {
		t.Fatalf("version before the start: %q", v)
	}
	var got map[string]string
	code, err := b.GetJSON(context.Background(), "/api/echo?x=1", &got)
	if err != nil || code != http.StatusOK {
		t.Fatalf("GetJSON: %d %v", code, err)
	}
	if got["host"] != serverHost || got["query"] != "x=1" || got["site"] != "same-origin" || got["origin"] != "" {
		t.Fatalf("server saw %v", got)
	}
	if v := b.Link.Version(); v != "9.9.9" {
		t.Fatalf("version %q", v)
	}
	if err := b.Link.Check(context.Background()); err != nil {
		t.Fatalf("Check on a running link: %v", err)
	}
	// Several connections share the one process.
	for range 3 {
		if code, err := b.GetJSON(context.Background(), "/api/mux/health", &got); err != nil || code != 200 {
			t.Fatalf("health: %d %v", code, err)
		}
	}
}

func TestLinkStartsAgainAfterExit(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("once"))
	t.Cleanup(link.Close)
	for i := range 2 {
		c, err := link.DialContext(context.Background(), "", "")
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		c.Close()
		link.mu.Lock()
		s := link.sess
		link.mu.Unlock()
		select {
		case <-s.CloseChan():
		case <-time.After(10 * time.Second):
			t.Fatalf("the fake link %d did not end", i)
		}
	}
	// A dial after the end starts it once more.
	c, err := link.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatalf("dial after the end: %v", err)
	}
	c.Close()
}

func TestLinkErrors(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, mode string
		argv       []string
		missing    bool
		want       string
	}{
		{name: "server not running", mode: "fail", want: "the Termote server is not running here"},
		{name: "no greeting", mode: "nogreet", want: "termote desktop-link did not start"},
		{name: "silent failure", mode: "quiet-fail", want: "termote desktop-link did not start"},
		{name: "missing", argv: []string{filepath.Join(t.TempDir(), "no-termote")}, missing: true},
		{name: "no command", argv: []string{}, missing: true, want: "no Termote command"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argv := tc.argv
			if argv == nil {
				argv = fakeLinkArgv(t)
			}
			link := NewLink(argv, fakeLinkEnvFor(tc.mode))
			defer link.Close()
			err := link.Check(ctx)
			var le *LinkError
			if !errors.As(err, &le) {
				t.Fatalf("error %v (%T)", err, err)
			}
			if le.Missing != tc.missing || !strings.Contains(le.Message, tc.want) {
				t.Fatalf("got %+v", le)
			}
			if tc.missing && !strings.HasPrefix(le.Error(), "Termote is not installed: ") {
				t.Fatalf("Error() %q", le.Error())
			}
			if !tc.missing && le.Error() != le.Message {
				t.Fatalf("Error() %q", le.Error())
			}
		})
	}
}

func TestLinkRetryAfterFailure(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("fail"))
	defer link.Close()
	link.retryAfter = time.Hour
	first := link.Check(context.Background())
	if first == nil {
		t.Fatal("no error")
	}
	// A dial within retryAfter gives the same error without a new start.
	link.argv = func() []string { return []string{"/nonexistent/termote"} }
	if _, err := link.DialContext(context.Background(), "", ""); err != first {
		t.Fatalf("dial within retryAfter: %v", err)
	}
	// Check starts it anyway.
	var le *LinkError
	if err := link.Check(context.Background()); !errors.As(err, &le) || !le.Missing {
		t.Fatalf("forced start: %v", err)
	}
}

func TestLinkGreetingTimeoutAndCancel(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("silent"))
	defer link.Close()
	link.greetTimeout = 200 * time.Millisecond
	if err := link.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("timeout: %v", err)
	}
	link.greetTimeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := link.Check(ctx); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("cancel: %v", err)
	}
}

func TestLinkClosed(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("serve"))
	if err := link.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	link.Close()
	if _, err := link.DialContext(context.Background(), "", ""); !errors.Is(err, ErrLinkClosed) {
		t.Fatalf("dial after Close: %v", err)
	}
	// Closed while it started: the new session is not kept.
	l2 := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("slow"))
	go func() {
		time.Sleep(150 * time.Millisecond)
		l2.Close()
	}()
	if err := l2.Check(context.Background()); !errors.Is(err, ErrLinkClosed) {
		t.Fatalf("closed during the start: %v", err)
	}
}

func TestTailBuffer(t *testing.T) {
	tb := &tailBuffer{max: 8}
	in := []byte("\n  \n[ERROR] abcdefgh")
	if n, _ := tb.Write(in); n != len(in) {
		t.Fatal("short write")
	}
	if got := tb.firstLine(); got != "[ERR" {
		t.Fatalf("first 8 bytes only: %q", got)
	}
	tb = &tailBuffer{max: 100}
	_, _ = tb.Write([]byte("\n[ERROR] no server\nmore"))
	_, _ = tb.Write([]byte("x"))
	if got := tb.firstLine(); got != "no server" {
		t.Fatalf("firstLine %q", got)
	}
}

func TestStdioConnClose(t *testing.T) {
	pr, pw := io.Pipe()
	c := &stdioConn{r: strings.NewReader("hi"), w: pw}
	go func() { _, _ = io.ReadAll(pr) }()
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 2)
	if n, _ := c.Read(b); string(b[:n]) != "hi" {
		t.Fatalf("read %q", b[:n])
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("x")); err == nil {
		t.Fatal("write after close")
	}
}

func TestLinkKillsAProcessThatStays(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("hang"))
	link.stopWait = 100 * time.Millisecond
	if err := link.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	link.mu.Lock()
	s := link.sess
	link.mu.Unlock()
	start := time.Now()
	link.Close()
	<-s.CloseChan()
	// The kill is not observable from here beyond the test ending quickly:
	// the process would otherwise live for a minute.
	if time.Since(start) > 5*time.Second {
		t.Fatal("slow close")
	}
	time.Sleep(300 * time.Millisecond)
}

// A Termote without desktop-link prints its help on stdout, then refuses:
// the link names it as too old, with its version, and lets it end.
func TestLinkOldTermote(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("old"))
	defer link.Close()
	err := link.Check(context.Background())
	var le *LinkError
	if !errors.As(err, &le) || !le.Old || le.Version != "2.37.0" || le.Missing {
		t.Fatalf("old: %v %+v", err, le)
	}
	if !strings.Contains(le.Error(), "2.37.0 is older than 2.38.0") {
		t.Fatalf("Error() %q", le.Error())
	}
	// A newer Termote whose link did not start is not called old (its
	// stderr may come after the kill, so the message is not checked).
	link2 := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("old-newer"))
	defer link2.Close()
	if err := link2.Check(context.Background()); !errors.As(err, &le) || le.Old {
		t.Fatalf("newer: %v %+v", err, le)
	}
}

// letEnd kills a process that does not end on its own.
func TestLinkLetEndKills(t *testing.T) {
	cmd := exec.Command(fakeLinkArgv(t)[0], fakeLinkArgv(t)[1:]...)
	cmd.Env = fakeLinkEnvFor("silent")
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	l := &Link{stopWait: 50 * time.Millisecond}
	start := time.Now()
	l.letEnd(cmd, out, out)
	if cmd.ProcessState == nil || time.Since(start) > 10*time.Second {
		t.Fatal("not ended")
	}
}

func TestOldTermote(t *testing.T) {
	for line, want := range map[string]string{
		"Termote v2.37.0 - Terminal + Remote\n":    "2.37.0",
		"Termote v1.0.0 - Terminal + Remote":       "1.0.0",
		"Termote v2.38.0-rc.1 - Terminal + Remote": "2.38.0-rc.1",
		"Termote v2.38.0 - Terminal + Remote":      "",
		"Termote v10.0.0 - Terminal + Remote":      "",
		"Termote v2.3 - Terminal + Remote":         "",
		"termote v2.0.0 - x":                       "",
		"hello":                                    "",
	} {
		got, ok := oldTermote(line)
		if got != want || ok != (want != "") {
			t.Errorf("oldTermote(%q) = %q %v", line, got, ok)
		}
	}
	if !versionBefore("1.9.9", "1.10.0") || versionBefore("1.10.0", "1.10.0") || !versionBefore("1.10.0-beta", "1.10.0") || versionBefore("2.0.0", "1.10.0") {
		t.Fatal("versionBefore")
	}
}

// The command is computed at each start, so an update that moved the
// install's current version is run on the next start; Restart ends the
// running process so the next connection starts it again.
func TestLinkArgvPerStartAndRestart(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	argv := []string{"/nonexistent/old/termote"}
	link := NewLinkFunc(func() []string {
		mu.Lock()
		defer mu.Unlock()
		calls++
		return argv
	}, fakeLinkEnvFor("serve"))
	defer link.Close()
	if err := link.Check(context.Background()); err == nil {
		t.Fatal("the old path started")
	}
	mu.Lock()
	argv = fakeLinkArgv(t)
	mu.Unlock()
	if err := link.Check(context.Background()); err != nil {
		t.Fatalf("the new path: %v", err)
	}
	if link.Version() != "9.9.9" {
		t.Fatalf("version %q", link.Version())
	}
	// Running: no new start.
	if err := link.Check(context.Background()); err != nil || calls != 2 {
		t.Fatalf("running: %v, %d starts", err, calls)
	}
	link.Restart()
	if link.Version() != "" {
		t.Fatalf("version after restart %q", link.Version())
	}
	c, err := link.DialContext(context.Background(), "", "")
	if err != nil {
		t.Fatalf("dial after restart: %v", err)
	}
	c.Close()
	if calls != 3 || link.Version() != "9.9.9" {
		t.Fatalf("after restart: %d starts, version %q", calls, link.Version())
	}
	// Restart of a link that never started, and after Close, is harmless.
	idle := NewLink([]string{"/nonexistent/termote"}, nil)
	idle.Restart()
	link.Close()
	link.Restart()
	if err := link.Check(context.Background()); !errors.Is(err, ErrLinkClosed) {
		t.Fatalf("closed: %v", err)
	}
}

func TestLinkErrorKinds(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		mode             string
		notRunning, time bool
	}{
		{mode: "fail", notRunning: true},
		// The link's line after a warning of wsl.exe still counts.
		{mode: "warn-fail", notRunning: true},
		// Never started there is not running there too.
		{mode: "never-started", notRunning: true},
		{mode: "warn-never-started", notRunning: true},
		{mode: "quiet-fail"},
	} {
		link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor(tc.mode))
		err := link.Check(ctx)
		link.Close()
		var le *LinkError
		if !errors.As(err, &le) || le.NotRunning != tc.notRunning || le.Timeout != tc.time {
			t.Fatalf("%s: %+v", tc.mode, err)
		}
		if strings.HasPrefix(tc.mode, "warn-") && !strings.Contains(le.Message, "warning") {
			t.Fatalf("message is the first line: %q", le.Message)
		}
	}
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("silent"))
	defer link.Close()
	link.greetTimeout = 200 * time.Millisecond
	var le *LinkError
	if err := link.Check(ctx); !errors.As(err, &le) || !le.Timeout || le.NotRunning {
		t.Fatalf("timeout: %+v", err)
	}
}

func TestLinkCloseStopsAStartWaitingForItsGreeting(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("silent"))
	go func() {
		time.Sleep(150 * time.Millisecond)
		link.Close()
	}()
	start := time.Now()
	if err := link.Check(context.Background()); !errors.Is(err, ErrLinkClosed) {
		t.Fatalf("closed while waiting: %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("the start went on for %v", d)
	}
}

func TestLinkKeepsOnlyAVersion(t *testing.T) {
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor("bad-version"))
	defer link.Close()
	if err := link.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if v := link.Version(); v != "" {
		t.Fatalf("version %q", v)
	}
}

// Running is true only while a session runs: never for a nil link, nor
// before the start or after Close.
func TestLinkRunning(t *testing.T) {
	var none *Link
	if none.Running() {
		t.Fatal("a nil link runs")
	}
	b := newFakeBackend(t, "serve")
	if b.Link.Running() {
		t.Fatal("running before the start")
	}
	if err := b.Link.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !b.Link.Running() {
		t.Fatal("not running after Check")
	}
	b.Link.Close()
	if b.Link.Running() {
		t.Fatal("running after Close")
	}
}

// A link outlives the server it reached: Check then says the server does
// not run, with the link started again, and reaches it once it is back.
func TestBackendCheckAsksTheServerBehindARunningLink(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	marker := filepath.Join(dir, "gone")
	var starts atomic.Int32
	link := NewLinkFunc(func() []string { starts.Add(1); return fakeLinkArgv(t) },
		append(fakeLinkEnvFor("outlived"), "CORE_FAKE_APP_DIR="+dir))
	b := NewBackend(NativeTarget(""), link, OpenCookieStore(filepath.Join(t.TempDir(), "cookies.json")))
	t.Cleanup(b.Close)
	for range 2 {
		if err := b.Check(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := starts.Load(); n != 1 {
		t.Fatalf("%d starts while the server answers, want 1", n)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := link.Check(ctx); err != nil {
		t.Fatalf("the link ended with the server: %v", err)
	}
	var le *LinkError
	if err := b.Check(ctx); !errors.As(err, &le) || !le.NotRunning {
		t.Fatalf("server gone: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := b.Check(ctx); err != nil {
		t.Fatalf("server back: %v", err)
	}
	// A request given up says nothing about the server: the link stays.
	n := starts.Load()
	done, cancel := context.WithCancel(ctx)
	cancel()
	if err := b.Check(done); !errors.Is(err, context.Canceled) || starts.Load() != n || !link.Running() {
		t.Fatalf("cancelled: %v, %d starts, want %d", err, starts.Load(), n)
	}
}

// restartIf leaves a session started since alone.
func TestLinkRestartIfKeepsANewerSession(t *testing.T) {
	ctx := context.Background()
	b := newFakeBackend(t, "serve")
	if err := b.Link.Check(ctx); err != nil {
		t.Fatal(err)
	}
	old := b.Link.current()
	b.Link.Restart()
	if err := b.Link.Check(ctx); err != nil {
		t.Fatal(err)
	}
	newer := b.Link.current()
	if err := b.Link.restartIf(ctx, func(s *yamux.Session) bool { return s == old }); err != nil {
		t.Fatal(err)
	}
	if b.Link.current() != newer || !b.Link.Running() {
		t.Fatal("the newer session was closed")
	}
	if err := b.Link.restartIf(ctx, func(s *yamux.Session) bool { return s == newer }); err != nil {
		t.Fatal(err)
	}
	if b.Link.Running() {
		t.Fatal("still running")
	}
}

// holdStart starts link in the background, its command one that never
// greets, and returns once that start waits for the greeting. The start
// ends with the test, before the link is closed.
func holdStart(t *testing.T, link *Link) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = link.Check(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		link.mu.Lock()
		waiting := link.stopSpawn != nil
		link.mu.Unlock()
		if waiting {
			return
		}
		if time.Now().After(end) {
			t.Error("the start did not begin")
			return
		}
	}
}

// Whoever waits for another start gives up at its own deadline: that start
// may wait for its greeting for much longer.
func TestLinkWaitForAnotherStartEndsAtTheDeadline(t *testing.T) {
	for name, call := range map[string]func(context.Context, *Backend) error{
		"Backend.Check": func(ctx context.Context, b *Backend) error { return b.Check(ctx) },
		"Link.Check":    func(ctx context.Context, b *Backend) error { return b.Link.Check(ctx) },
		"DialContext": func(ctx context.Context, b *Backend) error {
			_, err := b.Link.DialContext(ctx, "", "")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newFakeBackend(t, "silent")
			b.Link.greetTimeout = 5 * time.Second
			holdStart(t, b.Link)
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			start := time.Now()
			err := call(ctx, b)
			if d := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || d > 3*time.Second {
				t.Fatalf("%v after %v, want the deadline's error at 100ms", err, d)
			}
		})
	}
}

// roundTrip is an http.RoundTripper made of a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Backend.Check gives up at its deadline too when the other start began
// after the server did not answer, where Check waits to restart the link.
func TestBackendCheckRestartWaitEndsAtTheDeadline(t *testing.T) {
	dir := t.TempDir()
	link := NewLink(fakeLinkArgv(t), append(fakeLinkEnvFor("then-silent"), "CORE_FAKE_APP_DIR="+dir))
	link.greetTimeout = 5 * time.Second
	b := NewBackend(NativeTarget(""), link, OpenCookieStore(filepath.Join(t.TempDir(), "cookies.json")))
	t.Cleanup(b.Close)
	if err := link.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		if err := os.WriteFile(filepath.Join(dir, "silent"), nil, 0o600); err != nil {
			return nil, err
		}
		link.Restart()
		holdStart(t, link)
		return nil, errors.New("no answer")
	})
	start := time.Now()
	err := b.Check(ctx)
	if d := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || d > 3*time.Second {
		t.Fatalf("%v after %v, want the deadline's error at 1s", err, d)
	}
}
