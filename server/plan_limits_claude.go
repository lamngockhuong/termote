package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Claude Code's plan limits, read with the user's own login once the consent
// is on (plan_limits_consent.go). Where the login is read, and only there:
//
//   - Linux, Windows: <dir>/.credentials.json, claudeAiOauth.accessToken,
//     expiresAt and subscriptionType;
//   - macOS: the Keychain item Claude Code keeps it in (claudeKeychainService),
//     through /usr/bin/security with argv and a timeout, else the file above;
//   - the email: oauthAccount.emailAddress of <dir>/.claude.json when dir
//     came from CLAUDE_CONFIG_DIR, of $HOME/.claude.json when dir is
//     ~/.claude.
//
// The token goes to claudeUsageURL alone and lives for that one request.

const (
	claudeUsageURL  = "https://api.anthropic.com/api/oauth/usage"
	claudeUsageBeta = "oauth-2025-04-20"
	// claudeCredFile is the login file Claude Code writes where no
	// Keychain holds it.
	claudeCredFile = ".credentials.json"
	// claudeStateFile holds the account's email (oauthAccount); it also
	// holds every project's history, hence its larger limit.
	claudeStateFile    = ".claude.json"
	claudeStateMaxSize = 16 << 20
)

// planCredMaxSize bounds a login file read.
const planCredMaxSize = 64 << 10

// claudeLogin is what is kept of Claude Code's login.
type claudeLogin struct {
	token     string
	expiresAt time.Time // zero: unknown
	plan      string
}

type claudeCredJSON struct {
	ClaudeAiOauth *struct {
		AccessToken      string  `json:"accessToken"`
		ExpiresAt        float64 `json:"expiresAt"`
		SubscriptionType string  `json:"subscriptionType"`
	} `json:"claudeAiOauth"`
	// KeychainOverflow: on macOS a login too large for one Keychain item
	// sits, encrypted, in a second item named by Slot, under Key.
	KeychainOverflow *struct {
		Slot string `json:"slot"`
		Key  string `json:"key"`
	} `json:"keychainOverflow"`
}

// parseClaudeLogin keeps the token, its expiry and the plan of a login JSON.
func parseClaudeLogin(b []byte) (claudeLogin, error) {
	var c claudeCredJSON
	if err := json.Unmarshal(b, &c); err != nil {
		return claudeLogin{}, errors.New("login file is not JSON")
	}
	return claudeLoginOf(c)
}

func claudeLoginOf(c claudeCredJSON) (claudeLogin, error) {
	o := c.ClaudeAiOauth
	if o == nil || o.AccessToken == "" {
		return claudeLogin{}, errPlanNoLogin
	}
	l := claudeLogin{token: o.AccessToken, plan: o.SubscriptionType}
	if o.ExpiresAt > 0 && o.ExpiresAt < math.MaxInt64/2 {
		l.expiresAt = time.UnixMilli(int64(o.ExpiresAt))
	}
	return l, nil
}

// claudeKeychainService is the Keychain item Claude Code keeps its login in:
// "Claude Code-credentials", with the first 8 hex digits of the sha256 of
// its config dir appended when CLAUDE_CONFIG_DIR names one (Claude Code
// 2.1.332, wje). isDefault: dir is the default ~/.claude.
func claudeKeychainService(dir string, isDefault bool) string {
	s := "Claude Code-credentials"
	if !isDefault {
		sum := sha256.Sum256([]byte(dir))
		s += "-" + hex.EncodeToString(sum[:])[:8]
	}
	return s
}

// readClaudeLogin reads the login of a Claude config dir: the Keychain on
// macOS, else (or when the Keychain has none) the login file.
func (p *planLimits) readClaudeLogin(ctx context.Context, d planDir) (claudeLogin, error) {
	if p.goos == "darwin" && p.keychain != nil {
		l, err := p.readClaudeKeychain(ctx, d)
		if err == nil || !errors.Is(err, errPlanNoLogin) {
			return l, err
		}
	}
	b, err := p.readFile(d.path, claudeCredFile, planCredMaxSize)
	if err != nil {
		return claudeLogin{}, err
	}
	return parseClaudeLogin(b)
}

