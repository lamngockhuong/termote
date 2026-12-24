package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// worktreeSetupRuns tracks the setup, teardown and check runs, by worktree: one at
// a time in each, with its state kept as <runId>.json beside its log so it
// outlives a restart (a run still marked running then was interrupted).

// setupStopWait bounds the wait for a stopped run to end.
var setupStopWait = 10 * time.Second

var errSetupRunning = &codedError{"setup_running", "a setup, teardown or check of this worktree is still running", http.StatusConflict}

// setupRunMeta is one run's state. Worktree is a host path: the meta route
// answers it to a full client only, as the worktree list names it; the job
// ledger and the list keep a setupRunRef.
type setupRunMeta struct {
	RunID       string `json:"runId"`
	Kind        string `json:"kind"` // setup, teardown or check
	Worktree    string `json:"worktree"`
	Branch      string `json:"branch"`
	State       string `json:"state"`
	Exit        int    `json:"exit,omitempty"`
	Warnings    int    `json:"warnings"`
	HasCommands bool   `json:"hasCommands"`
	// TimeoutSec: how long the commands may run, in seconds.
	TimeoutSec int        `json:"timeoutSec,omitempty"`
	Started    time.Time  `json:"started"`
	Ended      *time.Time `json:"ended,omitempty"`
}

// ref is what the job ledger and the worktree list keep of the run: its
// state only, never a path or output.
func (m setupRunMeta) ref() *setupRunRef {
	r := &setupRunRef{RunID: m.RunID, State: m.State, Exit: m.Exit, Warnings: m.Warnings, Started: m.Started.UTC().Format(time.RFC3339)}
	if m.Ended != nil {
		r.Ended = m.Ended.UTC().Format(time.RFC3339)
	}
	return r
}

// setupRunRef is a run's state as the job ledger keeps it and every role
// reads it.
type setupRunRef struct {
	RunID    string `json:"runId"`
	State    string `json:"state"`
	Exit     int    `json:"exit,omitempty"`
	Warnings int    `json:"warnings,omitempty"`
	Started  string `json:"started,omitempty"`
	Ended    string `json:"ended,omitempty"`
}

// setupRunSpec is what a run does: prepare (the copies and links, nil for
// teardown) runs before start returns and says how many items it refused;
// then the commands run in the background.
type setupRunSpec struct {
	// ID: the run's id, made by the caller (newSetupRunID); "" makes one.
	ID       string
	Kind     string
	Worktree string
	Branch   string
	Main     string
	Commands []string
	Timeout  time.Duration
	// Header: lines for the log's start (the Herdr plugin's warning).
	Header  []string
	Prepare func(log io.Writer) (warnings int)
	// Wait, for a job's check: waits, in the background and before Timeout
	// counts, until the commands may run. It calls begin right before it
	// returns; false: the run was stopped, or its wait was ended
	// (stopWaiting). nil ends the run as stopped, no command run.
	Wait func(ctx context.Context, log io.Writer, begin func() bool) setupSlot
}

// setupSlot is what a run waited for, held until its last command ended.
type setupSlot interface {
	environ([]string) []string
	run(ctx context.Context, dir string, env []string, line string, log io.Writer) (int, error)
	close()
}

type setupRun struct {
	key    string
	meta   setupRunMeta
	cancel context.CancelFunc
	done   chan struct{}
	// waiting: its Wait has not begun the commands; under the registry's mu
	waiting bool
}

type worktreeSetupRuns struct {
	dir string
	now func() time.Time
	env func() []string

	mu     sync.Mutex
	active map[string]*setupRun // by worktree key
	// noChecks: the worktree keys where no check starts now, one for each call
	// of keepChecksOut that is not over.
	noChecks []string
	byID     map[string]setupRunMeta
	// latest: the newest run of each worktree key and kind
	latest map[string]setupRunMeta
	// onChange is told of each run's start and end (the job ledger).
	onChange func(setupRunMeta)
	wg       sync.WaitGroup
	closed   bool
}

