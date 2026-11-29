package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

// An agent's proposal of a repository's worktree setup (termote
// worktree-setup propose), shaped on the settings proposal: taken over the
// local socket only, the newest one only for the whole server, in memory,
// for settingsProposalTTL. Unlike a settings proposal the server applies
// it, so only a browser that may give a grant (canGrant) does, after the
// PWA showed it beside the setup it replaces; and only while that setup is
// still the one the proposal was made against (baseUpdated).

const worktreeSetupProposalRoute = "/api/mux/worktree-setup/proposal"

var errSetupProposalGone = &codedError{"proposal_gone", "the proposal was replaced or expired", http.StatusConflict}

type worktreeSetupProposal struct {
	ID          string
	Repo        string // the key, never sent
	RepoName    string
	Entry       worktreeSetupConfig
	BaseUpdated time.Time
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

type worktreeSetupProposals struct {
	mu       sync.Mutex
	now      func() time.Time
	current  *worktreeSetupProposal
	lastPush time.Time
	notify   func()
}

func newWorktreeSetupProposals() *worktreeSetupProposals {
	return &worktreeSetupProposals{now: time.Now}
}

// put keeps p as the proposal, in place of any before it (of any
// repository), and tells notify at most once per settingsPushEvery.
func (s *worktreeSetupProposals) put(p worktreeSetupProposal) worktreeSetupProposal {
	b := make([]byte, 8)
	rand.Read(b)
	now := s.now().Round(0)
	p.ID, p.CreatedAt, p.ExpiresAt = hex.EncodeToString(b), now, now.Add(settingsProposalTTL)
	s.mu.Lock()
	s.current = &p
	notify := s.notify != nil && (s.lastPush.IsZero() || now.Sub(s.lastPush) >= settingsPushEvery)
	if notify {
		s.lastPush = now
	}
	fn := s.notify
	s.mu.Unlock()
	if notify {
		fn()
	}
	return p
}

// get is the proposal, nil when there is none or it expired.
func (s *worktreeSetupProposals) get() *worktreeSetupProposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return nil
	}
	if !s.now().Round(0).Before(s.current.ExpiresAt) {
		s.current = nil
		return nil
	}
	p := *s.current
	return &p
}

// take removes the proposal id; false when it is not the current one.
func (s *worktreeSetupProposals) take(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.ID != id || !s.now().Round(0).Before(s.current.ExpiresAt) {
		return false
	}
	s.current = nil
	return true
}

// ref is the snapshot's worktreeSetupProposal, nil without one.
func (s *worktreeSetupProposals) ref() *settingsProposalRef {
	if s == nil {
		return nil
	}
	p := s.get()
	if p == nil {
		return nil
	}
	return &settingsProposalRef{ID: p.ID, ExpiresAt: p.ExpiresAt.UTC().Format(time.RFC3339)}
}

func (s *worktreeSetupProposals) setNotify(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notify = fn
}

// refuseBridge: a proposal is for this machine's own browsers, never
// another termote's (machineForbiddenPath refuses the bridge first; this
// holds without it).
func refuseBridge(w http.ResponseWriter, r *http.Request) bool {
	if isBridge(r.Context()) {
		jsonErrorCode(w, errMachineForbidden.code, errMachineForbidden.msg, errMachineForbidden.status)
		return true
	}
	return false
}

