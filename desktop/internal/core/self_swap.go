package core

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// The app replaces itself in place: what the OS runs it from (the AppImage,
// the exe, the .app) is renamed to <it>.old and the new version renamed to
// its name, then the new version starts. The old copy has closed its
// windows by then and waits without any (Handoff.Run); the new one says it
// came up by creating update-<nonce>.result with "ok" once its main window
// exists. When it does not within handoffWait (or exits first, where the
// old copy can see that), the old copy writes "abandoned" there instead,
// puts itself back (the new one goes to <it>.failed) and starts again. The
// file is created with O_EXCL: whichever side creates it decides. A marker
// (update-pending.json), written before the first rename, lets the next
// start finish the job when the old copy died meanwhile. Every path that is
// renamed or removed comes from os.Executable, never from the marker, whose
// path only has to match.
//
// The update runs in two parts: Stage downloads, checks and unpacks the new
// version beside the app (ready), and leaves the app as it is; Commit swaps
// it in when the user restarts, CommitOnQuit when the user quits first. The
// latter starts nothing: its marker is deferred (its deadline the quit's
// time), so the new version's first start confirms itself, and a second
// start that never did puts the old version back, only while no other copy
// runs.

const (
	// handoffWait bounds the old copy's wait for the new one: WebView2's
	// own start may take up to a minute (embedTimeout).
	handoffWait = 180 * time.Second
	// handoffGrace is added to the marker's deadline for the start itself.
	handoffGrace = 30 * time.Second
	// handoffPoll is how often the old copy looks for the result.
	handoffPoll = 250 * time.Millisecond

	markerName = "update-pending.json"
	// NonceEnv carries the update's nonce to the new copy. Not a
	// TERMOTE_* of the server's: the app's own process reads it.
	NonceEnv = "TERMOTE_DESKTOP_UPDATE_NONCE"
	// nonceFlag carries it on macOS, where open(1) passes no environment.
	nonceFlag = "--termote-update-nonce="

	resultOK        = "ok"
	resultAbandoned = "abandoned"
)

// swapPlatform is what an OS does (self_swap_<os>.go).
type swapPlatform interface {
	// locate is what the update replaces for the running exe; an error
	// says why this copy cannot update itself (shown to the user).
	locate(exe string) (string, error)
	// checkCurrent checks cur against the running version's release
	// (sums reads a release's signed checksums), where the OS needs it.
	checkCurrent(ctx context.Context, cur, version string, sums func(context.Context, string) ([]byte, error)) error
	// prepare turns the verified package pkg into what replaces cur, in
	// tmp (beside cur).
	prepare(pkg, tmp, cur, version string) (string, error)
	// launch starts path, the nonce passed on ("" for none): its process,
	// nil where the OS gives none (open(1) on macOS).
	launch(path, nonce string) (*os.Process, error)
}

// nonceProcs is an OS whose launch gives no process (open(1) on macOS):
// the copy started with a nonce is found by it instead.
type nonceProcs interface {
	// running reports whether a copy started with nonce runs.
	running(nonce string) bool
	// kill ends the copies started with nonce.
	kill(nonce string)
}

// nonceWatchPoll is how often the old copy looks for a new one it has no
// process of.
var nonceWatchPoll = time.Second

// watchNonce closes exited once the copy started with nonce, seen running,
// is gone; it stops with done.
func watchNonce(np nonceProcs, nonce string, exited chan<- struct{}, done <-chan struct{}) {
	tick := time.NewTicker(nonceWatchPoll)
	defer tick.Stop()
	seen := false
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		if np.running(nonce) {
			seen = true
		} else if seen {
			close(exited)
			return
		}
	}
}

// renameFile renames, retried on Windows while a scanner holds the file.
var renameFile = os.Rename

// quickRenameFile is renameFile retried for about a second at most: a quit
// never hangs on a scanner's open handle.
var quickRenameFile = os.Rename

// swapIn puts next where cur is, cur to cur.old; a failed second rename
// puts cur back at once.
func swapIn(cur, next string) error { return swapInWith(cur, next, renameFile) }

// errOldNotBack: a swap failed and so did putting the old version back,
// which the user must rename back by hand.
var errOldNotBack = errors.New("putting the old version back failed")