// newWorktreeSetupRuns keeps runs in dir (made 0700), reading what earlier
// runs left; one still marked running is interrupted.
func newWorktreeSetupRuns(dir string) (*worktreeSetupRuns, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, err
	}
	s := &worktreeSetupRuns{dir: dir, now: time.Now, env: terminalEnv,
		active: map[string]*setupRun{}, byID: map[string]setupRunMeta{}, latest: map[string]setupRunMeta{}}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !setupRunIDRe.MatchString(id) || !e.Type().IsRegular() {
			continue
		}
		m, err := s.readMeta(id)
		if err != nil {
			continue
		}
		if m.State == setupRunning {
			m.State = setupInterrupted
			if fi, err := e.Info(); err == nil {
				t := fi.ModTime()
				m.Ended = &t
			}
			s.writeMeta(m)
		}
		s.index(setupRunKey(m.Worktree), m)
	}
	return s, nil
}

func (s *worktreeSetupRuns) readMeta(id string) (setupRunMeta, error) {
	data, err := readStateFile(filepath.Join(s.dir, id+".json"))
	if err != nil {
		return setupRunMeta{}, err
	}
	var m setupRunMeta
	if err := json.Unmarshal(data, &m); err != nil || m.RunID != id {
		return setupRunMeta{}, errors.New("corrupt run meta")
	}
	return m, nil
}

func (s *worktreeSetupRuns) writeMeta(m setupRunMeta) {
	data, err := json.Marshal(m)
	if err == nil {
		err = writeStateFile("worktree setup", s.dir, "run", filepath.Join(s.dir, m.RunID+".json"), data, false)
	}
	if err != nil {
		log.Printf("worktree setup: run %s: %v", m.RunID, err)
	}
}

// setupRunKey is a worktree's key: its real path, or the path as given
// when it is gone.
func setupRunKey(path string) string {
	if k, err := worktreeSetupKey(path); err == nil {
		return k
	}
	return filepath.Clean(path)
}

func latestKey(key, kind string) string {
	if foldPaths() {
		key = strings.ToLower(key)
	}
	return kind + "\x00" + key
}

// index records m as the newest of its worktree (key) and kind unless a newer
// run is recorded; under mu, or before the registry is shared. The key is read
// before mu is taken, here as everywhere: its disk may not answer, and the
// ledger waits for mu as a check begins.
func (s *worktreeSetupRuns) index(key string, m setupRunMeta) {
	s.byID[m.RunID] = m
	k := latestKey(key, m.Kind)
	if cur, ok := s.latest[k]; !ok || cur.RunID == m.RunID || !cur.Started.After(m.Started) {
		s.latest[k] = m
	}
}

// activeLocked is the run going on in the worktree key, if any.
func (s *worktreeSetupRuns) activeLocked(key string) *setupRun {
	for k, r := range s.active {
		if sameSetupKey(k, key) {
			return r
		}
	}
	return nil
}

// keepChecksOut keeps the worktree for a setup or a teardown that is about to
// start: until over is called, start refuses a check there.
func (s *worktreeSetupRuns) keepChecksOut(path string) (over func()) {
	key := setupRunKey(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noChecks = append(s.noChecks, key)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		i := slices.Index(s.noChecks, key)
		s.noChecks = slices.Delete(s.noChecks, i, i+1)
	}
}

