package core

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"strings"
	"sync"
	"time"
)

// The app's update of itself goes with its target's server: one native
// dialog (main.go) offers to update the server and then the app, or the
// app alone to the newest release, whatever version the server runs. The
// server goes first, by the app's Updater (never a task in a tab of the
// PWA); the app then moves to the version that server runs, never back. On its
// own the app moves to the newest release the server's check reports (or
// the server's version, when newer or the check is unknown): the PWA's
// apiVersion check catches a server the app no longer speaks to. One such
// update runs per process: the app's binary is shared by every target. Its
// state lives in memory only: an app quit halfway asks again from the
// start next time.
//
// The app's part runs in the background: it downloads with a percentage,
// then waits ready until the user restarts (Restart), or installs as the app
// quits (QuitInstall). While it waits the server is not touched, so the
// target's other operations go on (Busy is false); the staged copy holds the
// run until it is committed or discarded (holdsStage).
//
// The app's part may also start on its own (BeginAuto), with no dialog, after
// the target's update check found a newer signed release: it only downloads,
// checks and unpacks; replacing the app still waits for the user's Restart
// or the quit. Such a run stays quiet when it fails, and the user's ✕ during
// its download keeps its version from downloading on its own again (OnSkip).
// While the app alone downloads or waits ready, the server's own update may
// run beside it (Busy is false, StagedOrStaging).

const (
	// quitWait bounds a quit's wait for a commit or a stage that is
	// ending.
	quitWait = 5 * time.Second
	// DevVersion is the app's version when no release build set it.
	DevVersion = "dev"
)

// The dialog's choices and the ways the server's part runs.
const (
	ChoiceBoth   = "both"
	ChoiceApp    = "app"
	ChoiceServer = "server"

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

// ServerInstall is the install kind of the server the app reaches, at
// version server, as the check info tells it; "unknown" when that check
// describes another Termote: the CLI the app runs reports a version other
// than the server's, or names no command for a kind that has one (its
// update refuses: the service runs another binary, a checkout's dev
// shim registered it). Its update would never update that server.
func ServerInstall(info ReleaseInfo, server string) string {
	if info.Install != "release" && info.Install != "homebrew" {
		return info.Install
	}
	if info.Command == "" || releaseVersionRe.MatchString(server) && info.Current != server {
		return "unknown"
	}
	return info.Install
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
	SelfCancelling SelfState = "cancelling"
	SelfReady      SelfState = "ready"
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
	// Done and Total are the bytes of the app's download (Total -1 when
	// unknown, 0 before it starts).
	Done, Total int64
	// Hidden: the user hid the ready update (it still installs on quit,
	// unless it started on its own: Auto).
	Hidden bool
	// Auto: the app's part started on its own (BeginAuto), no dialog.
	Auto bool
}

// ErrNoPackage reports a release without the desktop app for this
// platform: the server was updated, the app stays.
var ErrNoPackage = errors.New("no desktop app in the release")

// StagedApp is the app's new version, downloaded and ready (a *Staged).
type StagedApp interface {
	Commit() (*Handoff, error)
	CommitOnQuit() error
	Discard()
}

// SelfUpdater runs the update of the app.
type SelfUpdater struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang func() string
	// AppVersion is the running app's.
	AppVersion string
	// Stage downloads, checks and unpacks the app's version, telling each
	// step and the download's progress; it ends early when ctx is
	// cancelled.
	Stage func(ctx context.Context, version string, step func(string), progress func(done, total int64)) (StagedApp, error)
	// AllowRestart, when set, may ask the user before a restart (unsaved
	// changes): false leaves the update ready.
	AllowRestart func() bool
	// OnRestart runs once the user's restart swapped the new version in:
	// the caller quits, and h starts the new copy.
	OnRestart func(h *Handoff)
	// Skipped is the version the user cancelled during its automatic
	// download, never downloaded on its own again ("" for none; nil: none);
	// OnSkip keeps a new one. The caller keeps it (settings.json).
	Skipped func() string
	OnSkip  func(version string)
	now     func() time.Time
	after   func(d time.Duration, f func()) *time.Timer

	mu        sync.Mutex
	run       *selfRun
	lastBegin time.Time
	seq       uint64
	// autoFailed holds the versions whose automatic run failed in this
	// launch: not tried on their own again until the next one.
	autoFailed map[string]bool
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
	// The app's part: its download's bytes, the cancel of its stage, the
	// staged copy once ready, and channels closed once the stage returned
	// and once a commit ended.
	done, total int64
	cancel      context.CancelFunc
	staged      StagedApp
	stageEnded  chan struct{}
	committed   chan struct{}
	hidden      bool
	// auto: started on its own (BeginAuto); dismissed: its ready copy was
	// hidden with ✕, so a quit discards it instead of installing it.
	auto      bool
	dismissed bool
	// key is the ready run's restart key for the details page's link.
	key string
}