// swapInWith is swapIn renaming with rename.
func swapInWith(cur, next string, rename func(string, string) error) error {
	old := cur + ".old"
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("cannot remove %s left from an earlier update: %w", old, err)
	}
	if err := rename(cur, old); err != nil {
		return err
	}
	if err := rename(next, cur); err != nil {
		if rerr := rename(old, cur); rerr != nil {
			return fmt.Errorf("%w; and %w: %v (rename %s to %s by hand)", err, errOldNotBack, rerr, old, cur)
		}
		return err
	}
	return nil
}

// restoreOld puts cur.old back as cur, the version there to cur.failed.
func restoreOld(cur string) error {
	old := cur + ".old"
	if _, err := os.Lstat(old); err != nil {
		return err
	}
	moved := false
	failed := cur + ".failed"
	if _, err := os.Lstat(cur); err == nil {
		_ = os.RemoveAll(failed)
		if err := renameFile(cur, failed); err != nil {
			return err
		}
		moved = true
	}
	if err := renameFile(old, cur); err != nil {
		if moved {
			// Never leave no version at cur.
			_ = renameFile(failed, cur)
		}
		return err
	}
	return nil
}

// updateMarker is update-pending.json.
type updateMarker struct {
	Nonce    string `json:"nonce"`
	PID      int    `json:"pid"`
	From     string `json:"from"`
	To       string `json:"to"`
	Cur      string `json:"cur"`
	Tmp      string `json:"tmp"`
	Deadline int64  `json:"deadline"` // Unix milliseconds
	Attempts int    `json:"attempts"`
	// Deferred: swapped in as the app quit, no old copy waits for the new
	// one (its deadline is the quit's time).
	Deferred bool `json:"deferred,omitempty"`
}

func readMarker(dir string) (*updateMarker, error) {
	b, err := os.ReadFile(filepath.Join(dir, markerName))
	if err != nil {
		return nil, err
	}
	var m updateMarker
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if len(m.Nonce) != 32 || strings.Trim(m.Nonce, "0123456789abcdef") != "" {
		return nil, errors.New("bad nonce")
	}
	return &m, nil
}

func writeMarker(dir string, m *updateMarker) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, markerName+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, markerName))
}

func resultPath(dir, nonce string) string { return filepath.Join(dir, "update-"+nonce+".result") }

// decide writes what in the nonce's result file unless the other side
// already did: true when ours stands.
func decide(dir, nonce, what string) bool {
	f, err := os.OpenFile(resultPath(dir, nonce), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return readResult(dir, nonce) == what
	}
	_, werr := f.WriteString(what)
	cerr := f.Close()
	return werr == nil && cerr == nil
}

func readResult(dir, nonce string) string {
	b, err := os.ReadFile(resultPath(dir, nonce))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func newNonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// SelfInstaller updates the running app.
type SelfInstaller struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang    func() string
	dir     string
	version string
	exe     string
	lock    *InstanceLock
	fetch   *releaseFetcher
	plat    swapPlatform
	goos    string
	goarch  string
	now     func() time.Time
	wait    time.Duration
	// packaged tells a copy run from an MSIX package (Packaged; nil: not
	// one), whose update is the Store's.
	packaged func() bool
	// BeforeSwap, when set, runs once the new version is downloaded,
	// checked and unpacked, at the end of the stage (while the app is up,
	// never at the commit or at quit): an error stops the update (the
	// target's server no longer runs that version).
	BeforeSwap func(ctx context.Context, version string) error
	// BeforeHandoff, when set, runs as the handoff starts, before the
	// running lock is let go: this copy stops holding its log, which the
	// new copy rotates from then on.
	BeforeHandoff func()
}

// NewSelfInstaller returns the installer of the app at version, keeping its
// state in dir (ConfigDir) under lock.
func NewSelfInstaller(dir, version string, lock *InstanceLock) *SelfInstaller {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		exe = ""
	}
	return &SelfInstaller{
		dir: dir, version: version, exe: exe, lock: lock, fetch: newReleaseFetcher(), plat: newSwapPlatform(),
		goos: runtime.GOOS, goarch: runtime.GOARCH, now: time.Now, wait: handoffWait, packaged: Packaged,
	}
}

