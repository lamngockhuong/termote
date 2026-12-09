package core

import (
	"context"
	"errors"
	"sync"
	"time"
)

// The app's update of itself goes with its target's server: one native
// dialog (main.go) offers to update the server and then the app, or the
// app alone to the newest release, whatever version the server runs. The
// server goes first, by the PWA's task (a new tab) or the app's Updater;
// the app then moves to the version that server runs, never back. On its
// own the app moves to the newest release the server's check reports (or
// the server's version, when newer or the check is unknown): the PWA's
// apiVersion check catches a server the app no longer speaks to. One such
// update runs per process: the app's binary is shared by every target. Its
// state lives in memory only: an app quit halfway asks again from the
// start next time.

const (
	// serverWait bounds the wait for the server's new version on the
	// task's way, which tells the app nothing when it fails.
	serverWait = 15 * time.Minute
	// DevVersion is the app's version when no release build set it.
	DevVersion = "dev"
)

// The dialog's choices and the ways the server's part runs.
const (
	ChoiceBoth   = "both"
	ChoiceApp    = "app"
	ChoiceServer = "server"

	StepTask    = "task"
	StepUpdater = "updater"
	StepNone    = "none"
)

// SelfOptions is what the dialog may offer.
type SelfOptions struct {
	// Both: the server is behind (or could not tell) and updates itself,
	// so it is updated first and the app follows to the version it then
	// runs.
	Both bool
	// AppOnly: the app moves alone to AppTo, the newest release.
	AppOnly bool
	AppTo   string
	// AppAhead: AppTo is past the server's version (or that version is
	// not known): the server stays behind the app.
	AppAhead bool
}

// Any reports a choice to offer.
func (o SelfOptions) Any() bool { return o.Both || o.AppOnly }

// ServerUpdates reports whether an install of kind (the server's check's
// Install, "" when there is no check) updates itself: `termote update`
// refuses a checkout and an unknown install.
func ServerUpdates(install string) bool {
	return install != "checkout" && install != "unknown"
}

// SelfUpdatePlan is what the dialog offers for the app at version app and
// its target's server at version server, an install of kind install;
// serverBehind: the target's check said a newer release exists, or could
// not tell; latest: the newest release that check reports, "" when
// unknown. A development build gets nothing.
func SelfUpdatePlan(app, server, install string, serverBehind bool, latest string) SelfOptions {
	if !releaseVersionRe.MatchString(app) {
		return SelfOptions{}
	}
	var o SelfOptions
	o.Both = serverBehind && ServerUpdates(install) && releaseVersionRe.MatchString(server)
	if to := appTarget(app, server, latest); to != "" {
		o.AppOnly, o.AppTo = true, to
		o.AppAhead = !releaseVersionRe.MatchString(server) || compareVersions(to, server) > 0
	}
	return o
}

// appTarget is the version the app moves to on its own: the newer of
// latest and the server's version, when it is newer than the app and
// signed; "" for none.
func appTarget(app, server, latest string) string {
	to := ""
	for _, v := range []string{latest, server} {
		if releaseVersionRe.MatchString(v) && (to == "" || compareVersions(v, to) > 0) {
			to = v
		}
	}
	if to == "" || !releaseVersionRe.MatchString(app) || compareVersions(to, app) <= 0 || compareVersions(to, signedUpdateVersion) < 0 {
		return ""
	}
	return to
}

// SelfState is where the update of the app is.
type SelfState string

const (
	SelfIdle       SelfState = ""
	SelfConfirming SelfState = "confirming"
	SelfServer     SelfState = "server"
	SelfApp        SelfState = "app"
	SelfRestarting SelfState = "restarting"
	SelfDone       SelfState = "done"
	SelfFailed     SelfState = "failed"
)

// SelfStatus is what the progress page shows.
type SelfStatus struct {
	State  SelfState
	Target string // the target's label
	Choice string
	Step   string // how the server's part runs
	From   string // the server's version before
	To     string // the app's new version, once known
	App    string // the app's version
	// Doing is the app's current step (downloading, checking...).
	Doing   string
	Message string
	// Recheck: the server's new version did not come in time; the page
	// offers to read it again.
	Recheck bool
}

