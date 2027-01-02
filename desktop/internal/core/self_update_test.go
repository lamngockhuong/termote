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
	both := SelfOptions{Both: true}
	app := func(to string, ahead bool) SelfOptions { return SelfOptions{AppOnly: true, AppTo: to, AppAhead: ahead} }
	bothApp := func(to string, ahead bool) SelfOptions { o := app(to, ahead); o.Both = true; return o }
	cases := []struct {
		name                         string
		app, server, install, latest string
		behind                       bool
		want                         SelfOptions
	}{
		// An installed release behind latest: the server and the app, or
		// the app alone past the server.
		{"release behind", "2.39.0", "2.39.0", "release", "2.41.0", true, bothApp("2.41.0", true)},
		{"homebrew behind", "2.39.0", "2.40.0", "homebrew", "2.41.0", true, bothApp("2.41.0", true)},
		{"container behind", "2.39.0", "2.40.0", "container", "2.41.0", true, bothApp("2.41.0", true)},
		{"no kept check", "2.39.0", "2.40.0", "", "", true, bothApp("2.40.0", false)},
		{"app on latest, server behind", "2.41.0", "2.40.0", "release", "2.41.0", true, both},
		// A server on latest: the app moves to it.
		{"server on latest", "2.39.0", "2.41.0", "release", "2.41.0", false, app("2.41.0", false)},
		// A checkout or an unknown install never offers the server's
		// update: the app moves alone to latest.
		{"checkout behind", "2.39.0", "2.40.0", "checkout", "2.41.0", true, app("2.41.0", true)},
		{"checkout not behind", "2.39.0", "2.41.0", "checkout", "2.41.0", false, app("2.41.0", false)},
		{"checkout, app on latest", "2.41.0", "2.40.0", "checkout", "2.41.0", true, SelfOptions{}},
		{"unknown install", "2.39.0", "2.40.0", "unknown", "2.41.0", true, app("2.41.0", true)},
		// latest unknown: the server's version, as before.
		{"latest unknown", "2.39.0", "2.40.0", "release", "", false, app("2.40.0", false)},
		{"latest unknown, rc", "2.41.0-rc.1", "2.41.0-rc.2", "release", "", false, app("2.41.0-rc.2", false)},
		{"latest unknown, app newer", "2.41.0", "2.40.0", "release", "", false, SelfOptions{}},
		// A server past latest (a pre-release): the newer of the two.
		{"server past latest", "2.41.0", "2.42.0-rc.1", "release", "2.41.0", false, app("2.42.0-rc.1", false)},
		// Never back, never to the same version.
		{"app on latest", "2.41.0", "2.41.0", "release", "2.41.0", false, SelfOptions{}},
		{"app past latest", "2.42.0", "2.41.0", "release", "2.41.0", false, SelfOptions{}},
		{"app past rc", "2.41.0", "2.41.0-rc.1", "release", "", false, SelfOptions{}},
		// latest before the first signed release.
		{"latest unsigned", "1.8.0", "1.9.0", "release", "1.9.0", false, SelfOptions{}},
		// A development build.
		{"dev app", DevVersion, "2.40.0", "release", "2.41.0", true, SelfOptions{}},
		{"dev app, no check", DevVersion, "2.40.0", "", "", false, SelfOptions{}},
		// A server whose version is not a release version: no server
		// update, the app alone to latest, past it.
		{"server no version", "2.39.0", "", "release", "2.41.0", true, app("2.41.0", true)},
		{"server dev", "2.39.0", "x", "checkout", "2.41.0", false, app("2.41.0", true)},
		{"server dev, latest unknown", "2.39.0", "x", "", "", true, SelfOptions{}},
	}
	for _, c := range cases {
		if got := SelfUpdatePlan(c.app, c.server, c.install, c.behind, c.latest); got != c.want {
			t.Errorf("%s: SelfUpdatePlan(%s, %s, %s, %v, %s) = %+v, want %+v", c.name, c.app, c.server, c.install, c.behind, c.latest, got, c.want)
		}
	}
	if (SelfOptions{}).Any() || !(SelfOptions{AppOnly: true}).Any() {
		t.Fatal("Any")
	}
	for install, want := range map[string]bool{"": true, "release": true, "homebrew": true, "container": true, "checkout": false, "unknown": false} {
		if ServerUpdates(install) != want {
			t.Errorf("ServerUpdates(%q) != %v", install, want)
		}
	}
}

