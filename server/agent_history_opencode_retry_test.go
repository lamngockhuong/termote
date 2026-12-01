package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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

// A read of the service that failed is not kept as an empty list: once the
// service answers (and its failed check is no longer trusted), the next
// listing of the root has its sessions, well within historyTTL. The other
// agents' sessions are listed either way.
func TestOpencodeHistoryFailedReadNotKept(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	fx.oc.set(func() { fx.oc.status = http.StatusInternalServerError })
	if code, res, _ := listHistory(t, fx.h, ""); code != 200 || len(res.Sessions) != 2 || len(opencodeIDs(res)) != 0 {
		t.Fatalf("failing service = %d %+v", code, res.Sessions)
	}
	fx.oc.set(func() { fx.oc.status = 0 })
	// The 2 s during which a failed check is trusted have passed.
	opencodeDown.forgetPrefix("")
	_, res, _ := listHistory(t, fx.h, "")
	if got := opencodeIDs(res); !slices.Equal(got, []string{"sesRoot", "sesSub"}) || len(res.Sessions) != 4 {
		t.Errorf("after the service answers = %q (%+v)", got, res.Sessions)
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
	n := 0
	for _, r := range fx.oc.reqs() {
		if strings.HasPrefix(r, "GET /api/session?") {
			n++
		}
	}
	if n != 1 {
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
