//go:build !windows

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// moveMux is a backend in memory: what is made in it shows in its snapshot.
type moveMux struct {
	*fakeMux
	prefix string
	n      int
	noRoom bool
	// idAs writes an id as the real backend does.
	idAs func(kind string, n int) string
}

func newMoveMux(name, prefix string) *moveMux {
	return &moveMux{fakeMux: &fakeMux{name: name, caps: &Caps{PaneLayout: true, RenamePane: true, RenameTab: true}}, prefix: prefix}
}

func (m *moveMux) id(kind string) string {
	m.n++
	if m.idAs != nil {
		return m.idAs(kind, m.n)
	}
	return fmt.Sprintf("%s%s%d", m.prefix, kind, m.n)
}

func (m *moveMux) pane(dir string) Pane {
	return Pane{ID: m.id("p"), Process: &ProcessInfo{Name: "zsh", Cwd: dir}}
}

func (m *moveMux) NewGroup(_ context.Context, name, cwd string) (string, error) {
	g := Group{ID: m.id("g"), Name: name, Tabs: []Tab{{ID: m.id("t"), Name: "1", AutoNamed: true, Panes: []Pane{m.pane(cwd)}}}}
	m.snap.Groups = append(m.snap.Groups, g)
	return g.ID, nil
}

func (m *moveMux) NewTaskTab(_ context.Context, group, name, dir string) (taskTab, error) {
	i := groupIndex(m.snap.Groups, group)
	if i < 0 {
		return taskTab{}, errUnknownGroup
	}
	if name == "" {
		name = "1"
	}
	t := Tab{ID: m.id("t"), Name: name, Panes: []Pane{m.pane(dir)}}
	m.snap.Groups[i].Tabs = append(m.snap.Groups[i].Tabs, t)
	return taskTab{TabID: t.ID, PaneID: t.Panes[0].ID}, nil
}

func (m *moveMux) IdleShell(context.Context, string) (string, int, bool, error) {
	return "zsh", 0, true, nil
}
func (m *moveMux) Interrupt(context.Context, string) error        { return nil }
func (m *moveMux) TypeLine(context.Context, string, string) error { return nil }
func (m *moveMux) ReadTaskText(context.Context, string, int) (string, error) {
	return "", nil
}

// eachTab runs fn on every tab until it returns true.
func (m *moveMux) eachTab(fn func(t *Tab) bool) bool {
	for g := range m.snap.Groups {
		for t := range m.snap.Groups[g].Tabs {
			if fn(&m.snap.Groups[g].Tabs[t]) {
				return true
			}
		}
	}
	return false
}

func (m *moveMux) SplitPane(_ context.Context, pane string, dir SplitDir, cwd string) (string, error) {
	if m.noRoom {
		return "", errNoRoom
	}
	id := ""
	m.eachTab(func(t *Tab) bool {
		i := slices.IndexFunc(t.Panes, func(p Pane) bool { return p.ID == pane })
		if i < 0 {
			return false
		}
		p := m.pane(cwd)
		id, t.Panes = p.ID, append(t.Panes, p)
		return true
	})
	m.calls = append(m.calls, "split "+string(dir)+" "+filepath.Base(cwd))
	if id == "" {
		return "", errUnknownPane
	}
	return id, nil
}

func (m *moveMux) RenameTab(_ context.Context, id, name, _ string) error {
	if !m.eachTab(func(t *Tab) bool {
		if t.ID == id {
			t.Name, t.AutoNamed = name, false
		}
		return t.ID == id
	}) {
		return errUnknownTab
	}
	return nil
}

func (m *moveMux) RenamePane(_ context.Context, id, name string) error {
	m.eachTab(func(t *Tab) bool {
		for i := range t.Panes {
			if t.Panes[i].ID == id {
				t.Panes[i].Name = name
			}
		}
		return false
	})
	return nil
}

// tree is what m holds: "workspace[tab(folder,folder=name) ...]".
func (m *moveMux) tree() string {
	var out []string
	for _, g := range m.snap.Groups {
		var tabs []string
		for _, t := range g.Tabs {
			var panes []string
			for _, p := range t.Panes {
				s := filepath.Base(p.Process.Cwd)
				if p.Name != "" {
					s += "=" + p.Name
				}
				panes = append(panes, s)
			}
			tabs = append(tabs, t.Name+"("+strings.Join(panes, ",")+")")
		}
		out = append(out, g.Name+"["+strings.Join(tabs, " ")+"]")
	}
	return strings.Join(out, " ")
}

// switchService is the registered service: it serves the real handler over
// the local socket on the backend the config names.
type switchService struct {
	t     *testing.T
	c     *cli
	muxes map[string]Mux
	srv   *http.Server
	clean func()
	calls []string
	// fail refuses to start with that backend.
	fail string
	// cut answers nothing to the nth making request: done tells whether it
	// was carried out.
	cut, seen int
	done      bool
	// serve builds the handler of a backend (newTestMux when nil).
	serve func(m Mux) http.Handler
	// route is where cut counts ("": making requests).
	route string
}

