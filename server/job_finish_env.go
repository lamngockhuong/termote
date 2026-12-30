package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

// The ignored .env* files of a job's worktree, which a remove deletes and
// nothing makes again (job finish, job_finish.go). One that is the same,
// byte for byte, as the file at the same path in the repository's main
// checkout loses nothing and does not hold the remove back. The others are
// named, never read out: a finish from the CLI is refused with their names
// (finish_worktree_env), and the user may confirm their removal in the PWA
// (POST /api/mux/jobs/{id}/finish/env), which runs the finish the CLI asked
// for with those names allowed. A finish refused over the other tabs of the
// worktree's workspace (finish_tabs_open, job_finish_tabs.go) waits the
// same way, with the env files it would lose too, so one confirm answers
// both. Only a browser that may give a grant confirms (canGrant): never
// the local socket an agent uses, nor another Termote's CLI; a browser
// signed in on another Termote that reaches this machine does. A file's
// contents never leave this file:
// no log, answer, error or ledger line.
//
// git names one more thing in that list: a repository of its own in a folder
// git ignores (a clone, a demo, another linked worktree), whatever the
// pathspec, as its folder with a slash at the end. A remove deletes its
// files and any history stored in it (a linked worktree's stays in its own
// repository), git's status does not show it, and git does not say what it
// holds, a .env file included. It counts as something a remove loses, always,
// and is named as what it is (envRepo).

const (
	// maxEnvCompare: a file larger than this is never compared and counts
	// as one a remove may lose.
	maxEnvCompare = 8 << 20
	// maxEnvNames: more files than this are not named one by one, and
	// cannot be confirmed in the PWA.
	maxEnvNames = 200
	// envNamesShown: the names a refusal's message spells out.
	envNamesShown = 10
	// finishEnvBody bounds a confirm.
	finishEnvBody = 64 << 10
)

var (
	errFinishEnvPWAOnly = &codedError{"finish_env_pwa_only",
		"a finish waiting for the user is confirmed in the PWA, signed in with the password or a paired device", http.StatusForbidden}
	errFinishEnvNone = &codedError{"finish_env_none",
		"no finish waits for the user's confirm: the orchestrator runs it again", http.StatusConflict}
	errFinishEnvChanged = &codedError{"finish_env_changed",
		"the tabs, .env files or repositories to confirm changed: read the job again", http.StatusConflict}
)

// envList reads the NUL-separated names git listed: a list cut short drops
// its last, partial name and reports cut.
func envList(out []byte, truncated bool) (names []string, cut bool) {
	parts := strings.Split(string(out), "\x00")
	if truncated {
		parts, cut = parts[:len(parts)-1], true
	}
	for _, p := range parts {
		if p != "" {
			names = append(names, p)
		}
	}
	return names, cut
}

// envRepo: name, as git listed it, is the folder of a repository of its own,
// not a file. The slash is the only mark of it, kept in every answer: the PWA
// tells the two apart by it, and an older one still confirms the name.
func envRepo(name string) bool { return strings.HasSuffix(name, "/") }

// splitEnvNames parts the names a remove loses into .env files and
// repositories.
func splitEnvNames(names []string) (files, repos []string) {
	for _, n := range names {
		if envRepo(n) {
			repos = append(repos, n)
		} else {
			files = append(files, n)
		}
	}
	return files, repos
}

// envLost is the names among names a remove of the worktree at top may
// lose: all of them when the repository has no main checkout here. A
// repository is always one: it is never compared with the main checkout's.
func envLost(top, main string, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	if main == "" || sameAllowPath(main, top) {
		return names
	}
	wt, err := os.OpenRoot(top)
	if err != nil {
		return names
	}
	defer wt.Close()
	mr, err := os.OpenRoot(main)
	if err != nil {
		return names
	}
	defer mr.Close()
	var lost []string
	for _, n := range names {
		if envRepo(n) || !envSameAsMain(wt, mr, n) {
			lost = append(lost, n)
		}
	}
	return lost
}

// envSameAsMain: name, a path git listed relative to the worktree's top,
// is a regular file there and at the same path in the main checkout, no
// symlink on the way on either side, of the same size and bytes.
func envSameAsMain(wt, main *os.Root, name string) bool {
	rel := filepath.FromSlash(name)
	a, ok := envRegular(wt, rel)
	if !ok {
		return false
	}
	b, ok := envRegular(main, rel)
	if !ok || a.Size() != b.Size() || a.Size() > maxEnvCompare {
		return false
	}
	fa, err := envOpen(wt, rel, a)
	if err != nil {
		return false
	}
	defer fa.Close()
	fb, err := envOpen(main, rel, b)
	if err != nil {
		return false
	}
	defer fb.Close()
	return sameReaders(fa, fb, a.Size())
}

