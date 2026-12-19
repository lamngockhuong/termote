package core

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Automatic pairing: the app signs itself in by running the target's own
// `termote pair --json --role=full --name="Desktop (<computer>)"
// --expires=never` (appDeviceName; plain "Desktop" when a Termote refuses that name),
// as the same OS user (who can pair a device or read the password anyway), and
// redeeming the code through the server's /pair like a typed one. The code
// stays in Go's memory: it is never logged, never put in an argv, never sent
// to the webview and never written to disk.
//
// It runs on a target's first run only (SettingsStore.SignedIn); once the
// app was signed in there, a 401 (Log out, a revoke, a new password) shows a
// button instead, and only a request marked as the user's pairs again, so a
// revoke keeps its effect. Each code redeemed makes a device record on the
// server, so codes are minted at most once per autoMintGap and autoMintMax
// times per launch (past them auto_limit), and attempts start at most once
// per autoTryGap (auto_wait, as within autoMintGap). The app never revokes a
// device itself: a revoke cascades to the devices that one paired.

const (
	// autoPairTimeout bounds the pair command: wsl.exe may first have to
	// start the WSL VM.
	autoPairTimeout = 60 * time.Second
	// autoPairMaxOut bounds what the pair command may print.
	autoPairMaxOut = 4 << 10
	// autoMintGap and autoMintMax bound the codes minted for one target.
	autoMintGap = 30 * time.Second
	autoMintMax = 3
	// autoTryGap is the least time between two attempts, minted or not:
	// one that fails fast must not start a process per request.
	autoTryGap = 2 * time.Second
	// autoMessageMax bounds the CLI's refusal shown to the user.
	autoMessageMax = 200
)

// pairArgs is the command that mints the app's code for a device named
// name; pairTextArgs, the same for a 2.38.x CLI, without --json.
func pairArgs(name string) []string {
	return pairArgsFor("full", name, "never")
}

// pairArgsFor mints a code for a device of role named name, valid for
// expires once paired: each value one argument, --flag=value, so none can
// become another flag.
func pairArgsFor(role, name, expires string) []string {
	return []string{"pair", "--json", "--role=" + role, "--name=" + name, "--expires=" + expires}
}

func pairTextArgs(name string) []string {
	return []string{"pair", "--role=full", "--name=" + name, "--expires=never"}
}

var (
	pairCodeRe     = regexp.MustCompile(`^[0-9A-Z]{5}-[0-9A-Z]{5}$`)
	pairCodeTextRe = regexp.MustCompile(`[0-9A-Z]{5}-[0-9A-Z]{5}`)
	ansiRe         = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
)

// AutoPairer pairs the app with its targets, within the limits above.
type AutoPairer struct {
	Run Runner
	now func() time.Time
	gap time.Duration
	try time.Duration
	max int

	mu    sync.Mutex
	state map[string]*autoState
}

// autoState is one target's: the attempt in flight, and the codes minted.
type autoState struct {
	call  *autoCall
	count int
	last  time.Time
	tried time.Time
	reset bool // the user's press restarted the count once
}

type autoCall struct {
	b    *Backend
	done chan struct{}
	ans  signinAnswer
}

// NewAutoPairer returns the pairer that runs the target's CLI with run.
func NewAutoPairer(run Runner) *AutoPairer {
	return &AutoPairer{Run: run, now: time.Now, gap: autoMintGap, max: autoMintMax, try: autoTryGap, state: map[string]*autoState{}}
}

