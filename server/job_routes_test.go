package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// jobsTest is an agent API over a fake Claude Code in pane w1:pa, with a
// transcript, and a job ledger in a temporary dir.
type jobsTest struct {
	t     *testing.T
	f     *fakeWriter
	mux   *http.ServeMux
	agent *agentAPI
	dir   string // the ledger's
	path  string // the transcript's
}

const jobsTranscript = `{"type":"user","uuid":"00000000-0000-4000-8000-0000000000a1","timestamp":"2026-11-23T09:00:00.000Z","message":{"role":"user","content":"Tidy the parser"}}
{"type":"assistant","uuid":"00000000-0000-4000-8000-0000000000a2","timestamp":"2026-11-23T09:00:02.000Z","message":{"id":"m1","role":"assistant","content":[{"type":"text","text":"Done."}]}}
`

func newJobsTest(t *testing.T) *jobsTest {
	t.Helper()
	f := newFakeWriter()
	claudeDir := t.TempDir()
	path := writeTranscript(t, claudeDir, testSessionID, jobsTranscript)
	f.session.ClaudeDir = claudeDir
	f.snap = agentPanes(1)
	setPaneStatus(f, "idle")
	mux := http.NewServeMux()
	agent := registerMuxRoutes(mux, f, newStreamTokenStore(), nil, nil)
	agent.sessions = newTTLCache[agentLookup](0)
	agent.reads = newTTLCache[transcriptResponse](0)
	agent.input.captures = newTTLCache[string](0)
	dir := t.TempDir()
	store, err := newJobStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	agent.jobs = store
	jt := &jobsTest{t: t, f: f, mux: mux, agent: agent, dir: dir, path: path}
	jt.snapshot()
	return jt
}

// setPaneStatus sets the status the snapshot gives w1:pa's agent.
func setPaneStatus(f *fakeWriter, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap.Groups[0].Tabs[0].Panes[0].Agent = &AgentInfo{Name: "claude", Status: status}
	f.session.Status = status
}

// snapshot has the tracker read the fake's snapshot.
func (jt *jobsTest) snapshot() {
	serve(jt.mux, httptest.NewRequest(http.MethodGet, "/api/mux/snapshot", nil))
}

// as: "socket" (the CLI), "full" (a browser signed in), "view" (a
// view-only device), "bridge" (another Termote with the full role), or
// "bridge-<role>:<origin>" (another Termote with that role, for a client
// there that signed in as origin).
func (jt *jobsTest) do(as, method, path string, body any) (int, map[string]any) {
	jt.t.Helper()
	return jt.doWith(as, method, path, body, nil)
}

// doWith is do with more headers.
func (jt *jobsTest) doWith(as, method, path string, body any, header http.Header) (int, map[string]any) {
	jt.t.Helper()
	var rd *bytes.Reader
	if s, ok := body.(string); ok {
		rd = bytes.NewReader([]byte(s))
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	maps.Copy(req.Header, header)
	req.Header.Set("Content-Type", "application/json")
	switch as {
	case "socket":
		req = onLocalSocket(req)
	case "full":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authSession, Role: roleFull, SessionID: "s"}))
	case "view":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	case "bridge":
		req = onBridge(req)
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: roleFull}))
	default:
		if rest, ok := strings.CutPrefix(as, "bridge-"); ok {
			r, origin, _ := strings.Cut(rest, ":")
			req = onBridge(req)
			req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: role(r), OriginAuth: origin}))
		}
	}
	rec := serve(jt.mux, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out == nil {
		out = map[string]any{"raw": rec.Body.String()}
	}
	return rec.Code, out
}

func (jt *jobsTest) create(body map[string]any) map[string]any {
	jt.t.Helper()
	code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", body)
	if code != http.StatusCreated {
		jt.t.Fatalf("create = %d %v", code, out)
	}
	return out["job"].(map[string]any)
}

// list is the full GET's jobs (every one, finished too).
func (jt *jobsTest) list() []map[string]any {
	jt.t.Helper()
	code, out := jt.do("socket", http.MethodGet, "/api/mux/jobs?all=1", nil)
	if code != http.StatusOK {
		jt.t.Fatalf("list = %d %v", code, out)
	}
	var jobs []map[string]any
	for _, j := range out["jobs"].([]any) {
		jobs = append(jobs, j.(map[string]any))
	}
	return jobs
}

func live(j map[string]any) map[string]any { return j["live"].(map[string]any) }

func (jt *jobsTest) appendTranscript(line string) {
	jt.t.Helper()
	f, err := os.OpenFile(jt.path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		jt.t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(line + "\n")
}

// startedBy names the pane of the start that gives a job its agent: only the
// CLI here names it, with a pane; a later start from another pane replaces
// it, and createdBy never changes.
func TestJobStartedBy(t *testing.T) {
	jt := newJobsTest(t)
	j := jt.create(map[string]any{"title": "New", "pane": "w1:pa", "createdBy": "w1:orch", "startedBy": "w1:orch"})
	if j["createdBy"] != "w1:orch" || j["startedBy"] != "w1:orch" {
		t.Errorf("new %v", j)
	}
	// A start whose agent the server does not see yet writes the job
	// without its pane: the start's pane holds it all the same.
	if j := jt.create(map[string]any{"title": "No pane", "createdBy": "w1:orch", "startedBy": "w1:orch"}); j["startedBy"] != "w1:orch" {
		t.Errorf("without a pane %v", j)
	}
	if j := jt.create(map[string]any{"title": "Added", "createdBy": "w1:orch"}); j["startedBy"] != nil {
		t.Errorf("job add %v", j)
	}
	code, out := jt.do("full", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "Phone"})
	if code != http.StatusCreated {
		t.Fatalf("browser create = %d %v", code, out)
	}
	id := out["job"].(map[string]any)["id"].(string)
	path := "/api/mux/jobs/" + id
	patch := func(as string, body map[string]any) map[string]any {
		t.Helper()
		var cur map[string]any
		for _, l := range jt.list() {
			if l["id"] == id {
				cur = l
			}
		}
		body["updated"] = cur["updated"]
		code, out := jt.do(as, http.MethodPatch, path, body)
		if code != http.StatusOK {
			t.Fatalf("%s patch = %d %v", as, code, out)
		}
		return out["job"].(map[string]any)
	}
	if j := patch("socket", map[string]any{"pane": "w1:pa", "state": "active", "startedBy": "w1:one"}); j["startedBy"] != "w1:one" || j["createdBy"] != "pwa" {
		t.Errorf("taken up %v", j)
	}
	if j := patch("full", map[string]any{"pane": "w1:pa", "startedBy": "w1:evil"}); j["startedBy"] != "w1:one" {
		t.Errorf("a browser named it %v", j)
	}
	if j := patch("full", map[string]any{"note": "y", "startedBy": "w1:evil"}); j["startedBy"] != "w1:one" {
		t.Errorf("a browser named it without a pane %v", j)
	}
	if j := patch("bridge-full:socket", map[string]any{"note": "z", "startedBy": "w1:evil"}); j["startedBy"] != "w1:one" {
		t.Errorf("the bridge named it %v", j)
	}
	// A start whose agent the server does not see yet sends no pane: it
	// takes the job all the same.
	if j := patch("socket", map[string]any{"prompt": "x", "startedBy": "w1:late"}); j["startedBy"] != "w1:late" {
		t.Errorf("without a pane %v", j)
	}
	if j := patch("socket", map[string]any{"pane": "w1:pa", "startedBy": "w1:two"}); j["startedBy"] != "w1:two" || j["createdBy"] != "pwa" {
		t.Errorf("started again %v", j)
	}
	// Moving the job to a pane (job set --pane) is no start: it keeps it.
	if j := patch("socket", map[string]any{"pane": "w1:pa"}); j["startedBy"] != "w1:two" {
		t.Errorf("job set --pane %v", j)
	}
	// A start from a pane Termote cannot tell takes it from the pane before,
	// and says so: that pane may still be open.
	if j := patch("socket", map[string]any{"pane": "w1:pa", "startedBy": ""}); j["startedBy"] != "cli" || j["createdBy"] != "pwa" {
		t.Errorf("started from an unknown pane %v", j)
	}
	if j := patch("bridge-full:socket", map[string]any{"note": "v", "startedBy": ""}); j["startedBy"] != "machine" {
		t.Errorf("started from an unknown pane elsewhere %v", j)
	}
}

