package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// planRoutes serves the plan limits routes of f behind writeGuard.
func planRoutes(t *testing.T, f *planFixture) http.Handler {
	t.Helper()
	a := newAgentAPI(nil)
	a.allowed = parseAllowedHosts("", false)
	a.planLimits = f.p
	mux := http.NewServeMux()
	a.registerPlanLimitsRoutes(mux)
	return writeGuard(a.allowed, mux)
}

func TestPlanLimitsRoutes(t *testing.T) {
	f := newPlanFixture(t)
	h := planRoutes(t, f)
	pending := filepath.Join(f.home, "pane-claude")
	f.p.seen("claude", pending)

	rec := serve(h, apiRequest(http.MethodGet, "/api/mux/plan-limits", ""))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("GET = %d %v", rec.Code, rec.Header())
	}
	cross := apiRequest(http.MethodGet, "/api/mux/plan-limits", "")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, cross); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site GET = %d", rec.Code)
	}
	for _, p := range []string{"/api/mux/plan-limits/refresh", "/api/mux/plan-limits/consent", "/api/mux/plan-limits/statusline"} {
		if rec := serve(h, asView(apiRequest(http.MethodPost, p, `{"enabled":true}`))); rec.Code != http.StatusForbidden {
			t.Errorf("view POST %s = %d", p, rec.Code)
		}
		cross := apiRequest(http.MethodPost, p, `{"enabled":true}`)
		cross.Header.Set("Sec-Fetch-Site", "cross-site")
		if rec := serve(h, cross); rec.Code != http.StatusForbidden {
			t.Errorf("cross-site POST %s = %d", p, rec.Code)
		}
		if rec := serve(h, apiRequest(http.MethodPost, p, `{"enabled":true,"dirs":["`+strings.Repeat("x", planLimitsBody)+`"]}`)); rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("large POST %s = %d", p, rec.Code)
		}
	}
	rec = serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/refresh", `{}`))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "plan_limits_off") {
		t.Fatalf("refresh off = %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/consent", `{}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("consent without enabled = %d", rec.Code)
	}

	logs := captureLogs(t)
	rec = serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/consent", `{"enabled":true}`))
	if rec.Code != http.StatusOK || !strings.Contains(logs.String(), "audit: plan_limits_consent") {
		t.Fatalf("consent = %d %s", rec.Code, rec.Body)
	}
	f.p.wait()
	var v planLimitsView
	json.Unmarshal(rec.Body.Bytes(), &v)
	if !v.Consent.Enabled || len(v.Consent.PendingDirs) != 1 || v.Consent.PendingDirs[0].Name != pending || len(v.Places) == 0 {
		t.Fatalf("view = %+v", v)
	}
	// A view-only client: no path, no places.
	rec = serve(h, asView(apiRequest(http.MethodGet, "/api/mux/plan-limits", "")))
	if strings.Contains(rec.Body.String(), f.home) {
		t.Fatalf("view-only GET names a path: %s", rec.Body)
	}
	for _, tok := range []string{fakeClaudeToken, fakeCodexToken} {
		if strings.Contains(logs.String(), tok) {
			t.Fatalf("%s logged", tok)
		}
	}
	rec = serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/refresh", `{}`))
	if rec.Code != http.StatusOK && rec.Code != http.StatusTooManyRequests {
		t.Fatalf("refresh = %d %s", rec.Code, rec.Body)
	}
}

func TestPlanLimitsStatuslineRoute(t *testing.T) {
	f := newPlanFixture(t)
	h := planRoutes(t, f)
	rec := serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/statusline", `{"enabled":true}`))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "plan_limits_statusline_native_only") {
		t.Fatalf("without a local socket = %d %s", rec.Code, rec.Body)
	}
	f.p.statusline = newStatuslineInstaller(filepath.Join(f.p.stateDir, "pl"), "/opt/termote/bin/termote", "release")
	f.p.statusline.managed = nil
	// An alias of the default dir is installed once.
	alias := filepath.Join(f.home, "alias-claude")
	if err := os.Symlink(filepath.Join(f.home, ".claude"), alias); err != nil {
		t.Skip(err)
	}
	f.p.seen("claude", alias)
	key := claudeAccountKey(canonicalDir(alias))
	rec = serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/statusline", `{"enabled":true,"dirs":["`+key+`"]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("install = %d %s", rec.Code, rec.Body)
	}
	if dirs := f.p.statusline.installedDirs(); len(dirs) != 1 {
		t.Fatalf("installed in %v", dirs)
	}
	// The report: only over the local socket.
	b, _ := json.Marshal(planReportInput{Dir: filepath.Join(f.home, ".claude"),
		Windows: []usageWindow{{UsedPercent: 12, WindowMinutes: 300, Kind: "session"}}})
	body := string(b)
	if rec := serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/report", body)); rec.Code != http.StatusNotFound {
		t.Fatalf("report over TCP = %d", rec.Code)
	}
	if rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, "/api/mux/plan-limits/report", body))); rec.Code != http.StatusNoContent {
		t.Fatalf("report = %d %s", rec.Code, rec.Body)
	}
	bad := `{"dir":"/x","windows":[{"usedPercent":1,"windowMinutes":300,"kind":"bogus"}]}`
	if rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, "/api/mux/plan-limits/report", bad))); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad report = %d", rec.Code)
	}
	if c, ok := accountOf(f.p.accountsFor(nil, false, true), "claude"); !ok || c.Source != "statusline" {
		t.Fatalf("account = %+v", c)
	}
	rec = serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/statusline", `{"enabled":false}`))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"outcome":"restored"`) {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}
}

