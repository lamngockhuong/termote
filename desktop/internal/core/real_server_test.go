//go:build !windows

package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestRealServer runs the app's side against a real Termote, started with
// --web=false in dirs of its own (HOME, XDG dirs, tmux socket dir), with a
// PATH without systemctl so the CLI supervises it itself. It needs the
// binary in TERMOTE_DESKTOP_TEST_BIN and tmux; it never touches a Termote
// already running for the user.
func TestRealServer(t *testing.T) {
	bin := os.Getenv("TERMOTE_DESKTOP_TEST_BIN")
	if bin == "" || testing.Short() {
		t.Skip("set TERMOTE_DESKTOP_TEST_BIN to a Termote binary")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	// The device the app pairs is named after the computer.
	stubHostname(t, "studio", nil)
	// Short: the unix sockets live under it (at most 104 bytes on macOS,
	// whose own temporary dir is long).
	tmp := ""
	if runtime.GOOS == "darwin" {
		tmp = "/tmp"
	}
	root, err := os.MkdirTemp(tmp, "tdk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	env := isolatedEnv(t, root)
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("start", "--web=false", "--port", "7797", "--mux", "tmux"); err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		// Without systemctl no service is installed, so stop finds none:
		// the server is ended by its pid.
		var st struct {
			PID int `json:"pid"`
		}
		out, _ := run("status", "--json")
		_, _ = run("stop")
		if json.Unmarshal([]byte(out), &st) == nil && st.PID > 0 {
			if proc, err := os.FindProcess(st.PID); err == nil {
				_ = proc.Signal(syscall.SIGTERM)
			}
		}
		kill := exec.Command("tmux", "kill-server")
		kill.Env = env
		_ = kill.Run()
	})
	link := NewLink(NativeTarget(bin).Command("desktop-link"), env)
	b := NewBackend(NativeTarget(bin), link, OpenCookieStore(filepath.Join(root, "app", "cookies.json")))
	defer b.Close()
	p, h := newTestProxy(t, b)
	ctx := context.Background()
	// The app pairs itself with the target's CLI, in the same dirs.
	runner := &fakeRunner{on: func(argv []string) ([]byte, error) {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = env
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return out, &CommandError{Message: commandMessage(stderr.String(), err)}
		}
		return out, nil
	}}
	p.AutoPair = NewAutoPairer(runner.run)
	p.AutoPair.gap, p.AutoPair.try = 0, 0
	p.Settings = NewSettingsStore(filepath.Join(root, "app"))
	autoSignin := func(body string) signinAnswer {
		w := do(h, http.MethodPost, "/desktop/signin", strings.NewReader(body), withToken())
		var a signinAnswer
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return a
	}

	// Signed out.
	if w := do(h, http.MethodGet, "/api/mux/health", nil, withToken()); w.Code != http.StatusUnauthorized {
		t.Fatalf("health signed out: %d %s", w.Code, w.Body)
	}
	if v := link.Version(); v == "" {
		t.Fatal("no version from the greeting")
	}
	// Another page's requests never reach it.
	if w := do(h, http.MethodGet, "/api/mux/health", nil, withToken("Origin", "null")); w.Code != http.StatusForbidden {
		t.Fatalf("null origin: %d", w.Code)
	}
	if w := do(h, http.MethodGet, "/api/mux/health", nil, nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	// A wrong code, then the app pairs itself on its first run.
	if a := b.signin(ctx, signinRequest{Code: "AAAAA-AAAAA"}); a.OK || a.Error != "wrong" {
		t.Fatalf("wrong code: %+v", a)
	}
	if a := autoSignin(`{"auto":true}`); !a.OK {
		t.Fatalf("automatic pairing: %+v", a)
	}
	if !strings.Contains(b.Cookies.Header(), "=") {
		t.Fatal("no cookie kept")
	}
	w := do(h, http.MethodGet, "/api/mux/health", nil, withToken())
	if w.Code != http.StatusOK || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("health: %d %s", w.Code, w.Body)
	}
	// Pairing a phone: with the web port off no address; the app's session
	// is a full device and makes a view-only code with the target's own CLI.
	tgt := NativeTarget(bin)
	ph := &Phone{Run: runner.run}
	full := func(c context.Context) error { return SessionFull(c, b) }
	if a, err := ph.Addresses(ctx, tgt); err != nil || !a.Running || a.Web || !a.Auth || len(a.Addresses) != 0 {
		t.Fatalf("phone addresses: %+v %v", a, err)
	}
	if _, err := ph.Pair(ctx, tgt, full, PhonePairRequest{Role: "view", Expires: "1d"}, func(PhoneConfirm) bool { return true }); err == nil {
		t.Fatal("a code for an address that does not exist")
	}
	if err := full(ctx); err != nil {
		t.Fatalf("the app's session is not a full device: %v", err)
	}
	codeOut, err := runner.run(ctx, tgt.Command(phonePairArgs(PhonePairRequest{Role: "view", Name: "Phone", Expires: "1d"})...))
	if made, ans := parsePairJSONRole(codeOut, "view"); err != nil || ans.Error != "" || made.ValidFor != 86400 || made.ExpiresAt.IsZero() {
		t.Fatalf("view code: %v %+v", err, ans)
	}
	// A session of its own, for the snapshot and a terminal.
	tmuxCmd := exec.Command("tmux", "new-session", "-d", "-s", "desk", "-x", "80", "-y", "24", "sh")
	tmuxCmd.Env = env
	if out, err := tmuxCmd.CombinedOutput(); err != nil {
		t.Fatalf("tmux: %v %s", err, out)
	}
	var snap snapshot
	if code, err := b.GetJSON(ctx, "/api/mux/snapshot?peek=1", &snap); err != nil || code != 200 {
		t.Fatalf("snapshot: %d %v", code, err)
	}
	// The page cannot read the app's feed; the app can.
	if w := do(h, http.MethodGet, feedPath, nil, withToken()); w.Code != http.StatusNotFound {
		t.Fatalf("feed through the proxy: %d", w.Code)
	}
	f := NewFeed(p, func(Notification) error { return nil }, nil)
	fctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	connected, _ := f.read(fctx, b)
	cancel()
	if !connected {
		t.Fatal("the feed gave no hello")
	}

	// A terminal over the relay.
	var pane string
	deadline := time.Now().Add(15 * time.Second)
	for pane == "" && time.Now().Before(deadline) {
		var s snapshot
		_, _ = b.GetJSON(ctx, "/api/mux/snapshot", &s)
		for _, g := range s.Groups {
			if g.Name == "desk" && len(g.Tabs) > 0 && len(g.Tabs[0].Panes) > 0 {
				pane = g.Tabs[0].Panes[0].ID
			}
		}
		if pane == "" {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if pane == "" {
		t.Fatal("the session never showed")
	}
	w = do(h, http.MethodGet, "/api/mux/stream-token", nil, withToken())
	var tok struct{ Token string }
	if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil || tok.Token == "" {
		t.Fatalf("stream-token: %d %s", w.Code, w.Body)
	}
	q := url.Values{"token": {tok.Token}, "pane": {pane}, "cols": {"80"}, "rows": {"24"}}
	s := newFakeStream()
	done := make(chan struct{})
	go func() { p.ServeStream(s); close(done) }()
	s.put(openFrame("/api/mux/stream?" + q.Encode()))
	if f := s.next(t); len(f) != 1 || f[0] != kindReady {
		t.Fatalf("ready: %q", f)
	}
	s.put(append([]byte{kindBinary}, "echo desk-$((40+2))\r"...))
	var seen strings.Builder
	deadline = time.Now().Add(15 * time.Second)
	for !strings.Contains(seen.String(), "desk-42") {
		if time.Now().After(deadline) {
			t.Fatalf("no echo in %q", seen.String())
		}
		f := s.next(t)
		if f[0] == kindClose {
			c, r := closeCode(f)
			t.Fatalf("closed %d %q", c, r)
		}
		seen.Write(f[1:])
	}
	s.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the relay did not end")
	}
	// A used token is refused: the page reads 4000 + the status.
	s = newFakeStream()
	go p.ServeStream(s)
	s.put(openFrame("/api/mux/stream?" + q.Encode()))
	if c, _ := closeCode(s.next(t)); c < 4400 || c > 4499 {
		t.Fatalf("reused token: %d", c)
	}

	// A blocked notification's buttons answer the stand-in Claude Code's
	// permission dialog (Linux only, like the stand-in).
	if runtime.GOOS == "linux" {
		realServerAnswers(t, b, env, root)
	}

	// The device is listed; revoked, the app is signed out and does not
	// pair again on its own, only on the user's press.
	out, err := run("devices")
	id := regexp.MustCompile(`(?m)^\s+([0-9a-f]{16})\s+Desktop \(studio\)\s+full access`).FindStringSubmatch(out)
	if err != nil || id == nil || strings.Count(out, "Desktop") != 1 {
		t.Fatalf("devices: %v\n%s", err, out)
	}
	if out, err := run("devices", "revoke", id[1]); err != nil {
		t.Fatalf("revoke: %v\n%s", err, out)
	}
	if w := do(h, http.MethodGet, "/api/mux/health", nil, withToken()); w.Code != http.StatusUnauthorized {
		t.Fatalf("health after the revoke: %d", w.Code)
	}
	if a := autoSignin(`{"auto":true}`); a.Error != "auto_signed_out" {
		t.Fatalf("mount after the revoke: %+v", a)
	}
	if a := autoSignin(`{"auto":true,"user":true}`); !a.OK {
		t.Fatalf("the user's press: %+v", a)
	}
	if w := do(h, http.MethodGet, "/api/mux/health", nil, withToken()); w.Code != http.StatusOK {
		t.Fatalf("health signed in again: %d", w.Code)
	}
}