// Supported tells whether this copy can update itself, and why not.
func (s *SelfInstaller) Supported() (bool, string) {
	if s.isPackaged() {
		return false, "The app was " + errStore.Error() + "."
	}
	if !releaseVersionRe.MatchString(s.version) {
		return false, "This is a build from source: update it from the source, or install a release from " + releasesURL + "."
	}
	if s.exe == "" {
		return false, "The app cannot tell where it runs from."
	}
	if _, err := s.plat.locate(s.exe); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// isPackaged reports a copy run from an MSIX package.
func (s *SelfInstaller) isPackaged() bool { return s.packaged != nil && s.packaged() }

// Handoff is a swapped update that waits for the old copy to close its
// windows (the app quits, then runs it).
type Handoff struct {
	s      *SelfInstaller
	cur    string
	marker *updateMarker
}

// Apply stages version v and commits it at once (Stage, then Commit).
func (s *SelfInstaller) Apply(ctx context.Context, v string, step func(string)) (*Handoff, error) {
	st, err := s.Stage(ctx, v, step, nil)
	if err != nil {
		return nil, err
	}
	return st.Commit()
}

// Stage downloads, checks and unpacks version v beside the app, telling each
// step and the download's progress (nil for none); the app is not touched.
// It holds the update lock until its Staged is committed or discarded; a
// cancelled ctx removes what it wrote and lets the lock go.
func (s *SelfInstaller) Stage(ctx context.Context, v string, step func(string), progress func(done, total int64)) (*Staged, error) {
	if s.isPackaged() {
		return nil, errStore
	}
	if !releaseVersionRe.MatchString(s.version) || !releaseVersionRe.MatchString(v) ||
		compareVersions(v, signedUpdateVersion) < 0 || compareVersions(v, s.version) <= 0 {
		return nil, fmt.Errorf("v%s is not a newer signed release than v%s", v, s.version)
	}
	if s.exe == "" {
		return nil, errors.New("the app cannot tell where it runs from")
	}
	cur, err := s.plat.locate(s.exe)
	if err != nil {
		return nil, err
	}
	if err := s.lock.BeginStage(); err != nil {
		return nil, err
	}
	st, err := s.stage(ctx, cur, v, step, progress)
	if err != nil {
		s.lock.EndUpdate()
		return nil, err
	}
	return st, nil
}

func (s *SelfInstaller) stage(ctx context.Context, cur, v string, step func(string), progress func(done, total int64)) (*Staged, error) {
	step(NativeText(langOf(s.Lang), "self.doing.signature"))
	listing, err := s.fetch.Checksums(ctx, v)
	if err != nil {
		return nil, err
	}
	name := packageName(s.goos, s.goarch, v)
	sum := checksumOf(listing, name)
	if sum == "" {
		return nil, fmt.Errorf("%w: %s/%s", ErrNoPackage, s.goos, s.goarch)
	}
	step(NativeText(langOf(s.Lang), "self.doing.current"))
	if err := s.plat.checkCurrent(ctx, cur, s.version, s.fetch.Checksums); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(cur), stagePrefix)
	if err != nil {
		return nil, fmt.Errorf("cannot write beside %s: %w", cur, err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(tmp)
		}
	}()
	step(NativeText(langOf(s.Lang), "self.doing.download", name))
	pkg := filepath.Join(tmp, name)
	if err := s.fetch.Download(ctx, s.fetch.assetURL(v, name), pkg, sum, packageMax, progress); err != nil {
		return nil, fmt.Errorf("cannot download %s: %w", name, err)
	}
	step(NativeText(langOf(s.Lang), "self.doing.install"))
	next, err := s.plat.prepare(pkg, tmp, cur, v)
	if err != nil {
		return nil, err
	}
	// prepare takes no context: a cancel during it counts once it returns.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.BeforeSwap != nil {
		if err := s.BeforeSwap(ctx, v); err != nil {
			return nil, err
		}
	}
	ok = true
	return &Staged{s: s, cur: cur, next: next, tmp: tmp, v: v}, nil
}

// stagePrefix starts the name of a stage's temporary directory, beside the
// app.
const stagePrefix = ".termote-desktop-update-"

// stagedState is where a Staged is: staged until one of Commit,
// CommitOnQuit and Discard takes it.
type stagedState int

const (
	stagedReady stagedState = iota
	stagedCommitting
	stagedCommitted
	stagedDiscarded
)

// errNotStaged is a Staged already committed or discarded.
var errNotStaged = errors.New("the update is no longer ready")

// Staged is a new version downloaded, checked and unpacked beside the app,
// waiting to be swapped in. It has one owner: Commit, CommitOnQuit and
// Discard each act only while it is staged; Discard during a commit waits
// for its end and then does nothing.
type Staged struct {
	s              *SelfInstaller
	cur, next, tmp string
	v              string
	mu             sync.Mutex
	state          stagedState
	committed      chan struct{}
}

// Version is the staged version.
func (st *Staged) Version() string { return st.v }

