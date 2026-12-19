package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	fakeClaudeToken = "sk-ant-oat01-FAKE-claude-token"
	fakeCodexToken  = "FAKE-codex-access-token"
)

// fakeUsageAPI answers the usage APIs from the fixtures and counts the
// requests, with the tokens they carried.
type fakeUsageAPI struct {
	mu       sync.Mutex
	requests []*http.Request
	status   map[string]int // host -> status (default 200)
	header   http.Header
	// during runs inside each request, before it is answered
	during func()
}

func (f *fakeUsageAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.during != nil {
		f.during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	status := http.StatusOK
	if s, ok := f.status[r.URL.Host]; ok {
		status = s
	}
	body := ""
	if status == http.StatusOK {
		name := "claude_usage.json"
		if r.URL.Host == "chatgpt.com" {
			name = "codex_usage.json"
		}
		b, err := os.ReadFile(filepath.Join("testdata", "plan_limits", name))
		if err != nil {
			return nil, err
		}
		body = string(b)
	}
	h := f.header
	if h == nil {
		h = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (f *fakeUsageAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// countTo is the number of requests to host.
func (f *fakeUsageAPI) countTo(host string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if r.URL.Host == host {
			n++
		}
	}
	return n
}

// planFixture is a planLimits over a temp home with both logins, a fake API
// and a reader that counts every file opened.
type planFixture struct {
	p     *planLimits
	api   *fakeUsageAPI
	home  string
	mu    sync.Mutex
	opens []string
}

func newPlanFixture(t *testing.T) *planFixture {
	t.Helper()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".claude", ".credentials.json"),
		`{"claudeAiOauth":{"accessToken":"`+fakeClaudeToken+`","refreshToken":"FAKE-refresh","expiresAt":4102444800000,"subscriptionType":"max"}}`)
	writeFile(t, filepath.Join(home, ".claude.json"), `{"oauthAccount":{"emailAddress":"demo@example.test"},"projects":{}}`)
	idPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"codex@example.test","https://api.openai.com/auth":{"chatgpt_plan_type":"plus"}}`))
	writeFile(t, filepath.Join(home, ".codex", "auth.json"),
		`{"tokens":{"access_token":"`+fakeCodexToken+`","account_id":"acct-FAKE","id_token":"x.`+idPayload+`.y","refresh_token":"FAKE"}}`)
	f := &planFixture{api: &fakeUsageAPI{status: map[string]int{}}, home: home}
	f.p = newPlanLimits(t.TempDir(), home, "", "")
	f.p.goos = "linux"
	f.p.keychain = nil
	f.p.client = &http.Client{Transport: f.api}
	f.p.readFile = func(dir, name string, limit int64) ([]byte, error) {
		f.mu.Lock()
		f.opens = append(f.opens, filepath.Join(dir, name))
		f.mu.Unlock()
		return readPlanFile(dir, name, limit)
	}
	return f
}

func (f *planFixture) opened() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.opens...)
}

// read asks for the accounts twice: the first starts the reads, the second
// shows them.
func (f *planFixture) read(viewOnly bool) []overviewAccount {
	f.p.accountsFor(nil, viewOnly, true)
	f.p.wait()
	return f.p.accountsFor(nil, viewOnly, true)
}

func accountOf(accs []overviewAccount, agent string) (overviewAccount, bool) {
	for _, a := range accs {
		if a.Agent == agent {
			return a, true
		}
	}
	return overviewAccount{}, false
}

func TestPlanLimitsWithoutConsentReadsNothing(t *testing.T) {
	f := newPlanFixture(t)
	f.p.seen("claude", filepath.Join(f.home, "other-claude"))
	accs := f.read(false)
	if len(accs) != 0 {
		t.Fatalf("accounts = %+v, want none", accs)
	}
	if o := f.opened(); len(o) != 0 {
		t.Fatalf("opened %v without consent", o)
	}
	if n := f.api.count(); n != 0 {
		t.Fatalf("%d requests without consent", n)
	}
	if err := f.p.refresh(); !errors.Is(err, errPlanOff) {
		t.Fatalf("refresh = %v, want errPlanOff", err)
	}
}

func TestPlanLimitsReadsDefaultAccounts(t *testing.T) {
	f := newPlanFixture(t)
	logs := captureLogs(t)
	if _, err := f.p.setConsent(true, nil); err != nil {
		t.Fatal(err)
	}
	accs := f.read(false)
	c, ok := accountOf(accs, "claude")
	if !ok || c.State != "ok" || c.Source != "api" || c.Plan != "max" || c.Email != "demo@example.test" {
		t.Fatalf("claude account = %+v", c)
	}
	if len(c.Windows) != 3 || c.Windows[2].Model != "Fable" || c.Windows[0].Kind != "session" || c.Windows[0].WindowMinutes != 300 {
		t.Fatalf("claude windows = %+v", c.Windows)
	}
	x, ok := accountOf(accs, "codex")
	if !ok || x.State != "ok" || x.Plan != "plus" || x.Email != "codex@example.test" || len(x.Windows) != 3 {
		t.Fatalf("codex account = %+v", x)
	}
	if x.Key != accountKey(filepath.Join(f.home, ".codex")) {
		t.Fatal("the Codex account's key changed")
	}
	for _, r := range f.api.requests {
		auth := r.Header.Get("Authorization")
		switch r.URL.String() {
		case claudeUsageURL:
			if auth != "Bearer "+fakeClaudeToken || r.Header.Get("anthropic-beta") != claudeUsageBeta {
				t.Fatalf("claude request headers: %v", r.Header)
			}
		case codexUsageURL:
			if auth != "Bearer "+fakeCodexToken || r.Header.Get("ChatGPT-Account-Id") != "acct-FAKE" {
				t.Fatalf("codex request headers: %v", r.Header)
			}
		default:
			t.Fatalf("request to %s", r.URL)
		}
	}
	// A view-only client gets no email.
	for _, a := range f.p.accountsFor(nil, true, true) {
		if a.Email != "" {
			t.Fatalf("view-only account has an email: %+v", a)
		}
	}
	// No token in the response or the logs.
	b, _ := json.Marshal(accs)
	for _, tok := range []string{fakeClaudeToken, fakeCodexToken, "acct-FAKE", "FAKE-refresh"} {
		if strings.Contains(string(b), tok) || strings.Contains(logs.String(), tok) {
			t.Fatalf("%s leaked", tok)
		}
	}
	// Read again only after planRefreshEvery.
	n := f.api.count()
	f.read(false)
	if f.api.count() != n {
		t.Fatal("read again before planRefreshEvery")
	}
}

func TestPlanLimitsPaneDirNeedsItsOwnConsent(t *testing.T) {
	f := newPlanFixture(t)
	other := filepath.Join(f.home, "work-claude")
	writeFile(t, filepath.Join(other, ".credentials.json"), `{"claudeAiOauth":{"accessToken":"OTHER","expiresAt":4102444800000}}`)
	f.p.seen("claude", other)
	// The dir as read: its symlinks (and Windows short names) resolved
	read := canonicalDir(other)
	if _, err := f.p.setConsent(true, nil); err != nil {
		t.Fatal(err)
	}
	f.read(false)
	for _, o := range f.opened() {
		if strings.HasPrefix(o, read) {
			t.Fatalf("read %s before its confirm", o)
		}
	}
	v := f.p.view(true)
	if len(v.Consent.PendingDirs) != 1 || v.Consent.PendingDirs[0].Name != read {
		t.Fatalf("pending = %+v", v.Consent.PendingDirs)
	}
	if vv := f.p.view(false); vv.Consent.PendingDirs[0].Name != "" || vv.Places != nil {
		t.Fatalf("a view-only client sees paths: %+v", vv)
	}
	if n, err := f.p.setConsent(true, []string{v.Consent.PendingDirs[0].Key}); err != nil || n != 1 {
		t.Fatalf("confirm = %d, %v", n, err)
	}
	// The confirm survives a restart (the file), the pane must be seen again.
	p2 := newPlanLimits(f.p.stateDir, f.home, "", "")
	p2.seen("claude", other)
	if len(p2.readDirs()) != 3 {
		t.Fatalf("dirs after restart = %+v", p2.readDirs())
	}
	f.read(false)
	wasRead := false
	for _, o := range f.opened() {
		wasRead = wasRead || strings.HasPrefix(o, read)
	}
	if !wasRead {
		t.Fatal("the confirmed dir was not read")
	}
	// Turning the consent off forgets the confirms.
	if _, err := f.p.setConsent(false, nil); err != nil {
		t.Fatal(err)
	}
	if c := loadPlanConsent(f.p.stateDir); c.Enabled || len(c.Dirs) != 0 {
		t.Fatalf("consent after off = %+v", c)
	}
}

func TestPlanLimitsRefusedLoginWaitsForANewOne(t *testing.T) {
	f := newPlanFixture(t)
	f.api.status["api.anthropic.com"] = http.StatusUnauthorized
	if _, err := f.p.setConsent(true, nil); err != nil {
		t.Fatal(err)
	}
	cred := filepath.Join(f.home, ".claude", ".credentials.json")
	before, _ := os.ReadFile(cred)
	c, _ := accountOf(f.read(false), "claude")
	if c.State != "expired" {
		t.Fatalf("state = %q, want expired", c.State)
	}
	if after, _ := os.ReadFile(cred); string(after) != string(before) {
		t.Fatal("the login file was written")
	}
	clock := time.Now().Add(planRefreshEvery + time.Minute)
	f.p.now = func() time.Time { return clock }
	n := f.api.countTo("api.anthropic.com")
	f.read(false)
	if f.api.countTo("api.anthropic.com") != n {
		t.Fatal("sent again with the same login")
	}
	// Claude Code signed in again: the file changed.
	os.Chtimes(cred, clock, clock)
	f.read(false)
	if f.api.countTo("api.anthropic.com") == n {
		t.Fatal("not sent after the login changed")
	}
}

func TestPlanLimitsExpiredTokenIsNotSent(t *testing.T) {
	f := newPlanFixture(t)
	writeFile(t, filepath.Join(f.home, ".claude", ".credentials.json"),
		`{"claudeAiOauth":{"accessToken":"`+fakeClaudeToken+`","expiresAt":1000}}`)
	f.p.setConsent(true, nil)
	c, _ := accountOf(f.read(false), "claude")
	if c.State != "expired" {
		t.Fatalf("state = %q", c.State)
	}
	for _, r := range f.api.requests {
		if r.URL.Host == "api.anthropic.com" {
			t.Fatal("an expired token was sent")
		}
	}
}

func TestPlanLimitsRateLimitedBacksOff(t *testing.T) {
	f := newPlanFixture(t)
	f.api.status["chatgpt.com"] = http.StatusTooManyRequests
	f.api.header = http.Header{"Retry-After": {"3600"}}
	f.p.setConsent(true, nil)
	f.read(false)
	n := f.api.count()
	clock := time.Now().Add(planRefreshEvery + time.Minute)
	f.p.now = func() time.Time { return clock }
	f.read(false)
	codex := 0
	for _, r := range f.api.requests[n:] {
		if r.URL.Host == "chatgpt.com" {
			codex++
		}
	}
	if codex != 0 {
		t.Fatal("sent again within Retry-After")
	}
}

func TestPlanLimitsFreshStatuslineSkipsTheAPI(t *testing.T) {
	f := newPlanFixture(t)
	f.p.statusline = newStatuslineInstaller(f.p.stateDir, "/opt/termote/bin/termote", "release")
	dir := canonicalDir(filepath.Join(f.home, ".claude"))
	f.p.statusline.saveManifest(statuslineManifest{Entries: []statuslineEntry{{Dir: dir, StatusLine: json.RawMessage("null")}}})
	if !f.p.report(dir, []usageWindow{{UsedPercent: 21, WindowMinutes: 300, Kind: "session"}}) {
		t.Fatal("report refused")
	}
	if f.p.report(filepath.Join(f.home, "elsewhere"), nil) {
		t.Fatal("a report of a dir without the wrapper was kept")
	}
	// Without consent, the status line alone shows the account.
	c, ok := accountOf(f.read(false), "claude")
	if !ok || c.Source != "statusline" || c.Windows[0].UsedPercent != 21 {
		t.Fatalf("account = %+v", c)
	}
	f.p.setConsent(true, nil)
	f.read(false)
	for _, r := range f.api.requests {
		if r.URL.Host == "api.anthropic.com" {
			t.Fatal("the API was called while the status line was fresh")
		}
	}
	// Stale: the API again.
	clock := time.Now().Add(planFreshFor + time.Minute)
	f.p.now = func() time.Time { return clock }
	if c, _ := accountOf(f.read(false), "claude"); c.Source != "api" {
		t.Fatalf("source after the report went stale = %q", c.Source)
	}
}

func TestPlanLimitsKeepsTranscriptLimitsWhenTheAPIFails(t *testing.T) {
	f := newPlanFixture(t)
	f.api.status["chatgpt.com"] = http.StatusInternalServerError
	f.p.setConsent(true, nil)
	key := accountKey(filepath.Join(f.home, ".codex"))
	transcript := []overviewAccount{{Key: key, Agent: "codex", Plan: "pro", UpdatedAt: "2026-11-29T00:00:00.000Z",
		Windows: []usageWindow{{UsedPercent: 9, WindowMinutes: 300}}}}
	f.p.accountsFor(transcript, false, true)
	f.p.wait()
	accs := f.p.accountsFor(transcript, false, true)
	x, _ := accountOf(accs, "codex")
	if x.State != "unavailable" || len(x.Windows) != 1 || x.Windows[0].UsedPercent != 9 || x.Source != "transcript" {
		t.Fatalf("codex = %+v", x)
	}
}

func TestPlanLimitsManualRefreshThrottled(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	if err := f.p.refresh(); err != nil {
		t.Fatal(err)
	}
	if n := f.api.count(); n != 2 {
		t.Fatalf("%d requests, want 2", n)
	}
	if err := f.p.refresh(); !errors.Is(err, errPlanThrottled) {
		t.Fatalf("second refresh = %v", err)
	}
}

func TestPlanLimitsRegistryBounded(t *testing.T) {
	f := newPlanFixture(t)
	for i := range planRegistryMax + 4 {
		f.p.seen("codex", filepath.Join(f.home, "codex-"+string(rune('a'+i))))
	}
	f.p.seen("codex", filepath.Join(f.home, ".codex")) // the default: not kept
	f.p.seen("codex", "relative/dir")
	if n := len(f.p.registry); n != planRegistryMax {
		t.Fatalf("registry holds %d", n)
	}
	clock := time.Now().Add(planRegistryKeep + time.Minute)
	f.p.now = func() time.Time { return clock }
	f.p.setConsent(true, nil)
	if v := f.p.view(true); len(v.Consent.PendingDirs) != 0 {
		t.Fatalf("expired dirs still pending: %d", len(v.Consent.PendingDirs))
	}
}

func TestClaudeAccountKeyIsApartFromCodex(t *testing.T) {
	if claudeAccountKey("/x") == accountKey("/x") {
		t.Fatal("a Claude dir and a CODEX_HOME of the same path share a key")
	}
}

func TestReadPlanFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "home", ".claude", "auth.json"), `{}`)
	writeFile(t, filepath.Join(dir, "secret.json"), `{}`)
	// The config dir itself a symlink (a dotfile manager): read.
	link := filepath.Join(dir, "link-claude")
	if err := os.Symlink(filepath.Join(dir, "home", ".claude"), link); err != nil {
		t.Skip(err)
	}
	if _, err := readPlanFile(link, "auth.json", 1024); err != nil {
		t.Fatalf("through a symlinked dir: %v", err)
	}
	// A symlink inside pointing out: refused.
	os.Symlink(filepath.Join(dir, "secret.json"), filepath.Join(dir, "home", ".claude", "out.json"))
	if _, err := readPlanFile(filepath.Join(dir, "home", ".claude"), "out.json", 1024); !errors.Is(err, errPlanUnreadable) {
		t.Fatalf("symlink out = %v", err)
	}
	if _, err := readPlanFile(filepath.Join(dir, "home", ".claude"), "../../secret.json", 1024); err == nil {
		t.Fatal("a name escaping the dir was read")
	}
	if _, err := readPlanFile(filepath.Join(dir, "home", ".claude"), "missing.json", 1024); !errors.Is(err, errPlanNoLogin) {
		t.Fatalf("missing = %v", err)
	}
	writeFile(t, filepath.Join(dir, "big.json"), strings.Repeat("x", 2048))
	if _, err := readPlanFile(dir, "big.json", 1024); !errors.Is(err, errPlanUnreadable) {
		t.Fatalf("too large = %v", err)
	}
	if _, err := readPlanFile("relative", "x", 1); err == nil {
		t.Fatal("a relative dir was read")
	}
}

func TestParseClaudeUsage(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	b, _ := os.ReadFile("testdata/plan_limits/claude_usage_legacy.json")
	w, err := parseClaudeUsage(b, now)
	if err != nil || len(w) != 3 || w[2].Model != "Opus" || w[1].UsedPercent != 30 || w[0].ResetsAt != "2026-11-29T12:00:00Z" {
		t.Fatalf("legacy = %+v, %v", w, err)
	}
	if _, err := parseClaudeUsage([]byte("nope"), now); err == nil {
		t.Fatal("bad JSON parsed")
	}
	var sl struct {
		RateLimits claudeUsageJSON `json:"rate_limits"`
	}
	b, _ = os.ReadFile("testdata/plan_limits/claude_statusline.json")
	json.Unmarshal(b, &sl)
	w = claudeWindowsOf(sl.RateLimits, now)
	if len(w) != 3 || w[1].ResetsAt != "" || w[2].Model != "Fable" || w[0].UsedPercent != 21 {
		t.Fatalf("status line = %+v", w)
	}
	// An older status line: five_hour with used_percentage, epoch reset.
	w, _ = parseClaudeUsage([]byte(`{"five_hour":{"used_percentage":150,"resets_at":1795003200}}`), now)
	if len(w) != 1 || w[0].UsedPercent != 100 || w[0].ResetsAt == "" {
		t.Fatalf("old status line = %+v", w)
	}
}

func TestParseCodexUsage(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	b, _ := os.ReadFile("testdata/plan_limits/codex_usage.json")
	plan, w, err := parseCodexUsage(b, now)
	if err != nil || plan != "plus" || len(w) != 3 {
		t.Fatalf("= %q %+v %v", plan, w, err)
	}
	if w[0].Kind != "session" || w[1].Kind != "weekly" || w[1].WindowMinutes != 10080 || w[2].Label != "GPT-5.3-Codex-Spark" ||
		w[2].ResetsAt != "2026-11-29T10:00:00Z" {
		t.Fatalf("windows = %+v", w)
	}
	b, _ = os.ReadFile("testdata/plan_limits/codex_usage_free.json")
	plan, w, _ = parseCodexUsage(b, now)
	if plan != "free" || len(w) != 1 || w[0].Kind != "monthly" {
		t.Fatalf("free = %q %+v", plan, w)
	}
	if _, _, err := parseCodexUsage([]byte(`{}`), now); err == nil {
		t.Fatal("an answer without rate_limit parsed")
	}
}

func TestCodexLoginWithoutTokens(t *testing.T) {
	if _, err := parseCodexLogin([]byte(`{"OPENAI_API_KEY":"sk-x","tokens":null}`)); !errors.Is(err, errPlanNoLogin) {
		t.Fatalf("API key login = %v", err)
	}
}

func TestClaudeKeychain(t *testing.T) {
	home := t.TempDir()
	p := newPlanLimits("", home, "", "")
	p.goos = "darwin"
	p.getenv = func(string) string { return "demo" }
	key := make([]byte, 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, 12)
	sealed := gcm.Seal(nil, nonce, []byte(`{"claudeAiOauth":{"accessToken":"OVERFLOW","subscriptionType":"pro"}}`), nil)
	items := map[string]string{
		"Claude Code-credentials":            `{"keychainOverflow":{"slot":"a","key":"` + base64.StdEncoding.EncodeToString(key) + `"}}`,
		"Claude Code-credentials-overflow-a": base64.StdEncoding.EncodeToString(append(nonce, sealed...)),
	}
	var asked []string
	p.keychain = func(_ context.Context, service, account string) ([]byte, error) {
		asked = append(asked, service+"/"+account)
		v, ok := items[service]
		if !ok {
			return nil, errPlanNoLogin
		}
		return []byte(v), nil
	}
	l, err := p.readClaudeLogin(context.Background(), p.defaultDirs()[0])
	if err != nil || l.token != "OVERFLOW" || l.plan != "pro" {
		t.Fatalf("= %+v %v (asked %v)", l, err, asked)
	}
	if asked[0] != "Claude Code-credentials/demo" {
		t.Fatalf("asked %v", asked)
	}
	// A CLAUDE_CONFIG_DIR has the hashed item; without one in the
	// Keychain, its login file is read.
	other := filepath.Join(home, "cc")
	writeFile(t, filepath.Join(other, ".credentials.json"), `{"claudeAiOauth":{"accessToken":"FILE"}}`)
	l, err = p.readClaudeLogin(context.Background(), planDir{agent: "claude", path: other})
	if err != nil || l.token != "FILE" || !strings.HasPrefix(asked[len(asked)-1], "Claude Code-credentials-") {
		t.Fatalf("= %+v %v (asked %v)", l, err, asked)
	}
	// A refused Keychain read is unreadable, not the file.
	p.keychain = func(context.Context, string, string) ([]byte, error) { return nil, errPlanUnreadable }
	if _, err := p.readClaudeLogin(context.Background(), planDir{agent: "claude", path: other}); !errors.Is(err, errPlanUnreadable) {
		t.Fatalf("refused = %v", err)
	}
}

func TestPlanConsentFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plan-limits")
	if c := loadPlanConsent(dir); c.Enabled {
		t.Fatal("consent without a file")
	}
	c := planConsent{}
	c.enable(true, time.Now())
	c.confirm("claude", "/x/claude")
	if err := savePlanConsent(dir, c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, planConsentFile))
	if strings.Contains(string(b), "/x/claude") {
		t.Fatal("a path was written")
	}
	if got := loadPlanConsent(dir); !got.Enabled || !got.allows("claude", "/x/claude") || got.allows("codex", "/x/claude") {
		t.Fatalf("loaded %+v", got)
	}
	if err := revokePlanLimitsConsent(dir); err != nil || loadPlanConsent(dir).Enabled {
		t.Fatal("not revoked")
	}
	if err := revokePlanLimitsConsent(dir); err != nil {
		t.Fatal(err)
	}
}

// A refused Keychain prompt or an unreadable login is not asked again on
// its own, only after a refresh.
func TestPlanLimitsUnreadableWaitsForARefresh(t *testing.T) {
	f := newPlanFixture(t)
	f.p.goos = "darwin"
	asked := 0
	f.p.keychain = func(context.Context, string, string) ([]byte, error) {
		asked++
		return nil, errPlanUnreadable
	}
	f.p.setConsent(true, nil)
	if c, _ := accountOf(f.read(false), "claude"); c.State != "unreadable" {
		t.Fatalf("state = %q", c.State)
	}
	n := asked
	clock := time.Now().Add(planRefreshEvery + time.Minute)
	f.p.now = func() time.Time { return clock }
	f.read(false)
	if asked != n {
		t.Fatal("the Keychain was asked again without a refresh")
	}
	f.p.refresh()
	if asked == n {
		t.Fatal("a refresh did not ask the Keychain")
	}
}

// A read scheduled before the consent was taken back reads nothing.
func TestPlanLimitsConsentOffStopsScheduledReads(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	d := f.p.defaultDirs()[1]
	acc := &planAccount{dir: d, inflight: true}
	f.p.setConsent(false, nil)
	f.p.fetch(acc, false)
	if len(f.opened()) != 0 || f.api.count() != 0 {
		t.Fatal("read after the consent was taken back")
	}
	if acc.inflight {
		t.Fatal("left in flight")
	}
}

// Only a client that shows the limits starts a read: any other read of the
// overview gets what is kept, and the provider is asked again only once
// planRefreshEvery has passed.
func TestPlanLimitsReadsOnlyWhenAsked(t *testing.T) {
	f := newPlanFixture(t)
	if _, err := f.p.setConsent(true, nil); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if accs := f.p.accountsFor(nil, false, false); len(accs) != 0 {
			t.Fatalf("accounts before any read = %+v", accs)
		}
	}
	f.p.wait()
	if f.api.count() != 0 || len(f.opened()) != 0 {
		t.Fatalf("read without being asked: %d requests, %v", f.api.count(), f.opened())
	}
	f.read(false)
	n := f.api.count()
	if n != 2 {
		t.Fatalf("requests once asked = %d", n)
	}
	// Kept: a read that does not ask still shows them.
	if accs := f.p.accountsFor(nil, false, false); len(accs) != 2 || accs[0].State != "ok" {
		t.Fatalf("kept accounts = %+v", accs)
	}
	start := time.Now()
	f.p.now = func() time.Time { return start.Add(planRefreshEvery - time.Minute) }
	f.read(false)
	if f.api.count() != n {
		t.Fatal("asked the provider again before planRefreshEvery")
	}
	f.p.now = func() time.Time { return start.Add(planRefreshEvery + time.Minute) }
	f.p.accountsFor(nil, false, false)
	f.p.wait()
	if f.api.count() != n {
		t.Fatal("a read that does not ask started a read")
	}
	f.read(false)
	if f.api.count() != 2*n {
		t.Fatalf("requests after planRefreshEvery = %d", f.api.count())
	}
}

// Turning the consent off and on again, however often, asks no provider
// before planRefreshEvery has passed since the last request; off still
// forgets every reading.
func TestPlanLimitsConsentToggleAsksNothingAgain(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	f.read(false)
	n := f.api.count()
	if n != 2 {
		t.Fatalf("first read: %d requests", n)
	}
	for range 5 {
		if _, err := f.p.setConsent(false, nil); err != nil {
			t.Fatal(err)
		}
		if accs := f.p.accountsFor(nil, false, true); len(accs) != 0 {
			t.Fatalf("readings kept after off: %+v", accs)
		}
		if _, err := f.p.setConsent(true, nil); err != nil {
			t.Fatal(err)
		}
		f.p.accountsFor(nil, false, true)
		f.p.wait()
	}
	if f.api.count() != n {
		t.Fatalf("toggling the consent asked the providers: %d requests", f.api.count()-n)
	}
	start := time.Now()
	f.p.now = func() time.Time { return start.Add(planRefreshEvery + time.Minute) }
	if accs := f.read(false); len(accs) != 2 || f.api.count() != 2*n {
		t.Fatalf("after planRefreshEvery: %d requests, %+v", f.api.count(), accs)
	}
}

// Through the consent route too: turning it on again starts no read.
func TestPlanLimitsConsentRouteToggleAsksNothingAgain(t *testing.T) {
	f := newPlanFixture(t)
	h := planRoutes(t, f)
	for i := range 4 {
		on := i%2 == 0
		body := `{"enabled":false}`
		if on {
			body = `{"enabled":true}`
		}
		if rec := serve(h, asSession(apiRequest(http.MethodPost, "/api/mux/plan-limits/consent", body))); rec.Code != http.StatusOK {
			t.Fatalf("consent %v = %d", on, rec.Code)
		}
		f.p.wait()
	}
	serve(h, asSession(apiRequest(http.MethodPost, "/api/mux/plan-limits/consent", `{"enabled":true}`)))
	f.p.wait()
	if f.api.count() != 2 {
		t.Fatalf("requests after toggling = %d, want the first 2 only", f.api.count())
	}
}

// An answer that arrives after the consent was taken back is dropped; when
// it was asked is kept.
func TestPlanLimitsAnswerAfterConsentOffIsDropped(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	// Both accounts' requests must be in flight when the consent goes:
	// a read that has not started yet is never sent (fetch checks the
	// consent first), so it has no time asked to keep.
	var once sync.Once
	var inFlight sync.WaitGroup
	inFlight.Add(2)
	allIn := make(chan struct{})
	go func() { inFlight.Wait(); close(allIn) }()
	f.api.during = func() {
		inFlight.Done()
		select {
		case <-allIn:
		case <-time.After(10 * time.Second):
			t.Error("only one account's request was sent")
		}
		once.Do(func() { f.p.setConsent(false, nil) })
	}
	f.p.accountsFor(nil, false, true)
	f.p.wait()
	f.api.during = nil
	f.p.mu.Lock()
	for _, acc := range f.p.accounts {
		if acc.reading.state != "" || acc.tried.IsZero() {
			t.Errorf("account %s: reading %q, tried %v", acc.dir.agent, acc.reading.state, acc.tried)
		}
	}
	f.p.mu.Unlock()
	f.p.setConsent(true, nil)
	if accs := f.p.accountsFor(nil, false, true); len(accs) != 0 {
		t.Fatalf("a dropped answer shows: %+v", accs)
	}
}

// The read that asks first gets nothing yet: the providers are asked in the
// background. It names the agents being asked, so the client reads again
// soon rather than a poll later; once the answers are in, none is named.
func TestPlanLimitsNamesTheAgentsBeingAsked(t *testing.T) {
	f := newPlanFixture(t)
	if _, err := f.p.setConsent(true, nil); err != nil {
		t.Fatal(err)
	}
	hold := make(chan struct{})
	f.api.during = func() { <-hold }
	accs, loading := f.p.accountsWithLoading(nil, false, true)
	if len(accs) != 0 {
		t.Fatalf("accounts on the first read = %+v", accs)
	}
	if !slices.Equal(loading, []string{"claude", "codex"}) {
		t.Fatalf("loading = %v", loading)
	}
	// A read that does not ask is told nothing.
	if _, l := f.p.accountsWithLoading(nil, false, false); len(l) != 0 {
		t.Fatalf("loading without asking = %v", l)
	}
	close(hold)
	f.p.wait()
	accs, loading = f.p.accountsWithLoading(nil, false, true)
	if len(accs) != 2 || len(loading) != 0 {
		t.Fatalf("after the answers: accounts %+v, loading %v", accs, loading)
	}
}

// Without consent nothing is asked, so nothing is loading.
func TestPlanLimitsNothingLoadingWithoutConsent(t *testing.T) {
	f := newPlanFixture(t)
	if _, l := f.p.accountsWithLoading(nil, false, true); len(l) != 0 {
		t.Fatalf("loading without consent = %v", l)
	}
	f.p.wait()
	if f.api.count() != 0 {
		t.Fatal("asked a provider without consent")
	}
}

// The gate reads the highest share used of every reading kept, the age of
// that one, and none at all as unknown.
func TestPlanGateUse(t *testing.T) {
	var none *planLimits
	if u := none.gateUse(); u.Known {
		t.Errorf("nil %+v", u)
	}
	p := newPlanLimits("", t.TempDir(), "", "")
	clock := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return clock }
	if u := p.gateUse(); u.Known {
		t.Errorf("no reading %+v", u)
	}
	p.mu.Lock()
	p.reports = map[string]statuslineReading{
		"/a": {windows: []usageWindow{{UsedPercent: 40}, {UsedPercent: 91}}, at: clock.Add(-planFreshFor - time.Minute)},
		"/b": {windows: []usageWindow{{UsedPercent: 60}}, at: clock},
	}
	p.mu.Unlock()
	if u := p.gateUse(); !u.Known || u.Highest != 91 || !u.Stale {
		t.Errorf("readings %+v", u)
	}
	// A window that has reset since its reading counts no more.
	p.mu.Lock()
	p.reports["/a"] = statuslineReading{windows: []usageWindow{{UsedPercent: 95, ResetsAt: clock.Add(-time.Minute).Format(time.RFC3339)},
		{UsedPercent: 30, ResetsAt: clock.Add(time.Hour).Format(time.RFC3339)}}, at: clock.Add(-time.Hour)}
	p.mu.Unlock()
	if u := p.gateUse(); !u.Known || u.Highest != 60 || u.Stale {
		t.Errorf("after a reset %+v", u)
	}
	// At the same height, a fresh reading is the one shown, whatever the
	// order the map gives.
	p.mu.Lock()
	p.reports["/a"] = statuslineReading{windows: []usageWindow{{UsedPercent: 60}}, at: clock.Add(-time.Hour)}
	p.mu.Unlock()
	for range 20 {
		if u := p.gateUse(); u.Highest != 60 || u.Stale {
			t.Fatalf("tie %+v", u)
		}
	}
	// A failed refresh keeps the last limits: they still count, as stale.
	p.mu.Lock()
	p.reports = nil
	p.accounts = map[string]*planAccount{"x": {reading: planReading{state: planUnavailable,
		windows: []usageWindow{{UsedPercent: 95}}, at: clock.Add(-time.Hour)}}}
	p.mu.Unlock()
	if u := p.gateUse(); !u.Known || u.Highest != 95 || !u.Stale {
		t.Errorf("after a failed refresh %+v", u)
	}
}

// Failed refreshes in a row keep the last limits, marked unavailable: the
// dispatch gate keeps counting them until their windows reset.
func TestPlanLimitsKeepsLimitsAcrossFailures(t *testing.T) {
	f := newPlanFixture(t)
	f.p.setConsent(true, nil)
	first, ok := accountOf(f.read(false), "codex")
	if !ok || first.State != "ok" || len(first.Windows) == 0 {
		t.Fatalf("first = %+v", first)
	}
	f.api.mu.Lock()
	f.api.status["chatgpt.com"] = http.StatusInternalServerError
	f.api.mu.Unlock()
	for i := 1; i <= 2; i++ {
		clock := time.Now().Add(time.Duration(i) * (planRefreshEvery + time.Minute))
		f.p.now = func() time.Time { return clock }
		x, _ := accountOf(f.read(false), "codex")
		if x.State != "unavailable" || len(x.Windows) != len(first.Windows) || x.Windows[0].UsedPercent != first.Windows[0].UsedPercent {
			t.Fatalf("failure %d: %+v", i, x)
		}
	}
}
