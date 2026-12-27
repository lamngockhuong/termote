package main

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// What a gate notes of its own command for the history (gate_history.go).

// Phases of a gate. Every other one is a wait for the machine, named by the
// load in the way.
const (
	tallyNone = "" // measuring, or about to start
	tallySlot = "slot"
	tallyRun  = "run"
)

// gateTallyEvery is how often a gate looks for a new reading of the watcher:
// twice for each one, so that none is missed. A variable for tests.
var gateTallyEvery = gateWatchEvery / 2

// gateTally is the history line of one gate as it grows. The gate itself
// calls everything but sample, which runs beside it.
type gateTally struct {
	snap func() (gateSnapshot, bool)
	cfg  gateConfig // the user's own: no project, flag or variable
	stop chan struct{}

	mu     sync.Mutex
	row    gateHistoryRow
	phase  string
	since  time.Time
	rest   int64        // milliseconds in no phase
	disks  []gateVolume // the disks that count, nil until they are known
	lastAt time.Time    // of the last reading counted
	closed bool
}

func (c *cli) newGateTally(argv []string, scope string) *gateTally {
	return &gateTally{row: newGateHistoryRow(gateAutoLabel(argv)), cfg: c.userGate(), stop: make(chan struct{}), since: time.Now(),
		snap: func() (gateSnapshot, bool) { return c.gateDir().snap(c.version, scope, time.Now()) }}
}

// userGate is the settings of the user's own file alone.
func (c *cli) userGate() gateConfig { return c.ownGate().cfg }

// ownGate resolves the user's own file alone. A repository's file or a variable
// of its shell must not reach what is said of the whole machine.
func (c *cli) ownGate() gateResolved {
	own := *c
	own.getenv = func(k string) string {
		if strings.HasPrefix(k, gateEnvPrefix) {
			return ""
		}
		return c.getenv(k)
	}
	set, _ := own.resolveGate("", nil)
	return set
}

// watch samples until end.
func (t *gateTally) watch() {
	tick := time.NewTicker(gateTallyEvery)
	defer tick.Stop()
	for {
		select {
		case <-t.stop:
			return
		case <-tick.C:
			t.sample()
		}
	}
}

// on begins a phase, and counts the time of the one before.
func (t *gateTally) on(phase string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.enter(phase)
}

func (t *gateTally) enter(phase string) {
	if phase == t.phase {
		return
	}
	now := time.Now()
	ms := now.Sub(t.since).Milliseconds()
	switch t.phase {
	case tallyNone:
		t.rest += ms
	case tallySlot:
		t.row.SlotWaitMs += ms
	case tallyRun:
		t.row.RunMs = &ms
	default:
		if t.row.LoadWaitMs == nil {
			t.row.LoadWaitMs = map[string]int64{}
		}
		t.row.LoadWaitMs[t.phase] += ms
	}
	t.phase, t.since = phase, now
}

// note changes the line.
func (t *gateTally) note(change func(*gateHistoryRow)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change(&t.row)
}

// volumes tells which disks count, the first time they are known. An extra one
// does only when the user's own settings name it.
func (t *gateTally) volumes(vols []gateVolume) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.disks == nil {
		t.disks = slices.DeleteFunc(slices.Clone(vols), func(v gateVolume) bool {
			return v.Label == gateVolumeExtra && !slices.ContainsFunc(t.cfg.Volumes, func(own gateVolumeFloor) bool { return own.Path == v.Path })
		})
	}
}

// began: the command runs, and memory was the machine's before it did.
func (t *gateTally) began(over bool, memory *float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.row.Outcome, t.row.Blocked, t.row.Over = gateRan, "", over
	if memory != nil {
		t.row.MemoryStart = new(gateRounded(*memory))
	}
	t.enter(tallyRun)
}

// late: the longest wait was over right before the start. What took most of it
// was in the way.
func (t *gateTally) late() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.enter(tallyNone)
	load := int64(0)
	for _, ms := range t.row.LoadWaitMs {
		load += ms
	}
	// What came since the last phase counts too: the last look at the machine.
	rest := t.rest + time.Since(t.since).Milliseconds()
	t.row.Outcome, t.row.Blocked = gateNotStarted, gateBlockedTime
	if load >= rest && load > t.row.SlotWaitMs {
		t.row.Blocked = gateBlockedLoad
	} else if t.row.SlotWaitMs > 0 && t.row.SlotWaitMs >= rest {
		t.row.Blocked = gateBlockedSlot
	}
}

// sample counts the watcher's reading once, in the phase it was made in. The
// disk is read without the lock: it may hang, and end does not wait for it.
func (t *gateTally) sample() {
	s, ok := t.snap()
	if !ok || !s.Reading.whole() || s.Reading.Memory == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || !s.Reading.At.After(t.lastAt) || s.Reading.At.Before(t.since) {
		return
	}
	reasons := judgeGate(s.Reading, t.disks, t.cfg).Reasons
	memory := gateRounded(*s.Reading.Memory)
	switch t.phase {
	case tallySlot:
		if t.row.Waiting == nil {
			t.row.Waiting = &gateWaitSamples{}
		}
		w := t.row.Waiting
		w.N, w.MemoryMax = w.N+1, max(w.MemoryMax, memory)
		if !slices.ContainsFunc(reasons, func(r gateReason) bool { return r.Kind != loadSpace }) {
			w.Go++
		}
	case tallyRun:
		if s.Commands == nil || s.Commands.At.Before(t.since) || t.row.Slots == nil {
			return // not known whether the slots were in use
		}
		if t.row.Running == nil {
			t.row.Running = &gateRunSamples{}
		}
		r := t.row.Running
		r.N, r.MemoryMax = r.N+1, max(r.MemoryMax, memory)
		if s.Commands.Running <= 1 {
			r.Alone++
		}
		if s.Commands.Slots >= *t.row.Slots {
			r.Full++
			if slices.ContainsFunc(reasons, func(r gateReason) bool {
				return r.Level == gateHold && (r.Kind == loadMemory || r.Kind == loadPSIMemory)
			}) {
				r.FullMemoryHold++
			}
		}
	default:
		return
	}
	t.lastAt = s.Reading.At
}

// end is the finished line.
func (t *gateTally) end() gateHistoryRow {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.enter(tallyNone)
	if !t.closed {
		t.closed = true
		close(t.stop)
	}
	return t.row
}

// remember writes the line of a command that has ended. Its slot is free by
// then, and nobody is told when that fails: stderr is about the command.
func (g *gateRun) remember() {
	row := g.tally.end()
	if row.Outcome == "" {
		return
	}
	// A gate stopped by Ctrl-Z now would keep every other one from its line.
	g.signals.critical.Lock()
	defer g.signals.critical.Unlock()
	_ = g.c.rememberGate(row)
}
