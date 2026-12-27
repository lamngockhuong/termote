package main

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

const adviceGB = 1 << 30

// adviceNow is the noon the lines of these tests are dated back from.
var adviceNow = time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)

var adviceHardware = hardware{12, 32 * adviceGB}

func adviceConfig(slots int) gateConfig {
	cfg := gateDefaults()
	cfg.Slots = slots
	return cfg
}

// advised is n commands spread over days days up to adviceNow, each changed by
// the functions.
func advised(n, days int, change ...func(i int, r *gateHistoryRow)) []gateHistoryRow {
	var out []gateHistoryRow
	for i := range n {
		at := adviceNow.Add(-time.Duration(i%days)*24*time.Hour - time.Duration(i)*time.Second)
		r := gateHistoryRow{V: gateHistoryVersion, At: at, Admitted: new(at), Name: "go build", Outcome: gateRan, Slots: new(2),
			CPUs: new(adviceHardware.cpus), Memory: new(adviceHardware.memory), RunMs: new(int64(60000)),
			Running: &gateRunSamples{N: 12, Alone: 12, MemoryMax: 40}}
		for _, f := range change {
			f(i, &r)
		}
		out = append(out, r)
	}
	return out
}

// firsts applies f to the first n commands only.
func firsts(n int, f func(*gateHistoryRow)) func(int, *gateHistoryRow) {
	return func(i int, r *gateHistoryRow) {
		if i < n {
			f(r)
		}
	}
}

func waitedIdle(r *gateHistoryRow) {
	r.SlotWaitMs, r.Waiting = 60000, &gateWaitSamples{N: 10, Go: 8, MemoryMax: 50}
}

func shortOfMemory(r *gateHistoryRow) {
	r.Running = &gateRunSamples{N: 12, Full: 12, FullMemoryHold: 3, MemoryMax: 95}
}

func fullWithRoom(r *gateHistoryRow) {
	r.Running = &gateRunSamples{N: 12, Full: 12, FullMemoryHold: 2, MemoryMax: 60}
}

func onSlots(n int) func(int, *gateHistoryRow) {
	return func(_ int, r *gateHistoryRow) { r.Slots = &n }
}

func ago(d time.Duration) func(int, *gateHistoryRow) {
	return func(_ int, r *gateHistoryRow) { r.At = r.At.Add(-d); r.Admitted = new(r.At) }
}

