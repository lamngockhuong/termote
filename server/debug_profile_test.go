package main

import (
	"bytes"
	"net/http"
	"runtime/pprof"
	"testing"
	"time"
)

// gzipMagic starts every pprof protobuf profile.
var gzipMagic = []byte{0x1f, 0x8b}

// Over TCP, signed in with the password, the route does not exist: only the
// CLI over the local socket gets a profile.
func TestDebugProfileOnlyOnLocalSocket(t *testing.T) {
	h, _ := newSigninServer(t, true)
	if rec := serve(h, apiRequest("GET", debugProfileRoute+"?kind=heap", "")); rec.Code != http.StatusNotFound {
		t.Fatalf("over TCP with the password: %d %s", rec.Code, rec.Body)
	}
	rec := serve(h, onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind=heap", "")))
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), gzipMagic) {
		t.Fatalf("over the local socket: %d %q", rec.Code, rec.Body.Bytes()[:min(rec.Body.Len(), 40)])
	}
}

func TestDebugProfileKinds(t *testing.T) {
	for _, kind := range []string{"heap", "goroutine", "allocs"} {
		rec := serve(http.HandlerFunc(handleDebugProfile), onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind="+kind, "")))
		if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), gzipMagic) {
			t.Errorf("%s: %d %q", kind, rec.Code, rec.Body.Bytes()[:min(rec.Body.Len(), 40)])
		}
	}
	rec := serve(http.HandlerFunc(handleDebugProfile), onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind=cpu&seconds=1", "")))
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), gzipMagic) {
		t.Errorf("cpu: %d %q", rec.Code, rec.Body.Bytes()[:min(rec.Body.Len(), 40)])
	}
}

// Execution traces and the command line are not offered, nor a duration
// out of bounds, nor another method.
func TestDebugProfileRefuses(t *testing.T) {
	h := http.HandlerFunc(handleDebugProfile)
	for _, q := range []string{"", "?kind=trace", "?kind=cmdline", "?kind=cpu&seconds=0", "?kind=cpu&seconds=301", "?kind=cpu&seconds=x"} {
		if rec := serve(h, onLocalSocket(apiRequest("GET", debugProfileRoute+q, ""))); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: %d %s", q, rec.Code, rec.Body)
		}
	}
	if rec := serve(h, onLocalSocket(apiRequest("POST", debugProfileRoute+"?kind=heap", "{}"))); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// Go runs one CPU profile at a time: a second one is refused, not queued.
func TestDebugProfileCPUBusy(t *testing.T) {
	var buf bytes.Buffer
	if err := pprof.StartCPUProfile(&buf); err != nil {
		t.Skip("a CPU profile already runs:", err)
	}
	defer pprof.StopCPUProfile()
	rec := serve(http.HandlerFunc(handleDebugProfile), onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind=cpu&seconds=1", "")))
	if rec.Code != http.StatusConflict {
		t.Fatalf("while another profile runs: %d %s", rec.Code, rec.Body)
	}
	if !debugCPUProfile.TryLock() {
		t.Fatal("the refused profile kept the lock")
	}
	debugCPUProfile.Unlock()
}

// stalledProfileWriter never returns from Write until released: a client
// that stopped reading. It reports the first Write of a successful answer.
type stalledProfileWriter struct {
	header  http.Header
	status  int
	writing chan struct{}
	release chan struct{}
}

func (s *stalledProfileWriter) Header() http.Header { return s.header }
func (s *stalledProfileWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
}
func (s *stalledProfileWriter) Write(b []byte) (int, error) {
	if s.status == 0 || s.status == http.StatusOK {
		select {
		case s.writing <- struct{}{}:
		default:
		}
	}
	<-s.release
	return len(b), nil
}

// A client that stops reading holds neither the profile nor its lock: the
// next CPU profile starts while the first is still being sent.
func TestDebugProfileStalledReader(t *testing.T) {
	w := &stalledProfileWriter{header: http.Header{}, writing: make(chan struct{}, 1), release: make(chan struct{})}
	defer close(w.release)
	go handleDebugProfile(w, onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind=cpu&seconds=1", "")))
	select {
	case <-w.writing:
	case <-time.After(10 * time.Second):
		t.Fatal("the first profile never started to be sent")
	}
	rec := serve(http.HandlerFunc(handleDebugProfile), onLocalSocket(apiRequest("GET", debugProfileRoute+"?kind=cpu&seconds=1", "")))
	if rec.Code != http.StatusOK {
		t.Fatalf("while the first is stuck sending: %d %s", rec.Code, rec.Body)
	}
}