// The check describes the server the app reaches only when it reports that
// server's version and, for a kind that updates itself, its command: the
// case of a release install whose service a checkout registered, whose
// update would refuse.
func TestServerInstall(t *testing.T) {
	release := ReleaseInfo{Current: "2.45.0", Latest: "2.46.0", Install: "release", UpdateAvailable: true, Command: "termote update"}
	brew := ReleaseInfo{Current: "2.45.0", Install: "homebrew", Command: "brew upgrade termote && termote restart"}
	noCommand := release
	noCommand.Command = ""
	for _, c := range []struct {
		name   string
		info   ReleaseInfo
		server string
		want   string
	}{
		{"same Termote", release, "2.45.0", "release"},
		{"homebrew", brew, "2.45.0", "homebrew"},
		{"another version", release, "2.46.0", "unknown"},
		{"brew, another version", brew, "2.46.0", "unknown"},
		{"service elsewhere", noCommand, "2.45.0", "unknown"},
		{"server version unknown", release, "", "release"},
		{"checkout", ReleaseInfo{Current: "2.46.0", Install: "checkout"}, "2.45.0", "checkout"},
		{"container", ReleaseInfo{Current: "2.46.0", Install: "container"}, "2.45.0", "container"},
		{"no check", ReleaseInfo{}, "2.45.0", ""},
	} {
		if got := ServerInstall(c.info, c.server); got != c.want {
			t.Errorf("%s: ServerInstall = %q, want %q", c.name, got, c.want)
		}
	}
	// What the app offers then: itself alone, never the server's update.
	if got := SelfUpdatePlan("2.45.0", "2.46.0", ServerInstall(release, "2.46.0"), true, "2.46.0"); got.Both || !got.AppOnly || got.AppTo != "2.46.0" {
		t.Errorf("plan: %+v", got)
	}
}

func TestSelfUpdateAppOnlyToLatest(t *testing.T) {
	// The app alone goes to latest, past its server, and replaces itself
	// without following the server.
	h := newSelfHarness("2.39.0")
	if !h.s.FollowsServer() {
		t.Fatal("no run follows the server")
	}
	h.s.Begin(tgA, "2.39.5", "2.41.0")
	if !h.s.FollowsServer() {
		t.Fatal("an asked run follows the server")
	}
	h.s.Answer(ChoiceApp, "")
	h.waitStage(t)
	if h.asked[0] != "2.41.0" || h.s.Status().To != "2.41.0" || h.s.FollowsServer() {
		t.Fatalf("%v %+v", h.asked, h.s.Status())
	}
	// latest unknown: the server's version.
	h2 := newSelfHarness("2.39.0")
	h2.s.Begin(tgA, "2.40.0", "")
	h2.s.Answer(ChoiceApp, "")
	h2.waitStage(t)
	if h2.asked[0] != "2.40.0" {
		t.Fatalf("%v", h2.asked)
	}
	// Both follows the server.
	h3 := newSelfHarness("2.39.0")
	h3.s.Begin(tgA, "2.39.0", "2.41.0")
	h3.s.Answer(ChoiceBoth, StepUpdater)
	if !h3.s.FollowsServer() {
		t.Fatal("both follows the server")
	}
}

// selfHarness is a SelfUpdater on a fake clock whose Stage records the
// versions asked for and answers with err, or with staged.
type selfHarness struct {
	s     *SelfUpdater
	clock *fakeClock
	mu    sync.Mutex
	asked []string
	err   error
	fire  func() // the pending timer's function
	done  chan struct{}
	// staged is what the next Stage gives; gate, when set, holds Stage
	// until it closes or its context ends; late, when set, holds a
	// cancelled Stage until it closes.
	staged   *fakeStaged
	gate     chan struct{}
	late     chan struct{}
	restarts int
}

// fakeStaged is a staged copy that records what was done with it.
type fakeStaged struct {
	mu                       sync.Mutex
	commits, quits, discards int
	commitErr, quitErr       error
	commitGate               chan struct{}
	// discarding, when set, is told that a Discard began, which then
	// waits for discardGate to close.
	discarding, discardGate chan struct{}
}

func (f *fakeStaged) Commit() (*Handoff, error) {
	if f.commitGate != nil {
		<-f.commitGate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits++
	return nil, f.commitErr
}

func (f *fakeStaged) CommitOnQuit() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quits++
	return f.quitErr
}

func (f *fakeStaged) Discard() {
	if f.discarding != nil {
		f.discarding <- struct{}{}
		<-f.discardGate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discards++
}

func (f *fakeStaged) counts() (commits, quits, discards int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.commits, f.quits, f.discards
}

func newSelfHarness(app string) *selfHarness {
	h := &selfHarness{clock: newFakeClock(), done: make(chan struct{}, 8)}
	h.s = NewSelfUpdater(app)
	h.s.now = h.clock.now
	h.s.after = func(d time.Duration, f func()) *time.Timer {
		h.fire = f
		return time.NewTimer(time.Hour)
	}
	h.staged = &fakeStaged{}
	h.s.OnRestart = func(*Handoff) { h.mu.Lock(); h.restarts++; h.mu.Unlock() }
	h.s.Stage = func(ctx context.Context, v string, step func(string), progress func(done, total int64)) (StagedApp, error) {
		step("Downloading")
		progress(10, 100)
		h.mu.Lock()
		h.asked = append(h.asked, v)
		err, staged, gate, late := h.err, h.staged, h.gate, h.late
		h.mu.Unlock()
		h.done <- struct{}{}
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				// A stage ending late may still hand its copy back.
				if late != nil {
					<-late
				}
				return staged, ctx.Err()
			}
		}
		if err != nil {
			return nil, err
		}
		return staged, nil
	}
	return h
}

func (h *selfHarness) waitStage(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stage never ran")
	}
	// Let the run record Stage's answer.
	deadline := time.Now().Add(5 * time.Second)
	for h.s.Status().State == SelfApp && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

