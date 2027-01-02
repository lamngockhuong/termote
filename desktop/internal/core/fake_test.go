package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// The tests run this binary again as a fake `termote desktop-link`
// (fakeLinkEnv names its mode): it writes the greeting, then serves
// fakeServer on every stream of the yamux session over its stdio, as the
// real link joins each stream to the server's desktop socket.

const fakeLinkEnv = "CORE_FAKE_LINK"

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeLinkEnv); mode != "" {
		runFakeLink(mode)
		return
	}
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdout.Close() }

func runFakeLink(mode string) {
	switch mode {
	case "fail":
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "[ERROR] the Termote server is not running here: dial unix: no such file")
		os.Exit(1)
	case "never-started", "warn-never-started":
		// The words of server/cli_desktop_link.go without a saved config.
		if mode == "warn-never-started" {
			fmt.Fprintln(os.Stderr, "wsl: a warning about the network")
		}
		fmt.Fprintln(os.Stderr, "[ERROR] no native Termote here: run 'termote start' on this machine first")
		os.Exit(1)
	case "warn-fail":
		// wsl.exe may warn before the link's own line.
		fmt.Fprintln(os.Stderr, "wsl: a warning about the network")
		fmt.Fprintln(os.Stderr, "[ERROR] the Termote server is not running here: dial unix: no such file")
		os.Exit(1)
	case "nogreet":
		fmt.Println("hello")
		os.Exit(0)
	case "quiet-fail":
		os.Exit(3)
	case "hold":
		// A running copy of the app, whose file the update renames.
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "primary-hold":
		// The running copy of the app: the primary, which notes each
		// window shown.
		dir := os.Getenv("CORE_FAKE_APP_DIR")
		l, err := OpenInstanceLock(dir)
		if err != nil || l.Claim("") != ClaimPrimary {
			os.Exit(2)
		}
		_ = l.ServeShow(func() bool {
			f, _ := os.OpenFile(filepath.Join(dir, "shown"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
			f.WriteString("x")
			f.Close()
			return true
		})
		time.Sleep(30 * time.Second)
		// Its file closes, and the lock goes, once l is collected
		runtime.KeepAlive(l)
		os.Exit(0)
	case "primary-launch":
		// Another launch: 0 once the running copy showed its window.
		l, err := OpenInstanceLock(os.Getenv("CORE_FAKE_APP_DIR"))
		if err != nil {
			os.Exit(2)
		}
		got := l.Claim("")
		l.Close()
		if got == ClaimShown {
			os.Exit(0)
		}
		os.Exit(3 + int(got))
	case "self-app":
		// A new copy of the app that comes up: its word, then it stays.
		decide(os.Getenv("CORE_FAKE_APP_DIR"), os.Getenv(NonceEnv), resultOK)
		time.Sleep(2 * time.Second)
		os.Exit(0)
	case "old", "old-newer":
		// A Termote without desktop-link: its whole help on stdout (about
		// 11 KB, more than a Windows pipe holds), then the refusal on
		// stderr, as server/cli.go does.
		v := map[string]string{"old": "2.37.0", "old-newer": "2.39.0"}[mode]
		fmt.Println("Termote v" + v + " - Terminal + Remote")
		for range 200 {
			fmt.Println("  start [options]      Save the options, register the service and start it")
		}
		fmt.Fprintln(os.Stderr, "[ERROR] unknown command: desktop-link")
		os.Exit(2)
	case "hang":
		// Serves, and does not end when its session does.
		fmt.Print(linkGreeting + "9.9.9\n")
		cfg := yamux.DefaultConfig()
		cfg.LogOutput = io.Discard
		sess, _ := yamux.Server(stdio{}, cfg)
		go func() { _ = http.Serve(sess, fakeServer()) }()
		time.Sleep(time.Minute)
		os.Exit(0)
	case "slow":
		time.Sleep(500 * time.Millisecond)
	case "silent":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "then-silent":
		// It greets until its marker exists, then as "silent".
		if _, err := os.Stat(filepath.Join(os.Getenv("CORE_FAKE_APP_DIR"), "silent")); err == nil {
			time.Sleep(time.Minute)
			os.Exit(0)
		}
	}
	version := "9.9.9"
	switch mode {
	case "v2.38":
		version = "2.38.0"
	case "bad-version":
		version = "<b>9.9</b>"
	}
	// The server under "outlived" is gone while its marker exists: a start
	// says so, and a link that runs closes each stream unanswered.
	gone := func() bool {
		_, err := os.Stat(filepath.Join(os.Getenv("CORE_FAKE_APP_DIR"), "gone"))
		return mode == "outlived" && err == nil
	}
	if gone() {
		fmt.Fprintln(os.Stderr, "[ERROR] the Termote server is not running here: dial unix: no such file")
		os.Exit(1)
	}
	fmt.Print(linkGreeting + version + "\n")
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	sess, err := yamux.Server(stdio{}, cfg)
	if err != nil {
		os.Exit(2)
	}
	if mode == "once" {
		// Serves one connection, then ends: the app must start it again.
		c, err := sess.Accept()
		if err != nil {
			os.Exit(0)
		}
		srv := &http.Server{Handler: fakeServer()}
		go srv.Serve(&oneListener{c: c, sess: sess})
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}
	served := fakeServer()
	_ = http.Serve(goneListener{sess, gone}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gone() {
			// The connections open then end with the server too.
			panic(http.ErrAbortHandler)
		}
		served.ServeHTTP(w, r)
	}))
	os.Exit(0)
}