func TestJobCreateAndRoles(t *testing.T) {
	jt := newJobsTest(t)
	j := jt.create(map[string]any{"title": "Fix\x1b[2J the parser​", "prompt": "Tidy the parser", "pane": "w1:pa", "createdBy": "w1:orch"})
	agent := j["agent"].(map[string]any)
	if j["title"] != "Fix[2J the parser" || j["state"] != "active" || j["createdBy"] != "w1:orch" || j["workspace"] != "w1" ||
		agent["pid"] != float64(42) || agent["start"] != "7" || agent["key"] != "w1:pa" || agent["kind"] != "claude" {
		t.Errorf("job %v", j)
	}
	if l := live(j); l["status"] != "idle" || l["unread"] != nil {
		t.Errorf("live %v", l)
	}

	// A browser's job is the user's, without a worktree it names.
	code, out := jt.do("full", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "Review docs", "createdBy": "w1:x",
		"worktree": map[string]string{"source": "w1", "branch": "b"}})
	if code != http.StatusCreated {
		t.Fatalf("browser create = %d %v", code, out)
	}
	if b := out["job"].(map[string]any); b["createdBy"] != "pwa" || b["worktree"] != nil || b["state"] != "todo" {
		t.Errorf("browser job %v", b)
	}
	for name, tc := range map[string]struct {
		as   string
		body any
		code int
		err  string
	}{
		"no title":      {"full", map[string]any{"prompt": "x"}, http.StatusBadRequest, "job_invalid"},
		"blank title":   {"full", map[string]any{"title": " ​ "}, http.StatusBadRequest, "job_invalid"},
		"long title":    {"full", map[string]any{"title": strings.Repeat("é", maxJobTitle+1)}, http.StatusBadRequest, "job_invalid"},
		"long note":     {"full", map[string]any{"title": "t", "note": strings.Repeat("x", maxJobNote+1)}, http.StatusBadRequest, "job_invalid"},
		"bad state":     {"full", map[string]any{"title": "t", "state": "doing"}, http.StatusBadRequest, "job_invalid"},
		"view-only":     {"view", map[string]any{"title": "t"}, http.StatusForbidden, "view_only"},
		"body too long": {"full", `{"title":"` + strings.Repeat("x", jobBody) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		if code, out := jt.do(tc.as, http.MethodPost, "/api/mux/jobs", tc.body); code != tc.code || out["code"] != tc.err {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}

	// A pane whose agent lookup finds none.
	jt.f.mu.Lock()
	jt.f.found = false
	jt.f.mu.Unlock()
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "t", "pane": "w1:pa"}); code != http.StatusConflict || out["code"] != "job_no_agent" {
		t.Errorf("no agent: %d %v", code, out)
	}
	jt.f.mu.Lock()
	jt.f.found = true
	jt.f.mu.Unlock()

	// A view-only client sees titles, states, panes: never the prompt, the
	// note, a directory or the history.
	code, out = jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	raw, _ := json.Marshal(out)
	if code != http.StatusOK || len(out["jobs"].([]any)) != 2 {
		t.Fatalf("view list = %d %v", code, out)
	}
	for _, leak := range []string{"Tidy the parser", "events", "createdBy", "agent", "w1:orch", `"pid"`} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("view-only sees %q: %s", leak, raw)
		}
	}
	if code, out := jt.do("full", http.MethodGet, "/api/mux/jobs", nil); code != http.StatusOK || !strings.Contains(out["jobs"].([]any)[1].(map[string]any)["prompt"].(string), "Tidy") {
		t.Errorf("full list = %d %v", code, out)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/mux/jobs", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(jt.mux, req); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}

	// The history is the CLI's alone.
	id := j["id"].(string)
	if code, out := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "sent", "text": "x"}); code != http.StatusForbidden || out["code"] != "socket_only" {
		t.Errorf("browser event = %d %v", code, out)
	}
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "delegated"}); code != http.StatusBadRequest {
		t.Errorf("unknown event = %d %v", code, out)
	}
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "sent", "text": "go on\nplease"}); code != http.StatusOK {
		t.Errorf("event = %d %v", code, out)
	}
	j = jt.list()[1]
	ev := j["events"].([]any)
	if last := ev[len(ev)-1].(map[string]any); last["kind"] != "sent" || last["text"] != "go on please" {
		t.Errorf("events %v", ev)
	}
	if code, _ := jt.do("socket", http.MethodPost, "/api/mux/jobs/nope/event", map[string]any{"kind": "sent"}); code != http.StatusNotFound {
		t.Errorf("unknown job = %d", code)
	}
}