var (
	tgA = Target{ID: "local", Label: "This computer"}
	tgB = Target{ID: "wsl:Ubuntu", Label: "Ubuntu"}
)

func TestSelfUpdateBoth(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	if !s.Begin(tgA, "2.39.0", "2.40.0") {
		t.Fatal("Begin refused")
	}
	if s.Begin(tgA, "2.39.0", "2.40.0") || !s.Busy() {
		t.Fatal("a second Begin was taken")
	}
	go func() { time.Sleep(10 * time.Millisecond); s.Answer(ChoiceBoth, StepUpdater) }()
	choice, step, ok := s.Answered(context.Background())
	if !ok || choice != ChoiceBoth || step != StepUpdater {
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
	h.waitStage(t)
	if st := s.Status(); st.State != SelfReady || st.To != "2.40.0" || st.Done != 10 || st.Total != 100 || len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%+v %v", st, h.asked)
	}
	// Ready: the server is free again, but no new update starts.
	if s.Busy() || s.Begin(tgA, "2.40.0", "") {
		t.Fatal("busy, or Begin while ready")
	}
}

func TestSelfUpdateAppOnly(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.40.0", "2.40.0")
	s.Answer(ChoiceApp, StepUpdater)
	if c, step, ok := s.Answered(context.Background()); !ok || c != ChoiceApp || step != StepNone {
		t.Fatalf("%q %q %v", c, step, ok)
	}
	h.waitStage(t)
	if h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
	// A failure is told, and ends the run.
	h2 := newSelfHarness("2.39.0")
	h2.err = errors.New("checksums.txt is not signed by the Termote release key")
	h2.s.Begin(tgA, "2.40.0", "")
	h2.s.Answer(ChoiceApp, "")
	h2.waitStage(t)
	if st := h2.s.Status(); st.State != SelfFailed || !strings.Contains(st.Message, "not signed") || h2.s.Busy() {
		t.Fatalf("%+v", st)
	}
	// A release without the app for this platform is no failure.
	h3 := newSelfHarness("2.39.0")
	h3.err = fmt.Errorf("%w: linux/arm64", ErrNoPackage)
	h3.s.Begin(tgA, "2.40.0", "")
	h3.s.Answer(ChoiceApp, "")
	h3.waitStage(t)
	if st := h3.s.Status(); st.State != SelfDone || !strings.Contains(st.Message, "no desktop app") {
		t.Fatalf("%+v", st)
	}
	// Another copy running is told how to find and close it, in the
	// page's words rather than the lock's.
	h4 := newSelfHarness("2.39.0")
	h4.err = ErrOtherCopies
	h4.s.Begin(tgA, "2.40.0", "")
	h4.s.Answer(ChoiceApp, "")
	h4.waitStage(t)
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
	if s2.Answer(ChoiceBoth, StepUpdater) || s2.Busy() || s2.Status().State != SelfIdle {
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
	if s4.AnswerRun(first, ChoiceBoth, StepUpdater) {
		t.Fatal("an expired dialog answered")
	}
	if !s4.Begin(tgB, "2.39.0", "") {
		t.Fatal("Begin after the wait")
	}
	if s4.AnswerRun(first, ChoiceBoth, StepUpdater) || s4.Status().State != SelfConfirming || s4.Status().Target != "Ubuntu" {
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
	h.waitStage(t)
	if h.asked[0] != "2.40.1" {
		t.Fatalf("%v", h.asked)
	}
	// News while nothing waits is ignored.
	h.s.Settled(tgA.ID, "2.41.0", true)
	if len(h.asked) != 1 {
		t.Fatal("news after the server part moved it again")
	}
}

// Seen counts only a version other than the one the update started from,
// and never while the Updater runs the server's part: its own end decides.
func TestSelfUpdateSeen(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Seen(tgA.ID, "2.40.0") // nothing asked
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepUpdater)
	s.Seen(tgA.ID, "2.40.0")
	if st := s.Status(); st.State != SelfServer || len(h.asked) != 0 {
		t.Fatalf("the app moved before the Updater ended: %+v", st)
	}
	// Updated but not reached: a later read of a new version counts.
	s.Unreached(tgA.ID)
	s.Seen(tgA.ID, "2.39.0")
	s.Seen(tgA.ID, "")
	if st := s.Status(); st.State != SelfFailed || !st.Recheck {
		t.Fatalf("%+v", st)
	}
	s.Seen(tgA.ID, "2.40.0")
	h.waitStage(t)
	if len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
}

// A version read once counts only when a second read versionHold later
// agrees (an update that rolls back changes it twice), and only once the
// page offers to read it again.
func TestSelfUpdateSeenOnce(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	var reads []string
	answer := "2.39.0"
	read := func(context.Context) (string, error) { reads = append(reads, answer); return answer, nil }
	s.SeenOnce(tgA.ID, "2.40.0", read) // nothing asked: nothing read
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepUpdater)
	h.fire = nil
	s.SeenOnce(tgA.ID, "2.40.0", read)
	if h.fire != nil {
		t.Fatal("read during the Updater's run")
	}
	// Updated but not reached: the page offers to read again.
	s.Unreached(tgB.ID)
	s.Unreached(tgA.ID)
	st := s.Status()
	if st.State != SelfFailed || !st.Recheck || !strings.Contains(st.Message, "was updated") || s.Busy() {
		t.Fatalf("%+v", st)
	}
	if s.Recheck(tgB.ID) || !s.Recheck(tgA.ID) {
		t.Fatal("Recheck")
	}
	s.SeenOnce(tgA.ID, "2.39.0", read) // no change
	s.SeenOnce(tgB.ID, "2.40.0", read) // another target
	if h.fire != nil {
		t.Fatal("read again for no news")
	}
	// Rolled back between the two reads: nothing.
	s.SeenOnce(tgA.ID, "2.40.0", read)
	h.fire()
	if st := s.Status(); st.State != SelfFailed || len(reads) != 1 {
		t.Fatalf("%+v %v", st, reads)
	}
	answer = "2.40.0"
	s.SeenOnce(tgA.ID, "2.40.0", read)
	h.fire()
	h.waitStage(t)
	if len(h.asked) != 1 || h.asked[0] != "2.40.0" {
		t.Fatalf("%v", h.asked)
	}
}