func TestGateAdviceRules(t *testing.T) {
	for name, x := range map[string]struct {
		rows  []gateHistoryRow
		slots int
		h     hardware
		want  string
	}{
		"empty":       {nil, 2, adviceHardware, gateNotEnough},
		"29 commands": {advised(29, 3), 2, adviceHardware, gateNotEnough},
		"30 commands": {advised(30, 3), 2, adviceHardware, gateKeep},
		"2 days":      {advised(60, 2, firsts(60, waitedIdle)), 2, adviceHardware, gateNotEnough},

		"memory short":             {advised(30, 3, firsts(5, shortOfMemory)), 2, adviceHardware, gateLower},
		"memory short, 4 commands": {advised(30, 3, firsts(4, shortOfMemory)), 2, adviceHardware, gateKeep},
		"memory short on 2 days": {advised(30, 3, func(i int, r *gateHistoryRow) {
			if i%3 < 2 {
				shortOfMemory(r)
			}
		}), 2, adviceHardware, gateKeep},
		"memory short in a quarter":  {advised(30, 3, firsts(20, fullWithRoom), firsts(5, shortOfMemory)), 2, adviceHardware, gateLower},
		"memory short in under that": {advised(30, 3, firsts(21, fullWithRoom), firsts(5, shortOfMemory)), 2, adviceHardware, gateKeep},
		"11 readings of full slots": {advised(30, 3, firsts(9, func(r *gateHistoryRow) {
			r.Running = &gateRunSamples{N: 11, Full: 11, FullMemoryHold: 11, MemoryMax: 95}
		})), 2, adviceHardware, gateKeep},
		"no fewer than one":            {advised(30, 3, onSlots(1), firsts(9, shortOfMemory)), 1, adviceHardware, gateKeep},
		"past the limit says no lower": {advised(30, 3, firsts(9, shortOfMemory), firsts(9, func(r *gateHistoryRow) { r.Over = true })), 2, adviceHardware, gateKeep},

		"no reading at all": {advised(30, 3, func(_ int, r *gateHistoryRow) { r.Running = nil }), 2, adviceHardware, gateNotMeasured},
		"waits not measured": {advised(30, 3, firsts(10, func(r *gateHistoryRow) {
			waitedIdle(r)
			r.Waiting = &gateWaitSamples{N: 5, Go: 5, MemoryMax: 50}
		})), 2, adviceHardware, gateNotMeasured},
		"9 waits measured": {advised(30, 3, firsts(10, func(r *gateHistoryRow) { r.SlotWaitMs = 60000 }), firsts(9, waitedIdle)), 2, adviceHardware, gateNotMeasured},
		"no slot without a wait": {advised(30, 3, firsts(6, func(r *gateHistoryRow) {
			r.Outcome, r.Blocked, r.Admitted, r.Running = gateNotStarted, gateBlockedSlot, nil, nil
		})), 2, adviceHardware, gateNotMeasured},

		"waits with room":        {advised(30, 3, firsts(10, waitedIdle)), 2, adviceHardware, gateRaise},
		"waits of a fifth":       {advised(50, 3, firsts(10, waitedIdle)), 2, adviceHardware, gateRaise},
		"waits of under a fifth": {advised(51, 3, firsts(10, waitedIdle)), 2, adviceHardware, gateKeep},
		"waits of 30 s":          {advised(30, 3, firsts(10, waitedIdle), firsts(10, func(r *gateHistoryRow) { r.SlotWaitMs = 30000 })), 2, adviceHardware, gateKeep},
		"only short waits measured": {advised(30, 3, firsts(16, waitedIdle), func(i int, r *gateHistoryRow) {
			if i < 6 {
				r.Waiting.N, r.Waiting.Go = 5, 5
			} else if i < 16 {
				r.SlotWaitMs = 28000
			}
		}), 2, adviceHardware, gateNotMeasured},
		"waits on 2 days": {advised(60, 3, func(i int, r *gateHistoryRow) {
			if i%3 < 2 {
				waitedIdle(r)
			}
		}), 2, adviceHardware, gateKeep},
		"waits on a busy machine": {advised(30, 3, firsts(10, waitedIdle), firsts(3, func(r *gateHistoryRow) { r.Waiting.Go = 7 })), 2, adviceHardware, gateKeep},
		"four in five with room":  {advised(30, 3, firsts(10, waitedIdle), firsts(2, func(r *gateHistoryRow) { r.Waiting.Go = 7 })), 2, adviceHardware, gateRaise},
		"past the limit waited too": {advised(30, 3, firsts(10, waitedIdle), firsts(10, func(r *gateHistoryRow) { r.Over, r.Admitted = true, nil })),
			2, adviceHardware, gateRaise},
		// 85% of 32 GB less 3 GB is 75.6%.
		"memory for one more":    {advised(30, 3, firsts(10, waitedIdle), firsts(10, func(r *gateHistoryRow) { r.Waiting.MemoryMax = 75.6 })), 2, adviceHardware, gateRaise},
		"no memory for one more": {advised(30, 3, firsts(10, waitedIdle), firsts(10, func(r *gateHistoryRow) { r.Waiting.MemoryMax = 75.7 })), 2, adviceHardware, gateKeep},
		"one peak in ten":        {advised(30, 3, firsts(10, waitedIdle), firsts(3, func(r *gateHistoryRow) { r.Waiting.MemoryMax = 99 })), 2, adviceHardware, gateRaise},
		"no CPU for one more":    {advised(30, 3, onSlots(12), firsts(10, waitedIdle)), 12, adviceHardware, gateKeep},
		"a CPU for one more":     {advised(30, 3, onSlots(11), firsts(10, waitedIdle)), 11, adviceHardware, gateRaise},
		"most slots": {advised(30, 3, onSlots(16), firsts(10, waitedIdle), func(_ int, r *gateHistoryRow) { r.CPUs = new(64) }), 16,
			hardware{64, 32 * adviceGB}, gateKeep},
		"both signs": {advised(30, 3, firsts(10, waitedIdle), firsts(10, shortOfMemory)), 2, adviceHardware, gateLower},
		"unknown machine": {advised(30, 3, firsts(10, waitedIdle), func(_ int, r *gateHistoryRow) { r.CPUs, r.Memory = nil, nil }), 2,
			hardware{}, gateKeep},

		"one long command": {append(advised(30, 3), advised(1, 1, func(_ int, r *gateHistoryRow) {
			r.Running = &gateRunSamples{N: 1440, Full: 1440, FullMemoryHold: 1440, MemoryMax: 99}
		})...), 2, adviceHardware, gateKeep},
		"three of one reading": {advised(30, 3, firsts(3, shortOfMemory)), 2, adviceHardware, gateKeep},

		"too old":             {advised(30, 3, ago(14*24*time.Hour)), 2, adviceHardware, gateNotEnough},
		"other slots":         {advised(30, 3, onSlots(3)), 2, adviceHardware, gateNotEnough},
		"changed in the wait": {advised(30, 3, func(_ int, r *gateHistoryRow) { r.LimitChanged = true }), 2, adviceHardware, gateNotEnough},
		"changed waits cut nothing": {append(advised(30, 3), advised(3, 3, onSlots(3), func(_ int, r *gateHistoryRow) { r.LimitChanged = true })...), 2,
			adviceHardware, gateKeep},
		"never asked for a slot": {append(advised(30, 3), advised(3, 3, func(_ int, r *gateHistoryRow) { r.Slots = nil })...), 2, adviceHardware, gateKeep},
		"back to the same number": {slices.Concat(advised(30, 3, ago(6*24*time.Hour), firsts(10, waitedIdle)), advised(1, 1, onSlots(3), ago(4*24*time.Hour)), advised(29, 3)),
			2, adviceHardware, gateNotEnough},
		"4 KB of memory less": {advised(30, 3), 2, hardware{12, 32*adviceGB - 4096}, gateKeep},
		"1% less":             {advised(30, 3), 2, hardware{12, 32 * adviceGB / 100 * 99}, gateKeep},
		"20% less":            {advised(30, 3), 2, hardware{12, 32 * adviceGB / 5 * 4}, gateNotEnough},
		"other CPUs":          {advised(30, 3), 2, hardware{8, 32 * adviceGB}, gateNotEnough},
		"CPUs not known now":  {advised(30, 3), 2, hardware{0, 32 * adviceGB}, gateNotEnough},
		"CPUs not known then": {advised(30, 3, func(_ int, r *gateHistoryRow) { r.CPUs = nil }), 2, adviceHardware, gateNotEnough},
		"5% less":             {advised(30, 3, func(_ int, r *gateHistoryRow) { r.Memory = new(uint64(95 * adviceGB)) }), 2, hardware{12, 100 * adviceGB}, gateKeep},
		"over 5% less":        {advised(30, 3, func(_ int, r *gateHistoryRow) { r.Memory = new(uint64(95*adviceGB - 1<<20)) }), 2, hardware{12, 100 * adviceGB}, gateNotEnough},
		"a slot in the future": {append(advised(30, 3), advised(1, 1, onSlots(3), func(_ int, r *gateHistoryRow) {
			r.At, r.Admitted = adviceNow.Add(-10*24*time.Hour), new(adviceNow.AddDate(70, 0, 0))
		})...), 2, adviceHardware, gateKeep},
		"memory not known": {advised(30, 3, func(_ int, r *gateHistoryRow) { r.Memory = nil }), 2, adviceHardware, gateNotEnough},

		"back to one that was too many": {slices.Concat(advised(6, 3, onSlots(3), ago(6*24*time.Hour), firsts(6, shortOfMemory)), advised(30, 3, firsts(10, waitedIdle))),
			2, adviceHardware, gateKeep},
		"back to one that was fine": {slices.Concat(advised(6, 3, onSlots(3), ago(6*24*time.Hour)), advised(30, 3, firsts(10, waitedIdle))),
			2, adviceHardware, gateRaise},
		"too many on another machine": {slices.Concat(advised(6, 3, onSlots(3), ago(6*24*time.Hour), firsts(6, shortOfMemory), func(_ int, r *gateHistoryRow) { r.CPUs = new(4) }),
			advised(30, 3, firsts(10, waitedIdle))), 2, adviceHardware, gateRaise},
	} {
		before := slices.Clone(x.rows)
		a := adviseGate(x.rows, adviceNow, x.h, adviceConfig(x.slots))
		if a.Action != x.want || a.Slots != x.slots {
			t.Errorf("%s = %s of %d, want %s: %+v", name, a.Action, a.Slots, x.want, a.Basis)
		}
		want := map[string]int{gateRaise: x.slots + 1, gateLower: x.slots - 1}[x.want]
		if (a.Suggested != nil) != (want != 0) || a.Suggested != nil && *a.Suggested != want {
			t.Errorf("%s suggests %v, want %d", name, a.Suggested, want)
		}
		if !reflect.DeepEqual(before, x.rows) {
			t.Errorf("%s: the lines were changed", name)
		}
	}
}