func TestJobUnreadFromTranscript(t *testing.T) {
	jt := newJobsTest(t)
	j := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})
	id := j["id"].(string)
	// What the agent wrote before it was given the job counts as read.
	if live(jt.list()[0])["unread"] != nil {
		t.Fatal("unread at creation")
	}
	// A turn ends: unread, while nobody waited for it.
	jt.appendTranscript(`{"type":"assistant","uuid":"00000000-0000-4000-8000-0000000000a3","timestamp":"2026-11-23T09:05:00.000Z","message":{"id":"m2","role":"assistant","content":[{"type":"text","text":"Fixed."}]}}`)
	l := live(jt.list()[0])
	if l["unread"] != true || l["lastTs"] != "2026-11-23T09:05:00.000Z" {
		t.Fatalf("after a turn: %v", l)
	}
	// Still unread on a server that starts again: the ledger is on disk,
	// the turn in the transcript.
	store, err := newJobStore(jt.dir)
	if err != nil {
		t.Fatal(err)
	}
	jt.agent.jobs = store
	if live(jt.list()[0])["unread"] != true {
		t.Fatal("unread lost on restart")
	}
	// While it works or waits on a dialog, nothing is unread.
	for _, st := range []string{"working", "blocked"} {
		setPaneStatus(jt.f, st)
		jt.snapshot()
		if l := live(jt.list()[0]); l["unread"] != nil || l["status"] != st {
			t.Errorf("%s: %v", st, l)
		}
	}
	// Its answer written, only background work left: reported as such,
	// never as a turn to read while its subagents write.
	setPaneStatus(jt.f, "working")
	jt.f.mu.Lock()
	jt.f.screen = fixtureScreen(t, "2.1.330-wait-background-agent")
	jt.f.mu.Unlock()
	jt.snapshot()
	if l := live(jt.list()[0]); l["unread"] != nil || l["status"] != "background" || l["background"] != "1 background agent" {
		t.Errorf("background: %v", l)
	}
	setPaneStatus(jt.f, "idle")
	jt.snapshot()

	// The orchestrator reads it. A read of less, sent later, changes nothing.
	cursor := encodeCursor(agentCursor{Session: testSessionID})
	read := func(ts string) {
		t.Helper()
		if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "read", "lastTs": ts, "cursor": cursor}); code != http.StatusOK {
			t.Fatalf("read = %d %v", code, out)
		}
	}
	read("2026-11-23T09:05:00.000Z")
	if live(jt.list()[0])["unread"] != nil {
		t.Fatal("unread after the read")
	}
	read("2026-11-23T09:00:02.000Z")
	if got := jt.list()[0]["readTs"]; got != "2026-11-23T09:05:00.000Z" {
		t.Errorf("an older read moved the mark back: %v", got)
	}
	// A message of the user's is not a turn to read.
	jt.appendTranscript(`{"type":"user","uuid":"00000000-0000-4000-8000-0000000000a9","timestamp":"2026-11-23T09:07:00.000Z","message":{"role":"user","content":"next please"}}`)
	if l := live(jt.list()[0]); l["unread"] != nil || l["lastTs"] != "2026-11-23T09:05:00.000Z" {
		t.Errorf("the user's message: %v", l)
	}
	if code, _ := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "read", "cursor": "forged.x"}); code != http.StatusBadRequest {
		t.Errorf("unsigned cursor = %d", code)
	}
	// The read mark is a time, never text of any length.
	for _, ts := range []string{"later", "2026-11-23T09:05:00.000Z" + strings.Repeat("<", 64)} {
		if code, _ := jt.do("socket", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "read", "lastTs": ts, "cursor": cursor}); code != http.StatusBadRequest {
			t.Errorf("lastTs %.30q = %d", ts, code)
		}
	}
	// A new conversation in the same agent (/clear) is a turn not read.
	jt.f.mu.Lock()
	jt.f.session.ID = "22222222-2222-4333-8444-555555555555"
	jt.f.mu.Unlock()
	writeTranscript(t, jt.f.session.ClaudeDir, "22222222-2222-4333-8444-555555555555", jsonsTranscriptAt("2026-11-23T09:10:00.000Z"))
	if l := live(jt.list()[0]); l["unread"] != true || l["status"] != "idle" {
		t.Errorf("new conversation: %v", l)
	}
	// A read from the PWA (the transcript route) is not the orchestrator's.
	serve(jt.mux, httptest.NewRequest(http.MethodGet, "/api/mux/panes/w1:pa/agent/transcript", nil))
	if live(jt.list()[0])["unread"] != true {
		t.Error("a PWA read marked the turn read")
	}
}

func jsonsTranscriptAt(ts string) string {
	return `{"type":"assistant","uuid":"00000000-0000-4000-8000-0000000000b1","timestamp":"` + ts + `","message":{"id":"m9","role":"assistant","content":[{"type":"text","text":"New."}]}}` + "\n"
}

// Another agent at the job's pane address is not the job's: the job reads
// gone.
func TestJobAgentIdentity(t *testing.T) {
	jt := newJobsTest(t)
	jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})
	status := func() string { return live(jt.list()[0])["status"].(string) }
	if s := status(); s != "idle" {
		t.Fatalf("status %s", s)
	}
	for name, change := range map[string]func(s *AgentSession){
		"tmux restarted, same %N": func(s *AgentSession) { s.PID, s.ProcStart = 99, "1" },
		"pid reused":              func(s *AgentSession) { s.ProcStart = "8" },
		"another agent":           func(s *AgentSession) { s.Agent = "codex" },
	} {
		jt.f.mu.Lock()
		orig := jt.f.session
		change(&jt.f.session)
		jt.f.mu.Unlock()
		if s := status(); s != "gone" {
			t.Errorf("%s: %s", name, s)
		}
		jt.f.mu.Lock()
		jt.f.session = orig
		jt.f.mu.Unlock()
	}
	// The pane gone from the snapshot.
	jt.f.mu.Lock()
	jt.f.snap.Groups[0].Tabs[0].Panes[0].Agent = nil
	jt.f.mu.Unlock()
	jt.snapshot()
	if s := status(); s != "gone" {
		t.Errorf("no agent in the pane: %s", s)
	}
}

func TestJobAgentMatches(t *testing.T) {
	p := snapPane{group: Group{ID: "w1", Name: "web"}, tab: Tab{ID: "w1:t1", Name: "ui"}, pane: Pane{ID: "w1:pa"}}
	s := AgentSession{Agent: "claude", ID: "s1", PID: 5, ProcStart: "9"}
	a := jobAgentOf(p, s)
	if a.Ref != "web/ui" || !a.matches(p, s) {
		t.Fatalf("%+v", a)
	}
	other := p
	other.pane.ID = "w1:pb"
	if a.matches(other, s) {
		t.Error("another key")
	}
	cleared := s
	cleared.ID = "s2"
	if !a.matches(p, cleared) {
		t.Error("a new conversation of the same process is the same agent")
	}
	// No process known: the session decides.
	noPID := AgentSession{Agent: "claude", ID: "s1"}
	b := jobAgentOf(p, noPID)
	if !b.matches(p, noPID) || b.matches(p, AgentSession{Agent: "claude", ID: "s2"}) || b.matches(p, s) {
		t.Error("without a pid")
	}
	if (jobAgent{Key: "w1:pa", Kind: "claude"}).matches(p, AgentSession{Agent: "claude"}) {
		t.Error("nothing recorded matches nothing")
	}
}

