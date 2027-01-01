package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// laterTS is the time of laterTurn.
const laterTS = "2026-11-23T09:05:00.000Z"

// ignoredEnv is a file git ignores, written by the test itself.
const ignoredEnv = ".env.local"

// cleanUpBoth is the user's cleanup of a job shown with its agent.
func cleanUpBoth() map[string]any {
	return map[string]any{"close": true, "removeWorktree": true, "agent": true, "readTs": shownTS}
}

// readUpTo marks the job's answers read by its orchestrator up to ts.
func (ft *finishTest) readUpTo(ts string) {
	ft.set(func(j *job) { j.ReadConv, j.ReadTS = testSessionID, ts })
}

// agentLeft leaves only the shell the job's agent ran in.
func (ft *finishTest) agentLeft() {
	ft.f.mu.Lock()
	defer ft.f.mu.Unlock()
	for _, g := range ft.f.snap.Groups {
		for _, tab := range g.Tabs {
			for i := range tab.Panes {
				if p := &tab.Panes[i]; p.Agent != nil {
					p.Agent, p.Process = nil, &ProcessInfo{Name: "bash", Cwd: p.Process.Cwd}
				}
			}
		}
	}
}

// confirmShown posts the user's yes to the request with id.
func (ft *finishTest) confirmShown(as, id string, header http.Header) (int, map[string]any) {
	ft.t.Helper()
	return ft.doWith(as, http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish/env", map[string]any{
		"updated": ft.job().Updated.Format(time.RFC3339Nano), "files": []string{ignoredEnv}, "id": id}, header)
}

// shownRequest is the id of the request the user is shown, "" for none.
func (ft *finishTest) shownRequest() string {
	ft.t.Helper()
	id, _ := ft.envConfirmOf()["id"].(string)
	return id
}

// An orchestrator that read the newer answer does not stand for the user,
// who was shown the one before.
func TestJobFinishUserNewTurnReadByOrchestrator(t *testing.T) {
	ft := newFinishTest(t, false)
	ft.appendTranscript(laterTurn)
	ft.readUpTo(laterTS)
	ft.userRefused("read by the orchestrator", map[string]any{"close": true, "agent": true, "readTs": shownTS},
		http.StatusConflict, "finish_new_turn")
	if code, out := ft.finish(map[string]any{"close": true}); code != http.StatusOK {
		t.Errorf("the orchestrator's own finish = %d %v", code, out)
	}
}

// The agent the user saw left since: its last answer cannot be read any
// more, so they look again; one they saw gone holds nothing back.
func TestJobFinishUserAgentLeft(t *testing.T) {
	ft := newFinishTest(t, false)
	ft.appendTranscript(laterTurn)
	ft.agentLeft()
	ft.userRefused("the agent left", map[string]any{"close": true, "agent": true, "readTs": shownTS},
		http.StatusConflict, "finish_agent_left")
	if code, out := ft.finishUser("full", map[string]any{"close": true}); code != http.StatusOK || out["closed"] != true {
		t.Errorf("shown without its agent = %d %v", code, out)
	}
}

// Two jobs that both say they made the worktree: which one did last is not
// known, whatever order they were added in, so neither is cleaned up.
func TestJobFinishUserWorktreeOwnerUnknown(t *testing.T) {
	for _, order := range []time.Duration{-time.Hour, time.Hour} {
		ft := newFinishTest(t, true)
		ft.push()
		j := ft.job()
		tree := *j.Worktree
		o, err := ft.agent.jobs.create(job{Title: "other", State: "done", CreatedBy: "w1:self", Worktree: &tree})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ft.agent.jobs.update(o.ID, "", func(o *job) error { o.Created = j.Created.Add(order); return nil }); err != nil {
			t.Fatal(err)
		}
		ft.userRefused("made by two", cleanUpBoth(), http.StatusConflict, "finish_other_job")
		if c := ft.cleanup("full"); c != nil {
			t.Errorf("offered: %v", c)
		}
	}
}

