package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseRunInput(t *testing.T) {
	if run, clear, err := parseRunInput(nil); run != nil || clear || err != nil {
		t.Errorf("absent = %v %v %v", run, clear, err)
	}
	if run, clear, err := parseRunInput(json.RawMessage(" null ")); run != nil || !clear || err != nil {
		t.Errorf("null = %v %v %v", run, clear, err)
	}
	run, _, err := parseRunInput(json.RawMessage(`{"kind":"claude","mode":"default","branch":"feat/x","base":"main"}`))
	if err != nil || run.Kind != "claude" || run.Mode != "" || run.Setup != runSetupFull || run.Worktree == nil ||
		run.Worktree.Branch != "feat/x" || run.Worktree.Base != "main" || run.Approval != nil {
		t.Fatalf("full = %+v %v", run, err)
	}
	run, _, err = parseRunInput(json.RawMessage(`{"kind":"codex","mode":"bypass","setup":"none"}`))
	if err != nil || run.Mode != "bypass" || run.Setup != runSetupNone || run.Worktree != nil {
		t.Fatalf("codex = %+v %v", run, err)
	}
	for _, bad := range []string{
		`[]`,
		`{"kind":"bash"}`,
		`{"kind":"claude","mode":"--yolo"}`,
		`{"kind":"opencode","mode":"bypass"}`,
		`{"kind":"claude","setup":"some"}`,
		`{"kind":"claude","postReview":"draft"}`,
		`{"kind":"claude","base":"main"}`,
		`{"kind":"claude","branch":"-x"}`,
		`{"kind":"claude","branch":"ok","base":"bad..ref"}`,
		`{"kind":"claude","extra":1}`,
		`{"kind":"claude","approval":{"by":"me"}}`,
		`{"kind":"claude","approvedFrom":{"source":"schedule"}}`,
	} {
		if _, _, err := parseRunInput(json.RawMessage(bad)); err == nil {
			t.Errorf("%s: accepted", bad)
		}
	}
}

func TestApplyRunInput(t *testing.T) {
	run := &jobRun{Kind: "claude"}
	j := job{State: "todo"}
	if err := applyRunInput(&j, nil, false); err != nil || j.Run != nil {
		t.Errorf("nothing = %v", err)
	}
	if err := applyRunInput(&j, run, false); err != nil || j.Run != run {
		t.Errorf("set = %v", err)
	}
	if err := applyRunInput(&j, nil, true); err != nil || j.Run != nil {
		t.Errorf("clear = %v", err)
	}
	for _, bound := range []job{
		{State: "active"},
		{State: "todo", Agent: &jobAgent{}},
		{State: "todo", Worktree: &jobTree{}},
		{State: "todo", Run: &jobRun{Kind: "claude", ApprovedFrom: &jobRunSource{}}},
	} {
		if err := applyRunInput(&bound, run, false); err != errRunBound {
			t.Errorf("%+v: %v", bound, err)
		}
	}
}

