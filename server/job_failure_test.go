package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each way a start can fail before its agent's pane shows is kept under a
// code of its own, never the backend's own text.
func TestDispatchTabFailureCodes(t *testing.T) {
	const raw = "secret backend text"
	for code, setup := range map[string]func(t *testing.T, a *agentAPI, f *dispatchFake){
		tabOpenFailed: func(_ *testing.T, a *agentAPI, f *dispatchFake) {
			a.m = failingTabs{dispatchFake: f, err: errors.New(raw)}
		},
		paneOtherFolder: func(t *testing.T, _ *agentAPI, f *dispatchFake) {
			f.newTabCwd, f.shellOnly = t.TempDir(), true
		},
		paneNotShown: func(_ *testing.T, a *agentAPI, f *dispatchFake) {
			a.m = failingTabs{dispatchFake: f}
		},
	} {
		t.Run(code, func(t *testing.T) {
			a, f, j := dispatchStartTest(t)
			snap, _ := a.freshSnapshot(context.Background())
			g, ok := a.dispatchGroup(snap, j)
			if !ok {
				t.Fatal("no group for the job")
			}
			setup(t, a, f)
			_, err := a.dispatchTab(context.Background(), j, g, f.dir, askSelfClaim())
			if got := startCode(err, "tab"); got != code {
				t.Errorf("code %q (%v), want %q", got, err, code)
			}
			if strings.Contains(startFailureText(code), raw) {
				t.Error("the backend's text is shown")
			}
		})
	}
}

// The ledger keeps the code of the step that failed, for a run in a tab and
// for one in a worktree.
func TestDispatchJobKeepsFailureCode(t *testing.T) {
	a, f, j := dispatchStartTest(t)
	a.m = failingTabs{dispatchFake: f, err: errors.New("no room")}
	a.dispatchJob(context.Background(), j)
	got, _ := a.jobs.job(j.ID)
	if got.leasing() || got.Dispatch == nil || got.Dispatch.Error != tabOpenFailed || got.Dispatch.Fails != 1 {
		t.Errorf("dispatch %+v", got.Dispatch)
	}
	if got.startFailed() != tabOpenFailed {
		t.Errorf("start failed %q", got.startFailed())
	}
}

// A tab opened but never told from another is left, and the ledger keeps both
// that and what went wrong before it.
func TestDispatchLeftKeepsCause(t *testing.T) {
	for cause, setup := range map[string]func(t *testing.T, a *agentAPI, f *dispatchFake){
		paneOtherFolder: func(t *testing.T, _ *agentAPI, f *dispatchFake) { f.newTabCwd, f.shellOnly = t.TempDir(), true },
		paneNotShown:    func(_ *testing.T, a *agentAPI, f *dispatchFake) { a.m = failingTabs{dispatchFake: f} },
	} {
		t.Run(cause, func(t *testing.T) {
			a, f, j := dispatchStartTest(t)
			setup(t, a, f)
			a.dispatchJob(context.Background(), j)
			got, _ := a.jobs.job(j.ID)
			if d := got.Dispatch; got.leasing() || d.Error != tabLeft || d.Cause != cause || !d.Failed || got.startFailed() != cause {
				t.Errorf("dispatch %+v", d)
			}
		})
	}
}

// While the panes cannot be read, what a start made is not undone yet: once it
// is, by a later round, the ledger has what failed first, not that the lease
// was abandoned.
func TestDispatchDeferredUndoKeepsCode(t *testing.T) {
	for _, c := range []struct{ step, tab, code, want, cause string }{
		{leaseTab, "t9", paneNotShown, tabLeft, paneNotShown},
		{leaseTab, "", tabOpenFailed, tabOpenFailed, ""},
		{leaseTab, "", "abandoned", "abandoned", ""},
	} {
		a, f, j := dispatchStartTest(t)
		if _, err := a.jobs.takeLease(j.ID, runDigest(j), jobLease{Step: c.step, Tab: c.tab, PID: 1 << 30}); err != nil {
			t.Fatal(err)
		}
		f.onSnapshot = func() error { return errors.New("no panes") }
		a.failDispatch(context.Background(), j.ID, c.code)
		if got, _ := a.jobs.job(j.ID); !got.leasing() || got.Dispatch.Error != "" {
			t.Fatalf("%s: settled without the panes: %+v", c.code, got.Dispatch)
		}
		f.onSnapshot = nil
		snap, _ := a.freshSnapshot(context.Background())
		list, _ := a.jobs.jobs()
		a.settleLeases(context.Background(), snap, list)
		if got, _ := a.jobs.job(j.ID); got.leasing() || got.Dispatch.Error != c.want || got.Dispatch.Cause != c.cause {
			t.Errorf("%s: %+v", c.code, got.Dispatch)
		}
	}
}

