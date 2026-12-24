package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The worktree setup routes (/api/mux/worktree-setup*). None takes a file
// system path: a repository is named by a group id (repoFor), a run by its
// id; the rerun's path and branch are only compared with the server's own
// list. Changes come from the PWA only (canGrant); reads, the file
// suggestions and logs from a full client. See the Worktree setup entry of
// docs/security-invariants/mux.md.

const (
	// setupSuggestLimit caps git's output for the suggestions, setupSuggestMost
	// the names answered.
	setupSuggestLimit = 256 << 10
	setupSuggestMost  = 200
	setupRerunBody    = 8 << 10
)

var (
	errSetupNone    = &codedError{"worktree_setup_none", "this repository has no worktree setup to run", http.StatusConflict}
	errSetupRunGone = &codedError{"not_found", "no such run", http.StatusNotFound}
	errSetupInvalid = &codedError{"invalid_request", "invalid request", http.StatusBadRequest}
)

type worktreeSetupAPI struct {
	m         Mux
	wm        worktreeMux
	git       *gitRunner
	allowed   hostAllowlist
	slot      worktreeSlot
	setup     *worktreeSetup
	proposals *worktreeSetupProposals
}

// worktreeSetupView is a setup as a client reads it: its timeouts filled
// in, without the repository's path.
type worktreeSetupView struct {
	worktreeSetupConfig
	Updated string `json:"updated"`
}

func setupView(e *worktreeSetupEntry) *worktreeSetupView {
	if e == nil {
		return nil
	}
	c := e.worktreeSetupConfig.normalized()
	s, t := c.timeouts()
	c.SetupTimeout, c.TeardownTimeout, c.CheckTimeout = int(s/time.Minute), int(t/time.Minute), int(c.checkTimeout()/time.Minute)
	v := &worktreeSetupView{worktreeSetupConfig: c}
	if !e.Updated.IsZero() {
		v.Updated = e.Updated.Format(time.RFC3339Nano)
	}
	return v
}

func registerWorktreeSetupRoutes(mux *http.ServeMux, a *worktreeSetupAPI) {
	mux.HandleFunc("/api/mux/worktree-setup", a.handleConfig)
	mux.HandleFunc("/api/mux/worktree-setup/suggest", a.handleSuggest)
	mux.HandleFunc("/api/mux/worktree-setup/rerun", a.handleRerun)
	mux.HandleFunc("/api/mux/worktree-setup/runs/{runId}", a.handleRun)
	mux.HandleFunc("/api/mux/worktree-setup/runs/{runId}/log", a.handleLog)
	mux.HandleFunc(worktreeSetupProposalRoute, a.handleProposal)
	mux.HandleFunc(worktreeSetupProposalRoute+"/apply", a.handleProposalApply)
}

// supported: the backend manages worktrees and the store opened.
func (a *worktreeSetupAPI) supported() bool {
	return a.wm != nil && a.m.Caps().Worktrees && a.setup != nil && a.setup.store != nil
}

// readGuard: a same-site read by a full client (a setup holds commands and
// a log their output), of a server that keeps setups.
func (a *worktreeSetupAPI) readGuard(w http.ResponseWriter, r *http.Request) bool {
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return false
	}
	if !requireWriteRole(w, r) {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	if !a.supported() {
		writeSetupError(w, errSetupUnavailable)
		return false
	}
	return true
}

// changeGuard: a change from a full browser that may give a grant, here or
// signed in on another Termote that forwards it (canGrant); never the local
// socket, Basic auth, a server without sign-in or another Termote's CLI.
func (a *worktreeSetupAPI) changeGuard(w http.ResponseWriter, r *http.Request) bool {
	if !requireWriteRole(w, r) {
		return false
	}
	if !canGrant(r) {
		writeSetupError(w, errSetupPWAOnly)
		return false
	}
	if !a.supported() {
		writeSetupError(w, errSetupUnavailable)
		return false
	}
	return true
}

func (a *worktreeSetupAPI) repo(ctx context.Context, id string) (setupRepo, error) {
	if !a.wm.ValidGroupID(id) {
		return setupRepo{}, errInvalidGroupID
	}
	return repoFor(ctx, a.wm, id)
}