func TestJobPatchAndDelete(t *testing.T) {
	jt := newJobsTest(t)
	j := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})
	id := j["id"].(string)
	// A grant in force, as the PWA would have made it.
	_, err := jt.agent.jobs.update(id, "", func(j *job) error {
		j.Grants = append(j.Grants, grant{ID: "g1", Agent: *j.Agent, Kind: "bash", Prefix: "pnpm test"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	updated := jt.list()[0]["updated"].(string)
	if code, out := jt.do("full", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"note": "x"}); code != http.StatusBadRequest {
		t.Errorf("browser without updated = %d %v", code, out)
	}
	code, out := jt.do("full", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"note": "look at the tests", "state": "review", "updated": updated})
	if code != http.StatusOK || out["job"].(map[string]any)["state"] != "review" {
		t.Fatalf("patch = %d %v", code, out)
	}
	// The other device's stale edit gets the job as it is now.
	code, out = jt.do("full", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"title": "x", "updated": updated})
	if code != http.StatusConflict || out["code"] != "job_conflict" || out["job"].(map[string]any)["note"] != "look at the tests" {
		t.Errorf("stale = %d %v", code, out)
	}
	if g := jt.list()[0]["grants"].([]any)[0].(map[string]any); g["revoked"] != nil {
		t.Errorf("revoked by a note: %v", g)
	}
	// The same pane again (same agent): the grant stays; another agent
	// there: it ends.
	jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"pane": "w1:pa"})
	if g := jt.list()[0]["grants"].([]any)[0].(map[string]any); g["revoked"] != nil {
		t.Errorf("revoked by the same agent: %v", g)
	}
	jt.f.mu.Lock()
	jt.f.session.PID = 77
	jt.f.mu.Unlock()
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"pane": "w1:pa"}); code != http.StatusOK {
		t.Fatalf("set pane = %d %v", code, out)
	}
	got := jt.list()[0]
	if g := got["grants"].([]any)[0].(map[string]any); g["revoked"] == nil || got["agent"].(map[string]any)["pid"] != float64(77) {
		t.Errorf("another agent kept the grant: %v", got)
	}
	if code, _ := jt.do("view", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"note": "x"}); code != http.StatusForbidden {
		t.Errorf("view patch = %d", code)
	}
	if code, _ := jt.do("full", http.MethodPatch, "/api/mux/jobs/nope", map[string]any{"note": "x", "updated": "u"}); code != http.StatusNotFound {
		t.Errorf("unknown = %d", code)
	}
	if code, _ := jt.do("full", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusBadRequest {
		t.Errorf("delete without updated = %d", code)
	}
	updated = jt.list()[0]["updated"].(string)
	if code, out := jt.do("full", http.MethodDelete, "/api/mux/jobs/"+id+"?updated="+updated, nil); code != http.StatusOK {
		t.Errorf("delete = %d %v", code, out)
	}
	if len(jt.list()) != 0 {
		t.Error("still listed")
	}
	if code, _ := jt.do("full", http.MethodPut, "/api/mux/jobs/"+id, nil); code != http.StatusMethodNotAllowed {
		t.Errorf("PUT = %d", code)
	}
}

// Over the local socket a DELETE removes a finished job only, checked under
// the store's lock; a browser, and another Termote's bridge (not the local
// socket), remove any job they read.
func TestJobDeleteFinishedOnlyOnSocket(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "Parser", "state": "active"})["id"].(string)
	if code, out := jt.do("socket", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusConflict || out["code"] != "job_unfinished" {
		t.Errorf("socket delete active = %d %v", code, out)
	}
	if len(jt.list()) != 1 {
		t.Fatal("an unfinished job was removed")
	}
	// A stale updated is a conflict first, whatever the state.
	if code, out := jt.do("socket", http.MethodDelete, "/api/mux/jobs/"+id+"?updated="+url.QueryEscape("2026-11-23T09:00:00+07:00"), nil); code != http.StatusConflict || out["code"] != "job_conflict" {
		t.Errorf("socket delete stale = %d %v", code, out)
	}
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"state": "abandoned"}); code != http.StatusOK {
		t.Fatalf("abandon = %d %v", code, out)
	}
	if code, out := jt.do("socket", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusOK {
		t.Errorf("socket delete abandoned without updated = %d %v", code, out)
	}
	for _, as := range []string{"full", "bridge"} {
		id := jt.create(map[string]any{"title": as, "state": "active"})["id"].(string)
		updated := jt.list()[0]["updated"].(string)
		if code, out := jt.do(as, http.MethodDelete, "/api/mux/jobs/"+id+"?updated="+updated, nil); code != http.StatusOK {
			t.Errorf("%s delete active = %d %v", as, code, out)
		}
	}
	if n := len(jt.list()); n != 0 {
		t.Errorf("%d jobs left", n)
	}
}

// Finished jobs are listed with all=1 only; every grant ends with the job.
func TestJobFinishedEndsGrants(t *testing.T) {
	jt := newJobsTest(t)
	id := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	jt.agent.jobs.update(id, "", func(j *job) error {
		j.Grants = append(j.Grants, grant{ID: "g1", Kind: "bash"})
		return nil
	})
	jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"state": "done"})
	if _, out := jt.do("socket", http.MethodGet, "/api/mux/jobs", nil); len(out["jobs"].([]any)) != 0 {
		t.Errorf("a finished job listed by default: %v", out)
	}
	if g := jt.list()[0]["grants"].([]any)[0].(map[string]any); g["revoked"] == nil {
		t.Errorf("grant kept past the job: %v", g)
	}
	if _, out := jt.do("socket", http.MethodGet, "/api/mux/jobs?all=1&workspace=w2", nil); len(out["jobs"].([]any)) != 0 {
		t.Errorf("another workspace's: %v", out)
	}
}

func TestJobsUnavailable(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.jobs = nil
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		if code, out := jt.do("full", m, "/api/mux/jobs", map[string]any{"title": "t"}); code != http.StatusServiceUnavailable || out["code"] != "jobs_unavailable" {
			t.Errorf("%s = %d %v", m, code, out)
		}
	}
}

func TestJobDirTooWide(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home", "u")
	for _, d := range []string{filepath.Join(home, "src", "wt"), filepath.Join(base, "srv", "x")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Absolute on every OS: a volume's root (C:\ on Windows).
	root := filepath.VolumeName(base) + string(filepath.Separator)
	for dir, want := range map[string]bool{
		home: true, filepath.Dir(home): true, base: true, root: true, "rel/dir": true,
		filepath.Join(home, "src", "wt"): false, filepath.Join(base, "srv", "x"): false,
		// A folder that cannot be resolved is no folder to compare.
		filepath.Join(base, "srv", "gone"): true,
	} {
		if got := jobDirTooWide(dir, home); got != want {
			t.Errorf("%s: %v, want %v", dir, got, want)
		}
	}
	if !jobDirTooWide(filepath.Join(base, "srv", "x"), filepath.Join(base, "no-home")) {
		t.Error("a dir passed with a home dir that cannot be resolved")
	}
	// The home dir reached through a link (/home -> /var/home): the
	// resolved folder, as a pane reports it, is the home dir too.
	link := filepath.Join(base, "linked")
	if err := os.Symlink(filepath.Join(base, "home"), link); err != nil {
		t.Logf("no symlinks: %v", err)
	} else {
		linkedHome := filepath.Join(link, "u")
		for dir, want := range map[string]bool{
			home: true, filepath.Dir(home): true, linkedHome: true,
			filepath.Join(home, "src", "wt"): false, filepath.Join(linkedHome, "src", "wt"): false,
		} {
			if got := jobDirTooWide(dir, linkedHome); got != want {
				t.Errorf("%s under a linked home: %v, want %v", dir, got, want)
			}
		}
	}
	// No home dir to compare with: refused, not let through.
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	if !jobDirTooWide(filepath.Join(base, "srv", "x"), "") {
		t.Error("a dir passed without a home dir")
	}
}

// The worktree of a job is the server's own list's, never a path the
// request names, and never the home dir or above.
func TestJobWorktreeFromServerList(t *testing.T) {
	jt := newJobsTest(t)
	wtDir := t.TempDir()
	jt.agent.wm = &fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{{Path: "/repo", Branch: "main"},
		{Path: wtDir, Branch: "feat/x", Linked: true, GroupID: "w9"}}}}
	j := jt.create(map[string]any{"title": "X", "worktree": map[string]string{"source": "w1", "branch": "feat/x", "base": "main", "dir": "/etc"}})
	if w := j["worktree"].(map[string]any); w["dir"] != wtDir || w["groupId"] != "w9" || w["base"] != "main" {
		t.Errorf("worktree %v", w)
	}
	for name, wt := range map[string]map[string]string{
		"main checkout":  {"source": "w1", "branch": "main"},
		"unknown branch": {"source": "w1", "branch": "nope"},
		"bad branch":     {"source": "w1", "branch": "-x"},
		"bad source":     {"source": "", "branch": "feat/x"},
	} {
		if code, out := jt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "X", "worktree": wt}); code != http.StatusBadRequest {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	jt.agent.home = wtDir
	if code, _ := jt.do("socket", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "X", "worktree": map[string]string{"source": "w1", "branch": "feat/x"}}); code != http.StatusBadRequest {
		t.Errorf("home dir = %d", code)
	}
}

