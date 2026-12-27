//go:build !production

package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The drive: how the performance measurement (scripts/perf/measure.mjs) runs
// JavaScript in the window of a development build on macOS and Linux, whose
// WebKit has no remote debugging port as WebView2 has. A Unix socket, opened
// only when DriveSocketEnv names one, takes one JSON object a line and
// answers each with one:
//
//	{"id":1,"method":"eval","expression":"1+1"}   {"id":1,"result":2}
//	{"id":2,"method":"minimise"}                  {"id":2,"result":true}
//	{"id":3,"method":"info"}                      {"id":3,"result":{...}}
//	{"id":4,"method":"requests","seen":0}         {"id":4,"result":{...}}
//
// This file is not in a release build (-tags production).

// DriveSocketEnv names the Unix socket a development build opens the drive on.
const DriveSocketEnv = "TERMOTE_DESKTOP_DRIVE_SOCKET"

const (
	// driveMaxLine bounds a request.
	driveMaxLine = 1 << 20
	// driveTimeout bounds one evaluation.
	driveTimeout = 5 * time.Minute
)

// Drive serves the drive's socket.
type Drive struct {
	// Eval runs an async function's body in the main window's page: the
	// string it returns.
	Eval func(ctx context.Context, body string) (string, error)
	// Minimise minimizes the main window: false when there is none.
	Minimise func() bool
	// WebKit is the engine's version.
	WebKit func() string
	// Requests counts what the page asked the app for.
	Requests *DriveRequests
}

// DriveSocket is the socket to open the drive on, "" for none. Reading it
// removes it from the environment, which the app's children inherit.
func DriveSocket() string {
	p := os.Getenv(DriveSocketEnv)
	_ = os.Unsetenv(DriveSocketEnv)
	return p
}

// ListenDrive listens on path, which only this user reaches: its folder must
// be the user's own and closed to everyone else (0700), and nothing may be
// there yet.
func ListenDrive(path string) (net.Listener, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("the drive's socket must be an absolute path")
	}
	if err := checkDriveDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("the drive's socket exists already")
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Serve answers l's connections until it closes.
func (d *Drive) Serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go d.serveConn(c)
	}
}

type driveRequest struct {
	ID         int64   `json:"id"`
	Method     string  `json:"method"`
	Expression string  `json:"expression"`
	Seen       int     `json:"seen"`
	Until      float64 `json:"until"`
}

type driveAnswer struct {
	ID     int64  `json:"id"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

func (d *Drive) serveConn(c net.Conn) {
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	in := bufio.NewScanner(c)
	in.Buffer(nil, driveMaxLine)
	for in.Scan() {
		var r driveRequest
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			return
		}
		// Each on its own: an evaluation may wait seconds for a promise.
		go func() {
			a := driveAnswer{ID: r.ID}
			res, err := d.answer(ctx, r)
			if err != nil {
				a.Error = err.Error()
			} else {
				a.Result = res
			}
			b, _ := json.Marshal(a)
			mu.Lock()
			defer mu.Unlock()
			_, _ = c.Write(append(b, '\n'))
		}()
	}
}

func (d *Drive) answer(ctx context.Context, r driveRequest) (any, error) {
	switch r.Method {
	case "eval":
		ctx, cancel := context.WithTimeout(ctx, driveTimeout)
		defer cancel()
		s, err := d.Eval(ctx, driveBody(r.Expression))
		if err != nil {
			return nil, err
		}
		if !json.Valid([]byte(s)) {
			return nil, errors.New("the page gave no JSON")
		}
		return json.RawMessage(s), nil
	case "minimise":
		return d.Minimise(), nil
	case "info":
		return map[string]string{"webkit": d.WebKit()}, nil
	case "requests":
		return d.Requests.Read(r.Seen, r.Until), nil
	}
	return nil, fmt.Errorf("unknown method %q", r.Method)
}

// driveBody is the body of the async function that evaluates expression, a
// promise awaited, and returns its value as JSON.
func driveBody(expression string) string {
	return "const v = await (" + expression + "\n); return JSON.stringify(v === undefined ? null : v)"
}

// DriveRequests counts the requests the page made to the app: WebKit keeps no
// resource timing for the app's own scheme, which a browser's page is counted
// with. Its answers have the shape of fetchCounter in
// scripts/perf/api-cost.mjs.
type DriveRequests struct {
	mu       sync.Mutex
	bytes    int64
	requests int
	first    int
	apis     [][4]any // url, bytes, ms, end (ms since the epoch)
	// pending are the requests not yet read, with every one's end.
	pending []driveEntry
}

type driveEntry struct {
	url     string
	bytes   int64
	ms, end float64
}

// DriveCounts is what Read hands over.
type DriveCounts struct {
	Bytes    int64    `json:"bytes"`
	Requests int      `json:"requests"`
	First    int      `json:"first"`
	APIs     [][4]any `json:"apis"`
}

// Middleware counts what goes through next. Wails' own calls (/wails/, the
// terminal's stream among them) are left out, as a browser's WebSocket is.
func (q *DriveRequests) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/wails/") {
			next.ServeHTTP(w, r)
			return
		}
		// Before next, which may change r.
		u := r.URL.RequestURI()
		start := time.Now()
		cw := &countingWriter{ResponseWriter: w}
		defer func() {
			end := time.Now()
			q.add(driveEntry{url: u, bytes: cw.n, ms: float64(end.Sub(start).Microseconds()) / 1000, end: float64(end.UnixMicro()) / 1000})
		}()
		next.ServeHTTP(cw, r)
	})
}

func (q *DriveRequests) add(e driveEntry) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = append(q.pending, e)
}

// Read sums the requests that ended since the last call and hands over the
// API's, each kept until a later call says it was received (seen). With until
// (ms since the epoch), those that ended after it are left out.
func (q *DriveRequests) Read(seen int, until float64) DriveCounts {
	q.mu.Lock()
	defer q.mu.Unlock()
	if n := min(seen-q.first, len(q.apis)); n > 0 {
		q.apis = append([][4]any(nil), q.apis[n:]...)
		q.first += n
	}
	for _, e := range q.pending {
		if until > 0 && e.end > until {
			continue
		}
		q.bytes += e.bytes
		q.requests++
		if strings.HasPrefix(e.url, "/api/") {
			q.apis = append(q.apis, [4]any{e.url, e.bytes, e.ms, e.end})
		}
	}
	q.pending = nil
	return DriveCounts{Bytes: q.bytes, Requests: q.requests, First: q.first, APIs: append([][4]any{}, q.apis...)}
}

// countingWriter counts the body written through it.
type countingWriter struct {
	http.ResponseWriter
	n int64
}

func (w *countingWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.n += int64(n)
	return n, err
}

// Flush: the proxy sends an event-like answer out as it comes.
func (w *countingWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

// Unwrap is for http.ResponseController.
func (w *countingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
