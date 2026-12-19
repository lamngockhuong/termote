//go:build !windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// desktopLinkSession runs `termote desktop-link --socket-dir dir` for a CLI
// whose saved config names port, and returns the app's yamux session on it.
func desktopLinkSession(t *testing.T, dir string, port int) *yamux.Session {
	t.Helper()
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: port, PasswordHash: testHash("secret")})
	in, inW := net.Pipe()
	outR, out := net.Pipe()
	tc.in, tc.out = bufio.NewReader(in), out
	done := make(chan error, 1)
	go func() { done <- tc.cmdDesktopLink([]string{"--socket-dir", dir}) }()
	rd := bufio.NewReader(outR)
	line, err := rd.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, desktopGreeting) {
		t.Fatalf("greeting %q, %v", line, err)
	}
	sess, err := yamux.Client(struct {
		io.Reader
		io.Writer
		io.Closer
	}{rd, inW, inW}, desktopLinkConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sess.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("desktop-link outlived its session")
		}
	})
	return sess
}

// Through one `termote desktop-link`, the app's connections reach the real
// server's desktop socket: unsigned requests get 401 as over TCP, the app
// pairs as a full device over it, can then grant, and reads the event feed.
func TestDesktopLinkEndToEnd(t *testing.T) {
	dir, port := socketTestServer(t, func(cfg *serveConfig) {
		cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	})
	sock := filepath.Join(dir, desktopSocketName(strconv.Itoa(port))+".sock")
	deadline := time.Now().Add(5 * time.Second)
	for {
		fi, err := os.Lstat(sock)
		if err == nil && fi.Mode().Type() == os.ModeSocket && fi.Mode().Perm() == 0o600 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the desktop socket %s never became 0600", sock)
		}
		time.Sleep(10 * time.Millisecond)
	}
	sess := desktopLinkSession(t, dir, port)
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Timeout: 5 * time.Second, Jar: jar, Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) { return sess.Open() },
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := "http://" + desktopSocketHost

	get := func(path string) *http.Response {
		t.Helper()
		resp, err := cl.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return resp
	}
	resp := get("/api/mux/snapshot")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unsigned snapshot over the desktop socket: %d", resp.StatusCode)
	}

	// The CLI makes the code over TCP with the password; the app redeems it.
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(port)+"/api/mux/devices/pair",
		strings.NewReader(`{"role":"full","name":"Desktop","validFor":0}`))
	req.SetBasicAuth("admin", "secret")
	req.Header.Set("Content-Type", "application/json")
	codeResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var made map[string]any
	json.NewDecoder(codeResp.Body).Decode(&made)
	codeResp.Body.Close()
	code, _ := made["code"].(string)
	if code == "" {
		t.Fatalf("pair code: %d %v", codeResp.StatusCode, made)
	}
	form, _ := http.NewRequest("POST", base+pairPath, strings.NewReader(url.Values{"code": {code}}.Encode()))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	form.Header.Set("Origin", base)
	form.Header.Set("Sec-Fetch-Site", "same-origin")
	paired, err := cl.Do(form)
	if err != nil {
		t.Fatal(err)
	}
	paired.Body.Close()
	if paired.StatusCode != http.StatusSeeOther {
		t.Fatalf("pair over the desktop socket: %d", paired.StatusCode)
	}

	resp = get("/api/mux/jobs")
	var jobs map[string]any
	json.NewDecoder(resp.Body).Decode(&jobs)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || jobs["canGrant"] != true {
		t.Errorf("jobs as the paired app: %d canGrant %v", resp.StatusCode, jobs["canGrant"])
	}

	feed := get(desktopEventsRoute)
	defer feed.Body.Close()
	line, err := bufio.NewReader(feed.Body).ReadString('\n')
	if feed.StatusCode != http.StatusOK || err != nil || !strings.Contains(line, `"kind":"hello"`) {
		t.Errorf("feed: %d %q %v", feed.StatusCode, line, err)
	}
}