// The digest covers every field a dispatched start reads: changing any
// one drops the approval.
func TestRunDigest(t *testing.T) {
	if runDigest(job{}) != "" {
		t.Error("a job without a run has a digest")
	}
	base := func() job {
		return job{Repo: "/src/app", Prompt: "fix it", Workspace: "w1", Run: &jobRun{Kind: "claude", Setup: runSetupFull,
			Worktree: &jobRunTree{Branch: "b", Base: "main"}}}
	}
	d := runDigest(base())
	if d == "" || d != runDigest(base()) {
		t.Fatal("not stable")
	}
	// The same digest as before the review kind of trigger went: approvals
	// made then still hold.
	if d != "78e5b8981d41364d00387a12162ee9501281ec574fd0b22fc8d1511fec63be9a" {
		t.Errorf("digest %s changed", d)
	}
	for name, change := range map[string]func(*job){
		"repo":    func(j *job) { j.Repo = "/src/web" },
		"prompt":  func(j *job) { j.Prompt = "fix that" },
		"issue":   func(j *job) { j.Issue = &jobIssue{Repo: "github.com/o/r", Number: 1} },
		"kind":    func(j *job) { j.Run.Kind = "codex" },
		"mode":    func(j *job) { j.Run.Mode = "bypass" },
		"branch":  func(j *job) { j.Run.Worktree.Branch = "c" },
		"base":    func(j *job) { j.Run.Worktree.Base = "dev" },
		"no tree": func(j *job) { j.Run.Worktree = nil },
		"setup":   func(j *job) { j.Run.Setup = runSetupNone },
	} {
		j := base()
		change(&j)
		if runDigest(j) == d {
			t.Errorf("%s: same digest", name)
		}
	}
	// Neither the title nor the approval itself is in it.
	j := base()
	j.Title, j.Run.Approval = "other", &jobRunApproval{Digest: d}
	if runDigest(j) != d || !runApproved(j) {
		t.Error("title or approval changed the digest")
	}
	j.Prompt = "changed"
	if runApproved(j) {
		t.Error("approved after a change")
	}
}

type fakeRunSource map[string]runTemplate

func (f fakeRunSource) runTemplate(id string) (runTemplate, bool) {
	t, ok := f[id]
	return t, ok
}

// A server-made job is approved by its template: changing the template, or
// the job, drops it.
func TestDerivedApproval(t *testing.T) {
	store, err := newJobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := runTemplate{Rule: "schedule-branch-v1", Title: "Nightly", Prompt: "update deps", Workspace: "w1", Repo: "/src/app",
		Run: jobRun{Kind: "claude", Setup: runSetupFull, Worktree: &jobRunTree{Branch: "deps", Base: "main"}}}
	if _, _, err := store.createDerived(tpl, "schedule", "s1", runParams{Suffix: "1"}, ""); err != errRunNone {
		t.Fatalf("unapproved template: %v", err)
	}
	tpl.Run.Approval = &jobRunApproval{By: "password", Digest: templateDigest(tpl)}
	src := fakeRunSource{"s1": tpl}
	sources := map[string]runTemplateSource{"schedule": src}
	j, made, err := store.createDerived(tpl, "schedule", "s1", runParams{At: time.Unix(1, 0), Suffix: "20261218"}, "")
	if err != nil || !made {
		t.Fatal(err)
	}
	// The same run again, by id or by its template and time: no second job
	again, made, err := store.createDerived(tpl, "schedule", "s1", runParams{At: time.Unix(1, 0), Suffix: "20261218"}, "")
	if err != nil || made || again.ID != j.ID {
		t.Fatalf("again = %v %v %v", again.ID, made, err)
	}
	byID, made, err := store.createDerived(tpl, "schedule", "s1", runParams{At: time.Unix(2, 0), Suffix: "x"}, j.ID)
	if err != nil || made || byID.ID != j.ID {
		t.Fatalf("by id = %v %v %v", byID.ID, made, err)
	}
	fixed, made, err := store.createDerived(tpl, "schedule", "s1", runParams{At: time.Unix(3, 0), Suffix: "y"}, "00000000000000ab")
	if err != nil || !made || fixed.ID != "00000000000000ab" {
		t.Fatalf("fixed id = %v %v %v", fixed.ID, made, err)
	}
	// The workspace is not part of the approval of a run that makes its own
	// worktree: moved to another workspace of the same repository, it stays
	// approved. One without works in one folder (TestScheduleRunsInCheckout).
	moved := j.clone()
	moved.Workspace = "w9"
	if j.Run.Worktree.Branch != "deps-20261218" || j.Run.Approval != nil || j.Run.ApprovedFrom == nil || j.CreatedBy != "schedule:s1" {
		t.Fatalf("derived %+v %+v", j, j.Run)
	}
	if !derivedApproved(sources, j) || runApproved(j) || !derivedApproved(sources, moved) {
		t.Fatal("not approved by its template")
	}
	changed := j.clone()
	changed.Prompt = "something else"
	if derivedApproved(sources, changed) {
		t.Error("approved after the job changed")
	}
	tpl2 := tpl
	tpl2.Prompt = "new prompt"
	src["s1"] = tpl2
	if derivedApproved(sources, j) {
		t.Error("approved after the template changed")
	}
	delete(src, "s1")
	if derivedApproved(sources, j) || derivedApproved(nil, j) || derivedApproved(sources, job{}) {
		t.Error("approved without its template")
	}
}