// NewSelfUpdater returns the updater of the app at version app.
func NewSelfUpdater(app string) *SelfUpdater {
	return &SelfUpdater{AppVersion: app, now: time.Now, after: time.AfterFunc}
}

// Begin marks an update of the app with target t's server (at version
// from; latest the newest release, "" when unknown) as waiting for the
// user's answer. It refuses while one is asked or running, while the app's
// new version is downloaded or waits ready (Reveal), and within updateGap
// of the last Begin.
func (s *SelfUpdater) Begin(t Target, from, latest string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.active(now) || s.holdsStage() {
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

// BeginAuto starts the app's part on its own, with no dialog, to version
// (a release the target's check reported, the server at version from):
// it only stages, as "App only" does, and waits ready for the user's Restart
// or the quit. Refused while an update is asked or runs, while the app's new
// version is downloaded or waits ready, for a version that is not a signed
// release newer than the app, for a pre-release while the app runs a stable
// release (the dialog still takes one), for the version the user cancelled (Skipped),
// and for one whose automatic run already failed in this launch.
func (s *SelfUpdater) BeginAuto(t Target, from, version string) bool {
	skipped := ""
	if s.Skipped != nil {
		skipped = s.Skipped()
	}
	s.mu.Lock()
	if s.active(s.now()) || s.holdsStage() || version == skipped || s.autoFailed[version] ||
		!releaseVersionRe.MatchString(s.AppVersion) || !releaseVersionRe.MatchString(version) ||
		compareVersions(version, s.AppVersion) <= 0 || compareVersions(version, signedUpdateVersion) < 0 ||
		preRelease(version) && !preRelease(s.AppVersion) {
		s.mu.Unlock()
		return false
	}
	s.seq++
	r := &selfRun{id: s.seq, targetID: t.ID, label: t.Label, from: from, latest: version, choice: ChoiceApp, step: StepNone, auto: true, answered: make(chan struct{})}
	close(r.answered)
	s.run = r
	s.beginApp(r, version)
	s.mu.Unlock()
	s.runApp(r, version)
	return true
}

// StopAuto cancels a download that started on its own (the setting was
// turned off), without skipping its version: true when one was cancelled. A
// ready copy stays for the user's Restart or the quit.
func (s *SelfUpdater) StopAuto() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	if r == nil || !r.auto || r.state != SelfApp {
		return false
	}
	r.state = SelfCancelling
	if r.cancel != nil {
		r.cancel()
	}
	return true
}

// AutoStageVersion is the version the app downloads on its own after its
// target's update check (info; the server at version server), "" for none:
// only when the setting is on (on), the app can update itself here
// (supported) and is no packaged copy, the check answered, and it reports a
// signed release newer than the app, as "App only" would take. An app on a
// stable release takes only a stable one on its own: a pre-release the check
// or the server names is left to the dialog.
func AutoStageVersion(app, server string, info ReleaseInfo, on, supported, packaged bool) string {
	if !on || !supported || packaged || info.Failed {
		return ""
	}
	latest := info.Latest
	if !preRelease(app) {
		if preRelease(latest) {
			latest = ""
		}
		if preRelease(server) {
			server = ""
		}
	}
	return appTarget(app, server, latest)
}

// preRelease reports a release version with a pre-release part (X.Y.Z-pre).
func preRelease(v string) bool {
	return releaseVersionRe.MatchString(v) && strings.Contains(v, "-")
}

// beside reports the app alone downloading or waiting ready, which the
// server's own update may run beside; s.mu held.
func (s *SelfUpdater) beside() bool {
	r := s.run
	return r != nil && (r.auto || r.choice == ChoiceApp) && (r.state == SelfApp || r.state == SelfReady)
}

// StagedOrStaging is the app's new version while the app alone downloads it
// or it waits ready: the server's own update may then run beside it.
func (s *SelfUpdater) StagedOrStaging() (version string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.beside() {
		return "", false
	}
	return s.run.to, true
}

// ServerSettledBeside tells that the server, updated beside the app's
// stage, now runs version: when that is a release newer than the staged
// one, the stage is cancelled or discarded (the user's skip is not touched)
// and true says the caller may stage the newer one. An equal or older
// version keeps the stage.
func (s *SelfUpdater) ServerSettledBeside(version string) bool {
	s.mu.Lock()
	r := s.run
	if !s.beside() || !releaseVersionRe.MatchString(version) || compareVersions(version, r.to) <= 0 {
		s.mu.Unlock()
		return false
	}
	if r.state == SelfReady {
		staged := r.staged
		r.staged, s.run = nil, nil
		s.mu.Unlock()
		if staged != nil {
			staged.Discard()
		}
		return true
	}
	// Downloading: cancelled, and the stage's end waited for, so a new
	// run may begin.
	r.state = SelfCancelling
	if r.cancel != nil {
		r.cancel()
	}
	wait := r.stageEnded
	s.mu.Unlock()
	waitAtMost(wait, quitWait)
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
	case SelfServer, SelfApp, SelfCancelling, SelfRestarting:
		return true
	}
	return false
}

