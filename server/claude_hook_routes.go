package main

import (
	"net/http"
	"slices"
	"time"
)

// The Claude Code questions routes:
//
//   - POST /api/mux/claude-hook: an event the hook relays (cli_claude_hook.go),
//     over the local socket only (404 elsewhere, and never forwarded to a
//     machine). A PermissionRequest is held until it is answered or released
//     (claude_hook.go); the answer is the hook's output, {} for no decision.
//   - GET  /api/mux/claude-hook/state: whether the hook is on, in which
//     Claude config dirs, and the panes' dirs waiting for a confirm.
//   - POST /api/mux/claude-hook/settings: {enabled, dirs?: [key]}.
//
// The hook is turned on, and a pane's dir confirmed, only from a browser
// signed in (planMayChange, as the plan limits' status line): never the CLI
// over the local socket or Basic auth, so never an agent in a pane. Any full
// client turns it off.

var errClaudeHookBrowserOnly = &codedError{"claude_hook_browser_only",
	"Claude Code questions are turned on from a browser signed in with the password or a paired device only", http.StatusForbidden}

func (a *agentAPI) registerClaudeHookRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/claude-hook", a.handleClaudeHook)
	mux.HandleFunc("/api/mux/claude-hook/state", a.handleClaudeHookState)
	mux.HandleFunc("/api/mux/claude-hook/settings", a.handleClaudeHookSettings)
}

// writeNoDecision answers the hook with no decision: it prints nothing.
func writeNoDecision(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte("{}"))
}

func (a *agentAPI) handleClaudeHook(w http.ResponseWriter, r *http.Request) {
	if !isLocalSocket(r.Context()) {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	var ev claudeHookEvent
	if !decodePlanBody(w, r, &ev, claudeHookBody) {
		return
	}
	// Only a session of a Claude config dir the user turned it on for.
	if a.claudeHook == nil || !isSessionID(ev.SessionID) || !a.claudeHookInst.installedFor(ev.TranscriptPath) {
		writeNoDecision(w)
		return
	}
	switch ev.HookEventName {
	case "PostToolUse":
		if ev.ToolName == "AskUserQuestion" {
			a.claudeHook.postToolUse(ev.SessionID, ev.ToolInput)
		}
		writeNoDecision(w)
		return
	case "Stop":
		a.claudeHook.stop(ev.SessionID)
		writeNoDecision(w)
		return
	case "PermissionRequest":
	default:
		writeNoDecision(w)
		return
	}
	qs, ok := claudeQuestionsOf(ev.ToolInput)
	if ev.ToolName != "AskUserQuestion" || !ok {
		writeNoDecision(w)
		return
	}
	pane := a.claudeHookPane(ev.SessionID)
	if pane == "" {
		writeNoDecision(w)
		return
	}
	h, err := a.claudeHook.add(pane, ev.SessionID, ev.ToolInput, qs)
	if err != nil {
		writeNoDecision(w)
		return
	}
	auditf("claude_hook_question", "pane", pane, "questions", len(qs), "peer_pid", localPeerPID(r.Context()))
	// Held for as long as Claude Code waits for the hook: past
	// requestReadTimeout, net/http would cancel the request. The
	// connection closing (the hook killed) still ends it.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(claudeHookMaxAge + time.Minute))
	timer := time.NewTimer(claudeHookMaxAge)
	defer timer.Stop()
	select {
	case out := <-h.reply:
		if out == nil {
			writeNoDecision(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	case <-r.Context().Done():
		a.claudeHook.release(h)
	case <-timer.C:
		a.claudeHook.release(h)
		writeNoDecision(w)
	}
}

// claudeHookPane is the one pane whose Claude Code runs session, "" when
// none does or several do.
func (a *agentAPI) claudeHookPane(session string) string {
	if a.loc == nil || a.activity == nil {
		return ""
	}
	snap, _ := a.activity.lastSnapshot()
	// Every Claude pane, with no cap: a second one beyond it running the
	// same session would otherwise go unseen. Only a question reads them.
	found := ""
	for _, g := range snap.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Agent == nil || p.Agent.Name != "claude" {
					continue
				}
				s, err := a.session(p.ID)
				if err != nil || s.Agent != "claude" || s.ID != session {
					continue
				}
				if found != "" && found != p.ID {
					return ""
				}
				found = p.ID
			}
		}
	}
	return found
}

type claudeHookView struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	// Full: the client may turn it on (planMayChange); BrowserOnly: a full
	// client that only turns it off.
	Full        bool `json:"full"`
	BrowserOnly bool `json:"browserOnly,omitempty"`
	Enabled     bool `json:"enabled"`
	// Dirs: where the hook is on; while off, where turning it on writes.
	Dirs        []planDirView `json:"dirs"`
	PendingDirs []planDirView `json:"pendingDirs"`
}