func TestSelfUpdateTargetChange(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	s.Begin(tgA, "2.39.0", "2.40.0")
	s.Answer(ChoiceBoth, StepUpdater)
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
	// No Stage: told, never a panic.
	h3 := newSelfHarness("2.39.0")
	h3.s.Stage = nil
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

// The app's part waits ready until the user restarts; the restart commits
// and has the app quit.
func TestSelfUpdateReadyRestart(t *testing.T) {
	h := newSelfHarness("2.39.0")
	s := h.s
	if s.Restart() != ErrUpdateNotReady || s.CancelApp() || s.Reveal() || s.RestartKey() != "" {
		t.Fatal("acted with no update")
	}
	s.Begin(tgA, "2.40.0", "")
	s.Answer(ChoiceApp, "")
	h.waitStage(t)
	if st := s.Status(); st.State != SelfReady {
		t.Fatalf("%+v", st)
	}
	// Hidden: still ready, still installs; a new update's request shows it.
	if !s.CancelApp() || !s.Status().Hidden {
		t.Fatal("not hidden")
	}
	s.Clear()
	if s.Status().State != SelfReady {
		t.Fatal("Clear dropped the ready update")
	}
	h.clock.add(updateGap)
	if s.Begin(tgA, "2.40.0", "") || !s.Reveal() || s.Status().Hidden {
		t.Fatal("Begin while ready, or not revealed")
	}
	key := s.RestartKey()
	if len(key) != 32 || s.RestartWith(strings.Repeat("0", 32)) != ErrUpdateNotReady || s.RestartKey() != key {
		t.Fatal("restart key")
	}
	// Declined (unsaved changes): still ready, nothing swapped; not asked
	// with another run's key.
	asked := 0
	s.AllowRestart = func() bool { asked++; return asked > 1 }
	if s.RestartWith(strings.Repeat("0", 32)) != ErrUpdateNotReady || asked != 0 || s.Restart() != ErrRestartDeclined || s.Status().State != SelfReady || s.RestartKey() != key {
		t.Fatal("declined restart")
	}
	if c, _, _ := h.staged.counts(); c != 0 || h.restarts != 0 {
		t.Fatal("a declined restart swapped the version in")
	}
	if s.Restart() != nil || s.Restart() != ErrUpdateNotReady || s.RestartWith(key) != ErrUpdateNotReady {
		t.Fatal("Restart")
	}
	if c, q, d := h.staged.counts(); c != 1 || q != 0 || d != 0 || h.restarts != 1 {
		t.Fatalf("%d %d %d %d", c, q, d, h.restarts)
	}
	if st := s.Status(); st.State != SelfRestarting || s.CancelApp() || !s.Busy() {
		t.Fatalf("%+v", st)
	}
	// A commit another copy refused swapped nothing: ready again, with the
	// reason and a new key, the staged copy kept; it restarts once alone.
	h2 := newSelfHarness("2.39.0")
	h2.staged.commitErr = ErrOtherCopies
	h2.s.Begin(tgA, "2.40.0", "")
	h2.s.Answer(ChoiceApp, "")
	h2.waitStage(t)
	h2.s.CancelApp() // hidden: a refused restart shows it again
	key = h2.s.RestartKey()
	if err := h2.s.Restart(); !errors.Is(err, ErrOtherCopies) {
		t.Fatal(err)
	}
	if st := h2.s.Status(); st.State != SelfReady || st.Hidden || st.Message != NativeText("en", "self.msg.restartOthers") || h2.restarts != 0 {
		t.Fatalf("%+v", st)
	}
	if k := h2.s.RestartKey(); len(k) != 32 || k == key || h2.s.RestartWith(key) != ErrUpdateNotReady {
		t.Fatal("restart key not renewed")
	}
	if _, _, d := h2.staged.counts(); d != 0 {
		t.Fatal("discarded")
	}
	h2.s.Clear()
	if h2.s.Status().State != SelfReady {
		t.Fatal("Clear dropped the ready update")
	}
	h2.staged.mu.Lock()
	h2.staged.commitErr = nil
	h2.staged.mu.Unlock()
	if err := h2.s.Restart(); err != nil {
		t.Fatal(err)
	}
	if c, _, d := h2.staged.counts(); c != 2 || d != 0 || h2.restarts != 1 || h2.s.Status().Message != "" {
		t.Fatalf("%d %d %d %+v", c, d, h2.restarts, h2.s.Status())
	}
	// Any other commit failure discards and fails the run.
	h3 := newSelfHarness("2.39.0")
	h3.staged.commitErr = errors.New("cannot rename")
	h3.s.Begin(tgA, "2.40.0", "")
	h3.s.Answer(ChoiceApp, "")
	h3.waitStage(t)
	if err := h3.s.Restart(); err == nil || errors.Is(err, ErrUpdateNotReady) {
		t.Fatal(err)
	}
	if st := h3.s.Status(); st.State != SelfFailed || h3.restarts != 0 {
		t.Fatalf("%+v", st)
	}
	if _, _, d := h3.staged.counts(); d != 1 {
		t.Fatal("not discarded")
	}
	h3.s.Clear()
	if h3.s.Status().State != SelfIdle {
		t.Fatal("a failed restart kept")
	}
}

// Cancelling the download waits for the stage to return, and drops a copy
// it hands back late.
func TestSelfUpdateCancelDownload(t *testing.T) {
	h := newSelfHarness("2.39.0")
	h.gate, h.late = make(chan struct{}), make(chan struct{})
	h.staged.discarding, h.staged.discardGate = make(chan struct{}), make(chan struct{})
	s := h.s
	s.Begin(tgA, "2.40.0", "")
	s.Answer(ChoiceApp, "")
	<-h.done
	// The app alone downloading holds nothing of the server.
	if s.Busy() {
		t.Fatal("busy while the app alone downloads")
	}
	if !s.CancelApp() || s.Status().State != SelfCancelling || s.CancelApp() || s.Restart() == nil {
		t.Fatalf("%+v", s.Status())
	}
	h.clock.add(updateGap)
	if s.Begin(tgA, "2.40.0", "") {
		t.Fatal("Begin while cancelling")
	}
	// The stage returned: still cancelling until its copy is dropped.
	close(h.late)
	select {
	case <-h.staged.discarding:
	case <-time.After(5 * time.Second):
		t.Fatal("the late copy was kept")
	}
	if s.Status().State != SelfCancelling || s.Begin(tgA, "2.40.0", "") {
		t.Fatalf("over before its copy was dropped: %+v", s.Status())
	}
	close(h.staged.discardGate)
	deadline := time.Now().Add(5 * time.Second)
	for s.Status().State == SelfCancelling && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := s.Status(); st.State != SelfIdle {
		t.Fatalf("%+v", st)
	}
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("the late copy was kept")
	}
	if !s.Begin(tgA, "2.40.0", "") {
		t.Fatal("Begin after the cancel")
	}
}

