package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"time"
	"unicode/utf8"
)

// The plan limits routes. The limits themselves go out in the overview's
// accounts (agent_overview.go); these say what is on, and turn it on or off:
//
//   - GET  /api/mux/plan-limits: the consent, the panes' directories waiting
//     for a confirm, where the logins are read and the status line's state.
//     A directory's path and the places read go to a full client only.
//   - POST /api/mux/plan-limits/refresh: read every account now.
//   - POST /api/mux/plan-limits/consent: {enabled, dirs?: [key]}.
//   - POST /api/mux/plan-limits/statusline: {enabled, dirs?: [key]}.
//   - POST /api/mux/plan-limits/report: the status line hook's report, over
//     the local socket only.
//
// The consent and the status line are turned on only from a browser signed
// in, here or through another Termote (planMayChange): never the CLI over the
// local socket or Basic auth (so never an agent in a pane), nor a server
// without sign-in. Any full client turns them off, which only narrows what is
// read. Another Termote reaches all but the report (the local socket's only).

const (
	planLimitsBody   = 4 << 10
	planReportBody   = 16 << 10
	planReportMaxWin = 16
)

var errPlanTooLarge = &codedError{"plan_limits_too_large", "the request body is too large", http.StatusRequestEntityTooLarge}

// errPlanBrowserOnly: the consent or the status line turned on from the CLI,
// Basic auth or a server without sign-in, here or on another Termote.
var errPlanBrowserOnly = &codedError{"plan_limits_browser_only",
	"plan limits are turned on from a browser signed in with the password or a paired device only", http.StatusForbidden}

// planMayChange: the client may turn the consent or the status line on: a
// full browser signed in here (a password session or a paired device), or
// through another Termote one signed in there (canGrant). Reading this
// machine's logins, or changing Claude's settings.json, is the user's say in
// the PWA, never an agent's: the CLI over the local socket or Basic auth,
// which any process of the user's can reach, and a server without sign-in
// never turn it on. Turning either off is any full client's
// (requireWriteRole): it only narrows what is read.
func planMayChange(r *http.Request) bool { return canGrant(r) }

// planMaySee: the client sees the paths and the accounts' emails: a full one
// here (the CLI included, whose user can read the same files), and through
// another Termote a browser signed in there.
func planMaySee(r *http.Request) bool {
	if isViewOnly(r) {
		return false
	}
	a, _ := authFrom(r.Context())
	return (a.Kind != authMachine && !isBridge(r.Context())) || signedInBrowserOrigin(a.OriginAuth)
}

// planChangeAllowed refuses, with plan_limits_browser_only, the consent or
// the status line turned on from anything but a signed-in browser; turning
// either off passes.
func planChangeAllowed(w http.ResponseWriter, r *http.Request, on bool) bool {
	if on && !planMayChange(r) {
		writeCoded(w, errPlanBrowserOnly)
		return false
	}
	return true
}

func (a *agentAPI) registerPlanLimitsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/mux/plan-limits", a.handlePlanLimits)
	mux.HandleFunc("/api/mux/plan-limits/refresh", a.handlePlanLimitsRefresh)
	mux.HandleFunc("/api/mux/plan-limits/consent", a.handlePlanLimitsConsent)
	mux.HandleFunc("/api/mux/plan-limits/statusline", a.handlePlanLimitsStatusline)
	mux.HandleFunc("/api/mux/plan-limits/report", a.handlePlanLimitsReport)
}

type planDirView struct {
	Key   string `json:"key"`
	Agent string `json:"agent"`
	Name  string `json:"name,omitempty"`
}

type planPlaceView struct {
	Agent  string `json:"agent"`
	Where  string `json:"where"`
	Fields string `json:"fields"`
}

type planLimitsView struct {
	OS string `json:"os"`
	// Full: the client may turn things on or off (planMayChange).
	Full bool `json:"full"`
	// BrowserOnly: a full client that is not a browser signed in (a
	// server without sign-in, the CLI, or through another Termote one of
	// those there): it turns things off, never on.
	BrowserOnly bool `json:"browserOnly,omitempty"`
	Consent     struct {
		Available   bool          `json:"available"`
		Enabled     bool          `json:"enabled"`
		PendingDirs []planDirView `json:"pendingDirs"`
		Dirs        []planDirView `json:"dirs"`
	} `json:"consent"`
	Places     []planPlaceView `json:"places,omitempty"`
	Statusline struct {
		Available bool          `json:"available"`
		Reason    string        `json:"reason,omitempty"`
		Installed []planDirView `json:"installed"`
		LastAt    string        `json:"lastAt,omitempty"`
	} `json:"statusline"`
}

func (a *agentAPI) handlePlanLimits(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, a.planView(r))
}

// planView is the GET's answer to r: the paths as planMaySee says, and
// whether it may turn things on (Full) or only off (BrowserOnly).
func (a *agentAPI) planView(r *http.Request) planLimitsView {
	v := a.planLimits.view(planMaySee(r))
	v.Full = planMayChange(r)
	v.BrowserOnly = !v.Full && !isViewOnly(r)
	return v
}