// Pair signs the app in to b's target. A request while an attempt is in
// flight waits for its answer. user marks a press of "Pair automatically",
// which restarts the per-launch count once.
func (a *AutoPairer) Pair(ctx context.Context, b *Backend, user bool) signinAnswer {
	a.mu.Lock()
	st := a.state[b.Target.ID]
	if st == nil {
		st = &autoState{}
		a.state[b.Target.ID] = st
	}
	if c := st.call; c != nil {
		a.mu.Unlock()
		if c.b != b {
			// An attempt of the target's previous backend (switched away
			// and back): its cookie went to that backend's store.
			return signinAnswer{Error: "auto_wait"}
		}
		select {
		case <-c.done:
			return c.ans
		case <-ctx.Done():
			return signinAnswer{Error: "failed"}
		}
	}
	if user && !st.reset && st.count >= a.max {
		st.count, st.reset = 0, true
	}
	now := a.now()
	if st.count >= a.max {
		a.mu.Unlock()
		return signinAnswer{Error: "auto_limit"}
	}
	if !st.last.IsZero() && now.Sub(st.last) < a.gap || !st.tried.IsZero() && now.Sub(st.tried) < a.try {
		a.mu.Unlock()
		return signinAnswer{Error: "auto_wait"}
	}
	c := &autoCall{b: b, done: make(chan struct{})}
	st.call, st.tried = c, now
	a.mu.Unlock()

	// The attempt goes on when the page that asked goes away: another
	// request may be waiting for it.
	ans, minted := autoPair(context.WithoutCancel(ctx), a.Run, b)

	a.mu.Lock()
	if minted {
		st.count++
		st.last = a.now()
	}
	st.call = nil
	c.ans = ans
	a.mu.Unlock()
	close(c.done)
	return ans
}

// waitCall waits for the attempt in flight on b's target, if any, or ctx.
func (a *AutoPairer) waitCall(ctx context.Context, b *Backend) {
	a.mu.Lock()
	var c *autoCall
	if st := a.state[b.Target.ID]; st != nil {
		c = st.call
	}
	a.mu.Unlock()
	if c == nil {
		return
	}
	select {
	case <-c.done:
	case <-ctx.Done():
	}
}

// autoPair mints a code on b's target and redeems it. minted reports that
// the target made a code (it then waits there until used or expired).
func autoPair(ctx context.Context, run Runner, b *Backend) (ans signinAnswer, minted bool) {
	if err := b.Link.Check(ctx); err != nil {
		return signinAnswer{Error: "unreachable"}, false
	}
	out, err := runPairNamed(ctx, run, b, pairArgs)
	var code string
	switch {
	case err == nil:
		minted = true
		code, ans = parsePairJSON(out)
	case strings.HasPrefix(b.Link.Version(), "2.38.") && flagRefused(err):
		// 2.38.x has no --json: read its text, and only there.
		code, ans, minted = pairText(ctx, run, b)
	default:
		ans = pairRefusal(err)
	}
	if code == "" {
		return ans, minted
	}
	ans = b.signin(ctx, signinRequest{Code: code})
	if ans.Error == "conflict" {
		// The server's /pair answers 409 when its device list is full.
		ans.Error = "auto_too_many_devices"
	}
	return ans, true
}

// runPair runs argv within autoPairTimeout.
func runPair(ctx context.Context, run Runner, argv []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, autoPairTimeout)
	defer cancel()
	out, err := run(ctx, argv)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, err
}

// runPairNamed runs the pair command args makes for the app's device name,
// and once more for plain "Desktop" when the CLI refuses that name: the
// computer's name must never keep the app from pairing.
func runPairNamed(ctx context.Context, run Runner, b *Backend, args func(string) []string) ([]byte, error) {
	name := appDeviceName()
	out, err := runPair(ctx, run, b.Target.Command(args(name)...))
	if err != nil && name != plainDeviceName && nameRefused(err) {
		out, err = runPair(ctx, run, b.Target.Command(args(plainDeviceName)...))
	}
	return out, err
}

// nameRefused reports the CLI refusing the value of --name (its message
// since 1.20.0), or the name split into arguments ("pair takes no
// arguments (name the device with --name)"), should an argv ever be.
func nameRefused(err error) bool {
	var ce *CommandError
	return errors.As(err, &ce) && (strings.HasPrefix(ce.Message, "--name must be") || strings.Contains(ce.Message, "name the device with --name"))
}

// parsePairJSON reads `termote pair --json`: the code, when it is a full
// device's code minted by the native server, the one desktop-link reaches.
// Automatic pairing takes no other role.
func parsePairJSON(out []byte) (string, signinAnswer) {
	p, ans := parsePairJSONRole(out, "full")
	return p.Code, ans
}

// pairMade is what `termote pair --json` prints (server/cli_devices.go
// pairJSON).
type pairMade struct {
	Code      string    `json:"code"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expiresAt"`
	ValidFor  int64     `json:"validFor"`
	Target    string    `json:"target"`
}