// runTest is a jobs test with repositories, every kind startable, and a job
// to do in w1 with a run.
func runTest(t *testing.T) (*jobsTest, string) {
	t.Helper()
	jt := newRepoTest(t)
	stubUnattended(t, true)
	jt.agent.dispatch = newDispatcher(jt.dir)
	j := jt.create(map[string]any{"title": "A", "prompt": "fix the parser", "workspace": "w1",
		"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "fix/parser"}})
	return jt, j["id"].(string)
}

func (jt *jobsTest) runOp(as, id, op string, body map[string]any) (int, map[string]any) {
	jt.t.Helper()
	if _, ok := body["updated"]; !ok {
		body["updated"] = jt.stored(id).Updated.Format(time.RFC3339Nano)
	}
	return jt.do(as, http.MethodPost, "/api/mux/jobs/"+id+"/run/"+op, body)
}

func TestJobRunApprove(t *testing.T) {
	jt, id := runTest(t)
	j := jt.stored(id)
	if j.Run == nil || j.Run.Mode != "bypass" || j.Run.Worktree.Branch != "fix/parser" || j.Repo != "/src/app" {
		t.Fatalf("run %+v", j)
	}
	digest := runDigest(j)
	view := jt.list()[0]["runView"].(map[string]any)
	if view["approved"] != false || view["digest"] != digest || view["loosens"] != true || view["unsupported"] != nil {
		t.Errorf("view %v", view)
	}
	for _, as := range []string{"socket", "bridge", "bridge-full:socket", "bridge-full:basic", "bridge-full:none", "bridge-view:password", "view"} {
		if code, out := jt.runOp(as, id, "approve", map[string]any{"digest": digest}); code != http.StatusForbidden {
			t.Errorf("%s = %d %v", as, code, out)
		}
	}
	if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": "x"}); code != http.StatusConflict || out["code"] != "run_changed" {
		t.Errorf("wrong digest = %d %v", code, out)
	}
	if code, out := jt.runOp("full", id, "nope", map[string]any{}); code != http.StatusNotFound {
		t.Errorf("unknown op = %d %v", code, out)
	}
	if code, out := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/run/approve", map[string]any{"digest": digest}); code != http.StatusBadRequest {
		t.Errorf("no updated = %d %v", code, out)
	}
	code, out := jt.runOp("full", id, "approve", map[string]any{"digest": digest})
	if code != http.StatusOK || out["job"].(map[string]any)["runView"].(map[string]any)["approved"] != true {
		t.Fatalf("approve = %d %v", code, out)
	}
	if a := jt.stored(id).Run.Approval; a == nil || a.Digest != digest || a.By == "" {
		t.Errorf("approval %+v", a)
	}
	select {
	case <-jt.agent.dispatch.wakeCh:
	default:
		t.Error("not woken")
	}
	// A change of the prompt drops the approval; a new proposal of the run
	// clears it.
	if code, out := jt.patch("socket", id, map[string]any{"prompt": "fix the lexer"}); code != http.StatusOK ||
		out["job"].(map[string]any)["runView"].(map[string]any)["approved"] != false {
		t.Errorf("after prompt = %d %v", code, out)
	}
	if code, out := jt.patch("socket", id, map[string]any{"run": map[string]any{"kind": "claude"}}); code != http.StatusOK || jt.stored(id).Run.Approval != nil {
		t.Errorf("new run = %d %v", code, out)
	}
	if code, out := jt.patch("socket", id, map[string]any{"run": map[string]any{"kind": "claude", "approval": map[string]any{}}}); code != http.StatusBadRequest || out["code"] != "run_invalid" {
		t.Errorf("approval in a PATCH = %d %v", code, out)
	}
	if code, out := jt.patch("socket", id, map[string]any{"run": map[string]any{"kind": "claude"}, "pane": "w1:pa"}); code != http.StatusConflict || out["code"] != "run_bound" {
		t.Errorf("run with a pane = %d %v", code, out)
	}
	if code, _ := jt.patch("socket", id, map[string]any{"run": nil}); code != http.StatusOK || jt.stored(id).Run != nil {
		t.Errorf("cleared = %d", code)
	}
	if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": digest}); code != http.StatusConflict || out["code"] != "run_none" {
		t.Errorf("no run = %d %v", code, out)
	}
}