// A job whose finish removed its worktree no longer owns what is made at
// the same path later, nor holds back the job that made it.
func TestJobFinishWorktreeRemovedGivesUpOwner(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	if code, out := ft.finishUser("full", cleanUpBoth()); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
	gitIn(t, ft.repo.main, "worktree", "add", "-q", ft.repo.wt, "feat")
	if c := ft.cleanup("full"); c != nil {
		t.Errorf("another's worktree offered: %v", c)
	}
	if code, out := ft.finishUser("full", map[string]any{"removeWorktree": true}); code != http.StatusConflict || out["code"] != "finish_worktree_not_made" {
		t.Errorf("finish again = %d %v", code, out)
	}
	if _, err := os.Stat(ft.repo.wt); err != nil {
		t.Errorf("another's worktree is gone: %v", err)
	}
	j := ft.job()
	tree := *j.Worktree
	tree.Made = true
	if jobUsedByOther([]job{j}, job{ID: "b", State: "review", Worktree: &tree}, true) {
		t.Error("the new owner is held back")
	}
}

// A confirm names the request shown: one that took its place since, though
// over the same files, is not what the user said yes to.
func TestJobFinishEnvConfirmNamesRequest(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	writeEnv(t, ft.repo.wt, ignoredEnv, secretValue)
	ft.userRefused("the user's", cleanUpBoth(), http.StatusConflict, "finish_worktree_env")
	mine := ft.shownRequest()
	ft.userRefused("the same again", cleanUpBoth(), http.StatusConflict, "finish_worktree_env")
	if mine == "" || ft.shownRequest() != mine {
		t.Errorf("the same request is %q, was %q", ft.shownRequest(), mine)
	}
	// The user's own always names it.
	if code, out := ft.confirmShown("full", "", nil); code != http.StatusConflict || out["code"] != "finish_env_changed" {
		t.Errorf("no id = %d %v", code, out)
	}
	ft.readUpTo(shownTS)
	ft.refused("the orchestrator's", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_worktree_env")
	theirs := ft.shownRequest()
	if theirs == mine {
		t.Fatal("another request has the same id")
	}
	if code, out := ft.confirmShown("full", mine, nil); code != http.StatusConflict || out["code"] != "finish_env_changed" {
		t.Errorf("replaced = %d %v", code, out)
	}
	// The user's, out of date, leaves the orchestrator's waiting.
	ft.appendTranscript(laterTurn)
	ft.userRefused("a newer answer", cleanUpBoth(), http.StatusConflict, "finish_new_turn")
	if ft.shownRequest() != theirs {
		t.Error("the orchestrator's request is dropped")
	}
	ft.readUpTo(laterTS)
	if code, out := ft.confirmShown("full", theirs, nil); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Errorf("confirm = %d %v", code, out)
	}
}

