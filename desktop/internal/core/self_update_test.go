package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSelfUpdatePlan(t *testing.T) {
	cases := []struct {
		app, server string
		behind      bool
		want        SelfOptions
	}{
		{"2.40.0", "2.40.0", true, SelfOptions{Both: true}},
		{"2.39.0", "2.40.0", true, SelfOptions{Both: true}},
		{"2.39.0", "2.40.0", false, SelfOptions{AppOnly: true, AppTo: "2.40.0"}},
		{"2.41.0-rc.1", "2.41.0-rc.2", false, SelfOptions{AppOnly: true, AppTo: "2.41.0-rc.2"}},
		// Never back, never alone past the server.
		{"2.40.0", "2.40.0", false, SelfOptions{}},
		{"2.41.0", "2.40.0", false, SelfOptions{}},
		{"2.41.0", "2.41.0-rc.1", false, SelfOptions{}},
		// A development build, or a server that did not tell.
		{DevVersion, "2.40.0", true, SelfOptions{}},
		{DevVersion, "2.40.0", false, SelfOptions{}},
		{"2.39.0", "", true, SelfOptions{}},
		{"2.39.0", "x", false, SelfOptions{}},
	}
	for _, c := range cases {
		if got := SelfUpdatePlan(c.app, c.server, c.behind); got != c.want {
			t.Errorf("SelfUpdatePlan(%s, %s, %v) = %+v, want %+v", c.app, c.server, c.behind, got, c.want)
		}
	}
	if (SelfOptions{}).Any() || !(SelfOptions{AppOnly: true}).Any() {
		t.Fatal("Any")
	}
}

// selfHarness is a SelfUpdater on a fake clock whose Apply records the
// versions asked for and answers with err.
type selfHarness struct {
	s     *SelfUpdater
	clock *fakeClock
	mu    sync.Mutex
	asked []string
	err   error
	fire  func() // the pending timer's function
	apps  int
	done  chan struct{}
}

func newSelfHarness(app string) *selfHarness {
	h := &selfHarness{clock: newFakeClock(), done: make(chan struct{}, 8)}
	h.s = NewSelfUpdater(app)
	h.s.now = h.clock.now
	h.s.after = func(d time.Duration, f func()) *time.Timer {
		h.fire = f
		return time.NewTimer(time.Hour)
	}
	h.s.OnApp = func() { h.mu.Lock(); h.apps++; h.mu.Unlock() }
	h.s.Apply = func(ctx context.Context, v string, step func(string)) error {
		step("Downloading")
		h.mu.Lock()
		h.asked = append(h.asked, v)
		err := h.err
		h.mu.Unlock()
		h.done <- struct{}{}
		return err
	}
	return h
}

func (h *selfHarness) waitApply(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("Apply never ran")
	}
	// Let the run record Apply's answer.
	deadline := time.Now().Add(5 * time.Second)
	for h.s.Status().State == SelfApp && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

var (
	tgA = Target{ID: "local", Label: "This computer"}
	tgB = Target{ID: "wsl:Ubuntu", Label: "Ubuntu"}
)

func TestSelfUpdateBothThroughTask(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	if !s.Begin(tgA, "2.39.0", "2.40.0") {
		t.Fatal("Begin refused")
	}
	if s.Begin(tgA, "2.39.0", "2.40.0") || !s.Busy() {
		t.Fatal("a second Begin was taken")
	}
	go func() { time.Sleep(10 * time.Millisecond); s.Answer(ChoiceBoth, StepTask) }()
	choice, step, ok := s.Answered(context.Background())
	if !ok || choice != ChoiceBoth || step != StepTask {
		t.Fatalf("answered %q %q %v", choice, step, ok)
	}
	if st := s.Status(); st.State != SelfServer || st.Target != "This computer" || st.From != "2.39.0" {
		t.Fatalf("%+v", st)
	}
	// Another target's news, and a non-change, are ignored.
	s.Settled(tgB.ID, "2.40.0", true)
	if st := s.Status(); st.State != SelfServer {
		t.Fatalf("another target moved it: %+v", st)
	}
	s.Settled(tgA.ID, "2.40.0", true)
	h.waitApply(t)
	if st := s.Status(); st.State != SelfRestarting || st.To != "2.40.0" || len(h.asked) != 1 || h.asked[0] != "2.40.0" || h.apps != 1 {
		t.Fatalf("%+v %v %d", st, h.asked, h.apps)
	}
	// Still busy: the app is about to restart.
	if s.Begin(tgA, "2.40.0", "") {
		t.Fatal("Begin while restarting")
	}
}