// parsePairJSONRole reads `termote pair --json`: the code, when it is a
// code of role minted by the native server.
func parsePairJSONRole(out []byte, role string) (pairMade, signinAnswer) {
	var p pairMade
	if len(out) > autoPairMaxOut || json.Unmarshal(out, &p) != nil || !pairCodeRe.MatchString(p.Code) || p.Role != role {
		return pairMade{}, signinAnswer{Error: "failed"}
	}
	if p.Target != "native" {
		return pairMade{}, signinAnswer{Error: "auto_container"}
	}
	return p, signinAnswer{}
}

// pairText pairs with a 2.38.x CLI, which prints the code as text: only
// when the CLI talks to the native server (a service is installed, so
// `termote pair` does not pick the container), and only the one code on its
// "Code:" line, for a full device.
func pairText(ctx context.Context, run Runner, b *Backend) (string, signinAnswer, bool) {
	var st ServerStatus
	out, err := runPair(ctx, run, b.Target.Command("status", "--json"))
	if errors.Is(err, context.DeadlineExceeded) {
		return "", signinAnswer{Error: "unreachable"}, false
	}
	if json.Unmarshal(out, &st) != nil || st.Supervisor == "" {
		return "", signinAnswer{Error: "auto_container"}, false
	}
	out, err = runPairNamed(ctx, run, b, pairTextArgs)
	if err != nil {
		return "", pairRefusal(err), false
	}
	if len(out) > autoPairMaxOut {
		return "", signinAnswer{Error: "failed"}, true
	}
	text := ansiRe.ReplaceAllString(string(out), "")
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "Code:") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "(full access,") {
		return "", signinAnswer{Error: "failed"}, true
	}
	codes := pairCodeTextRe.FindAllString(lines[0], -1)
	if len(codes) != 1 {
		return "", signinAnswer{Error: "failed"}, true
	}
	return codes[0], signinAnswer{}, true
}

// flagRefused reports the CLI refusing --json: a Termote without it.
func flagRefused(err error) bool {
	var ce *CommandError
	return errors.As(err, &ce) && strings.Contains(ce.Message, "flag provided but not defined: -json")
}

// pairRefusal is why the pair command failed: a Termote too old for
// --json, too many codes waiting, else the CLI's first line, cleaned.
func pairRefusal(err error) signinAnswer {
	var ce *CommandError
	switch {
	case flagRefused(err):
		return signinAnswer{Error: "auto_old"}
	case errors.As(err, &ce) && strings.Contains(ce.Message, "too many pairing codes"):
		return signinAnswer{Error: "auto_too_many_codes"}
	case errors.Is(err, context.DeadlineExceeded):
		return signinAnswer{Error: "unreachable"}
	}
	return signinAnswer{Error: "auto_refused", Message: cleanMessage(err.Error())}
}

// cleanMessage is the first line of msg, without control characters,
// bounded: the page shows it as text.
func cleanMessage(msg string) string {
	line, _, _ := strings.Cut(ansiRe.ReplaceAllString(msg, ""), "\n")
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, strings.TrimSpace(line))
	if r := []rune(line); len(r) > autoMessageMax {
		line = string(r[:autoMessageMax]) + "…"
	}
	return line
}

// pairAgainTries and pairAgainGap bound PairAgain's attempts while the
// restarted server cannot be reached yet (the gap keeps them past
// autoTryGap).
var (
	pairAgainTries = 5
	pairAgainGap   = autoTryGap + 500*time.Millisecond
)

// PairAgain pairs the app with b's target after a change of its start
// options signed every device out, as a press of "Pair automatically"
// would: ok, else the sign-in screen's code (auto_limit, ...). It tries
// again while the restarted server cannot be reached yet.
func PairAgain(ctx context.Context, a *AutoPairer, b *Backend) (ok bool, code string) {
	for i := 0; ; i++ {
		ans := a.Pair(ctx, b, true)
		if ans.OK || ans.Error != "unreachable" || i+1 >= pairAgainTries {
			return ans.OK, ans.Error
		}
		select {
		case <-ctx.Done():
			return false, "unreachable"
		case <-time.After(pairAgainGap):
		}
	}
}
