package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// worktreeSetup ties the setup store and the run registry to the worktree
// routes and job finish: a worktree Termote makes gets its copies, links
// and setup commands; one Termote removes runs its teardown commands first.
type worktreeSetup struct {
	store *worktreeSetupStore
	runs  *worktreeSetupRuns
	herdr *herdrPluginProbe // nil but on Herdr
}

// mainCheckout is the main checkout in a list of a repository's worktrees:
// its one entry that is not linked, else the root the backend named.
func mainCheckout(list WorktreeList) string {
	for _, wt := range list.Worktrees {
		if !wt.Linked && wt.Path != "" {
			return wt.Path
		}
	}
	return list.RepoRoot
}

// setupRepo is a repository as the setup keys it.
type setupRepo struct {
	Key  string // the main checkout's real path
	Main string // the main checkout as the backend listed it
	Name string
	List WorktreeList
}

// repoFor is the repository of group id, from the backend's own list: no
// route takes a path. errWorktreeNotGit when the list names no main
// checkout, or it is gone.
func repoFor(ctx context.Context, wm worktreeMux, id string) (setupRepo, error) {
	lctx, cancel := context.WithTimeout(ctx, worktreeCallTimeout)
	defer cancel()
	list, err := wm.ListWorktrees(lctx, id)
	if err != nil {
		return setupRepo{}, listFailure(err)
	}
	main := mainCheckout(list)
	if main == "" {
		return setupRepo{}, errWorktreeNotGit
	}
	key, err := worktreeSetupKey(main)
	if err != nil {
		log.Printf("worktree setup: main checkout of %s: %v", id, err)
		return setupRepo{}, errWorktreeNotGit
	}
	name := list.RepoName
	if name == "" {
		name = filepath.Base(key)
	}
	return setupRepo{Key: key, Main: main, Name: name, List: list}, nil
}

// entry is the repository's setup, nil for none (or no store).
func (s *worktreeSetup) entry(repo setupRepo) *worktreeSetupEntry {
	if s == nil || s.store == nil {
		return nil
	}
	e, _ := s.store.get(repo.Key)
	return e
}

// symlinks is the symlink list of the setup of the repository whose main
// checkout is main, nil for none.
func (s *worktreeSetup) symlinks(main string) []string {
	if s == nil || s.store == nil {
		return nil
	}
	key, err := worktreeSetupKey(main)
	if err != nil {
		return nil
	}
	if e, _ := s.store.get(key); e != nil {
		return e.Symlink
	}
	return nil
}

// copies are the files the setup of the repository whose main checkout is
// main copies into a new worktree.
func (s *worktreeSetup) copies(main string) []string {
	if s == nil || s.store == nil {
		return nil
	}
	key, err := worktreeSetupKey(main)
	if err != nil {
		return nil
	}
	if e, _ := s.store.get(key); e != nil {
		return e.Copy
	}
	return nil
}

