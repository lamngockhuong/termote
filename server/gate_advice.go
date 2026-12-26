package main

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// What the history (gate_history.go) says of the number of slots: fixed rules,
// no guess at what a number never tried would do beyond one step. It only
// advises; the number is the user's to change.

const (
	gateRaise       = "raise"
	gateLower       = "lower"
	gateKeep        = "keep"
	gateNotEnough   = "not_enough"   // too few commands, or on too few days
	gateNotMeasured = "not_measured" // no watcher's reading says how the machine was
)

const (
	// gateAdviceKeep is how old a line may be.
	gateAdviceKeep = 14 * 24 * time.Hour
	// The least commands and days for any advice. A sign needs gateAdviceDays
	// days too, so that one bad afternoon changes nothing.
	gateAdviceCommands = 30
	gateAdviceDays     = 3
	// gateLongWait is a wait for a slot worth counting.
	gateLongWait = 30 * time.Second
	// The least readings that say something of one command: 30 s of its wait, a
	// minute of its run.
	gateWaitReadings = 6
	gateFullReadings = 12
	// The least commands with a sign.
	gateLeastIdle  = 10
	gateLeastShort = 5
	// gateAdviceSpare is the memory one more command has to find.
	gateAdviceSpare = 3 << 30
)

// gateAdvice is what `termote gate advise --json` prints.
type gateAdvice struct {
	Action string `json:"action"`
	Slots  int    `json:"slots"`
	// Suggested is there with raise and lower only.
	Suggested *int            `json:"suggested"`
	Basis     gateAdviceBasis `json:"basis"`
}

// gateAdviceBasis is what the advice rests on. Null is not known.
type gateAdviceBasis struct {
	Commands int `json:"commands"`
	Days     int `json:"days"`
	// Waited is how many had to wait for a slot; the two waits are theirs.
	Waited        int      `json:"waited"`
	WaitedPercent *float64 `json:"waitedPercent"`
	WaitMedianMs  *int64   `json:"waitMedianMs"`
	WaitP90Ms     *int64   `json:"waitP90Ms"`
	// WaitMeasured is how many of those have enough readings of it, IdlePercent
	// how many of those waited while the machine had room.
	WaitMeasured int      `json:"waitMeasured"`
	IdlePercent  *float64 `json:"idlePercent"`
	// FullMeasured is how many have enough readings with every slot in use,
	// MemoryShort how many of those ran while memory was short.
	FullMeasured int      `json:"fullMeasured"`
	MemoryShort  int      `json:"memoryShort"`
	MemoryP90    *float64 `json:"memoryP90"`
	// WaitMs is all the waiting by what was in the way: "slot", or a load.
	WaitMs map[string]int64 `json:"waitMs"`
}

// when is the time a line is sorted and dated by. A slot taken after the end
// was dated by a wrong clock.
func (r *gateHistoryRow) when() time.Time {
	if r.Admitted != nil && !r.Admitted.After(r.At) {
		return *r.Admitted
	}
	return r.At
}

// on reports whether r is of a machine like h. All its memory is a few
// kilobytes more or less after each start of Linux.
func (r *gateHistoryRow) on(h hardware) bool {
	if r.CPUs == nil && h.cpus > 0 || r.CPUs != nil && *r.CPUs != h.cpus {
		return false
	}
	if r.Memory == nil || h.memory == 0 {
		return r.Memory == nil && h.memory == 0
	}
	return math.Abs(float64(*r.Memory)-float64(h.memory)) <= 0.05*float64(h.memory)
}

// adviseGate judges the number of slots of cfg by rows. A command counts once
// for each sign, however long it ran: the readings of one, or one reading many
// shared, must not outweigh the rest.
func adviseGate(rows []gateHistoryRow, now time.Time, h hardware, cfg gateConfig) gateAdvice {
	rows = slices.DeleteFunc(slices.Clone(rows), func(r gateHistoryRow) bool {
		// Without a limit it never came to ask for a slot; with two, neither
		// is the one it waited under.
		return r.Slots == nil || r.LimitChanged || now.Sub(r.when()) > gateAdviceKeep
	})
	slices.SortStableFunc(rows, func(a, b gateHistoryRow) int { return a.when().Compare(b.when()) })
	// Only what came since the number or the machine last changed: lines from
	// before are of other times, also where the number was the same.
	from := len(rows)
	for from > 0 && *rows[from-1].Slots == cfg.Slots && rows[from-1].on(h) {
		from--
	}
	s := gateSigns(rows[from:])
	out := gateAdvice{Action: gateKeep, Slots: cfg.Slots, Basis: s.basis()}
	suggest := func(action string, n int) gateAdvice {
		out.Action, out.Suggested = action, &n
		return out
	}
	waited := s.waited > 0 && 5*s.waited >= s.commands
	switch {
	case s.commands < gateAdviceCommands || len(s.days) < gateAdviceDays:
		out.Action = gateNotEnough
	case cfg.Slots > 1 && s.memoryShort():
		return suggest(gateLower, cfg.Slots-1)
	case !s.measured || waited && s.waitMeasured < gateLeastIdle:
		out.Action = gateNotMeasured
	case waited && s.idle() && s.spare(h, cfg):
		more := cfg.Slots + 1
		if more > gateMaxSlots || more > h.cpus {
			break
		}
		// Not back to a number that was too many.
		tried := slices.DeleteFunc(rows, func(r gateHistoryRow) bool { return *r.Slots != more || !r.on(h) })
		if !gateSigns(tried).memoryShort() {
			return suggest(gateRaise, more)
		}
	}
	return out
}