// take moves st from staged to committing: false when it is not staged.
func (st *Staged) take() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.state != stagedReady {
		return false
	}
	st.state, st.committed = stagedCommitting, make(chan struct{})
	return true
}

// settle ends a commit: committed, staged again (keep: nothing was
// swapped), or discarded after err.
func (st *Staged) settle(err error, keep bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case err == nil:
		st.state = stagedCommitted
	case keep:
		st.state = stagedReady
	default:
		st.drop()
	}
	close(st.committed)
}

// drop removes what the stage wrote and lets the update lock go; st.mu held.
func (st *Staged) drop() {
	st.state = stagedDiscarded
	os.RemoveAll(st.tmp)
	st.s.lock.EndUpdate()
}

// Commit swaps the staged version in (no network, only renames): its
// Handoff starts the new copy once this one has closed its windows.
// ErrOtherCopies while another copy runs: nothing was swapped, and the
// version stays staged (the update lock held, the running lock shared) for
// a later Commit or CommitOnQuit. Any other failure discards.
func (st *Staged) Commit() (*Handoff, error) {
	if !st.take() {
		return nil, errNotStaged
	}
	m, err := st.swap(false)
	st.settle(err, errors.Is(err, ErrOtherCopies))
	if err != nil {
		return nil, err
	}
	return &Handoff{s: st.s, cur: st.cur, marker: m}, nil
}

// CommitOnQuit swaps the staged version in as the app quits: nothing is
// started, the next launch runs the new version. Renames are retried for a
// moment only; a failure leaves the app as it was, and discards.
func (st *Staged) CommitOnQuit() error {
	if !st.take() {
		return errNotStaged
	}
	_, err := st.swap(true)
	st.settle(err, false)
	return err
}

// Discard drops the staged version: its files and the update lock.
func (st *Staged) Discard() {
	st.mu.Lock()
	if st.state == stagedCommitting {
		c := st.committed
		st.mu.Unlock()
		<-c
		return
	}
	defer st.mu.Unlock()
	if st.state == stagedReady {
		st.drop()
	}
}

// swap takes the running lock exclusively, writes the marker (deferred: at
// quit) and swaps the new version in.
func (st *Staged) swap(deferred bool) (*updateMarker, error) {
	s := st.s
	if err := s.lock.CommitUpdate(); err != nil {
		return nil, err
	}
	now := s.now()
	m := &updateMarker{
		Nonce: newNonce(), PID: os.Getpid(), From: s.version, To: st.v, Cur: st.cur, Tmp: st.tmp,
		Deadline: now.Add(s.wait + handoffGrace).UnixMilli(),
	}
	rename := renameFile
	if deferred {
		m.Deferred, m.Deadline, rename = true, now.UnixMilli(), quickRenameFile
	}
	if err := writeMarker(s.dir, m); err != nil {
		return nil, err
	}
	if err := swapInWith(st.cur, st.next, rename); err != nil {
		os.Remove(filepath.Join(s.dir, markerName))
		return nil, fmt.Errorf("cannot replace %s: %w", st.cur, err)
	}
	return m, nil
}

// Run starts the new copy and waits for its word: it returns once the new
// copy came up, or once this one put itself back and started again. The
// caller has closed every window and stopped writing its cookies.
func (h *Handoff) Run() {
	s, m := h.s, h.marker
	if s.BeforeHandoff != nil {
		s.BeforeHandoff()
	}
	s.lock.ReleaseRunning()
	proc, err := s.plat.launch(h.cur, m.Nonce)
	if err != nil {
		log.Printf("update: cannot start v%s: %v", m.To, ErrKind(err))
		h.giveUp(nil)
		return
	}
	exited := make(chan struct{})
	done := make(chan struct{})
	defer close(done)
	if proc != nil {
		go func() {
			_, _ = proc.Wait()
			close(exited)
		}()
	} else if np, ok := s.plat.(nonceProcs); ok {
		go watchNonce(np, m.Nonce, exited, done)
	}
	deadline := time.NewTimer(s.wait)
	defer deadline.Stop()
	tick := time.NewTicker(handoffPoll)
	defer tick.Stop()
wait:
	for {
		if readResult(s.dir, m.Nonce) == resultOK {
			log.Printf("update: v%s came up", m.To)
			return
		}
		select {
		case <-tick.C:
		case <-exited:
			log.Printf("update: v%s ended before it came up", m.To)
			break wait
		case <-deadline.C:
			log.Printf("update: v%s did not come up within %s", m.To, s.wait)
			break wait
		}
	}
	h.giveUp(proc)
}