// goneListener closes the streams accepted while the server is gone, as
// desktop-link does when its dial fails.
type goneListener struct {
	net.Listener
	gone func() bool
}

func (l goneListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || !l.gone() {
			return c, err
		}
		c.Close()
	}
}

// oneListener hands out one connection, then blocks until the session ends.
type oneListener struct {
	c    net.Conn
	sess *yamux.Session
	done bool
	mu   sync.Mutex
}

func (l *oneListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.done {
		l.mu.Unlock()
		<-l.sess.CloseChan()
		return nil, errors.New("closed")
	}
	l.done = true
	l.mu.Unlock()
	return l.c, nil
}
func (l *oneListener) Close() error   { return nil }
func (l *oneListener) Addr() net.Addr { return l.sess.Addr() }

// fakeSnapshot is the snapshot fakeServer answers.
const fakeSnapshot = `{"groups":[
 {"id":"$1","name":"proj","tabs":[{"id":"@0","name":"other","panes":[]},{"id":"@1","name":"main","panes":[{"id":"%1","name":"","agent":{"name":"Claude Code","status":"working"}},{"id":"%2","name":"reviewer"}]}]},
 {"id":"$2","name":"secret","tabs":[{"id":"@2","name":"work","panes":[{"id":"%3","agent":{"name":"Codex","status":"working"}}]}]},
 {"id":"$3","name":"secret-wt","worktree":{"parent":"$2"},"tabs":[{"id":"@3","name":"wt","panes":[{"id":"%4"}]}]}
]}`