func (s *switchService) Name() string               { return "fake" }
func (s *switchService) Available() bool            { return true }
func (s *switchService) Installed() bool            { return true }
func (s *switchService) AutoStart() bool            { return true }
func (s *switchService) Uninstall() error           { return nil }
func (s *switchService) Status() (bool, int, error) { return s.srv != nil, 1, nil }
func (s *switchService) Install(string, map[string]string) error {
	s.t.Error("registered again")
	return nil
}

func (s *switchService) Start() error {
	cfg, err := s.c.loadConfig()
	if err != nil {
		return err
	}
	s.calls = append(s.calls, "start "+cfg.Mux)
	if cfg.Mux == s.fail {
		return errors.New("boom")
	}
	h := http.Handler(nil)
	if s.serve != nil {
		h = s.serve(s.muxes[cfg.Mux])
	} else {
		h = newTestMux(s.t, s.muxes[cfg.Mux])
	}
	route := cmp.Or(s.route, backendLayoutRoute)
	ln, clean, err := openLocalSocket(s.c.localSocketDir(), strconv.Itoa(s.c.savedPort(cfg)))
	if err != nil {
		return err
	}
	s.clean = clean
	s.srv = &http.Server{ConnContext: localSocketConnContext, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == route && r.Method == http.MethodPost {
			if s.seen++; s.seen == s.cut {
				if s.done {
					h.ServeHTTP(httptest.NewRecorder(), r)
				}
				panic(http.ErrAbortHandler)
			}
		}
		h.ServeHTTP(w, r)
	})}
	go s.srv.Serve(localSocketListener{ln})
	return nil
}

func (s *switchService) Stop() error {
	s.calls = append(s.calls, "stop")
	if s.srv != nil {
		s.srv.Close()
		s.clean()
		s.srv = nil
	}
	return nil
}

type switchTest struct {
	*testCLI
	svc      *switchService
	old, new *moveMux
	dir      string
	cfg      savedConfig
}

// folder makes a folder of the user.
func (s *switchTest) folder(name string) string {
	p := filepath.Join(s.dir, name)
	if err := os.MkdirAll(p, 0o755); err != nil {
		s.svc.t.Fatal(err)
	}
	return p
}

// newSwitchTest runs Termote on a tmux with two workspaces: api (a named tab
// of two panes, and one tab whose folder is gone beside one that is there) and
// web.
func newSwitchTest(t *testing.T) *switchTest {
	t.Helper()
	tc, _ := socketCLI(t)
	tc.version = cliVersion
	tc.run = absHcRunner{tc.runner}
	tc.backendHost = &backendHost{}
	for _, m := range []string{"tmux", "herdr", "hc"} {
		tc.runner.paths[m] = true
	}
	tc.runner.outputs[testHcBin+" --version"] = "hc " + hcMinVersion + "\n"
	for _, out := range []string{"tmux -V", "/usr/bin/tmux -V"} {
		tc.runner.outputs[out] = "tmux 3.4\n"
	}
	tc.runner.outputs["/usr/bin/herdr --version"] = "herdr 0.9.5\n"
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := &switchTest{testCLI: tc, old: newMoveMux("tmux", "%"), new: newMoveMux("hc", "n"), dir: dir}
	s.svc = &switchService{t: t, c: tc.cli, muxes: map[string]Mux{"tmux": s.old, "hc": s.new, "herdr": newMoveMux("herdr", "w")}}
	tc.testSupervisors = []supervisor{s.svc}
	pane := func(id, dir, name string) Pane {
		return Pane{ID: id, Name: name, Process: &ProcessInfo{Name: "zsh", Cwd: dir}}
	}
	agent := pane("%2", s.folder("b"), "tests")
	agent.Agent = &AgentInfo{Name: "claude", Status: "working"}
	s.old.snap = Snapshot{Groups: []Group{
		{ID: "$1", Name: "api", Tabs: []Tab{
			{ID: "$1:0", Key: "@1", Name: "code", Panes: []Pane{pane("%1", s.folder("a"), ""), agent},
				Layout: &TabLayout{Cols: 101, Rows: 50, Panes: []PaneLayout{{ID: "%1", Cols: 30, Rows: 50}, {ID: "%2", X: 31, Cols: 70, Rows: 50}}}},
			{ID: "$1:1", Key: "@2", Name: "zsh", AutoNamed: true, Panes: []Pane{pane("%3", filepath.Join(dir, "gone"), ""), pane("%4", s.folder("c"), "")}},
		}},
		{ID: "$2", Name: "web", Tabs: []Tab{{ID: "$2:0", Key: "@3", Name: "run", Panes: []Pane{pane("%5", s.folder("d"), "")}}}},
	}}
	s.cfg = savedConfig{Port: freePort(t), PortPinned: true, PasswordHash: testHash("pw"), User: "bob", Mux: "tmux", NoWeb: true,
		AllowHosts: []string{"a.lan"}, AllowPaths: []string{s.folder("notes")}, HerdrAllowNoAuth: true}
	if err := tc.saveConfig(s.cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.svc.Stop() })
	s.svc.calls = nil
	return s
}