func (a *worktreeSetupAPI) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.getConfig(w, r)
	case http.MethodPut, http.MethodDelete:
		a.changeConfig(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *worktreeSetupAPI) getConfig(w http.ResponseWriter, r *http.Request) {
	if !a.readGuard(w, r) {
		return
	}
	repo, err := a.repo(r.Context(), r.URL.Query().Get("groupId"))
	if err != nil {
		writeSetupError(w, err)
		return
	}
	e, readOnly := a.setup.store.get(repo.Key)
	jsonOK(w, map[string]any{
		"repoName":    repo.Name,
		"entry":       setupView(e),
		"readOnly":    readOnly,
		"serverPath":  setupEnvPath(terminalEnv()),
		"herdrPlugin": a.setup.herdr.state(r.Context(), repo.Main),
		"canGrant":    canGrant(r),
		// checkTimeout among the defaults tells the page this server keeps a
		// check (one that does not would drop it unseen).
		"defaults": map[string]int{"setupTimeout": defaultSetupTimeout, "teardownTimeout": defaultTeardownTimeout,
			"checkTimeout": defaultCheckTimeout},
	})
}

// parseSetupUpdated reads a client's updated: "" for no entry.
func parseSetupUpdated(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

func (a *worktreeSetupAPI) changeConfig(w http.ResponseWriter, r *http.Request) {
	if !a.changeGuard(w, r) {
		return
	}
	var body struct {
		GroupID string              `json:"groupId"`
		Entry   worktreeSetupConfig `json:"entry"`
		Updated string              `json:"updated"`
	}
	if !decodeSetupBody(w, r, &body, worktreeSetupBody) {
		return
	}
	updated, ok := parseSetupUpdated(body.Updated)
	if !ok {
		writeSetupError(w, errSetupInvalid)
		return
	}
	if r.Method == http.MethodDelete {
		body.Entry = worktreeSetupConfig{}
	}
	repo, err := a.repo(r.Context(), body.GroupID)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	prev, _ := a.setup.store.get(repo.Key)
	if r.Method == http.MethodPut {
		// From the entry read here: put refuses the save (conflict) when
		// another one took its place since.
		body.Entry = body.Entry.keepCheck(prev)
	}
	saved, err := a.setup.store.put(repo.Key, body.Entry, updated)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	by, via := auditWho(r)
	// Names only: a command or a copied path never goes to the log.
	auditf("worktree_setup_changed", "repo", repo.Name, "fields", changedSetupFields(prev, body.Entry), "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true, "entry": setupView(saved)})
}

// handleSuggest lists files git ignores in the main checkout, names only
// (nothing is read), for the user to tick as copies.
func (a *worktreeSetupAPI) handleSuggest(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) || !a.readGuard(w, r) {
		return
	}
	repo, err := a.repo(r.Context(), r.URL.Query().Get("groupId"))
	if err != nil {
		writeSetupError(w, err)
		return
	}
	q := strings.ToLower(r.URL.Query().Get("q"))
	raw, truncated, err := a.git.output(r.Context(), gitCall{root: repo.Main, safeDir: repo.List.SafeDir, heavy: true, limit: setupSuggestLimit},
		"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		log.Printf("worktree setup: ignored files in %s: %v", repo.Name, err)
		writeSetupError(w, errWorktreeFailed)
		return
	}
	names, cut := envList(raw, truncated)
	out := []string{}
	for _, n := range names {
		if strings.HasSuffix(n, "/") || setupItemProblem(n) != "" || q != "" && !strings.Contains(strings.ToLower(n), q) {
			continue
		}
		if len(out) == setupSuggestMost {
			cut = true
			break
		}
		out = append(out, n)
	}
	slices.Sort(out)
	jsonOK(w, map[string]any{"files": out, "truncated": cut})
}

// handleRerun runs the setup again in a linked worktree of the group's
// repository that the server lists with that path and branch: copies only
// add what is missing (never overwrite), then the commands run again.
func (a *worktreeSetupAPI) handleRerun(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !a.changeGuard(w, r) {
		return
	}
	var body struct {
		GroupID string `json:"groupId"`
		Path    string `json:"path"`
		Branch  string `json:"branch"`
	}
	if !decodeSetupBody(w, r, &body, setupRerunBody) {
		return
	}
	if body.Path == "" || !validBranchName(body.Branch) {
		writeSetupError(w, errSetupInvalid)
		return
	}
	if !a.wm.ValidGroupID(body.GroupID) {
		writeSetupError(w, errInvalidGroupID)
		return
	}
	// The copies run in the slot, so never beside a remove.
	release, ok := a.slot.take(r.Context())
	if !ok {
		writeSetupError(w, errWorktreeBusy)
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), worktreeTimeout)
	defer cancel()
	repo, err := repoFor(ctx, a.wm, body.GroupID)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	var found *Worktree
	for _, wt := range repo.List.Worktrees {
		if wt.Linked && wt.Path == body.Path {
			found = &wt
			break
		}
	}
	switch {
	case found == nil:
		writeSetupError(w, errWorktreeNotFound)
		return
	case found.Branch != body.Branch:
		writeSetupError(w, errWorktreeChanged)
		return
	}
	// A check that still waits for its slot gives way: its job is judged
	// again after the setup. None takes its place before the setup is
	// recorded.
	defer a.setup.runs.keepChecksOut(found.Path)()
	a.setup.runs.stopWaiting(found.Path)
	if _, running := a.setup.runs.running(found.Path); running {
		writeSetupError(w, errSetupRunning)
		return
	}
	m, err := a.setup.startSetup(ctx, repo, found.Path, found.Branch)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	if m == nil {
		writeSetupError(w, errSetupNone)
		return
	}
	by, via := auditWho(r)
	auditf("worktree_setup_rerun", "repo", repo.Name, "branch", found.Branch, "run", m.RunID, "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true, "setup": runAnswer(m)})
}

// runAnswer is what the create and rerun answer of a run.
func runAnswer(m *setupRunMeta) map[string]any {
	if m == nil {
		return nil
	}
	return map[string]any{"runId": m.RunID, "state": m.State, "hasCommands": m.HasCommands, "warnings": m.Warnings, "timeoutSec": m.TimeoutSec}
}

// handleRun answers a run's state: a full client, and the CLI waiting for a
// setup over the local socket.
func (a *worktreeSetupAPI) handleRun(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) || !a.readGuard(w, r) {
		return
	}
	m, ok := a.setup.runs.get(r.PathValue("runId"))
	if !ok {
		writeSetupError(w, errSetupRunGone)
		return
	}
	jsonOK(w, m)
}