// fakeServer stands in for the server behind the desktop socket.
func fakeServer() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"method": r.Method, "path": r.URL.Path, "query": r.URL.RawQuery, "host": r.Host,
			"cookie": r.Header.Get("Cookie"), "origin": r.Header.Get("Origin"),
			"site": r.Header.Get("Sec-Fetch-Site"), "token": r.Header.Get(TokenHeader),
			"referer": r.Header.Get("Referer"), "body": string(body),
		})
	})
	mux.HandleFunc("/api/setcookie", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		c := &http.Cookie{Name: q.Get("name"), Value: q.Get("value"), Path: "/"}
		fmt.Sscan(q.Get("maxage"), &c.MaxAge)
		http.SetCookie(w, c)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/cached", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		_, _ = io.WriteString(w, "cached")
	})
	mux.HandleFunc("/api/redirect", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://termote.desktop/elsewhere?x=1")
		w.WriteHeader(http.StatusFound)
	})
	// An HTML preview whose headers would loosen the frame: the app sets
	// its own. path=missing.html is refused with words of the server's.
	htmlPreview := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") == "missing.html" {
			http.Error(w, `{"error":"secret server words","code":"not_found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Security-Policy", "script-src *")
		w.Header().Set("X-Frame-Options", "ALLOWALL")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<p>page:"+r.URL.Query().Get("path")+":"+r.URL.Query().Get("scripts")+":"+r.Header.Get("Cookie")+"</p>")
	}
	mux.HandleFunc("/api/mux/panes/{id}/files/html", htmlPreview)
	mux.HandleFunc("/api/machines/0123456789abcdef/mux/panes/{id}/files/html", htmlPreview)
	mux.HandleFunc("/api/mux/panes/{id}/files/open-local", fakeOpenLocal)
	mux.HandleFunc("/api/file", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "file-content:"+r.URL.Query().Get("p")+":"+r.Header.Get("Cookie"))
	})
	mux.HandleFunc("/api/mux/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","version":"9.9.9"}`)
	})
	mux.HandleFunc("/api/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("peek") != "1" {
			http.Error(w, "no peek", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, fakeSnapshot)
	})
	mux.HandleFunc("/api/machines/0123456789abcdef/mux/snapshot", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, fakeSnapshot)
	})
	// The device list answers only a full session: the role the app's
	// cookie stands for.
	mux.HandleFunc("/api/mux/devices", func(w http.ResponseWriter, r *http.Request) {
		switch cookie := r.Header.Get("Cookie"); {
		case strings.Contains(cookie, "termote_dev=view"):
			http.Error(w, "view only", http.StatusForbidden)
		case strings.Contains(cookie, "termote_dev=noauth"):
			http.Error(w, "unsupported", http.StatusNotImplemented)
		case strings.Contains(cookie, "termote_dev=teapot"):
			http.Error(w, "teapot", http.StatusTeapot)
		case strings.Contains(cookie, "termote_dev="):
			_, _ = io.WriteString(w, `{"devices":[]}`)
		default:
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
	})
	// Jobs: one with no workspace, one in "secret", one moved to the
	// worktree of "secret", one whose workspace is gone. The second
	// machine answers no snapshot.
	jobs := func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"jobs":[{"id":"aaaaaaaaaaaaaaaa","title":"Fix the\u200b login"},
 {"id":"cccccccccccccccc","title":"Ship secret","workspace":"$2"},
 {"id":"dddddddddddddddd","title":"Tidy secret","workspace":"$1","workspaceNow":"$3"},
 {"id":"eeeeeeeeeeeeeeee","title":"Old work","workspace":"$9"}]}`)
	}
	mux.HandleFunc("/api/mux/jobs", jobs)
	mux.HandleFunc("/api/machines/0123456789abcdef/mux/jobs", jobs)
	mux.HandleFunc("/api/machines/fedcba9876543210/mux/jobs", jobs)
	// A blocked pane's dialog and session (notify_answer.go): a permission
	// dialog; in mode hangprompt the dialog's read never ends. The answer
	// takes the refusal of the dialog read from a notification.
	mux.HandleFunc("/api/mux/panes/{id}/agent/prompt", func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv(fakeLinkEnv) == "hangprompt" {
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, `{"prompt":{"promptId":"p1","kind":"permission","title":"Bash command","body":"touch x",
 "options":[{"index":1,"label":"Yes"},{"index":2,"label":"Yes, and don't ask again"},{"index":3,"label":"No"}]}}`)
	})
	mux.HandleFunc("/api/mux/panes/{id}/agent/transcript", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"agent":"claude","sessionId":"s1","cursor":"c"}`)
	})
	mux.HandleFunc("/api/mux/panes/{id}/agent/answer", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PromptID string `json:"promptId"`
			Choice   int    `json:"choice"`
			Via      string `json:"via"`
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != serverOrigin ||
			json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, `{"error":"bad","code":"invalid_request"}`, http.StatusBadRequest)
			return
		}
		if body.PromptID != "p1" || body.Choice != 3 || body.Via != "notification" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"no","code":"answer_not_allowed"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// A done notification's reply: "draft" finds a draft in the agent's
	// box; anything but the text, the cursor and via is refused.
	mux.HandleFunc("/api/mux/panes/{id}/agent/message", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != serverOrigin ||
			json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 3 || body["cursor"] != "c" || body["via"] != "notification" {
			http.Error(w, `{"error":"bad","code":"invalid_request"}`, http.StatusBadRequest)
			return
		}
		if body["text"] == "draft" {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"draft","code":"input_has_draft"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/mux/desktop/events", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Cookie"), "termote_dev=") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		for _, line := range []string{
			`{"seq":4,"kind":"hello"}`,
			`not json`,
			`{"seq":5,"kind":"blocked","groupId":"$1","tabId":"@1","paneId":"%1"}`,
			`{"seq":7,"kind":"done","groupId":"$2","tabId":"@2","paneId":"%3","workedMs":1000}`,
			`{"seq":8,"kind":"settings"}`,
			`{"seq":9,"kind":"done","groupId":"$1","tabId":"@1","paneId":"%1","machineId":"0123456789abcdef"}`,
		} {
			_, _ = io.WriteString(w, line+"\n")
			w.(http.Flusher).Flush()
		}
		<-r.Context().Done()
	})
	mux.HandleFunc("/pair", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Method != http.MethodPost || r.Header.Get("Origin") != serverOrigin || r.Host != serverHost {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		switch r.PostForm.Get("code") {
		case "GOOD":
			// A typed code names the device as automatic pairing does
			// (fakePairNameEnv: the name the test stubbed in the app's
			// process; else this process's, the same computer), unless
			// the page named it.
			want := os.Getenv(fakePairNameEnv)
			if want == "" {
				want = appDeviceName()
			}
			if n := r.PostForm.Get("name"); n != want && n != "Laptop" {
				http.Error(w, "no name", http.StatusBadRequest)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "termote_dev", Value: "dev1", Path: "/", MaxAge: 3600, HttpOnly: true})
			http.Redirect(w, r, "/", http.StatusSeeOther)
		case "AAAAA-11111":
			http.SetCookie(w, &http.Cookie{Name: "termote_dev", Value: "auto1", Path: "/", MaxAge: 3600, HttpOnly: true})
			http.Redirect(w, r, "/", http.StatusSeeOther)
		case "CCCCC-11111":
			w.WriteHeader(http.StatusConflict)
		case "BUSY":
			w.WriteHeader(http.StatusTooManyRequests)
		case "CONFLICT":
			w.WriteHeader(http.StatusConflict)
		case "NA":
			w.WriteHeader(http.StatusNotImplemented)
		case "ERR":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("username") == "admin" && r.PostForm.Get("password") == "pw" && r.PostForm.Get("next") == "/" {
			http.SetCookie(w, &http.Cookie{Name: "termote_session", Value: "s1", Path: "/"})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	stream := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("refuse") == "1" {
			http.SetCookie(w, &http.Cookie{Name: "termote_dev", MaxAge: -1, Path: "/"})
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Origin") != serverOrigin || !strings.Contains(r.Header.Get("Cookie"), "termote_dev=dev1") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"pane":"`+r.URL.Query().Get("pane")+`"}`))
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText && string(data) == "close" {
				_ = c.Close(4001, "bye")
				return
			}
			_ = c.Write(ctx, typ, append([]byte("echo:"), data...))
		}
	}
	mux.HandleFunc("/api/mux/stream", stream)
	mux.HandleFunc("/api/machines/0123456789abcdef/mux/stream", stream)
	return mux
}

// fakeLinkArgv runs this test binary as the fake link in mode.
func fakeLinkArgv(t *testing.T) []string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return []string{exe, "-test.run=^$"}
}

