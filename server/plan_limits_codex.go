package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Codex's plan limits, read with the user's own login once the consent is
// on: <CODEX_HOME>/auth.json (default ~/.codex/auth.json), keeping
// tokens.access_token and tokens.account_id; the email and the plan come from
// the claims of tokens.id_token, decoded without being verified (they are
// only shown). A login Codex keeps in the OS keyring (keyring, auto) has no
// file: the account reads as unreadable and keeps the transcript's limits.

const (
	codexUsageURL  = "https://chatgpt.com/backend-api/wham/usage"
	codexAuthFile  = "auth.json"
	codexClaimsKey = "https://api.openai.com/auth"
)

type codexLogin struct {
	token, accountID, email, plan string
}

// parseCodexLogin keeps what a usage read needs of auth.json.
func parseCodexLogin(b []byte) (codexLogin, error) {
	var a struct {
		Tokens *struct {
			AccessToken string `json:"access_token"`
			AccountID   string `json:"account_id"`
			IDToken     string `json:"id_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return codexLogin{}, errPlanUnreadable
	}
	if a.Tokens == nil || a.Tokens.AccessToken == "" {
		// An API key login has no plan limits.
		return codexLogin{}, errPlanNoLogin
	}
	l := codexLogin{token: a.Tokens.AccessToken, accountID: a.Tokens.AccountID}
	l.email, l.plan = codexClaims(a.Tokens.IDToken)
	return l, nil
}

// codexClaims reads the email and the ChatGPT plan from an id token's
// payload, never checking its signature.
func codexClaims(jwt string) (email, plan string) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return "", ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", ""
	}
	var c map[string]json.RawMessage
	if json.Unmarshal(payload, &c) != nil {
		return "", ""
	}
	json.Unmarshal(c["email"], &email)
	var auth struct {
		Plan string `json:"chatgpt_plan_type"`
	}
	json.Unmarshal(c[codexClaimsKey], &auth)
	return email, auth.Plan
}

// fetchCodex reads one Codex account's limits through the usage API.
func (p *planLimits) fetchCodex(ctx context.Context, d planDir) planReading {
	b, err := p.readFile(d.path, codexAuthFile, planCredMaxSize)
	if err != nil {
		return planReadingOf(err)
	}
	l, err := parseCodexLogin(b)
	if err != nil {
		return planReadingOf(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, codexUsageURL, nil)
	if err != nil {
		return planReading{state: planUnavailable}
	}
	req.Header.Set("Authorization", "Bearer "+l.token)
	if l.accountID != "" {
		req.Header.Set("ChatGPT-Account-Id", l.accountID)
	}
	req.Header.Set("User-Agent", "termote/"+cliVersion)
	req.Header.Set("Accept", "application/json")
	body, r := p.send(req)
	l.token, l.accountID = "", ""
	if r.state != planOK {
		r.plan = l.plan
		return r
	}
	plan, windows, err := parseCodexUsage(body, p.now())
	if err != nil {
		return planReading{state: planUnavailable, plan: l.plan}
	}
	if plan == "" {
		plan = l.plan
	}
	return planReading{state: planOK, plan: plan, windows: windows, email: l.email}
}

type codexUsageWindow struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds int64    `json:"limit_window_seconds"`
	ResetAfterSeconds  *int64   `json:"reset_after_seconds"`
	ResetAt            *int64   `json:"reset_at"`
}

type codexRateLimit struct {
	PrimaryWindow   *codexUsageWindow `json:"primary_window"`
	SecondaryWindow *codexUsageWindow `json:"secondary_window"`
}

// parseCodexUsage reads the usage API's answer: the plan, the primary and
// secondary windows of rate_limit, then those of additional_rate_limits
// (labelled with their limit_name).
func parseCodexUsage(b []byte, now time.Time) (string, []usageWindow, error) {
	var u struct {
		PlanType   string          `json:"plan_type"`
		RateLimit  *codexRateLimit `json:"rate_limit"`
		Additional []struct {
			LimitName string          `json:"limit_name"`
			RateLimit *codexRateLimit `json:"rate_limit"`
		} `json:"additional_rate_limits"`
	}
	if err := json.Unmarshal(b, &u); err != nil {
		return "", nil, err
	}
	if u.RateLimit == nil && len(u.Additional) == 0 {
		return "", nil, errors.New("no rate_limit")
	}
	out := []usageWindow{}
	add := func(rl *codexRateLimit, label string) {
		if rl == nil {
			return
		}
		for _, w := range []*codexUsageWindow{rl.PrimaryWindow, rl.SecondaryWindow} {
			if w == nil || w.UsedPercent == nil {
				continue
			}
			uw := usageWindow{UsedPercent: clampPercent(*w.UsedPercent), WindowMinutes: int(w.LimitWindowSeconds / 60),
				Kind: codexKind(w.LimitWindowSeconds), Label: cutRunes(label, 40)}
			switch {
			case w.ResetAt != nil && *w.ResetAt > 0 && *w.ResetAt < 1e11:
				uw.ResetsAt = time.Unix(*w.ResetAt, 0).UTC().Format(time.RFC3339)
			case w.ResetAfterSeconds != nil && *w.ResetAfterSeconds >= 0 && *w.ResetAfterSeconds < 366*24*3600:
				uw.ResetsAt = now.Add(time.Duration(*w.ResetAfterSeconds) * time.Second).UTC().Format(time.RFC3339)
			}
			out = append(out, uw)
		}
	}
	add(u.RateLimit, "")
	for _, a := range u.Additional {
		add(a.RateLimit, a.LimitName)
	}
	return u.PlanType, out, nil
}

// codexKind names a window by its length: session for one of a day at
// most, weekly up to 8 days, monthly beyond (a Free plan's).
func codexKind(seconds int64) string {
	switch {
	case seconds <= 0:
		return ""
	case seconds <= 24*3600:
		return "session"
	case seconds <= 8*24*3600:
		return "weekly"
	}
	return "monthly"
}
