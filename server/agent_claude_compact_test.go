package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestParseClaudeCompactEnv(t *testing.T) {
	for in, want := range map[string]int64{
		"400k":    400_000,
		" 400K ":  400_000,
		"1m":      1_000_000,
		"1.5m":    1_500_000,
		"250000":  250_000,
		"50000":   claudeCompactMin, // below the minimum reads as it
		"0":       0,
		"-5":      0,
		"abc":     0,
		"k":       0,
		"":        0,
		"1e12":    0,
		"300000x": 0,
	} {
		if got := parseClaudeCompactEnv(in); got != want {
			t.Errorf("parseClaudeCompactEnv(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestClaudeModelKey(t *testing.T) {
	for in, want := range map[string]string{
		"claude-opus-5-5":                       "claude-opus-5-5",
		"claude-opus-5-5[1m]":                   "claude-opus-5-5",
		"Claude-Sonnet-4-5-20250929":            "claude-sonnet-4-5",
		"us.anthropic.claude-opus-4-1-20250805": "claude-opus-4-1",
		"claude-fable-5":                        "claude-fable-5",
		"opus":                                  "opus",
	} {
		if got := claudeModelKey(in); got != want {
			t.Errorf("claudeModelKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustLayer(t *testing.T, js string) claudeSettingsLayer {
	t.Helper()
	l, ok := parseClaudeSettingsLayer([]byte(js))
	if !ok {
		t.Fatalf("parse %s", js)
	}
	return l
}

func TestClaudeCompactConfigured(t *testing.T) {
	// What /autocompact saves: the window of one model, in user settings.
	user := mustLayer(t, `{"modelSettings":{"claude-opus-5-5":{"autoCompactWindow":400000},"claude-sonnet-5-5":{"autoCompactWindow":"auto"}}}`)
	cases := []struct {
		name    string
		layers  []claudeSettingsLayer
		procEnv string
		model   string
		want    int64
	}{
		{"per model", []claudeSettingsLayer{user}, "", "claude-opus-5-5", 400_000},
		{"another spelling of the model", []claudeSettingsLayer{user}, "", "claude-opus-5-5[1m]", 400_000},
		{"auto for that model", []claudeSettingsLayer{user}, "", "claude-sonnet-5-5", 0},
		{"no setting for the model", []claudeSettingsLayer{user}, "", "claude-haiku-5-5", 0},
		{"a top-level key replaces the per-model values below it",
			[]claudeSettingsLayer{user, mustLayer(t, `{"autoCompactWindow":300000}`)}, "", "claude-opus-5-5", 300_000},
		{"a per-model value above a top-level one wins",
			[]claudeSettingsLayer{mustLayer(t, `{"autoCompactWindow":300000}`), user}, "", "claude-opus-5-5", 400_000},
		{"top-level auto above per-model values",
			[]claudeSettingsLayer{user, mustLayer(t, `{"autoCompactWindow":"auto"}`)}, "", "claude-opus-5-5", 0},
		{"a value below the minimum is no value",
			[]claudeSettingsLayer{user, mustLayer(t, `{"autoCompactWindow":5000}`)}, "", "claude-opus-5-5", 400_000},
		{"the process's environment over the settings", []claudeSettingsLayer{user}, "500k", "claude-opus-5-5", 500_000},
		{"the settings' env over the process's",
			[]claudeSettingsLayer{user, mustLayer(t, `{"env":{"CLAUDE_CODE_AUTO_COMPACT_WINDOW":"600k"}}`)}, "500k", "claude-opus-5-5", 600_000},
		{"an unusable variable is unset", []claudeSettingsLayer{user}, "lots", "claude-opus-5-5", 400_000},
		{"nothing", nil, "", "claude-opus-5-5", 0},
	}
	for _, c := range cases {
		if got := claudeCompactConfigured(c.layers, c.procEnv, c.model); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestClaudeCompactBoundsAndWindow(t *testing.T) {
	// The status line said 72% of a 1M model for 288k tokens: a 400k window.
	lo, hi, ok := claudeCompactBoundsOf(288_000, 72, 1_000_000)
	if !ok || lo > 400_000 || hi < 400_000 || hi-lo > 10_000 {
		t.Fatalf("bounds = %d..%d %v", lo, hi, ok)
	}
	b := claudeCompactBounds{lo: lo, hi: hi}
	if w := claudeCompactWindow(1_000_000, 0, b, true); w != 400_000 {
		t.Fatalf("auto window from the report = %d", w)
	}
	// A configured window the report allows stands, even an odd one.
	lo, hi, _ = claudeCompactBoundsOf(290_000, 71, 1_000_000)
	if w := claudeCompactWindow(1_000_000, 407_500, claudeCompactBounds{lo: lo, hi: hi}, true); w != 407_500 {
		t.Fatalf("configured = %d", w)
	}
	// The report proves the model's window: the settings were not applied.
	lo, hi, _ = claudeCompactBoundsOf(290_000, 29, 1_000_000)
	if w := claudeCompactWindow(1_000_000, 400_000, claudeCompactBounds{lo: lo, hi: hi}, true); w != 0 {
		t.Fatalf("model window = %d", w)
	}
	// Without a report: the configured window, at most the model's.
	if w := claudeCompactWindow(1_000_000, 400_000, claudeCompactBounds{}, false); w != 400_000 {
		t.Fatalf("no report = %d", w)
	}
	if w := claudeCompactWindow(200_000, 400_000, claudeCompactBounds{}, false); w != 200_000 {
		t.Fatalf("capped = %d", w)
	}
	for _, p := range []int64{0, 100} {
		if _, _, ok := claudeCompactBoundsOf(290_000, p, 1_000_000); ok {
			t.Fatalf("%d%% tells a range", p)
		}
	}
}

func TestClaudeCompactReportsExpire(t *testing.T) {
	r := newClaudeCompactReports()
	now := time.Unix(1_000_000, 0)
	r.now = func() time.Time { return now }
	id := "11111111-2222-3333-4444-555555555555"
	if !r.report(id, 290_000, 72, 1_000_000) {
		t.Fatal("report refused")
	}
	if _, ok := r.bounds(id); !ok {
		t.Fatal("no bounds")
	}
	now = now.Add(claudeCompactReportTTL)
	if _, ok := r.bounds(id); ok {
		t.Fatal("an old report still tells the window")
	}
	var nilReports *claudeCompactReports
	if nilReports.report(id, 1, 1, 1) {
		t.Fatal("nil store took a report")
	}
}

func TestApplyClaudeCompact(t *testing.T) {
	home := t.TempDir()
	claudeDir := filepath.Join(home, ".claude")
	project := filepath.Join(home, "project")
	writeFile(t, filepath.Join(claudeDir, "settings.json"),
		`{"statusLine":{"type":"command","command":"x"},"modelSettings":{"claude-opus-5-5":{"autoCompactWindow":400000}}}`)
	a := &agentAPI{claudeCompact: newClaudeCompactReports()}
	id := "11111111-2222-3333-4444-555555555555"
	s := AgentSession{Agent: "claude", ID: id, ClaudeDir: claudeDir}
	newUsage := func() *overviewUsage {
		window, pct, exact := contextShare("claude", 290_000, "claude-opus-5-5", 0, 0)
		return &overviewUsage{ContextTokens: 290_000, Model: "claude-opus-5-5", ContextWindow: window, ContextPercent: &pct, Exact: exact}
	}

	u := newUsage()
	a.applyClaudeCompact(s, u, project)
	if u.ContextWindow != 400_000 || *u.ContextPercent != 72.5 || !u.Exact {
		t.Fatalf("user settings: %+v %v", u, *u.ContextPercent)
	}
	// Project local settings turn it back to auto for this project.
	writeFile(t, filepath.Join(project, ".claude", "settings.local.json"), `{"autoCompactWindow":"auto"}`)
	u = newUsage()
	a.applyClaudeCompact(s, u, project)
	if u.ContextWindow != 1_000_000 || *u.ContextPercent != 29 {
		t.Fatalf("auto: %+v", u)
	}
	// A window Anthropic chose, which only the status line tells.
	a.claudeCompact.report(id, 290_000, 58, 1_000_000)
	u = newUsage()
	a.applyClaudeCompact(s, u, project)
	if u.ContextWindow != 500_000 || *u.ContextPercent != 58 {
		t.Fatalf("reported: %+v", u)
	}
	// Another agent is left alone.
	u = newUsage()
	a.applyClaudeCompact(AgentSession{Agent: "codex", ID: id}, u, project)
	if u.ContextWindow != 1_000_000 {
		t.Fatalf("codex: %+v", u)
	}
}

func TestPlanLimitsReportContext(t *testing.T) {
	f := newPlanFixture(t)
	a := newAgentAPI(nil)
	a.allowed = parseAllowedHosts("", false)
	a.planLimits = f.p
	mux := http.NewServeMux()
	a.registerPlanLimitsRoutes(mux)
	h := writeGuard(a.allowed, mux)
	id := "11111111-2222-3333-4444-555555555555"
	// A Windows path has backslashes: quote it as JSON.
	dirJSON, _ := json.Marshal(filepath.Join(f.home, ".claude"))
	dir := string(dirJSON)

	// The context alone, as an API key login reports it.
	body := `{"dir":` + dir + `,"windows":[],"context":{"session":"` + id + `","tokens":288000,"percent":72,"size":1000000}}`
	if rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, "/api/mux/plan-limits/report", body))); rec.Code != http.StatusNoContent {
		t.Fatalf("report = %d %s", rec.Code, rec.Body)
	}
	if b, ok := a.claudeCompact.bounds(id); !ok || b.lo > 400_000 || b.hi < 400_000 {
		t.Fatalf("bounds = %+v %v", b, ok)
	}
	for _, bad := range []string{
		`{"session":"not-a-session","tokens":1,"percent":1,"size":1}`,
		`{"session":"` + id + `","tokens":-1,"percent":1,"size":1}`,
		`{"session":"` + id + `","tokens":1,"percent":101,"size":1}`,
		`{"session":"` + id + `","tokens":1,"percent":1,"size":0}`,
	} {
		body := `{"dir":` + dir + `,"windows":[],"context":` + bad + `}`
		if rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, "/api/mux/plan-limits/report", body))); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d", bad, rec.Code)
		}
	}
}

func TestStatuslineReportOf(t *testing.T) {
	id := "11111111-2222-3333-4444-555555555555"
	now := time.Unix(1_800_000_000, 0)
	in := `{"session_id":"` + id + `","context_window":{"total_input_tokens":288000,"context_window_size":1000000,"used_percentage":72,"remaining_percentage":28}}`
	r, ok := statuslineReportOf("/home/u/.claude", []byte(in), now)
	if !ok || len(r.Windows) != 0 || r.Context == nil ||
		*r.Context != (statuslineContext{Session: id, Tokens: 288_000, Percent: 72, Size: 1_000_000}) {
		t.Fatalf("context only = %+v %v", r, ok)
	}
	// Before the first request Claude Code sends null percentages: nothing.
	if _, ok := statuslineReportOf("/d", []byte(`{"session_id":"`+id+`","context_window":{"total_input_tokens":0,"context_window_size":1000000,"used_percentage":null}}`), now); ok {
		t.Fatal("a report without a percentage")
	}
	// A number out of range leaves the context out, not the limits.
	in = `{"session_id":"` + id + `","rate_limits":{"five_hour":{"used_percentage":42,"resets_at":1800003600}},` +
		`"context_window":{"total_input_tokens":1e300,"context_window_size":1000000,"used_percentage":72}}`
	r, ok = statuslineReportOf("/d", []byte(in), now)
	if !ok || len(r.Windows) == 0 || r.Context != nil {
		t.Fatalf("limits only = %+v %v", r, ok)
	}
	if _, ok := statuslineReportOf("/d", []byte(`not json`), now); ok {
		t.Fatal("not JSON")
	}
}
