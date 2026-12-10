package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHcOpencode is the OpenCode TUI the process walk finds under t2's
// program (pid 0: none) and the sessions the service confirms (id → its
// folder).
type fakeHcOpencode struct {
	mu        sync.Mutex
	pid       int
	start     string
	confirmed map[string]string
	asked     []string
}

func (f *fakeHcOpencode) run(pid int, start string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pid, f.start = pid, start
}

func fakeHcOpencodeOf(t *testing.T) *fakeHcOpencode {
	t.Helper()
	f := &fakeHcOpencode{confirmed: map[string]string{}}
	prev := hcAgentFinders
	t.Cleanup(func() { hcAgentFinders = prev })
	tui := func(int) (claudeProc, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.pid == 0 {
			return claudeProc{}, false
		}
		return claudeProc{agent: "opencode", pid: f.pid, procStart: f.start}, true
	}
	session := func(pid int) (AgentSession, bool) {
		p, ok := tui(pid)
		if !ok {
			return AgentSession{}, false
		}
		return AgentSession{Agent: "opencode", Status: "unknown", PID: p.pid, ProcStart: p.procStart}, true
	}
	hcAgentFinders.session = func(_ string, pid int) (AgentSession, bool) { return session(pid) }
	hcAgentFinders.sessionNow = session
	hcAgentFinders.opencodeTUI = tui
	hcAgentFinders.opencodeConfirm = func(id, dir string) (string, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.asked = append(f.asked, id)
		if d, ok := f.confirmed[id]; ok && d == dir {
			return "working", true
		}
		return "", false
	}
	return f
}

// opencodeLabels are the termote.opencode values written on addr.
func (s *hcSim) opencodeLabels(addr string) []string {
	var out []string
	for _, c := range s.core.callsOf("terminal.label") {
		var p struct {
			Terminal string
			Labels   map[string]string
		}
		json.Unmarshal(c.Params, &p)
		if v, ok := p.Labels[hcLabelOpencode]; ok && p.Terminal == addr {
			out = append(out, v)
		}
	}
	return out
}

// report emits a status event of t2 whose records name ids (app opencode).
func (s *hcSim) report(addr string, ids ...string) {
	recs := map[string]any{}
	for _, id := range ids {
		recs[id] = map[string]any{"app": "opencode", "state": "working", "title": "x"}
	}
	s.emit(addr, "status", map[string]any{"status": map[string]any{"app": "opencode", "state": "working"}, "records": recs})
}

// opencodeID is the session the Chat view of addr gets ("" none).
func opencodeID(t *testing.T, s *hcSim, addr string) string {
	t.Helper()
	for _, fresh := range []bool{false, true} {
		got, ok, err := s.m.agentSession(ctx5s(t), addr, fresh)
		if err != nil || !ok || got.Agent != "opencode" {
			t.Fatalf("fresh %v: %+v %v %v", fresh, got, ok, err)
		}
		if fresh {
			return got.ID
		}
	}
	return ""
}

// waitOpencode waits until addr's queue has bound what was reported.
func waitOpencode(t *testing.T, s *hcSim, addr string, cond func(st *hcOpencode) bool) {
	t.Helper()
	waitFor(t, func() bool {
		s.m.state.mu.Lock()
		defer s.m.state.mu.Unlock()
		st := s.m.state.opencode[addr]
		return st != nil && !st.running && len(st.pending) == 0 && cond(st)
	})
}

const (
	ocA = "ses_da22bf3a1ffeCCvQMDeHvHiUm6"
	ocB = "ses_da2272ff1ffe0tdfZgXvDbExbV"
)

func TestHcOpencodeRecords(t *testing.T) {
	var d struct {
		Records hcOpencodeRecords `json:"records"`
	}
	json.Unmarshal([]byte(`{"records":{"`+ocB+`":{"app":"opencode","state":"working","title":"T","msg":"m"},`+
		`"`+ocA+`":{"app":"opencode","state":"blocked","kind":"question"},`+
		`"ses_x":{"app":"claude","state":"working"},"notses":{"app":"opencode"},"ses_bad-id":{"app":"opencode"}}}`), &d)
	if !slices.Equal(d.Records, []string{ocB, ocA}) {
		t.Errorf("records %v", d.Records)
	}
	for _, raw := range []string{`{"records":null}`, `{"records":[1]}`, `{}`} {
		var e struct {
			Records hcOpencodeRecords `json:"records"`
		}
		json.Unmarshal([]byte(raw), &e)
		if len(e.Records) != 0 {
			t.Errorf("%s: %v", raw, e.Records)
		}
	}
}