// What a quit does in each state.
func TestSelfUpdateQuitInstall(t *testing.T) {
	ready := func() *selfHarness {
		h := newSelfHarness("2.39.0")
		h.s.Begin(tgA, "2.40.0", "")
		h.s.Answer(ChoiceApp, "")
		h.waitStage(t)
		return h
	}
	if newSelfHarness("2.39.0").s.QuitInstall(false) {
		t.Fatal("installed nothing")
	}
	// Ready, even hidden: installed on quit.
	h := ready()
	h.s.CancelApp()
	if !h.s.QuitInstall(false) {
		t.Fatal("not installed")
	}
	if c, q, d := h.staged.counts(); c != 0 || q != 1 || d != 0 {
		t.Fatalf("%d %d %d", c, q, d)
	}
	if h.s.Restart() == nil || h.s.QuitInstall(false) {
		t.Fatal("installed twice")
	}
	// The session ends: discarded.
	h = ready()
	if h.s.QuitInstall(true) {
		t.Fatal("installed at session end")
	}
	if _, q, d := h.staged.counts(); q != 0 || d != 1 {
		t.Fatal("not discarded")
	}
	// The install fails: discarded.
	h = ready()
	h.staged.quitErr = errors.New("in use")
	if h.s.QuitInstall(false) {
		t.Fatal("installed")
	}
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("not discarded")
	}
	// Downloading: cancelled, the stage's copy dropped before the quit
	// goes on.
	h = newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	h.s.Begin(tgA, "2.40.0", "")
	h.s.Answer(ChoiceApp, "")
	<-h.done
	if h.s.QuitInstall(false) {
		t.Fatal("installed a download")
	}
	if _, q, d := h.staged.counts(); q != 0 || d != 1 {
		t.Fatalf("%d %d", q, d)
	}
	// Restarting: the quit waits for the commit, and installs nothing more.
	h = ready()
	h.staged.commitGate = make(chan struct{})
	go h.s.Restart()
	deadline := time.Now().Add(5 * time.Second)
	for h.s.Status().State != SelfRestarting && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	quit := make(chan bool)
	go func() { quit <- h.s.QuitInstall(false) }()
	select {
	case <-quit:
		t.Fatal("the quit did not wait for the commit")
	case <-time.After(50 * time.Millisecond):
	}
	close(h.staged.commitGate)
	if <-quit {
		t.Fatal("installed during a restart")
	}
	// The restart's handoff is there once the quit goes on.
	h.mu.Lock()
	restarted := h.restarts
	h.mu.Unlock()
	if restarted != 1 {
		t.Fatal("the quit went on before the restart's handoff")
	}
	if c, q, _ := h.staged.counts(); c != 1 || q != 0 {
		t.Fatalf("%d %d", c, q)
	}
	// A restart another copy refuses while the quit waits: installed on
	// that quit.
	h = ready()
	h.staged.commitGate = make(chan struct{})
	h.staged.commitErr = ErrOtherCopies
	go h.s.Restart()
	deadline = time.Now().Add(5 * time.Second)
	for h.s.Status().State != SelfRestarting && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	go func() { quit <- h.s.QuitInstall(false) }()
	time.Sleep(20 * time.Millisecond)
	close(h.staged.commitGate)
	if !<-quit {
		t.Fatal("not installed after a refused restart")
	}
	if c, q, d := h.staged.counts(); c != 1 || q != 1 || d != 0 {
		t.Fatalf("%d %d %d", c, q, d)
	}
}

