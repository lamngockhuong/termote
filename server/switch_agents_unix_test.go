//go:build !windows

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Agents of these tests are processes of a table only: nothing real is found,
// signalled or typed to. Their ids are above every real one.
type worldProc struct {
	pid                  int
	start, kind, session string
	mux, pane, status    string
	screen               string
	// unread: how many reads of its status, and lost of its session, answer
	// nothing yet.
	unread, lost int
	// stubborn does not end when asked.
	stubborn bool
}

type agentWorld struct {
	mu    sync.Mutex
	t     *testing.T
	next  int
	procs map[int]*worldProc
	// ended are the processes asked to end, typed the lines typed.
	ended []int
	typed []string
	// noResume: a resume line starts nothing.
	noResume bool
	// peak is the most processes one conversation ever had.
	peak int
}

func (w *agentWorld) add(p worldProc) *worldProc {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.next++
	p.pid = w.next
	p.start = cmp.Or(p.start, "s"+strconv.Itoa(w.next))
	p.status = cmp.Or(p.status, "idle")
	p.screen = cmp.Or(p.screen, restScreens[p.kind])
	w.procs[p.pid] = &p
	n := 0
	for _, o := range w.procs {
		if o.session == p.session {
			n++
		}
	}
	w.peak = max(w.peak, n)
	return &p
}

func (w *agentWorld) in(mux, pane string) *worldProc {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.procs {
		if p.mux == mux && p.pane == pane {
			c := *p
			return &c
		}
	}
	return nil
}

// running is "backend/pane" of each process of session.
func (w *agentWorld) running(session string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, p := range w.procs {
		if p.session == session {
			out = append(out, p.mux+"/"+p.pane)
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (w *agentWorld) end(pid int, start string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.procs[pid]
	if p == nil || p.start != start {
		return os.ErrProcessDone
	}
	w.ended = append(w.ended, pid)
	if !p.stubborn {
		delete(w.procs, pid)
	}
	return nil
}

func (w *agentWorld) kindOf(pid int) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p := w.procs[pid]; p != nil {
		return p.kind
	}
	return ""
}

// restScreens are agents at rest, their input box empty.
var restScreens = map[string]string{
	"claude": "● Done.\n\n" + strings.Repeat("─", 60) + "\n❯ \n" + strings.Repeat("─", 60) + "\n  ? for shortcuts\n",
	"codex":  codexRows("› ", "", codexModelRow),
}

// worldMux is a moveMux whose panes run the agents of a world.
type worldMux struct {
	*moveMux
	w *agentWorld
	// text is what the shell of a pane shows.
	text map[string]string
	// blind: it knows that an agent runs, not its session.
	blind bool
	// starting: how many more times a pane answers that its shell is not
	// there yet; an error for a negative one. busy panes never are idle.
	starting map[string]int
	busy     map[string]bool
}

func (m *worldMux) Snapshot(context.Context) (Snapshot, error) {
	s := m.snap
	s.Backend, s.Groups = m.name, nil
	for _, g := range m.snap.Groups {
		g.Tabs = slices.Clone(g.Tabs)
		for t := range g.Tabs {
			g.Tabs[t].Panes = slices.Clone(g.Tabs[t].Panes)
			for i := range g.Tabs[t].Panes {
				p := &g.Tabs[t].Panes[i]
				if a := m.w.in(m.name, p.ID); a != nil {
					p.Agent = &AgentInfo{Name: a.kind, Status: a.status}
				}
			}
		}
		s.Groups = append(s.Groups, g)
	}
	return s, nil
}

func (m *worldMux) AgentSession(_ context.Context, pane string) (AgentSession, bool, error) {
	a := m.w.in(m.name, pane)
	if a == nil || m.blind {
		return AgentSession{}, false, nil
	}
	s := AgentSession{Agent: a.kind, ID: a.session, Status: a.status, PID: a.pid, ProcStart: a.start, Target: pane}
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	if p := m.w.procs[a.pid]; p != nil && p.unread > 0 {
		p.unread--
		s.Status = "unknown"
	} else if p != nil && p.lost > 0 {
		p.lost--
		s.ID = ""
	}
	return s, true, nil
}

func (m *worldMux) AgentSessionNow(ctx context.Context, pane string) (AgentSession, bool, error) {
	return m.AgentSession(ctx, pane)
}

func (m *worldMux) Capture(_ context.Context, pane string) (string, error) {
	if a := m.w.in(m.name, pane); a != nil {
		return a.screen, nil
	}
	return "", errUnknownPane
}

func (m *worldMux) Paste(context.Context, string, string) error             { return nil }
func (m *worldMux) SendKeySequence(context.Context, string, []string) error { return nil }

func (m *worldMux) EndInput(_ context.Context, pane string) error {
	a := m.w.in(m.name, pane)
	if a == nil || a.kind != "codex" {
		m.w.t.Errorf("Ctrl+D into %s of %s, which runs no Codex", pane, m.name)
		return errUnknownPane
	}
	return m.w.end(a.pid, a.start)
}

func (m *worldMux) PaneDir(_ context.Context, pane string) (string, string, error) {
	dir := ""
	m.eachTab(func(t *Tab) bool {
		for _, p := range t.Panes {
			if p.ID == pane {
				dir = p.Process.Cwd
			}
		}
		return dir != ""
	})
	if dir == "" {
		return "", "", errUnknownPane
	}
	return dir, m.name + pane, nil
}

func (m *worldMux) IdleShell(ctx context.Context, pane string) (string, int, bool, error) {
	if _, _, err := m.PaneDir(ctx, pane); err != nil {
		return "", 0, false, errTaskTargetGone
	}
	if a := m.w.in(m.name, pane); a != nil {
		return "", a.pid, false, nil
	}
	m.w.mu.Lock()
	defer m.w.mu.Unlock()
	switch n := m.starting[pane]; {
	case m.busy[pane]:
		return "vim", 1, false, nil
	case n > 0:
		m.starting[pane]--
		return "zsh", 1, false, nil
	case n < 0:
		m.starting[pane]++
		return "", 0, false, errTaskTargetGone
	}
	return "zsh", 0, true, nil
}

func (m *worldMux) ReadTaskText(_ context.Context, pane string, _ int) (string, error) {
	return cmp.Or(m.text[pane], "$ "), nil
}

var resumeLineRe = regexp.MustCompile(`(claude --resume|codex resume --no-daemon) ([0-9a-f-]+)`)

func (m *worldMux) TypeLine(_ context.Context, pane, line string) error {
	m.w.mu.Lock()
	m.w.typed = append(m.w.typed, line)
	no := m.w.noResume
	m.w.mu.Unlock()
	if g := resumeLineRe.FindStringSubmatch(line); g != nil && !no {
		m.w.add(worldProc{kind: strings.Fields(g[1])[0], session: g[2], mux: m.name, pane: pane})
	}
	return nil
}

const (
	swClaude = "aaaaaaaa-0000-4000-8000-000000000011"
	swCodex  = "aaaaaaaa-0000-4000-8000-000000000012"
	swOther  = "aaaaaaaa-0000-4000-8000-000000000013"
	swFourth = "aaaaaaaa-0000-4000-8000-000000000014"
	// swFirst is the process of swClaude at the start, the next two those of
	// swCodex and swOther.
	swFirst = 900_000_001
)

type agentSwitch struct {
	*switchTest
	w         *agentWorld
	tmux, hc  *worldMux
	jobs      *jobStore
	claude    string
	places    []placeSpec
	placeHome string
}

// newAgentSwitch is newSwitchTest with agents: Claude Code in %1 and Codex in
// %2 of api, another Claude Code in %5 of web.
func newAgentSwitch(t *testing.T) *agentSwitch {
	t.Helper()
	shortTasks(t)
	endWait, confirm, settle, seen := switchEndWait, switchConfirmWait, switchSettleWait, switchSeenWait
	procs, goos, open, status := agentProcs, switchGOOS, openLeftMux, switchStatusWait
	switchStatusWait = 100 * time.Millisecond
	switchEndWait, switchConfirmWait, switchSettleWait, switchSeenWait = 200*time.Millisecond, 500*time.Millisecond, 100*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() {
		switchEndWait, switchConfirmWait, switchSettleWait, switchSeenWait = endWait, confirm, settle, seen
		agentProcs, switchGOOS, openLeftMux, switchStatusWait = procs, goos, open, status
	})
	s := &agentSwitch{switchTest: newSwitchTest(t), w: &agentWorld{t: t, next: swFirst - 1, procs: map[int]*worldProc{}}}
	s.svc.Stop()
	switchGOOS = "linux"
	startOf := func(pid int) (string, bool) {
		s.w.mu.Lock()
		defer s.w.mu.Unlock()
		if p := s.w.procs[pid]; p != nil {
			return p.start, true
		}
		return "", false
	}
	agentProcs.start, agentProcs.end = startOf, s.w.end
	agentProcs.front = func(pid int) bool { _, ok := startOf(pid); return ok }
	agentProcs.under = func(root int) (claudeProc, bool) {
		start, ok := startOf(root)
		return claudeProc{agent: s.w.kindOf(root), pid: root, procStart: start}, ok
	}
	agentProcs.session = func(p claudeProc) (AgentSession, bool) {
		s.w.mu.Lock()
		defer s.w.mu.Unlock()
		a := s.w.procs[p.pid]
		if a.lost > 0 {
			a.lost--
			return AgentSession{}, false
		}
		return AgentSession{Agent: a.kind, ID: a.session, Status: a.status}, true
	}
	agentProcs.elsewhere = func(a AgentSession, not int) bool {
		s.w.mu.Lock()
		defer s.w.mu.Unlock()
		for pid, p := range s.w.procs {
			if p.session == a.ID && pid != not {
				return true
			}
		}
		return false
	}
	caps := &Caps{PaneLayout: true, RenamePane: true, RenameTab: true, Files: true, AgentChat: true}
	s.old.caps, s.new.caps = caps, caps
	s.old.idAs = func(kind string, n int) string {
		return map[string]string{"p": "%", "g": "$", "t": "@"}[kind] + strconv.Itoa(n+20)
	}
	s.new.idAs = func(kind string, n int) string {
		return map[string]string{"p": "t", "g": "sp", "t": "tb"}[kind] + strconv.Itoa(n+10)
	}
	s.tmux = &worldMux{moveMux: s.old, w: s.w, text: map[string]string{}}
	s.hc = &worldMux{moveMux: s.new, w: s.w, text: map[string]string{}}
	s.svc.muxes["tmux"], s.svc.muxes["hc"] = s.tmux, s.hc
	openLeftMux = func(_ context.Context, _ serveConfig, backend string) (Mux, error) { return s.svc.muxes[backend], nil }
	s.claude = realTemp(t)
	codex := realTemp(t)
	t.Setenv("CLAUDE_CONFIG_DIR", s.claude)
	t.Setenv("CODEX_HOME", codex)
	at := time.Now().Add(-time.Minute)
	writeClaudeSession(t, s.claude, s.folder("a"), swClaude, claudeRows(s.folder("a"), "main", "first"), at)
	writeClaudeSession(t, s.claude, s.folder("d"), swOther, claudeRows(s.folder("d"), "main", "second"), at)
	writeHistoryRollout(t, codex, swCodex, s.folder("b"), "third", at)
	s.old.eachTab(func(tab *Tab) bool {
		for i := range tab.Panes {
			tab.Panes[i].Agent = nil
		}
		return false
	})
	s.w.add(worldProc{kind: "claude", session: swClaude, mux: "tmux", pane: "%1"})
	s.w.add(worldProc{kind: "codex", session: swCodex, mux: "tmux", pane: "%2"})
	s.w.add(worldProc{kind: "claude", session: swOther, mux: "tmux", pane: "%5"})
	jobsDir := filepath.Join(s.stateDir(), "jobs")
	jobs, err := newJobStore(jobsDir)
	if err != nil {
		t.Fatal(err)
	}
	s.jobs = jobs
	s.svc.serve = func(m Mux) http.Handler {
		cfg := testConfig(t)
		cfg.JobsDir, cfg.InstanceDir, cfg.Places = jobsDir, s.stateDir(), s.places
		cfg.PlaceEnv.home = s.placeHome
		h, hub, _, err := buildServer(cfg, m)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { hub.shutdown(context.Background()) })
		return h
	}
	s.svc.route = switchAgentRoute
	if err := s.svc.Start(); err != nil {
		t.Fatal(err)
	}
	s.svc.calls = nil
	return s
}

