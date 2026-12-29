package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// unseen has a character its reader does not see, by name.
var unseen = map[string]string{
	"variation selectors": "fix it" + string([]rune{0xFE00, 0xFE01, 0xFE00}),
	"joiners":             "fix" + string([]rune{0x200D, 0x200C, 0x200D}) + " it",
	"grapheme joiner":     "fix" + string(rune(0x034F)) + " it",
	"filler":              "fix" + string(rune(0x3164)) + " it",
	"zero width space":    "fix" + string(rune(0x200B)) + " it",
	// The control character goes as the prompt is kept, which puts the two
	// joiners side by side.
	"joiners around a control": "fix" + string([]rune{0x200D, 0x01, 0x200C}) + " it",
}

// keptUnseen is one the ledger keeps as it is.
var keptUnseen = unseen["variation selectors"]

// joined needs its joiners and its selectors: emoji, Persian, Hindi.
var joined = map[string]string{
	"family":  string([]rune{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467}) + " page",
	"heart":   string([]rune{0x2764, 0xFE0F, 0x200D, 0x1F525}) + " page",
	"persian": string([]rune{0x0645, 0x06CC, 0x200C, 0x062E, 0x0648, 0x0627, 0x0647, 0x0645}),
	"hindi":   string([]rune{0x0915, 0x094D, 0x200D, 0x0937, 0x0020, 0x0930, 0x094D, 0x200C, 0x092F}),
}

var claudeRun = map[string]any{"kind": "claude", "branch": "fix/x"}

// A job that has a run takes no prompt its reader does not see whole, however
// the two come together; one without a run takes any.
func TestJobRunRefusesUnseenPrompt(t *testing.T) {
	jt := newRepoTest(t)
	stubUnattended(t, true)
	refused := func(what string, code int, out map[string]any) {
		t.Helper()
		if code != http.StatusBadRequest || out["code"] != "run_prompt_hidden" {
			t.Errorf("%s = %d %v", what, code, out)
		}
	}
	for name, prompt := range unseen {
		for _, as := range []string{"socket", "full", "bridge-full:socket"} {
			code, out := jt.do(as, http.MethodPost, "/api/mux/jobs", map[string]any{"title": "A", "prompt": prompt, "workspace": "w1", "run": claudeRun})
			refused(name+" added as "+as, code, out)
		}
	}
	if n := len(jt.list()); n != 0 {
		t.Fatalf("%d jobs made", n)
	}
	id := jt.create(map[string]any{"title": "A", "prompt": keptUnseen, "workspace": "w1"})["id"].(string)
	code, out := jt.patch("socket", id, map[string]any{"run": claudeRun})
	refused("a run for the prompt it has", code, out)
	if jt.stored(id).Run != nil {
		t.Error("the run was kept")
	}
	if code, out := jt.patch("socket", id, map[string]any{"run": claudeRun, "prompt": "fix it"}); code != http.StatusOK {
		t.Fatalf("a run with another prompt = %d %v", code, out)
	}
	for name, prompt := range unseen {
		code, out := jt.patch("full", id, map[string]any{"prompt": prompt, "updated": jt.stored(id).Updated.Format(time.RFC3339Nano)})
		refused(name+" set", code, out)
	}
	if got := jt.stored(id).Prompt; got != "fix it" {
		t.Errorf("the prompt is %+q", got)
	}
	if code, out := jt.patch("socket", id, map[string]any{"prompt": keptUnseen, "run": nil}); code != http.StatusOK || jt.stored(id).Prompt != keptUnseen {
		t.Errorf("without its run = %d %v", code, out)
	}
	// One kept from before can still be changed in another part, or ended.
	jt.agent.jobs.update(id, "", func(j *job) error { j.Run = &jobRun{Kind: "claude"}; return nil })
	if code, out := jt.patch("socket", id, map[string]any{"note": "look", "state": "done"}); code != http.StatusOK || jt.stored(id).Prompt != keptUnseen {
		t.Errorf("another part = %d %v", code, out)
	}
}

func TestJobRunTakesJoinedText(t *testing.T) {
	jt, id := runTest(t)
	for name, prompt := range joined {
		if code, out := jt.patch("socket", id, map[string]any{"prompt": prompt}); code != http.StatusOK || jt.stored(id).Prompt != prompt {
			t.Errorf("%s = %d %v", name, code, out)
		}
		if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": runDigest(jt.stored(id))}); code != http.StatusOK {
			t.Errorf("%s approved = %d %v", name, code, out)
		}
	}
}