func TestSelfUpdateAppOnly(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.40.0", "2.40.0")
	s.Answer(ChoiceApp, StepTask)
	if c, step, ok := s.Answered(context.Background()); !ok || c != ChoiceApp || step != StepNone {
		t.Fatalf("%q %q %v", c, step, ok)
	}
	h.waitApply(t)
	if h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
	// A failure is told, and ends the run.
	h2 := newSelfHarness("2.39.0")
	h2.err = errors.New("checksums.txt is not signed by the Termote release key")
	h2.s.Begin(tgA, "2.40.0", "")
	h2.s.Answer(ChoiceApp, "")
	h2.waitApply(t)
	if st := h2.s.Status(); st.State != SelfFailed || !strings.Contains(st.Message, "not signed") || h2.s.Busy() {
		t.Fatalf("%+v", st)
	}
	// A release without the app for this platform is no failure.
	h3 := newSelfHarness("2.39.0")
	h3.err = fmt.Errorf("%w: linux/arm64", ErrNoPackage)
	h3.s.Begin(tgA, "2.40.0", "")
	h3.s.Answer(ChoiceApp, "")
	h3.waitApply(t)
	if st := h3.s.Status(); st.State != SelfDone || !strings.Contains(st.Message, "no desktop app") {
		t.Fatalf("%+v", st)
	}
	// Another copy running is told how to find and close it, in the
	// page's words rather than the lock's.
	h4 := newSelfHarness("2.39.0")
	h4.err = ErrOtherCopies
	h4.s.Begin(tgA, "2.40.0", "")
	h4.s.Answer(ChoiceApp, "")
	h4.waitApply(t)
	if st := h4.s.Status(); st.State != SelfFailed || st.Message != NativeText("en", "self.msg.otherCopies") || h4.s.Busy() {
		t.Fatalf("%+v", st)
	}
}