// view is the state the PWA shows; full adds the paths (and says the client
// may change it, which the GET sets apart).
func (p *planLimits) view(full bool) planLimitsView {
	var v planLimitsView
	v.OS, v.Full = runtime.GOOS, full
	v.Consent.PendingDirs, v.Consent.Dirs, v.Statusline.Installed = []planDirView{}, []planDirView{}, []planDirView{}
	if p == nil {
		v.Statusline.Reason = "unavailable"
		return v
	}
	v.OS = p.goos
	name := func(path string) string {
		if full {
			return path
		}
		return ""
	}
	p.mu.Lock()
	v.Consent.Available = p.stateDir != ""
	v.Consent.Enabled = p.consent.Enabled
	for _, d := range p.pendingDirs() {
		v.Consent.PendingDirs = append(v.Consent.PendingDirs, planDirView{Key: d.key(), Agent: d.agent, Name: name(d.path)})
	}
	for _, d := range p.readDirs() {
		v.Consent.Dirs = append(v.Consent.Dirs, planDirView{Key: d.key(), Agent: d.agent, Name: name(d.path)})
	}
	if !v.Consent.Enabled {
		v.Consent.Dirs = append(v.Consent.Dirs[:0], planDirView{Key: p.defaultDirs()[0].key(), Agent: "claude", Name: name(p.defaultDirs()[0].path)},
			planDirView{Key: p.defaultDirs()[1].key(), Agent: "codex", Name: name(p.defaultDirs()[1].path)})
	}
	v.Statusline.LastAt = p.lastReport()
	p.mu.Unlock()
	if full {
		v.Places = p.places()
	}
	switch s := p.statusline; {
	case s == nil:
		v.Statusline.Reason = "native_only"
	case !settingsMayRunExe(s.kind):
		v.Statusline.Reason = "unstable_install"
	default:
		v.Statusline.Available = true
	}
	if p.statusline != nil {
		for _, dir := range p.statusline.installedDirs() {
			v.Statusline.Installed = append(v.Statusline.Installed, planDirView{Key: claudeAccountKey(dir), Agent: "claude", Name: name(dir)})
		}
	}
	return v
}

// places are where the logins of the default directories are read, for the
// consent dialog: exactly what plan_limits_claude.go and plan_limits_codex.go
// open.
func (p *planLimits) places() []planPlaceView {
	d := p.defaultDirs()
	claudeDir, codexDir := d[0].path, d[1].path
	var out []planPlaceView
	if p.goos == "darwin" {
		out = append(out, planPlaceView{Agent: "claude", Where: "Keychain: " + p.keychainService(d[0]),
			Fields: "claudeAiOauth.accessToken, expiresAt, subscriptionType"})
	}
	out = append(out, planPlaceView{Agent: "claude", Where: filepath.Join(claudeDir, claudeCredFile),
		Fields: "claudeAiOauth.accessToken, expiresAt, subscriptionType"})
	email := filepath.Join(claudeDir, claudeStateFile)
	if p.isHomeClaude(claudeDir) {
		email = filepath.Join(p.home, claudeStateFile)
	}
	out = append(out, planPlaceView{Agent: "claude", Where: email, Fields: "oauthAccount.emailAddress"},
		planPlaceView{Agent: "codex", Where: filepath.Join(codexDir, codexAuthFile),
			Fields: "tokens.access_token, tokens.account_id, tokens.id_token (email, plan)"})
	return out
}

func (a *agentAPI) handlePlanLimitsRefresh(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	var in struct{}
	if !decodePlanBody(w, r, &in, planLimitsBody) {
		return
	}
	if a.planLimits == nil {
		writeCoded(w, errPlanOff)
		return
	}
	if err := a.planLimits.refresh(); err != nil {
		writePlanError(w, err)
		return
	}
	jsonOK(w, map[string]bool{"ok": true})
}

type planToggleInput struct {
	Enabled *bool    `json:"enabled"`
	Dirs    []string `json:"dirs"`
}

func (a *agentAPI) handlePlanLimitsConsent(w http.ResponseWriter, r *http.Request) {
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
	if !planChangeAllowed(w, r, *in.Enabled) {
		return
	}
	if a.planLimits == nil {
		writeCoded(w, errPlanOff)
		return
	}
	n, err := a.planLimits.setConsent(*in.Enabled, in.Dirs)
	if err != nil {
		writePlanError(w, err)
		return
	}
	by, via := auditWho(r)
	auditf("plan_limits_consent", "enabled", *in.Enabled, "confirmed_dirs", n, "by", by, "via", via)
	if *in.Enabled {
		// The first reads start now; the next overview shows them.
		a.planLimits.accountsFor(nil, true, true)
	}
	jsonOK(w, a.planView(r))
}

type planStatuslineResult struct {
	Key     string `json:"key"`
	Name    string `json:"name,omitempty"`
	Outcome string `json:"outcome"`
}