// giveUp puts the old version back unless the new one already said it
// came up, and starts it again: false when the new one had come up. A new
// copy still running (hung) is killed first, so the two never run side by
// side on the same data (WebView2's folder).
func (h *Handoff) giveUp(proc *os.Process) bool {
	s, m := h.s, h.marker
	if !decide(s.dir, m.Nonce, resultAbandoned) {
		return false
	}
	if proc != nil {
		_ = proc.Kill()
	} else if np, ok := s.plat.(nonceProcs); ok {
		np.kill(m.Nonce)
	}
	if err := restoreOld(h.cur); err != nil {
		log.Printf("update: cannot put v%s back: %s (rename the app's .old file back by hand)", m.From, ErrKind(err))
		return true
	}
	if _, err := s.plat.launch(h.cur, ""); err != nil {
		log.Printf("update: cannot start v%s again: %v", m.From, ErrKind(err))
	}
	return true
}

// StartAction is what a starting copy does about an update.
type StartAction struct {
	// Exit: this copy must end at once (the old version is coming back).
	Exit bool
	// Confirm, when set, runs once the main window exists: false when the
	// old copy gave up on this one meanwhile, which then ends.
	Confirm func() bool
}

// UpdateNonce is the nonce this copy was started with ("" for none).
// The variable is removed once read: the processes the app starts (the
// link) do not inherit it. A launch with a deep link is never read for the
// flag: a launcher that passes a link's quote unescaped splits it into
// arguments, which must not make opening it an update's handover.
func UpdateNonce() string {
	if n := os.Getenv(NonceEnv); n != "" {
		os.Unsetenv(NonceEnv)
		return n
	}
	return nonceArg(os.Args[1:])
}

// nonceArg is the nonce flag's value among args, "" for none or when any
// of args starts with the deep link's scheme.
func nonceArg(args []string) string {
	if hasLinkArg(args) {
		return ""
	}
	for _, a := range args {
		if n, ok := strings.CutPrefix(a, nonceFlag); ok {
			return n
		}
	}
	return ""
}

// AtStart handles what an update left, before the app's windows exist:
// the new copy's word, an old copy that died, files left over.
func (s *SelfInstaller) AtStart(nonce string) StartAction {
	if s.isPackaged() {
		return StartAction{}
	}
	m, err := readMarker(s.dir)
	cur, locErr := "", errors.New("no exe")
	if s.exe != "" {
		cur, locErr = s.plat.locate(s.exe)
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			os.Remove(filepath.Join(s.dir, markerName))
		}
		if locErr == nil {
			s.lock.Alone(func() { removeLeftovers(cur) })
		}
		return StartAction{}
	}
	if locErr != nil || m.Cur != cur {
		// Another copy's: never act on its paths. Its update may still be
		// handing over (its old copy waits for the new one), so the marker
		// stays, unless its time ran out and that copy is gone.
		if _, err := os.Lstat(m.Cur); s.now().UnixMilli() > m.Deadline && errors.Is(err, os.ErrNotExist) {
			log.Printf("update: dropping the marker of another install")
			os.Remove(filepath.Join(s.dir, markerName))
		}
		return StartAction{}
	}
	result := readResult(s.dir, m.Nonce)
	// A deferred marker's deadline is the quit: no old copy waits.
	expired := m.Deferred || s.now().UnixMilli() > m.Deadline
	if s.version != m.To {
		// The old version: once it came back, what the update left goes.
		if result == resultAbandoned || result == "" && expired {
			s.lock.Alone(func() { s.finish(m, cur, cur+".failed") })
		}
		return StartAction{}
	}
	switch result {
	case resultOK:
		s.lock.Alone(func() { s.finish(m, cur, cur+".old") })
		return StartAction{}
	case resultAbandoned:
		// The old copy gave up on this one. While it runs (it holds the
		// update lock) it puts itself back: this one ends. Once it is gone
		// and this one is still here, its putting back failed: do it now,
		// or, with nothing to go back to, run this version.
		exit := true
		s.lock.Alone(func() { exit = s.putBack(m, cur) })
		return StartAction{Exit: exit}
	}
	if expired {
		// The old copy died before either side decided, or quit without
		// waiting (deferred): a second start that never came up puts the
		// old version back. A deferred one only while no other copy runs
		// (a hung new copy): never two versions on one data folder.
		m.Attempts++
		if err := writeMarker(s.dir, m); err != nil {
			log.Printf("update: %v", ErrKind(err))
		}
		if m.Attempts >= 2 && m.Deferred {
			exit, back := false, false
			if s.lock.Alone(func() {
				if decide(s.dir, m.Nonce, resultAbandoned) {
					back, exit = true, s.putBack(m, cur)
				}
			}) && back {
				return StartAction{Exit: exit}
			}
			if !back {
				log.Printf("update: v%s never came up, but another copy runs: not putting v%s back", m.To, m.From)
			}
		} else if m.Attempts >= 2 && decide(s.dir, m.Nonce, resultAbandoned) {
			return StartAction{Exit: s.putBack(m, cur)}
		}
	} else if nonce != m.Nonce && !m.Deferred {
		log.Printf("update: v%s started without the update's nonce", m.To)
	}
	return StartAction{Confirm: func() bool {
		if decide(s.dir, m.Nonce, resultOK) {
			return true
		}
		return readResult(s.dir, m.Nonce) != resultAbandoned
	}}
}