// TestRealNeverStarted reads a real Termote that was never started, as the
// startup screen does: the link's refusal, then the backends to choose from.
func TestRealNeverStarted(t *testing.T) {
	bin := os.Getenv("TERMOTE_DESKTOP_TEST_BIN")
	if bin == "" || testing.Short() {
		t.Skip("set TERMOTE_DESKTOP_TEST_BIN to a Termote binary")
	}
	env := isolatedEnv(t, t.TempDir())
	tg := NativeTarget(bin)
	ctx := context.Background()
	link := NewLink(tg.Command("desktop-link"), env)
	defer link.Close()
	var le *LinkError
	if err := link.Check(ctx); !errors.As(err, &le) || !le.NotRunning || le.Missing || le.Old {
		t.Fatalf("the link: %+v", err)
	}
	run := func(ctx context.Context, argv, _ []string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			return out, &CommandError{Message: err.Error()}
		}
		return out, nil
	}
	s := &ServerControl{Run: func(ctx context.Context, argv []string) ([]byte, error) { return run(ctx, argv, nil) }, RunEnv: run}
	l := s.Backends(ctx, tg)
	if l == nil {
		t.Fatal("no backends")
	}
	hc, ok := l.Find("hc")
	if !ok || !hc.Recommended || !hc.Usable && !hc.CanInstall() && hc.Problem == "" {
		t.Fatalf("%+v", l)
	}
	info := OfflineInfo{Target: tg.Label, GOOS: runtime.GOOS, Message: le.Message, Backends: l, Default: "hc"}
	offers := offlineOffers("en", info, true, true)
	if len(offers) == 0 || offers[0].choice.Install != (l.Pick == "") {
		t.Fatalf("offers %+v for %+v", offers, l)
	}
}