// agentStates are "workspace/name:state[:reason]" of r's agents.
func agentStates(r switchResult) string {
	var out []string
	for _, a := range r.Agents {
		s := a.Workspace + "/" + a.Name + ":" + a.State
		if a.Reason != "" {
			s += ":" + a.Reason
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (s *agentSwitch) agentOf(pane string) jobAgent {
	p := s.w.in("tmux", pane)
	return jobAgent{Key: pane, PaneID: pane, Kind: p.kind, GroupID: "$1", Ref: "api", PID: p.pid, Start: p.start, Session: p.session}
}

func (s *agentSwitch) ledger() jobFile {
	s.svc.t.Helper()
	b, err := os.ReadFile(s.jobs.path())
	if err != nil {
		s.svc.t.Fatal(err)
	}
	var f jobFile
	if err := json.Unmarshal(b, &f); err != nil {
		s.svc.t.Fatal(err)
	}
	return f
}

func (s *agentSwitch) seed(op func(f *jobFile)) {
	s.svc.t.Helper()
	if err := s.jobs.changeFile(func(f *jobFile) error { op(f); return nil }); err != nil {
		s.svc.t.Fatal(err)
	}
}

// allInHc: every conversation goes on in hc, once.
func (s *agentSwitch) allInHc(what string) {
	s.svc.t.Helper()
	for _, id := range []string{swClaude, swCodex, swOther} {
		if got := s.w.running(id); !strings.HasPrefix(got, "hc/") || strings.Contains(got, " ") {
			s.svc.t.Errorf("%s: %s runs in %q", what, id, got)
		}
	}
	if s.w.peak != 1 {
		s.svc.t.Errorf("%s: a conversation had %d processes at once", what, s.w.peak)
	}
}

func TestSwitchTakesAgents(t *testing.T) {
	s := newAgentSwitch(t)
	r, code := s.run("hc", "--dry-run")
	if code != 0 || agentStates(r) != "api/claude:moves api/codex:moves web/claude:moves" {
		t.Fatalf("dry run: %d %s", code, agentStates(r))
	}
	if r, code = s.run("hc", "--yes", "--agents"); code != 0 || agentStates(r) != "api/claude:moved api/codex:moved web/claude:moved" {
		t.Fatalf("switch: %d %s\n%s", code, agentStates(r), s.stderr.String())
	}
	s.allInHc("moved")
	// In the default mode: Claude Code asks, no flag of Codex.
	for _, l := range s.w.typed {
		l = strings.Replace(l, " '--permission-mode' 'manual'", "", 1)
		if !regexp.MustCompile(`^(claude --resume|codex resume --no-daemon) [0-9a-f-]{36}$`).MatchString(l) {
			t.Errorf("typed %q", l)
		}
	}
	if fileExists(filepath.Join(s.stateDir(), switchHoldFile)) {
		t.Error("the hold was left")
	}
	b, _ := os.ReadFile(s.switchRecordPath())
	for _, no := range []string{"first", "second", "third", "--resume", "Done."} {
		if strings.Contains(string(b), no) {
			t.Errorf("the record holds %q", no)
		}
	}
	if st, err := os.Stat(s.switchRecordPath()); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("record: %v %v", st, err)
	}
}

// Without the choice no agent is ended or resumed, nor recorded.
func TestSwitchLeavesAgentsUnasked(t *testing.T) {
	s := newAgentSwitch(t)
	if r, code := s.run("hc", "--yes"); code != 0 || len(r.Agents) != 0 {
		t.Fatalf("switch: %d %s", code, agentStates(r))
	}
	if len(s.w.ended)+len(s.w.typed) != 0 {
		t.Errorf("ended %v, typed %v", s.w.ended, s.w.typed)
	}
	b, _ := os.ReadFile(s.switchRecordPath())
	if strings.Contains(string(b), swClaude) || strings.Contains(string(b), `"agents"`) {
		t.Errorf("record %s", b)
	}
}

func TestSwitchAgentsStay(t *testing.T) {
	draft := strings.Replace(restScreens["claude"], "❯ ", "❯ not sent", 1)
	for name, tc := range map[string]struct {
		set  func(s *agentSwitch, p *worldProc)
		want string
	}{
		"working":        {func(_ *agentSwitch, p *worldProc) { p.status = "working" }, staysWorking},
		"a dialog":       {func(_ *agentSwitch, p *worldProc) { p.status = "blocked" }, staysDialog},
		"unknown status": {func(_ *agentSwitch, p *worldProc) { p.status = "unknown" }, staysStatus},
		"no session":     {func(_ *agentSwitch, p *worldProc) { p.session = "" }, staysNoSession},
		"odd session":    {func(_ *agentSwitch, p *worldProc) { p.session = "x; rm -rf /" }, staysNoSession},
		"not in history": {func(_ *agentSwitch, p *worldProc) { p.session = histID3 }, staysHistory},
		"another agent":  {func(_ *agentSwitch, p *worldProc) { p.kind = "gemini" }, staysKind},
		"a draft":        {func(_ *agentSwitch, p *worldProc) { p.screen = draft }, staysDraft},
		"no input box":   {func(_ *agentSwitch, p *worldProc) { p.screen = "hello" }, staysUnread},
		"background": {func(_ *agentSwitch, p *worldProc) {
			p.screen = "✻ Baked for 5s · done 9:10 AM · 1 shell still running\n\n" + strings.TrimPrefix(restScreens["claude"], "● Done.\n\n")
		}, staysBackground},
		"open elsewhere": {func(s *agentSwitch, p *worldProc) {
			s.w.add(worldProc{kind: "claude", session: p.session, mux: "none"})
		}, staysShared},
		"its job's prompt": {func(s *agentSwitch, p *worldProc) {
			s.seed(func(f *jobFile) {
				f.Jobs = []job{{ID: "j1", Title: "x", State: "active", Agent: &jobAgent{Key: "%1", Kind: "claude", PID: p.pid, Start: p.start},
					Dispatch: &jobDispatch{Prompt: true}}}
			})
		}, staysJob},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAgentSwitch(t)
			tc.set(s, s.w.procs[swFirst])
			r, code := s.run("hc", "--dry-run")
			if code != 0 || len(r.Agents) != 3 || r.Agents[0].State != agentStays || r.Agents[0].Reason != tc.want || staysWords[tc.want] == "" {
				t.Errorf("%d %s", code, agentStates(r))
			}
		})
	}
	t.Run("on Windows", func(t *testing.T) {
		s := newAgentSwitch(t)
		switchGOOS = "windows"
		if r, _ := s.run("hc", "--dry-run"); agentStates(r) != "api/claude:stays:windows api/codex:stays:windows web/claude:stays:windows" {
			t.Error(agentStates(r))
		}
	})
	t.Run("it runs the switch", func(t *testing.T) {
		s := newAgentSwitch(t)
		s.env["TMUX_PANE"], s.env["TMUX"] = "%1", "/tmp/tmux-1/default,1,0"
		if r, _ := s.run("hc", "--dry-run"); !strings.HasPrefix(agentStates(r), "api/claude:stays:self") {
			t.Error(agentStates(r))
		}
	})
	t.Run("its folder is gone", func(t *testing.T) {
		s := newAgentSwitch(t)
		if err := os.RemoveAll(s.folder("a")); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.run("hc", "--dry-run"); r.Agents[0].State != agentStays {
			t.Error(agentStates(r))
		}
	})
}