// ErrNoPackage reports a release without the desktop app for this
// platform: the server was updated, the app stays.
var ErrNoPackage = errors.New("no desktop app in the release")

// SelfUpdater runs the update of the app.
type SelfUpdater struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang func() string
	// AppVersion is the running app's.
	AppVersion string
	// Apply updates the app to version, telling each step; nil once the new
	// app was started and the caller quits for it.
	Apply func(ctx context.Context, version string, step func(string)) error
	// OnApp runs as the app's part starts (the window shows the page).
	OnApp func()
	now   func() time.Time
	after func(d time.Duration, f func()) *time.Timer

	mu        sync.Mutex
	run       *selfRun
	lastBegin time.Time
	seq       uint64
}

type selfRun struct {
	id       uint64
	state    SelfState
	targetID string
	label    string
	from     string
	latest   string
	choice   string
	step     string
	to       string
	doing    string
	message  string
	recheck  bool
	started  time.Time
	answered chan struct{}
	timer    *time.Timer
}

// NewSelfUpdater returns the updater of the app at version app.
func NewSelfUpdater(app string) *SelfUpdater {
	return &SelfUpdater{AppVersion: app, now: time.Now, after: time.AfterFunc}
}

// Begin marks an update of the app with target t's server (at version
// from; latest the newest release, "" when unknown) as waiting for the
// user's answer. It refuses while one is asked or running, and within
// updateGap of the last Begin.
func (s *SelfUpdater) Begin(t Target, from, latest string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.active(now) {
		return false
	}
	if !s.lastBegin.IsZero() && now.Sub(s.lastBegin) < updateGap {
		return false
	}
	s.lastBegin = now
	s.seq++
	s.run = &selfRun{id: s.seq, state: SelfConfirming, targetID: t.ID, label: t.Label, from: from, latest: latest, started: now, answered: make(chan struct{})}
	return true
}

// active reports a run asked (within updateAskWait) or going on; s.mu held.
func (s *SelfUpdater) active(now time.Time) bool {
	r := s.run
	if r == nil {
		return false
	}
	switch r.state {
	case SelfConfirming:
		return now.Sub(r.started) < updateAskWait
	case SelfServer, SelfApp, SelfRestarting:
		return true
	}
	return false
}

// Clear drops an update that ended, so its page shows no more.
func (s *SelfUpdater) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active(s.now()) {
		s.run = nil
	}
}

// Busy reports an update of the app asked or going on.
func (s *SelfUpdater) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active(s.now())
}

// FollowsServer reports whether the app's part, about to replace the
// app, follows the version its server runs: false only for the app alone,
// which may go past the server.
func (s *SelfUpdater) FollowsServer() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run == nil || s.run.choice != ChoiceApp
}

// Asking is the id of the update Begin just started, for its dialog's
// answer (AnswerRun); 0 for none.
func (s *SelfUpdater) Asking() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil || s.run.state != SelfConfirming {
		return 0
	}
	return s.run.id
}

// Answer answers the update being asked; see AnswerRun.
func (s *SelfUpdater) Answer(choice, step string) bool {
	return s.AnswerRun(s.Asking(), choice, step)
}

// AnswerRun takes the user's choice ("" for Cancel) for update id, and how
// the server's part runs: false, and nothing done, when that update is no
// longer asked (its request gave up and dropped it, or another replaced
// it), so a late click of an old dialog changes nothing. A choice of the
// app alone starts the app's part at once, to the version SelfUpdatePlan
// offered (the newest release, or the server's version).
func (s *SelfUpdater) AnswerRun(id uint64, choice, step string) bool {
	s.mu.Lock()
	r := s.run
	if r == nil || id == 0 || r.id != id || r.state != SelfConfirming || !s.active(s.now()) {
		s.mu.Unlock()
		return false
	}
	close(r.answered)
	switch choice {
	case ChoiceApp:
		to := appTarget(s.AppVersion, r.from, r.latest)
		if to == "" {
			to = r.from
		}
		r.choice, r.step = ChoiceApp, StepNone
		s.beginApp(r, to)
		s.mu.Unlock()
		s.runApp(r, to)
		return true
	case ChoiceBoth:
		r.choice, r.step, r.state, r.started = ChoiceBoth, step, SelfServer, s.now()
		if step == StepTask {
			s.waitServer(r)
		}
	default:
		s.run = nil
	}
	s.mu.Unlock()
	return true
}