func TestHcOpencodeLabel(t *testing.T) {
	owner := hcOpencodeOwner(7, "1")
	v := formatHcOpencodeLabel(hcOpencodeLabel{owner: owner, chosen: ocA, ids: []string{ocB, ocA}})
	if v != "o1 "+owner+" "+ocA+" "+ocB+" "+ocA {
		t.Fatalf("label %q", v)
	}
	if l, ok := parseHcOpencodeLabel(v); !ok || l.owner != owner || l.chosen != ocA || !slices.Equal(l.ids, []string{ocB, ocA}) {
		t.Errorf("parse %+v %v", l, ok)
	}
	if v := formatHcOpencodeLabel(hcOpencodeLabel{owner: owner, ids: []string{ocA}}); !strings.Contains(v, " - ") {
		t.Errorf("none chosen %q", v)
	}
	if v := formatHcOpencodeLabel(hcOpencodeLabel{owner: owner}); v != "" {
		t.Errorf("nothing to keep %q", v)
	}

	// At most 32 ids and 1 KiB: the oldest go, the chosen one stays.
	var ids []string
	for i := range 40 {
		ids = append(ids, "ses_"+strings.Repeat("a", 50)+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	v = formatHcOpencodeLabel(hcOpencodeLabel{owner: owner, chosen: ids[0], ids: ids})
	l, ok := parseHcOpencodeLabel(v)
	if !ok || len(v) > hcOpencodeLabelMax || len(l.ids) > hcOpencodeMaxIDs || l.chosen != ids[0] ||
		!slices.Contains(l.ids, ids[0]) || l.ids[len(l.ids)-1] != ids[39] {
		t.Errorf("bounded %d bytes, %d ids, %+v", len(v), len(l.ids), ok)
	}
	if err := (hcLabelParams{Terminal: "t2", Opencode: &v}).hcCheck(); err != nil {
		t.Errorf("check: %v", err)
	}

	for _, bad := range []string{"", "o2 " + owner + " -", "o1 xyz -", "o1 " + owner, "o1 " + owner + " ses_a-b",
		"o1 " + owner + " - ses_ok notses", "o1 " + owner + " - " + strings.Repeat("ses_a ", 33), strings.Repeat("x", 2000)} {
		if _, ok := parseHcOpencodeLabel(bad); ok {
			t.Errorf("parsed %q", bad)
		}
		if bad != "" {
			if err := (hcLabelParams{Terminal: "t2", Opencode: &bad}).hcCheck(); err == nil {
				t.Errorf("check took %q", bad)
			}
		}
	}
	empty := ""
	if err := (hcLabelParams{Terminal: "t2", Opencode: &empty}).hcCheck(); err != nil {
		t.Errorf("removing: %v", err)
	}
	b, _ := json.Marshal(hcLabelParams{Terminal: "t2", Opencode: &empty})
	if string(b) != `{"labels":{"termote.opencode":""},"terminal":"t2"}` {
		t.Errorf("marshal %s", b)
	}
}

// A session OpenCode reports is the Chat view's once the service confirms
// it in the pane's folder; it stays after the turn's end (no record), and
// the label keeps it.
func TestHcOpencodeSessionChosen(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	f.confirmed[ocA] = "/w/t2"
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Fatalf("before any report: %q", id)
	}
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocA })
	if id := opencodeID(t, s, "t2"); id != ocA {
		t.Fatalf("while working: %q", id)
	}
	owner := hcOpencodeOwner(7, "100")
	waitFor(t, func() bool {
		return slices.Equal(s.opencodeLabels("t2"), []string{"o1 " + owner + " " + ocA + " " + ocA})
	})

	// Idle: the record is gone, the session stays.
	s.report("t2")
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return len(st.latest) == 0 })
	if id := opencodeID(t, s, "t2"); id != ocA {
		t.Errorf("idle: %q", id)
	}
	if n := len(s.opencodeLabels("t2")); n != 1 {
		t.Errorf("idle wrote the label again: %v", s.opencodeLabels("t2"))
	}

	// Another folder's session, or one the service does not know: none.
	s.report("t2", ocB)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocB })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("unconfirmed: %q", id)
	}
	f.mu.Lock()
	f.confirmed[ocB] = "/elsewhere"
	f.mu.Unlock()
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("another folder: %q", id)
	}
}