// Two agents in one folder each go on in their own pane.
func TestSwitchAgentsOfOneFolder(t *testing.T) {
	s := newAgentSwitch(t)
	p := s.w.procs[swFirst+1]
	p.kind, p.session, p.screen = "claude", swFourth, restScreens["claude"]
	s.old.snap.Groups[0].Tabs[0].Panes[1].Process.Cwd = s.folder("a")
	writeClaudeSession(t, s.claude, s.folder("a"), swFourth, claudeRows(s.folder("a"), "main", "fourth"), time.Now().Add(-time.Minute))
	if r, code := s.run("hc", "--yes", "--agents"); code != 0 || agentStates(r) != "api/claude:moved api/claude:moved web/claude:moved" {
		t.Fatalf("%d %s", code, agentStates(r))
	}
	panes := s.new.snap.Groups[0].Tabs[0].Panes
	if s.w.running(swClaude) != "hc/"+panes[0].ID || s.w.running(swFourth) != "hc/"+panes[1].ID {
		t.Errorf("%s, %s", s.w.running(swClaude), s.w.running(swFourth))
	}
}

// An agent that is not as it was chosen any more, once the new backend runs.
func TestSwitchAgentChangedMeanwhile(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(s *agentSwitch, p *worldProc)
		want string
	}{
		"it works":              {func(_ *agentSwitch, p *worldProc) { p.status = "working" }, staysWorking},
		"its pid is used again": {func(_ *agentSwitch, p *worldProc) { p.start = "later" }, staysGone},
		"its pane is used again": {func(s *agentSwitch, p *worldProc) {
			p.pane = "%9"
			s.w.next++
			s.w.procs[s.w.next] = &worldProc{pid: s.w.next, start: "x", kind: "claude", session: swFourth, mux: "tmux", pane: "%1", status: "idle"}
		}, staysChanged},
		"another conversation": {func(_ *agentSwitch, p *worldProc) { p.session = histID3 }, staysChanged},
		"it said more": {func(s *agentSwitch, _ *worldProc) {
			f, _ := os.OpenFile(filepath.Join(s.claude, "projects", claudeProjectName(s.folder("a")), swClaude+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
			f.WriteString("{}\n")
			f.Close()
		}, staysChanged},
		"it does not end": {func(_ *agentSwitch, p *worldProc) { p.stubborn = true }, staysNotEnded},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAgentSwitch(t)
			serve := s.svc.serve
			s.svc.serve = func(m Mux) http.Handler {
				if m == Mux(s.hc) {
					s.w.mu.Lock()
					defer s.w.mu.Unlock()
					tc.set(s, s.w.procs[swFirst])
				}
				return serve(m)
			}
			r, code := s.run("hc", "--yes", "--agents")
			if code != 0 || agentStates(r) != "api/claude:stays:"+tc.want+" api/codex:moved web/claude:moved" {
				t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
			}
			if strings.Contains(s.w.running(swClaude), "hc/") {
				t.Error("it was resumed")
			}
			if tc.want != staysNotEnded && slices.Contains(s.w.ended, swFirst) {
				t.Error("it was asked to end")
			}
		})
	}
}