// waitServer bounds the wait for the server on the task's way; s.mu held.
func (s *SelfUpdater) waitServer(r *selfRun) {
	r.timer = s.after(serverWait, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.run == r && r.state == SelfServer {
			r.state, r.recheck = SelfFailed, true
			r.message = s.text("self.msg.taskWait", r.label)
		}
	})
}

// Answered waits for the user's answer: the choice and the server's step,
// ok false after Cancel, after updateAskWait or when ctx ends first.
func (s *SelfUpdater) Answered(ctx context.Context) (choice, step string, ok bool) {
	s.mu.Lock()
	r := s.run
	if r == nil {
		s.mu.Unlock()
		return "", "", false
	}
	if r.state != SelfConfirming {
		choice, step = r.choice, r.step
		s.mu.Unlock()
		return choice, step, choice != ""
	}
	left := updateAskWait - s.now().Sub(r.started)
	s.mu.Unlock()
	timer := time.NewTimer(left)
	defer timer.Stop()
	select {
	case <-r.answered:
	case <-timer.C:
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != r {
		return "", "", false
	}
	if r.state == SelfConfirming {
		// Nobody waits for this dialog any more: a later click of it
		// changes nothing (AnswerRun).
		s.run = nil
		return "", "", false
	}
	return r.choice, r.step, r.choice != ""
}

// UseUpdater moves the server's part of target's update from the PWA's task
// to the app's Updater (the task could not run): true when there was such a
// part waiting for the task.
func (s *SelfUpdater) UseUpdater(targetID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	if r == nil || r.state != SelfServer || r.step != StepTask || r.targetID != targetID {
		return false
	}
	r.step = StepUpdater
	if r.timer != nil {
		r.timer.Stop()
	}
	return true
}

// Settled tells that targetID's server now runs version for good (ok), or
// that the Updater's run failed (!ok). Any other target's news is ignored,
// and so is any news while no server part waits.
func (s *SelfUpdater) Settled(targetID, version string, ok bool) {
	s.mu.Lock()
	r := s.run
	if r == nil || r.targetID != targetID || !(r.state == SelfServer || r.state == SelfFailed && r.recheck) {
		s.mu.Unlock()
		return
	}
	if !ok && r.step != StepUpdater {
		// Only the Updater's own run tells a failure.
		s.mu.Unlock()
		return
	}
	if r.timer != nil {
		r.timer.Stop()
	}
	r.recheck = false
	app := s.AppVersion
	switch {
	case !ok:
		r.state = SelfFailed
		r.message = s.text("self.msg.serverFailed", r.label)
	case !releaseVersionRe.MatchString(version):
		r.state = SelfFailed
		r.message = s.text("self.msg.noVersion", r.label)
	case r.latest != "" && compareVersions(version, r.latest) < 0:
		// Homebrew without the new release yet: the app waits for the
		// server, never moves alone.
		r.state = SelfFailed
		r.message = s.text("self.msg.brewBehind", r.label, version, r.latest)
	case compareVersions(app, version) >= 0:
		r.state = SelfDone
		r.message = s.text("self.msg.noNeed", r.label, version, app)
	default:
		s.beginApp(r, version)
		s.mu.Unlock()
		s.runApp(r, version)
		return
	}
	s.mu.Unlock()
}

// Seen tells the version targetID's server runs for good: read twice
// versionHold apart (an update that rolls back changes it twice), at any
// time. News only once it differs from the version the update started
// from, and never while the app's Updater runs the server's part: its own
// end (Settled) says how it went.
func (s *SelfUpdater) Seen(targetID, version string) {
	s.mu.Lock()
	r := s.run
	same := r == nil || version == "" || version == r.from || r.step == StepUpdater && r.state == SelfServer
	s.mu.Unlock()
	if !same {
		s.Settled(targetID, version, true)
	}
}

// SeenOnce tells a version read once (the app reached the target): read
// reads it again versionHold later, and only the same version counts
// (Seen). Nothing is read while no update waits for that news.
func (s *SelfUpdater) SeenOnce(targetID, version string, read func(context.Context) (string, error)) {
	s.mu.Lock()
	r := s.run
	waits := r != nil && r.targetID == targetID && version != "" && version != r.from &&
		(r.state == SelfServer && r.step != StepUpdater || r.state == SelfFailed && r.recheck)
	s.mu.Unlock()
	if !waits {
		return
	}
	s.after(versionHold, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if v, err := read(ctx); err == nil && v == version {
			s.Seen(targetID, v)
		}
	})
}