func (a *worktreeSetupAPI) handleProposal(w http.ResponseWriter, r *http.Request) {
	if refuseBridge(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.getProposal(w, r)
	case http.MethodPost:
		a.postProposal(w, r)
	case http.MethodDelete:
		a.dismissProposal(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// postProposal: the CLI over the local socket only, with or without
// sign-in; TCP and the machine bridge get 403 whoever signed in. The body
// names a group, never a path.
func (a *worktreeSetupAPI) postProposal(w http.ResponseWriter, r *http.Request) {
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "cli_only", "only the termote CLI on this machine can propose a worktree setup", http.StatusForbidden)
		return
	}
	if !a.supported() || a.proposals == nil {
		writeSetupError(w, errSetupUnavailable)
		return
	}
	var body struct {
		GroupID string              `json:"groupId"`
		Entry   worktreeSetupConfig `json:"entry"`
	}
	if !decodeSetupBody(w, r, &body, worktreeSetupBody) {
		return
	}
	entry := body.Entry.normalized()
	if problems := validateWorktreeSetup(entry); len(problems) > 0 {
		writeSetupError(w, invalidSetup(problems))
		return
	}
	repo, err := a.repo(r.Context(), body.GroupID)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	var base time.Time
	cur, _ := a.setup.store.get(repo.Key)
	if cur != nil {
		base = cur.Updated
	}
	p := a.proposals.put(worktreeSetupProposal{Repo: repo.Key, RepoName: repo.Name, Entry: entry, BaseUpdated: base})
	// Names only: no command or copied path goes to the log or the push.
	auditf("worktree_setup_proposed", "id", p.ID, "repo", repo.Name, "fields", changedSetupFields(cur, entry))
	jsonOK(w, map[string]any{"id": p.ID, "repoName": repo.Name, "expiresAt": p.ExpiresAt.UTC().Format(time.RFC3339)})
}

// getProposal: a full client, same-site; with the setup it would replace,
// for the before-and-after table.
func (a *worktreeSetupAPI) getProposal(w http.ResponseWriter, r *http.Request) {
	if !a.readGuard(w, r) {
		return
	}
	p := a.proposals.get()
	if p == nil {
		jsonErrorCode(w, "not_found", "no worktree setup proposal", http.StatusNotFound)
		return
	}
	cur, _ := a.setup.store.get(p.Repo)
	var curUpdated time.Time
	if cur != nil {
		curUpdated = cur.Updated
	}
	jsonOK(w, map[string]any{
		"id":        p.ID,
		"repoName":  p.RepoName,
		"entry":     setupView(&worktreeSetupEntry{worktreeSetupConfig: p.Entry}),
		"current":   setupView(cur),
		"stale":     !curUpdated.Equal(p.BaseUpdated),
		"expiresAt": p.ExpiresAt.UTC().Format(time.RFC3339),
		"canGrant":  canGrant(r),
	})
}

// handleProposalApply saves the proposal as its repository's setup.
func (a *worktreeSetupAPI) handleProposalApply(w http.ResponseWriter, r *http.Request) {
	if refuseBridge(w, r) {
		return
	}
	if !requireMethod(w, r, http.MethodPost) || !a.changeGuard(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeSetupBody(w, r, &body, setupRerunBody) {
		return
	}
	p := a.proposals.get()
	if p == nil || p.ID != body.ID {
		writeSetupError(w, errSetupProposalGone)
		return
	}
	prev, _ := a.setup.store.get(p.Repo)
	saved, err := a.setup.store.put(p.Repo, p.Entry, p.BaseUpdated)
	if err != nil {
		writeSetupError(w, err)
		return
	}
	a.proposals.take(p.ID)
	by, via := auditWho(r)
	auditf("worktree_setup_changed", "repo", p.RepoName, "fields", changedSetupFields(prev, p.Entry), "by", by, "via", via,
		"proposal", p.ID)
	jsonOK(w, map[string]any{"ok": true, "entry": setupView(saved)})
}

// dismissProposal drops the proposal, under the same rules as applying it.
func (a *worktreeSetupAPI) dismissProposal(w http.ResponseWriter, r *http.Request) {
	if !a.changeGuard(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeSetupBody(w, r, &body, setupRerunBody) {
		return
	}
	if !a.proposals.take(body.ID) {
		writeSetupError(w, errSetupProposalGone)
		return
	}
	by, via := auditWho(r)
	auditf("worktree_setup_proposal_dismissed", "id", body.ID, "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true})
}