// envRegular is rel's info when every folder on its way is a folder and rel
// a regular file, none of them a symlink.
func envRegular(r *os.Root, rel string) (fs.FileInfo, bool) {
	parts := strings.Split(rel, string(filepath.Separator))
	for i := range parts {
		p := filepath.Join(parts[:i+1]...)
		fi, err := r.Lstat(p)
		switch {
		case err != nil:
			return nil, false
		case i < len(parts)-1 && !fi.IsDir():
			return nil, false
		case i == len(parts)-1:
			return fi, fi.Mode().IsRegular()
		}
	}
	return nil, false
}

// envOpen opens rel, refused when it is no longer the file Lstat read.
func envOpen(r *os.Root, rel string, want fs.FileInfo) (*os.File, error) {
	f, err := r.Open(rel)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !os.SameFile(fi, want) {
		f.Close()
		return nil, errors.New("file changed")
	}
	return f, nil
}

// sameReaders reads size bytes from each and reports whether they match.
func sameReaders(a, b io.Reader, size int64) bool {
	const chunk = 64 << 10
	ba, bb := make([]byte, chunk), make([]byte, chunk)
	for size > 0 {
		n := int(min(size, chunk))
		if _, err := io.ReadFull(a, ba[:n]); err != nil {
			return false
		}
		if _, err := io.ReadFull(b, bb[:n]); err != nil {
			return false
		}
		if !bytes.Equal(ba[:n], bb[:n]) {
			return false
		}
		size -= int64(n)
	}
	return true
}

// envRefusal refuses a remove over ignored .env files and repositories it
// may lose, named (never read). cut: too many, or a list cut short, to name
// them all.
type envRefusal struct {
	files []string
	cut   bool
}

func (e *envRefusal) Error() string {
	files, repos := splitEnvNames(e.files)
	var parts []string
	if len(files) > 0 || len(repos) == 0 {
		parts = append(parts, "the worktree holds "+e.count(files, ".env file", ".env files")+
			" git ignores and the main checkout does not hold the same, which a remove deletes"+e.list(files))
	}
	if len(repos) > 0 {
		parts = append(parts, "the worktree holds "+e.count(repos, "git repository of its own", "git repositories of their own")+
			" in ignored folders, which a remove deletes: their files, and any git history stored inside "+
			"the deleted folder, commits never pushed included"+e.list(repos)+
			"; Termote does not look inside")
	}
	msg := strings.Join(parts, "; ")
	if e.cut {
		return msg + "; too many to confirm in the PWA"
	}
	return msg + "; the user can confirm their removal in the PWA"
}

// count says how many names there are; a cut list holds at least that many.
func (e *envRefusal) count(names []string, one, many string) string {
	what := many
	if len(names) == 1 {
		what = one
	}
	n := fmt.Sprintf("%d %s", len(names), what)
	if e.cut {
		n = "at least " + n
	}
	return n
}

// list spells names out in brackets, the first envNamesShown of them.
func (e *envRefusal) list(names []string) string {
	if len(names) == 0 {
		return ""
	}
	shown := names[:min(len(names), envNamesShown)]
	list := strings.Join(shown, ", ")
	if len(shown) < len(names) || e.cut {
		list += ", ..."
	}
	return " (" + list + ")"
}

// confirmable: the PWA may confirm these files.
func (e *envRefusal) confirmable() bool { return !e.cut && len(e.files) > 0 }

// envAllowed: every file a remove may lose is one the user confirmed.
func envAllowed(tree finishTree, ok []string) bool {
	if tree.envCut || len(ok) == 0 {
		return false
	}
	for _, f := range tree.envLost {
		if !slices.Contains(ok, f) {
			return false
		}
	}
	return true
}

// finishEnvAsk is a finish refused over .env files or other tabs, waiting
// for the user's confirm in the PWA: what the CLI asked, the files' names
// and the tabs.
type finishEnvAsk struct {
	by    string
	close bool
	// closeTabs: the tabs the CLI confirmed, closed with the remove, when
	// the ask is over files alone.
	closeTabs []string
	files     []string
	// tabs: the other tabs to confirm, which close with the remove.
	tabs []finishTab
	at   time.Time
	// user, agentShown, readTS: the user asked for the finish in the PWA,
	// and what they were shown of the agent (jobFinishInput).
	user       bool
	agentShown bool
	readTS     string
	// agent: the job's agent when it was asked for, which the user's yes is
	// about.
	agent *jobAgent
	// id names this request to the PWA, so a yes is for the one it showed
	// and no other that took its place.
	id string
}

// same: b asks for exactly what a does.
func (a finishEnvAsk) same(b finishEnvAsk) bool {
	return a.by == b.by && a.close == b.close && a.user == b.user && a.agentShown == b.agentShown && a.readTS == b.readTS && reflect.DeepEqual(a.agent, b.agent) &&
		sameEnvNames(a.closeTabs, b.closeTabs) && sameEnvNames(a.files, b.files) && sameEnvNames(tabKeys(a.tabs), tabKeys(b.tabs))
}

// closing is the tab keys the confirmed finish closes.
func (a finishEnvAsk) closing() []string {
	if len(a.tabs) > 0 {
		return tabKeys(a.tabs)
	}
	return a.closeTabs
}

