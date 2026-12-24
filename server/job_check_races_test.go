package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// atHeader has f run once, while a setup or a teardown is about to be started:
// after what ran in the worktree was stopped, before the run is recorded.
func atHeader(s *worktreeSetup, f func()) {
	at := time.Now()
	s.herdr = &herdrPluginProbe{at: at, now: func() time.Time {
		if g := f; g != nil {
			f = nil
			g()
		}
		return at
	}}
}

// Every read of a transcript is held up as the slot comes: the last look ends
// with its time, or with the check, and Automation can be turned off.
func TestJobCheckTranscriptsHeldUpAsItBegins(t *testing.T) {
	for _, ends := range []string{"in time", "stopped"} {
		t.Run(ends, func(t *testing.T) {
			ct := doneCheckTest(t, nil)
			was := checkBeginMost
			t.Cleanup(func() { checkBeginMost = was })
			checkBeginMost = time.Minute
			if ends == "in time" {
				checkBeginMost = 50 * time.Millisecond
			}
			looked := afterLook(t)
			free := gated(t, ct).holdSlots()
			run := ct.waits()
			for range cap(transcriptReads) {
				transcriptReads <- struct{}{}
			}
			held := true
			release := func() {
				for range cap(transcriptReads) {
					if held {
						<-transcriptReads
					}
				}
				held = false
			}
			defer release()
			free()
			<-looked
			if ends == "stopped" {
				ct.agent.setup.runs.stopRun(run)
			}
			ct.settle()
			if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
				t.Errorf("%+v, %d runs", j.Check, ct.ran())
			}
			if _, changed, err := ct.agent.dispatch.turnOff(); !changed || err != nil {
				t.Errorf("turned off %t, %v", changed, err)
			}
			release()
		})
	}
}

// Automation turned off, and on again, while the worktree is read.
func TestJobCheckOffAndOnAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	h := gated(t, ct)
	d := ct.agent.dispatch
	was := checkLooked
	t.Cleanup(func() { checkLooked = was })
	checkLooked = func() {
		off, _, err := d.turnOff()
		if err != nil {
			t.Error(err)
		}
		on := off
		on.Enabled = true
		if err := d.setSettings(on, &off); err != nil {
			t.Error(err)
		}
	}
	free := h.holdSlots()
	ct.waits()
	free()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 || !h.slotsFree() {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	checkLooked = was
	ct.round()
	ct.want("review", checkPassed, "")
}

// A question asked during the last look, after the questions were read.
func TestJobCheckAskedAsItBegins(t *testing.T) {
	ct := doneCheckTest(t, nil)
	ask := func() { // straight into the ledger: the route looks the session up too
		if err := ct.agent.jobs.changeFile(func(f *jobFile) error {
			f.Asks = append(f.Asks, ask{ID: "Q1", Text: "Which?", Job: ct.id, State: askOpen, Created: ct.at, Updated: ct.at})
			return nil
		}); err != nil {
			t.Error(err)
		}
	}
	m := &askingMux{fakeWriter: ct.f, ask: ask}
	ct.agent.m = m
	was := checkLooked
	t.Cleanup(func() { checkLooked = was })
	checkLooked = func() { m.now.Store(true) }
	free := gated(t, ct).holdSlots()
	ct.waits()
	free()
	ct.settle()
	if j := ct.want("active", "", ""); j.Check.Lost != 0 || ct.ran() != 0 {
		t.Errorf("%+v, %d runs", j.Check, ct.ran())
	}
	// The same without slots: asked since the round read the questions.
	ct = doneCheckTest(t, nil)
	ct.addAsk(map[string]any{"text": "Which?", "job": ct.id})
	ct.agent.runCheck(t.Context(), ct.job(), newSetupRunID(), ct.at.Format("2006-01-02T15:04:05.000Z"))
	if j := ct.job(); j.State != "active" || j.checking() || ct.ran() != 0 {
		t.Errorf("%s %+v, %d runs", j.State, j.Check, ct.ran())
	}
}

// askingMux asks a question at the first look at the panes once now is set.
type askingMux struct {
	*fakeWriter
	now atomic.Bool
	ask func()
}

func (m *askingMux) Snapshot(ctx context.Context) (Snapshot, error) {
	if m.now.CompareAndSwap(true, false) {
		m.ask()
	}
	return m.fakeWriter.Snapshot(ctx)
}

// A round starts a check between the end of the one that waited and the
// setup, or the teardown, that took its place: these go first.
func TestSetupKeepsChecksOut(t *testing.T) {
	h := newSetupHarness(t)
	h.put(worktreeSetupConfig{Setup: []string{"echo x"}, Teardown: []string{"echo down"}, Check: []string{"echo y"}}, "")
	waits := func(ctx context.Context, _ io.Writer, _ func() bool) setupSlot { <-ctx.Done(); return nil }
	check := func() (setupRunMeta, error) {
		return h.setup.startCheck(newSetupRunID(), h.repo, h.wt, "feat/x", h.setup.checkSum(h.repo), waits)
	}
	begin := func() {
		t.Helper()
		if _, err := check(); err != nil {
			t.Fatal(err)
		}
	}
	var beside error
	slip := func() { _, beside = check() }
	rerun := func() (int, map[string]any) {
		code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.wt, "branch": "feat/x"})
		return code, out
	}
	ended := func() {
		t.Helper()
		gateUntil(t, "the run's end", func() bool { _, on := h.setup.runs.running(h.wt); return !on })
	}
	begin()
	atHeader(h.setup, slip)
	if code, out := rerun(); code != http.StatusOK || beside != errSetupRunning {
		t.Fatalf("rerun = %d %v, the check beside it %v", code, out, beside)
	}
	ended()
	begin() // nothing is kept once it is over
	atHeader(h.setup, slip)
	repo, _, _ := h.setup.checkSetup(h.repo)
	if m := h.setup.teardown(t.Context(), repo, h.wt, "feat/x"); m == nil || m.State != setupOK || beside != errSetupRunning {
		t.Fatalf("teardown %+v, the check beside it %v", m, beside)
	}
	// A rerun that fails half way keeps nothing either.
	begin()
	logs := filepath.Join(h.setup.runs.dir)
	atHeader(h.setup, func() {
		if err := os.RemoveAll(logs); err != nil {
			t.Error(err)
		}
	})
	if code, out := rerun(); code == http.StatusOK {
		t.Fatalf("a rerun without a log = %v", out)
	}
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	begin()
	h.setup.stopSetup(h.wt)
}
