package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// menuSnapshot is one tab with pane "0", its Claude Code in status.
func menuSnapshot(status string) Snapshot {
	tab := Tab{ID: "t1", Name: "ui", Panes: []Pane{{ID: "0", Agent: &AgentInfo{Name: "claude", Status: status}}}}
	return Snapshot{Groups: []Group{{ID: "w1", Name: "web", Tabs: []Tab{tab}}}}
}

// paneStatusIn is pane "0"'s status in the snapshot route's answer.
func paneStatusIn(t *testing.T, mux http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/snapshot", nil))
	var s Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("snapshot = %d %s", rec.Code, rec.Body)
	}
	p, ok := findAgentPane(s, "0")
	if !ok {
		t.Fatalf("no pane 0 in %s", rec.Body)
	}
	return p.status()
}

// activityChanges is the tracker's events, "from>to" each.
func activityChanges(t *testing.T, mux http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/activity", nil))
	var page activityPage
	json.Unmarshal(rec.Body.Bytes(), &page)
	var out []string
	for _, e := range page.Events {
		out = append(out, e.From+">"+e.To)
	}
	return strings.Join(out, " ")
}

// A Claude Code menu over the box leaves its status idle: the server's
// snapshot, and so the sidebar, the activity ring and job waits, shows the
// agent blocked; once the menu is answered it is idle again, with no turn
// finished in between.
func TestSnapshotMenuBlocked(t *testing.T) {
	shortConfirm(t)
	f, _ := menuWriter(t)
	f.snap = menuSnapshot("idle")
	mux := agentMux(f)
	if got := paneStatusIn(t, mux); got != "blocked" {
		t.Fatalf("status with the menu open = %q, want blocked", got)
	}
	p := getPrompt(t, mux, "0")
	code, body := postJSON(t, mux, "/api/mux/panes/0/agent/answer", map[string]any{"promptId": p["promptId"], "choice": 2})
	if code != http.StatusNoContent {
		t.Fatalf("answer = %d %v", code, body)
	}
	// At once: no capture from before the answer, nor the check it gave.
	if got := paneStatusIn(t, mux); got != "idle" {
		t.Errorf("status once answered = %q, want idle", got)
	}
	if got := activityChanges(t, mux); got != ">blocked blocked>idle" {
		t.Errorf("events = %q", got)
	}
}

// Only an agent whose turn is over has its screen read for a menu: a
// working one, or a box with no menu, keeps the status it reports.
func TestSnapshotMenuOnlyAtRest(t *testing.T) {
	f, _ := menuWriter(t)
	f.snap = menuSnapshot("working")
	f.session.Status = "working"
	if got := paneStatusIn(t, agentMux(f)); got != "working" {
		t.Errorf("working agent = %q", got)
	}
	g := newFakeWriter()
	g.screen = fixtureScreen(t, "2.1.352-draft-statusline")
	g.snap = menuSnapshot("idle")
	if got := paneStatusIn(t, agentMux(g)); got != "idle" {
		t.Errorf("no menu = %q", got)
	}
}