// run is backend switch --json with args.
func (s *switchTest) run(args ...string) (switchResult, int) {
	s.svc.t.Helper()
	s.stdout.Reset()
	code := s.main(append([]string{"backend", "switch", "--json"}, args...))
	var r switchResult
	if err := json.Unmarshal(s.stdout.Bytes(), &r); err != nil {
		s.svc.t.Fatalf("exit %d: %v\n%s\n%s", code, err, s.stdout.String(), s.stderr.String())
	}
	return r, code
}

func (s *switchTest) savedMux() string {
	cfg, _ := s.loadConfig()
	return cfg.Mux
}

const movedTree = "api[code(a,b=tests) 1(c)] web[run(d)]"

func TestBackendSwitch(t *testing.T) {
	s := newSwitchTest(t)
	before := s.old.tree()
	r, code := s.run("hc", "--dry-run")
	if code != 0 || !r.OK || r.From != "tmux" || r.Back || r.Groups != 2 || r.Tabs != 3 || r.Panes != 4 || len(r.Skipped) != 1 || r.Skipped[0].Reason != "not_found" ||
		len(r.Running) != 1 || r.Running[0] != (switchRunning{Workspace: "api", Name: "claude", Agent: true, Status: "working"}) {
		t.Fatalf("dry run: %d %+v", code, r)
	}
	if len(s.svc.calls) != 0 || s.savedMux() != "tmux" || fileExists(s.switchRecordPath()) || len(s.new.snap.Groups) != 0 {
		t.Fatalf("the dry run changed something: %v", s.svc.calls)
	}

	if r, code = s.run("hc", "--yes"); code != 0 || !r.OK || r.Groups != 2 || r.Tabs != 3 || r.Panes != 4 || len(r.Skipped) != 1 {
		t.Fatalf("switch: %d %+v\n%s", code, r, s.stderr.String())
	}
	if got := s.new.tree(); got != movedTree {
		t.Errorf("made %s", got)
	}
	if got := s.old.tree(); got != before {
		t.Errorf("the old backend changed: %s", got)
	}
	if got := strings.Join(s.svc.calls, ","); got != "stop,start hc" {
		t.Errorf("service calls %s", got)
	}
	// Only the backend, with its program, changed in the config.
	cfg, _ := s.loadConfig()
	want := s.cfg
	want.Mux, want.HcBin = "hc", cfg.HcBin
	if cfg.HcBin == "" || cfg.Port != want.Port || !cfg.PortPinned || cfg.PasswordHash != want.PasswordHash || cfg.User != "bob" || !cfg.NoWeb || cfg.Mux != "hc" ||
		!slices.Equal(cfg.AllowHosts, want.AllowHosts) || !slices.Equal(cfg.AllowPaths, want.AllowPaths) || !cfg.HerdrAllowNoAuth || cfg.NoAuth || cfg.LAN {
		t.Errorf("config %+v", cfg)
	}
	st, err := os.Stat(s.switchRecordPath())
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("record: %v %v", st, err)
	}
	record, _ := os.ReadFile(s.switchRecordPath())
	for _, word := range []string{"claude", "working", "zsh\"", cfg.PasswordHash} {
		if strings.Contains(string(record), word) {
			t.Errorf("the record holds %q", word)
		}
	}
	if r, code = s.run("hc", "--yes"); code != backendRefused || r.Code != "refused" || !strings.Contains(r.Error, "already") {
		t.Errorf("again: %d %+v", code, r)
	}
}

// Going back makes nothing and says what stays; moving again makes only what
// is new or was closed.
func TestBackendSwitchBackAndAgain(t *testing.T) {
	s := newSwitchTest(t)
	s.run("hc", "--yes")
	s.new.NewGroup(context.Background(), "later", s.folder("a"))
	before := s.old.tree()
	r, code := s.run("tmux", "--dry-run")
	if code != 0 || !r.Back || r.Stay != 1 || r.Groups+r.Tabs+r.Panes != 0 {
		t.Fatalf("preview of going back: %d %+v", code, r)
	}
	if r, code = s.run("tmux", "--yes"); code != 0 || !r.Back || s.savedMux() != "tmux" || s.old.tree() != before {
		t.Fatalf("back: %d %+v %s", code, r, s.old.tree())
	}
	// A new tab in api, web closed in the new backend, a renamed tab there.
	s.old.NewTaskTab(context.Background(), "$1", "docs", s.folder("e"))
	s.new.snap.Groups = slices.DeleteFunc(s.new.snap.Groups, func(g Group) bool { return g.Name == "web" })
	s.new.snap.Groups[0].Tabs[0].Name = "mine"
	r, code = s.run("hc", "--yes")
	if code != 0 || r.Back || r.Groups != 1 || r.Kept != 1 || r.Tabs != 2 {
		t.Fatalf("again: %d %+v", code, r)
	}
	if got := s.new.tree(); got != "api[mine(a,b=tests) 1(c) docs(e)] later[1(a)] web[run(d)]" {
		t.Errorf("made %s", got)
	}
}

