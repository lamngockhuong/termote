package main

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// passwordServer serves path requests on 127.0.0.1: 200 with body to a
// request with the password "secret" (or to any, when open), else 401. It
// records every path asked and whether any request carried a password.
type passwordServer struct {
	port int
	mu   sync.Mutex
	auth bool
	path []string
}

func newPasswordServer(t *testing.T, open bool, body string) *passwordServer {
	t.Helper()
	s := &passwordServer{}
	s.port = listen(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pass, ok := r.BasicAuth()
		s.mu.Lock()
		s.auth = s.auth || ok || r.Header.Get("Authorization") != ""
		s.path = append(s.path, r.URL.Path)
		s.mu.Unlock()
		if !open && pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(body))
	}))
	return s
}

func (s *passwordServer) gotPassword() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auth
}

func (s *passwordServer) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.path...)
}

// noLocalSocket makes the local socket unreachable, as with a socket that
// did not answer, and trusts every TCP listener.
func noLocalSocket(t *testing.T) {
	t.Helper()
	oldDial, oldOwner := dialLocalServer, listenerOwnerOf
	t.Cleanup(func() { dialLocalServer, listenerOwnerOf = oldDial, oldOwner })
	dialLocalServer = func(string, int) (net.Conn, error) { return nil, errors.New("no local socket") }
	listenerOwnerOf = func(int) listenerOwner { return listenerTrustedOwner }
}

// testedOSes are the systems the CLI's TCP fallback is checked on.
var testedOSes = []string{"linux", "darwin", "windows"}

// The CLI sends no password over TCP on any system: status reports a server
// that asks for one as running without an answering local socket, and one
// running without sign-in still answers there.
func TestStatusSendsNoPasswordOverTCP(t *testing.T) {
	for _, goos := range testedOSes {
		t.Run(goos, func(t *testing.T) {
			noLocalSocket(t)
			srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0"}`)
			tc := newTestCLI(t, goos)
			tc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("secret")})
			if code := tc.main([]string{"status"}); code != 0 || !strings.Contains(tc.stdout.String(), noSocketMsg) ||
				!strings.Contains(tc.stdout.String(), "Via: TCP (no password sent)") {
				t.Errorf("status: code %d\n%s", code, tc.stdout.String())
			}
			if r := tc.statusReport(&savedConfig{Port: srv.port, PasswordHash: testHash("secret")}, srv.port); !r.Running || r.Status != "no socket" || r.Via != transportTCP {
				t.Errorf("report = %+v", r)
			}
			if h, code, via := tc.fetchHealthVia(srv.port); code != healthNoSocket || h.Version != "" || via != transportTCP {
				t.Errorf("sign-in on: %d %+v %s", code, h, via)
			}
			if srv.gotPassword() {
				t.Fatal("a password went over TCP")
			}

			open := newPasswordServer(t, true, `{"status":"ok","version":"1.0.0"}`)
			if h, code, via := tc.fetchHealthVia(open.port); code != http.StatusOK || h.Version != "1.0.0" || via != transportTCP {
				t.Errorf("server without sign-in: %d %+v %s", code, h, via)
			}
			if open.gotPassword() {
				t.Error("a password went over TCP to a server without sign-in")
			}

			if _, code, _ := tc.fetchHealthVia(deadPort(t)); code != 0 {
				t.Errorf("nothing listening: code %d, want 0", code)
			}
		})
	}
}

// The health wait of start, restart and update gives up on a server that
// asks for the password over TCP, naming the local socket.
func TestHealthWaitWithoutLocalSocket(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0"}`)
	tc := newTestCLI(t, "linux")
	err := tc.waitForServer(srv.port, "1.0.0", 300*time.Millisecond, nil)
	if err == nil || !strings.Contains(err.Error(), noSocketMsg) || srv.gotPassword() {
		t.Fatalf("wait: %v, password sent %v", err, srv.gotPassword())
	}
}

// pair, devices and signins against the native server never use what TCP
// answers: a stopped server reads as not running, any other answer as the
// local socket that did not answer, and only health is asked, without a
// password.
func TestNativeDeviceCommandsSendNothingOverTCP(t *testing.T) {
	for _, goos := range testedOSes {
		t.Run(goos, func(t *testing.T) {
			noLocalSocket(t)
			srv := newPasswordServer(t, true, `{"devices":[]}`)
			tc := newTestCLI(t, goos)
			tc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("secret")})
			for _, args := range [][]string{{"devices"}, {"signins"}, {"pair"}} {
				if code, _, errOut := runDevCLI(tc, args...); code != 1 || !strings.Contains(errOut, noSocketMsg) {
					t.Errorf("%v: %d %q", args, code, errOut)
				}
			}
			for _, p := range srv.paths() {
				if p != "/api/mux/health" {
					t.Errorf("asked %s over TCP", p)
				}
			}
			if srv.gotPassword() {
				t.Error("a password went over TCP")
			}
			tc.saveConfig(savedConfig{Port: deadPort(t), PasswordHash: testHash("secret")})
			if code, _, errOut := runDevCLI(tc, "devices"); code != 1 || !strings.Contains(errOut, "not running") {
				t.Errorf("stopped server: %d %q", code, errOut)
			}
		})
	}
}