// waitIdle waits until no run is left (a cancel or a quiet failure ended).
func (h *selfHarness) waitIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.s.Status().State != SelfIdle && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := h.s.Status(); st.State != SelfIdle {
		t.Fatalf("not idle: %+v", st)
	}
}

// The app's part started on its own stages with no dialog and waits ready;
// the server stays free meanwhile.
func TestSelfUpdateAuto(t *testing.T) {
	h := newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	s := h.s
	if !s.BeginAuto(tgA, "2.39.0", "2.40.0") {
		t.Fatal("BeginAuto refused")
	}
	<-h.done
	if st := s.Status(); st.State != SelfApp || !st.Auto || st.To != "2.40.0" || st.Choice != ChoiceApp {
		t.Fatalf("%+v", st)
	}
	if s.Busy() || s.Asking() != 0 || s.FollowsServer() {
		t.Fatal("an automatic download holds the server, asks, or follows the server")
	}
	if v, ok := s.StagedOrStaging(); !ok || v != "2.40.0" {
		t.Fatalf("%q %v", v, ok)
	}
	if s.BeginAuto(tgA, "2.39.0", "2.40.0") || s.Begin(tgA, "2.39.0", "2.40.0") {
		t.Fatal("a second run began during the download")
	}
	if _, _, ok := s.Answered(context.Background()); !ok {
		t.Fatal("Answered of an automatic run")
	}
	close(h.gate)
	deadline := time.Now().Add(5 * time.Second)
	for s.Status().State == SelfApp && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := s.Status(); st.State != SelfReady || !st.Auto || s.Busy() || s.RestartKey() == "" {
		t.Fatalf("%+v", st)
	}
	if v, ok := s.StagedOrStaging(); !ok || v != "2.40.0" {
		t.Fatalf("%q %v", v, ok)
	}
	// Not dismissed: installed on quit, as a ready manual update.
	if !s.QuitInstall(false) {
		t.Fatal("not installed on quit")
	}
	if _, q, d := h.staged.counts(); q != 1 || d != 0 {
		t.Fatalf("%d %d", q, d)
	}
}

func TestSelfUpdateAutoRefused(t *testing.T) {
	cases := []struct {
		name, app, version, skipped string
	}{
		{"same version", "2.40.0", "2.40.0", ""},
		{"older", "2.41.0", "2.40.0", ""},
		{"dev app", DevVersion, "2.40.0", ""},
		{"not a release", "2.39.0", "x", ""},
		{"unsigned", "1.8.0", "1.9.0", ""},
		{"skipped", "2.39.0", "2.40.0", "2.40.0"},
		{"pre-release for a stable app", "2.39.0", "2.40.0-rc.1", ""},
	}
	for _, c := range cases {
		h := newSelfHarness(c.app)
		skipped := c.skipped
		h.s.Skipped = func() string { return skipped }
		if h.s.BeginAuto(tgA, "2.39.0", c.version) {
			t.Errorf("%s: taken", c.name)
		}
	}
	// A newer one than the skipped is taken.
	h := newSelfHarness("2.39.0")
	h.s.Skipped = func() string { return "2.40.0" }
	if !h.s.BeginAuto(tgA, "2.39.0", "2.41.0") {
		t.Fatal("a version past the skipped one refused")
	}
	h.waitStage(t)
	// While a dialog is asked, and while the server's part runs.
	h = newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.39.0", "2.40.0")
	if h.s.BeginAuto(tgA, "2.39.0", "2.40.0") {
		t.Fatal("taken while asked")
	}
	h.s.Answer(ChoiceBoth, StepUpdater)
	if h.s.BeginAuto(tgA, "2.39.0", "2.40.0") || !h.s.Busy() {
		t.Fatal("taken while the server's part runs")
	}
	// While a manual update waits ready.
	h = newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.40.0", "")
	h.s.Answer(ChoiceApp, "")
	h.waitStage(t)
	if h.s.BeginAuto(tgA, "2.40.0", "2.41.0") {
		t.Fatal("taken while staged")
	}
}