// What the old backend does not have at one move is not made, nor counted,
// and is known again when it is back: all of it, a workspace, a tab or a pane.
func TestBackendSwitchKnowsWhatWasAway(t *testing.T) {
	type groups = []Group
	for name, away := range map[string]func(g groups) groups{
		"all":  func(groups) groups { return nil },
		"some": func(g groups) groups { return g[1:] },
		"a tab and a pane": func(g groups) groups {
			g[0].Tabs = g[0].Tabs[:1]
			g[0].Tabs[0].Panes, g[0].Tabs[0].Layout = g[0].Tabs[0].Panes[:1], nil
			return g
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSwitchTest(t)
			// The old backend starts again: the same names, other ids.
			n := 0
			again := func() groups {
				n += 100
				out := copyGroups(s.old.snap.Groups)
				for gi := range out {
					g := &out[gi]
					g.ID = fmt.Sprintf("$%d", n+gi)
					for ti := range g.Tabs {
						tab := &g.Tabs[ti]
						tab.ID, tab.Key = fmt.Sprintf("%s:%d", g.ID, ti), fmt.Sprintf("@%d", n+10*gi+ti)
						for pi := range tab.Panes {
							id := fmt.Sprintf("%%%d", n+10*gi+5*ti+pi)
							if tab.Layout != nil {
								tab.Layout.Panes[pi].ID = id
							}
							tab.Panes[pi].ID = id
						}
					}
				}
				return out
			}
			s.run("hc", "--yes")
			made, full := s.new.tree(), again()
			move := func(g groups) switchResult {
				t.Helper()
				s.run("tmux", "--yes")
				s.old.snap.Groups = g
				plan, _ := s.run("hc", "--dry-run")
				r, code := s.run("hc", "--yes")
				if code != 0 || r.Groups+r.Tabs+r.Panes+plan.Groups+plan.Tabs+plan.Panes != 0 || r.Kept != len(g) || plan.Kept != len(g) {
					t.Errorf("%d %+v\nplanned %+v", code, r, plan)
				}
				if got := s.new.tree(); got != made {
					t.Errorf("made %s", got)
				}
				return r
			}
			// Away twice, so what was away is carried on.
			move(away(copyGroups(full)))
			move(away(again()))
			s.old.snap.Groups = full
			move(again())
			if rec, _ := s.loadSwitchRecord(); len(rec.move("tmux", "hc").Gone) != 0 {
				t.Errorf("still away: %+v", rec.move("tmux", "hc").Gone)
			}
		})
	}
}

// What was away and is closed in the new backend too is forgotten, and made
// again when it is back.
func TestBackendSwitchForgetsWhatIsNowhere(t *testing.T) {
	s := newSwitchTest(t)
	s.run("hc", "--yes")
	s.run("tmux", "--yes")
	full := s.old.snap.Groups
	s.old.snap.Groups = nil
	s.new.snap.Groups = slices.DeleteFunc(s.new.snap.Groups, func(g Group) bool { return g.Name == "web" })
	s.run("hc", "--yes")
	rec, err := s.loadSwitchRecord()
	if err != nil || len(rec.move("tmux", "hc").Gone) != 1 || rec.move("tmux", "hc").Gone[0].Name != "api" {
		t.Fatalf("record %+v %v", rec, err)
	}
	s.run("tmux", "--yes")
	s.old.snap.Groups = full
	if r, code := s.run("hc", "--yes"); code != 0 || r.Groups != 1 || r.Kept != 1 || s.new.tree() != movedTree {
		t.Errorf("%d %+v %s", code, r, s.new.tree())
	}
}

// A new backend that does not start leaves what was noted as away.
func TestBackendSwitchRollBackKeepsAway(t *testing.T) {
	s := newSwitchTest(t)
	s.run("hc", "--yes")
	s.run("tmux", "--yes")
	s.old.snap.Groups = s.old.snap.Groups[1:]
	s.run("hc", "--yes")
	s.run("tmux", "--yes")
	before, _ := os.ReadFile(s.switchRecordPath())
	s.old.snap.Groups = nil
	s.svc.fail = "hc"
	if _, code := s.run("hc", "--yes"); code != backendRolledBack {
		t.Fatalf("exit %d", code)
	}
	if after, _ := os.ReadFile(s.switchRecordPath()); string(after) != string(before) {
		t.Errorf("record\n%s\nwas\n%s", after, before)
	}
}