// finishEnvAsks are the finishes waiting for a confirm, by job id: in
// memory only, so a server that restarts forgets them (the orchestrator
// runs the finish again).
type finishEnvAsks struct {
	mu   sync.Mutex
	asks map[string]finishEnvAsk
}

// set makes a the finish of job id that waits, with an id of its own unless
// the same request waits already.
func (s *finishEnvAsks) set(id string, a finishEnvAsk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asks == nil {
		s.asks = map[string]finishEnvAsk{}
	}
	if old, ok := s.asks[id]; ok && old.same(a) {
		a.id = old.id
	} else {
		a.id = rand.Text()
	}
	s.asks[id] = a
}

func (s *finishEnvAsks) get(id string) (finishEnvAsk, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.asks[id]
	return a, ok
}

func (s *finishEnvAsks) drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.asks, id)
}

// dropAsk drops the finish of job id that waits if it is still request ask.
func (s *finishEnvAsks) dropAsk(id, ask string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asks[id].id == ask {
		delete(s.asks, id)
	}
}

// jobEnvConfirm is what a full client is shown of a finish waiting for its
// confirm: the files' names, the tabs and when it was refused.
type jobEnvConfirm struct {
	// ID is what the confirm names (finishEnvInput).
	ID    string      `json:"id"`
	Files []string    `json:"files"`
	Tabs  []finishTab `json:"tabs"`
	At    string      `json:"at"`
	// User: the user started this finish in the PWA, not an orchestrator.
	User bool `json:"user,omitempty"`
}

func (s *finishEnvAsks) view(id string) *jobEnvConfirm {
	a, ok := s.get(id)
	if !ok {
		return nil
	}
	return &jobEnvConfirm{ID: a.id, Files: append([]string{}, a.files...), Tabs: append([]finishTab{}, a.tabs...),
		At: a.at.UTC().Format(activityTimeFormat), User: a.user}
}

// finishEnvInput is a confirm: the job as the user read it, the request
// shown to them, and its names and tab keys. A PWA older than ID sends none,
// which only an orchestrator's request takes.
type finishEnvInput struct {
	ID      string   `json:"id"`
	Updated string   `json:"updated"`
	Files   []string `json:"files"`
	Tabs    []string `json:"tabs"`
}

// handleFinishEnv runs, on the user's confirm (POST), the finish the
// orchestrator asked for, the ignored .env files and other tabs it was
// refused over allowed; DELETE drops the ask.
func (a *agentAPI) handleFinishEnv(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "POST, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	if !canGrant(r) {
		writeJobError(w, errFinishEnvPWAOnly)
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	j, ok := a.jobs.job(id)
	if !validTemplateID(id) || !ok {
		writeJobError(w, errJobNotFound)
		return
	}
	_, via := auditWho(r)
	if r.Method == http.MethodDelete {
		if _, ok := a.finishEnv.get(id); ok {
			a.finishEnv.drop(id)
			auditf("job_env_dismissed", "job", id, "via", via)
		}
		jsonOK(w, map[string]any{"job": a.viewJob(j)})
		return
	}
	var in finishEnvInput
	r.Body = http.MaxBytesReader(w, r.Body, finishEnvBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeJobError(w, errJobsTooLarge)
		} else {
			jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
		}
		return
	}
	if in.Updated == "" || len(in.Files)+len(in.Tabs) == 0 {
		jsonErrorCode(w, "invalid_request", "updated, and files or tabs, are required", http.StatusBadRequest)
		return
	}
	ask, ok := a.finishEnv.get(id)
	if !ok {
		writeJobError(w, errFinishEnvNone)
		return
	}
	if in.ID != ask.id && (in.ID != "" || ask.user) || !sameEnvNames(ask.files, in.Files) || !sameEnvNames(tabKeys(ask.tabs), in.Tabs) {
		writeJobError(w, errFinishEnvChanged)
		return
	}
	// A question about the job open on the Termote that forwards this: the
	// user's own finish waits for its answer, as for one open here.
	if ask.user && isBridge(r.Context()) && r.Header.Get(bridgeOpenAskHeader) != "" {
		writeJobError(w, errFinishOpenAsk)
		return
	}
	if len(ask.files) > 0 {
		auditf("job_env_confirmed", "job", id, "files", len(ask.files), "via", via)
	}
	if len(ask.tabs) > 0 {
		auditf("job_tabs_confirmed", "job", id, "tabs", len(ask.tabs), "via", via)
	}
	res, closed, err := a.finishJob(r.Context(), w, id, jobFinishInput{Updated: in.Updated, By: ask.by, Close: ask.close,
		RemoveWorktree: true, CloseTabs: ask.closing(), envOK: ask.files, confirmed: !ask.user,
		user: ask.user, agentShown: ask.agentShown, readTS: ask.readTS, askID: ask.id, askAgent: ask.agent})
	if err != nil {
		finishError(w, err, closed)
		return
	}
	jsonOK(w, res)
}

// sameEnvNames: a and b hold the same names, exactly, in any order.
func sameEnvNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}