// Two sessions at once (/new during a turn): no Chat view until a single
// one is named again, which is then chosen.
func TestHcOpencodeTwoSessions(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	f.confirmed[ocA], f.confirmed[ocB] = "/w/t2", "/w/t2"
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocA })
	s.report("t2", ocA, ocB)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return len(st.latest) == 2 })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("two sessions: %q", id)
	}
	s.report("t2", ocB)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocB })
	if id := opencodeID(t, s, "t2"); id != ocB {
		t.Errorf("one again: %q", id)
	}
	s.m.state.mu.Lock()
	ids := slices.Clone(s.m.state.opencode["t2"].ids)
	s.m.state.mu.Unlock()
	if !slices.Equal(ids, []string{ocA, ocB}) {
		t.Errorf("arrival order %v", ids)
	}
}

// An id printed by another program (no OpenCode TUI runs), one printed after
// OpenCode exited, or one reported to another OpenCode run is never taken.
func TestHcOpencodeUntrustedIDs(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.confirmed[ocA], f.confirmed[ocB] = "/w/t2", "/w/t2"

	// printf of a real id of the same folder from a shell.
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.owner == "" })
	if _, ok, _ := s.m.agentSession(ctx5s(t), "t2", true); ok {
		t.Error("a shell is no agent")
	}
	if n := len(s.opencodeLabels("t2")); n != 0 {
		t.Errorf("labels %v", s.opencodeLabels("t2"))
	}

	// OpenCode starts: the id printed before it is not its.
	f.run(7, "100")
	s.emit("t2", "foreground", map[string]any{"pid": 7, "name": "opencode", "cwd": "/w/t2"})
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.owner != "" })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("an id from before it started: %q", id)
	}
	s.report("t2", ocB)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocB })
	waitFor(t, func() bool { return len(s.opencodeLabels("t2")) == 1 })

	// It exits: the label goes; an id reported then is dropped.
	f.run(0, "")
	s.emit("t2", "foreground", map[string]any{"pid": 1001, "name": "zsh", "cwd": "/w/t2"})
	waitFor(t, func() bool { l := s.opencodeLabels("t2"); return len(l) == 2 && l[1] == "" })
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool {
		return st.owner == "" && len(st.ids) == 0 && slices.Equal(st.latest, []string{ocA})
	})

	// Another OpenCode run (new pid or start time): nothing from before.
	f.run(7, "200")
	s.emit("t2", "foreground", map[string]any{"pid": 7, "name": "opencode", "cwd": "/w/t2"})
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.owner == hcOpencodeOwner(7, "200") })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("after a new start: %q", id)
	}
}

// The state is the terminal's at its address and creation: a terminal
// reusing the address starts with nothing, restarted clears the label, and
// a removed one is forgotten.
func TestHcOpencodeTerminalLifecycle(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	f.confirmed[ocA] = "/w/t2"
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.chosen == ocA })
	waitFor(t, func() bool { return len(s.opencodeLabels("t2")) == 1 })
	label := s.opencodeLabels("t2")[0]

	// A reused address (another created_ms), without the label.
	rec := s.rec("t2")
	rec["created_ms"] = 999
	rec["labels"] = map[string]string{hcLabelSpace: "sp1", hcLabelTab: "tb1"}
	s.emit("t2", "created", rec)
	waitFor(t, func() bool {
		s.m.state.mu.Lock()
		defer s.m.state.mu.Unlock()
		st := s.m.state.opencode["t2"]
		return st == nil || st.created == 999
	})
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("reused address: %q", id)
	}

	// restarted: a new program on the same address; its label is removed.
	rec["labels"] = map[string]string{hcLabelSpace: "sp1", hcLabelTab: "tb1", hcLabelOpencode: label}
	s.emit("t2", "restarted", rec)
	waitFor(t, func() bool { l := s.opencodeLabels("t2"); return len(l) == 2 && l[1] == "" })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("restarted: %q", id)
	}

	for _, ev := range []string{"lost", "finished", "removed"} {
		s.report("t2", ocA)
		waitFor(t, func() bool {
			s.m.state.mu.Lock()
			defer s.m.state.mu.Unlock()
			return s.m.state.opencode["t2"] != nil
		})
		s.emit("t2", ev, map[string]any{"reason": "exited"})
		waitFor(t, func() bool {
			s.m.state.mu.Lock()
			defer s.m.state.mu.Unlock()
			return s.m.state.opencode["t2"] == nil
		})
	}
}