// startSetup copies and links into the worktree at wt (before it returns:
// the caller holds the worktree slot) and starts the setup commands in the
// background. nil without a setup for the repository.
func (s *worktreeSetup) startSetup(ctx context.Context, repo setupRepo, wt, branch string) (*setupRunMeta, error) {
	e := s.entry(repo)
	if e == nil || len(e.Copy) == 0 && len(e.Symlink) == 0 && len(e.Setup) == 0 {
		return nil, nil
	}
	timeout, _ := e.timeouts()
	cfg := e.worktreeSetupConfig
	m, err := s.runs.start(setupRunSpec{
		Kind: "setup", Worktree: wt, Branch: branch, Main: repo.Main, Commands: cfg.Setup, Timeout: timeout,
		Header: s.herdr.state(ctx, repo.Main).logLines(),
		Prepare: func(w io.Writer) int {
			warnings := 0
			for _, r := range append(copySetupFiles(repo.Main, wt, cfg.Copy, w), linkSetupItems(repo.Main, wt, cfg.Symlink, w)...) {
				if r.State == "refused" {
					warnings++
				}
			}
			return warnings
		},
	})
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// errCheckMissing: a job's check is to run, and its repository has none now.
var errCheckMissing = &codedError{"check_missing", "this repository has no check commands", http.StatusConflict}

// checkSetup is the setup of the repository whose main checkout is main when
// it has check commands.
func (s *worktreeSetup) checkSetup(main string) (setupRepo, *worktreeSetupEntry, bool) {
	if s == nil || s.runs == nil || main == "" {
		return setupRepo{}, nil, false
	}
	key, err := worktreeSetupKey(main)
	if err != nil {
		return setupRepo{}, nil, false
	}
	repo := setupRepo{Key: key, Main: main, Name: filepath.Base(key)}
	e := s.entry(repo)
	return repo, e, e != nil && len(e.Check) > 0
}

// checkSum is the digest of the check of the repository whose main checkout
// is main, "" without one.
func (s *worktreeSetup) checkSum(main string) string {
	if _, e, ok := s.checkSetup(main); ok {
		return e.checkSum()
	}
	return ""
}

// startCheck starts the check commands of the repository whose main
// checkout is main in its worktree at wt, in the background, only while they
// are still the ones of sum (the digest the user approved): nothing is
// copied or linked. errCheckMissing when they are not, or there are none;
// errSetupRunning while another run of the worktree goes on. The run gets
// id, which its caller recorded first (newSetupRunID); wait is its
// setupRunSpec.Wait, nil for none.
func (s *worktreeSetup) startCheck(id, main, wt, branch, sum string, wait func(context.Context, io.Writer, func() bool) setupSlot) (setupRunMeta, error) {
	repo, e, ok := s.checkSetup(main)
	if !ok || e.checkSum() != sum {
		return setupRunMeta{}, errCheckMissing
	}
	return s.runs.start(setupRunSpec{ID: id, Kind: "check", Worktree: wt, Branch: branch, Main: repo.Main,
		Commands: e.Check, Timeout: e.checkTimeout(), Wait: wait})
}

// teardown stops a setup or a check still running in the worktree at wt, then runs
// the teardown commands there and waits for them, at most the setup's
// teardown timeout. nil when there is nothing to run (no teardown, or the
// worktree is gone), or once still, asked right before they start, says no
// (nil: not asked). Its failure never keeps the worktree. touched: commands began
// there, or some that had begun were stopped, so the worktree may not be whole.
func (s *worktreeSetup) teardown(ctx context.Context, repo setupRepo, wt, branch string, still func() bool) (run *setupRunMeta, touched bool) {
	if s == nil || s.runs == nil {
		return nil, false
	}
	// Another remove's teardown going on there is waited for, never cut
	// short; a setup or a check still running stops.
	if m, ok := s.runs.running(wt); ok && m.Kind == "teardown" {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(m.TimeoutSec)*time.Second+setupKillWait+setupStopWait)
		defer cancel()
		done := s.runs.wait(wctx, m.RunID)
		return &done, true
	}
	defer s.runs.keepChecksOut(wt)()
	touched = s.runs.stopKind(wt, "setup", "check")
	e := s.entry(repo)
	if e == nil || len(e.Teardown) == 0 {
		return nil, touched
	}
	if fi, err := os.Stat(wt); err != nil || !fi.IsDir() {
		return nil, touched
	}
	_, timeout := e.timeouts()
	header := s.herdr.state(ctx, repo.Main).logLines()
	if still != nil && !still() {
		return nil, touched
	}
	m, err := s.runs.start(setupRunSpec{Kind: "teardown", Worktree: wt, Branch: branch, Main: repo.Main,
		Commands: e.Teardown, Timeout: timeout, Header: header})
	if err != nil {
		log.Printf("worktree teardown in %s: %v", filepath.Base(wt), err)
		return nil, touched
	}
	// Bounded by the run's own timeout, plus the time to end it.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout+setupKillWait+setupStopWait)
	defer cancel()
	done := s.runs.wait(wctx, m.RunID)
	return &done, true
}

// teardownTimeout is how long a teardown of the repository may take, 0 when
// it has none: the routes extend their deadlines by it.
func (s *worktreeSetup) teardownTimeout(repo setupRepo) time.Duration {
	e := s.entry(repo)
	if e == nil || len(e.Teardown) == 0 {
		return 0
	}
	_, t := e.timeouts()
	return t + setupKillWait + setupStopWait
}