// handleLog serves a run's log as plain text to a full client.
func (a *worktreeSetupAPI) handleLog(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) || !a.readGuard(w, r) {
		return
	}
	f, err := a.setup.runs.openLog(r.PathValue("runId"))
	if err != nil {
		writeSetupError(w, errSetupRunGone)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	io.Copy(w, io.LimitReader(f, setupLogMost+64<<10))
}

// decodeSetupBody reads a JSON body of at most limit bytes: larger is 413,
// anything unreadable 400.
func decodeSetupBody(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeSetupError(w, errSetupTooLarge)
		} else {
			jsonError(w, "invalid JSON body", http.StatusBadRequest)
		}
		return false
	}
	return true
}

// writeSetupError answers a conflict with the entry as it is now, an input
// error with its problems, a coded error with its code; anything else is
// logged and answered generically, so no OS or git text reaches a client.
func writeSetupError(w http.ResponseWriter, err error) {
	var (
		conflict *setupConflict
		input    *setupInputError
		ce       *codedError
	)
	body := map[string]any{}
	var status int
	switch {
	case errors.As(err, &conflict):
		body["code"], body["error"], status = conflict.code, conflict.msg, conflict.status
		body["current"] = setupView(conflict.current)
	case errors.As(err, &input):
		body["code"], body["error"], body["problems"], status = input.code, input.msg, input.problems, input.status
	case isContextError(err):
		log.Printf("worktree setup: %v", err)
		body["code"], body["error"], status = errWorktreeBusy.code, errWorktreeBusy.msg, errWorktreeBusy.status
	case errors.Is(err, errUnsupported):
		body["code"], body["error"], status = errWorktreeUnsupported.code, errWorktreeUnsupported.msg, errWorktreeUnsupported.status
	case errors.As(err, &ce):
		body["code"], body["error"], status = ce.code, ce.msg, ce.status
	default:
		log.Printf("worktree setup: %v", err)
		body["code"], body["error"], status = errWorktreeFailed.code, "could not change the worktree setup", http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}
