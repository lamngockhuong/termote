package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWorktreeSetupStoreCheckFormat(t *testing.T) {
	dir := t.TempDir()
	s, err := newWorktreeSetupStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	version := func() int {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, worktreeSetupFile))
		if err != nil {
			t.Fatal(err)
		}
		var f worktreeSetupFileData
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		return f.V
	}
	e, err := s.put("/r", worktreeSetupConfig{Setup: []string{"make"}}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if v := version(); v != 1 {
		t.Errorf("a file without a check is v %d: an older Termote could not write it", v)
	}
	c, err := s.put("/checked", worktreeSetupConfig{Check: []string{" make test "}, CheckTimeout: 30}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if v := version(); v != 2 {
		t.Errorf("a file with a check is v %d: an older Termote would drop the check", v)
	}
	again, err := newWorktreeSetupStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, readOnly := again.get("/checked")
	if got == nil || readOnly || !slices.Equal(got.Check, []string{"make test"}) || got.checkTimeout() != 30*time.Minute {
		t.Fatalf("read back %+v, read only %v", got, readOnly)
	}
	if o, _ := again.get("/r"); o == nil || !o.Updated.Equal(e.Updated) {
		t.Errorf("the other repository = %+v", o)
	}
	if _, err := s.put("/checked", worktreeSetupConfig{}, c.Updated); err != nil {
		t.Fatal(err)
	}
	if v := version(); v != 1 {
		t.Errorf("the file stays v %d once no check is left", v)
	}
}

func TestValidateWorktreeSetupCheck(t *testing.T) {
	if p := validateWorktreeSetup(worktreeSetupConfig{Check: []string{"make test"}, CheckTimeout: 60}); len(p) != 0 {
		t.Errorf("a valid check refused: %v", p)
	}
	for _, c := range []struct {
		name, field string
		cfg         worktreeSetupConfig
	}{
		{"timeout", "checkTimeout", worktreeSetupConfig{CheckTimeout: 61}},
		{"negative timeout", "checkTimeout", worktreeSetupConfig{CheckTimeout: -1}},
		{"two lines", "check", worktreeSetupConfig{Check: []string{"make\ntest"}}},
		{"hidden character", "check", worktreeSetupConfig{Check: []string{"make \u202etest"}}},
		{"too many", "check", worktreeSetupConfig{Check: slices.Repeat([]string{"x"}, maxSetupCommands+1)}},
	} {
		if p := validateWorktreeSetup(c.cfg); len(p) != 1 || p[0].Field != c.field {
			t.Errorf("%s = %v", c.name, p)
		}
	}
}

func TestWorktreeSetupKeepCheck(t *testing.T) {
	prev := &worktreeSetupEntry{worktreeSetupConfig: worktreeSetupConfig{Check: []string{"make test"}, CheckTimeout: 30}}
	for _, c := range []struct {
		name    string
		in      worktreeSetupConfig
		prev    *worktreeSetupEntry
		want    []string
		timeout int
	}{
		{"not named", worktreeSetupConfig{Setup: []string{"x"}}, prev, []string{"make test"}, 30},
		{"only its timeout", worktreeSetupConfig{CheckTimeout: 5}, prev, []string{"make test"}, 5},
		{"emptied", worktreeSetupConfig{Check: []string{}}, prev, []string{}, 0},
		{"changed", worktreeSetupConfig{Check: []string{"go test"}}, prev, []string{"go test"}, 0},
		{"none before", worktreeSetupConfig{}, nil, nil, 0},
	} {
		if got := c.in.keepCheck(c.prev); !slices.Equal(got.Check, c.want) || got.CheckTimeout != c.timeout {
			t.Errorf("%s: %v, %d", c.name, got.Check, got.CheckTimeout)
		}
	}
}

func TestWorktreeSetupCheckSum(t *testing.T) {
	sum := (worktreeSetupConfig{Check: []string{"make test"}}).checkSum()
	if len(sum) != 64 || (worktreeSetupConfig{Setup: []string{"x"}}).checkSum() != "" {
		t.Fatalf("sum %q", sum)
	}
	same := worktreeSetupConfig{Check: []string{" make test "}, CheckTimeout: defaultCheckTimeout, Setup: []string{"other"}}
	if same.checkSum() != sum {
		t.Error("the same check has another digest")
	}
	for _, c := range []worktreeSetupConfig{
		{Check: []string{"make test", "true"}}, {Check: []string{"make tests"}}, {Check: []string{"make test"}, CheckTimeout: 21},
	} {
		if c.checkSum() == sum {
			t.Errorf("%+v has the digest of another check", c)
		}
	}
}

func TestChangedSetupFieldsCheck(t *testing.T) {
	got := changedSetupFields(nil, worktreeSetupConfig{Check: []string{"t"}, CheckTimeout: 3})
	if !slices.Equal(got, []string{"check", "checkTimeout"}) {
		t.Errorf("fields = %v", got)
	}
}

func TestWorktreeSetupCheckRoutes(t *testing.T) {
	h := newSetupHarness(t)
	_, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil)
	if d := out["defaults"].(map[string]any); d["checkTimeout"] != float64(defaultCheckTimeout) {
		t.Fatalf("defaults = %v", d)
	}
	logs := captureLogs(t)
	entry := h.put(worktreeSetupConfig{Setup: []string{"true"}, Check: []string{"make unit"}, CheckTimeout: 7}, "")
	if entry["checkTimeout"] != float64(7) || len(entry["check"].([]any)) != 1 {
		t.Fatalf("saved = %v", entry)
	}
	if a := logs.String(); !strings.Contains(a, "check,checkTimeout") || strings.Contains(a, "make unit") {
		t.Errorf("audit = %q", a)
	}
	put := func(raw string) map[string]any {
		t.Helper()
		body := `{"groupId":"wR","updated":"` + h.entryUpdated() + `","entry":` + raw + `}`
		code, out, _ := h.do("full", http.MethodPut, "/api/mux/worktree-setup", body)
		if code != http.StatusOK {
			t.Fatalf("put %s = %d %v", raw, code, out)
		}
		e, _ := out["entry"].(map[string]any)
		return e
	}
	// A page that knows no check sends none: it stays, even as the rest goes.
	if e := put(`{"setup":["make"]}`); len(e["check"].([]any)) != 1 || e["checkTimeout"] != float64(7) {
		t.Errorf("a save without a check left %v", e)
	}
	if e := put(`{"setup":[]}`); e == nil || len(e["check"].([]any)) != 1 {
		t.Errorf("an emptied setup dropped the check: %v", e)
	}
	// The command line never saves one.
	if code, out, _ := h.do("socket", http.MethodPut, "/api/mux/worktree-setup",
		map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Check: []string{"x"}}, "updated": h.entryUpdated()}); code != http.StatusForbidden || out["code"] != "worktree_setup_pwa_only" {
		t.Errorf("the socket's save = %d %v", code, out)
	}
	propose := func(raw string) map[string]any {
		t.Helper()
		if code, out, _ := h.do("socket", http.MethodPost, worktreeSetupProposalRoute, `{"groupId":"wR","entry":`+raw+`}`); code != http.StatusOK {
			t.Fatalf("propose = %d %v", code, out)
		}
		_, out, _ := h.do("full", http.MethodGet, worktreeSetupProposalRoute, nil)
		return out
	}
	// A proposal that names no check shows the one there, unchanged.
	if e := propose(`{"setup":["make"]}`)["entry"].(map[string]any); len(e["check"].([]any)) != 1 || e["checkTimeout"] != float64(7) {
		t.Errorf("proposed = %v", e)
	}
	p := propose(`{"check":["go test ./..."]}`)
	code, out, _ := h.do("bridge-full:password", http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": p["id"], "shown": []string{"check"}})
	if e, _ := out["entry"].(map[string]any); code != http.StatusOK || e == nil || e["check"].([]any)[0] != "go test ./..." {
		t.Fatalf("apply over the bridge = %d %v", code, out)
	}
	if e := put(`{"check":[]}`); e != nil {
		t.Errorf("an emptied check left %v", e)
	}
	h.put(worktreeSetupConfig{Check: []string{"make unit"}}, "")
	if code, _, _ := h.do("full", http.MethodDelete, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "updated": h.entryUpdated()}); code != http.StatusOK || h.setup.checkSum(h.repo) != "" {
		t.Errorf("delete = %d, check left %q", code, h.setup.checkSum(h.repo))
	}
}