// A listener of another user is not believed: the server reads as not
// running, the panel offers no link and no start, and the sign-in link is
// not asked for.
func TestNativeWindowsForeignListenerNotBelieved(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, true, `{"status":"ok","version":"1.0.0"}`)
	listenerOwnerOf = func(int) listenerOwner { return listenerOtherOwner }
	tc := newTestCLI(t, "windows")
	tc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("secret")})
	if r := tc.statusReport(&savedConfig{Port: srv.port, PasswordHash: testHash("secret")}, srv.port); r.Running || r.Status != "untrusted listener" {
		t.Errorf("report = %+v", r)
	}
	panelKeys(tc, "ocs \x03")
	if code := tc.main([]string{"panel"}); code != 0 {
		t.Fatalf("panel code %d", code)
	}
	if out := tc.stdout.String(); !strings.Contains(out, untrustedListenerMsg) || strings.Contains(out, "s start") {
		t.Errorf("panel:\n%s", out)
	}
	for _, call := range tc.runner.calls {
		if !strings.HasPrefix(call, "schtasks /Query ") {
			t.Errorf("panel ran %q", call)
		}
	}
	if srv.gotPassword() {
		t.Error("a password went over TCP")
	}
}

// A native server that asks for the password over TCP: the panel says the
// local socket did not answer and offers no start, which would fail on the
// busy port.
func TestPanelWithoutLocalSocket(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0"}`)
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("secret")})
	panelKeys(tc, "s \x03")
	tc.main([]string{"panel"})
	if out := tc.stdout.String(); !strings.Contains(out, noSocketMsg) || strings.Contains(out, "s start") {
		t.Errorf("panel:\n%s", out)
	}
	if srv.gotPassword() {
		t.Error("a password went over TCP")
	}
}

// containerHealthExec fakes the container's socket-request: answer for every
// request, recording each argv; nothing reaches the container's TCP port.
func containerHealthExec(t *testing.T, answer string) *[][]string {
	t.Helper()
	var calls [][]string
	fakeContainerExec(t, func(_ []byte, name string, args ...string) ([]byte, []byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return []byte(answer), nil, nil
	})
	return &calls
}

// The saved container's port is not the native server's: status and the
// device commands reach the container through its runtime (exec), never
// over TCP, and send no password.
func TestContainerReachedThroughExec(t *testing.T) {
	for _, goos := range testedOSes {
		t.Run(goos, func(t *testing.T) {
			noLocalSocket(t)
			srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0","devices":[]}`)
			calls := containerHealthExec(t, `{"status":200,"body":{"status":"ok","version":"1.0.0","devices":[]}}`)
			tc := newTestCLI(t, goos)
			tc.runner.paths["docker"] = true
			saved := savedConfig{PasswordHash: testHash("native-pass"), Container: &containerConfig{Port: srv.port, PasswordHash: testHash("secret")}}
			tc.saveConfig(saved)
			if r := tc.statusReport(&saved, srv.port); !r.Running || r.Version != "1.0.0" || r.Via != transportExec {
				t.Errorf("container status report = %+v", r)
			}
			if code, _, errOut := runDevCLI(tc, "devices"); code != 0 {
				t.Errorf("devices against the container: %d %q", code, errOut)
			}
			if len(srv.paths()) != 0 || srv.gotPassword() {
				t.Errorf("the container's port was asked over TCP: %v, password %v", srv.paths(), srv.gotPassword())
			}
			want := []string{"docker", "exec", "-i", containerName, containerExe, "socket-request", http.MethodGet, "/api/mux/devices"}
			if len(*calls) == 0 || strings.Join((*calls)[len(*calls)-1], " ") != strings.Join(want, " ") {
				t.Errorf("exec calls %v, want last %v", *calls, want)
			}
		})
	}
}

// A container that runs an image from before socket-request is reported as
// such: it reads as running, and the device commands say to update it.
func TestOldContainerImage(t *testing.T) {
	fakeContainerExec(t, func([]byte, string, ...string) ([]byte, []byte, error) {
		return nil, []byte("Error: unknown command: socket-request\n"), errors.New("exit status 1")
	})
	tc := newTestCLI(t, "linux")
	tc.runner.paths["docker"] = true
	saved := savedConfig{Container: &containerConfig{Port: deadPort(t), PasswordHash: testHash("secret")}}
	tc.saveConfig(saved)
	if r := tc.statusReport(&saved, saved.Container.Port); !r.Running || r.Status != "old container" || r.Via != transportExec {
		t.Errorf("report = %+v", r)
	}
	if code, _, errOut := runDevCLI(tc, "devices"); code != 1 || !strings.Contains(errOut, oldContainerMsg) {
		t.Errorf("devices: %d %q", code, errOut)
	}
	if err := tc.waitForContainer("1.0.0", time.Second); err == nil || err.Error() != oldContainerMsg {
		t.Errorf("wait: %v", err)
	}
}

