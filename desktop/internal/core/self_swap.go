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

// swapIn puts next where cur is, cur to cur.old; a failed second rename
// puts cur back at once.
func swapIn(cur, next string) error {
	old := cur + ".old"
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("cannot remove %s left from an earlier update: %w", old, err)
	}
	if err := renameFile(cur, old); err != nil {
		return err
	}
	if err := renameFile(next, cur); err != nil {
		if rerr := renameFile(old, cur); rerr != nil {
			return fmt.Errorf("%w; and putting the old version back failed: %v (rename %s to %s by hand)", err, rerr, old, cur)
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
	// BeforeSwap, when set, runs once the new version is downloaded and
	// checked, just before it replaces this one: an error stops the update
	// (the target's server no longer runs that version).
	BeforeSwap func(ctx context.Context, version string) error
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
		goos: runtime.GOOS, goarch: runtime.GOARCH, now: time.Now, wait: handoffWait,
	}
}

// Supported tells whether this copy can update itself, and why not.
func (s *SelfInstaller) Supported() (bool, string) {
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

// Handoff is a swapped update that waits for the old copy to close its
// windows (the app quits, then runs it).
type Handoff struct {
	s      *SelfInstaller
	cur    string
	marker *updateMarker
}

// Apply downloads, checks and swaps in version v, telling each step. Its
// Handoff starts the new copy once this one has closed its windows.
func (s *SelfInstaller) Apply(ctx context.Context, v string, step func(string)) (*Handoff, error) {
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
	if err := s.lock.BeginUpdate(); err != nil {
		return nil, err
	}
	h, err := s.apply(ctx, cur, v, step)
	if err != nil {
		s.lock.EndUpdate()
		return nil, err
	}
	return h, nil
}

func (s *SelfInstaller) apply(ctx context.Context, cur, v string, step func(string)) (*Handoff, error) {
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
	tmp, err := os.MkdirTemp(filepath.Dir(cur), ".termote-desktop-update-")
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
	if err := s.fetch.Download(ctx, s.fetch.assetURL(v, name), pkg, sum, packageMax); err != nil {
		return nil, fmt.Errorf("cannot download %s: %w", name, err)
	}
	step(NativeText(langOf(s.Lang), "self.doing.install"))
	next, err := s.plat.prepare(pkg, tmp, cur, v)
	if err != nil {
		return nil, err
	}
	if s.BeforeSwap != nil {
		if err := s.BeforeSwap(ctx, v); err != nil {
			return nil, err
		}
	}
	m := &updateMarker{
		Nonce: newNonce(), PID: os.Getpid(), From: s.version, To: v, Cur: cur, Tmp: tmp,
		Deadline: s.now().Add(s.wait + handoffGrace).UnixMilli(),
	}
	if err := writeMarker(s.dir, m); err != nil {
		return nil, err
	}
	if err := swapIn(cur, next); err != nil {
		os.Remove(filepath.Join(s.dir, markerName))
		return nil, fmt.Errorf("cannot replace %s: %w", cur, err)
	}
	ok = true
	return &Handoff{s: s, cur: cur, marker: m}, nil
}

// Run starts the new copy and waits for its word: it returns once the new
// copy came up, or once this one put itself back and started again. The
// caller has closed every window and stopped writing its cookies.
func (h *Handoff) Run() {
	s, m := h.s, h.marker
	s.lock.ReleaseRunning()
	proc, err := s.plat.launch(h.cur, m.Nonce)
	if err != nil {
		log.Printf("update: cannot start v%s: %v", m.To, err)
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
		log.Printf("update: cannot put v%s back: %v (rename %s.old to %s by hand)", m.From, err, h.cur, h.cur)
		return true
	}
	if _, err := s.plat.launch(h.cur, ""); err != nil {
		log.Printf("update: cannot start v%s again: %v", m.From, err)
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
// link) do not inherit it.
func UpdateNonce() string {
	if n := os.Getenv(NonceEnv); n != "" {
		os.Unsetenv(NonceEnv)
		return n
	}
	for _, a := range os.Args[1:] {
		if n, ok := strings.CutPrefix(a, nonceFlag); ok {
			return n
		}
	}
	return ""
}

// AtStart handles what an update left, before the app's windows exist:
// the new copy's word, an old copy that died, files left over.
func (s *SelfInstaller) AtStart(nonce string) StartAction {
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
			log.Printf("update: dropping the marker of %s", m.Cur)
			os.Remove(filepath.Join(s.dir, markerName))
		}
		return StartAction{}
	}
	result := readResult(s.dir, m.Nonce)
	expired := s.now().UnixMilli() > m.Deadline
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
		// The old copy died before either side decided: a second start
		// that never came up puts the old version back.
		m.Attempts++
		if err := writeMarker(s.dir, m); err != nil {
			log.Printf("update: %v", err)
		}
		if m.Attempts >= 2 && decide(s.dir, m.Nonce, resultAbandoned) {
			return StartAction{Exit: s.putBack(m, cur)}
		}
	} else if nonce != m.Nonce {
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
			log.Printf("update: cannot start v%s again: %v", m.From, err)
		}
		return true
	}
	log.Printf("update: cannot put v%s back: %v; v%s runs on", m.From, err, m.To)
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
		log.Printf("update: cannot remove %s: %v", gone, err)
	}
	if m.Tmp != "" && filepath.Dir(m.Tmp) == filepath.Dir(cur) && strings.HasPrefix(filepath.Base(m.Tmp), ".termote-desktop-update-") {
		os.RemoveAll(m.Tmp)
	}
	os.Remove(resultPath(s.dir, m.Nonce))
	os.Remove(filepath.Join(s.dir, markerName))
}

// removeLeftovers removes the .old and .failed copies of cur no marker
// names any more.
func removeLeftovers(cur string) {
	for _, p := range []string{cur + ".old", cur + ".failed"} {
		if _, err := os.Lstat(p); err == nil {
			if err := os.RemoveAll(p); err != nil {
				log.Printf("update: cannot remove %s: %v", p, err)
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
