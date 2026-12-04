package core

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The app learns of a newer Termote release from the target itself:
// `termote update --check --json` there, which applies update's own rules
// (the newest published stable release, never an older or unsigned one
// without a pin) and names how that install updates. The app never asks
// GitHub. A Termote from before the flag (2.38.x) is reported as too old to
// check; one before 2.38.0 never gets here (the old-termote page).

const (
	// checkTimeout bounds the check: wsl.exe may first start the VM, and
	// GitHub may be slow.
	checkTimeout = 60 * time.Second
	// checkMaxOut bounds what the check may print.
	checkMaxOut = 16 << 10
	// checkFresh is how long an answer is kept, checkRetry how long a
	// failure is, and checkForceGap the least time between two checks the
	// page forces.
	checkFresh    = time.Hour
	checkRetry    = 10 * time.Minute
	checkForceGap = 30 * time.Second
)

// releaseVersionRe is a version the app accepts from the target (the
// server's versionRe).
var releaseVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// installKinds are the install kinds health and the check report.
var installKinds = map[string]bool{"release": true, "homebrew": true, "checkout": true, "container": true, "unknown": true}

// updateCommands are the lines the check may name; any other is dropped.
var updateCommands = map[string]bool{
	"termote update": true,
	"brew upgrade termote && termote restart": true,
}

// ReleaseInfo is what /desktop/update-check answers: the target's version,
// the newest release it would update to, its install kind and the command
// that updates it; TooOld for a Termote without the check, Failed when it
// could not tell.
type ReleaseInfo struct {
	Current         string `json:"current,omitempty"`
	Latest          string `json:"latest,omitempty"`
	Install         string `json:"install,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Command         string `json:"command,omitempty"`
	// CheckedAt is when the target answered, in Unix milliseconds.
	CheckedAt int64 `json:"checkedAt,omitempty"`
	TooOld    bool  `json:"tooOld,omitempty"`
	Failed    bool  `json:"failed,omitempty"`
}

// ReleaseChecker runs the check on each target, at most as often as the
// limits above allow, one at a time per target.
type ReleaseChecker struct {
	Run Runner
	now func() time.Time

	mu      sync.Mutex
	entries map[string]*releaseEntry
}

type releaseEntry struct {
	info   ReleaseInfo
	at     time.Time // when the last check ended
	ok     bool      // it gave an answer (not Failed)
	flight chan struct{}
	// stale: Forget ran while the check was in flight, so its answer,
	// read before the update, goes to the requests waiting for it and is
	// not kept.
	stale bool
}

// NewReleaseChecker returns the checker that runs the target's CLI with run.
func NewReleaseChecker(run Runner) *ReleaseChecker {
	return &ReleaseChecker{Run: run, now: time.Now, entries: map[string]*releaseEntry{}}
}

// Check answers for t: the kept answer while it is fresh, else a new check.
// force (the page's "Check now") checks again unless the last check ended
// less than checkForceGap ago. A check already running is shared.
func (r *ReleaseChecker) Check(ctx context.Context, t Target, force bool) ReleaseInfo {
	r.mu.Lock()
	e := r.entries[t.ID]
	if e == nil {
		e = &releaseEntry{}
		r.entries[t.ID] = e
	}
	if f := e.flight; f != nil {
		r.mu.Unlock()
		select {
		case <-f:
		case <-ctx.Done():
			return ReleaseInfo{Failed: true}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		return e.info
	}
	if !e.at.IsZero() {
		age := r.now().Sub(e.at)
		keep := checkRetry
		if e.ok {
			keep = checkFresh
		}
		if age < checkForceGap || !force && age < keep {
			info := e.info
			r.mu.Unlock()
			return info
		}
	}
	flight := make(chan struct{})
	e.flight = flight
	r.mu.Unlock()

	// The check goes on when the page that asked goes away: another
	// request may be waiting for it.
	info := r.run(context.WithoutCancel(ctx), t)

	r.mu.Lock()
	e.info, e.at, e.ok, e.flight = info, r.now(), !info.Failed, nil
	if e.stale {
		e.at, e.ok, e.stale = time.Time{}, false, false
	}
	r.mu.Unlock()
	close(flight)
	return info
}

// Forget drops the kept answer of t: its Termote was just updated. A check
// in flight still answers the requests waiting for it, and is not kept.
func (r *ReleaseChecker) Forget(t Target) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.entries[t.ID]; e != nil {
		if e.flight == nil {
			delete(r.entries, t.ID)
		} else {
			e.stale = true
		}
	}
}

// Kept is the last answer for t, without checking; ok false when none.
func (r *ReleaseChecker) Kept(t Target) (ReleaseInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[t.ID]
	if e == nil || e.at.IsZero() {
		return ReleaseInfo{}, false
	}
	return e.info, true
}

func (r *ReleaseChecker) run(ctx context.Context, t Target) ReleaseInfo {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	out, err := r.Run(ctx, t.Command("update", "--check", "--json"))
	if err != nil {
		var ce *CommandError
		if errors.As(err, &ce) && strings.Contains(ce.Message, "flag provided but not defined: -check") {
			return ReleaseInfo{TooOld: true}
		}
		return ReleaseInfo{Failed: true}
	}
	return parseCheck(out, r.now())
}

// parseCheck reads the check's one object, keeping only what is valid: a
// version that is not one, an unknown install kind or command, are dropped.
func parseCheck(out []byte, now time.Time) ReleaseInfo {
	var c struct {
		Current         string `json:"current"`
		Latest          string `json:"latest"`
		Install         string `json:"install"`
		UpdateAvailable bool   `json:"updateAvailable"`
		Command         string `json:"command"`
	}
	if len(out) > checkMaxOut || json.Unmarshal(out, &c) != nil || !releaseVersionRe.MatchString(c.Current) {
		return ReleaseInfo{Failed: true}
	}
	info := ReleaseInfo{Current: c.Current, Install: "unknown", CheckedAt: now.UnixMilli()}
	if installKinds[c.Install] {
		info.Install = c.Install
	}
	if updateCommands[c.Command] {
		info.Command = c.Command
	}
	if !releaseVersionRe.MatchString(c.Latest) {
		// rate_limited, unreachable, no_release: the page says it could
		// not check.
		info.Failed = true
		return info
	}
	info.Latest = c.Latest
	info.UpdateAvailable = c.UpdateAvailable && c.Latest != c.Current
	return info
}
