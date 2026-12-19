//go:build !windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// With web off there is no address: status says so, its JSON keeps
// urls.local as "" and says web false (appLink true), and url without a
// session refuses: a termote:// link only selects one.
func TestStatusAndURLWebOff(t *testing.T) {
	tc, dir := socketCLI(t)
	var l headerLog
	l.serve(t, dir, 7700)
	tc.saveConfig(savedConfig{Port: 7700, NoWeb: true, PasswordHash: testHash("p")})

	if code := tc.main([]string{"status", "--json"}); code != 0 {
		t.Fatalf("status --json: %d %s", code, tc.stderr.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(tc.stdout.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	urls, _ := raw["urls"].(map[string]any)
	if raw["web"] != false || raw["appLink"] != true || urls == nil || urls["local"] != "" || raw["via"] != transportSocket {
		t.Fatalf("status --json with web off:\n%s", tc.stdout.String())
	}
	if lan, _ := urls["lan"].([]any); lan == nil || len(lan) != 0 {
		t.Errorf("urls.lan not an empty list: %v", urls["lan"])
	}

	tc.stdout.Reset()
	if code := tc.main([]string{"status"}); code != 0 || !strings.Contains(tc.stdout.String(), "Web: off") || strings.Contains(tc.stdout.String(), "Bind:") {
		t.Fatalf("status: %d\n%s", code, tc.stdout.String())
	}
	for _, args := range [][]string{{"url"}, {"url", "--open"}, {"url", "--copy"}, {"url", "--qr"}} {
		tc.stdout.Reset()
		tc.stderr.Reset()
		if code := tc.main(args); code == 0 || !strings.Contains(tc.stderr.String(), "web port is off") || tc.stdout.Len() != 0 {
			t.Errorf("%v: code %d stdout %q stderr %q", args, code, tc.stdout.String(), tc.stderr.String())
		}
	}
	if tc.runner.called("xdg-open") || tc.runner.called("wl-copy") {
		t.Error("a link was opened or copied with web off")
	}
	// Web on: status JSON says so and has the address.
	tc.saveConfig(savedConfig{Port: 7700, PasswordHash: testHash("p")})
	tc.stdout.Reset()
	tc.main([]string{"status", "--json"})
	var on statusReport
	if err := json.Unmarshal(tc.stdout.Bytes(), &on); err != nil || !on.Web || on.AppLink || on.URLs.Local != "http://127.0.0.1:7700" {
		t.Fatalf("web on: %+v %v", on, err)
	}
}

// With web off the CLI never falls back to TCP, where another program could
// answer on the port.
func TestNoTCPFallbackWebOff(t *testing.T) {
	tc, _ := socketCLI(t)
	got := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.URL.Path
		w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	trust := trustAllListeners(t)
	defer trust()
	tc.saveConfig(savedConfig{Port: port, NoWeb: true, PasswordHash: testHash("p")})

	if _, code, via := tc.fetchHealthVia(port); code != 0 || via != transportSocket {
		t.Fatalf("health with web off and no socket: %d %s", code, via)
	}
	err := tc.serverCall(tc.deviceTarget(), http.MethodGet, "/api/mux/devices", nil, &struct{}{}, deviceCallErrs)
	if err == nil || !strings.Contains(err.Error(), "web port is off") {
		t.Errorf("serverCall with web off and no socket: %v", err)
	}
	if code := tc.main([]string{"status"}); code == 0 || !strings.Contains(tc.stdout.String(), "not running") {
		t.Errorf("status: %d\n%s", code, tc.stdout.String())
	}
	select {
	case p := <-got:
		t.Fatalf("a request went over TCP with web off: %s", p)
	default:
	}
	// The same server with web on is reached over TCP.
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("p")})
	if _, code, via := tc.fetchHealthVia(port); code != http.StatusOK || via != transportTCP {
		t.Fatalf("web on: %d %s", code, via)
	}
}

// waitStopped of a server with web off waits for its socket and process,
// not for the port; with web on, for the port and the process.
func TestWaitStoppedSocketOnly(t *testing.T) {
	tc, dir := socketCLI(t)
	ln, cleanup, err := openLocalSocket(dir, "7700")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.NotFoundHandler()}
	go srv.Serve(ln)
	if err := tc.waitStopped(7700, true, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "still runs") {
		t.Fatalf("live socket: %v", err)
	}
	srv.Close()
	cleanup()
	// The process recorded in the PID file still runs.
	writeFile(t, tc.pidFile(), "4242\n")
	tc.procs = func() ([]procInfo, error) {
		return []procInfo{{PID: 4242, Cmdline: "/x/termote serve"}}, nil
	}
	if err := tc.waitStopped(7700, true, 300*time.Millisecond); err == nil {
		t.Fatal("returned while the old server's process runs")
	}
	tc.procs = func() ([]procInfo, error) { return nil, nil }
	if err := tc.waitStopped(7700, true, time.Second); err != nil {
		t.Fatalf("stopped server: %v", err)
	}
	// Web on: only the port counts.
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := tcp.Addr().(*net.TCPAddr).Port
	if err := tc.waitStopped(port, false, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "still in use") {
		t.Fatalf("busy port: %v", err)
	}
	tcp.Close()
	// The port closed but the process still runs: serve closes its listener
	// first and cleans up after, while its supervisor still holds it.
	writeFile(t, tc.pidFile(), "4242\n")
	tc.procs = func() ([]procInfo, error) {
		return []procInfo{{PID: 4242, Cmdline: "/x/termote serve"}}, nil
	}
	if err := tc.waitStopped(port, false, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "still runs") {
		t.Fatalf("closed port, live process: %v", err)
	}
	tc.procs = func() ([]procInfo, error) { return nil, nil }
	if err := tc.waitStopped(port, false, time.Second); err != nil {
		t.Fatalf("free port: %v", err)
	}
}