// The overview carries the plan limits' accounts, also without any pane,
// and a view-only client gets them without an email.
func TestOverviewCarriesPlanLimits(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	f.p.accountsFor(nil, false, true)
	f.p.wait()
	a := newAgentAPI(nil)
	a.allowed = parseAllowedHosts("", false)
	a.planLimits = f.p
	rec := serve(http.HandlerFunc(a.handleOverview), apiRequest(http.MethodGet, "/api/mux/overview", ""))
	var res overviewResponse
	json.Unmarshal(rec.Body.Bytes(), &res)
	if len(res.Accounts) != 2 || res.Accounts[0].Email == "" {
		t.Fatalf("accounts = %+v", res.Accounts)
	}
	rec = serve(http.HandlerFunc(a.handleOverview), asView(apiRequest(http.MethodGet, "/api/mux/overview", "")))
	if strings.Contains(rec.Body.String(), "@example.test") {
		t.Fatalf("view-only overview has an email: %s", rec.Body)
	}
}

// The wrapper goes only into a pane directory the user confirmed.
func TestPlanLimitsStatuslineSkipsUnconfirmedDirs(t *testing.T) {
	f := newPlanFixture(t)
	h := planRoutes(t, f)
	f.p.statusline = newStatuslineInstaller(filepath.Join(f.p.stateDir, "pl"), "/opt/termote/bin/termote", "release")
	f.p.statusline.managed = nil
	pane := filepath.Join(f.home, "pane-claude")
	os.MkdirAll(pane, 0o700)
	f.p.seen("claude", pane)
	key := claudeAccountKey(canonicalDir(pane))
	rec := serve(h, apiRequest(http.MethodPost, "/api/mux/plan-limits/statusline", `{"enabled":true,"dirs":["`+key+`"]}`))
	if rec.Code != http.StatusOK || len(f.p.statusline.installedDirs()) != 1 {
		t.Fatalf("= %d %v", rec.Code, f.p.statusline.installedDirs())
	}
	if _, err := os.Stat(filepath.Join(pane, "settings.json")); err == nil {
		t.Fatal("wrote an unconfirmed pane dir's settings.json")
	}
}

// Another termote's clients get no email.
func TestOverviewNoEmailOverTheBridge(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	f.p.accountsFor(nil, false, true)
	f.p.wait()
	a := newAgentAPI(nil)
	a.allowed = parseAllowedHosts("", false)
	a.planLimits = f.p
	req := apiRequest(http.MethodGet, "/api/mux/overview", "")
	req = req.WithContext(context.WithValue(req.Context(), bridgeKey{}, true))
	rec := serve(http.HandlerFunc(a.handleOverview), req)
	if strings.Contains(rec.Body.String(), "@example.test") {
		t.Fatalf("bridge overview has an email: %s", rec.Body)
	}
}

// The overview asks the providers only with ?limits=1; without it, it
// carries what is kept.
func TestOverviewAsksPlanLimitsOnlyWithLimits(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	a := newAgentAPI(nil)
	a.allowed = parseAllowedHosts("", false)
	a.planLimits = f.p
	for range 2 {
		serve(http.HandlerFunc(a.handleOverview), apiRequest(http.MethodGet, "/api/mux/overview", ""))
		serve(http.HandlerFunc(a.handleOverview), apiRequest(http.MethodGet, "/api/mux/overview?limits=0", ""))
	}
	f.p.wait()
	if f.api.count() != 0 {
		t.Fatalf("overview without limits=1 asked the providers %d times", f.api.count())
	}
	serve(http.HandlerFunc(a.handleOverview), apiRequest(http.MethodGet, "/api/mux/overview?limits=1", ""))
	f.p.wait()
	if f.api.count() != 2 {
		t.Fatalf("overview with limits=1: %d requests", f.api.count())
	}
	rec := serve(http.HandlerFunc(a.handleOverview), apiRequest(http.MethodGet, "/api/mux/overview", ""))
	var res overviewResponse
	json.Unmarshal(rec.Body.Bytes(), &res)
	if len(res.Accounts) != 2 {
		t.Fatalf("kept accounts = %+v", res.Accounts)
	}
}