// An id of an earlier run does not name a workspace that was away.
func TestSwitchAwayIgnoresIDs(t *testing.T) {
	grp := func(id, name, dir, target string) *switchGroup {
		return &switchGroup{ID: id, Name: name, Target: target, Tabs: []*switchTab{{ID: id + ":0", Key: "@1", Target: target + "t",
			Panes: []*switchPane{{ID: "%1", Folder: dir, Target: target + "p"}}}}}
	}
	last := &switchMove{From: "tmux", To: "hc", Epoch: "2:2", Groups: []*switchGroup{}, Gone: []*switchGroup{grp("$1", "api", "/a", "A")}}
	l := backendLayout{Backend: "tmux", Epoch: "2:2", Groups: []layoutGroup{{ID: "$1", Name: "web",
		Tabs: []layoutTab{{ID: "$1:0", Key: "@1", Panes: []layoutPaneInfo{{ID: "%1", Folder: "/w"}}, Root: &layoutNode{}}}}}}
	if m := newSwitchMove(l, "hc", last); m.Groups[0].Target != "" || len(m.Gone) != 1 {
		t.Errorf("%+v, away %d", m.Groups[0], len(m.Gone))
	}
}

func copyGroups(g []Group) []Group {
	out := slices.Clone(g)
	for i := range out {
		out[i].Tabs = slices.Clone(out[i].Tabs)
		for j := range out[i].Tabs {
			tab := &out[i].Tabs[j]
			tab.Panes = slices.Clone(tab.Panes)
			if tab.Layout != nil {
				l := *tab.Layout
				l.Panes = slices.Clone(l.Panes)
				tab.Layout = &l
			}
		}
	}
	return out
}

// A tmux that started again numbers from zero: an id says nothing then, the
// name and folder do.
func TestBackendSwitchIDsUsedAgain(t *testing.T) {
	old := &switchMove{From: "tmux", To: "hc", Epoch: "1:1", Groups: []*switchGroup{
		{ID: "$1", Name: "api", Target: "A", Tabs: []*switchTab{{ID: "$1:0", Key: "@1", Target: "At", Panes: []*switchPane{{ID: "%1", Folder: "/a", Target: "Ap"}}}}},
		{ID: "$2", Name: "web", Target: "W", Tabs: []*switchTab{{ID: "$2:0", Key: "@2", Target: "Wt", Panes: []*switchPane{{ID: "%2", Folder: "/w", Target: "Wp"}}}}},
	}}
	tab := func(id, dir string) []layoutTab {
		return []layoutTab{{ID: id, Key: "@1", Panes: []layoutPaneInfo{{ID: "%1", Folder: dir}}, Root: &layoutNode{}}}
	}
	l := backendLayout{Backend: "tmux", Epoch: "2:2", Groups: []layoutGroup{{ID: "$1", Name: "web", Tabs: tab("$1:0", "/w")}, {ID: "$2", Name: "api", Tabs: tab("$2:0", "/other")}}}
	m := newSwitchMove(l, "hc", old)
	if m.Groups[0].Target != "W" || m.Groups[0].Tabs[0].Target != "Wt" || m.Groups[0].Tabs[0].Panes[0].Target != "Wp" || m.Groups[1].Target != "" {
		t.Errorf("a new run: %+v %+v", m.Groups[0], m.Groups[1])
	}
	// The same run: a renamed workspace is still the one that was moved.
	l = backendLayout{Backend: "tmux", Epoch: "1:1", Groups: []layoutGroup{{ID: "$1", Name: "renamed", Tabs: tab("$1:0", "/a")}}}
	if m = newSwitchMove(l, "hc", old); m.Groups[0].Target != "A" || m.Groups[0].Tabs[0].Panes[0].Target != "Ap" {
		t.Errorf("the same run: %+v", m.Groups[0])
	}
}

// Whichever request a move stops at, before or after it was carried out, the
// same command goes on and ends with everything once.
func TestBackendSwitchInterrupted(t *testing.T) {
	for _, done := range []bool{false, true} {
		for cut := 1; cut <= 5; cut++ {
			t.Run(fmt.Sprintf("%d done=%v", cut, done), func(t *testing.T) {
				s := newSwitchTest(t)
				s.svc.cut, s.svc.done = cut, done
				r, code := s.run("hc", "--yes")
				if code != backendUnfinished || r.Code != "unfinished" || s.savedMux() != "hc" {
					t.Fatalf("cut: %d %+v", code, r)
				}
				if r.Cause == "" || strings.Contains(r.Cause, "\n") || strings.Contains(r.Cause, "Termote uses") || strings.Contains(r.Cause, "to go on") {
					t.Errorf("cause %q", r.Cause)
				}
				if r, code = s.run("hc"); code != backendRefused {
					t.Fatalf("went on without a yes: %d %+v", code, r)
				}
				// Also when Termote stopped since.
				if cut%2 == 0 {
					s.svc.Stop()
				}
				if r, code = s.run("hc", "--yes"); code != 0 || !r.Resume {
					t.Fatalf("goes on: %d %+v", code, r)
				}
				if got := s.new.tree(); got != movedTree {
					t.Errorf("made %s", got)
				}
			})
		}
	}
}