// The order the lines were written in, that of the ends, is not the one the
// commands got their slots in.
func TestGateAdviceOrder(t *testing.T) {
	rows := advised(30, 3)
	long := advised(1, 1, onSlots(3), func(_ int, r *gateHistoryRow) { r.Admitted = new(adviceNow.Add(-6 * 24 * time.Hour)) })
	if a := adviseGate(append(rows, long...), adviceNow, adviceHardware, adviceConfig(2)); a.Action != gateKeep || a.Basis.Commands != 30 {
		t.Errorf("a long command of before the change = %+v", a)
	}
}

func TestGateAdviceBasis(t *testing.T) {
	rows := advised(30, 3, firsts(10, waitedIdle), func(i int, r *gateHistoryRow) {
		if i < 10 {
			r.SlotWaitMs = int64(i+4) * 10000
		}
		if i == 20 {
			r.LoadWaitMs = map[string]int64{loadDisk: 5000, loadCPU: 1000}
		}
	}, firsts(4, fullWithRoom))
	b := adviseGate(rows, adviceNow, adviceHardware, adviceConfig(2)).Basis
	if b.Commands != 30 || b.Days != 3 || b.Waited != 10 || *b.WaitedPercent != 33.3 || *b.WaitMedianMs != 80000 || *b.WaitP90Ms != 120000 ||
		b.WaitMeasured != 10 || *b.IdlePercent != 100 || b.FullMeasured != 4 || b.MemoryShort != 0 || *b.MemoryP90 != 60 ||
		len(b.WaitMs) != 3 || b.WaitMs[tallySlot] != 850000 || b.WaitMs[loadDisk] != 5000 || b.WaitMs[loadCPU] != 1000 {
		t.Errorf("basis = %+v", b)
	}
	b = adviseGate(nil, adviceNow, adviceHardware, adviceConfig(2)).Basis
	if b.WaitedPercent != nil || b.WaitMedianMs != nil || b.WaitP90Ms != nil || b.IdlePercent != nil || b.MemoryP90 != nil || b.WaitMs == nil {
		t.Errorf("of nothing = %+v", b)
	}
}