// Unreached tells that the app's Updater updated targetID's server but the
// app could not read its version afterwards: the page offers to read it
// again, the app is not changed meanwhile.
func (s *SelfUpdater) Unreached(targetID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	if r == nil || r.targetID != targetID || r.state != SelfServer || r.step != StepUpdater {
		return
	}
	r.state, r.recheck = SelfFailed, true
	r.message = s.text("self.msg.noRead", r.label)
}

// TargetChanged ends an update waiting on another target's server: the
// app's version follows the target it was asked for.
func (s *SelfUpdater) TargetChanged(targetID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	if r == nil || r.targetID == targetID || r.state != SelfServer && r.state != SelfConfirming && !(r.state == SelfFailed && r.recheck) {
		return
	}
	if r.timer != nil {
		r.timer.Stop()
	}
	if r.state == SelfConfirming {
		close(r.answered)
	}
	r.state, r.recheck = SelfFailed, false
	r.message = s.text("self.msg.targetChanged", r.label)
}

// text is a message of the pages in the update's language.
func (s *SelfUpdater) text(key string, a ...any) string { return NativeText(langOf(s.Lang), key, a...) }

// Recheck lets the page ask again after the wait ran out: whether the
// update waits for targetID's server.
func (s *SelfUpdater) Recheck(targetID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	return r != nil && r.targetID == targetID && r.state == SelfFailed && r.recheck
}

// beginApp marks the app's part to version started; s.mu held.
func (s *SelfUpdater) beginApp(r *selfRun, version string) {
	r.state, r.to, r.doing, r.started = SelfApp, version, s.text("self.doing.starting"), s.now()
}

// runApp runs the app's part to version, begun by beginApp.
func (s *SelfUpdater) runApp(r *selfRun, version string) {
	if s.OnApp != nil {
		s.OnApp()
	}
	go func() {
		step := func(doing string) {
			s.mu.Lock()
			r.doing = doing
			s.mu.Unlock()
		}
		var err error
		if s.Apply == nil {
			err = errors.New("this build cannot update itself")
		} else {
			err = s.Apply(context.Background(), version, step)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case err == nil:
			r.state, r.doing = SelfRestarting, ""
		case errors.Is(err, ErrNoPackage):
			r.state = SelfDone
			r.message = s.text("self.msg.noPackage", version, s.AppVersion)
		case errors.Is(err, ErrOtherCopies):
			r.state = SelfFailed
			r.message = s.text("self.msg.otherCopies")
		default:
			r.state = SelfFailed
			r.message = s.text("self.msg.failed", err.Error())
		}
	}()
}

// Status is the update as the page shows it.
func (s *SelfUpdater) Status() SelfStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	if r == nil || r.state == SelfConfirming && !s.active(s.now()) {
		return SelfStatus{App: s.AppVersion}
	}
	return SelfStatus{
		State: r.state, Target: r.label, Choice: r.choice, Step: r.step, From: r.from, To: r.to,
		App: s.AppVersion, Doing: r.doing, Message: r.message, Recheck: r.recheck,
	}
}