// holdsStage reports the app's part from its download to its restart: its
// staged copy must not be dropped; s.mu held.
func (s *SelfUpdater) holdsStage() bool {
	if r := s.run; r != nil {
		switch r.state {
		case SelfApp, SelfCancelling, SelfReady, SelfRestarting:
			return true
		}
	}
	return false
}

// Clear drops an update that ended, so its page shows no more; never one
// going on or waiting ready.
func (s *SelfUpdater) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active(s.now()) && !s.holdsStage() {
		s.run = nil
	}
}

// Reveal shows again a ready update the user hid (or dismissed: it installs
// on quit again): true when one waits ready (a new update is then refused).
func (s *SelfUpdater) Reveal() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.run; r != nil && r.state == SelfReady {
		r.hidden, r.dismissed = false, false
		return true
	}
	return false
}

// Busy reports an update of the app asked or going on: a dialog asked, the
// server's part, a cancel or a restart. The app alone downloading holds
// nothing of the server: not busy.
func (s *SelfUpdater) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active(s.now()) && !s.beside()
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
	default:
		s.run = nil
	}
	s.mu.Unlock()
	return true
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
	same := r == nil || version == "" || version == r.from || r.state == SelfServer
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
	waits := r != nil && r.targetID == targetID && version != "" && version != r.from && r.state == SelfFailed && r.recheck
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
	r.stageEnded = make(chan struct{})
}