// gateDays are the days, in UTC, on which something was seen.
type gateDays map[string]bool

func (d gateDays) add(t time.Time) { d[t.UTC().Format(time.DateOnly)] = true }

// gateCounts is what a run of lines shows.
type gateCounts struct {
	commands, waited, waitMeasured, waitIdle, fullMeasured, short int
	days, waitDays, shortDays                                     gateDays
	measured                                                      bool
	waits                                                         []int64
	memory                                                        []float64
	waitMs                                                        map[string]int64
}

func gateSigns(rows []gateHistoryRow) gateCounts {
	s := gateCounts{days: gateDays{}, waitDays: gateDays{}, shortDays: gateDays{}, waitMs: map[string]int64{}}
	for _, r := range rows {
		s.commands++
		s.days.add(r.when())
		waited := r.SlotWaitMs > gateLongWait.Milliseconds() || r.Outcome == gateNotStarted && r.Blocked == gateBlockedSlot
		if waited {
			s.waited++
			s.waits = append(s.waits, r.SlotWaitMs)
		}
		if r.SlotWaitMs > 0 {
			s.waitMs[tallySlot] += r.SlotWaitMs
		}
		for kind, ms := range r.LoadWaitMs {
			s.waitMs[kind] += ms
		}
		memory := -1.0
		if w := r.Waiting; w != nil {
			s.measured, memory = true, w.MemoryMax
			// A short wait is no reason for more slots, so its readings are none
			// either.
			if waited && w.N >= gateWaitReadings {
				s.waitMeasured++
				s.waitDays.add(r.when())
				if 5*w.Go >= 4*w.N {
					s.waitIdle++
				}
			}
		}
		// One past the limit says how the machine is with more commands than
		// there are slots.
		if u := r.Running; u != nil && !r.Over {
			s.measured, memory = true, max(memory, u.MemoryMax)
			if u.Full >= gateFullReadings {
				s.fullMeasured++
				if 4*u.FullMemoryHold >= u.Full {
					s.short++
					s.shortDays.add(r.when())
				}
			}
		}
		if memory >= 0 {
			s.memory = append(s.memory, memory)
		}
	}
	slices.Sort(s.waits)
	slices.Sort(s.memory)
	return s
}

// memoryShort: with every slot in use, memory was often too little.
func (s gateCounts) memoryShort() bool {
	return s.short >= gateLeastShort && len(s.shortDays) >= gateAdviceDays && 4*s.short >= s.fullMeasured
}

// idle: the commands that waited for a slot did so while the machine had room.
func (s gateCounts) idle() bool {
	return s.waitMeasured >= gateLeastIdle && len(s.waitDays) >= gateAdviceDays && 5*s.waitIdle >= 4*s.waitMeasured
}

// spare: one more command finds memory before the machine counts as busy. Only
// the commands with a reading of it tell.
func (s gateCounts) spare(h hardware, cfg gateConfig) bool {
	used := gateRank(s.memory, 0.9)
	return used != nil && h.memory > 0 && (cfg.MemoryThrottle-*used)/100*float64(h.memory) >= gateAdviceSpare
}

func (s gateCounts) basis() gateAdviceBasis {
	share := func(n, of int) *float64 {
		if of == 0 {
			return nil
		}
		return new(gateRounded(100 * float64(n) / float64(of)))
	}
	return gateAdviceBasis{Commands: s.commands, Days: len(s.days), Waited: s.waited, WaitedPercent: share(s.waited, s.commands),
		WaitMedianMs: gateRank(s.waits, 0.5), WaitP90Ms: gateRank(s.waits, 0.9),
		WaitMeasured: s.waitMeasured, IdlePercent: share(s.waitIdle, s.waitMeasured),
		FullMeasured: s.fullMeasured, MemoryShort: s.short, MemoryP90: gateRank(s.memory, 0.9), WaitMs: s.waitMs}
}

// gateRank is the value of sorted that a share of them is at or under, nil
// without any.
func gateRank[T cmp.Ordered](sorted []T, share float64) *T {
	if len(sorted) == 0 {
		return nil
	}
	return &sorted[max(int(math.Ceil(share*float64(len(sorted)))), 1)-1]
}