// onHc runs set, under the world's lock, when the server starts on hc.
func (s *agentSwitch) onHc(set func()) {
	serve := s.svc.serve
	s.svc.serve = func(m Mux) http.Handler {
		if m == Mux(s.hc) {
			s.w.mu.Lock()
			defer s.w.mu.Unlock()
			set()
		}
		return serve(m)
	}
}

// What a server that just started has not read yet keeps no agent back.
func TestSwitchAgentStatusUnknownAtFirst(t *testing.T) {
	const all = "api/claude:moved api/codex:moved web/claude:moved"
	for name, set := range map[string]func(p *worldProc){
		"status":  func(p *worldProc) { p.unread = 3 },
		"session": func(p *worldProc) { p.lost = 8 },
	} {
		t.Run(name, func(t *testing.T) {
			s := newAgentSwitch(t)
			switchStatusWait = 20 * time.Second
			s.onHc(func() { set(s.w.procs[swFirst]); set(s.w.procs[swFirst+1]) })
			if r, code := s.run("hc", "--yes", "--agents"); code != 0 || agentStates(r) != all {
				t.Errorf("%d %s", code, agentStates(r))
			}
		})
	}
	t.Run("in the preview", func(t *testing.T) {
		s := newAgentSwitch(t)
		switchStatusWait = 20 * time.Second
		s.w.procs[swFirst].unread, s.w.procs[swFirst+1].unread = 3, 3
		if r, _ := s.run("hc", "--dry-run"); agentStates(r) != strings.ReplaceAll(all, "moved", "moves") {
			t.Error(agentStates(r))
		}
	})
	t.Run("and never known", func(t *testing.T) {
		s := newAgentSwitch(t)
		s.onHc(func() { s.w.procs[swFirst].status = "unknown" })
		if r, _ := s.run("hc", "--yes", "--agents"); agentStates(r) != "api/claude:stays:status api/codex:moved web/claude:moved" || slices.Contains(s.w.ended, swFirst) {
			t.Errorf("%s, ended %v", agentStates(r), s.w.ended)
		}
	})
}

// A pane just made shows its shell a moment later. One that runs something
// keeps its agent where it is, and nothing is typed there.
func TestSwitchAgentPaneNotReadyAtFirst(t *testing.T) {
	for name, n := range map[string]int{"not idle": 4, "not found": -4} {
		t.Run(name, func(t *testing.T) {
			s := newAgentSwitch(t)
			taskNewShellWait = 20 * time.Second
			s.hc.starting = map[string]int{}
			for i := range 30 {
				s.hc.starting["t"+strconv.Itoa(i)] = n
			}
			if r, code := s.run("hc", "--yes", "--agents"); code != 0 || agentStates(r) != "api/claude:moved api/codex:moved web/claude:moved" {
				t.Errorf("%d %s", code, agentStates(r))
			}
		})
	}
	t.Run("busy", func(t *testing.T) {
		s := newAgentSwitch(t)
		s.hc.busy = map[string]bool{}
		for i := range 30 {
			s.hc.busy["t"+strconv.Itoa(i)] = true
		}
		r, code := s.run("hc", "--yes", "--agents")
		if code != 0 || agentStates(r) != "api/claude:stays:target_busy api/codex:stays:target_busy web/claude:stays:target_busy" || len(s.w.ended)+len(s.w.typed) != 0 {
			t.Errorf("%d %s, ended %v, typed %v", code, agentStates(r), s.w.ended, s.w.typed)
		}
		if said := s.stderr.String(); !strings.Contains(said, "api: claude stays in tmux: its pane in herdr-core runs something else") {
			t.Error(said)
		}
	})
}

// The preview lists as staying only what stays, and tells two agents of one
// kind in a workspace apart.
func TestSwitchAgentsPreview(t *testing.T) {
	s := newAgentSwitch(t)
	s.w.add(worldProc{kind: "claude", session: swFourth, mux: "tmux", pane: "%4", status: "working"})
	writeClaudeSession(t, s.claude, s.folder("c"), swFourth, claudeRows(s.folder("c"), "main", "fourth"), time.Now().Add(-time.Minute))
	r, _ := s.run("hc", "--dry-run", "--agents")
	said := s.stderr.String()
	_, rest, _ := strings.Cut(said, "Still running there, and not seen in Termote until you go back:\n")
	rest, _, ok := strings.Cut(rest, "Jobs and questions of the agents that stay wait until you go back.\n")
	if !ok || rest != "  api / tab 2: claude (working)\n" ||
		!strings.Contains(said, "  api / code: claude\n") || !strings.Contains(said, "  api / tab 2: claude (it works)\n") || !strings.Contains(said, "  api: codex\n") {
		t.Error(said)
	}
	if len(r.Running) != 1 || r.Running[0].Tab != "tab 2" || r.Agents[0].Tab != "code" || r.Agents[1].Tab != "" {
		t.Errorf("%+v %+v", r.Running, r.Agents)
	}
	// Without the choice they all stay, those that could go marked.
	if r, _ = s.run("hc", "--dry-run"); len(r.Running) != 4 || !r.Running[0].CanMove || r.Running[2].CanMove {
		t.Errorf("%+v", r.Running)
	}
	// Nobody stays: no word of agents that do.
	delete(s.w.procs, swFirst+3)
	s.stderr.Reset()
	s.run("hc", "--dry-run", "--agents")
	if said := s.stderr.String(); strings.Contains(said, "Still running") || strings.Contains(said, "Jobs and questions") {
		t.Error(said)
	}
}