// start runs spec: errSetupRunning while another run of the worktree goes
// on, or a check is kept out of it. Prepare runs before it returns; the commands after, in the
// background.
func (s *worktreeSetupRuns) start(spec setupRunSpec) (setupRunMeta, error) {
	key := setupRunKey(spec.Worktree)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return setupRunMeta{}, errors.New("the server is stopping")
	}
	if s.activeLocked(key) != nil || spec.Kind == "check" &&
		slices.ContainsFunc(s.noChecks, func(k string) bool { return sameSetupKey(k, key) }) {
		s.mu.Unlock()
		return setupRunMeta{}, errSetupRunning
	}
	id := cmp.Or(spec.ID, newSetupRunID())
	ctx, cancel := context.WithCancel(context.Background())
	r := &setupRun{key: key, cancel: cancel, done: make(chan struct{}), waiting: spec.Wait != nil,
		meta: setupRunMeta{RunID: id, Kind: spec.Kind, Worktree: spec.Worktree, Branch: spec.Branch, State: setupRunning,
			HasCommands: len(spec.Commands) > 0, TimeoutSec: int(spec.Timeout / time.Second), Started: s.now().UTC().Round(0)}}
	s.active[key] = r
	s.wg.Add(1)
	s.mu.Unlock()

	pruneSetupLogs(s.dir, s.now(), s.isActive)
	lg, err := createSetupLog(s.dir, id)
	if err != nil {
		s.finish(r, nil, "", 0)
		s.wg.Done()
		return setupRunMeta{}, err
	}
	env := setupEnv(s.env(), setupVars{Branch: spec.Branch, Path: spec.Worktree, RepoPath: spec.Main})
	fmt.Fprintf(lg, "Termote worktree %s, %s\n", spec.Kind, r.meta.Started.Local().Format(time.RFC3339))
	fmt.Fprintf(lg, "branch: %s\nworktree: %s\nPATH: %s\n", plainText(spec.Branch), plainText(spec.Worktree), plainText(setupEnvPath(env)))
	for _, h := range spec.Header {
		fmt.Fprintf(lg, "%s\n", h)
	}
	warnings := 0
	if spec.Prepare != nil {
		warnings = spec.Prepare(lg)
	}
	indexed := setupRunKey(spec.Worktree)
	s.mu.Lock()
	r.meta.Warnings = warnings
	meta := r.meta
	s.index(indexed, meta)
	s.mu.Unlock()
	s.writeMeta(meta)
	s.changed(meta)
	go func() {
		defer s.wg.Done()
		state, exit := setupOK, 0
		run, slot := setupRunner(runSetupCommand), setupSlot(nil)
		if spec.Wait != nil {
			if slot = spec.Wait(ctx, lg, func() bool { return s.begin(ctx, r) }); slot != nil {
				run, env = slot.run, slot.environ(env)
			}
		}
		switch {
		case spec.Wait != nil && slot == nil:
			state = setupStopped
		case len(spec.Commands) > 0:
			tctx, tcancel := context.WithTimeout(ctx, spec.Timeout)
			state, exit = runSetupCommands(tctx, run, spec.Worktree, env, spec.Commands, lg)
			tcancel()
		default:
			fmt.Fprintln(lg, "\nno commands")
		}
		if slot != nil {
			slot.close()
		}
		fmt.Fprintf(lg, "\n[%s]\n", state)
		lg.Close()
		s.finish(r, lg, state, exit)
	}()
	return meta, nil
}

// begin ends r's wait, unless r was stopped first: from here on stopWaiting
// leaves it alone.
func (s *worktreeSetupRuns) begin(ctx context.Context, r *setupRun) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	r.waiting = false
	return true
}

// finish records the end of r, with state and exit; lg nil: the run never
// started (its log could not be made), so nothing is recorded. The end is
// written to disk first, then shown in one step: get, running, latestRun
// and the rerun guard see the run going on until all of them see it ended.
func (s *worktreeSetupRuns) finish(r *setupRun, lg *setupLog, state string, exit int) {
	var meta setupRunMeta
	var key string
	if lg != nil {
		s.mu.Lock()
		meta = r.meta
		s.mu.Unlock()
		t := s.now().UTC().Round(0)
		meta.State, meta.Exit, meta.Ended = state, exit, &t
		s.writeMeta(meta)
		key = setupRunKey(meta.Worktree)
	}
	s.mu.Lock()
	if lg != nil {
		r.meta = meta
		s.index(key, meta)
	}
	delete(s.active, r.key)
	s.mu.Unlock()
	r.cancel()
	close(r.done)
	if lg != nil {
		s.changed(meta)
	}
}

func (s *worktreeSetupRuns) changed(m setupRunMeta) {
	s.mu.Lock()
	fn := s.onChange
	s.mu.Unlock()
	if fn != nil {
		fn(m)
	}
}