// A job kept from before is not approved, alone or with others.
func TestJobRunUnseenPromptNotApproved(t *testing.T) {
	jt, id := runTest(t)
	jt.agent.jobs.update(id, "", func(j *job) error { j.Prompt = keptUnseen; return nil })
	digest := runDigest(jt.stored(id))
	if code, out := jt.runOp("full", id, "approve", map[string]any{"digest": digest}); code != http.StatusBadRequest || out["code"] != "run_prompt_hidden" {
		t.Errorf("approve = %d %v", code, out)
	}
	code, out := jt.do("full", http.MethodPost, "/api/mux/jobs/runs/approve", map[string]any{"jobs": []map[string]any{
		{"id": id, "digest": digest, "updated": jt.stored(id).Updated.Format(time.RFC3339Nano)}}})
	if list, _ := out["jobs"].([]any); code == http.StatusOK || len(list) != 1 || list[0].(map[string]any)["code"] != "run_prompt_hidden" {
		t.Errorf("approve several = %d %v", code, out)
	}
	if got := jt.stored(id); got.Run.Approval != nil || got.Prompt != keptUnseen {
		t.Errorf("%+v %+q", got.Run, got.Prompt)
	}
	if v := jt.list()[0]["runView"].(map[string]any); v["blocked"] != "run_prompt_hidden" {
		t.Errorf("view %v", v)
	}
}

// One approved before is not started, by Termote or by start --job, and says
// why; its prompt and its approval stay as they are.
func TestJobUnseenPromptIsNotStarted(t *testing.T) {
	rt := newRunStartTest(t, "")
	rt.edit(func(j *job) {
		j.Prompt = keptUnseen
		j.Run.Approval.Digest = runDigest(*j)
	})
	snap, _ := rt.a.activity.lastSnapshot()
	if _, _, ok := rt.a.nextDispatch(snap); ok {
		t.Error("picked by the dispatcher")
	}
	if code, out := rt.start("socket", nil); code != http.StatusBadRequest || out["code"] != "run_prompt_hidden" {
		t.Errorf("start --job = %d %v", code, out)
	}
	got := rt.stored(rt.id)
	if v := rt.a.runViewOf(got); !v.Approved || v.Blocked != "run_prompt_hidden" {
		t.Errorf("view %+v", v)
	}
	if got.Prompt != keptUnseen || got.State != "todo" || got.Agent != nil || got.leasing() {
		t.Errorf("job %+v", got)
	}
	rt.edit(func(j *job) {
		j.Prompt = joined["family"]
		j.Run.Approval.Digest = runDigest(*j)
	})
	if j, _, ok := rt.a.nextDispatch(snap); !ok || j.ID != rt.id {
		t.Error("a prompt with a joined emoji is not picked")
	}
}

// Its agent started before the update: the prompt is not typed, and the job
// goes to review with the reason.
func TestUnseenPromptIsNotTyped(t *testing.T) {
	jt := newJobsTest(t)
	jt.agent.dispatch = newDispatcher(jt.dir)
	ag, err := jt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	j := approvedJob(t, jt.agent.jobs, "a", "")
	jt.agent.jobs.update(j.ID, "", func(j *job) error {
		j.Prompt = keptUnseen
		j.Run.Approval.Digest = runDigest(*j)
		j.Agent, j.State, j.Dispatch = &ag, "active", &jobDispatch{Prompt: true}
		return nil
	})
	snap, _ := jt.agent.activity.lastSnapshot()
	jt.agent.sendDispatchPrompts(context.Background(), snap)
	got := jt.stored(j.ID)
	if len(jt.f.pasted) != 0 || got.Dispatch.Prompt || got.Dispatch.Error != "run_prompt_hidden" || got.State != "review" || got.Prompt != keptUnseen {
		t.Errorf("typed %q, %s, %+v", jt.f.pasted, got.State, got.Dispatch)
	}
	if !slices.Contains(jobEventTextsOf(got, "run"), "prompt not sent: it has characters its reader would not see") {
		t.Errorf("events %v", jobEventTextsOf(got, "run"))
	}
}

// The file of an import is refused before anything is sent, only for a job
// with a run.
func TestJobTransferUnseenPrompt(t *testing.T) {
	e := jobTransferEntry{Ref: "0123456789abcdef", Title: "A"}
	run := &jobTransferRun{Kind: "claude", Branch: "fix/x", Check: true}
	for name, prompt := range unseen {
		e.Prompt, e.Run = prompt, run
		if _, err := checkTransferEntry(e); err == nil || !strings.Contains(err.Error(), "characters the user would not see") {
			t.Errorf("%s: %v", name, err)
		}
		e.Run = nil
		if _, err := checkTransferEntry(e); err != nil {
			t.Errorf("%s without a run: %v", name, err)
		}
	}
	for name, prompt := range joined {
		e.Prompt, e.Run = prompt, run
		if got, err := checkTransferEntry(e); err != nil || got.Prompt != prompt {
			t.Errorf("%s: %+q %v", name, got.Prompt, err)
		}
	}
}

