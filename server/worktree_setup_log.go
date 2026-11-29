package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// A run's log: <logs>/<runId>.log, 0600, made with O_EXCL in a 0700 dir,
// beside its meta <runId>.json. Only what the commands print, and the lines
// the run writes about itself (never a copied file's content), go there,
// and from there nowhere else: not the server log, an audit line, the job
// ledger or an error answer.

const (
	// setupLogMost bounds a log: its first and last setupLogHalf bytes are
	// kept, with a line saying how much was left out between.
	setupLogMost = 1 << 20
	setupLogHalf = setupLogMost / 2
	// setupRunsKept runs are kept, none older than setupRunsMaxAge.
	setupRunsKept   = 50
	setupRunsMaxAge = 7 * 24 * time.Hour
)

var setupRunIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

func newSetupRunID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// setupLog writes a run's log: the head goes to the file as it comes, the
// part past setupLogHalf is kept in a ring of the last setupLogHalf bytes
// and written, after the omitted count, on close.
type setupLog struct {
	mu      sync.Mutex
	f       *os.File
	written int64
	ring    []byte
	start   int // the ring's oldest byte, once full
	full    bool
	omitted int64
	closed  bool
}

func createSetupLog(dir, runID string) (*setupLog, error) {
	f, err := os.OpenFile(filepath.Join(dir, runID+".log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if err := restrictToOwner(f.Name()); err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, err
	}
	return &setupLog{f: f}, nil
}

func (l *setupLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return len(p), nil
	}
	n := len(p)
	if room := setupLogHalf - l.written; room > 0 {
		head := p[:min(int64(len(p)), room)]
		if _, err := l.f.Write(head); err != nil {
			return 0, err
		}
		l.written += int64(len(head))
		p = p[len(head):]
	}
	for len(p) > 0 {
		if !l.full {
			take := min(len(p), setupLogHalf-len(l.ring))
			l.ring = append(l.ring, p[:take]...)
			p = p[take:]
			if len(l.ring) == setupLogHalf {
				l.full = true
			}
			continue
		}
		// Overwrite the oldest bytes.
		take := min(len(p), setupLogHalf-l.start)
		copy(l.ring[l.start:], p[:take])
		l.omitted += int64(take)
		l.start = (l.start + take) % setupLogHalf
		p = p[take:]
	}
	return n, nil
}

// Close writes the kept tail and closes the file.
func (l *setupLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.omitted > 0 {
		fmt.Fprintf(l.f, "\n[... %d bytes omitted ...]\n", l.omitted)
	}
	if l.full {
		l.f.Write(l.ring[l.start:])
		l.f.Write(l.ring[:l.start])
	} else {
		l.f.Write(l.ring)
	}
	return l.f.Close()
}

// pruneSetupLogs keeps the newest setupRunsKept runs younger than
// setupRunsMaxAge in dir, never one of keep (runs going on). A run is its
// .log and .json, by its id.
func pruneSetupLogs(dir string, now time.Time, keep func(id string) bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type run struct {
		id  string
		mod time.Time
	}
	byID := map[string]time.Time{}
	for _, e := range entries {
		id, ext, ok := strings.Cut(e.Name(), ".")
		if !ok || (ext != "log" && ext != "json") || !setupRunIDRe.MatchString(id) || !e.Type().IsRegular() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		if t, ok := byID[id]; !ok || fi.ModTime().After(t) {
			byID[id] = fi.ModTime()
		}
	}
	runs := make([]run, 0, len(byID))
	for id, t := range byID {
		runs = append(runs, run{id, t})
	}
	slices.SortFunc(runs, func(a, b run) int { return b.mod.Compare(a.mod) })
	for i, r := range runs {
		if keep(r.id) || (i < setupRunsKept && now.Sub(r.mod) < setupRunsMaxAge) {
			continue
		}
		os.Remove(filepath.Join(dir, r.id+".log"))
		os.Remove(filepath.Join(dir, r.id+".json"))
	}
}