func TestJobRunApproveRefusals(t *testing.T) {
	jt, id := runTest(t)
	approve := func() (int, string) {
		code, out := jt.runOp("full", id, "approve", map[string]any{"digest": runDigest(jt.stored(id))})
		c, _ := out["code"].(string)
		return code, c
	}
	// A prompt that starts a shell command, or none at all.
	jt.patch("socket", id, map[string]any{"prompt": "!rm -rf ~"})
	if code, c := approve(); code != http.StatusBadRequest || c != "run_prompt" {
		t.Errorf("shell prompt = %d %s", code, c)
	}
	if v := jt.list()[0]["runView"].(map[string]any); v["blocked"] != "run_prompt" {
		t.Errorf("view %v", v)
	}
	jt.patch("socket", id, map[string]any{"prompt": ""})
	if code, c := approve(); c != "run_prompt" {
		t.Errorf("no prompt = %d %s", code, c)
	}
	// Room is kept for the preamble that may go in front of it.
	jt.patch("socket", id, map[string]any{"prompt": strings.Repeat("x", runPromptMax+1)})
	if code, c := approve(); c != "prompt_too_long" {
		t.Errorf("too long with the preamble = %d %s", code, c)
	}
	jt.patch("socket", id, map[string]any{"prompt": strings.Repeat("x", runPromptMax)})
	if v := jt.list()[0]["runView"].(map[string]any); v["blocked"] != nil {
		t.Errorf("at the bound: %v", v)
	}
	// The preamble shows with the run, read only, as it would go here.
	if v := jt.list()[0]["runView"].(map[string]any); v["preamble"] != unattendedPreamble(id, false) ||
		v["preambleV"] != float64(unattendedPreambleV) || v["preambleVia"] != expectedPreambleVia("claude", "x") {
		t.Errorf("preamble view: %v %v", v["preamble"], v["preambleVia"])
	}
	jt.patch("socket", id, map[string]any{"prompt": "ok"})
	// A kind this server cannot start.
	unattendedFor = func(Mux, string) unattended { return unattended{} }
	if code, c := approve(); code != http.StatusConflict || c != "run_unsupported" {
		t.Errorf("unsupported = %d %s", code, c)
	}
	if v := jt.list()[0]["runView"].(map[string]any); v["unsupported"] != true || v["noResume"] != true {
		t.Errorf("view %v", v)
	}
	stubUnattended(t, true)
	// Another Termote's orchestrator's job.
	jt.agent.jobs.update(id, "", func(j *job) error { j.CreatedBy = originKey("0123456789abcdef"); return nil })
	if _, c := approve(); c != "run_remote" {
		t.Errorf("remote = %s", c)
	}
	if code, out := jt.runOp("bridge-full:password", id, "approve", map[string]any{"digest": runDigest(jt.stored(id))}); code != http.StatusConflict && code != http.StatusForbidden || out["code"] != "run_remote" {
		t.Errorf("remote over the bridge = %d %v", code, out)
	}
	jt.agent.jobs.update(id, "", func(j *job) error { j.CreatedBy = ""; return nil })
	// Outside a repository.
	jt.patch("socket", id, map[string]any{"workspace": ""})
	if _, c := approve(); c != "run_no_repo" {
		t.Errorf("no repo = %s", c)
	}
	jt.patch("socket", id, map[string]any{"workspace": "w1"})
	// A job given an agent.
	jt.patch("socket", id, map[string]any{"pane": "w1:pa"})
	if code, c := approve(); code != http.StatusConflict || c != "run_bound" {
		t.Errorf("bound = %d %s", code, c)
	}
}