// readClaudeKeychain reads the login from the Keychain, following an overflow
// item when the first one points to it.
func (p *planLimits) readClaudeKeychain(ctx context.Context, d planDir) (claudeLogin, error) {
	service := p.keychainService(d)
	b, err := p.keychain(ctx, service, p.keychainAccount())
	if err != nil {
		return claudeLogin{}, err
	}
	var c claudeCredJSON
	if json.Unmarshal(b, &c) != nil {
		return claudeLogin{}, errPlanUnreadable
	}
	if c.ClaudeAiOauth == nil && c.KeychainOverflow != nil {
		o := c.KeychainOverflow
		if o.Slot != "a" && o.Slot != "b" {
			return claudeLogin{}, errPlanUnreadable
		}
		sealed, err := p.keychain(ctx, service+"-overflow-"+o.Slot, p.keychainAccount())
		if err != nil {
			return claudeLogin{}, err
		}
		plain, err := openKeychainOverflow(o.Key, strings.TrimSpace(string(sealed)))
		if err != nil {
			return claudeLogin{}, errPlanUnreadable
		}
		var inner claudeCredJSON
		if json.Unmarshal(plain, &inner) != nil {
			return claudeLogin{}, errPlanUnreadable
		}
		return claudeLoginOf(inner)
	}
	return claudeLoginOf(c)
}

// openKeychainOverflow decrypts an overflow item: base64 of a 12-byte nonce,
// the AES-256-GCM ciphertext and its 16-byte tag, under the base64 key.
func openKeychainOverflow(key64, sealed64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(key64)
	if err != nil || len(key) != 32 {
		return nil, errors.New("bad key")
	}
	data, err := base64.StdEncoding.DecodeString(sealed64)
	if err != nil || len(data) < 12+16 {
		return nil, errors.New("bad data")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, data[:12], data[12:], nil)
}

// isHomeClaude reports whether a (canonical) Claude config dir is ~/.claude,
// the one Claude Code uses without CLAUDE_CONFIG_DIR.
func (p *planLimits) isHomeClaude(path string) bool {
	return path == canonicalDir(filepath.Join(p.home, ".claude"))
}

// keychainService is the Keychain item of a Claude config dir: the plain
// one for ~/.claude, else suffixed with the hash of CLAUDE_CONFIG_DIR as
// start saved it (the default dir) or as resolved (a pane's: a symlinked
// one then misses, and its login file is read instead).
func (p *planLimits) keychainService(d planDir) string {
	if p.isHomeClaude(d.path) {
		return claudeKeychainService("", true)
	}
	raw := d.path
	if d.isDefault {
		raw = p.claudeDefault
	}
	return claudeKeychainService(raw, false)
}

// keychainAccount is the account Claude Code files its Keychain item under:
// $USER when it is a plain name.
func (p *planLimits) keychainAccount() string {
	u := p.getenv("USER")
	for _, r := range u {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return "claude-code-user"
		}
	}
	if u == "" {
		return "claude-code-user"
	}
	return u
}

