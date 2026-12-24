package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testSetup is a worktreeSetup in temporary dirs.
func testSetup(t *testing.T) *worktreeSetup {
	t.Helper()
	dir := t.TempDir()
	store, err := newWorktreeSetupStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := newWorktreeSetupRuns(filepath.Join(dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runs.stopAll)
	return &worktreeSetup{store: store, runs: runs}
}

// On tmux, Zellij and herdr-core the worktree is git's (gitWorktreeMux):
// the setup runs there the same way.
func TestWorktreeSetupOnGitBackend(t *testing.T) {
	repo := worktreeRepo(t)
	os.WriteFile(filepath.Join(repo, ".env.local"), []byte("K=v\n"), 0o600)
	base := filepath.Join(tempDirReal(t), "worktrees")
	f := &gitWorktreeFake{fakeMux: &fakeMux{}}
	f.add("$main", repo)
	rr := newTestRoots()
	gm := &gitWorktreeMux{m: f, git: rr.git, roots: rr, nest: newGitNester(rr), base: base, validName: nameCheck(true)}
	setup := testSetup(t)
	key, _ := worktreeSetupKey(repo)
	if _, err := setup.store.put(key, worktreeSetupConfig{Copy: []string{".env.local"}, Setup: []string{shellLines("touch ran", "New-Item ran")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	h := http.NewServeMux()
	registerWorktreeRoutes(h, f, gm, rr, hostAllowlist{}, newWorktreeSlot(), setup)
	rec := serve(h, apiRequest("POST", "/api/mux/worktrees", `{"groupId":"$main","branch":"feat/new"}`))
	body := decodeBody(t, rec)
	run, _ := body["setup"].(map[string]any)
	if rec.Code != 200 || run == nil {
		t.Fatalf("create = %d %v", rec.Code, body)
	}
	newPath := filepath.Join(base, filepath.Base(repo), "feat-new")
	if b, err := os.ReadFile(filepath.Join(newPath, ".env.local")); err != nil || string(b) != "K=v\n" {
		t.Fatalf("copy = %q %v", b, err)
	}
	m := setup.runs.wait(context.Background(), run["runId"].(string))
	if m.State != setupOK {
		t.Fatalf("run = %+v", m)
	}
	if _, err := os.Stat(filepath.Join(newPath, "ran")); err != nil {
		t.Error("the command did not run in the new worktree")
	}
}

// The create's setup commands run out of the slot: another worktree change
// gets it while they run.
func TestWorktreeSetupCommandsRunOutOfTheSlot(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{shellLines("sleep 30", "Start-Sleep 30")}}, "")
	code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktrees", map[string]any{"groupId": "wR", "branch": "feat/new"})
	if code != 200 || out["setup"] == nil {
		t.Fatalf("create = %d %v", code, out)
	}
	release, ok := h.api.slot.take(context.Background())
	if !ok {
		t.Fatal("the slot is held while the setup runs")
	}
	release()
	h.setup.runs.stop(h.made)
}

func TestJobFinishRunsTheTeardown(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	setup := testSetup(t)
	ft.agent.setup = setup
	setup.runs.setOnChange(ft.agent.setupRunChanged)
	marker := filepath.Join(t.TempDir(), "teardown")
	key, _ := worktreeSetupKey(ft.repo.main)
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("pwd > "+marker+"; exit 5", "(Get-Location).Path | Set-Content '"+marker+"'; exit 5")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	// A setup still running in the worktree stops first.
	s, err := setup.runs.start(setupRunSpec{Kind: "setup", Worktree: ft.repo.wt, Branch: "feat", Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
	if b, _ := os.ReadFile(marker); !sameDirPath(strings.TrimSpace(string(b)), ft.repo.wt) {
		t.Errorf("teardown ran in %q, want %s", b, ft.repo.wt)
	}
	if m, _ := setup.runs.get(s.RunID); m.State != setupStopped {
		t.Errorf("the setup = %+v, want stopped", m)
	}
	j := ft.job()
	if j.Teardown == nil || j.Teardown.State != setupFailed || j.Teardown.Exit != 5 {
		t.Errorf("job teardown = %+v", j.Teardown)
	}
	if j.Worktree == nil || j.Worktree.Setup == nil || j.Worktree.Setup.State != setupStopped {
		t.Errorf("job setup = %+v", j.Worktree)
	}
	if _, err := os.Stat(ft.repo.wt); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still there: %v", err)
	}
}

// A file the setup copied from the main checkout lets the finish remove
// the worktree without asking.
func TestJobFinishAfterSetupCopy(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	writeEnv(t, ft.repo.main, ".env.local", secretValue)
	if rs := copySetupFiles(ft.repo.main, ft.repo.wt, []string{".env.local"}, io.Discard); rs[0].State != "copied" {
		t.Fatalf("copy = %+v", rs[0])
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
}

// A job's worktree gets its setup run's state when the job is made, and
// every change of it after.
func TestJobLedgerKeepsTheSetupState(t *testing.T) {
	ft := newFinishTest(t, true)
	setup := testSetup(t)
	ft.agent.setup = setup
	setup.runs.setOnChange(ft.agent.setupRunChanged)
	m, err := setup.runs.start(setupRunSpec{Kind: "setup", Worktree: ft.repo.wt, Branch: "feat", Commands: []string{"exit 2"}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	setup.runs.wait(context.Background(), m.RunID)
	deadline := time.Now().Add(10 * time.Second)
	for {
		j := ft.job()
		if j.Worktree.Setup != nil && j.Worktree.Setup.State == setupFailed {
			if j.Worktree.Setup.RunID != m.RunID || j.Worktree.Setup.Exit != 2 {
				t.Errorf("setup = %+v", j.Worktree.Setup)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job = %+v", j.Worktree)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// A view-only device reads the state, nothing more.
	code, out := ft.do("view", http.MethodGet, "/api/mux/jobs", nil)
	jobs, _ := out["jobs"].([]any)
	var seen any
	if len(jobs) == 1 {
		seen = jobs[0].(map[string]any)["setup"]
	}
	if st, _ := seen.(map[string]any); code != 200 || st == nil || st["state"] != "failed" || st["runId"] != m.RunID {
		t.Errorf("view jobs = %d %v", code, out)
	}
	// jobTreeFor attaches the newest run when a job is made.
	j2 := ft.create(map[string]any{"title": "Again", "pane": "w9:pa", "createdBy": "w1:self", "worktree": map[string]any{"source": "w1", "branch": "feat", "made": false}})
	if tree, _ := j2["worktree"].(map[string]any); tree == nil || tree["setup"] == nil {
		t.Errorf("new job's worktree = %v", j2["worktree"])
	}
}

func TestHerdrPluginProbe(t *testing.T) {
	enabled := `{"id":"cli:plugin","result":{"plugins":[{"plugin_id":"lamngockhuong.worktree-setup","enabled":true}],"type":"plugin_list"}}`
	off := `{"id":"cli:plugin","result":{"plugins":[{"plugin_id":"lamngockhuong.worktree-setup","enabled":false}]}}`
	for raw, want := range map[string]bool{enabled: true, off: false, `{"result":{"plugins":[]}}`: false} {
		if got, err := parseHerdrPluginList([]byte(raw)); err != nil || got != want {
			t.Errorf("parse %s = %v %v", raw, got, err)
		}
	}
	if _, err := parseHerdrPluginList([]byte(`{"error":"x"}`)); err == nil {
		t.Error("no result parsed")
	}
	calls := 0
	answer, answerErr := enabled, error(nil)
	now := time.Now()
	p := &herdrPluginProbe{socket: "/s", now: func() time.Time { return now }, run: func(context.Context, string) ([]byte, error) {
		calls++
		return []byte(answer), answerErr
	}}
	logs := captureLogs(t)
	if !p.pluginEnabled(context.Background()) || !p.pluginEnabled(context.Background()) || calls != 1 {
		t.Fatalf("cached: calls %d", calls)
	}
	now = now.Add(61 * time.Second)
	answer, answerErr = "", errors.New("herdr: not found")
	if p.pluginEnabled(context.Background()) || calls != 2 {
		t.Errorf("failure counts as off: calls %d", calls)
	}
	if !strings.Contains(logs.String(), "cannot tell") {
		t.Errorf("log = %q", logs)
	}
	// The repository's own plugin config is looked at, never read.
	now = now.Add(61 * time.Second)
	answer, answerErr = enabled, nil
	main := t.TempDir()
	st := p.state(context.Background(), main)
	if !st.Enabled || st.RepoConfig || len(st.logLines()) != 1 {
		t.Errorf("state without the file = %+v", st)
	}
	target := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(target, []byte("secret"), 0o600)
	if os.Symlink(target, filepath.Join(main, herdrRepoSetupFile)) != nil {
		os.WriteFile(filepath.Join(main, herdrRepoSetupFile), nil, 0o600)
	}
	st = p.state(context.Background(), main)
	if !st.RepoConfig || len(st.logLines()) != 2 || !strings.Contains(strings.Join(st.logLines(), "\n"), "may run twice") {
		t.Errorf("state with the file = %+v %v", st, st.logLines())
	}
	var nilProbe *herdrPluginProbe
	if nilProbe.state(context.Background(), main) != nil || nilProbe.pluginEnabled(context.Background()) {
		t.Error("a nil probe answered")
	}
	if (*herdrPluginState)(nil).logLines() != nil {
		t.Error("nil state lines")
	}
}

// The plugin's warning heads the log of a run on Herdr.
func TestWorktreeSetupLogNamesTheHerdrPlugin(t *testing.T) {
	h := newSetupHarness(t)
	h.setup.herdr = &herdrPluginProbe{now: time.Now, run: func(context.Context, string) ([]byte, error) {
		return []byte(`{"result":{"plugins":[{"plugin_id":"lamngockhuong.worktree-setup","enabled":true}]}}`), nil
	}}
	os.WriteFile(filepath.Join(h.repo, herdrRepoSetupFile), []byte("x"), 0o600)
	h.put(worktreeSetupConfig{Setup: []string{"echo hi"}}, "")
	_, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil)
	if p, _ := out["herdrPlugin"].(map[string]any); p == nil || p["enabled"] != true || p["repoConfig"] != true {
		t.Errorf("herdrPlugin = %v", out["herdrPlugin"])
	}
	_, out, _ = h.do("full", http.MethodPost, "/api/mux/worktrees", map[string]any{"groupId": "wR", "branch": "feat/new"})
	id := out["setup"].(map[string]any)["runId"].(string)
	h.waitRun(id)
	_, _, rec := h.do("full", http.MethodGet, "/api/mux/worktree-setup/runs/"+id+"/log", nil)
	if !strings.Contains(rec.Body.String(), "lamngockhuong.worktree-setup is on") || !strings.Contains(rec.Body.String(), "may run twice") {
		t.Errorf("log = %s", rec.Body)
	}
}

func TestMainCheckout(t *testing.T) {
	if got := mainCheckout(WorktreeList{RepoRoot: "/linked-source", Worktrees: []Worktree{{Path: "/wt", Linked: true}, {Path: "/main"}}}); got != "/main" {
		t.Errorf("main = %q", got)
	}
	if got := mainCheckout(WorktreeList{RepoRoot: "/root", Worktrees: []Worktree{{Path: "/wt", Linked: true}}}); got != "/root" {
		t.Errorf("fallback = %q", got)
	}
	if got := mainCheckout(WorktreeList{}); got != "" {
		t.Errorf("none = %q", got)
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// A second remove's teardown waits for the first one's rather than cutting
// it short.
func TestTeardownWaitsForAnotherTeardown(t *testing.T) {
	setup := testSetup(t)
	wt := t.TempDir()
	repoDir := t.TempDir()
	key, _ := worktreeSetupKey(repoDir)
	marker := filepath.Join(t.TempDir(), "done")
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{shellLines("sleep 1; touch '"+marker+"'", "Start-Sleep 1; New-Item '"+marker+"'")}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	repo := setupRepo{Key: key, Main: repoDir, Name: "r"}
	first := make(chan *setupRunMeta, 1)
	go func() {
		m, _ := setup.teardown(context.Background(), repo, wt, "feat", nil)
		first <- m
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if m, ok := setup.runs.running(wt); ok && m.Kind == "teardown" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first teardown did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	second, _ := setup.teardown(context.Background(), repo, wt, "feat", nil)
	a := <-first
	if a == nil || second == nil || a.RunID != second.RunID || a.State != setupOK {
		t.Fatalf("first %+v, second %+v", a, second)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("the first teardown was cut short")
	}
}

// Where no teardown can start, the worktree is as it was.
func TestTeardownThatCannotStart(t *testing.T) {
	setup, wt, main := testSetup(t), t.TempDir(), t.TempDir()
	key, _ := worktreeSetupKey(main)
	if _, err := setup.store.put(key, worktreeSetupConfig{Teardown: []string{"echo x"}}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	repo := setupRepo{Key: key, Main: main, Name: "r"}
	gone := filepath.Join(wt, "gone")
	want := func(what string, s *worktreeSetup, dir string) {
		t.Helper()
		if m, touched := s.teardown(t.Context(), repo, dir, "feat", nil); m != nil || touched {
			t.Errorf("%s: %+v, touched %v", what, m, touched)
		}
	}
	want("no setups", nil, wt)
	want("the worktree gone", setup, gone)
	setup.runs.stopAll()
	want("the server stopping", setup, wt)

	j := job{Worktree: &jobTree{Dir: wt, Branch: "feat"}}
	for what, a := range map[string]*agentAPI{"no setups": {}, "the main checkout gone": {setup: setup, home: t.TempDir()}} {
		var plan finishPlan
		plan.tree.repo.Main = gone
		if a.finishTeardown(t.Context(), nil, j, plan, nil) {
			t.Errorf("%s: touched", what)
		}
	}
}

// A setup a rerun started after the teardown is stopped as the remove holds
// the slot, so it never runs on in a removed folder.
func TestRemoveStopsASetupStartedAfterTheTeardown(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{shellLines("sleep 30", "Start-Sleep 30")}}, "")
	m, err := h.setup.runs.start(setupRunSpec{Kind: "setup", Worktree: h.made, Branch: "feat/new", Commands: []string{shellLines("sleep 30", "Start-Sleep 30")}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	// No teardown configured: only the stop in the slot ends the setup.
	code, out, _ := h.do("full", http.MethodDelete, "/api/mux/worktrees/wNEW", map[string]any{"force": false, "path": h.made, "branch": "feat/new"})
	if code != 200 {
		t.Fatalf("remove = %d %v", code, out)
	}
	if got := h.waitRun(m.RunID); got.State != setupStopped {
		t.Errorf("setup = %+v, want stopped", got)
	}
	if _, running := h.setup.runs.running(h.made); running {
		t.Error("a setup still runs in the removed worktree")
	}
}