// A backend that does not start, or starts and does not answer, leaves
// everything as it was.
func TestBackendSwitchRollsBack(t *testing.T) {
	oldGrace, oldWait := degradedGrace, backendStartWait
	degradedGrace, backendStartWait = 200*time.Millisecond, time.Second
	t.Cleanup(func() { degradedGrace, backendStartWait = oldGrace, oldWait })
	for _, sick := range []bool{false, true} {
		t.Run(fmt.Sprintf("sick=%v", sick), func(t *testing.T) {
			s := newSwitchTest(t)
			if sick {
				s.new.err = errors.New("no answer")
			} else {
				s.svc.fail = "hc"
			}
			before, _ := os.ReadFile(s.configFile())
			r, code := s.run("hc", "--yes")
			if code != backendRolledBack || r.Code != "rolled_back" {
				t.Fatalf("%d %+v", code, r)
			}
			// The reason alone, for the app: no second "did not start", no log.
			if r.Cause == "" || strings.ContainsAny(r.Cause, "\n") || strings.Contains(r.Cause, "so Termote uses") || strings.Contains(r.Cause, "log lines") ||
				sick && r.Cause != "Termote answers, but herdr-core does not" {
				t.Errorf("cause %q", r.Cause)
			}
			if first, log, _ := strings.Cut(r.Error, "\n"); !strings.HasSuffix(first, ": "+r.Cause) || !strings.HasPrefix(log, "Last log lines:\n") {
				t.Errorf("error %q", r.Error)
			}
			if after, _ := os.ReadFile(s.configFile()); string(after) != string(before) {
				t.Errorf("config\n%s\nwas\n%s", after, before)
			}
			if got := s.svc.calls; got[len(got)-1] != "start tmux" || s.svc.srv == nil {
				t.Errorf("service calls %v", got)
			}
			if s.new.tree() != "" {
				t.Errorf("made %s", s.new.tree())
			}
			if rec, err := s.loadSwitchRecord(); err != nil || len(rec.Moves) != 0 {
				t.Errorf("record %+v %v", rec, err)
			}
			s.new.err, s.svc.fail = nil, ""
			if r, code = s.run("hc", "--yes"); code != 0 || s.new.tree() != movedTree {
				t.Errorf("then: %d %+v %s", code, r, s.new.tree())
			}
		})
	}
}

// A pane that cannot be split off becomes a tab of the same workspace.
func TestBackendSwitchWithoutSplits(t *testing.T) {
	for _, noRoom := range []bool{false, true} {
		s := newSwitchTest(t)
		s.new.noRoom = noRoom
		s.new.caps.PaneLayout = noRoom
		r, code := s.run("hc", "--yes")
		if code != 0 || r.AsTabs != 1 || r.Panes != 4 {
			t.Fatalf("%d %+v", code, r)
		}
		if got := s.new.tree(); got != "api[code(a) tests(b=tests) 1(c)] web[run(d)]" {
			t.Errorf("made %s", got)
		}
	}
}

func TestBackendSwitchRefuses(t *testing.T) {
	lock := func(path func(s *switchTest) string) func(t *testing.T, s *switchTest) {
		return func(t *testing.T, s *switchTest) {
			if err := os.MkdirAll(filepath.Dir(path(s)), 0o700); err != nil {
				t.Fatal(err)
			}
			unlock, err := lockStateFile(path(s), 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(unlock)
		}
	}
	noAuth := func(_ *testing.T, s *switchTest) { s.cfg.NoAuth = true; s.saveConfig(s.cfg) }
	for _, tt := range []struct {
		name string
		to   string
		prep func(t *testing.T, s *switchTest)
		say  string
	}{
		{"container", "hc", func(_ *testing.T, s *switchTest) { s.backendHost.container = true }, "container"},
		{"root", "hc", func(_ *testing.T, s *switchTest) { s.backendHost.root = true }, "not as root"},
		{"update", "hc", lock(func(s *switchTest) string { return filepath.Join(s.dataDir(), updateLockName) }), "update"},
		{"install", "hc", lock(func(s *switchTest) string { return filepath.Join(s.stateDir(), backendInstallLock) }), "install is running"},
		{"switch", "hc", lock(func(s *switchTest) string { return filepath.Join(s.stateDir(), backendSwitchLock) }), "switch is running"},
		{"sign-in off", "hc", noAuth, "--allow-hc-no-auth"},
		{"Windows Zellij", "zellij", func(_ *testing.T, s *switchTest) { s.goos = "windows" }, "Windows"},
		{"no build", "hc", func(_ *testing.T, s *switchTest) {
			s.goos, s.hostArch = "windows", "arm64"
			delete(s.runner.paths, "hc")
			s.saveConfig(s.cfg)
		}, "no build"},
		{"cannot be installed", "zellij", nil, "install"},
		{"not set up", "hc", func(_ *testing.T, s *switchTest) { s.testSupervisors = []supervisor{} }, "not set up"},
		{"the same", "tmux", nil, "already"},
		{"damaged record", "hc", func(_ *testing.T, s *switchTest) {
			os.WriteFile(s.switchRecordPath(), []byte(`{"version":1,"moves":[null]}`), 0o600)
		}, "damaged"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSwitchTest(t)
			if tt.prep != nil {
				tt.prep(t, s)
			}
			r, code := s.run(tt.to, "--yes")
			if code != backendRefused || r.Code != "refused" || !strings.Contains(r.Error, tt.say) {
				t.Errorf("%d %+v", code, r)
			}
			s.goos = "linux"
			if len(s.svc.calls) != 0 || s.savedMux() != "tmux" || s.new.tree() != "" {
				t.Errorf("something changed: %v", s.svc.calls)
			}
		})
	}
	s := newSwitchTest(t)
	if r, code := s.run("hc"); code != backendRefused || !strings.Contains(r.Error, "--yes") || len(s.svc.calls) != 0 {
		t.Errorf("without a yes: %d %+v", code, r)
	}
	for _, args := range [][]string{{}, {"screen"}, {"hc", "herdr"}} {
		if code := s.main(append([]string{"backend", "switch"}, args...)); code != 2 {
			t.Errorf("%q: %d", args, code)
		}
	}
	// Its own allow option on: herdr takes it.
	noAuth(t, s)
	if r, code := s.run("herdr", "--dry-run"); code != 0 {
		t.Errorf("allowed: %d %+v", code, r)
	}
}