func TestLayoutLabels(t *testing.T) {
	a := func(id string) layoutPaneInfo { return layoutPaneInfo{ID: id, Agent: "claude"} }
	tab := func(name string, panes ...layoutPaneInfo) layoutTab { return layoutTab{Name: name, Panes: panes} }
	l := backendLayout{Groups: []layoutGroup{
		{Tabs: []layoutTab{tab("x", a("1"), a("2")), tab("x", a("3")), tab("", a("4")), tab("y", a("5"), layoutPaneInfo{ID: "6", Program: "vim"})}},
		{Tabs: []layoutTab{tab("z", a("7"))}},
	}}
	want := map[string]string{"1": "x, tab 1, pane 1", "2": "x, tab 1, pane 2", "3": "x, tab 2", "4": "tab 3", "5": "y"}
	if got := layoutLabels(l); !maps.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// An agent that could not come along when the user was asked does not, even if
// it could by now.
func TestSwitchTakesOnlyWhatWasShown(t *testing.T) {
	one := func(pane, session, start string) *switchAgent {
		return &switchAgent{movingAgent: movingAgent{Pane: pane, Session: session, PID: 2, Start: start}, State: agentChosen}
	}
	now := []*switchAgent{one("%1", "a", "s"), one("%1", "a", "t"), one("%2", "b", "s")}
	shownAgain(now, []*switchAgent{one("%1", "a", "s")})
	if now[0].State != agentChosen || now[1].Why != staysNew || now[2].Why != staysNew {
		t.Errorf("%+v %+v %+v", now[0], now[1], now[2])
	}
}

func TestSwitchAgentResumeFails(t *testing.T) {
	s := newAgentSwitch(t)
	s.w.noResume = true
	r, code := s.run("hc", "--yes", "--agents")
	if code != 0 || agentStates(r) != "api/claude:failed:not_started api/codex:failed:not_started web/claude:failed:not_started" {
		t.Fatalf("%d %s", code, agentStates(r))
	}
	if want := "cd '" + s.folder("a") + "' && claude --resume " + swClaude; r.Agents[0].Command != want || !strings.Contains(s.stderr.String(), want) {
		t.Errorf("command %q\n%s", r.Agents[0].Command, s.stderr.String())
	}
	// It is over: the same command has nothing to go on with.
	if _, code := s.run("hc", "--yes", "--agents"); code != backendRefused {
		t.Errorf("again: %d", code)
	}
}

// No agent is touched when the new backend does not start.
func TestSwitchAgentsRollBack(t *testing.T) {
	s := newAgentSwitch(t)
	s.svc.fail = "hc"
	if _, code := s.run("hc", "--yes", "--agents"); code != backendRolledBack || s.savedMux() != "tmux" {
		t.Fatalf("exit %d, %s", code, s.savedMux())
	}
	if len(s.w.ended)+len(s.w.typed) != 0 || readSwitchHold(s.stateDir()) != nil {
		t.Errorf("ended %v, typed %v", s.w.ended, s.w.typed)
	}
}

// seedJobs: j1 is the job of the agent in %1, with an orchestrator that
// stays; j2 that of %2, made by the agent in %1. Each agent asked a question,
// and each owner has a job on a machine.
func (s *agentSwitch) seedJobs() {
	a1, a2, now := s.agentOf("%1"), s.agentOf("%2"), time.Now().UTC()
	exp := now.Add(time.Hour).Format(time.RFC3339Nano)
	s.seed(func(f *jobFile) {
		f.Jobs = []job{
			{ID: "j1", Title: "one", State: "active", CreatedBy: "%9", StartedBy: "%9", Workspace: "$1", Agent: &a1, Worktree: &jobTree{GroupID: "$1"},
				Run: &jobRun{Check: true}, Dispatch: &jobDispatch{AgentKey: "%1"}, Check: &jobCheck{},
				Grants:  []grant{{ID: "g1", Agent: a1, Kind: "command", Created: now.Format(time.RFC3339Nano), Expires: exp}},
				Created: now, Updated: now},
			{ID: "j2", Title: "two", State: "active", CreatedBy: "%1", StartedBy: "%1", Workspace: "$1", Agent: &a2, Created: now, Updated: now},
			{ID: "j3", Title: "three", State: "todo", CreatedBy: "%9", Workspace: "$1", Created: now, Updated: now},
		}
		f.Asks = []ask{
			{ID: "Q1", Text: "?", CreatedBy: "%1", Agent: a1, State: askOpen, Created: now, Updated: now},
			{ID: "Q2", Text: "?", CreatedBy: "%2", Agent: a2, State: askOpen, Created: now, Updated: now},
		}
		f.Remote = []remoteJob{{Machine: "m", Job: "r1", Owner: "%1"}, {Machine: "m", Job: "r2", Owner: "%9"}}
	})
}

// The jobs, questions and owners of an agent that moved follow it; those of
// one that stayed do not.
func TestSwitchRelinks(t *testing.T) {
	s := newAgentSwitch(t)
	s.seedJobs()
	s.w.procs[swFirst+1].status = "working"
	before, _ := os.ReadFile(s.jobs.path())
	r, code := s.run("hc", "--yes", "--agents")
	if code != 0 || agentStates(r) != "api/claude:moved web/claude:moved api/codex:stays:working" {
		t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
	}
	f := s.ledger()
	at := strings.TrimPrefix(s.w.running(swClaude), "hc/")
	group := s.new.snap.Groups[0].ID
	now := s.w.in("hc", at)
	j1, j2, j3 := f.Jobs[0], f.Jobs[1], f.Jobs[2]
	if j1.Agent.Key != at || j1.Agent.PaneID != at || j1.Agent.PID != now.pid || j1.Agent.Start != now.start || j1.Agent.Session != swClaude || j1.Agent.GroupID != group ||
		j1.Workspace != group || j1.Worktree.GroupID != group || j1.CreatedBy != "%9" || j1.StartedBy != "%9" {
		t.Errorf("j1 %+v %+v", j1, *j1.Agent)
	}
	// What was allowed was for the process that ended.
	if j1.Grants[0].Revoked == "" || j1.Dispatch.AgentKey != "" || j1.State != "review" || j1.Check.Error != checkUnapproved || r.Links.Grants != 1 || r.Links.Runs != 1 {
		t.Errorf("approvals: %+v %+v %+v links %+v", j1.Grants[0], *j1.Dispatch, *j1.Check, r.Links)
	}
	if j2.CreatedBy != at || j2.StartedBy != at || j2.Agent.Key != "%2" || j2.Workspace != "$1" {
		t.Errorf("j2 %+v %+v", j2, *j2.Agent)
	}
	if j3.CreatedBy != "%9" || j3.Workspace != "$1" {
		t.Errorf("j3 %+v", j3)
	}
	if f.Asks[0].CreatedBy != at || f.Asks[0].Agent.Key != at || f.Asks[1].CreatedBy != "%2" || f.Asks[1].Agent.Key != "%2" {
		t.Errorf("asks %+v", f.Asks)
	}
	if f.Remote[0].Owner != at || f.Remote[1].Owner != "%9" {
		t.Errorf("remote %+v", f.Remote)
	}
	p := filepath.Join(s.stateDir(), "jobs", jobsBackupFile)
	b, err := os.ReadFile(p)
	if err != nil || string(b) != string(before) {
		t.Errorf("backup: %v\n%s", err, b)
	}
	if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("backup: %v %v", st, err)
	}
}

// A backend that does not name an agent's session (Herdr without its
// integration) still has it moved and its jobs kept, by its process.
func TestSwitchAgentsBlindBackend(t *testing.T) {
	s := newAgentSwitch(t)
	s.seedJobs()
	s.hc.blind = true
	if r, code := s.run("hc", "--yes", "--agents"); code != 0 || agentStates(r) != "api/claude:moved api/codex:moved web/claude:moved" {
		t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
	}
	at := strings.TrimPrefix(s.w.running(swClaude), "hc/")
	if a := s.ledger().Jobs[0].Agent; a.Key != at || a.Session != swClaude || a.PID != 0 || !strings.Contains(s.stderr.String(), "cannot follow its jobs") {
		t.Errorf("%+v\n%s", *a, s.stderr.String())
	}
	if r, code := s.run("tmux", "--yes", "--agents"); code != 0 || s.w.running(swClaude) != "tmux/%1" || s.ledger().Jobs[0].Agent.Key != "%1" {
		t.Errorf("back: %d %s", code, agentStates(r))
	}
}

// A grant of an agent never reaches one in its old pane with its old session.
func TestRelinkEndsGrantsEverywhere(t *testing.T) {
	js, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := movingAgent{Kind: "claude", Session: swClaude, PID: 5, Start: "s", Key: "w1:p1", Group: "w1"}
	// Herdr names no process: the session stands for it.
	rec := jobAgent{Key: "w1:p1", Kind: "claude", Session: swClaude}
	exp := time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	js.changeFile(func(f *jobFile) error {
		f.Jobs = []job{{ID: "a", State: "active", CreatedBy: "w1:p2", Grants: []grant{{ID: "g", Agent: rec, Expires: exp}}}}
		return nil
	})
	got, err := js.relink(old, jobAgent{Key: "t1", Kind: "claude", Session: swClaude, PID: 6, Start: "t"})
	if err != nil || got != (relinked{Grants: 1}) {
		t.Errorf("%+v %v", got, err)
	}
	if again, err := js.relink(old, jobAgent{Key: "t1"}); err != nil || again != (relinked{}) {
		t.Errorf("again: %+v %v", again, err)
	}
}