type fakeWorktreeMux struct {
	list WorktreeList
}

func (m *fakeWorktreeMux) ValidGroupID(id string) bool { return id != "" }
func (m *fakeWorktreeMux) ListWorktrees(_ context.Context, _ string) (WorktreeList, error) {
	return m.list, nil
}
func (m *fakeWorktreeMux) CreateWorktree(context.Context, string, string, string, string) (string, error) {
	return "", nil
}
func (m *fakeWorktreeMux) OpenWorktree(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}
func (m *fakeWorktreeMux) RemoveWorktree(context.Context, string, bool) error { return nil }

type stubDirer struct{}

func (stubDirer) PaneDir(context.Context, string) (string, string, error) {
	return "/src/web", "w1:pa", nil
}

// A job made without a worktree shows its pane's folder and branch now:
// the folder to full clients only, the branch as the overview read it (none
// to a view-only client when it is a home dir's).
func TestJobLiveFolderAndBranch(t *testing.T) {
	jt := newJobsTest(t)
	jt.f.mu.Lock()
	jt.f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: "/src/web"}
	jt.f.caps = &Caps{CopyMode: true, Files: true}
	jt.f.mu.Unlock()
	jt.snapshot()
	jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})
	// Not read yet: the folder, no branch.
	if l := live(jt.list()[0]); l["dir"] != "/src/web" || l["branch"] != nil {
		t.Errorf("before the read: %v", l)
	}
	jt.agent.files = &filesAPI{dirs: stubDirer{}}
	// No git here: a read queued in the background finds nothing.
	jt.agent.changes.mu.Lock()
	jt.agent.changes.runJob = func(*filesAPI, overviewJob) (overviewChange, bool) { return overviewChange{}, false }
	jt.agent.changes.mu.Unlock()
	seed := func(hidden bool) {
		jt.agent.changes.mu.Lock()
		jt.agent.changes.byKey["w1:pa"] = overviewChange{status: true, branch: "feat/x", at: time.Now(), asked: time.Now(), viewHidden: hidden}
		jt.agent.changes.mu.Unlock()
	}
	seed(false)
	if l := live(jt.list()[0]); l["dir"] != "/src/web" || l["branch"] != "feat/x" {
		t.Errorf("full: %v", l)
	}
	_, out := jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	b := out["jobs"].([]any)[0].(map[string]any)
	if b["branch"] != "feat/x" || b["live"].(map[string]any)["dir"] != nil {
		t.Errorf("view-only: %v", b)
	}
	seed(true)
	_, out = jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	b = out["jobs"].([]any)[0].(map[string]any)
	if b["branch"] != nil || b["live"].(map[string]any)["branch"] != nil {
		t.Errorf("view-only, home dir: %v", b)
	}
}

// A job keeps the worktree made for it, but shows it as its branch and
// folder only while its agent's pane is in it: given a pane in another
// folder (its worktree removed, say), the job shows that pane's.
func TestJobOutsideWorktree(t *testing.T) {
	jt := newJobsTest(t)
	wtDir := t.TempDir()
	jt.agent.wm = &fakeWorktreeMux{list: WorktreeList{Worktrees: []Worktree{{Path: "/repo", Branch: "main"},
		{Path: wtDir, Branch: "job-ledger-case", Linked: true, GroupID: "w9"}}}}
	at := func(cwd string) {
		jt.f.mu.Lock()
		jt.f.snap.Groups[0].Tabs[0].Panes[0].Process = &ProcessInfo{Name: "claude", Cwd: cwd}
		jt.f.caps = &Caps{CopyMode: true, Files: true}
		jt.f.mu.Unlock()
		jt.snapshot()
	}
	at(filepath.Join(wtDir, "src"))
	jt.create(map[string]any{"title": "Case worktree", "pane": "w1:pa",
		"worktree": map[string]string{"source": "w1", "branch": "job-ledger-case", "base": "main"}})
	jt.agent.files = &filesAPI{dirs: stubDirer{}}
	jt.agent.changes.mu.Lock()
	jt.agent.changes.runJob = func(*filesAPI, overviewJob) (overviewChange, bool) { return overviewChange{}, false }
	jt.agent.changes.byKey["w1:pa"] = overviewChange{status: true, branch: "main", at: time.Now(), asked: time.Now()}
	jt.agent.changes.mu.Unlock()
	viewBranch := func() any {
		_, out := jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
		b := out["jobs"].([]any)[0].(map[string]any)
		if b["live"].(map[string]any)["outsideWorktree"] != nil {
			t.Errorf("view-only gets the flag: %v", b)
		}
		return b["branch"]
	}
	// In the worktree (a folder inside it): the worktree's branch.
	if l := live(jt.list()[0]); l["outsideWorktree"] != nil {
		t.Errorf("inside: %v", l)
	}
	if b := viewBranch(); b != "job-ledger-case" {
		t.Errorf("view-only inside: %v", b)
	}
	// The worktree removed, the pane in the main checkout: the pane's.
	os.RemoveAll(wtDir)
	at("/src/web")
	if l := live(jt.list()[0]); l["outsideWorktree"] != true || l["dir"] != "/src/web" || l["branch"] != "main" {
		t.Errorf("elsewhere: %v", l)
	}
	if b := viewBranch(); b != "main" {
		t.Errorf("view-only elsewhere: %v", b)
	}
	// The record of the worktree stays.
	if w := jt.list()[0]["worktree"].(map[string]any); w["branch"] != "job-ledger-case" {
		t.Errorf("worktree %v", w)
	}
}