// With web off the server binds no port: it opens its sockets, records
// itself only once they are open, answers the CLI over the socket, and a
// second server on the port stops at the live CLI socket.
func TestRunServerWebOff(t *testing.T) {
	tc, dir := socketCLI(t)
	port := freePort(t)
	cfg := testConfig(t)
	cfg.LocalSocketDir = dir
	cfg.Port = strconv.Itoa(port)
	cfg.NoWeb = true
	listened := make(chan struct{})
	cfg.OnListen = func() {
		for _, name := range []string{cfg.Port, bridgeSocketName(cfg.Port), desktopSocketName(cfg.Port)} {
			if _, err := os.Lstat(localSocketPath(dir, name)); err != nil {
				t.Errorf("OnListen before %s opened: %v", name, err)
			}
		}
		close(listened)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runServer(ctx, cfg, &fakeMux{snap: oneTabSnapshot()}, nil) }()
	select {
	case <-listened:
	case err := <-done:
		t.Fatalf("server ended: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("OnListen never ran")
	}
	tc.saveConfig(savedConfig{Port: port, NoWeb: true, PasswordHash: testHash("secret")})
	if h, code, via := tc.fetchHealthVia(port); code != http.StatusOK || via != transportSocket || h.Status == "" {
		t.Fatalf("health over the socket: %d %s %+v", code, via, h)
	}
	// Nothing listens on the port.
	if err := portFree("127.0.0.1", port); err != nil {
		t.Fatalf("the port is taken with web off: %v", err)
	}
	if conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", cfg.Port), 200*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("something answers on the port with web off")
	}
	// A second server on the same port exits at the live CLI socket, and
	// neither records itself nor touches the first one's sockets.
	second := cfg
	second.OnListen = func() { t.Error("the second server ran OnListen") }
	err := runServer(context.Background(), second, &fakeMux{snap: oneTabSnapshot()}, nil)
	if err == nil || !strings.Contains(err.Error(), "local socket for the CLI not opened") {
		t.Fatalf("second server: %v", err)
	}
	if _, code, _ := tc.fetchHealthVia(port); code != http.StatusOK {
		t.Fatalf("first server lost its socket to the second: %d", code)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{cfg.Port, desktopSocketName(cfg.Port)} {
		if _, err := os.Lstat(localSocketPath(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s left after the server stopped: %v", name, err)
		}
	}
}

// With web off a socket the CLI or the desktop app needs that does not
// open ends serve: there would be no way in. The ones opened go again.
func TestRunServerWebOffSocketFails(t *testing.T) {
	// A socket path too long for the OS.
	cfg := testConfig(t)
	cfg.NoWeb = true
	cfg.Port = "7700"
	cfg.LocalSocketDir = filepath.Join(shortDir(t), strings.Repeat("d", 120))
	listened := false
	cfg.OnListen = func() { listened = true }
	err := runServer(context.Background(), cfg, &fakeMux{snap: oneTabSnapshot()}, nil)
	if err == nil || !strings.Contains(err.Error(), "longer than") || listened {
		t.Fatalf("socket path too long: %v (OnListen %v)", err, listened)
	}
	// The desktop socket's path is taken by a file: the CLI socket, opened
	// first, is removed again.
	dir := filepath.Join(shortDir(t), "run")
	if err := ensureSocketDir(dir); err != nil {
		t.Fatal(err)
	}
	writeFile(t, localSocketPath(dir, desktopSocketName("7700")), "not a socket")
	cfg.LocalSocketDir = dir
	err = runServer(context.Background(), cfg, &fakeMux{snap: oneTabSnapshot()}, nil)
	if err == nil || !strings.Contains(err.Error(), "desktop socket not opened") || listened {
		t.Fatalf("desktop socket refused: %v", err)
	}
	if _, err := os.Lstat(localSocketPath(dir, "7700")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("CLI socket left behind: %v", err)
	}
	// With the port on the same failure is only logged.
	buf := captureLog(t)
	cfg.NoWeb = false
	s, err := serveSockets(&http.Server{}, cfg, "7700", nil)
	if err != nil {
		t.Fatalf("web on: %v", err)
	}
	s.cleanup()
	if !strings.Contains(buf.String(), "desktop socket not opened") {
		t.Errorf("no log line:\n%s", buf.String())
	}
}

// serveSockets' done closes once every socket stopped serving: what ends a
// server with web off.
func TestServeSocketsDone(t *testing.T) {
	dir := filepath.Join(shortDir(t), "run")
	cfg := serveConfig{NoWeb: true, LocalSocketDir: dir}
	srv := &http.Server{Handler: http.NotFoundHandler()}
	s, err := serveSockets(srv, cfg, "7700", nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.done:
		t.Fatal("done before the sockets stopped")
	case <-time.After(50 * time.Millisecond):
	}
	srv.Close()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		t.Fatal("done never closed")
	}
	s.cleanup()
}

// modeService is a supervised server that serves health the way the saved
// config says: on the local socket with web off, else on the port.
type modeService struct {
	c       *cli
	srv     *http.Server
	cleanup func()
	calls   []string
}

func (f *modeService) Name() string                            { return "fake" }
func (f *modeService) Available() bool                         { return true }
func (f *modeService) Installed() bool                         { return true }
func (f *modeService) AutoStart() bool                         { return true }
func (f *modeService) Install(string, map[string]string) error { return nil }
func (f *modeService) Uninstall() error                        { return nil }
func (f *modeService) Status() (bool, int, error)              { return f.srv != nil, 1, nil }

func (f *modeService) Start() error {
	saved, err := f.c.loadConfig()
	if err != nil {
		return err
	}
	port := f.c.savedPort(saved)
	mode := "web"
	var ln net.Listener
	f.cleanup = func() {}
	if saved.webOff() {
		mode = "socket"
		if ln, f.cleanup, err = openLocalSocket(f.c.localSocketDir(), strconv.Itoa(port)); err != nil {
			return err
		}
	} else if ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err != nil {
		return err
	}
	f.calls = append(f.calls, "start "+mode)
	version := f.c.version
	f.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","version":"` + version + `"}`))
	})}
	go f.srv.Serve(ln)
	return nil
}