// fakePairNameEnv tells the fake the device name a typed code must come
// with, when the test stubbed the app's hostname.
const fakePairNameEnv = "TERMOTE_FAKE_PAIR_NAME"

func fakeLinkEnvFor(mode string) []string {
	return append(os.Environ(), fakeLinkEnv+"="+mode)
}

// newFakeBackend is a backend whose link is the fake in mode, with its
// cookies in a temp dir.
func newFakeBackend(t *testing.T, mode string) *Backend {
	t.Helper()
	link := NewLink(fakeLinkArgv(t), fakeLinkEnvFor(mode))
	b := NewBackend(NativeTarget("termote"), link, OpenCookieStore(filepath.Join(t.TempDir(), "cookies.json")))
	t.Cleanup(b.Close)
	return b
}

// fakeStream is a Wails stream connection driven by a test: the page's
// frames go in with put, Go's come out of sent.
type fakeStream struct {
	ctx    context.Context
	cancel context.CancelFunc
	in     chan []byte
	sent   chan []byte
	closed chan struct{}
	once   sync.Once
	// sends is how many frames Send takes before it fails; < 0 never.
	sends int
}

func newFakeStream() *fakeStream {
	ctx, cancel := context.WithCancel(context.Background())
	return &fakeStream{ctx: ctx, cancel: cancel, in: make(chan []byte, 16), sent: make(chan []byte, 64), closed: make(chan struct{}), sends: -1}
}

