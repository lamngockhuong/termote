//go:build !production && !windows

package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder short enough for a socket's path (t.TempDir is not, on macOS).
func driveDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "termote-drive-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestDriveSocketIsReadOnce(t *testing.T) {
	t.Setenv(DriveSocketEnv, "/x/drive.sock")
	if got := DriveSocket(); got != "/x/drive.sock" {
		t.Fatalf("got %q", got)
	}
	if v, ok := os.LookupEnv(DriveSocketEnv); ok {
		t.Fatalf("the app's children would inherit %q", v)
	}
}

func TestDriveListensOnlyInAFolderOfOnesOwn(t *testing.T) {
	dir := driveDir(t)
	l, err := ListenDrive(filepath.Join(dir, "a.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	fi, err := os.Stat(filepath.Join(dir, "a.sock"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", fi.Mode(), err)
	}
	open := filepath.Join(dir, "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(open, link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	refused := []string{"a.sock", filepath.Join(dir, "a.sock"), filepath.Join(dir, "file"), filepath.Join(link, "b.sock"), filepath.Join(dir, "none", "b.sock")}
	for _, p := range refused {
		if l, err := ListenDrive(p); err == nil {
			l.Close()
			t.Errorf("listens on %s", p)
		}
	}
	// Another user may enter this one.
	if err := os.Chmod(open, 0o750); err != nil {
		t.Fatal(err)
	}
	if l, err := ListenDrive(filepath.Join(open, "b.sock")); err == nil {
		l.Close()
		t.Error("listens in a folder open to others")
	}
}

func TestDriveAnswers(t *testing.T) {
	l, err := ListenDrive(filepath.Join(driveDir(t), "d.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	release := make(chan struct{})
	d := &Drive{
		Eval: func(_ context.Context, body string) (string, error) {
			switch {
			case strings.Contains(body, "await (slow"):
				<-release
				return `"slow"`, nil
			case strings.Contains(body, "await (bad"):
				return "", errors.New("it threw")
			case strings.Contains(body, "await (odd"):
				return "undefined", nil
			}
			return `{"a":[1,"é"]}`, nil
		},
		Minimise: func() bool { return true },
		WebKit:   func() string { return "1.2" },
		Requests: &DriveRequests{},
	}
	go d.Serve(l)
	c, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	in := bufio.NewReader(c)
	ask := func(line string) { fmt.Fprintln(c, line) }
	want := func(line string) {
		t.Helper()
		got, err := in.ReadString('\n')
		if err != nil || strings.TrimSpace(got) != line {
			t.Fatalf("got %s (%v), want %s", got, err, line)
		}
	}
	// One that waits holds no other back.
	ask(`{"id":1,"method":"eval","expression":"slow"}`)
	ask(`{"id":2,"method":"eval","expression":"x"}`)
	want(`{"id":2,"result":{"a":[1,"é"]}}`)
	close(release)
	want(`{"id":1,"result":"slow"}`)
	ask(`{"id":3,"method":"eval","expression":"bad"}`)
	want(`{"id":3,"result":null,"error":"it threw"}`)
	ask(`{"id":4,"method":"eval","expression":"odd"}`)
	want(`{"id":4,"result":null,"error":"the page gave no JSON"}`)
	ask(`{"id":5,"method":"minimise"}`)
	want(`{"id":5,"result":true}`)
	ask(`{"id":6,"method":"info"}`)
	want(`{"id":6,"result":{"webkit":"1.2"}}`)
	ask(`{"id":7,"method":"requests"}`)
	want(`{"id":7,"result":{"bytes":0,"requests":0,"first":0,"apis":[]}}`)
	ask(`{"id":8,"method":"shell"}`)
	want(`{"id":8,"result":null,"error":"unknown method \"shell\""}`)
}

func TestDriveCountsThePagesRequests(t *testing.T) {
	q := &DriveRequests{}
	h := q.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The app rewrites a page route's path.
		r.URL.Path = "/"
		_, _ = w.Write([]byte("12345"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("67"))
	}))
	get := func(u string) { h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, u, nil)) }
	get("/api/mux/snapshot?a=1")
	get("/assets/index.js")
	get("/wails/runtime")
	c := q.Read(0, 0)
	if c.Requests != 2 || c.Bytes != 14 || len(c.APIs) != 1 || c.APIs[0][0] != "/api/mux/snapshot?a=1" || c.APIs[0][1] != int64(7) {
		t.Fatalf("got %+v", c)
	}
	// An answer that got lost is handed over again; one received is not.
	get("/api/mux/asks")
	if c = q.Read(0, 0); c.First != 0 || len(c.APIs) != 2 {
		t.Fatalf("got %+v", c)
	}
	if c = q.Read(2, 0); c.First != 2 || len(c.APIs) != 0 || c.Requests != 3 {
		t.Fatalf("got %+v", c)
	}
	// Ended after the window: left out.
	get("/api/mux/asks")
	if c = q.Read(2, 1); c.Requests != 3 || len(c.APIs) != 0 {
		t.Fatalf("got %+v", c)
	}
	if b, _ := json.Marshal(q.Read(99, 0)); !strings.Contains(string(b), `"apis":[]`) {
		t.Fatalf("got %s", b)
	}
}