func (f *modeService) Stop() error {
	f.calls = append(f.calls, "stop")
	if f.srv != nil {
		f.srv.Close()
		f.cleanup()
		f.srv = nil
	}
	return nil
}

// start turns the port off and on again: on to off, off to off (a plain
// start keeps it off) and off to on, each waiting for the old server the
// way it ran and checking the new one the way it runs.
func TestStartWebTransitions(t *testing.T) {
	tc, dir := socketCLI(t)
	tc.runner.paths["tmux"] = true
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux", Tailscale: ""})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	sock := localSocketPath(dir, strconv.Itoa(port))
	listening := func() bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err == nil {
			conn.Close()
		}
		return err == nil
	}

	for _, step := range []struct {
		args   []string
		noWeb  bool
		output string
	}{
		{[]string{"start", "--web=false"}, true, "Port " + strconv.Itoa(port) + " is off now"},
		{[]string{"start"}, true, "Web: off"},
		{[]string{"start", "--web"}, false, "Local: http://127.0.0.1:" + strconv.Itoa(port)},
	} {
		tc.stdout.Reset()
		tc.stderr.Reset()
		if code := tc.main(step.args); code != 0 {
			t.Fatalf("%v: code %d\n%s%s", step.args, code, tc.stdout.String(), tc.stderr.String())
		}
		cfg, _ := tc.loadConfig()
		if cfg.NoWeb != step.noWeb {
			t.Fatalf("%v: saved NoWeb %v", step.args, cfg.NoWeb)
		}
		if !strings.Contains(tc.stdout.String(), step.output) {
			t.Errorf("%v: output lacks %q:\n%s", step.args, step.output, tc.stdout.String())
		}
		if listening() == step.noWeb {
			t.Errorf("%v: port listening %v with NoWeb %v", step.args, !step.noWeb, step.noWeb)
		}
		if _, err := os.Lstat(sock); (err == nil) != step.noWeb {
			t.Errorf("%v: socket present %v with NoWeb %v", step.args, err == nil, step.noWeb)
		}
	}
	if got := strings.Join(svc.calls, ","); got != "start web,stop,start socket,stop,start socket,stop,start web" {
		t.Errorf("service calls: %s", got)
	}
	// "Port is off now" is said only when it was on.
	tc.stdout.Reset()
	tc.main([]string{"start", "--web=false"})
	tc.stdout.Reset()
	tc.main([]string{"start", "--web=false"})
	if strings.Contains(tc.stdout.String(), "is off now") {
		t.Errorf("off to off repeats the tunnel note:\n%s", tc.stdout.String())
	}

	// restart and stop with web off wait for the socket.
	if code := tc.main([]string{"restart"}); code != 0 {
		t.Fatalf("restart: %s", tc.stderr.String())
	}
	if code := tc.main([]string{"stop"}); code != 0 {
		t.Fatalf("stop: %s", tc.stderr.String())
	}
	if _, err := os.Lstat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket after stop: %v", err)
	}
}