func TestDirInTree(t *testing.T) {
	tree := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(tree, link); err != nil {
		t.Skip(err) // Windows without the privilege
	}
	for _, c := range []struct {
		tree, dir string
		want      bool
	}{
		{tree, tree, true},
		{tree, tree + "/", true},
		{tree, filepath.Join(tree, "a", "b"), true},
		{link, tree, true},
		{tree, filepath.Dir(tree), false},
		{tree, tree + "-other", false},
		{"/gone/wt", "/src/web", false},
		{"", "", false},
		{tree, "", false},
		// A folder not made yet (a hooks folder a write would create),
		// named through a symlink on one side only.
		{filepath.Join(link, "tools", "hooks"), filepath.Join(tree, "tools", "hooks", "pre-commit"), true},
		{filepath.Join(tree, "tools", "hooks"), filepath.Join(link, "tools", "hooks", "pre-commit"), true},
		{filepath.Join(link, "tools", "hooks"), filepath.Join(tree, "tools", "other", "x"), false},
	} {
		if got := dirInTree(c.tree, c.dir); got != c.want {
			t.Errorf("dirInTree(%q, %q) = %v", c.tree, c.dir, got)
		}
	}
}

// A name in another case is the same folder where the file system usually
// ignores it (macOS, Windows): an existing one, and one not made yet (a
// hooks folder a write would create). Elsewhere it is another folder.
func TestDirInTreeCase(t *testing.T) {
	tree := t.TempDir()
	hooks := filepath.Join(tree, "hooks")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	fold := runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	for _, c := range []struct {
		tree, dir string
		want      bool
	}{
		{hooks, filepath.Join(tree, "Hooks", "pre-commit"), fold},
		{hooks, filepath.Join(tree, "HOOKS"), fold},
		{filepath.Join(tree, "tools", "hooks"), filepath.Join(tree, "Tools", "hooks", "pre-commit"), fold},
		{hooks, filepath.Join(tree, "Hooks-other"), false},
	} {
		if got := dirInTree(c.tree, c.dir); got != c.want {
			t.Errorf("dirInTree(%q, %q) = %v, want %v", c.tree, c.dir, got, c.want)
		}
	}
}

// An idle Claude Code whose turn ended while a shell it started still runs
// says so in live.background; its status stays idle, its turn readable.
func TestJobLiveIdleBackground(t *testing.T) {
	jt := newJobsTest(t)
	jt.create(map[string]any{"title": "Tests", "pane": "w1:pa"})
	jt.f.setScreen(shellScreen())
	if l := live(jt.list()[0]); l["status"] != "idle" || l["background"] != "1 shell" {
		t.Errorf("shell running: %v", l)
	}
	jt.f.setScreen(boxScreen(""))
	jt.agent.input.captures = newTTLCache[string](0)
	if l := live(jt.list()[0]); l["status"] != "idle" || l["background"] != nil {
		t.Errorf("shell ended: %v", l)
	}
	// Only the mode row under the input box names it (Claude Code 2.1.330).
	jt.f.setScreen(footerShellScreen())
	jt.agent.input.captures = newTTLCache[string](0)
	if l := live(jt.list()[0]); l["status"] != "idle" || l["background"] != "1 shell" {
		t.Errorf("mode row: %v", l)
	}
}

// A grant a change ends without a revoke of its own (another agent, the
// job finished or removed) is logged as revoked, with the reason; one that
// had expired is not.
func TestJobImplicitRevocationsAudited(t *testing.T) {
	jt := newJobsTest(t)
	logs := captureLog(t)
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	earlier := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	addGrant := func(id, gid, expires string) {
		t.Helper()
		if _, err := jt.agent.jobs.update(id, "", func(j *job) error {
			j.Grants = append(j.Grants, grant{ID: gid, Kind: "bash", Expires: expires})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	id := jt.create(map[string]any{"title": "Parser", "pane": "w1:pa"})["id"].(string)
	addGrant(id, "g0", earlier)
	addGrant(id, "g1", later)
	// The job's agent is another one than the pane's now.
	jt.agent.jobs.update(id, "", func(j *job) error { j.Agent.PID = 7; return nil })
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"pane": "w1:pa"}); code != http.StatusOK {
		t.Fatalf("give = %d %v", code, out)
	}
	addGrant(id, "g2", later)
	if code, out := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"state": "done"}); code != http.StatusOK {
		t.Fatalf("done = %d %v", code, out)
	}
	other := jt.create(map[string]any{"title": "Lexer", "state": "active"})["id"].(string)
	addGrant(other, "g3", later)
	var updated string
	for _, j := range jt.list() {
		if j["id"] == other {
			updated = j["updated"].(string)
		}
	}
	if code, out := jt.do("full", http.MethodDelete, "/api/mux/jobs/"+other+"?updated="+url.QueryEscape(updated), nil); code != http.StatusOK {
		t.Fatalf("remove = %d %v", code, out)
	}
	text := logs.String()
	for _, want := range []string{
		`audit: grant_revoked grant="g1" job="` + id + `" reason="agent_changed" by=`,
		`audit: grant_revoked grant="g2" job="` + id + `" reason="job_finished" by=`,
		`audit: grant_revoked grant="g3" job="` + other + `" reason="job_removed" by=`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, `grant="g0"`) {
		t.Errorf("an expired grant logged as revoked:\n%s", text)
	}
}

// gatedLocator answers no session lookup until want of them wait at once:
// a list that reads its jobs one after another never gets there.
type gatedLocator struct {
	agentSessionLocator
	want    int
	mu      sync.Mutex
	waiting int
	open    chan struct{}
}

func (g *gatedLocator) AgentSession(ctx context.Context, paneID string) (AgentSession, bool, error) {
	g.mu.Lock()
	if g.waiting++; g.waiting == g.want {
		close(g.open)
	}
	g.mu.Unlock()
	select {
	case <-g.open:
		return g.agentSessionLocator.AgentSession(ctx, paneID)
	case <-time.After(3 * time.Second):
		return AgentSession{}, false, errors.New("read one at a time")
	}
}

func TestJobListReadsAgentsSideBySide(t *testing.T) {
	jt := newJobsTest(t)
	// One pane each: lookups of one pane share a single read
	jt.f.mu.Lock()
	jt.f.snap = agentPanes(3)
	for i := range 3 {
		jt.f.snap.Groups[0].Tabs[0].Panes[i].Agent.Status = "blocked"
	}
	jt.f.session.Status = "blocked"
	jt.f.mu.Unlock()
	jt.snapshot()
	for i, title := range []string{"One", "Two", "Three"} {
		jt.create(map[string]any{"title": title, "pane": "w1:p" + string(rune('a'+i))})
	}
	jt.agent.loc = &gatedLocator{agentSessionLocator: jt.agent.loc, want: 3, open: make(chan struct{})}
	jobs := jt.list()
	if len(jobs) != 3 {
		t.Fatalf("%d jobs", len(jobs))
	}
	for _, j := range jobs {
		if l := live(j); l["status"] != "blocked" {
			t.Errorf("%s: %v", j["title"], l)
		}
	}
}