// A move cut short at every step goes on, and ends as one that was not.
func TestSwitchAgentsInterrupted(t *testing.T) {
	for _, done := range []bool{false, true} {
		t.Run("carried out "+strconv.FormatBool(done), func(t *testing.T) {
			cuts := 0
			for n := 1; ; n++ {
				s := newAgentSwitch(t)
				s.seedJobs()
				s.svc.cut, s.svc.done = n, done
				_, code := s.run("hc", "--yes", "--agents")
				if code == 0 {
					break
				}
				if code != backendUnfinished {
					t.Fatalf("cut %d: exit %d\n%s", n, code, s.stderr.String())
				}
				cuts++
				if r, code := s.run("hc", "--yes", "--agents"); code != 0 {
					t.Fatalf("cut %d, again: exit %d %s\n%s", n, code, agentStates(r), s.stderr.String())
				}
				s.allInHc("cut " + strconv.Itoa(n))
				j := s.ledger().Jobs[0]
				events := 0
				for _, e := range j.Events {
					if e.Kind == "agent" {
						events++
					}
				}
				if j.Agent.Key != strings.TrimPrefix(s.w.running(swClaude), "hc/") || events != 1 {
					t.Errorf("cut %d: agent %+v, %d events", n, *j.Agent, events)
				}
				if b, _ := os.ReadFile(filepath.Join(s.stateDir(), "jobs", jobsBackupFile)); !strings.Contains(string(b), `"%1"`) {
					t.Errorf("cut %d: the backup is not from before", n)
				}
			}
			if cuts < 10 {
				t.Errorf("only %d steps", cuts)
			}
		})
	}
}

// A move cut short goes on without the choice only for what was ended.
func TestSwitchAgentsGoOnWithout(t *testing.T) {
	s := newAgentSwitch(t)
	s.svc.cut, s.svc.done = 2, true
	if _, code := s.run("hc", "--yes", "--agents"); code != backendUnfinished {
		t.Fatalf("exit %d", code)
	}
	r, code := s.run("hc", "--yes")
	if code != 0 || agentStates(r) != "api/claude:moved api/codex:stays:not_asked web/claude:stays:not_asked" {
		t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
	}
	if s.w.running(swCodex) != "tmux/%2" {
		t.Error("an agent was taken unasked")
	}
}

func TestSwitchAgentsBack(t *testing.T) {
	t.Run("with them", func(t *testing.T) {
		s := newAgentSwitch(t)
		s.seedJobs()
		if _, code := s.run("hc", "--yes", "--agents"); code != 0 {
			t.Fatal(code)
		}
		// A line is half typed in %2, and an agent began in hc.
		s.tmux.text["%2"] = "$ make te"
		web := &s.new.snap.Groups[1]
		web.Tabs = append(web.Tabs, Tab{ID: "tb9", Name: "x", Panes: []Pane{{ID: "t9", Process: web.Tabs[0].Panes[0].Process}}})
		s.w.add(worldProc{kind: "claude", session: swFourth, mux: "hc", pane: "t9"})
		if r, code := s.run("tmux", "--dry-run"); code != 0 || agentStates(r) != "api/claude:moves api/codex:moves web/claude:moves web/claude:stays:started_there" {
			t.Fatalf("dry run: %d %s", code, agentStates(r))
		}
		r, code := s.run("tmux", "--yes", "--agents")
		if code != 0 || agentStates(r) != "api/claude:moved api/codex:moved web/claude:moved web/claude:stays:started_there" {
			t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
		}
		if s.w.running(swClaude) != "tmux/%1" || s.w.running(swOther) != "tmux/%5" || s.w.running(swFourth) != "hc/t9" {
			t.Errorf("%s, %s, %s", s.w.running(swClaude), s.w.running(swOther), s.w.running(swFourth))
		}
		tabs := s.old.snap.Groups[0].Tabs
		if last := tabs[len(tabs)-1]; len(tabs) != 3 || s.w.running(swCodex) != "tmux/"+last.Panes[0].ID {
			t.Errorf("codex runs in %s, tabs %+v", s.w.running(swCodex), tabs)
		}
		if f := s.ledger(); f.Jobs[0].Agent.Key != "%1" || f.Jobs[0].Workspace != "$1" || f.Jobs[1].CreatedBy != "%1" {
			t.Errorf("%+v", f.Jobs)
		}
		// And there again.
		if r, code := s.run("hc", "--yes", "--agents"); code != 0 || !strings.HasPrefix(agentStates(r), "api/claude:moved") {
			t.Errorf("there again: %d %s\n%s", code, agentStates(r), s.stderr.String())
		}
	})
	t.Run("without them", func(t *testing.T) {
		s := newAgentSwitch(t)
		s.run("hc", "--yes", "--agents")
		ended := len(s.w.ended)
		if r, code := s.run("tmux", "--yes"); code != 0 || len(r.Agents) != 0 || len(s.w.ended) != ended {
			t.Fatalf("%d %s", code, agentStates(r))
		}
		s.allInHc("back without them")
	})
	t.Run("cut short", func(t *testing.T) {
		for n := 1; ; n++ {
			s := newAgentSwitch(t)
			s.run("hc", "--yes", "--agents")
			s.svc.seen, s.svc.cut, s.svc.done = 0, n, n%2 == 0
			_, code := s.run("tmux", "--yes", "--agents")
			if code == 0 {
				return
			}
			if r, code := s.run("tmux", "--yes", "--agents"); code != 0 || !r.Resume {
				t.Fatalf("cut %d: %d %s\n%s", n, code, agentStates(r), s.stderr.String())
			}
			if s.w.running(swClaude) != "tmux/%1" || s.w.peak != 1 {
				t.Errorf("cut %d: %s, peak %d", n, s.w.running(swClaude), s.w.peak)
			}
		}
	})
}

// The pane an agent came from counts only within the same run of tmux.
func TestSwitchHomeStillAt(t *testing.T) {
	dir := t.TempDir()
	home := &switchAgent{movingAgent: movingAgent{Pane: "%1", Group: "$1"}, Workspace: "api", Cwd: dir, Epoch: "e1"}
	for name, tc := range map[string]struct {
		set         func(l *backendLayout, p *layoutPaneInfo)
		pane, group string
	}{
		"there":         {func(*backendLayout, *layoutPaneInfo) {}, "%1", "$1"},
		"another run":   {func(l *backendLayout, _ *layoutPaneInfo) { l.Epoch = "e2" }, "", "$2"},
		"two by a name": {func(l *backendLayout, _ *layoutPaneInfo) { l.Epoch = "e2"; l.Groups[0].Name = "api" }, "", ""},
		"it runs make":  {func(_ *backendLayout, p *layoutPaneInfo) { p.Program = "make" }, "", "$1"},
		"another place": {func(_ *backendLayout, p *layoutPaneInfo) { p.Folder = "/" }, "", "$1"},
	} {
		panes := []layoutPaneInfo{{ID: "%1", Folder: dir}}
		l := backendLayout{Epoch: "e1", Groups: []layoutGroup{{ID: "$1", Name: "renamed", Tabs: []layoutTab{{Panes: panes}}}, {ID: "$2", Name: "api"}}}
		tc.set(&l, &panes[0])
		if pane, group := home.stillAt(l); pane != tc.pane || group != tc.group {
			t.Errorf("%s: %q %q", name, pane, group)
		}
	}
}

