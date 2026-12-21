package main

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// desktop-link refuses what the app never passes, and fails with an error,
// writing nothing to stdout, when there is nothing to join: no saved config,
// or a server that is not running or whose socket another user holds.
func TestCmdDesktopLinkErrors(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if err := tc.cmdDesktopLink([]string{"extra"}); err == nil {
		t.Error("a positional argument was taken")
	}
	if err := tc.cmdDesktopLink([]string{"--socket-dir", "relative"}); err == nil {
		t.Error("a relative socket dir was taken")
	}
	if err := tc.cmdDesktopLink([]string{"--bogus"}); err == nil {
		t.Error("an unknown flag was taken")
	}
	if err := tc.cmdDesktopLink(nil); err == nil || !strings.Contains(err.Error(), "no native Termote here") {
		t.Errorf("without a saved config: %v", err)
	}
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")})
	old := dialDesktopServer
	t.Cleanup(func() { dialDesktopServer = old })
	var gotDir string
	var gotPort int
	dialDesktopServer = func(dir string, port int) (net.Conn, error) {
		gotDir, gotPort = dir, port
		return nil, errLocalServerUntrusted
	}
	err := tc.cmdDesktopLink([]string{"--socket-dir", "/fixed/run"})
	if err == nil || !strings.Contains(err.Error(), "not running here") || !strings.Contains(err.Error(), "another user") {
		t.Errorf("a socket of another user: %v", err)
	}
	if gotDir != "/fixed/run" || gotPort != 7680 {
		t.Errorf("dialled %q:%d, want the fixed dir and the saved port", gotDir, gotPort)
	}
	if err := tc.cmdDesktopLink(nil); err == nil || gotDir != tc.localSocketDir() {
		t.Errorf("default socket dir: %q (%v)", gotDir, err)
	}
	if tc.stdout.Len() != 0 {
		t.Errorf("desktop-link wrote to stdout on failure: %q", tc.stdout)
	}
}

// A saved config that cannot be read is reported, not taken for none.
func TestCmdDesktopLinkUnreadableConfig(t *testing.T) {
	tc := newTestCLI(t, "linux")
	writeFile(t, tc.configFile(), "port=\"x")
	if err := tc.cmdDesktopLink(nil); err == nil || strings.Contains(err.Error(), "no native Termote") {
		t.Errorf("unreadable config: %v", err)
	}
}

// A greeting that cannot be written (the app already gone) ends the link.
func TestCmdDesktopLinkGreetingWriteFails(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")})
	old := dialDesktopServer
	t.Cleanup(func() { dialDesktopServer = old })
	dialDesktopServer = func(string, int) (net.Conn, error) {
		a, _ := net.Pipe()
		return a, nil
	}
	outR, out := net.Pipe()
	outR.Close()
	tc.out = out
	if err := tc.cmdDesktopLink(nil); err == nil {
		t.Error("a failed greeting write was ignored")
	}
}

// linkApp runs desktop-link on pipes with dial in place of the desktop
// socket, reads the greeting, and returns the app's yamux session and the
// link's result.
func linkApp(t *testing.T, dial func(string, int) (net.Conn, error)) (*yamux.Session, chan error, io.Closer) {
	t.Helper()
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")})
	return linkAppCLI(t, tc, dial)
}

// linkAppCLI is linkApp on a CLI whose config the caller saved.
func linkAppCLI(t *testing.T, tc *testCLI, dial func(string, int) (net.Conn, error)) (*yamux.Session, chan error, io.Closer) {
	t.Helper()
	old := dialDesktopServer
	t.Cleanup(func() { dialDesktopServer = old })
	dialDesktopServer = dial
	in, inW := net.Pipe()
	outR, out := net.Pipe()
	tc.in, tc.out = bufio.NewReader(in), out
	done := make(chan error, 1)
	go func() { done <- tc.cmdDesktopLink(nil) }()
	rd := bufio.NewReader(outR)
	line, err := rd.ReadString('\n')
	if err != nil || line != desktopGreeting+"1.0.0\n" {
		t.Fatalf("greeting %q, %v", line, err)
	}
	conn := struct {
		io.Reader
		io.Writer
		io.Closer
	}{rd, inW, inW}
	sess, err := yamux.Client(conn, desktopLinkConfig())
	if err != nil {
		t.Fatal(err)
	}
	return sess, done, inW
}

// One link carries several connections at once, each joined to a
// connection of its own to the desktop socket, every byte both ways; a
// stream closed by the app gets the rest of the server's answer; the link
// ends with the app's session.
func TestCmdDesktopLinkMultiplexes(t *testing.T) {
	var dials atomic.Int32
	echo := func(string, int) (net.Conn, error) {
		dials.Add(1)
		mine, theirs := net.Pipe()
		go func() {
			defer theirs.Close()
			b, _ := io.ReadAll(io.LimitReader(theirs, 4))
			theirs.Write(append([]byte("echo:"), b...))
		}()
		return mine, nil
	}
	sess, done, _ := linkApp(t, echo)
	results := make(chan string, 3)
	for i := range 3 {
		go func() {
			st, err := sess.Open()
			if err != nil {
				results <- err.Error()
				return
			}
			defer st.Close()
			st.Write([]byte{'a' + byte(i), 'b', 'c', 'd'})
			b, _ := io.ReadAll(st)
			results <- string(b)
		}()
	}
	got := map[string]bool{}
	for range 3 {
		select {
		case r := <-results:
			got[r] = true
		case <-time.After(5 * time.Second):
			t.Fatal("a stream got no answer")
		}
	}
	for _, want := range []string{"echo:abcd", "echo:bbcd", "echo:cbcd"} {
		if !got[want] {
			t.Errorf("answers %v miss %q", got, want)
		}
	}
	// One dial checked the server before the greeting, one per stream.
	if n := dials.Load(); n != 4 {
		t.Errorf("%d dials, want 4", n)
	}
	sess.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("link ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the link outlived the app's session")
	}
}

