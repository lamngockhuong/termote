package core

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// versionHold is the least time between the two reads that must agree on a
// new server version: an update that rolls back changes it twice.
const versionHold = 5 * time.Second

// VersionWatch tells when the target's server runs another version for
// good: after its restart (an update) the event feed connects again, and
// the app then starts its link again, so the new install's desktop-link
// runs (on Windows a version's own exe).
type VersionWatch struct {
	// Read is the server's version now (its health).
	Read func(ctx context.Context) (string, error)
	hold time.Duration

	mu    sync.Mutex
	known string
	busy  atomic.Bool
}

// NewVersionWatch returns the watch that reads the version with read.
func NewVersionWatch(read func(ctx context.Context) (string, error)) *VersionWatch {
	return &VersionWatch{Read: read, hold: versionHold}
}

// Set keeps v as the version the app knows ("" for none yet).
func (w *VersionWatch) Set(v string) {
	w.mu.Lock()
	w.known = v
	w.mu.Unlock()
}

// Known is the version Changed compares with ("" before one is set).
func (w *VersionWatch) Known() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.known
}

// Changed reads the version, and when it differs from the known one, reads
// it again after the hold: only the same new version both times is a change,
// which it keeps and reports. One read at a time; none before a version is
// known.
func (w *VersionWatch) Changed(ctx context.Context) (string, bool) {
	if !w.busy.CompareAndSwap(false, true) {
		return "", false
	}
	defer w.busy.Store(false)
	w.mu.Lock()
	known := w.known
	w.mu.Unlock()
	if known == "" {
		return "", false
	}
	first, err := w.Read(ctx)
	if err != nil || first == "" || first == known {
		return "", false
	}
	select {
	case <-ctx.Done():
		return "", false
	case <-time.After(w.hold):
	}
	second, err := w.Read(ctx)
	if err != nil || second != first {
		return "", false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.known != known {
		// Set meanwhile (the app's own update restarted the link).
		return "", false
	}
	w.known = first
	return first, true
}