func (s *fakeStream) Context() context.Context { return s.ctx }

func (s *fakeStream) Receive() ([]byte, error) {
	select {
	case f := <-s.in:
		return f, nil
	case <-s.ctx.Done():
		return nil, errors.New("closed")
	}
}

func (s *fakeStream) Send(b []byte) error {
	select {
	case <-s.ctx.Done():
		return errors.New("closed")
	default:
	}
	if s.sends == 0 {
		return errors.New("send failed")
	}
	if s.sends > 0 {
		s.sends--
	}
	s.sent <- b
	return nil
}

func (s *fakeStream) Close() error {
	s.once.Do(func() {
		s.cancel()
		close(s.closed)
	})
	return nil
}

func (s *fakeStream) put(b []byte) { s.in <- b }

// next is the next frame Go sent, failing after a few seconds.
func (s *fakeStream) next(t *testing.T) []byte {
	t.Helper()
	select {
	case f := <-s.sent:
		return f
	case <-time.After(10 * time.Second):
		t.Fatal("no frame from the relay")
		return nil
	}
}

// readLines reads r's lines for a test.
func readLines(r io.Reader) []string {
	var out []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

// fakeOpenLocal answers files/open-local by the pane's id: "ok" the item
// at fakeOpenAbs, its path telling what the request carried (query, body,
// method, Content-Type, Origin); the others each a refusal or a broken
// answer.
func fakeOpenLocal(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	switch r.PathValue("id") {
	case "ok":
		seen := r.Method + " " + r.Header.Get("Content-Type") + " " + r.Header.Get("Origin") + " " + r.URL.RawQuery + " " + string(body)
		_ = json.NewEncoder(w).Encode(map[string]string{"path": seen, "abs": fakeOpenAbs, "kind": "file", "id": "1:2"})
	case "sensitive":
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code":"sensitive","error":"no"}`)
	case "moved":
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"code":"root_changed","error":"moved","root":"/new/root","extra":"dropped"}`)
	case "wsl":
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = io.WriteString(w, `{"code":"unavailable"}`)
	case "weird":
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, `{"code":"Not A Code!"}`)
	case "redirect":
		w.WriteHeader(http.StatusFound)
	case "relative":
		_, _ = io.WriteString(w, `{"path":"a","abs":"a.txt","kind":"file","id":"1:2"}`)
	default:
		_, _ = io.WriteString(w, `not json`)
	}
}