// A failure on its own is quiet and not tried again for that version in
// this launch.
func TestSelfUpdateAutoFailure(t *testing.T) {
	for _, err := range []error{errors.New("checksums.txt is not signed"), fmt.Errorf("%w: linux/arm64", ErrNoPackage), ErrOtherCopies} {
		h := newSelfHarness("2.39.0")
		h.err = err
		// A copy handed back with the error is dropped.
		if !h.s.BeginAuto(tgA, "2.39.0", "2.40.0") {
			t.Fatal("refused")
		}
		h.waitStage(t)
		h.waitIdle(t)
		if h.s.BeginAuto(tgA, "2.39.0", "2.40.0") {
			t.Fatalf("%v: tried again", err)
		}
		h.err = nil
		if !h.s.BeginAuto(tgA, "2.39.0", "2.41.0") {
			t.Fatalf("%v: a newer one refused", err)
		}
		h.waitStage(t)
	}
	// A copy the stage hands back with its error is discarded.
	h := newSelfHarness("2.39.0")
	h.s.Stage = func(context.Context, string, func(string), func(int64, int64)) (StagedApp, error) {
		h.done <- struct{}{}
		return h.staged, errors.New("late")
	}
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	h.waitStage(t)
	h.waitIdle(t)
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("kept")
	}
}

// ✕ during the automatic download skips that version; on a ready one it
// dismisses it until the next launch: the quit discards it.
func TestSelfUpdateAutoCancel(t *testing.T) {
	h := newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	var skipped []string
	h.s.OnSkip = func(v string) { skipped = append(skipped, v) }
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	<-h.done
	if !h.s.CancelApp() {
		t.Fatal("not cancelled")
	}
	h.waitIdle(t)
	if len(skipped) != 1 || skipped[0] != "2.40.0" {
		t.Fatalf("%v", skipped)
	}
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("the stage was kept")
	}
	// Ready: dismissed, never skipped, discarded on quit.
	h = newSelfHarness("2.39.0")
	skipped = nil
	h.s.OnSkip = func(v string) { skipped = append(skipped, v) }
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	h.waitStage(t)
	if !h.s.CancelApp() || !h.s.Status().Hidden || len(skipped) != 0 {
		t.Fatalf("%+v %v", h.s.Status(), skipped)
	}
	if h.s.QuitInstall(false) {
		t.Fatal("a dismissed update installed on quit")
	}
	if _, q, d := h.staged.counts(); q != 0 || d != 1 {
		t.Fatalf("%d %d", q, d)
	}
	// Shown again (the page's update): installs on quit again.
	h = newSelfHarness("2.39.0")
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	h.waitStage(t)
	h.s.CancelApp()
	if !h.s.Reveal() || !h.s.QuitInstall(false) {
		t.Fatal("a revealed update did not install on quit")
	}
	// A manual run's ✕ still only hides, and installs on quit.
	h = newSelfHarness("2.39.0")
	called := false
	h.s.OnSkip = func(string) { called = true }
	h.s.Begin(tgA, "2.40.0", "")
	h.s.Answer(ChoiceApp, "")
	h.waitStage(t)
	h.s.CancelApp()
	if called || !h.s.QuitInstall(false) {
		t.Fatal("a manual ✕")
	}
	// A manual download's ✕ skips nothing.
	h = newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	h.s.OnSkip = func(string) { called = true }
	h.s.Begin(tgA, "2.40.0", "")
	h.s.Answer(ChoiceApp, "")
	<-h.done
	h.s.CancelApp()
	h.waitIdle(t)
	if called {
		t.Fatal("a manual download skipped")
	}
}

// The server updated beside the stage: an equal or older version keeps it, a
// newer one drops it.
func TestSelfUpdateServerSettledBeside(t *testing.T) {
	h := newSelfHarness("2.39.0")
	if h.s.ServerSettledBeside("2.41.0") {
		t.Fatal("no stage")
	}
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	h.waitStage(t)
	for _, v := range []string{"2.40.0", "2.39.5", "x"} {
		if h.s.ServerSettledBeside(v) {
			t.Fatalf("%s dropped the stage", v)
		}
	}
	if !h.s.ServerSettledBeside("2.41.0") {
		t.Fatal("kept an older stage")
	}
	if st := h.s.Status(); st.State != SelfIdle {
		t.Fatalf("%+v", st)
	}
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("not discarded")
	}
	if !h.s.BeginAuto(tgA, "2.41.0", "2.41.0") {
		t.Fatal("the newer one refused")
	}
	h.waitStage(t)
	// Downloading: cancelled and waited for, not skipped.
	h = newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	called := false
	h.s.OnSkip = func(string) { called = true }
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	<-h.done
	if !h.s.ServerSettledBeside("2.41.0") || called {
		t.Fatal("not dropped, or skipped")
	}
	if st := h.s.Status(); st.State != SelfIdle {
		t.Fatalf("%+v", st)
	}
	// A run that follows its server is no stage beside it.
	h = newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.39.0", "2.40.0")
	h.s.Answer(ChoiceBoth, StepUpdater)
	h.s.Settled(tgA.ID, "2.40.0", true)
	h.waitStage(t)
	if _, ok := h.s.StagedOrStaging(); ok || h.s.ServerSettledBeside("2.41.0") {
		t.Fatal("both is beside")
	}
}