// Only the CLI's local socket reaches the route.
func TestBackendLayoutRoute(t *testing.T) {
	m := newMoveMux("hc", "n")
	h := newTestMux(t, m)
	dir := t.TempDir()
	body := `{"backend":"hc","op":"group","name":"x","folder":"` + dir + `"}`
	for _, method := range []string{"GET", "POST"} {
		if rec := serve(h, apiRequest(method, backendLayoutRoute, body)); rec.Code != http.StatusNotFound {
			t.Errorf("%s over TCP: %d", method, rec.Code)
		}
	}
	for req, want := range map[string]int{
		body: http.StatusOK,
		`{"backend":"tmux","op":"group","folder":"` + dir + `"}`:                   http.StatusConflict,
		`{"backend":"hc","op":"group","folder":"` + dir + `/gone"}`:                http.StatusBadRequest,
		`{"backend":"hc","op":"group","folder":"relative"}`:                        http.StatusBadRequest,
		`{"backend":"hc","op":"run","folder":"` + dir + `"}`:                       http.StatusBadRequest,
		`{"backend":"hc","op":"pane","pane":"n","dir":"x","folder":"` + dir + `"}`: http.StatusBadRequest,
	} {
		if rec := serve(h, onLocalSocket(apiRequest("POST", backendLayoutRoute, req))); rec.Code != want {
			t.Errorf("%s: %d %s", req, rec.Code, rec.Body)
		}
	}
	if len(m.snap.Groups) != 1 {
		t.Errorf("made %s", m.tree())
	}
	// The backend a user leaves is only read.
	rec := serve(newTestMux(t, newMoveMux("tmux", "%")), onLocalSocket(apiRequest("POST", backendLayoutRoute, strings.Replace(body, "hc", "tmux", 1))))
	if rec.Code != http.StatusNotImplemented {
		t.Errorf("made in tmux: %d", rec.Code)
	}
}

// The list tells the desktop app where the user can move, and back.
func TestBackendListOffersSwitch(t *testing.T) {
	s := newSwitchTest(t)
	offer := func() string {
		o := listBackends(t, s.testCLI).Switch
		if o == nil {
			return "none"
		}
		return fmt.Sprintf("%s back=%s resume=%v", strings.Join(o.To, ","), o.Back, o.Resume)
	}
	if got := offer(); got != "hc,herdr back= resume=false" {
		t.Errorf("on tmux: %s", got)
	}
	s.svc.cut = 2
	s.run("hc", "--yes")
	if got := offer(); got != " back=tmux resume=true" {
		t.Errorf("cut short: %s", got)
	}
	s.run("hc", "--yes")
	if got := offer(); got != " back=tmux resume=false" {
		t.Errorf("on hc: %s", got)
	}
	delete(s.runner.paths, "tmux")
	if got := offer(); got != " back= resume=false" {
		t.Errorf("tmux gone: %s", got)
	}
	if o := listBackends(t, newMuxCLI(t, "linux", "tmux")).Switch; o != nil {
		t.Errorf("never started: %+v", o)
	}
}

// psmux answers an empty list when no session runs: that is no workspace to
// move, but only when no port it recorded is served.
func TestBackendLayoutWithoutPsmuxSession(t *testing.T) {
	usePsmux(t, true)
	useFakeTmuxScript(t, map[string]fakeTmuxReply{"list-windows": {}})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.port"), []byte("50001"), 0o600); err != nil {
		t.Fatal(err)
	}
	owner := listenerNoneSeen
	orig := psmuxPorts
	t.Cleanup(func() { psmuxPorts = orig })
	psmuxPorts = &psmuxGuard{dir: func() (string, error) { return dir, nil }, owner: func(int) (listenerOwner, error) { return owner, nil }}
	l, err := readBackendLayout(context.Background(), tmuxMux{}, nil)
	if err != nil || l.Backend != "tmux" || l.Groups == nil || len(l.Groups) != 0 {
		t.Errorf("no session: %+v %v", l, err)
	}
	owner = listenerTrustedOwner
	if _, err = readBackendLayout(context.Background(), tmuxMux{}, nil); !errors.Is(err, errNoWindows) {
		t.Errorf("a session that runs, not read: %v", err)
	}
	// A real tmux never answers so.
	owner = listenerNoneSeen
	usePsmux(t, false)
	if _, err = readBackendLayout(context.Background(), tmuxMux{}, nil); !errors.Is(err, errNoWindows) {
		t.Errorf("tmux: %v", err)
	}
}