// latestRef is the newest run of kind in the worktree at wt, as a ref.
func (s *worktreeSetup) latestRef(wt, kind string) *setupRunRef {
	if s == nil || s.runs == nil || wt == "" {
		return nil
	}
	if m, ok := s.runs.latestRun(wt, kind); ok {
		return m.ref()
	}
	return nil
}

// linkedWorktree finds branch's linked worktree in list.
func linkedWorktree(list WorktreeList, branch string) (Worktree, bool) {
	for _, wt := range list.Worktrees {
		if wt.Linked && wt.Branch == branch && wt.Path != "" {
			return wt, true
		}
	}
	return Worktree{}, false
}

// newServeWorktreeSetup opens the store and the runs under dir; nil when
// dir is empty or cannot hold them (the feature is off, logged).
func newServeWorktreeSetup(dir string, m Mux) *worktreeSetup {
	if dir == "" {
		return nil
	}
	store, err := newWorktreeSetupStore(dir)
	if err != nil {
		log.Printf("worktree setup disabled: %v", err)
		return nil
	}
	runs, err := newWorktreeSetupRuns(filepath.Join(dir, "logs"))
	if err != nil {
		log.Printf("worktree setup disabled: %v", err)
		return nil
	}
	s := &worktreeSetup{store: store, runs: runs}
	if h, ok := m.(*herdrMux); ok && h.rpc != nil {
		s.herdr = newHerdrPluginProbe(h.rpc.socket)
	}
	return s
}

// finishTeardown runs the teardown of job j's worktree before job finish
// removes it; plan.tree.repo names its main checkout. touched as teardown says.
func (a *agentAPI) finishTeardown(ctx context.Context, w http.ResponseWriter, j job, plan finishPlan, still func() bool) (touched bool) {
	// A review worktree of the old trigger kind holds a pull request's
	// author's code: no command of the user's setup ever runs there.
	if a.setup == nil || j.Worktree == nil || j.Worktree.Dir == "" || inLegacyPRTrees(a.home, j.Worktree.Dir) {
		return false
	}
	main := plan.tree.repo.Main
	key, err := worktreeSetupKey(main)
	if err != nil {
		return false
	}
	repo := setupRepo{Key: key, Main: main, Name: filepath.Base(key)}
	if t := a.setup.teardownTimeout(repo); t > 0 && w != nil {
		// Fails only on a writer without a connection (tests).
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(t + agentRequestMost + muxTimeout))
	}
	_, touched = a.setup.teardown(ctx, repo, j.Worktree.Dir, j.Worktree.Branch, still)
	return touched
}

// setupRunChanged writes a run's state into every job whose worktree it ran
// in: a setup into its worktree, a teardown as the job's teardown. A check
// is never the worktree's setup.
func (a *agentAPI) setupRunChanged(m setupRunMeta) {
	if a.jobs == nil || m.Kind != "setup" && m.Kind != "teardown" {
		return
	}
	list, readOnly := a.jobs.jobs()
	if readOnly {
		return
	}
	ref := m.ref()
	for _, j := range list {
		if j.Worktree == nil || j.Worktree.Dir == "" || !sameDirPath(j.Worktree.Dir, m.Worktree) && !sameSetupKey(setupRunKey(j.Worktree.Dir), setupRunKey(m.Worktree)) {
			continue
		}
		if _, err := a.jobs.update(j.ID, "", func(j *job) error {
			if j.Worktree == nil {
				return nil
			}
			if m.Kind == "teardown" {
				j.Teardown = ref
			} else {
				j.Worktree.Setup = ref
			}
			return nil
		}); err != nil {
			log.Printf("worktree setup: job %s: %v", j.ID, err)
		}
	}
}

// stopSetup stops a setup or a check running in the worktree at wt, as a remove holds
// the slot: one a rerun started after the teardown never runs on in a
// removed folder.
func (s *worktreeSetup) stopSetup(wt string) (begun bool) {
	return s != nil && s.runs != nil && wt != "" && s.runs.stopKind(wt, "setup", "check")
}