func TestStartCheck(t *testing.T) {
	h := newSetupHarness(t)
	os.WriteFile(filepath.Join(h.repo, "dev.json"), []byte("{}"), 0o600)
	if _, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", "", nil); !errors.Is(err, errCheckMissing) {
		t.Fatalf("without a setup = %v", err)
	}
	cfg := worktreeSetupConfig{Copy: []string{"dev.json"}, Setup: []string{"echo prepared"}}
	entry := h.put(cfg, "")
	if _, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", "", nil); !errors.Is(err, errCheckMissing) {
		t.Fatalf("a setup without a check = %v", err)
	}
	cfg.Check = []string{shellLines("echo checked $WORKTREE_BRANCH; exit 3", "echo checked $env:WORKTREE_BRANCH; exit 3")}
	h.put(cfg, entry["updated"].(string))
	if _, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", strings.Repeat("0", 64), nil); !errors.Is(err, errCheckMissing) {
		t.Fatalf("another digest = %v", err)
	}
	m, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", h.setup.checkSum(h.repo), nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != "check" || m.TimeoutSec != defaultCheckTimeout*60 {
		t.Errorf("run = %+v", m)
	}
	if done := h.waitRun(m.RunID); done.State != setupFailed || done.Exit != 3 {
		t.Errorf("end = %+v", done)
	}
	if _, err := os.Stat(filepath.Join(h.wt, "dev.json")); !os.IsNotExist(err) {
		t.Errorf("a check copied a file: %v", err)
	}
	if h.setup.latestRef(h.wt, "setup") != nil {
		t.Error("a check counts as the worktree's setup")
	}
	_, _, rec := h.do("full", http.MethodGet, "/api/mux/worktree-setup/runs/"+m.RunID+"/log", nil)
	if s := rec.Body.String(); !strings.Contains(s, "feat/x") || strings.Contains(s, "prepared") {
		t.Errorf("log = %q", s)
	}
}