// Nothing to move still changes the backend.
func TestBackendSwitchWithoutWorkspaces(t *testing.T) {
	s := newSwitchTest(t)
	s.old.snap.Groups = nil
	if r, code := s.run("hc", "--yes"); code != 0 || r.Groups != 0 || s.savedMux() != "hc" {
		t.Errorf("%d %+v", code, r)
	}
}

// The preview counts the panes that become tabs by the Herdr that will run:
// its server when one runs, else the program installed.
func TestBackendSwitchPreviewsSplits(t *testing.T) {
	for _, tt := range []struct {
		installed, running string
		asTabs             int
		say                string
	}{
		{"0.9.5", "", 0, ""},
		{"0.9.1", "", 1, "Herdr 0.9.1 cannot split panes, 0.9.3 or later can: 1 pane becomes a tab in the same workspace."},
		{"0.9.5", "0.9.1", 1, "Herdr 0.9.1 cannot"},
		{"0.9.1", "0.9.5", 0, ""},
	} {
		s := newSwitchTest(t)
		s.goos = "linux"
		s.herdrServerVersion = func() string { return tt.running }
		for _, bin := range []string{"herdr", "/usr/bin/herdr"} {
			s.runner.outputs[bin+" --version"] = "herdr " + tt.installed + "\n"
		}
		r, code := s.run("herdr", "--dry-run")
		if code != 0 || r.AsTabs != tt.asTabs || r.Panes != 4 {
			t.Errorf("%+v: %d %+v", tt, code, r)
		}
		if said := s.stderr.String(); tt.say != "" && !strings.Contains(said, tt.say) || tt.say == "" && strings.Contains(said, "cannot split") {
			t.Errorf("%+v says\n%s", tt, said)
		}
	}
}

func TestPreviewSwitchOnWindows(t *testing.T) {
	c := newTestCLI(t, "windows")
	l := backendLayout{Backend: "tmux", Groups: []layoutGroup{{ID: "$1", Name: "api", Tabs: []layoutTab{
		{ID: "$1:0", Key: "@1", Panes: []layoutPaneInfo{{ID: "a", Folder: "/a"}, {ID: "b", Folder: "/b"}, {ID: "c", Folder: "/c"}}},
	}}}}
	res := &switchResult{Backend: "herdr", Name: "Herdr", version: "0.9.5"}
	c.previewSwitch(l, newSwitchMove(l, "herdr", nil), nil, res)
	said := c.stdout.String() + c.stderr.String()
	if res.AsTabs != 2 || !strings.Contains(said, "Herdr cannot split panes on Windows: 2 panes become tabs in the same workspace.") {
		t.Errorf("%+v says\n%s", res, said)
	}
}

// An install that is part of a move does not say that the backend stays.
func TestBackendSwitchInstallsQuietly(t *testing.T) {
	s := newSwitchTest(t)
	s.svc.Stop()
	s.cfg.Mux = "hc"
	s.saveConfig(s.cfg)
	if err := s.svc.Start(); err != nil {
		t.Fatal(err)
	}
	delete(s.runner.paths, "tmux")
	prefix := t.TempDir()
	s.brewPrefixes = []string{prefix}
	putProgram(t, prefix, "bin", "brew")
	if err := os.Mkdir(filepath.Join(prefix, "Cellar"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := backendRunner
	t.Cleanup(func() { backendRunner = orig })
	backendRunner = func(io.Writer, string, []string, []string, time.Duration) error {
		s.runner.outputs[putProgram(t, prefix, "bin", "tmux")+" -V"] = "tmux 3.6a\n"
		return nil
	}
	r, code := s.run("tmux", "--yes")
	if code != 0 || len(r.Install) == 0 || s.savedMux() != "tmux" {
		t.Fatalf("%d %+v\n%s", code, r, s.stderr.String())
	}
	if said := s.stderr.String(); !strings.Contains(said, "is installed") || strings.Contains(said, "keeps the backend") || strings.Contains(said, "Next:") {
		t.Errorf("said\n%s", said)
	}
}

func TestFoldLog(t *testing.T) {
	at := func(s, line string) string { return "2027/01/01 08:00:0" + s + " " + line }
	text := strings.Join([]string{at("0", "listening"), at("1", "no such file"), at("2", "no such file"), at("3", "no such file"), "bye"}, "\n")
	want := strings.Join([]string{at("0", "listening"), at("3", "no such file") + " (3 times)", "bye"}, "\n")
	if got := foldLog(text, 15); got != want {
		t.Errorf("got\n%s", got)
	}
	if got := foldLog(text, 1); got != "bye" {
		t.Errorf("the last one: %q", got)
	}
}