// putBack puts the old version back over cur and starts it: true when this
// copy must end. When it cannot, what the update left goes and this version
// runs on: an app that opens beats one that ends at every start.
func (s *SelfInstaller) putBack(m *updateMarker, cur string) bool {
	err := restoreOld(cur)
	if err == nil {
		if _, err := s.plat.launch(cur, ""); err != nil {
			log.Printf("update: cannot start v%s again: %v", m.From, ErrKind(err))
		}
		return true
	}
	log.Printf("update: cannot put v%s back: %v; v%s runs on", m.From, ErrKind(err), m.To)
	os.Remove(resultPath(s.dir, m.Nonce))
	os.Remove(filepath.Join(s.dir, markerName))
	return false
}

// finish removes what an ended update left: the marker, its result, its
// temporary directory and gone (the version not kept); the lock is held.
func (s *SelfInstaller) finish(m *updateMarker, cur, gone string) {
	if gone != cur+".old" && gone != cur+".failed" {
		return
	}
	if err := os.RemoveAll(gone); err != nil {
		log.Printf("update: cannot remove the old version: %s", ErrKind(err))
	}
	if m.Tmp != "" && filepath.Dir(m.Tmp) == filepath.Dir(cur) && strings.HasPrefix(filepath.Base(m.Tmp), stagePrefix) {
		os.RemoveAll(m.Tmp)
	}
	os.Remove(resultPath(s.dir, m.Nonce))
	os.Remove(filepath.Join(s.dir, markerName))
}

// removeLeftovers removes the .old and .failed copies of cur and the
// stages' temporary directories beside it (a killed process's) that no
// marker names any more.
func removeLeftovers(cur string) {
	paths := []string{cur + ".old", cur + ".failed"}
	stages, _ := filepath.Glob(filepath.Join(filepath.Dir(cur), stagePrefix+"*"))
	for _, p := range append(paths, stages...) {
		if _, err := os.Lstat(p); err == nil {
			if err := os.RemoveAll(p); err != nil {
				log.Printf("update: cannot remove a leftover file: %s", ErrKind(err))
			}
		}
	}
}

// writableDir reports whether a file can be created in dir.
func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".termote-desktop-write-")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// launchEnv is this process's environment for a copy started with nonce
// ("" for none): any nonce of its own removed.
func launchEnv(nonce string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, NonceEnv+"=") {
			env = append(env, kv)
		}
	}
	if nonce != "" {
		env = append(env, NonceEnv+"="+nonce)
	}
	return env
}

// extractOne writes the one entry named entry of the zip at zipPath to dst,
// a new file with mode, refusing a zip that holds a path escaping its top
// directory or an entry larger than limit. Nothing else of it is written.
func extractOne(zipPath, entry, dst string, mode os.FileMode, limit int64) (err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var found *zip.File
	for _, f := range zr.File {
		name := f.Name
		if strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			return fmt.Errorf("the package holds a path outside it: %q", name)
		}
		if name == entry {
			if found != nil {
				return fmt.Errorf("the package holds %s twice", entry)
			}
			found = f
		}
	}
	if found == nil || !found.Mode().IsRegular() {
		return fmt.Errorf("the package holds no %s", entry)
	}
	if found.UncompressedSize64 > uint64(limit) {
		return fmt.Errorf("%s is larger than %d bytes", entry, limit)
	}
	rc, err := found.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
		}
	}()
	n, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("%s is larger than %d bytes", entry, limit)
	}
	return err
}