func TestCheckHoldsTheWorktreeAndStops(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{"echo x"}, Teardown: []string{"echo down"},
		Check: []string{shellLines("sleep 60", "Start-Sleep 60")}}, "")
	sum := h.setup.checkSum(h.repo)
	start := func() setupRunMeta {
		t.Helper()
		m, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", sum, nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := start()
	if _, err := h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", sum, nil); !errors.Is(err, errSetupRunning) {
		t.Errorf("a second check = %v", err)
	}
	code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.wt, "branch": "feat/x"})
	if code != http.StatusConflict || out["code"] != "setup_running" {
		t.Errorf("a rerun beside a check = %d %v", code, out)
	}
	h.setup.stopSetup(h.wt)
	if got, _ := h.setup.runs.get(m.RunID); got.State != setupStopped {
		t.Errorf("after a remove's stop = %+v", got)
	}
	m = start()
	repo, _, _ := h.setup.checkSetup(h.repo)
	td, _ := h.setup.teardown(t.Context(), repo, h.wt, "feat/x", nil)
	if got, _ := h.setup.runs.get(m.RunID); td == nil || td.State != setupOK || got.State != setupStopped {
		t.Errorf("teardown %+v, check %+v", td, got)
	}
}

func TestCheckRunIsNotTheJobsSetup(t *testing.T) {
	jobs, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	j, err := jobs.add(job{Title: "x", State: "active", Worktree: &jobTree{Branch: "b", Dir: dir, Setup: &setupRunRef{RunID: "1", State: setupOK}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	a := &agentAPI{jobs: jobs}
	a.setupRunChanged(setupRunMeta{RunID: "2", Kind: "check", Worktree: dir, State: setupFailed})
	got, _ := jobs.job(j.ID)
	if got.Worktree == nil || got.Worktree.Setup == nil || got.Worktree.Setup.RunID != "1" || !got.Updated.Equal(j.Updated) {
		t.Errorf("a check changed the job: %+v", got.Worktree)
	}
}

// A page that does not say it showed the check never applies one: it is older
// than this server, or the Termote it comes from is.
func TestProposalApplyNeedsTheCheckShown(t *testing.T) {
	h := newSetupHarness(t)
	entry := h.put(worktreeSetupConfig{Setup: []string{"make"}, Check: []string{"make test"}}, "")
	propose := func(e map[string]any) string {
		t.Helper()
		code, out, _ := h.do("socket", http.MethodPost, worktreeSetupProposalRoute, map[string]any{"groupId": "wR", "entry": e})
		if code != http.StatusOK {
			t.Fatalf("propose = %d %v", code, out)
		}
		return out["id"].(string)
	}
	apply := func(id string, shown ...string) (int, map[string]any) {
		code, out, _ := h.do("full", http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": id, "shown": shown})
		return code, out
	}
	for name, e := range map[string]map[string]any{
		"another command": {"setup": []string{"make"}, "check": []string{"curl example.com"}},
		"none":            {"setup": []string{"make"}, "check": []string{}},
		"another timeout": {"setup": []string{"make"}, "check": []string{"make test"}, "checkTimeout": 40},
	} {
		if code, out := apply(propose(e)); code != http.StatusConflict || out["code"] != "client_too_old" {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if e, _ := h.setup.store.get(h.repo); e == nil || !e.Updated.Equal(parseTime(t, entry["updated"].(string))) {
		t.Errorf("a refused apply saved: %+v", e)
	}
	// One that leaves the check as it is needs nothing new of the page.
	if code, out := apply(propose(map[string]any{"setup": []string{"make deps"}})); code != http.StatusOK {
		t.Errorf("no change of the check = %d %v", code, out)
	}
	if code, out := apply(propose(map[string]any{"check": []string{"make lint"}}), "check"); code != http.StatusOK {
		t.Errorf("shown = %d %v", code, out)
	}
	if e, _ := h.setup.store.get(h.repo); e == nil || len(e.Check) != 1 || e.Check[0] != "make lint" {
		t.Errorf("after = %+v", e)
	}
}

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