func TestSelfUpdateCancelAndGap(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.39.0", "2.40.0")
	go func() { time.Sleep(10 * time.Millisecond); s.Answer("", "") }()
	if _, _, ok := s.Answered(context.Background()); ok {
		t.Fatal("Cancel answered yes")
	}
	if s.Busy() || s.Status().State != SelfIdle {
		t.Fatalf("%+v", s.Status())
	}
	if s.Begin(tgA, "2.39.0", "2.40.0") {
		t.Fatal("Begin within the gap")
	}
	// Clear drops an ended run, never one going on.
	h0 := newSelfHarness("2.39.0")
	h0.s.Begin(tgA, "2.39.0", "")
	h0.s.Clear()
	if !h0.s.Busy() {
		t.Fatal("cleared a run going on")
	}
	h0.s.TargetChanged(tgB.ID)
	h0.s.Clear()
	if h0.s.Status().State != SelfIdle {
		t.Fatal("an ended run kept")
	}
	h.clock.add(updateGap)
	if !s.Begin(tgA, "2.39.0", "2.40.0") {
		t.Fatal("Begin after the gap")
	}
	// A dialog never answered stops holding the update.
	h.clock.add(updateAskWait)
	if s.Busy() || s.Status().State != SelfIdle {
		t.Fatal("an unanswered dialog still holds it")
	}
	if _, _, ok := s.Answered(context.Background()); ok {
		t.Fatal("an expired dialog answered")
	}
	// Answered with nothing asked, and a done context.
	s2 := newSelfHarness("2.39.0").s
	if _, _, ok := s2.Answered(context.Background()); ok {
		t.Fatal("answered with nothing asked")
	}
	s2.Begin(tgA, "2.39.0", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, ok := s2.Answered(ctx); ok {
		t.Fatal("answered after the request ended")
	}
	// Nobody waits for that dialog any more: its late click does nothing.
	if s2.Answer(ChoiceBoth, StepTask) || s2.Busy() || s2.Status().State != SelfIdle {
		t.Fatalf("a dialog nobody waits for was taken: %+v", s2.Status())
	}
	h3 := newSelfHarness("2.39.0")
	s3 := h3.s
	s3.Begin(tgA, "2.39.0", "")
	old := s3.Asking()
	if !s3.AnswerRun(old, ChoiceBoth, StepUpdater) || s3.Answer(ChoiceApp, "") || s3.AnswerRun(old, ChoiceApp, "") {
		t.Fatal("answered twice")
	}
	if st := s3.Status(); st.State != SelfServer || st.Step != StepUpdater {
		t.Fatalf("%+v", st)
	}
	// An old dialog's click never answers a newer update.
	h4 := newSelfHarness("2.39.0")
	s4 := h4.s
	s4.Begin(tgA, "2.39.0", "")
	first := s4.Asking()
	h4.clock.add(updateAskWait)
	if s4.AnswerRun(first, ChoiceBoth, StepTask) {
		t.Fatal("an expired dialog answered")
	}
	if !s4.Begin(tgB, "2.39.0", "") {
		t.Fatal("Begin after the wait")
	}
	if s4.AnswerRun(first, ChoiceBoth, StepTask) || s4.Status().State != SelfConfirming || s4.Status().Target != "Ubuntu" {
		t.Fatalf("an old dialog answered a new update: %+v", s4.Status())
	}
	if s4.AnswerRun(0, "", "") {
		t.Fatal("id 0 answered")
	}
}

func TestSelfUpdateServerOutcomes(t *testing.T) {
	begin := func(app, latest string) *selfHarness {
		h := newSelfHarness(app)
		h.s.Begin(tgA, "2.39.0", latest)
		h.s.Answer(ChoiceBoth, StepUpdater)
		return h
	}
	// The Updater failed: the app is not touched.
	h := begin("2.39.0", "2.40.0")
	h.s.Settled(tgA.ID, "2.39.0", false)
	if st := h.s.Status(); st.State != SelfFailed || !strings.Contains(st.Message, "was not updated") || len(h.asked) != 0 {
		t.Fatalf("%+v", st)
	}
	// Homebrew without the release yet: the app waits.
	h = begin("2.39.0", "2.40.0")
	h.s.Settled(tgA.ID, "2.39.0", true)
	if st := h.s.Status(); st.State != SelfFailed || !strings.Contains(st.Message, "Homebrew") || len(h.asked) != 0 {
		t.Fatalf("%+v", st)
	}
	// The app is already as new as the server.
	h = begin("2.40.0", "2.40.0")
	h.s.Settled(tgA.ID, "2.40.0", true)
	if st := h.s.Status(); st.State != SelfDone || len(h.asked) != 0 {
		t.Fatalf("%+v", st)
	}
	// No version read.
	h = begin("2.39.0", "")
	h.s.Settled(tgA.ID, "", true)
	if st := h.s.Status(); st.State != SelfFailed || len(h.asked) != 0 {
		t.Fatalf("%+v", st)
	}
	// Latest unknown (a Termote too old to check): the app follows the
	// version the server runs now.
	h = begin("2.39.0", "")
	h.s.Settled(tgA.ID, "2.40.1", true)
	h.waitApply(t)
	if h.asked[0] != "2.40.1" {
		t.Fatalf("%v", h.asked)
	}
	// News while nothing waits is ignored.
	h.s.Settled(tgA.ID, "2.41.0", true)
	if len(h.asked) != 1 {
		t.Fatal("news after the server part moved it again")
	}
}

// Seen counts only a version other than the one the update started from;
// a failure counts only from the Updater's run.
func TestSelfUpdateSeen(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Seen(tgA.ID, "2.40.0") // nothing asked
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepTask)
	s.Seen(tgA.ID, "2.39.0")
	s.Seen(tgA.ID, "")
	s.Settled(tgA.ID, "", false)
	if st := s.Status(); st.State != SelfServer {
		t.Fatalf("%+v", st)
	}
	s.Seen(tgA.ID, "2.40.0")
	h.waitApply(t)
	if len(h.asked) != 1 {
		t.Fatalf("%v", h.asked)
	}
	// While the app's Updater runs the server's part, only its end counts.
	h = newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.39.0", "2.40.0")
	h.s.Answer(ChoiceBoth, StepUpdater)
	h.s.Seen(tgA.ID, "2.40.0")
	if st := h.s.Status(); st.State != SelfServer || len(h.asked) != 0 {
		t.Fatalf("the app moved before the Updater ended: %+v", st)
	}
}