// A browser signed in to another Termote approves and retries a run here as
// one of this server's does; the approval names it. A job that Termote's CLI
// made without a pane of its own (createdBy "machine") is no orchestrator's,
// so it can be approved.
func TestJobRunApproveOverTheBridge(t *testing.T) {
	jt, id := runTest(t)
	jt.agent.jobs.update(id, "", func(j *job) error { j.CreatedBy = "machine"; return nil })
	logs := captureLogs(t)
	for _, as := range []string{"bridge-full:password", "bridge-full:device"} {
		jt.agent.jobs.update(id, "", func(j *job) error { j.Run.Approval = nil; return nil })
		if code, out := jt.runOp(as, id, "approve", map[string]any{"digest": runDigest(jt.stored(id))}); code != http.StatusOK {
			t.Fatalf("%s approve = %d %v", as, code, out)
		}
		if a := jt.stored(id).Run.Approval; a == nil || a.By != "machine" {
			t.Errorf("%s: approval %+v", as, a)
		}
	}
	if !strings.Contains(logs.String(), `by="machine" via="machine:password"`) {
		t.Errorf("audit: %s", logs)
	}
	jt.agent.jobs.update(id, "", func(j *job) error { j.Dispatch = &jobDispatch{Failed: true, Fails: 3}; return nil })
	if code, out := jt.runOp("bridge-full:socket", id, "retry", map[string]any{}); code != http.StatusForbidden || out["code"] != "run_user_only" {
		t.Errorf("retry from a CLI = %d %v", code, out)
	}
	if code, out := jt.runOp("bridge-full:device", id, "retry", map[string]any{}); code != http.StatusOK || jt.stored(id).Dispatch.Failed {
		t.Errorf("retry = %d %v", code, out)
	}
}

func TestJobRunRetry(t *testing.T) {
	jt, id := runTest(t)
	// One JSON value only.
	body := `{"updated":"` + jt.stored(id).Updated.Format(time.RFC3339Nano) + `"} {}`
	if code, _ := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/run/retry", body); code != http.StatusBadRequest {
		t.Errorf("two values = %d", code)
	}
	if code, _ := jt.do("full", http.MethodPost, "/api/mux/jobs/"+id+"/run/retry", `{"updated":"x"}`+"\n "); code == http.StatusBadRequest {
		t.Errorf("trailing whitespace refused")
	}
	// Nothing failed: nothing changes.
	before := jt.stored(id).Updated
	if code, _ := jt.runOp("full", id, "retry", map[string]any{}); code != http.StatusOK || !jt.stored(id).Updated.Equal(before) {
		t.Errorf("retry = %d", code)
	}
	jt.agent.jobs.update(id, "", func(j *job) error {
		j.Dispatch = &jobDispatch{Failed: true, Fails: 3, Error: "start"}
		return nil
	})
	if code, out := jt.runOp("socket", id, "retry", map[string]any{}); code != http.StatusForbidden {
		t.Errorf("socket retry = %d %v", code, out)
	}
	if code, out := jt.runOp("full", id, "retry", map[string]any{}); code != http.StatusOK {
		t.Fatalf("retry = %d %v", code, out)
	}
	if d := jt.stored(id).Dispatch; d.Failed || d.Fails != 0 || d.Error != "" {
		t.Errorf("dispatch %+v", d)
	}
}
