package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// opencodeIDs is the OpenCode sessions of a listing, in its order.
func opencodeIDs(res historyResponse) []string {
	var ids []string
	for _, s := range res.Sessions {
		if s.Agent == "opencode" {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

// opencodeListReads counts the reads of the list a fake service got.
func opencodeListReads(reqs []string) int {
	n := 0
	for _, r := range reqs {
		if strings.HasPrefix(r, "GET /api/session?") {
			n++
		}
	}
	return n
}

// A read of the list that failed (the service answered its check, then a
// 500) is not kept as an empty list, and not repeated within opencodeRetry:
// the next listing neither asks the service nor logs again. Once that has
// passed and the service answers, the next listing has its sessions, well
// within historyTTL. The other agents' sessions are listed either way.
func TestOpencodeHistoryFailedReadNotKept(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	logs := captureLogs(t)
	fx.oc.set(func() { fx.oc.status = http.StatusInternalServerError })
	for range 2 {
		if code, res, _ := listHistory(t, fx.h, ""); code != 200 || len(res.Sessions) != 2 || len(opencodeIDs(res)) != 0 {
			t.Fatalf("failing service = %d %+v", code, res.Sessions)
		}
	}
	if n := opencodeListReads(fx.oc.reqs()); n != 1 {
		t.Errorf("list reads within opencodeRetry = %d, want 1", n)
	}
	if n := strings.Count(logs.String(), "opencode history:"); n != 1 {
		t.Errorf("logged %d times: %q", n, logs)
	}
	fx.oc.set(func() { fx.oc.status = 0 })
	// The 2 s during which a failed read is trusted have passed.
	opencodeListDown.forgetPrefix("")
	_, res, _ := listHistory(t, fx.h, "")
	if got := opencodeIDs(res); !slices.Equal(got, []string{"sesRoot", "sesSub"}) || len(res.Sessions) != 4 {
		t.Errorf("after the service answers = %q (%+v)", got, res.Sessions)
	}
}

// A service that answers its check but hangs on the list is waited on once,
// up to opencodeHistoryTimeout; within opencodeRetry the next listings do
// not wait on it, then it is asked again.
func TestOpencodeHistoryHungReadSpaced(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	captureLogs(t)
	prev := opencodeHistoryTimeout
	opencodeHistoryTimeout = 100 * time.Millisecond
	t.Cleanup(func() { opencodeHistoryTimeout = prev })
	var lists atomic.Int32
	var answers atomic.Bool
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			json.NewEncoder(w).Encode(map[string]any{"version": "2.3.0", "pid": fx.oc.pid})
			return
		}
		if r.URL.Path == "/api/session" {
			lists.Add(1)
			if answers.Load() {
				w.Write([]byte(`{"data":[]}`))
				return
			}
		}
		<-r.Context().Done()
	}))
	t.Cleanup(hang.Close)
	fx.oc.writeServiceFile(opencodeStateDir(), map[string]any{"id": "x", "version": "2.3.0",
		"url": hang.URL, "pid": fx.oc.pid, "password": fx.oc.password})
	if _, res, _ := listHistory(t, fx.h, ""); len(res.Sessions) != 2 || len(opencodeIDs(res)) != 0 {
		t.Fatalf("hung service = %+v", res.Sessions)
	}
	start := time.Now()
	for range 3 {
		if _, res, _ := listHistory(t, fx.h, ""); len(res.Sessions) != 2 {
			t.Fatalf("hung service again = %+v", res.Sessions)
		}
	}
	if d := time.Since(start); d >= opencodeHistoryTimeout*3 {
		t.Errorf("listings within opencodeRetry waited %v", d)
	}
	if n := lists.Load(); n != 1 {
		t.Errorf("list reads within opencodeRetry = %d, want 1", n)
	}
	// The read cut off closed its connection, so the next one makes and checks
	// a new one, which can take longer than the short timeout: the service
	// answers now, within the usual timeout.
	answers.Store(true)
	opencodeHistoryTimeout = prev
	opencodeListDown.forgetPrefix("")
	listHistory(t, fx.h, "")
	if n := lists.Load(); n != 2 {
		t.Errorf("list reads after opencodeRetry = %d, want 2", n)
	}
}

// A listing made before the service was started is not kept either: the
// service started meanwhile is listed by the next one.
func TestOpencodeHistoryServiceStartedLater(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	running := opencodeStateDir()
	state := t.TempDir()
	stubOpencodeStateDir(t, state)
	if _, res, _ := listHistory(t, fx.h, ""); len(opencodeIDs(res)) != 0 || len(res.Sessions) != 2 {
		t.Fatalf("no service = %+v", res.Sessions)
	}
	data, err := os.ReadFile(filepath.Join(running, "opencode", "service.json"))
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(state, "opencode"), 0o700)
	if err := os.WriteFile(filepath.Join(state, "opencode", "service.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	opencodeDown.forgetPrefix("")
	if _, res, _ := listHistory(t, fx.h, ""); !slices.Equal(opencodeIDs(res), []string{"sesRoot", "sesSub"}) {
		t.Errorf("service started = %+v", res.Sessions)
	}
}

// A read the service answered is shared by every listing within
// historyTTL: the service is asked for its list once.
func TestOpencodeHistoryReadShared(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	for range 3 {
		if _, res, _ := listHistory(t, fx.h, "?agent=opencode"); len(res.Sessions) != 2 {
			t.Fatalf("list = %+v", res.Sessions)
		}
	}
	if n := opencodeListReads(fx.oc.reqs()); n != 1 {
		t.Errorf("list reads = %d, want 1", n)
	}
}

// A service file naming a port nothing listens on is logged, not sent, and
// holds no session; the other agents' are listed.
func TestOpencodeHistoryServiceUnreachable(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	logs := captureLogs(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	fx.oc.writeServiceFile(opencodeStateDir(), map[string]any{"id": "x", "version": "2.3.0",
		"url": "http://" + addr, "pid": fx.oc.pid, "password": fx.oc.password})
	code, res, raw := listHistory(t, fx.h, "")
	if code != 200 || len(res.Sessions) != 2 || len(opencodeIDs(res)) != 0 {
		t.Errorf("unreachable service = %d %+v", code, res.Sessions)
	}
	if !strings.Contains(logs.String(), "opencode history:") {
		t.Errorf("logs = %q", logs)
	}
	data, _ := json.Marshal(raw)
	if strings.Contains(string(data), addr) || strings.Contains(string(data), "refused") {
		t.Errorf("reply holds the failure: %s", data)
	}
}