// A schedule is not saved with such a prompt, but turned off as it is. The job
// one from before made says why it does not start, and is ended once the
// schedule is saved with another prompt.
func TestScheduleUnseenPrompt(t *testing.T) {
	s := newScheduleTest(t)
	in := func(prompt string) map[string]any {
		return map[string]any{"title": "Nightly", "cron": "0 3 * * *", "timezone": "UTC", "workspace": "w1", "prompt": prompt,
			"run": map[string]any{"kind": "claude", "mode": "bypass", "branch": "deps", "base": "main"}}
	}
	if code, out := s.do("full", http.MethodPost, schedulesRoute, in(keptUnseen)); code != http.StatusBadRequest || out["code"] != "run_prompt_hidden" {
		t.Errorf("made = %d %v", code, out)
	}
	id := s.add(map[string]any{"prompt": joined["persian"]})["id"].(string)
	if _, err := s.st.update(id, "", func(sc *schedule) error {
		sc.Prompt = keptUnseen
		sc.Run.Approval.Digest = templateDigest(sc.template())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.round(utcAt(3, 0, 10))
	jobs := s.scheduleJobs(id)
	if len(jobs) != 1 {
		t.Fatalf("%d jobs", len(jobs))
	}
	if v := s.agent.runViewOf(jobs[0]); v.Blocked != "run_prompt_hidden" {
		t.Errorf("view %+v", v)
	}
	if s.viewOf(id)["busy"] != true {
		t.Error("not busy while its own prompt cannot start")
	}
	put := func(prompt string, enabled bool) (int, any) {
		t.Helper()
		body := in(prompt)
		body["enabled"], body["updated"] = enabled, s.sched(id).Updated.Format(time.RFC3339Nano)
		code, out := s.do("full", http.MethodPut, schedulesRoute+"/"+id, body)
		return code, out["code"]
	}
	if code, c := put(keptUnseen, true); code != http.StatusBadRequest || c != "run_prompt_hidden" {
		t.Errorf("saved on = %d %v", code, c)
	}
	if code, c := put(unseen["filler"], false); c != "run_prompt_hidden" {
		t.Errorf("another such prompt = %d %v", code, c)
	}
	if code, c := put(keptUnseen, false); code != http.StatusOK || s.sched(id).Enabled || s.sched(id).Prompt != keptUnseen {
		t.Errorf("off = %d %v", code, c)
	}
	if code, c := put("update them", true); code != http.StatusOK {
		t.Errorf("another prompt = %d %v", code, c)
	}
	got := s.scheduleJobs(id)[0]
	if got.State != "abandoned" || got.Prompt != keptUnseen ||
		!slices.Contains(jobEventTextsOf(got, "run"), "its prompt had characters its reader would not see, and its schedule was saved again") {
		t.Errorf("the old job is %s: %v", got.State, jobEventTextsOf(got, "run"))
	}
}

func TestPRTriggerUnseenPrompt(t *testing.T) {
	pt := newPRTriggerTest(t)
	pt.user("alice", 101, "User")
	if code, out := pt.do("full", http.MethodPost, prTriggersRoute, triggerBody(map[string]any{"prompt": keptUnseen})); code != http.StatusBadRequest || out["code"] != "run_prompt_hidden" {
		t.Errorf("made = %d %v", code, out)
	}
	id := pt.addTrigger(map[string]any{"prompt": joined["heart"]})["id"].(string)
	if _, err := pt.st.updateTrigger(id, "", false, func(tr *prTrigger) error {
		tr.Prompt = keptUnseen
		tr.Run.Approval.Digest = templateDigest(tr.template())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := pt.change(id, map[string]any{"prompt": keptUnseen}); out["code"] != "run_prompt_hidden" {
		t.Errorf("saved on = %d %v", code, out)
	}
	if code, out := pt.change(id, map[string]any{"prompt": keptUnseen, "enabled": false}); code != http.StatusOK || pt.viewTrigger(id)["enabled"] != false {
		t.Errorf("off = %d %v", code, out)
	}
}

// No character that hidesText looks for is in the ranges it reads fast.
func TestPlainRune(t *testing.T) {
	for r := rune(0); r <= 0x10FFFF; r++ {
		quiet := r == 0x200C || r == 0x200D || r >= 0xFE00 && r <= 0xFE0F
		if plainRune(r) && (quiet || hiddenRune(r) || showsNothing(r)) {
			t.Errorf("U+%04X", r)
		}
	}
}

// The scan is one of the reads of every list of the jobs: a full ledger of the
// longest prompts.
func BenchmarkHidesText(b *testing.B) {
	for name, word := range map[string]string{"ascii": "fix the parser ", "vietnamese": "sửa trình phân tích ", "japanese": "構文解析を直す"} {
		text := strings.Repeat(word, maxJobPrompt/len(word))
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				for range maxJobs {
					hidesText(text)
				}
			}
		})
		j := job{Repo: "/src/app", Prompt: text, Run: &jobRun{Kind: "claude"}}
		b.Run(name+"/digest", func(b *testing.B) {
			for b.Loop() {
				for range maxJobs {
					runDigest(j)
				}
			}
		})
	}
}