// The code cannot be written: said in the log, the lease left as it is.
func TestKeepLeaseCodeUnsaved(t *testing.T) {
	jt := newRepoTest(t)
	logs := captureLogs(t)
	// A directory in the place of the ledger, which no system reads as a file.
	if err := os.MkdirAll(filepath.Join(jt.dir, "jobs.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	jt.agent.jobs.keepLeaseCode("j1", "start")
	if !strings.Contains(logs.String(), "dispatch j1: record why it failed") {
		t.Errorf("logs %q", logs)
	}
}

// A job whose agent is gone goes back to do with why, where the backend
// opens no tab to resume it in.
func TestResumeUnsupportedKeepsCode(t *testing.T) {
	a, f, j := dispatchStartTest(t)
	a.m = noTaskTabs{dispatchFake: f}
	j, err := a.jobs.update(j.ID, "", func(j *job) error {
		j.State, j.Agent = "active", &jobAgent{Key: "k", PaneID: "%9", Kind: "claude", Session: histID1}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	a.resumeJob(context.Background(), j)
	got, _ := a.jobs.job(j.ID)
	if got.State != "todo" || got.Agent != nil || got.Dispatch.Error != resumeUnsupported || got.startFailed() != "" {
		t.Errorf("job %+v dispatch %+v", got, got.Dispatch)
	}
}

func TestStartCode(t *testing.T) {
	if c := startCode(errors.New("x"), "tab"); c != "tab" {
		t.Errorf("a plain error: %q", c)
	}
	inner := errors.New("inner")
	err := failedAs(paneNotShown, inner)
	if startCode(err, "worktree") != paneNotShown || !errors.Is(err, inner) || err.Error() != "inner" {
		t.Errorf("err %v", err)
	}
}

// failingTabs opens no tab: NewTaskTab fails with err, or, with none, names
// a tab that never shows.
type failingTabs struct {
	*dispatchFake
	err error
}

func (f failingTabs) NewTaskTab(context.Context, string, string, string) (taskTab, error) {
	return taskTab{TabID: "t9"}, f.err
}

// Every code the steps of a start or a resume return has its sentence.
func TestStartFailureTexts(t *testing.T) {
	src, err := os.ReadFile("job_dispatch.go")
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{"tab", "worktree", "start_" + startExited, "start_" + startTimeout, "abandoned", "resume_unsupported",
		unapprovedCode, errRunMismatch, dialogClosed, worktreeLeft, tabLeft, chainBaseMissing, chainBranchExists, chainBaseOther,
		errRunNoFolder.code, tabOpenFailed, paneOtherFolder, paneNotShown, errBaseFetchFailed.code, errBaseFetchConfig.code,
		errGhMissing.code, errGhAuth.code, errNoRepo.code, errPromptTooLong.code, errRunPromptHidden.code, promptUnsure}
	for _, m := range regexp.MustCompile(`return "([a-z_]+)", err`).FindAllStringSubmatch(string(src), -1) {
		codes = append(codes, m[1])
	}
	if !slices.Contains(codes, "session_not_found") || !slices.Contains(codes, "snapshot") {
		t.Fatal("the codes in job_dispatch.go were not read")
	}
	for _, c := range codes {
		if text := startFailureText(c); !strings.HasSuffix(text, " ("+c+")") {
			t.Errorf("%s: %q", c, text)
		}
	}
	// One of another version, or damaged, is still shown.
	if text := startFailureText("brand\x1b_new"); text != plainText("brand\x1b_new") {
		t.Errorf("unknown: %q", text)
	}
}

// The PWA has a sentence in English and in Vietnamese for each code the CLI
// has one for, and no other: of a start that failed and of one that waits. Any
// other language may lack some until its next release, never have one more.
func TestStartTextsInPWA(t *testing.T) {
	files, err := filepath.Glob("../pwa/src/i18n/messages/*/jobs.ts")
	if err != nil {
		t.Fatal(err)
	}
	var langs []string
	for _, file := range files {
		lang := filepath.Base(filepath.Dir(file))
		langs = append(langs, lang)
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for key, texts := range map[string]map[string]string{"error": startFailureTexts, "waits": startWaitTexts} {
			var got []string
			for _, m := range regexp.MustCompile(`'jobs\.run\.`+key+`\.([a-z_]+)':`).FindAllStringSubmatch(string(src), -1) {
				if m[1] != "other" {
					got = append(got, m[1])
				}
			}
			slices.Sort(got)
			want := slices.Sorted(maps.Keys(texts))
			if lang == "en" || lang == "vi" {
				if !slices.Equal(got, want) {
					t.Errorf("%s %s has %q, want %q", lang, key, got, want)
				}
				continue
			}
			for _, code := range got {
				if !slices.Contains(want, code) {
					t.Errorf("%s %s has %q, which the CLI has not", lang, key, code)
				}
			}
		}
	}
	for _, lang := range []string{"en", "vi"} {
		if !slices.Contains(langs, lang) {
			t.Errorf("no jobs messages in %s", lang)
		}
	}
}

// Only a job still to do, with no agent and no start under way, has a start
// that failed.
func TestJobStartFailed(t *testing.T) {
	d := func(code string) *jobDispatch { return &jobDispatch{Error: code} }
	for name, c := range map[string]struct {
		j    job
		want string
	}{
		"failed":          {job{State: "todo", Dispatch: d("start")}, "start"},
		"never started":   {job{State: "todo"}, ""},
		"no failure":      {job{State: "todo", Dispatch: d("")}, ""},
		"starting again":  {job{State: "todo", Dispatch: &jobDispatch{Error: "start", Lease: &jobLease{At: time.Now()}}}, ""},
		"has an agent":    {job{State: "todo", Agent: &jobAgent{}, Dispatch: d("start")}, ""},
		"ended":           {job{State: "abandoned", Dispatch: d("start")}, ""},
		"left":            {job{State: "todo", Dispatch: &jobDispatch{Error: worktreeLeft, Cause: "start"}}, "start"},
		"left, no cause":  {job{State: "todo", Dispatch: d(tabLeft)}, tabLeft},
		"an old cause":    {job{State: "todo", Dispatch: &jobDispatch{Error: "bind", Cause: "start"}}, "bind"},
		"could not go on": {job{State: "todo", Dispatch: d(resumeUnsupported)}, ""},
	} {
		if got := c.j.startFailed(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// job show says why the last start failed and what to do, whether Termote
// tries again on its own or not.
func TestPrintRunLastFailure(t *testing.T) {
	show := func(d *jobDispatch) string {
		var b strings.Builder
		printRun(&b, jobView{job: job{State: "todo", Run: &jobRun{Kind: "claude"}, Dispatch: d}, RunView: &runView{Approved: true}})
		return b.String()
	}
	want := "  Last failure: " + startFailureText(errRunNoFolder.code) + "\n"
	for _, d := range []*jobDispatch{{Error: errRunNoFolder.code, Fails: 1}, {Error: errRunNoFolder.code, Fails: 3, Failed: true}} {
		if out := show(d); !strings.Contains(out, want) || strings.Contains(out, "stopped starting it after 3 failures") != d.Failed {
			t.Errorf("%+v: %s", d, out)
		}
	}
	left := show(&jobDispatch{Error: tabLeft, Cause: paneNotShown, Failed: true})
	if !strings.Contains(left, startFailureText(tabLeft)+"\n  Cause: "+startFailureText(paneNotShown)+"\n") {
		t.Errorf("left: %s", left)
	}
	for _, d := range []*jobDispatch{{}, {Error: "start", Lease: &jobLease{Step: leaseTab}}} {
		if out := show(d); strings.Contains(out, "Last failure") {
			t.Errorf("%+v: %s", d, out)
		}
	}
}

// A trigger's pull request says its job's start failed, by its code.
func TestPRTriggerViewStartError(t *testing.T) {
	a, _, _ := dispatchStartTest(t)
	tr := prTrigger{ID: "t1", PRs: map[int]*prTriggerPR{7: {Job: "j7", Made: true}, 8: {Job: "j8", Made: true}}}
	by := prTriggerSource + ":t1"
	v := a.viewPRTrigger(tr, []job{
		{ID: "j7", Title: "a", State: "todo", CreatedBy: by, Dispatch: &jobDispatch{Error: paneNotShown}},
		{ID: "j8", Title: "b", State: "active", CreatedBy: by, Agent: &jobAgent{}, Dispatch: &jobDispatch{Error: paneNotShown}},
	}, nil)
	if len(v.PRs) != 2 || v.PRs[0].StartError != "" || v.PRs[1].StartError != paneNotShown {
		t.Errorf("prs %+v", v.PRs)
	}
}