func (s *worktreeSetupRuns) setOnChange(fn func(setupRunMeta)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onChange = fn
}

func (s *worktreeSetupRuns) isActive(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.active {
		if r.meta.RunID == id {
			return true
		}
	}
	return false
}

// running is the run going on in the worktree, if any.
func (s *worktreeSetupRuns) running(path string) (setupRunMeta, bool) {
	key := setupRunKey(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.activeLocked(key); r != nil {
		return r.meta, true
	}
	return setupRunMeta{}, false
}

// stop cancels the run going on in the worktree and waits, at most
// setupStopWait, for it to end.
func (s *worktreeSetupRuns) stop(path string) { s.stopKind(path) }

// stopKind is stop for a run of one of kinds only (none named: any).
func (s *worktreeSetupRuns) stopKind(path string, kinds ...string) (begun bool) {
	key := setupRunKey(path)
	s.mu.Lock()
	r := s.activeLocked(key)
	// r.meta is written under s.mu as the run ends (finish): read it here.
	var runKind, runID string
	if r != nil {
		runKind, runID, begun = r.meta.Kind, r.meta.RunID, !r.waiting
	}
	s.mu.Unlock()
	if r == nil || len(kinds) > 0 && !slices.Contains(kinds, runKind) {
		return false
	}
	r.cancel()
	r.ended(runID)
	return begun
}

// ended waits, at most setupStopWait, for r (run id), just cancelled.
func (r *setupRun) ended(id string) {
	select {
	case <-r.done:
	case <-time.After(setupStopWait):
		log.Printf("worktree setup: run %s still going after %s", id, setupStopWait)
	}
}

// stopWaiting is stop for a run whose commands have not begun: they never do.
// One whose commands run goes on.
func (s *worktreeSetupRuns) stopWaiting(path string) {
	key := setupRunKey(path)
	s.mu.Lock()
	r := s.activeLocked(key)
	if r == nil || !r.waiting {
		s.mu.Unlock()
		return
	}
	r.cancel()
	id := r.meta.RunID
	s.mu.Unlock()
	r.ended(id)
}

// stopRun cancels run id, if it still goes on, wherever its worktree is now.
func (s *worktreeSetupRuns) stopRun(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.active {
		if r.meta.RunID == id {
			r.cancel()
			return
		}
	}
}

// latestRun is the newest run of kind in the worktree.
func (s *worktreeSetupRuns) latestRun(path, kind string) (setupRunMeta, bool) {
	key := setupRunKey(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.latest[latestKey(key, kind)]
	return m, ok
}

// get is run id's state.
func (s *worktreeSetupRuns) get(id string) (setupRunMeta, bool) {
	if !setupRunIDRe.MatchString(id) {
		return setupRunMeta{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.active {
		if r.meta.RunID == id {
			return r.meta, true
		}
	}
	m, ok := s.byID[id]
	return m, ok
}

// wait waits for run id to end, or ctx to; it returns the run's state then.
func (s *worktreeSetupRuns) wait(ctx context.Context, id string) setupRunMeta {
	s.mu.Lock()
	var r *setupRun
	for _, a := range s.active {
		if a.meta.RunID == id {
			r = a
		}
	}
	s.mu.Unlock()
	if r != nil {
		select {
		case <-r.done:
		case <-ctx.Done():
		}
	}
	m, _ := s.get(id)
	return m
}

// openLog opens run id's log, through a root on the logs dir.
func (s *worktreeSetupRuns) openLog(id string) (*os.File, error) {
	if !setupRunIDRe.MatchString(id) {
		return nil, os.ErrNotExist
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fi, err := root.Lstat(id + ".log")
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	return root.Open(id + ".log")
}

// stopAll stops every run and waits for them, as the server stops, so no
// command outlives it.
func (s *worktreeSetupRuns) stopAll() {
	s.mu.Lock()
	s.closed = true
	for _, r := range s.active {
		r.cancel()
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(setupStopWait + setupKillWait):
	}
}