// A question open on the Termote that forwards the confirm holds the
// user's own cleanup, not the orchestrator's, which the yes answers; only a
// bridge says so.
func TestJobFinishEnvConfirmHeldByOrigin(t *testing.T) {
	open := http.Header{"X-Termote-Open-Ask": {"1"}}
	for _, c := range []struct {
		as   string
		user bool
		code int
	}{
		{"bridge-full:password", true, http.StatusConflict},
		{"bridge-full:password", false, http.StatusOK},
		{"full", true, http.StatusOK},
	} {
		ft := newFinishTest(t, true)
		ft.push()
		writeEnv(t, ft.repo.wt, ignoredEnv, secretValue)
		if c.user {
			ft.userRefused("the user's", cleanUpBoth(), http.StatusConflict, "finish_worktree_env")
		} else {
			ft.readUpTo(shownTS)
			ft.refused("the orchestrator's", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_worktree_env")
		}
		code, out := ft.confirmShown(c.as, ft.shownRequest(), open)
		if code != c.code || code != http.StatusOK && out["code"] != "finish_open_ask" {
			t.Errorf("%+v = %d %v", c, code, out)
		}
		if waits := ft.shownRequest() != ""; waits != (code != http.StatusOK) {
			t.Errorf("%+v: still waits %v", c, waits)
		}
	}
}

// Dead panes and answers that say nothing certain are not gone.
func TestPaneGoneBackends(t *testing.T) {
	// Each call has its own limit (paneGone's): starting the fakes, each new to
	// the system, may take longer than one limit for all of them.
	gone := func(m Mux, id string) bool { return (&agentAPI{m: m}).paneGone(context.Background(), id) }
	for _, c := range []struct {
		name  string
		reply fakeTmuxReply
		want  bool
	}{
		{"not listed", fakeTmuxReply{out: "%1\n%70\n"}, true},
		{"listed, dead or not", fakeTmuxReply{out: "%1\n%7\n"}, false},
		{"no pane at all", fakeTmuxReply{}, false},
		{"another shape", fakeTmuxReply{out: "%1\nx\n"}, false},
		{"fails", fakeTmuxReply{stderr: "can't find pane", code: 1}, false},
	} {
		args := useFakeTmuxScript(t, map[string]fakeTmuxReply{"list-panes": c.reply, "display-message": {out: "%7:1:0:1\n"}})
		if got := gone(tmuxMux{}, "%7"); got != c.want {
			t.Errorf("tmux %s = %v", c.name, got)
		}
		if got := strings.TrimSpace(args()); got != "list-panes -a -F #{pane_id}" {
			t.Errorf("argv = %q", got)
		}
	}
	if gone(tmuxMux{}, "$1:2") {
		t.Error("tmux: a bad id is gone")
	}
	orig := tmuxIsPsmux
	tmuxIsPsmux = true
	psmux := gone(tmuxMux{}, "%7")
	tmuxIsPsmux = orig
	if psmux {
		t.Error("psmux cannot tell")
	}

	useFakeZellij(t, map[string]string{
		"list-panes": "0\n" + `[{"id":3,"is_plugin":false,"tab_id":5},{"id":6,"is_plugin":false,"tab_id":5,"exited":true}]`,
	})
	z := newTestZellijMux()
	for n, want := range map[int]bool{3: false, 6: false, 9: true} {
		if got := gone(z, zellijPaneID("main", n)); got != want {
			t.Errorf("zellij pane %d = %v", n, got)
		}
	}
	if gone(z, "main") {
		t.Error("zellij: a bad id is gone")
	}
	if !gone(z, zellijPaneID("other", 3)) {
		t.Error("zellij: a session not listed is not gone")
	}
	useFakeZellij(t, map[string]string{"list-panes": "1\nThere is no active session!\n", "list-sessions": "0\nmain [Created 1m ago] \n"})
	if gone(z, zellijPaneID("main", 9)) {
		t.Error("zellij: a dropped command of a session that runs is gone")
	}
	useFakeZellij(t, map[string]string{"list-panes": "1\nbroken\n"})
	if gone(z, zellijPaneID("main", 9)) {
		t.Error("zellij: a failed list is gone")
	}

	f := newFakeHerdr(t)
	h := newTestHerdrMux(t, f)
	for code, want := range map[string]bool{"": false, "pane_not_found": true, "process_not_found": false, "internal": false} {
		f.mu.Lock()
		f.procFail = code
		f.mu.Unlock()
		if got := gone(h, startPane); got != want {
			t.Errorf("herdr %q = %v", code, got)
		}
	}
	if gone(h, "nope") {
		t.Error("herdr: a bad id is gone")
	}
}

// A newer answer, or a job changed since, refuses before the repository's
// teardown runs; the orchestrator's finish has its own check later.
func TestJobFinishUserShownBeforeTeardown(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	j := ft.job()
	in := jobFinishInput{By: "pwa", Close: true, RemoveWorktree: true, user: true, agentShown: true, readTS: shownTS}
	plan, err := ft.agent.finishCheck(ctx5s(t), j, in)
	if err != nil {
		t.Fatal(err)
	}
	before := func(in jobFinishInput) error { return ft.agent.finishBeforeTeardown(ctx5s(t), j, in) }
	if err := before(in); err != nil {
		t.Errorf("nothing newer = %v", err)
	}
	ft.appendTranscript(laterTurn)
	if err := before(in); err != errFinishNewTurn {
		t.Errorf("newer = %v", err)
	}
	if err := before(jobFinishInput{By: "w1:self"}); err != nil {
		t.Errorf("the orchestrator's = %v", err)
	}
	in.readTS = laterTS
	q, err := ft.agent.jobs.addAsk(ask{Text: "Merge?", Job: ft.id, CreatedBy: "w1:self", State: askOpen}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := before(in); err != errFinishOpenAsk {
		t.Errorf("a question since = %v", err)
	}
	if _, err := ft.agent.jobs.closeAsk(q.ID, "w1:self", ""); err != nil {
		t.Fatal(err)
	}
	// Another task given to its agent meanwhile changes nothing of the job.
	o, err := ft.agent.jobs.create(job{Title: "other", State: "active", CreatedBy: "w1:self", Agent: j.Agent})
	if err != nil {
		t.Fatal(err)
	}
	if err := before(in); err != errFinishOtherJob {
		t.Errorf("its agent has another job = %v", err)
	}
	if _, err := ft.agent.jobs.update(o.ID, "", func(o *job) error { o.State = "done"; return nil }); err != nil {
		t.Fatal(err)
	}
	ft.set(func(j *job) { j.Check = &jobCheck{State: checkRunning} })
	if err := before(in); err != errJobChecking {
		t.Errorf("its check runs since = %v", err)
	}
	ft.set(func(j *job) { j.Check = nil })
	ft.set(func(j *job) { j.State = "done" })
	var conflict *jobConflict
	if err := before(in); !errors.As(err, &conflict) {
		t.Errorf("changed job = %v", err)
	}
	plan.session.Agent = "nope"
	if err := ft.agent.finishShown(plan, in); err == nil {
		t.Error("a transcript that cannot be read passed")
	}
}

// An answer written while the finish waited, past the first checks, refuses
// under the locks, and so does the agent leaving then.
func TestJobFinishUserShownUnderLocks(t *testing.T) {
	for want, change := range map[string]func(ft *finishTest){
		"finish_new_turn":   func(ft *finishTest) { ft.appendTranscript(laterTurn); ft.readUpTo(laterTS) },
		"finish_agent_left": (*finishTest).agentLeft,
	} {
		ft := newFinishTest(t, true)
		ft.push()
		release, ok := ft.agent.worktreeSlot.take(ctx5s(t))
		if !ok {
			t.Fatal("no slot")
		}
		go func() {
			time.Sleep(700 * time.Millisecond)
			change(ft)
			release()
		}()
		if code, out := ft.finishUser("full", cleanUpBoth()); code != http.StatusConflict || out["code"] != want {
			t.Errorf("%s: finish = %d %v", want, code, out)
		}
		if len(ft.ff.closed)+len(ft.wm.removed) > 0 {
			t.Errorf("%s: closed %v removed %v", want, ft.ff.closed, ft.wm.removed)
		}
	}
}

// An answer written within the read cache's life of the polls still counts:
// a finish reads the transcript itself.
func TestJobFinishReadsPastCache(t *testing.T) {
	for _, user := range []bool{true, false} {
		ft := newFinishTest(t, false)
		ft.readUpTo(shownTS)
		ft.agent.reads = newTTLCache[transcriptResponse](time.Hour)
		s, err := ft.agent.session("w1:pa")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ft.agent.readCached(s, "", ""); err != nil {
			t.Fatal(err)
		}
		ft.appendTranscript(laterTurn)
		if user {
			ft.userRefused("the user's", map[string]any{"close": true, "agent": true, "readTs": shownTS}, http.StatusConflict, "finish_new_turn")
		} else {
			ft.refused("the orchestrator's", map[string]any{"close": true}, http.StatusConflict, "finish_unread")
		}
	}
}

// The job went to another agent while the user's cleanup waited: the yes was
// never about that one, whatever version of the job the confirm names.
func TestJobFinishEnvConfirmAnotherAgent(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	writeEnv(t, ft.repo.wt, ignoredEnv, secretValue)
	ft.userRefused("the user's", cleanUpBoth(), http.StatusConflict, "finish_worktree_env")
	id := ft.shownRequest()
	ft.set(func(j *job) { ag := *j.Agent; ag.Session = "99999999-2222-4333-8444-555555555555"; j.Agent = &ag })
	if code, out := ft.confirmShown("full", id, nil); code != http.StatusConflict || out["code"] != "finish_agent_changed" {
		t.Errorf("confirm = %d %v", code, out)
	}
	if ft.shownRequest() != "" {
		t.Error("the request out of date still waits")
	}
	if len(ft.ff.closed)+len(ft.wm.removed) > 0 {
		t.Errorf("closed %v removed %v", ft.ff.closed, ft.wm.removed)
	}
}

// A cleanup sent from a dialog out of date refuses alone: the one another
// browser asked for since keeps waiting.
func TestJobFinishUserStaleKeepsOtherRequest(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	writeEnv(t, ft.repo.wt, ignoredEnv, secretValue)
	ft.appendTranscript(laterTurn)
	newer := cleanUpBoth()
	newer["readTs"] = laterTS
	ft.userRefused("shown the newer answer", newer, http.StatusConflict, "finish_worktree_env")
	id := ft.shownRequest()
	ft.userRefused("shown the older one", cleanUpBoth(), http.StatusConflict, "finish_new_turn")
	if ft.shownRequest() != id {
		t.Fatal("the other request is dropped")
	}
	if code, out := ft.confirmShown("full", id, nil); code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Errorf("confirm = %d %v", code, out)
	}
}