func (a *agentAPI) handleClaudeHookState(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, a.claudeHookView(r))
}

// claudeHookView is the state r sees: the paths only for a client that
// may see plan limits' (planMaySee).
func (a *agentAPI) claudeHookView(r *http.Request) claudeHookView {
	v := claudeHookView{Dirs: []planDirView{}, PendingDirs: []planDirView{}}
	v.Full = planMayChange(r)
	v.BrowserOnly = !v.Full && !isViewOnly(r)
	see := planMaySee(r)
	name := func(path string) string {
		if see {
			return path
		}
		return ""
	}
	s := a.claudeHookInst
	switch {
	case s == nil:
		v.Reason = "native_only"
		return v
	case s.kind != "release" && s.kind != "homebrew":
		v.Reason = "unstable_install"
	default:
		v.Available = true
	}
	installed := s.installedDirs()
	v.Enabled = len(installed) > 0
	if !v.Enabled {
		// Off: where turning it on writes, for the dialog that asks.
		if d := a.planLimits.claudeDefaultDir(); d != "" {
			installed = []string{d}
		}
	}
	for _, dir := range installed {
		v.Dirs = append(v.Dirs, planDirView{Key: claudeAccountKey(dir), Agent: "claude", Name: name(dir)})
	}
	if v.Enabled {
		for _, dir := range a.planLimits.claudePaneDirs() {
			if !slices.Contains(installed, dir) {
				v.PendingDirs = append(v.PendingDirs, planDirView{Key: claudeAccountKey(dir), Agent: "claude", Name: name(dir)})
			}
		}
	}
	return v
}

// claudePaneDirs are the Claude config dirs the panes run with, besides
// the default one, as plan limits keeps them.
func (p *planLimits) claudePaneDirs() []string {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, s := range p.sortedRegistry() {
		if s.dir.agent == "claude" {
			out = append(out, s.dir.path)
		}
	}
	return out
}

// claudeDefaultDir is the default Claude config dir ("" without plan
// limits).
func (p *planLimits) claudeDefaultDir() string {
	if p == nil {
		return ""
	}
	return p.defaultDirs()[0].path
}

func (a *agentAPI) handleClaudeHookSettings(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	var in planToggleInput
	if !decodePlanBody(w, r, &in, planLimitsBody) {
		return
	}
	if in.Enabled == nil || len(in.Dirs) > planRegistryMax {
		jsonError(w, "enabled is required, with at most 16 dirs", http.StatusBadRequest)
		return
	}
	if *in.Enabled && !planMayChange(r) {
		writeCoded(w, errClaudeHookBrowserOnly)
		return
	}
	s := a.claudeHookInst
	if s == nil || a.planLimits.claudeDefaultDir() == "" {
		writeCoded(w, errClaudeHookNativeOnly)
		return
	}
	var results []planStatuslineResult
	if *in.Enabled {
		if s.checkClaude() != nil {
			writeCoded(w, errClaudeHookOldClaude)
			return
		}
		dirs := []string{a.planLimits.claudeDefaultDir()}
		for _, dir := range a.planLimits.claudePaneDirs() {
			if slices.Contains(in.Dirs, claudeAccountKey(dir)) && !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
		for _, dir := range dirs {
			if err := s.install(dir); err != nil {
				if len(results) == 0 {
					writePlanError(w, err)
					return
				}
				results = append(results, planStatuslineResult{Key: claudeAccountKey(dir), Name: dir, Outcome: planErrorCode(err)})
				continue
			}
			results = append(results, planStatuslineResult{Key: claudeAccountKey(dir), Name: dir, Outcome: "installed"})
		}
	} else {
		for _, dir := range s.installedDirs() {
			if len(in.Dirs) > 0 && !slices.Contains(in.Dirs, claudeAccountKey(dir)) {
				continue
			}
			o, err := s.uninstall(dir)
			if err != nil {
				writePlanError(w, err)
				return
			}
			results = append(results, planStatuslineResult{Key: claudeAccountKey(dir), Name: dir, Outcome: string(o)})
		}
	}
	by, via := auditWho(r)
	auditf("claude_hook", "enabled", *in.Enabled, "dirs", len(results), "by", by, "via", via)
	if !planMaySee(r) {
		for i := range results {
			results[i].Name = ""
		}
	}
	if results == nil {
		results = []planStatuslineResult{}
	}
	jsonOK(w, map[string]any{"results": results, "state": a.claudeHookView(r)})
}
