package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// The pipe takes the CLI's request without the password, a second server
// on the port cannot take the name, and a pipe served by another user is
// never used.
func TestLocalPipe(t *testing.T) {
	const port = 47913
	ln, cleanup, err := openLocalSocket("", strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Host != localSocketHost {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"status":"ok","version":"9.9.9"}`))
	})}
	go srv.Serve(ln)
	defer srv.Close()

	if _, _, err := openLocalSocket("", strconv.Itoa(port)); err == nil {
		t.Error("a second pipe of the same name was created")
	}
	c, err := dialLocalServerOS("", port)
	if err != nil {
		t.Fatalf("own pipe: %v", err)
	}
	c.Close()
	tc := newTestCLI(t, "windows")
	if h, code, via := tc.fetchHealthVia(port, "admin", "secret"); code != http.StatusOK || via != transportSocket || h.Version != "9.9.9" {
		t.Fatalf("health over the pipe: %d %s %+v", code, via, h)
	}

	old := pipeOwner
	defer func() { pipeOwner = old }()
	everyone, _ := windows.CreateWellKnownSid(windows.WinWorldSid)
	pipeOwner = func(windows.Handle) (*windows.SID, error) { return everyone, nil }
	if _, err := dialLocalServerOS("", port); !errors.Is(err, errLocalServerUntrusted) {
		t.Errorf("pipe of another user: %v, want errLocalServerUntrusted", err)
	}
	pipeOwner = func(windows.Handle) (*windows.SID, error) { return nil, windows.ERROR_ACCESS_DENIED }
	if _, err := dialLocalServerOS("", port); !errors.Is(err, errLocalServerUntrusted) {
		t.Errorf("pipe whose owner cannot be read: %v, want errLocalServerUntrusted", err)
	}
	system, _ := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	pipeOwner = func(windows.Handle) (*windows.SID, error) { return system, nil }
	c, err = dialLocalServerOS("", port)
	if err != nil {
		t.Errorf("pipe owned by SYSTEM: %v", err)
	} else {
		c.Close()
	}
}

// A pipe of the server's name and ACL, served by a process of the current
// user but owned by someone else (the Administrators group, which only an
// elevated process can name), is refused: the owner of the pipe object
// decides, not the user of the process serving it.
func TestLocalPipeOwnedByAnother(t *testing.T) {
	const port = 47914
	name, err := localPipeName(strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := u.User.Sid.String()
	ln, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "O:BAD:P(A;;GA;;;" + sid + ")(A;;GA;;;SY)"})
	if err != nil {
		t.Skipf("cannot make a pipe owned by Administrators (not elevated): %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if c, err := dialLocalServerOS("", port); !errors.Is(err, errLocalServerUntrusted) {
		if c != nil {
			c.Close()
		}
		t.Errorf("pipe owned by Administrators: %v, want errLocalServerUntrusted", err)
	}
}

// A pipe name another user made first (here a pipe this process cannot
// open, as another user's would be) moves the server to a name with a
// random part, written in the socket dir where the CLI finds it; a second
// server on the port opens none, and the usual name is taken back, with the
// file removed, once it is free.
func TestLocalPipeNameTaken(t *testing.T) {
	const port = 47915
	dir := t.TempDir()
	name, err := localPipeName(strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	squat, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)"})
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	ln, cleanup, err := openLocalSocket(dir, strconv.Itoa(port))
	if err != nil {
		squat.Close()
		t.Fatalf("name taken: %v", err)
	}
	if !strings.Contains(logs.String(), "audit: local pipe name taken") {
		t.Errorf("no audit line: %q", logs.String())
	}
	alt := pipeNameFromFile(dir, strconv.Itoa(port))
	if !strings.HasPrefix(alt, name+"-") || ln.Addr().String() != alt {
		t.Fatalf("name file %q, listening on %s", alt, ln.Addr())
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"ok","version":"9.9.9"}`))
	})}
	go srv.Serve(ln)
	c, err := dialLocalServerOS(dir, port)
	if err != nil {
		t.Fatalf("pipe of the name file: %v", err)
	}
	c.Close()
	if _, err := dialLocalServerOS("", port); err == nil {
		t.Error("the taken pipe was used")
	}
	if _, _, err := openLocalSocket(dir, strconv.Itoa(port)); !errors.Is(err, errLocalSocketBusy) {
		t.Errorf("second server = %v, want errLocalSocketBusy", err)
	}
	file := pipeNameFile(dir, strconv.Itoa(port))
	for _, junk := range []string{name, name + "-xyz", `\\.\pipe\other-` + strings.Repeat("a", 32)} {
		os.WriteFile(file, []byte(junk), 0o600)
		if got := pipeNameFromFile(dir, strconv.Itoa(port)); got != "" {
			t.Errorf("name file %q read as %q", junk, got)
		}
	}
	os.WriteFile(file, []byte(alt), 0o600)
	srv.Close()
	cleanup()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("name file left: %v", err)
	}
	squat.Close()
	os.WriteFile(file, []byte(alt), 0o600) // as a server that died left it
	ln, cleanup, err = openLocalSocket(dir, strconv.Itoa(port))
	if err != nil {
		t.Fatalf("name free again: %v", err)
	}
	defer cleanup()
	defer ln.Close()
	if ln.Addr().String() != name {
		t.Errorf("listening on %s, want %s", ln.Addr(), name)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("stale name file left: %v", err)
	}
}

// A name file that cannot be written leaves the server without the pipe,
// never on a name no client could find.
func TestLocalPipeNameFileUnwritable(t *testing.T) {
	const port = 47916
	dir := t.TempDir()
	name, err := localPipeName(strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	squat, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)"})
	if err != nil {
		t.Fatal(err)
	}
	defer squat.Close()
	if err := os.Mkdir(pipeNameFile(dir, strconv.Itoa(port)), 0o700); err != nil {
		t.Fatal(err)
	}
	if ln, _, err := openLocalSocket(dir, strconv.Itoa(port)); err == nil {
		ln.Close()
		t.Error("opened with a name file that cannot be written")
	}
}