// runApp runs the app's part to version, begun by beginApp: its stage, in
// the background, until it is ready.
func (s *SelfUpdater) runApp(r *selfRun, version string) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	r.cancel = cancel
	if r.state != SelfApp {
		cancel() // cancelled before its stage started
	}
	s.mu.Unlock()
	go func() {
		defer cancel()
		step := func(doing string) {
			s.mu.Lock()
			r.doing = doing
			s.mu.Unlock()
		}
		progress := func(done, total int64) {
			s.mu.Lock()
			r.done, r.total = done, total
			s.mu.Unlock()
		}
		var staged StagedApp
		var err error
		if s.Stage == nil {
			err = errors.New("this build cannot update itself")
		} else {
			staged, err = s.Stage(ctx, version, step, progress)
		}
		s.mu.Lock()
		defer close(r.stageEnded)
		if s.run != r || r.state != SelfApp {
			// Cancelled (or the app quits): nothing is kept. The run
			// ends once its copy is gone and the update lock free, so a
			// quit still waits for it and no new stage meets that lock.
			s.mu.Unlock()
			if staged != nil {
				staged.Discard()
			}
			s.mu.Lock()
			if s.run == r {
				s.run = nil
			}
			s.mu.Unlock()
			return
		}
		if r.auto && err != nil {
			// On its own: quiet, and not tried again for this version
			// in this launch.
			log.Printf("update: automatic download of v%s: %v", version, ErrKind(err))
			if s.autoFailed == nil {
				s.autoFailed = map[string]bool{}
			}
			s.autoFailed[version] = true
			s.run = nil
			s.mu.Unlock()
			if staged != nil {
				staged.Discard()
			}
			return
		}
		switch {
		case err == nil:
			r.state, r.doing, r.staged, r.key = SelfReady, "", staged, NewToken()[:32]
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
		s.mu.Unlock()
	}()
}

// CancelApp cancels the app's download (the run ends once its stage
// returned, what it wrote removed) or hides the ready update, which still
// installs on quit. A download that started on its own is skipped too
// (OnSkip: never downloaded on its own again); its ready copy is dismissed
// instead, so the quit discards it and the next launch offers it again.
// False in any other state: the server's part is never stopped, nor a
// restart.
func (s *SelfUpdater) CancelApp() bool {
	s.mu.Lock()
	r := s.run
	if r == nil {
		s.mu.Unlock()
		return false
	}
	switch r.state {
	case SelfApp:
		r.state = SelfCancelling
		if r.cancel != nil {
			r.cancel()
		}
		skip, to := r.auto, r.to
		s.mu.Unlock()
		if skip && s.OnSkip != nil {
			s.OnSkip(to)
		}
		return true
	case SelfReady:
		r.hidden = true
		r.dismissed = r.auto
		s.mu.Unlock()
		return true
	}
	s.mu.Unlock()
	return false
}

// ErrUpdateNotReady: no update waits for a restart.
var ErrUpdateNotReady = errors.New("no update waits for a restart")

// ErrRestartDeclined: the user did not let the restart lose unsaved changes.
var ErrRestartDeclined = errors.New("the restart was declined")

// Restart swaps the ready version in and has the caller quit for it
// (OnRestart): ErrUpdateNotReady unless an update waits ready. A commit
// refused because another copy runs swapped nothing: the update waits ready
// again, with the reason and a new restart key, and still installs on quit.
// Any other failure discards the staged copy and ends the run failed. Both
// answer the commit's error.
func (s *SelfUpdater) Restart() error { return s.restart("") }

// RestartWith restarts as Restart does, only when key is the ready run's
// restart key (RestartKey): a key of another run, or of none, does nothing.
func (s *SelfUpdater) RestartWith(key string) error { return s.restart(key) }

// RestartKey is the ready update's one-time key for the details page's
// restart link, made when it became ready: "" when none waits ready.
func (s *SelfUpdater) RestartKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.run; r != nil && r.state == SelfReady {
		return r.key
	}
	return ""
}

// readyLocked is the run a restart with key may swap in, nil for none.
func (s *SelfUpdater) readyLocked(key string) *selfRun {
	r := s.run
	if r == nil || r.state != SelfReady || r.staged == nil ||
		key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(r.key)) != 1 {
		return nil
	}
	return r
}