// What the user answers while the agent moves is kept, and typed where it is
// then.
func TestAnswerDuringTheMove(t *testing.T) {
	s := newAgentSwitch(t)
	s.seedJobs()
	_, release, err := s.takeHold()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	rec := serve(s.svc.serve(s.tmux), apiRequest("POST", "/api/mux/asks/Q1/answer", fmt.Sprintf(`{"text":"yes","updated":%q}`, s.ledger().Asks[0].Updated.Format(time.RFC3339Nano))))
	q := s.ledger().Asks[0]
	if rec.Code != 200 || q.State == askOpen || q.Delivery != deliveryPending || q.Delivering != nil || q.DeliveryTries != 0 {
		t.Fatalf("%d %s\n%+v", rec.Code, rec.Body, q)
	}
	old := s.agentOf("%1")
	if _, err := s.jobs.relink(movingAgent{Kind: "claude", Session: swClaude, PID: old.PID, Start: old.Start, Key: "%1", Group: "$1"},
		jobAgent{Key: "t11", PaneID: "t11", Kind: "claude", PID: 7, Start: "n", Session: swClaude}); err != nil {
		t.Fatal(err)
	}
	if q := s.ledger().Asks[0]; q.Agent.Key != "t11" || q.Delivery != deliveryPending {
		t.Errorf("%+v", q)
	}
}

func TestSwitchHold(t *testing.T) {
	s := newAgentSwitch(t)
	h, release, err := s.takeHold()
	if err != nil {
		t.Fatal(err)
	}
	srv := s.svc.serve(s.tmux)
	post := func(path string) (int, string) {
		rec := serve(srv, apiRequest("POST", path, "{}"))
		return rec.Code, rec.Body.String()
	}
	pane := "/api/mux/panes/%251"
	for _, p := range []string{pane + "/agent/message", pane + "/keys", pane + "/tasks/run", pane + "/agent/start", "/api/mux/jobs/j1/run/start", "/api/mux/jobs/j1/finish"} {
		if code, body := post(p); code != http.StatusConflict || !strings.Contains(body, "agents_moving") {
			t.Errorf("%s = %d %s", p, code, body)
		}
	}
	h.Panes = []string{"%2"}
	if err := s.saveHold(h); err != nil {
		t.Fatal(err)
	}
	if _, body := post(pane + "/keys"); strings.Contains(body, "agents_moving") {
		t.Error("another pane is held")
	}
	// Held only while the command's own process runs.
	h.Start = "another process"
	if err := s.saveHold(h); err != nil || readSwitchHold(s.stateDir()) != nil {
		t.Error("a dead command holds")
	}
	release()
	if fileExists(filepath.Join(s.stateDir(), switchHoldFile)) {
		t.Error("left")
	}
}