// A version read once counts only when a second read versionHold later
// agrees: an update that rolls back changes it twice.
func TestSelfUpdateSeenOnce(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	var reads []string
	answer := "2.39.0"
	read := func(context.Context) (string, error) { reads = append(reads, answer); return answer, nil }
	s.SeenOnce(tgA.ID, "2.40.0", read) // nothing asked: nothing read
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepTask)
	h.fire = nil
	s.SeenOnce(tgA.ID, "2.39.0", read) // no change
	s.SeenOnce(tgB.ID, "2.40.0", read) // another target
	if h.fire != nil {
		t.Fatal("read again for no news")
	}
	// Rolled back between the two reads: nothing.
	s.SeenOnce(tgA.ID, "2.40.0", read)
	h.fire()
	if st := s.Status(); st.State != SelfServer || len(reads) != 1 {
		t.Fatalf("%+v %v", st, reads)
	}
	answer = "2.40.0"
	s.SeenOnce(tgA.ID, "2.40.0", read)
	h.fire()
	h.waitApply(t)
	if len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
	// The Updater's run: its own end decides.
	h = newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.39.0", "2.40.0")
	h.s.Answer(ChoiceBoth, StepUpdater)
	h.fire = nil
	h.s.SeenOnce(tgA.ID, "2.40.0", read)
	if h.fire != nil {
		t.Fatal("read during the Updater's run")
	}
	// Updated but not reached: the page offers to read again.
	h.s.Unreached(tgB.ID)
	h.s.Unreached(tgA.ID)
	st := h.s.Status()
	if st.State != SelfFailed || !st.Recheck || !strings.Contains(st.Message, "was updated") {
		t.Fatalf("%+v", st)
	}
	h.s.SeenOnce(tgA.ID, "2.40.0", read)
	h.fire()
	h.waitApply(t)
	if len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
}

func TestSelfUpdateTaskTimeoutAndRecheck(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepTask)
	if h.fire == nil {
		t.Fatal("no timer on the task's way")
	}
	if s.Recheck(tgA.ID) {
		t.Fatal("recheck before the wait ran out")
	}
	h.fire()
	st := s.Status()
	if st.State != SelfFailed || !st.Recheck || s.Busy() {
		t.Fatalf("%+v", st)
	}
	if s.Recheck(tgB.ID) || !s.Recheck(tgA.ID) {
		t.Fatal("Recheck")
	}
	// The server came up late: the app follows.
	s.Settled(tgA.ID, "2.40.0", true)
	h.waitApply(t)
	if len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
}

func TestSelfUpdateUseUpdaterAndTargetChange(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.39.0", "2.40.0")
	if s.UseUpdater(tgA.ID) {
		t.Fatal("UseUpdater before the answer")
	}
	s.Answer(ChoiceBoth, StepTask)
	if s.UseUpdater(tgB.ID) || !s.UseUpdater(tgA.ID) || s.UseUpdater(tgA.ID) {
		t.Fatal("UseUpdater")
	}
	if st := s.Status(); st.Step != StepUpdater {
		t.Fatalf("%+v", st)
	}
	s.TargetChanged(tgA.ID) // the same target: nothing
	if st := s.Status(); st.State != SelfServer {
		t.Fatalf("%+v", st)
	}
	s.TargetChanged(tgB.ID)
	if st := s.Status(); st.State != SelfFailed || !strings.Contains(st.Message, "target changed") {
		t.Fatalf("%+v", st)
	}
	s.Settled(tgA.ID, "2.40.0", true)
	if len(h.asked) != 0 {
		t.Fatal("the app moved after the target changed")
	}
	// A change while the dialog is open ends it.
	h2 := newSelfHarness("2.39.0")
	h2.s.Begin(tgA, "2.39.0", "")
	h2.s.TargetChanged(tgB.ID)
	if _, _, ok := h2.s.Answered(context.Background()); ok {
		t.Fatal("answered after the target changed")
	}
	// No Apply: told, never a panic.
	h3 := newSelfHarness("2.39.0")
	h3.s.Apply = nil
	h3.s.Begin(tgA, "2.40.0", "")
	h3.s.Answer(ChoiceApp, "")
	deadline := time.Now().Add(5 * time.Second)
	for h3.s.Status().State == SelfApp && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := h3.s.Status(); st.State != SelfFailed {
		t.Fatalf("%+v", st)
	}
}