// The app half-closes a stream after its request: the server's answer,
// sent only once the request ended, still comes back (joinConn's
// CloseWrite).
func TestCmdDesktopLinkHalfClose(t *testing.T) {
	var n atomic.Int32
	dial := func(string, int) (net.Conn, error) {
		c, s := net.Pipe()
		if n.Add(1) == 1 {
			return c, nil
		}
		hc := &halfCloseConn{Conn: c, closed: make(chan struct{})}
		go func() {
			defer s.Close()
			io.ReadFull(s, make([]byte, 3))
			<-hc.closed
			s.Write([]byte("answer"))
		}()
		return hc, nil
	}
	sess, done, _ := linkApp(t, dial)
	st, err := sess.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Write([]byte("req"))
	st.Close()
	if b, err := io.ReadAll(st); err != nil || string(b) != "answer" {
		t.Errorf("answer after the app's close: %q %v", b, err)
	}
	sess.Close()
	<-done
}

// halfCloseConn reports a CloseWrite by closing its channel.
type halfCloseConn struct {
	net.Conn
	closed chan struct{}
}

func (c *halfCloseConn) CloseWrite() error {
	close(c.closed)
	return nil
}

// A stream whose dial fails is closed unanswered; the link goes on serving
// the others.
func TestCmdDesktopLinkStreamDialFails(t *testing.T) {
	var n atomic.Int32
	dial := func(string, int) (net.Conn, error) {
		switch n.Add(1) {
		case 1:
			a, _ := net.Pipe()
			return a, nil
		case 2:
			return nil, errors.New("server gone")
		}
		mine, theirs := net.Pipe()
		go func() {
			theirs.Write([]byte("ok"))
			theirs.Close()
		}()
		return mine, nil
	}
	sess, done, _ := linkApp(t, dial)
	st, err := sess.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Write([]byte("x"))
	if b, _ := io.ReadAll(st); len(b) != 0 {
		t.Errorf("a failed dial answered %q", b)
	}
	st2, err := sess.Open()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(st2); string(b) != "ok" {
		t.Errorf("the next stream got %q", b)
	}
	sess.Close()
	<-done
}

// The server came back on another port while the link ran (a restart with
// --port, or a port that moved): a stream whose dial fails on the port the
// link started with reads the saved config again and dials the new port's
// socket, and the streams after it go there at once.
func TestCmdDesktopLinkFollowsPortChange(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: 7682, PasswordHash: testHash("secret")})
	var mu sync.Mutex
	live := 7682
	var dialled []int
	dial := func(_ string, port int) (net.Conn, error) {
		mu.Lock()
		dialled = append(dialled, port)
		up := port == live
		mu.Unlock()
		if !up {
			return nil, errors.New("no such socket")
		}
		mine, theirs := net.Pipe()
		go func() {
			theirs.Write([]byte(strconv.Itoa(port)))
			theirs.Close()
		}()
		return mine, nil
	}
	sess, done, _ := linkAppCLI(t, tc, dial)
	read := func() string {
		st, err := sess.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		b, _ := io.ReadAll(st)
		return string(b)
	}
	if got := read(); got != "7682" {
		t.Fatalf("before the change: %q", got)
	}
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")})
	mu.Lock()
	live = 7680
	dialled = nil
	mu.Unlock()
	if got := read(); got != "7680" {
		t.Errorf("after the port changed: %q, want the new port's server", got)
	}
	if got := read(); got != "7680" {
		t.Errorf("the next stream: %q", got)
	}
	mu.Lock()
	if want := []int{7682, 7680, 7680}; !slices.Equal(dialled, want) {
		t.Errorf("dialled %v, want %v", dialled, want)
	}
	mu.Unlock()
	sess.Close()
	<-done
}

// A failed dial with the port unchanged, or a config that cannot be read
// any more, is not retried: the stream closes unanswered, as before.
func TestCmdDesktopLinkDialFailsSamePort(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.saveConfig(savedConfig{Port: 7682, PasswordHash: testHash("secret")})
	var n atomic.Int32
	dial := func(string, int) (net.Conn, error) {
		if n.Add(1) == 1 {
			a, _ := net.Pipe()
			return a, nil
		}
		return nil, errors.New("server gone")
	}
	sess, done, _ := linkAppCLI(t, tc, dial)
	for _, broken := range []bool{false, true} {
		if broken {
			// A directory in its place: reading it fails.
			if err := os.Remove(tc.configFile()); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(tc.configFile(), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		before := n.Load()
		st, err := sess.Open()
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(st); len(b) != 0 {
			t.Errorf("a failed dial answered %q", b)
		}
		if d := n.Load() - before; d != 1 {
			t.Errorf("broken config %v: %d dials, want 1", broken, d)
		}
	}
	sess.Close()
	<-done
}

// stdioConn closes what can be closed and leaves the rest.
func TestStdioConnClose(t *testing.T) {
	a, b := net.Pipe()
	c := stdioConn{in: strings.NewReader("x"), out: a}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(make([]byte, 1)); err == nil {
		t.Error("stdout was not closed")
	}
	r, w := net.Pipe()
	c = stdioConn{in: r, out: io.Discard}
	c.Close()
	if _, err := w.Write([]byte("x")); err == nil {
		t.Error("stdin was not closed")
	}
}