func (s *SelfUpdater) restart(key string) error {
	s.mu.Lock()
	r := s.readyLocked(key)
	s.mu.Unlock()
	if r == nil {
		return ErrUpdateNotReady
	}
	if s.AllowRestart != nil && !s.AllowRestart() {
		return ErrRestartDeclined
	}
	// Read again: the question may have been open for long.
	s.mu.Lock()
	if r = s.readyLocked(key); r == nil {
		s.mu.Unlock()
		return ErrUpdateNotReady
	}
	staged := r.staged
	r.state, r.staged, r.hidden, r.message, r.committed = SelfRestarting, nil, false, "", make(chan struct{})
	s.mu.Unlock()
	h, err := staged.Commit()
	others := errors.Is(err, ErrOtherCopies)
	if err != nil && !others {
		staged.Discard()
	}
	s.mu.Lock()
	switch {
	case others:
		r.state, r.staged, r.key = SelfReady, staged, NewToken()[:32]
		r.message = s.text("self.msg.restartOthers")
	case err != nil:
		r.state = SelfFailed
		r.message = s.text("self.msg.failed", err.Error())
	}
	s.mu.Unlock()
	// The handoff is stored before a quit waiting for this commit goes on,
	// so that quit still starts the new copy.
	if err == nil && s.OnRestart != nil {
		s.OnRestart(h)
	}
	s.mu.Lock()
	close(r.committed)
	s.mu.Unlock()
	return err
}

// QuitInstall runs as the app quits (no network): a ready update is swapped
// in for the next launch, unless the OS ends the session (sessionEnd) or the
// user dismissed one that started on its own, when it is discarded; a download going on is cancelled and what it wrote
// removed; a restart going on is waited for. True when it installed.
func (s *SelfUpdater) QuitInstall(sessionEnd bool) bool {
	s.mu.Lock()
	r := s.run
	if r == nil {
		s.mu.Unlock()
		return false
	}
	switch r.state {
	case SelfReady:
		staged := r.staged
		r.state, r.staged, r.committed = SelfRestarting, nil, make(chan struct{})
		s.mu.Unlock()
		installed := false
		if staged != nil {
			if sessionEnd || r.dismissed {
				staged.Discard()
			} else if err := staged.CommitOnQuit(); err != nil {
				log.Printf("update: cannot install v%s on quit: %v%s", r.to, ErrKind(err), oldNotBackNote(err))
				staged.Discard()
			} else {
				installed = true
			}
		}
		s.mu.Lock()
		close(r.committed)
		s.mu.Unlock()
		return installed
	case SelfRestarting:
		wait := r.committed
		s.mu.Unlock()
		if !waitAtMost(wait, quitWait) {
			return false
		}
		// A restart another copy refused waits ready again: installed now.
		s.mu.Lock()
		again := s.run == r && r.state == SelfReady
		s.mu.Unlock()
		return again && s.QuitInstall(sessionEnd)
	case SelfApp, SelfCancelling:
		r.state = SelfCancelling
		if r.cancel != nil {
			r.cancel()
		}
		wait := r.stageEnded
		s.mu.Unlock()
		waitAtMost(wait, quitWait)
		return false
	}
	s.mu.Unlock()
	return false
}

// waitAtMost waits for c to close, at most d (nil: no wait): true when it
// closed.
func waitAtMost(c <-chan struct{}, d time.Duration) bool {
	if c == nil {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c:
		return true
	case <-t.C:
		return false
	}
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
		Done: r.done, Total: r.total, Hidden: r.hidden, Auto: r.auto,
	}
}

// oldNotBackNote is what the log adds when a failed swap also left the old
// version out of place: the path itself is never logged.
func oldNotBackNote(err error) string {
	if errors.Is(err, errOldNotBack) {
		return "; the old version was not put back: rename the app's .old file back by hand"
	}
	return ""
}