// isolatedEnv is an environment whose HOME, XDG dirs and tmux socket dir
// are under root, with a PATH of links to every command on the current one
// but systemctl and loginctl.
func isolatedEnv(t *testing.T, root string) []string {
	t.Helper()
	farm := filepath.Join(root, "path")
	dirs := map[string]string{}
	for _, d := range []string{"home", "config", "state", "cache", "data", "tmux", "path"} {
		dirs[d] = filepath.Join(root, d)
		if err := os.MkdirAll(dirs[d], 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if name == "systemctl" || name == "loginctl" || name == "launchctl" {
				continue
			}
			_ = os.Symlink(filepath.Join(dir, name), filepath.Join(farm, name))
		}
	}
	return []string{
		"HOME=" + dirs["home"], "XDG_CONFIG_HOME=" + dirs["config"], "XDG_STATE_HOME=" + dirs["state"],
		"XDG_CACHE_HOME=" + dirs["cache"], "XDG_DATA_HOME=" + dirs["data"], "TMUX_TMPDIR=" + dirs["tmux"],
		"PATH=" + farm, "SHELL=/bin/sh", "LANG=C.UTF-8", "TERM=xterm-256color",
	}
}

// realServerAnswers opens the stand-in Claude Code's Bash permission
// dialog (tests/fixtures/fake-claude.sh) in a window of session "desk",
// then answers it as a click on a notification's button would: a dialog
// answered in the terminal first is not answered again, and Deny closes
// the dialog.
func realServerAnswers(t *testing.T, b *Backend, env []string, root string) {
	ctx := context.Background()
	script, err := filepath.Abs("../../../tests/fixtures/fake-claude.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	claudeDir, cwd := filepath.Join(root, "claude"), filepath.Join(root, "cwd")
	for _, d := range []string{claudeDir, cwd} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tmux := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("tmux", args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	window := tmux("new-window", "-d", "-P", "-F", "#{window_id}", "-t", "desk:", "-n", "fake", "-c", cwd,
		"env", "CLAUDE_CONFIG_DIR="+claudeDir, "bash", script)
	tmux("select-window", "-t", window)
	var pane string
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s never came", what)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	wait("the stand-in's agent", func() bool {
		var s snapshot
		_, _ = b.GetJSON(ctx, "/api/mux/snapshot", &s)
		for _, g := range s.Groups {
			for _, tb := range g.Tabs {
				if tb.Name != "fake" {
					continue
				}
				for _, p := range tb.Panes {
					if p.Agent != nil {
						pane = p.ID
					}
				}
			}
		}
		return pane != ""
	})
	a := newAnswers(func() (AgentClient, string) { return b, b.Target.ID }, func() string { return "en" })
	a.Locked = func() (bool, bool) { return false, true }
	a.readBudget = 10 * time.Second
	card := func() *promptCard { return a.readCard(ctx, b, "", pane, 1) }
	open := func() Notification {
		t.Helper()
		tmux("send-keys", "-t", window, "-l", "permission please")
		tmux("send-keys", "-t", window, "Enter")
		wait("the permission dialog", func() bool { c := card(); return c != nil && c.Kind == "permission" })
		n := a.Attach(ctx, b, b.Target.ID, "", pane, Notification{ID: pane, Link: "/"})
		if n.Category != categoryPermYesNo || !strings.Contains(n.Body, "touch scratch-one.txt") {
			t.Fatalf("notification %+v", n)
		}
		return n
	}
	// Answered in the terminal before the click: nothing is sent.
	n := open()
	tmux("send-keys", "-t", window, "3")
	wait("the dialog to close", func() bool { return card() == nil })
	if out := a.answer(ctx, n.Token, 1); out != "changed" {
		t.Fatalf("answered elsewhere: %q", out)
	}
	// Deny from the notification.
	n = open()
	if out := a.answer(ctx, n.Token, 1); out != "" {
		t.Fatalf("deny: %q", out)
	}
	wait("the dialog to close after Deny", func() bool { return card() == nil })
	if _, err := os.Stat(filepath.Join(cwd, "scratch-one.txt")); err == nil {
		t.Fatal("the command ran")
	}

	// A done notification's reply goes to the session, as a turn of the
	// transcript; a draft in the agent's box keeps it, not sent.
	a.replyField, a.Held = true, NewHeldReplies()
	transcript := func() string {
		var all strings.Builder
		_ = filepath.WalkDir(filepath.Join(claudeDir, "projects"), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
				data, _ := os.ReadFile(p)
				all.Write(data)
			}
			return nil
		})
		return all.String()
	}
	done := func() Notification {
		t.Helper()
		n := a.AttachReply(ctx, b, b.Target.ID, "", pane, Notification{ID: pane, Link: "/"})
		if n.Category != categoryReply || n.Token == "" {
			t.Fatalf("done notification %+v", n)
		}
		return n
	}
	if out := a.reply(ctx, done().Token, "hello from a notification"); out != "" {
		t.Fatalf("reply: %q", out)
	}
	wait("the agent's answer to the reply", func() bool { return strings.Contains(transcript(), "You said: hello from a notification") })
	tmux("send-keys", "-t", window, "-l", "half typed")
	wait("the draft in the box", func() bool { return strings.Contains(tmux("capture-pane", "-p", "-t", window), "half typed") })
	if out := a.reply(ctx, done().Token, "kept for later"); out != "draft" {
		t.Fatalf("reply over a draft: %q", out)
	}
	if text, _, _ := a.Held.get(b.Target.ID, "", pane); text != "kept for later" || strings.Contains(transcript(), "kept for later") {
		t.Fatalf("held %q", text)
	}
	tmux("send-keys", "-t", window, "C-c")
}