func TestAutoStageVersion(t *testing.T) {
	release := ReleaseInfo{Current: "2.40.0", Latest: "2.41.0", Install: "release", UpdateAvailable: true, Command: "termote update"}
	onLatest := ReleaseInfo{Current: "2.41.0", Latest: "2.41.0", Install: "release", Command: "termote update"}
	cases := []struct {
		name                    string
		app, server             string
		info                    ReleaseInfo
		on, supported, packaged bool
		want                    string
	}{
		{"server behind", "2.39.0", "2.40.0", release, true, true, false, "2.41.0"},
		{"server on latest", "2.39.0", "2.41.0", onLatest, true, true, false, "2.41.0"},
		{"app on latest", "2.41.0", "2.41.0", onLatest, true, true, false, ""},
		{"setting off", "2.39.0", "2.40.0", release, false, true, false, ""},
		{"cannot update itself", "2.39.0", "2.40.0", release, true, false, false, ""},
		{"packaged", "2.39.0", "2.40.0", release, true, true, true, ""},
		{"check failed", "2.39.0", "2.40.0", ReleaseInfo{Failed: true}, true, true, false, ""},
		{"dev app", DevVersion, "2.40.0", release, true, true, false, ""},
		// A Termote without the check: the server's version.
		{"too old", "2.39.0", "2.40.0", ReleaseInfo{TooOld: true}, true, true, false, "2.40.0"},
		// A stable app takes only a stable release on its own: a pre-release
		// the check or the server names is left to the dialog, and a stable
		// one past the app is still taken.
		{"latest pre-release", "2.39.0", "2.39.0", ReleaseInfo{Current: "2.39.0", Latest: "2.40.0-rc.1", Install: "release", UpdateAvailable: true, Command: "termote update"}, true, true, false, ""},
		{"server on a pre-release", "2.39.0", "2.42.0-rc.1", ReleaseInfo{Current: "2.42.0-rc.1", Latest: "2.41.0", Install: "release", Command: "termote update"}, true, true, false, "2.41.0"},
		{"server pre-release only", "2.41.0", "2.42.0-rc.1", ReleaseInfo{Current: "2.42.0-rc.1", Latest: "2.41.0", Install: "release", Command: "termote update"}, true, true, false, ""},
		// An app on a pre-release follows pre-releases on its own.
		{"pre-release app", "2.42.0-rc.1", "2.42.0-rc.2", ReleaseInfo{Current: "2.42.0-rc.2", Latest: "2.41.0", Install: "release", Command: "termote update"}, true, true, false, "2.42.0-rc.2"},
		{"pre-release app to stable", "2.42.0-rc.1", "2.42.0", onLatest, true, true, false, "2.42.0"},
	}
	for _, c := range cases {
		if got := AutoStageVersion(c.app, c.server, c.info, c.on, c.supported, c.packaged); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Turning the setting off cancels a download on its own, without skipping
// it; a ready copy and a manual download stay.
func TestSelfUpdateStopAuto(t *testing.T) {
	h := newSelfHarness("2.39.0")
	if h.s.StopAuto() {
		t.Fatal("stopped nothing")
	}
	h.gate = make(chan struct{})
	called := false
	h.s.OnSkip = func(string) { called = true }
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	<-h.done
	if !h.s.StopAuto() || h.s.StopAuto() {
		t.Fatal("StopAuto")
	}
	h.waitIdle(t)
	if called {
		t.Fatal("skipped")
	}
	if _, _, d := h.staged.counts(); d != 1 {
		t.Fatal("kept")
	}
	h = newSelfHarness("2.39.0")
	h.s.BeginAuto(tgA, "2.39.0", "2.40.0")
	h.waitStage(t)
	if h.s.StopAuto() || h.s.Status().State != SelfReady {
		t.Fatal("a ready copy stopped")
	}
	h = newSelfHarness("2.39.0")
	h.gate = make(chan struct{})
	h.s.Begin(tgA, "2.40.0", "")
	h.s.Answer(ChoiceApp, "")
	<-h.done
	if h.s.StopAuto() {
		t.Fatal("a manual download stopped")
	}
	close(h.gate)
}

// The dialog still takes a pre-release for a stable app; on its own, a
// pre-release app takes one.
func TestSelfUpdatePreRelease(t *testing.T) {
	h := newSelfHarness("2.39.0")
	h.s.Begin(tgA, "2.40.0-rc.1", "")
	h.s.Answer(ChoiceApp, "")
	h.waitStage(t)
	if h.asked[0] != "2.40.0-rc.1" || h.s.Status().State != SelfReady {
		t.Fatalf("%v %+v", h.asked, h.s.Status())
	}
	h = newSelfHarness("2.40.0-rc.1")
	if !h.s.BeginAuto(tgA, "2.40.0-rc.1", "2.40.0-rc.2") {
		t.Fatal("a pre-release app refused the next pre-release")
	}
	h.waitStage(t)
}