// After Termote restarts (a fresh snapshot), the label brings the idle
// session back for the same OpenCode, and is removed for another one.
func TestHcOpencodeLabelSurvivesARestart(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	f.confirmed[ocA] = "/w/t2"
	label := formatHcOpencodeLabel(hcOpencodeLabel{owner: hcOpencodeOwner(7, "100"), chosen: ocA, ids: []string{ocA}})
	s.mu.Lock()
	s.terms["t2"]["labels"] = map[string]string{hcLabelSpace: "sp1", hcLabelTab: "tb1", hcLabelOpencode: label}
	s.mu.Unlock()
	s.missed()
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.label == label })
	if id := opencodeID(t, s, "t2"); id != ocA {
		t.Errorf("after a restart: %q", id)
	}
	if n := len(s.opencodeLabels("t2")); n != 0 {
		t.Errorf("rewrote the same label: %v", s.opencodeLabels("t2"))
	}

	// Another OpenCode by then: the label is not its.
	f.run(8, "300")
	s.missed()
	waitFor(t, func() bool { l := s.opencodeLabels("t2"); return len(l) == 1 && l[0] == "" })
	if id := opencodeID(t, s, "t2"); id != "" {
		t.Errorf("another OpenCode: %q", id)
	}
}

// A failed label write never holds the stream, and is tried again at the
// next change.
func TestHcOpencodeLabelWriteRetries(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	s.mu.Lock()
	s.labelErr = "unavailable"
	s.mu.Unlock()
	s.report("t2", ocA)
	waitFor(t, func() bool { return len(s.opencodeLabels("t2")) == 1 })
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.label == "" })
	s.mu.Lock()
	s.labelErr = ""
	s.mu.Unlock()
	s.report("t2", ocA)
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return st.label != "" })
	if n := len(s.opencodeLabels("t2")); n != 2 {
		t.Errorf("writes %v", s.opencodeLabels("t2"))
	}
}

// No label is written on another program's terminal (no space): its state
// is kept in memory only.
func TestHcOpencodeNoLabelOutsideASpace(t *testing.T) {
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	f.confirmed[ocA] = "/w/t5"
	s.report("t5", ocA)
	waitOpencode(t, s, "t5", func(st *hcOpencode) bool { return st.chosen == ocA })
	if id := opencodeID(t, s, "t5"); id != ocA {
		t.Errorf("t5: %q", id)
	}
	if l := s.opencodeLabels("t5"); len(l) != 0 {
		t.Errorf("labels %v", l)
	}
}

// The service confirms a session only in the folder it records, compared
// as clean paths.
func TestConfirmOpencode(t *testing.T) {
	f := newFakeOpencode(t)
	dir := t.TempDir()
	f.set(func() {
		f.sessions[ocA] = json.RawMessage(`{"data":` + string(testOpencodeSession(ocA, "", "T", dir, 1000)) + `}`)
	})
	if _, ok := confirmOpencode(ocA, dir+string(filepath.Separator)); !ok {
		t.Error("same folder")
	}
	if _, ok := confirmOpencode(ocA, t.TempDir()); ok {
		t.Error("another folder")
	}
	if _, ok := confirmOpencode(ocB, dir); ok {
		t.Error("unknown session")
	}
	if _, ok := confirmOpencode(ocA, ""); ok {
		t.Error("no folder")
	}
}

// OpenCode clears its status as it quits, before its process is gone, and
// nothing follows: the TUI is looked for again a while later, and once it is
// gone its label is removed.
func TestHcOpencodeQuitClearsLabel(t *testing.T) {
	prev := hcOpencodeQuitRecheck
	hcOpencodeQuitRecheck = 10 * time.Millisecond
	t.Cleanup(func() { hcOpencodeQuitRecheck = prev })
	s := newHcSim(t)
	f := fakeHcOpencodeOf(t)
	f.run(7, "100")
	s.report("t2", ocA)
	owner := hcOpencodeOwner(7, "100")
	waitFor(t, func() bool {
		return slices.Equal(s.opencodeLabels("t2"), []string{"o1 " + owner + " " + ocA + " " + ocA})
	})
	s.emit("t2", "status", map[string]any{"status": nil, "records": nil})
	waitOpencode(t, s, "t2", func(st *hcOpencode) bool { return len(st.latest) == 0 })
	f.run(0, "")
	waitFor(t, func() bool {
		l := s.opencodeLabels("t2")
		return len(l) == 2 && l[1] == ""
	})
}