// claudeEmail is the email of a Claude config dir's account, "" when it
// cannot be read: <dir>/.claude.json for a CLAUDE_CONFIG_DIR, else
// $HOME/.claude.json.
func (p *planLimits) claudeEmail(d planDir) string {
	parent, name := d.path, claudeStateFile
	if p.isHomeClaude(d.path) {
		parent = p.home
	}
	b, err := p.readFile(parent, name, claudeStateMaxSize)
	if err != nil {
		return ""
	}
	var s struct {
		OauthAccount *struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if json.Unmarshal(b, &s) != nil || s.OauthAccount == nil {
		return ""
	}
	return s.OauthAccount.EmailAddress
}

// fetchClaude reads one Claude account's limits through the usage API.
func (p *planLimits) fetchClaude(ctx context.Context, d planDir) planReading {
	l, err := p.readClaudeLogin(ctx, d)
	if err != nil {
		return planReadingOf(err)
	}
	if !l.expiresAt.IsZero() && !l.expiresAt.After(p.now()) {
		// Claude Code renews it when it next runs: nothing is sent.
		return planReading{state: planExpired, plan: l.plan}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeUsageURL, nil)
	if err != nil {
		return planReading{state: planUnavailable}
	}
	req.Header.Set("Authorization", "Bearer "+l.token)
	req.Header.Set("anthropic-beta", claudeUsageBeta)
	req.Header.Set("User-Agent", "termote/"+cliVersion)
	req.Header.Set("Accept", "application/json")
	body, r := p.send(req)
	l.token = ""
	if r.state != planOK {
		r.plan = l.plan
		return r
	}
	windows, err := parseClaudeUsage(body, p.now())
	if err != nil {
		return planReading{state: planUnavailable, plan: l.plan}
	}
	return planReading{state: planOK, plan: l.plan, windows: windows, email: p.claudeEmail(d)}
}

// claudeLimitRow is one row of the usage API's or the status line's limits:
// kind is session, weekly_all or weekly_scoped (classified on it, never on a
// label), percent 0-100, resets_at ISO 8601 or null.
type claudeLimitRow struct {
	Kind     string          `json:"kind"`
	Percent  *float64        `json:"percent"`
	ResetsAt json.RawMessage `json:"resets_at"`
	Scope    *struct {
		Model *struct {
			DisplayName string `json:"display_name"`
		} `json:"model"`
	} `json:"scope"`
}

// claudeLegacyWindow is a five_hour/seven_day* window: utilization from the
// API, used_percentage from an older status line.
type claudeLegacyWindow struct {
	Utilization    *float64        `json:"utilization"`
	UsedPercentage *float64        `json:"used_percentage"`
	ResetsAt       json.RawMessage `json:"resets_at"`
}

type claudeUsageJSON struct {
	Limits         []claudeLimitRow    `json:"limits"`
	FiveHour       *claudeLegacyWindow `json:"five_hour"`
	SevenDay       *claudeLegacyWindow `json:"seven_day"`
	SevenDayOpus   *claudeLegacyWindow `json:"seven_day_opus"`
	SevenDaySonnet *claudeLegacyWindow `json:"seven_day_sonnet"`
}

// parseClaudeUsage reads the usage API's answer (or a status line's
// rate_limits, the same shape): limits[] when it has any, else the
// five_hour/seven_day keys. Unknown keys and rows are skipped.
func parseClaudeUsage(b []byte, now time.Time) ([]usageWindow, error) {
	var u claudeUsageJSON
	if err := json.Unmarshal(b, &u); err != nil {
		return nil, err
	}
	return claudeWindowsOf(u, now), nil
}

func claudeWindowsOf(u claudeUsageJSON, now time.Time) []usageWindow {
	out := []usageWindow{}
	for _, r := range u.Limits {
		if r.Percent == nil {
			continue
		}
		w := usageWindow{UsedPercent: clampPercent(*r.Percent), ResetsAt: claudeResetsAt(r.ResetsAt, now)}
		switch r.Kind {
		case "session":
			w.Kind, w.WindowMinutes = "session", 300
		case "weekly_all":
			w.Kind, w.WindowMinutes = "weekly", 7*24*60
		case "weekly_scoped":
			if r.Scope == nil || r.Scope.Model == nil || r.Scope.Model.DisplayName == "" {
				continue
			}
			w.Kind, w.WindowMinutes, w.Model = "weekly", 7*24*60, cutRunes(r.Scope.Model.DisplayName, 40)
		default:
			continue
		}
		out = append(out, w)
	}
	if len(out) > 0 {
		return out
	}
	for _, l := range []struct {
		w       *claudeLegacyWindow
		kind    string
		minutes int
		model   string
	}{
		{u.FiveHour, "session", 300, ""},
		{u.SevenDay, "weekly", 7 * 24 * 60, ""},
		{u.SevenDayOpus, "weekly", 7 * 24 * 60, "Opus"},
		{u.SevenDaySonnet, "weekly", 7 * 24 * 60, "Sonnet"},
	} {
		if l.w == nil {
			continue
		}
		pct := l.w.Utilization
		if pct == nil {
			pct = l.w.UsedPercentage
		}
		if pct == nil {
			continue
		}
		out = append(out, usageWindow{UsedPercent: clampPercent(*pct), WindowMinutes: l.minutes, Kind: l.kind,
			Model: l.model, ResetsAt: claudeResetsAt(l.w.ResetsAt, now)})
	}
	return out
}

// claudeResetsAt reads a reset time: an ISO 8601 string or epoch seconds,
// "" when null, unreadable or not within a year.
func claudeResetsAt(raw json.RawMessage, now time.Time) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var t time.Time
	var s string
	var n float64
	switch {
	case json.Unmarshal(raw, &s) == nil:
		parsed, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return ""
		}
		t = parsed
	case json.Unmarshal(raw, &n) == nil:
		if n <= 0 || n > 1e11 {
			return ""
		}
		t = time.Unix(int64(n), 0)
	default:
		return ""
	}
	if t.After(now.Add(366 * 24 * time.Hour)) {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// clampPercent keeps a share within 0-100, one decimal.
func clampPercent(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	return min(math.Round(v*10)/10, 100)
}

// readPlanFile reads name in dir (its symlinks resolved first, so a
// dotfile manager's ~/.claude still reads) through os.Root: a symlink
// inside pointing out of it is refused, so is anything but a regular file
// (opened non-blocking: a FIFO never hangs), and so is a file over limit.
func readPlanFile(dir, name string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(dir) || isUNCOrDevice(dir) {
		return nil, errPlanUnreadable
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errPlanNoLogin
		}
		return nil, errPlanUnreadable
	}
	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, errPlanUnreadable
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errPlanNoLogin
		}
		return nil, errPlanUnreadable
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, errPlanUnreadable
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errPlanUnreadable
	}
	return b, nil
}

// isUNCOrDevice reports a Windows UNC or device path (\\server\share,
// \\?\, \\.\), never read: opening one can reach the network.
func isUNCOrDevice(p string) bool {
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}