func TestSwitchAgentRouteGuards(t *testing.T) {
	s := newAgentSwitch(t)
	h := s.svc.serve(s.hc)
	good := switchAgentRequest{Backend: "hc", From: "tmux", Op: "end", Target: "t11",
		Agent: movingAgent{Kind: "claude", Session: swClaude, PID: swFirst, Start: s.w.procs[swFirst].start, Pane: "%1", Key: "%1"}}
	post := func(q switchAgentRequest, local bool) *httptest.ResponseRecorder {
		b, _ := json.Marshal(q)
		req := apiRequest("POST", switchAgentRoute, string(b))
		if local {
			req = req.WithContext(context.WithValue(req.Context(), localSocketKey{}, true))
		}
		return serve(h, req)
	}
	if rec := post(good, false); rec.Code != http.StatusNotFound {
		t.Errorf("over TCP: %d", rec.Code)
	}
	if rec := post(good, true); !strings.Contains(rec.Body.String(), "not_switching") {
		t.Errorf("without a switch: %d %s", rec.Code, rec.Body)
	}
	hold, release, err := s.takeHold()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	hold.Panes = []string{"%2"}
	s.saveHold(hold)
	if rec := post(good, true); !strings.Contains(rec.Body.String(), "not_switching") {
		t.Errorf("a pane that does not move: %d %s", rec.Code, rec.Body)
	}
	hold.Panes = nil
	s.saveHold(hold)
	for name, set := range map[string]func(q *switchAgentRequest){
		"session":  func(q *switchAgentRequest) { q.Agent.Session = "x; true" },
		"pid":      func(q *switchAgentRequest) { q.Agent.PID = 1 },
		"start":    func(q *switchAgentRequest) { q.Agent.Start = "" },
		"kind":     func(q *switchAgentRequest) { q.Agent.Kind = "gemini" },
		"op":       func(q *switchAgentRequest) { q.Op = "kill" },
		"backend":  func(q *switchAgentRequest) { q.Backend = "herdr" },
		"its pane": func(q *switchAgentRequest) { q.Agent.Pane = "w1:p1" },
		"no pane":  func(q *switchAgentRequest) { q.Target = "" },
	} {
		q := good
		set(&q)
		if rec := post(q, true); rec.Code < 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if len(s.w.ended)+len(s.w.typed) != 0 {
		t.Errorf("ended %v, typed %v", s.w.ended, s.w.typed)
	}
}

// An older record loads; one whose session is no session does not.
func TestSwitchRecordAgents(t *testing.T) {
	s := newSwitchTest(t)
	load := func(more string) error {
		body := `{"version":1,"moves":[{"from":"tmux","to":"hc","at":"","done":true,"groups":[]` + more + `}]}`
		if err := os.WriteFile(s.switchRecordPath(), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := s.loadSwitchRecord()
		return err
	}
	if err := load(""); err != nil {
		t.Errorf("older: %v", err)
	}
	if err := load(`,"agents":[{"kind":"claude","session":"` + swClaude + `","pid":5,"start":"s","pane":"%1","key":"%1","group":"$1","state":"chosen"}]`); err != nil {
		t.Errorf("agent: %v", err)
	}
	for _, bad := range []string{`,"agents":[{"kind":"claude","session":"$(x)","state":"chosen"}]`, `,"agents":[null]`,
		`,"agents":[{"kind":"claude","session":"` + swClaude + `","state":"moved"}]`, `,"back":{"at":"","done":false,"agents":[{"kind":"sh","session":"x","state":"chosen"}]}`} {
		if load(bad) == nil {
			t.Errorf("loaded %s", bad)
		}
	}
}

// agents wait goes on over the move, and names the new pane.
func TestWaitFollowsSwitch(t *testing.T) {
	s := newAgentSwitch(t)
	every := agentsWaitEvery
	agentsWaitEvery = 10 * time.Millisecond
	t.Cleanup(func() { agentsWaitEvery = every })
	before, _ := s.tmux.Snapshot(context.Background())
	p, _ := findPaneByKey(before, "%1")
	if _, code := s.run("hc", "--yes", "--agents"); code != 0 {
		t.Fatal(code)
	}
	at := strings.TrimPrefix(s.w.running(swClaude), "hc/")
	now, _ := s.hc.Snapshot(context.Background())
	w := waitPanes{keys: []string{"%1", "%3"}, seen: map[string]snapPane{"%1": p, "%3": p}}
	s.stdout.Reset()
	if keys := s.followSwitch(now, &w); !slices.Equal(keys, []string{at, "%3"}) || !strings.Contains(s.stdout.String(), "goes on in") {
		t.Errorf("keys %v\n%s", keys, s.stdout.String())
	}
	s.waitStatus(1, now, waitPanes{keys: []string{"%3"}, seen: w.seen})
	if out := s.stdout.String(); strings.Contains(out, "no longer runs") || !strings.Contains(out, "stayed in tmux") {
		t.Errorf("status %s", out)
	}
	_, release, err := s.takeHold()
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(50*time.Millisecond, release)
	if held, ok := s.waitSwitch(time.Now().Add(5 * time.Second)); !held || !ok || readSwitchHold(s.stateDir()) != nil {
		t.Errorf("held %v %v", held, ok)
	}
}

func TestOpencodeScreen(t *testing.T) {
	box := func(rows ...string) string {
		return "  text above\n\n  ┃" + strings.Join(rows, "\n  ┃") + "\n  ╹" + strings.Repeat("▀", 40) + "\n  ctrl+p commands\n"
	}
	for name, tc := range map[string]struct{ screen, want string }{
		"empty":    {box("", "  ", "", "  Build · GPT-6 OpenAI"), ""},
		"a draft":  {box("", "  fix it", "", "  Build · GPT-6 OpenAI"), staysDraft},
		"no model": {box("", "", ""), staysUnread},
		"one row":  {box("  Build · GPT-6"), staysUnread},
		"no box":   {"hello", staysUnread},
		"nothing":  {"", staysUnread},
	} {
		if got := restingScreen("opencode", tc.screen); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// endProcess signals the very process only.
func TestEndProcess(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	pid := cmd.Process.Pid
	start, ok := procStartTime(pid)
	if !ok {
		t.Skip("no start time here")
	}
	if err := endProcess(pid, "another"); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("another process: %v", err)
	}
	if now, ok := procStartTime(pid); !ok || now != start {
		t.Fatal("it was ended")
	}
	if endProcess(1, start) == nil || endProcess(os.Getpid(), start) == nil {
		t.Error("init or itself")
	}
	if err := endProcess(pid, start); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil || !strings.Contains(err.Error(), "terminated") {
		t.Errorf("ended by %v", err)
	}
}

// usePsmuxAgents makes the tmux backend psmux as it answers: pane numbers of
// each session, so a tab is the only id of its active pane. Session duan has
// Claude Code in the second pane of its first tab, session web has another in
// a pane with the same number.
func (s *agentSwitch) usePsmuxAgents() {
	t := s.svc.t
	t.Helper()
	usePsmux(t, true)
	ports, find, bin, socket := psmuxPorts, tmuxAgentFind, tmuxBin, tmuxSocket
	t.Cleanup(func() {
		psmuxPorts, tmuxAgentFind, tmuxBin, tmuxSocket = ports, find, bin, socket
		resetTmuxVersion()
	})
	none := t.TempDir()
	psmuxPorts = &psmuxGuard{dir: func() (string, error) { return none, nil }, owner: func(int) (listenerOwner, error) { return listenerNoneSeen, nil }}
	a, d := s.folder("a"), s.folder("d")
	script := `#!/bin/sh
for fmt; do :; done
case "$1" in
list-windows)
	printf '%s\r\n' '$2:0:1:%2:902:@1:on:duan:claude' '$3:0:1:%2:903:@1:on:web:claude' ;;
list-panes)
	case "$fmt" in
	*pane_left*) printf '%s\r\n' '$2|0|0|0,0,40,24||duan' '$2|0|1|41,0,39,24||duan' '$3|0|0|0,0,80,24||web' ;;
	*) n=${fmt%%|*}; printf '%s\r\n' "$n|\$2|0|0|0|pwsh|` + a + `" "$n|\$2|0|1|1|claude|` + a + `" "$n|\$3|0|0|1|claude|` + d + `" ;;
	esac ;;
display-message)
	case "$4" in
	'$2:0') s='$2' p=902 name=duan dir='` + a + `' ;;
	'$3:0') s='$3' p=903 name=web dir='` + d + `' ;;
	*) exit 0 ;;
	esac
	case "$fmt" in
	*pane_in_mode*) printf '%s\r\n' "$s:0:0:%2:$p:$name" ;;
	*pane_current_path*) printf '%s\r\n' "$s:0:%2:77:$p:$name:$dir" ;;
	esac ;;
esac
`
	tmuxBin, tmuxSocket = filepath.Join(t.TempDir(), "psmux"), ""
	if err := os.WriteFile(tmuxBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	resetTmuxVersion()
	now := func(pid int) (AgentSession, bool) {
		id := map[int]string{902: swClaude, 903: swOther}[pid]
		return AgentSession{Agent: "claude", ID: id, Status: "idle", PID: pid, ProcStart: "s"}, id != ""
	}
	tmuxAgentFind.now = now
	tmuxAgentFind.listed = func(_ string, pid int) (AgentSession, bool) { return now(pid) }
	switchGOOS = "windows"
	s.svc.Stop()
	// psmux's folders need a drive letter, or to be in a Place.
	s.places = []placeSpec{{Path: s.dir}}
	s.placeHome = realTemp(t)
	s.svc.muxes["tmux"] = tmuxMux{}
	if err := s.svc.Start(); err != nil {
		t.Fatal(err)
	}
}

// An agent of a psmux tab is read by the tab: it stays for what it is, with
// its conversation and the line that resumes it.
func TestSwitchAgentsPsmux(t *testing.T) {
	s := newAgentSwitch(t)
	s.usePsmuxAgents()
	r, code := s.run("hc", "--agents", "--dry-run")
	if code != 0 || agentStates(r) != "duan/claude:stays:windows web/claude:stays:windows" {
		t.Fatalf("%d %s\n%s", code, agentStates(r), s.stderr.String())
	}
	for i, id := range []string{swClaude, swOther} {
		if !strings.Contains(r.Agents[i].Command, "claude --resume "+id) {
			t.Errorf("command %q", r.Agents[i].Command)
		}
	}
	l, err := s.fetchLayout(s.cfg.Port, true)
	if err != nil || len(l.Groups) != 2 || len(l.Groups[0].Tabs[0].Panes) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
	// The panes keep ids of their own, for the splits.
	p := l.Groups[0].Tabs[0].Panes[1]
	if p.ID != "$2:0.1" || p.Move == nil || p.Move.Pane != "$2:0" || p.Move.Key == "" || p.Move.Group != "$2" {
		t.Errorf("%+v %+v", p, p.Move)
	}
}

// An id the backend does not take is not asked about again.
func TestSwitchAgentBadPaneID(t *testing.T) {
	s := newAgentSwitch(t)
	s.usePsmuxAgents()
	a := &agentAPI{m: tmuxMux{}, files: &filesAPI{}}
	start := time.Now()
	_, _, stays := a.readMovingBy(context.Background(), tmuxMux{}, "$2:0.1", true, start.Add(10*time.Second))
	if stays != staysNoProcess || time.Since(start) > 5*time.Second {
		t.Errorf("%q after %s", stays, time.Since(start))
	}
}

// Going back on Windows, where no agent came along: that no agent can is why
// each stays.
func TestSwitchAgentsBackOnWindows(t *testing.T) {
	s := newAgentSwitch(t)
	switchGOOS = "windows"
	if _, code := s.run("hc", "--yes"); code != 0 {
		t.Fatal(code, s.stderr.String())
	}
	pane := s.new.snap.Groups[0].Tabs[0].Panes[0].ID
	writeClaudeSession(t, s.claude, s.folder("a"), swFourth, claudeRows(s.folder("a"), "main", "fourth"), time.Now().Add(-time.Minute))
	s.w.add(worldProc{kind: "claude", session: swFourth, mux: "hc", pane: pane})
	r, code := s.run("tmux", "--agents", "--dry-run")
	if code != 0 || agentStates(r) != "api/claude:stays:windows" || !strings.Contains(r.Agents[0].Command, swFourth) {
		t.Errorf("%d %s %+v", code, agentStates(r), r.Agents)
	}
}