func (a *agentAPI) handlePlanLimitsStatusline(w http.ResponseWriter, r *http.Request) {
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
	if !planChangeAllowed(w, r, *in.Enabled) {
		return
	}
	p := a.planLimits
	if p == nil || p.statusline == nil {
		writeCoded(w, errStatuslineNativeOnly)
		return
	}
	s := p.statusline
	// The paths go only to a client the GET shows them to.
	see := planMaySee(r)
	result := func(dir, outcome string) planStatuslineResult {
		res := planStatuslineResult{Key: claudeAccountKey(dir), Outcome: outcome}
		if see {
			res.Name = dir
		}
		return res
	}
	var results []planStatuslineResult
	if *in.Enabled {
		dirs := []string{p.defaultDirs()[0].path}
		for _, k := range in.Dirs {
			if d, ok := p.planDirOfKey("claude", k); ok && p.confirmed(d) && !slices.Contains(dirs, d.path) {
				dirs = append(dirs, d.path)
			}
		}
		for _, dir := range dirs {
			if err := s.install(dir); err != nil {
				if len(results) == 0 {
					writePlanError(w, err)
					return
				}
				results = append(results, result(dir, planErrorCode(err)))
				continue
			}
			results = append(results, result(dir, "installed"))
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
			results = append(results, result(dir, string(o)))
		}
	}
	by, via := auditWho(r)
	auditf("plan_limits_statusline", "enabled", *in.Enabled, "dirs", len(results), "by", by, "via", via)
	if results == nil {
		results = []planStatuslineResult{}
	}
	jsonOK(w, map[string]any{"results": results})
}

type planReportInput struct {
	Dir     string        `json:"dir"`
	Windows []usageWindow `json:"windows"`
	// Context: the share of its window a session's context fills, as the
	// status line has it (agent_claude_compact.go); absent from a hook
	// older than it.
	Context *statuslineContext `json:"context,omitempty"`
}

// statuslineContext is a Claude session's context as its status line
// reports it: the prompt's tokens, the share of the window it compacts at
// in whole percent, and the model's window.
type statuslineContext struct {
	Session string `json:"session"`
	Tokens  int64  `json:"tokens"`
	Percent int64  `json:"percent"`
	Size    int64  `json:"size"`
}

// valid: a session id, counts within claudeTokensMax and a percent.
func (c *statuslineContext) valid() bool {
	return isSessionID(c.Session) && c.Tokens >= 0 && c.Tokens <= claudeTokensMax &&
		c.Size > 0 && c.Size <= claudeTokensMax && c.Percent >= 0 && c.Percent <= 100
}

func (a *agentAPI) handlePlanLimitsReport(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !isLocalSocket(r.Context()) {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}
	var in planReportInput
	if !decodePlanBody(w, r, &in, planReportBody) {
		return
	}
	windows, ok := validReportWindows(in.Windows)
	if !ok || !filepath.IsAbs(in.Dir) || in.Context != nil && !in.Context.valid() {
		jsonError(w, "invalid report", http.StatusBadRequest)
		return
	}
	// A directory the wrapper was not installed in is ignored: no account
	// comes from this route alone. A report of the context alone (an API
	// key login has no rate limits) changes no account.
	if len(windows) > 0 {
		a.planLimits.report(in.Dir, windows)
	}
	if c := in.Context; c != nil {
		a.claudeCompact.report(c.Session, c.Tokens, c.Percent, c.Size)
	}
	w.WriteHeader(http.StatusNoContent)
}

// validReportWindows checks the hook's windows, as normalized by
// claudeWindowsOf.
func validReportWindows(in []usageWindow) ([]usageWindow, bool) {
	if len(in) > planReportMaxWin {
		return nil, false
	}
	out := make([]usageWindow, 0, len(in))
	for _, w := range in {
		switch w.Kind {
		case "session", "weekly":
		default:
			return nil, false
		}
		if w.WindowMinutes <= 0 || w.WindowMinutes > 62*24*60 || w.Label != "" ||
			utf8.RuneCountInString(w.Model) > 40 {
			return nil, false
		}
		if w.ResetsAt != "" {
			t, err := time.Parse(time.RFC3339, w.ResetsAt)
			if err != nil {
				return nil, false
			}
			w.ResetsAt = t.UTC().Format(time.RFC3339)
		}
		w.UsedPercent = clampPercent(w.UsedPercent)
		out = append(out, w)
	}
	return out, true
}

// decodePlanBody reads a JSON body of at most limit bytes into v.
func decodePlanBody(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeCoded(w, errPlanTooLarge)
		} else {
			jsonError(w, "invalid JSON body", http.StatusBadRequest)
		}
		return false
	}
	return true
}

// writePlanError answers err: its code when it has one, else a generic
// error with the details logged only.
func writePlanError(w http.ResponseWriter, err error) {
	var ce *codedError
	if errors.As(err, &ce) {
		writeCoded(w, ce)
		return
	}
	log.Printf("plan limits: %v", err)
	jsonErrorCode(w, "plan_limits_failed", "plan limits could not be changed", http.StatusInternalServerError)
}

// planErrorCode is err's code, for one directory's outcome.
func planErrorCode(err error) string {
	var ce *codedError
	if errors.As(err, &ce) {
		return ce.code
	}
	log.Printf("plan limits: %v", err)
	return "plan_limits_failed"
}