// update with web off restarts the server and checks it over its socket.
func TestRestartAndCheckWebOff(t *testing.T) {
	old := updateStable
	updateStable = 10 * time.Millisecond
	t.Cleanup(func() { updateStable = old })
	tc, _ := socketCLI(t)
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, NoWeb: true, PasswordHash: testHash("pw")})
	svc := &modeService{c: tc.cli}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	if err := tc.restartAndCheck(svc, port, true, tc.version); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(svc.calls, ","); got != "start socket,stop,start socket" {
		t.Errorf("calls: %s", got)
	}
}

// pair with web off shows the code, without a link or QR code that would
// lead nowhere.
func TestPairWebOff(t *testing.T) {
	tc, dir := socketCLI(t)
	ln, cleanup, err := openLocalSocket(dir, "7700")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"code":"ABCDE-12345","expiresAt":"2030-01-01T00:00:00Z","validFor":0}`))
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close(); cleanup() })
	tc.saveConfig(savedConfig{Port: 7700, NoWeb: true, PasswordHash: testHash("pw")})
	if code := tc.main([]string{"pair", "--role", "full", "--expires", "never"}); code != 0 {
		t.Fatalf("pair: %d %s", code, tc.stderr.String())
	}
	out := tc.stdout.String()
	if !strings.Contains(out, "ABCDE-12345") || !strings.Contains(out, "desktop app") || strings.Contains(out, "http") || strings.Contains(out, "█") {
		t.Fatalf("pair with web off:\n%s", out)
	}
}

// The real binary with web off: no TCP listener, status and agents over the
// socket, a second serve refused, and start --web bringing the port back.
func TestStartWebOffEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	tc := newTestCLI(t, runtime.GOOS)
	tc.version = cliVersion
	tc.exe = filepath.Join(t.TempDir(), "termote")
	build := exec.Command("go", "build", "-o", tc.exe, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	state := shortDir(t)
	t.Setenv("HOME", tc.home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", state)
	tc.env["XDG_STATE_HOME"] = state
	tmuxSock := filepath.Join(shortDir(t), "tmux.sock")
	t.Setenv("TMUX_SOCKET", tmuxSock)
	// Runs last: the server is stopped first, then its tmux.
	t.Cleanup(func() { exec.Command("tmux", "-S", tmuxSock, "kill-server").Run() })
	tc.env["PATH"] = os.Getenv("PATH")
	tc.runner.paths["tmux"] = true
	tc.procs = listProcesses
	tc.terminate = terminateProcess
	port := freePort(t)
	p := strconv.Itoa(port)

	if code := tc.main([]string{"start", "--port", p, "--web=false"}); code != 0 {
		t.Fatalf("start: code %d\nstdout:\n%s\nstderr:\n%s\nlog:\n%s", code, tc.stdout.String(), tc.stderr.String(), tailFile(tc.serverLog(), 20))
	}
	t.Cleanup(func() { tc.main([]string{"stop"}) })
	pid := tc.readPIDFile()
	if pid == 0 {
		t.Fatal("serve wrote no PID file")
	}
	if fileExists(tc.startingPIDFile()) {
		t.Error("the server left its starting PID file")
	}
	if err := portFree("127.0.0.1", port); err != nil {
		t.Fatalf("the port is taken with web off: %v", err)
	}
	tc.stdout.Reset()
	if code := tc.main([]string{"status", "--json"}); code != 0 {
		t.Fatalf("status: %s%s", tc.stdout.String(), tc.stderr.String())
	}
	var r statusReport
	if err := json.Unmarshal(tc.stdout.Bytes(), &r); err != nil || !r.Running || r.Web || r.Via != transportSocket || r.PID != pid {
		t.Fatalf("status --json: %+v %v", r, err)
	}
	tc.stdout.Reset()
	if code := tc.main([]string{"agents", "list"}); code != 0 {
		t.Fatalf("agents list: %d %s", code, tc.stderr.String())
	}
	// A second serve stops at the live CLI socket and keeps the first one's
	// PID file.
	second := exec.Command(tc.exe, "serve")
	if out, err := second.CombinedOutput(); err == nil {
		t.Fatalf("a second serve with web off exited 0:\n%s", out)
	}
	if got := tc.readPIDFile(); got != pid {
		t.Errorf("PID file %d after a refused serve, want %d", got, pid)
	}

	tc.stdout.Reset()
	if code := tc.main([]string{"start", "--web"}); code != 0 {
		t.Fatalf("start --web: %s%s\n%s", tc.stdout.String(), tc.stderr.String(), tailFile(tc.serverLog(), 20))
	}
	if portFree("127.0.0.1", port) == nil {
		t.Fatal("start --web did not bring the port back")
	}
	if pidRunning(pid) {
		t.Errorf("the web-off server %d still runs", pid)
	}
}

// noInstallService is a modeService that fails the test when registered.
type noInstallService struct {
	*modeService
	t *testing.T
}

func (s noInstallService) Install(string, map[string]string) error {
	s.t.Error("the service was registered again")
	return nil
}

// restart --web=false and --web change only the saved mode and start the
// registered service again: no registration (its PATH stays the one start
// gave it) and no backend lookup in this caller's PATH (herdr is not on it).
func TestRestartWebTransitions(t *testing.T) {
	tc, dir := socketCLI(t)
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "herdr", AllowHosts: []string{"box.local"}})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{noInstallService{svc, t}}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	sock := localSocketPath(dir, strconv.Itoa(port))

	for _, step := range []struct {
		args   []string
		noWeb  bool
		output string
	}{
		{[]string{"restart", "--web=false"}, true, "Port " + strconv.Itoa(port) + " is off now"},
		{[]string{"restart", "--web=false"}, true, "Web: off"},
		{[]string{"restart"}, true, "Termote restarted"},
		{[]string{"restart", "--web"}, false, "Web: on, port " + strconv.Itoa(port)},
	} {
		tc.stdout.Reset()
		tc.stderr.Reset()
		if code := tc.main(step.args); code != 0 {
			t.Fatalf("%v: code %d\n%s%s", step.args, code, tc.stdout.String(), tc.stderr.String())
		}
		cfg, _ := tc.loadConfig()
		if cfg.NoWeb != step.noWeb || cfg.Mux != "herdr" || !verifyPassword(cfg.PasswordHash, "pw") || len(cfg.AllowHosts) != 1 {
			t.Fatalf("%v: saved %+v", step.args, cfg)
		}
		if !strings.Contains(tc.stdout.String(), step.output) {
			t.Errorf("%v: output lacks %q:\n%s", step.args, step.output, tc.stdout.String())
		}
		if _, err := os.Lstat(sock); (err == nil) != step.noWeb {
			t.Errorf("%v: socket present %v with NoWeb %v", step.args, err == nil, step.noWeb)
		}
	}
	// Each change of the web mode left one audit line; the restart that
	// changed nothing left none.
	logged, _ := os.ReadFile(tc.serverLog())
	if n := strings.Count(string(logged), `audit: start_options command="restart" changed="web" by="cli"`); n != 2 {
		t.Errorf("%d audit lines of a web change, want 2:\n%s", n, logged)
	}
	if got := strings.Join(svc.calls, ","); got != "start web,stop,start socket,stop,start socket,stop,start socket,stop,start web" {
		t.Errorf("service calls: %s", got)
	}
}

// restart --web refuses a pinned port another program holds before it
// stops the server, which keeps running with web off.
func TestRestartWebPortTaken(t *testing.T) {
	tc, _ := socketCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	tc.saveConfig(savedConfig{Port: port, PortPinned: true, NoWeb: true, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	if code := tc.main([]string{"restart", "--web"}); code == 0 || !strings.Contains(tc.stderr.String(), "in use") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if cfg, _ := tc.loadConfig(); !cfg.NoWeb {
		t.Error("web turned on with the port taken")
	}
	if got := strings.Join(svc.calls, ","); got != "start socket" {
		t.Errorf("service calls: %s", got)
	}
}

// restart --web moves a port it was not given that another program holds,
// saves the new one and reaches the server there.
func TestRestartWebPortTakenMoves(t *testing.T) {
	tc, _ := socketCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	tc.saveConfig(savedConfig{Port: port, NoWeb: true, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	if code := tc.main([]string{"restart", "--web"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	cfg, _ := tc.loadConfig()
	if cfg.NoWeb || cfg.Port == port || cfg.Port == 0 || cfg.PortPinned {
		t.Fatalf("config after the move: %+v", cfg)
	}
	if want := fmt.Sprintf("Port %d is in use; using %d", port, cfg.Port); !strings.Contains(tc.stdout.String(), want) {
		t.Errorf("stdout lacks %q: %q", want, tc.stdout.String())
	}
	if got := strings.Join(svc.calls, ","); got != "start socket,stop,start web" {
		t.Errorf("service calls: %s", got)
	}
	if !strings.Contains(string(mustRead(t, tc.serverLog())), `changed="web,port"`) {
		t.Errorf("audit line lacks the port: %s", mustRead(t, tc.serverLog()))
	}
}

// restart with options checks the running server's own port once it
// stopped: taken by then and not pinned, it moves, and the server starts
// again on the new one.
func TestRestartMovesTheOwnPortTakenAfterStop(t *testing.T) {
	tc, _ := socketCLI(t)
	port, free := freePort(t), freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	// The port and every candidate are in use once the server stopped.
	busy := append(portCandidates(port), portCandidates(tc.defaultPort())...)
	stubPorts(t, busyPorts(busy...), free)
	if code := tc.main([]string{"restart", "--allow-host", "box.lan"}); code != 0 {
		t.Fatalf("code %d stdout %q stderr %q", code, tc.stdout.String(), tc.stderr.String())
	}
	cfg, _ := tc.loadConfig()
	if cfg.Port != free || cfg.PortPinned {
		t.Fatalf("config: %+v", cfg)
	}
	if want := fmt.Sprintf("Port %d is in use; using %d", port, free); !strings.Contains(tc.stdout.String(), want) {
		t.Errorf("stdout lacks %q: %q", want, tc.stdout.String())
	}
	if log := string(mustRead(t, tc.serverLog())); !strings.Contains(log, fmt.Sprintf("portMovedFrom=\"%d\"", port)) {
		t.Errorf("audit line lacks the move: %s", log)
	}
}

// A registered service that does not run holds nothing: another program on
// its port is seen before anything stops, the dry run says the port moves,
// and restart moves it without waiting for a server to stop.
func TestRestartMovesThePortOfAServiceThatDoesNotRun(t *testing.T) {
	tc, _ := socketCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	t.Cleanup(func() { svc.Stop() })
	if r := dryRun(t, tc, "restart", "--dry-run", "--json", "--allow-host", "box.lan"); !r.PortMoved || r.PreviousPort != port || r.Port == port {
		t.Fatalf("dry run: %+v", r)
	}
	tc.stdout.Reset()
	start := time.Now()
	if code := tc.main([]string{"restart", "--allow-host", "box.lan"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v: waited for a server that was not running", d)
	}
	if cfg, _ := tc.loadConfig(); cfg.Port == port || cfg.PortPinned {
		t.Fatalf("config: %+v", cfg)
	}
}

// Plain restart moves its own port, taken once the server stopped, like
// start: saved unpinned, reported, audited, and the server answers there.
func TestPlainRestartMovesItsPort(t *testing.T) {
	tc, _ := socketCLI(t)
	port, free := freePort(t), freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	stubPorts(t, busyPorts(append(portCandidates(port), portCandidates(tc.defaultPort())...)...), free)
	if code := tc.main([]string{"restart"}); code != 0 {
		t.Fatalf("code %d stdout %q stderr %q", code, tc.stdout.String(), tc.stderr.String())
	}
	cfg, _ := tc.loadConfig()
	if cfg.Port != free || cfg.PortPinned {
		t.Fatalf("config: %+v", cfg)
	}
	if want := fmt.Sprintf("Port %d is in use; using %d", port, free); !strings.Contains(tc.stdout.String(), want) {
		t.Errorf("stdout lacks %q: %q", want, tc.stdout.String())
	}
	if log := string(mustRead(t, tc.serverLog())); !strings.Contains(log, `changed="port"`) || !strings.Contains(log, fmt.Sprintf("portMovedFrom=\"%d\"", port)) {
		t.Errorf("audit: %s", log)
	}
}

// Plain restart keeps the rules of start: a pinned port, or one a tunnel
// points at, does not move; the server, already stopped, starts again as it
// ran and nothing is saved.
func TestPlainRestartKeepsAPortThatMayNotMove(t *testing.T) {
	for name, saved := range map[string]savedConfig{
		"pinned":     {PortPinned: true},
		"cloudflare": {Cloudflare: "t.example.com", ProxyClientHeader: "CF-Connecting-IP"},
	} {
		t.Run(name, func(t *testing.T) {
			tc, _ := socketCLI(t)
			port := freePort(t)
			saved.Port, saved.PasswordHash, saved.Mux = port, testHash("pw"), "tmux"
			tc.saveConfig(saved)
			before := mustRead(t, tc.configFile())
			svc := &modeService{c: tc.cli}
			tc.testSupervisors = []supervisor{svc}
			if err := svc.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { svc.Stop() })
			stubPorts(t, busyPorts(port), 0)
			if code := tc.main([]string{"restart"}); code != 1 || !strings.Contains(tc.stderr.String(), "in use") ||
				!strings.Contains(tc.stderr.String(), fmt.Sprintf("started again as before on port %d", port)) {
				t.Fatalf("code %d stderr %q", code, tc.stderr.String())
			}
			if got := strings.Join(svc.calls, ","); got != "start web,stop,start web" {
				t.Errorf("service calls: %s", got)
			}
			if !bytes.Equal(before, mustRead(t, tc.configFile())) {
				t.Error("config changed")
			}
		})
	}
}

// Plain restart of a service that does not run moves a port another
// program holds before stopping anything; its dry run says so.
func TestPlainRestartMovesThePortOfAServiceThatDoesNotRun(t *testing.T) {
	tc, _ := socketCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	t.Cleanup(func() { svc.Stop() })
	if r := dryRun(t, tc, "restart", "--dry-run", "--json"); !r.PortMoved || r.PreviousPort != port {
		t.Fatalf("dry run: %+v", r)
	}
	tc.stdout.Reset()
	start := time.Now()
	if code := tc.main([]string{"restart"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if cfg, _ := tc.loadConfig(); cfg.Port == port || cfg.PortPinned {
		t.Fatalf("config: %+v", cfg)
	}
}

// restart with options whose port cannot move once the server stopped
// starts it again as it ran, saving none of the new options.
func TestRestartStartsAgainWhenNoPortIsFree(t *testing.T) {
	tc, _ := socketCLI(t)
	port := freePort(t)
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("pw"), Mux: "tmux"})
	before := mustRead(t, tc.configFile())
	svc := &modeService{c: tc.cli}
	tc.testSupervisors = []supervisor{svc}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Stop() })
	// Every candidate is busy and the OS gives none.
	stubPorts(t, busyPorts(append(portCandidates(port), portCandidates(tc.defaultPort())...)...), 0)
	if code := tc.main([]string{"restart", "--allow-host", "box.lan"}); code != 1 ||
		!strings.Contains(tc.stderr.String(), "no other port is free") || !strings.Contains(tc.stderr.String(), "nothing was saved") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if got := strings.Join(svc.calls, ","); got != "start web,stop,start web" {
		t.Errorf("service calls: %s", got)
	}
	if !bytes.Equal(before, mustRead(t, tc.configFile())) {
		t.Error("config changed")
	}
}

// With web off, url of a session prints the termote:// link the desktop app
// opens, copies it, draws it, and --open hands it to the system without
// asking the server for a sign-in token.
func TestURLAppLinkWebOff(t *testing.T) {
	tc, dir := socketCLI(t)
	paths := serveSocketJSON(t, dir, 7700, 200, herdrHealth)
	tc.saveConfig(savedConfig{Port: 7700, NoWeb: true, PasswordHash: testHash("p")})
	run := func(args ...string) (int, string) {
		tc.stdout.Reset()
		tc.stderr.Reset()
		code := tc.main(append([]string{"url"}, args...))
		return code, tc.stdout.String()
	}

	if code, out := run("--group", "w1", "--tab", "w1:t1", "--view", "files"); code != 0 ||
		out != "termote://open?group=w1&tab=w1%3At1&view=files&target=local\n" {
		t.Fatalf("group/tab: %d %q %s", code, out, tc.stderr.String())
	}
	tc.env["HERDR_PLUGIN_CONTEXT_JSON"] = `{"workspace_id":"w2","tab_id":"w2:t1","focused_pane_id":"w2:p3"}`
	if code, out := run("--herdr", "--view", "terminal"); code != 0 || out != "termote://open?group=w2&tab=w2%3At1&pane=w2%3Ap3&target=local\n" {
		t.Fatalf("herdr: %d %q %s", code, out, tc.stderr.String())
	}
	if code, out := run("--herdr", "--qr"); code != 0 || !strings.HasPrefix(out, "termote://open?") || !strings.Contains(out, "█") {
		t.Fatalf("qr: %d\n%s", code, out)
	}

	link := "termote://open?group=w2&tab=w2%3At1&pane=w2%3Ap3&target=local"
	tc.runner.paths["xdg-open"], tc.runner.paths["xclip"] = true, true
	*paths = nil
	if code, _ := run("--herdr", "--open", "--copy"); code != 0 {
		t.Fatalf("open: %d %s", code, tc.stderr.String())
	}
	if !tc.runner.called("xdg-open "+link) || !tc.runner.called("xclip -selection clipboard") || tc.runner.inputs[0] != link {
		t.Fatalf("calls %v inputs %v", tc.runner.calls, tc.runner.inputs)
	}
	for _, p := range *paths {
		if p != "GET /api/mux/health" && p != "GET /api/mux/system" {
			t.Fatalf("--open with web off asked the server for %s", p)
		}
	}
	tc.runner.fail["xdg-open "+link] = true
	if code, _ := run("--herdr", "--open"); code != 1 || !strings.Contains(tc.stderr.String(), "xdg-open could not open") {
		t.Fatalf("opener failing: %d %s", code, tc.stderr.String())
	}

	// A value the app would drop is refused, not printed.
	if code, out := run("--group", strings.Repeat("g", appLinkMaxValue+1), "--tab", "t"); code != 1 || out != "" ||
		!strings.Contains(tc.stderr.String(), "would not open") {
		t.Fatalf("long id: %d %q %s", code, out, tc.stderr.String())
	}
}

// With web off, Herdr ids on another backend select nothing, so there is
// no link: url refuses as for the home screen.
func TestURLAppLinkWebOffOtherBackend(t *testing.T) {
	tc, dir := socketCLI(t)
	serveSocketJSON(t, dir, 7700, 200, `{"status":"ok","version":"1.0.0","backend":"tmux","pid":1}`)
	tc.saveConfig(savedConfig{Port: 7700, NoWeb: true, PasswordHash: testHash("p")})
	tc.env["HERDR_PLUGIN_CONTEXT_JSON"] = `{"workspace_id":"w2","tab_id":"w2:t1"}`
	if code := tc.main([]string{"url", "--herdr", "--open"}); code == 0 || !strings.Contains(tc.stderr.String(), "web port is off") || tc.stdout.Len() != 0 {
		t.Fatalf("herdr on tmux: %d %q %s", code, tc.stdout.String(), tc.stderr.String())
	}
	if tc.runner.called("xdg-open") || tc.runner.called("wslview") {
		t.Error("opened a link with web off and no session")
	}
	// tmux's own ids still select.
	tc.stderr.Reset()
	if code := tc.main([]string{"url", "--group", "main", "--tab", "1"}); code != 0 || tc.stdout.String() != "termote://open?group=main&tab=1&target=local\n" {
		t.Fatalf("tmux ids: %d %q %s", code, tc.stdout.String(), tc.stderr.String())
	}
}

// A WSL server names its distro, read from wslpath, so the Windows app opens
// the pane of that distro; --open goes to wslview, which hands the link to
// Windows, before xdg-open.
func TestURLAppLinkWebOffWSL(t *testing.T) {
	tc, dir := socketCLI(t)
	serveSocketJSON(t, dir, 7700, 200, herdrHealth)
	tc.saveConfig(savedConfig{Port: 7700, NoWeb: true, PasswordHash: testHash("p")})
	tc.runner.paths["wslpath"], tc.runner.paths["wslview"], tc.runner.paths["xdg-open"] = true, true, true
	tc.runner.outputs[`wslpath -w /`] = "\\\\wsl.localhost\\Ubuntu-24.04\\\n"
	link := "termote://open?group=w1&tab=t1&target=wsl%3AUbuntu-24.04"
	if code := tc.main([]string{"url", "--group", "w1", "--tab", "t1", "--open"}); code != 0 || tc.stdout.String() != link+"\n" {
		t.Fatalf("wsl: %d %q %s", code, tc.stdout.String(), tc.stderr.String())
	}
	if !tc.runner.called("wslview "+link) || tc.runner.called("xdg-open "+link) {
		t.Fatalf("calls %v", tc.runner.calls)
	}
}