// Another Termote's bridge reads and changes the ledger as a browser here
// does: a view role gets the brief, a job it makes is the user's only when a
// browser there made it, a change names the updated it read, the history
// and the grants stay with this server, and an audit line names the bridge.
func TestJobLedgerOverBridge(t *testing.T) {
	jt := newJobsTest(t)
	logs := captureLog(t)
	jt.create(map[string]any{"title": "Parser", "prompt": "Tidy the parser", "pane": "w1:pa"})

	allowed := map[string]bool{"id": true, "title": true, "state": true, "branch": true, "live": true, "updated": true, "ciSummary": true,
		"priority": true, "after": true, "waitsOn": true, "waitsOnFailed": true, "workspace": true}
	for _, as := range []string{"bridge-view:password", "bridge-:device"} {
		code, out := jt.do(as, http.MethodGet, "/api/mux/jobs?all=1", nil)
		if code != http.StatusOK || out["readOnly"] != true || out["canGrant"] != nil {
			t.Fatalf("%s list = %d %v", as, code, out)
		}
		for _, j := range out["jobs"].([]any) {
			for k := range j.(map[string]any) {
				if !allowed[k] {
					t.Errorf("%s sees %q: %v", as, k, j)
				}
			}
			for _, k := range []string{"dir", "lastTs", "entryTs", "outsideWorktree"} {
				if _, ok := live(j.(map[string]any))[k]; ok {
					t.Errorf("%s sees live %q", as, k)
				}
			}
		}
	}
	if code, out := jt.do("bridge-full:password", http.MethodGet, "/api/mux/jobs?all=1", nil); code != http.StatusOK || out["canGrant"] != true || out["readOnly"] != false {
		t.Errorf("full list = %d %v", code, out)
	}

	// A browser there makes the user's job; its CLI or Basic auth there, or
	// an older Termote that names no origin, a machine's. Only the CLI
	// names a worktree (TestJobsFromOriginCLI).
	for as, want := range map[string]string{"bridge-full:password": "pwa", "bridge-full:device": "pwa", "bridge-full:none": "pwa",
		"bridge-full:basic": "machine", "bridge-full:": "machine"} {
		code, out := jt.do(as, http.MethodPost, "/api/mux/jobs", map[string]any{"title": as, "createdBy": "x",
			"worktree": map[string]string{"source": "w1", "branch": "b"}})
		if code != http.StatusCreated {
			t.Fatalf("%s create = %d %v", as, code, out)
		}
		if j := out["job"].(map[string]any); j["createdBy"] != want || j["worktree"] != nil {
			t.Errorf("%s job %v", as, j)
		}
	}
	if code, out := jt.do("bridge-view:password", http.MethodPost, "/api/mux/jobs", map[string]any{"title": "t"}); code != http.StatusForbidden || out["code"] != "view_only" {
		t.Errorf("view create = %d %v", code, out)
	}

	id := jt.create(map[string]any{"title": "Lexer", "state": "active"})["id"].(string)
	if code, out := jt.do("bridge-full:password", http.MethodPatch, "/api/mux/jobs/"+id, map[string]any{"state": "review"}); code != http.StatusBadRequest || out["code"] != "job_invalid" {
		t.Errorf("patch without updated = %d %v", code, out)
	}
	if code, out := jt.do("bridge-full:password", http.MethodDelete, "/api/mux/jobs/"+id, nil); code != http.StatusBadRequest || out["code"] != "job_invalid" {
		t.Errorf("delete without updated = %d %v", code, out)
	}
	if code, out := jt.do("bridge-full:password", http.MethodPost, "/api/mux/jobs/"+id+"/event", map[string]any{"kind": "sent", "text": "x"}); code != http.StatusForbidden || out["code"] != "socket_only" {
		t.Errorf("bridge event = %d %v", code, out)
	}

	// Removing an unfinished job ends its grants, logged with the bridge.
	if _, err := jt.agent.jobs.update(id, "", func(j *job) error {
		j.Grants = append(j.Grants, grant{ID: "g1", Kind: "bash", Expires: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	j, _ := jt.agent.jobs.job(id)
	if code, out := jt.do("bridge-full:password", http.MethodDelete, "/api/mux/jobs/"+id+"?updated="+url.QueryEscape(j.Updated.Format(time.RFC3339Nano)), nil); code != http.StatusOK {
		t.Fatalf("bridge delete active = %d %v", code, out)
	}
	if want := `audit: grant_revoked grant="g1" job="` + id + `" reason="job_removed" by="machine" via="machine:password"`; !strings.Contains(logs.String(), want) {
		t.Errorf("no %q in\n%s", want, logs)
	}
}

// The list tells every client how long a finished job is kept and how many
// jobs fit, except over a ledger a newer Termote wrote: nothing is dropped
// from that one.
func TestJobListKeepAndMax(t *testing.T) {
	jt := newJobsTest(t)
	jt.create(map[string]any{"title": "Parser", "prompt": "Tidy the parser", "pane": "w1:pa"})
	for _, as := range []string{"full", "view"} {
		code, out := jt.do(as, http.MethodGet, "/api/mux/jobs?all=1", nil)
		if code != http.StatusOK || out["finishedKeepSeconds"] != float64(30*24*60*60) || out["jobsMax"] != float64(200) {
			t.Errorf("%s list = %d %v", as, code, out)
		}
	}
	os.WriteFile(filepath.Join(jt.dir, jobsFile), []byte(`{"v":99,"jobs":[{"id":"x","title":"new","state":"done"}]}`), 0o600)
	for _, as := range []string{"full", "view"} {
		code, out := jt.do(as, http.MethodGet, "/api/mux/jobs?all=1", nil)
		_, keep := out["finishedKeepSeconds"]
		_, max := out["jobsMax"]
		if code != http.StatusOK || keep || max || len(out["jobs"].([]any)) != 1 {
			t.Errorf("%s list over a newer ledger = %d %v", as, code, out)
		}
	}
}

// A client that sends back keptThrough gets the jobs not changed since
// without their prompt and note, events kept (the pull request poller adds
// them without moving updated); a changed job, a bad mark, the view-only
// list and a newer Termote's ledger come whole.
func TestJobListLeavesOutKeptFields(t *testing.T) {
	jt := newJobsTest(t)
	a := jt.create(map[string]any{"title": "Parser", "prompt": "Tidy the parser", "note": "a note", "pane": "w1:pa"})
	b := jt.create(map[string]any{"title": "Lexer", "prompt": "Tidy the lexer", "pane": "w1:pa"})
	code, out := jt.do("full", http.MethodGet, "/api/mux/jobs?all=1", nil)
	mark, _ := out["keptThrough"].(string)
	if code != http.StatusOK || mark != b["updated"] {
		t.Fatalf("first list = %d keptThrough %q, want %q", code, mark, b["updated"])
	}
	byID := func(out map[string]any) map[string]map[string]any {
		m := map[string]map[string]any{}
		for _, j := range out["jobs"].([]any) {
			m[j.(map[string]any)["id"].(string)] = j.(map[string]any)
		}
		return m
	}
	for _, j := range byID(out) {
		if j["kept"] != nil || j["prompt"] == nil || j["events"] == nil {
			t.Errorf("list without a mark left out %v", j)
		}
	}
	// a changes after the mark
	code, patched := jt.do("full", http.MethodPatch, "/api/mux/jobs/"+a["id"].(string), map[string]any{"note": "newer", "updated": a["updated"]})
	if code != http.StatusOK {
		t.Fatalf("patch = %d %v", code, patched)
	}
	code, out = jt.do("full", http.MethodGet, "/api/mux/jobs?all=1&keptThrough="+url.QueryEscape(mark), nil)
	jobs := byID(out)
	ja, jb := jobs[a["id"].(string)], jobs[b["id"].(string)]
	if code != http.StatusOK || ja["kept"] != nil || ja["note"] != "newer" || ja["prompt"] != "Tidy the parser" || ja["events"] == nil {
		t.Errorf("changed job = %d %v", code, ja)
	}
	if jb["kept"] != true || jb["prompt"] != nil || jb["note"] != nil || jb["events"] == nil || jb["updated"] != b["updated"] || jb["title"] != "Lexer" {
		t.Errorf("job kept = %v", jb)
	}
	if out["keptThrough"] != patched["job"].(map[string]any)["updated"] {
		t.Errorf("keptThrough = %v, want the patched job's updated", out["keptThrough"])
	}
	// An event the pull request poller adds leaves updated where it was and
	// still reaches a client that holds the job
	if _, ok, err := jt.agent.jobs.setJobCI(b["id"].(string), func(j *job) bool {
		jt.agent.jobs.addEvent(j, "ci", "checks failed")
		return true
	}); !ok || err != nil {
		t.Fatalf("setJobCI = %v %v", ok, err)
	}
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs?all=1&keptThrough="+url.QueryEscape(out["keptThrough"].(string)), nil)
	jb = byID(out)[b["id"].(string)]
	events, _ := jb["events"].([]any)
	if jb["kept"] != true || jb["updated"] != b["updated"] || len(events) == 0 || events[len(events)-1].(map[string]any)["text"] != "checks failed" {
		t.Errorf("job after a poller event = %v", jb)
	}
	// A mark that is no time sends everything
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs?all=1&keptThrough=soon", nil)
	for _, j := range byID(out) {
		if j["kept"] != nil || j["prompt"] == nil {
			t.Errorf("bad mark left out %v", j)
		}
	}
	// View-only clients read briefs, which never carry them
	_, out = jt.do("view", http.MethodGet, "/api/mux/jobs?all=1&keptThrough="+url.QueryEscape(mark), nil)
	if _, has := out["keptThrough"]; has {
		t.Errorf("view-only list has keptThrough: %v", out)
	}
	// A newer Termote's ledger is sent whole, with no mark
	os.WriteFile(filepath.Join(jt.dir, jobsFile), []byte(`{"v":99,"jobs":[{"id":"x","title":"new","prompt":"p","state":"done","updated":"2026-01-01T00:00:00Z"}]}`), 0o600)
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs?all=1&keptThrough=2027-01-01T00:00:00Z", nil)
	if _, has := out["keptThrough"]; has || byID(out)["x"]["prompt"] != "p" {
		t.Errorf("newer ledger = %v", out)
	}
}

// A client that sends back the last list's listHash gets only that nothing
// changed while the list it would get is the same, keptThrough or not; an
// event the pull request poller adds, a change, a stale or empty hash and
// another role's list all come whole.
func TestJobListUnchanged(t *testing.T) {
	jt := newJobsTest(t)
	a := jt.create(map[string]any{"title": "Parser", "prompt": "Tidy the parser", "note": "a note", "pane": "w1:pa"})
	jt.create(map[string]any{"title": "Lexer", "prompt": "Tidy the lexer"})
	code, out := jt.do("full", http.MethodGet, "/api/mux/jobs?all=1", nil)
	hash, _ := out["listHash"].(string)
	if code != http.StatusOK || len(hash) != 32 || out["serverNow"] == nil {
		t.Fatalf("first list = %d %v", code, out)
	}
	mark := out["keptThrough"].(string)
	same := func(as, query, want string) {
		t.Helper()
		code, out := jt.do(as, http.MethodGet, "/api/mux/jobs?all=1"+query, nil)
		if code != http.StatusOK || out["unchanged"] != true || out["listHash"] != want || out["serverNow"] == nil || out["jobs"] != nil || len(out) != 3 {
			t.Errorf("%s list%s = %d %v, want unchanged", as, query, code, out)
		}
	}
	whole := func(as, query string) map[string]any {
		t.Helper()
		code, out := jt.do(as, http.MethodGet, "/api/mux/jobs?all=1"+query, nil)
		if code != http.StatusOK || out["unchanged"] != nil || len(out["jobs"].([]any)) != 2 || out["listHash"] == nil {
			t.Errorf("%s list%s = %d %v, want the whole list", as, query, code, out)
		}
		return out
	}
	same("full", "&listHash="+hash, hash)
	// keptThrough leaves out prompt and note, the hash still names the list
	// the client holds once it filled them in
	same("full", "&keptThrough="+url.QueryEscape(mark)+"&listHash="+hash, hash)
	kept := whole("full", "&keptThrough="+url.QueryEscape(mark)+"&listHash=stale")
	if kept["listHash"] != hash || kept["jobs"].([]any)[0].(map[string]any)["kept"] != true {
		t.Errorf("kept list = %v, want hash %s and kept jobs", kept, hash)
	}
	whole("full", "&listHash=")
	// A poller event leaves updated where it was and still changes the list
	if _, ok, err := jt.agent.jobs.setJobCI(a["id"].(string), func(j *job) bool {
		jt.agent.jobs.addEvent(j, "ci", "checks failed")
		return true
	}); !ok || err != nil {
		t.Fatalf("setJobCI = %v %v", ok, err)
	}
	afterCI := whole("full", "&listHash="+hash)["listHash"].(string)
	if afterCI == hash {
		t.Errorf("hash after a poller event = %s, unchanged", afterCI)
	}
	same("full", "&listHash="+afterCI, afterCI)
	code, patched := jt.do("full", http.MethodPatch, "/api/mux/jobs/"+a["id"].(string), map[string]any{"note": "newer", "updated": a["updated"]})
	if code != http.StatusOK {
		t.Fatalf("patch = %d %v", code, patched)
	}
	afterPatch := whole("full", "&listHash="+afterCI)["listHash"].(string)
	if afterPatch == afterCI {
		t.Errorf("hash after a change = %s, unchanged", afterPatch)
	}
	// A view-only client's list is another list, with a hash of its own
	view := whole("view", "&listHash="+afterPatch)["listHash"].(string)
	if view == afterPatch {
		t.Errorf("view-only hash = full one %s", view)
	}
	same("view", "&listHash="+view, view)
	whole("full", "&listHash="+view)
}