// Native and container saved on one port: once a native server is
// registered the port is the native server's, reached over its local socket
// (TCP without a password); without one it is the container's.
func TestSharedPortGoesToTheRegisteredNativeServer(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0"}`)
	calls := containerHealthExec(t, `{"status":200,"body":{"status":"ok","version":"2.0.0"}}`)
	tc := newTestCLI(t, "windows")
	tc.runner.paths["docker"] = true
	saved := savedConfig{Port: srv.port, PasswordHash: testHash("secret"), Container: &containerConfig{Port: srv.port}}
	tc.saveConfig(saved)
	if !tc.isContainerPort(&saved, srv.port) {
		t.Fatal("no native server registered: the port is not the container's")
	}
	if r := tc.statusReport(&saved, srv.port); !r.Running || r.Version != "2.0.0" || r.Via != transportExec {
		t.Errorf("container's: report = %+v", r)
	}
	tc.runner.outputs["schtasks /Query /TN Termote"] = "Termote"
	*calls = nil
	if tc.isContainerPort(&saved, srv.port) {
		t.Fatal("registered native server: the port is the container's")
	}
	if r := tc.statusReport(&saved, srv.port); !r.Running || r.Status != "no socket" || r.Via != transportTCP || len(*calls) != 0 {
		t.Errorf("native: report = %+v, exec %v", r, *calls)
	}
	if srv.gotPassword() {
		t.Error("a password went over TCP to the native server")
	}
	// Another port, or no container saved, is never the container's.
	if tc.isContainerPort(&saved, srv.port+1) || tc.isContainerPort(&savedConfig{Port: srv.port}, srv.port) || tc.isContainerPort(nil, srv.port) {
		t.Error("a port not the container's taken as its")
	}
}

// The sign-in link of the native server is not asked for over TCP: only
// health is probed, without a password.
func TestNativeLoginLinkNotAskedOverTCP(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, true, `{"token":"x"}`)
	tc := newTestCLI(t, "windows")
	tc.env["LOCALAPPDATA"] = t.TempDir()
	tc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("secret")})
	info := linkInfo{report: statusReport{Port: srv.port, Auth: true, Running: true}, url: "http://127.0.0.1:" + strconv.Itoa(srv.port) + "/"}
	if _, err := tc.loginLinkFile(info); err == nil || err.Error() != noSocketMsg {
		t.Errorf("login link: %v", err)
	}
	for _, p := range srv.paths() {
		if p != "/api/mux/health" {
			t.Errorf("asked %s over TCP", p)
		}
	}
	if srv.gotPassword() {
		t.Error("a password went over TCP")
	}
}

// container status reaches the container through exec, whatever its port
// is: an answer reads as running, an old image says to update it.
func TestContainerStatusThroughExec(t *testing.T) {
	noLocalSocket(t)
	srv := newPasswordServer(t, false, `{"status":"ok","version":"1.0.0"}`)
	cc := newContainerCLI(t)
	cc.goos = "windows"
	cc.runner.outputs["docker ps -a --filter name=^termote$ --format {{.Status}}\t{{.Image}}"] = "Up 1 minute\ttermote:1.0.0"
	cc.runner.outputs["schtasks /Query /TN Termote"] = "Termote"
	cc.saveConfig(savedConfig{Port: srv.port, PasswordHash: testHash("native-pass"), Container: &containerConfig{Port: srv.port, PasswordHash: testHash("secret")}})
	calls := containerHealthExec(t, `{"status":200,"body":{"status":"ok","version":"1.0.0"}}`)
	if code := cc.main([]string{"container", "status"}); code != 0 || !strings.Contains(cc.stdout.String(), "ok (v1.0.0)") || len(*calls) != 1 {
		t.Errorf("status: code %d, exec %v\n%s", code, *calls, cc.stdout.String())
	}
	if len(srv.paths()) != 0 {
		t.Fatalf("container status asked over TCP: %v", srv.paths())
	}

	cc.stdout.Reset()
	fakeContainerExec(t, func([]byte, string, ...string) ([]byte, []byte, error) {
		return nil, []byte("unknown command: socket-request"), errors.New("exit status 1")
	})
	if code := cc.main([]string{"container", "status"}); code != 1 || !strings.Contains(cc.stdout.String(), oldContainerMsg) {
		t.Errorf("old image: code %d\n%s", code, cc.stdout.String())
	}
}

// container up on Windows refuses the port of the registered native
// server: the CLI would take that port for the native server's.
func TestWindowsContainerUpRefusesNativeServicePort(t *testing.T) {
	noLocalSocket(t)
	cc := newContainerCLI(t)
	cc.goos = "windows"
	cc.runner.outputs["schtasks /Query /TN Termote"] = "Termote"
	port := freePort(t)
	cc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("shared-pass")})
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(port)}); code != 2 || !strings.Contains(cc.stderr.String(), "registered native server's") {
		t.Fatalf("up: %d\n%s%s", code, cc.stdout.String(), cc.stderr.String())
	}
	if cc.runArgs != nil {
		t.Errorf("the container ran: %v", cc.runArgs)
	}
	if saved, _ := cc.loadConfig(); saved.Container != nil {
		t.Errorf("container settings saved: %+v", saved.Container)
	}
}
