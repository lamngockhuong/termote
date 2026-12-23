package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// `termote gate` lets a heavy command start when the machine has room for it.
// This file holds what one measurement gives and the pure rule that turns it
// into a verdict. The raw numbers (gateReading) name no path and no person and
// carry no verdict, so several gates can share one reading: each judges it
// with its own settings and its own volumes.

// gateVerdict says how loaded the machine is for a new heavy command.
type gateVerdict string

const (
	gateGo       gateVerdict = "go"
	gateThrottle gateVerdict = "throttle" // run it, at a low priority
	gateClean    gateVerdict = "clean"    // a volume is almost full: warn
	gateHold     gateVerdict = "hold"     // wait
	gateUnknown  gateVerdict = "unknown"  // nothing could be measured
)

// gateSeverity orders the verdicts; the gravest reason is the verdict.
var gateSeverity = map[gateVerdict]int{gateGo: 0, gateThrottle: 1, gateClean: 2, gateHold: 3}

// Kinds of a gateReason.
const (
	loadCPU       = "cpu"
	loadMemory    = "memory"
	loadDisk      = "disk"
	loadLatency   = "disk-latency"
	loadSpace     = "space"
	loadPSIMemory = "psi-memory"
	loadPSIIO     = "psi-io"
	loadPSICPU    = "psi-cpu"
)

// Why a number is missing (gateReading.Missing): a fixed word, never the
// OS's own text.
const (
	gateMissUnsupported = "unsupported" // this OS does not give it
	gateMissFailed      = "failed"      // reading it failed
	gateMissFirst       = "one_sample"  // needs two samples to compare
	gateMissNoDisk      = "no_disk"     // no physical disk behind the volumes
)

// gateReading is one measurement of the machine: raw numbers only.
type gateReading struct {
	At     time.Time          `json:"at"`
	Scope  string             `json:"scope"`
	CPU    *float64           `json:"cpu"`
	Memory *float64           `json:"memory"`
	Disks  []gateDiskActivity `json:"disks"`
	PSI    *gatePSI           `json:"psi"`
	// Missing gives a reason code for each number that is null.
	Missing map[string]string `json:"missing,omitempty"`
}

// gateDiskActivity is what one physical disk did between two samples. Busy is
// null where the OS does not say (macOS), LatencyMs when too few requests
// ended to give a fair average.
type gateDiskActivity struct {
	Name      string   `json:"name"`
	Busy      *float64 `json:"busy"`
	LatencyMs *float64 `json:"latencyMs"`
	ReadBps   float64  `json:"readBps"`
	WriteBps  float64  `json:"writeBps"`
}

// gateVolume is a filesystem a command writes to. Label is a fixed word; Path
// is only for messages on this machine. One that does not count is there to be
// shown.
type gateVolume struct {
	Label  string   `json:"label"`
	Total  uint64   `json:"total"`
	Free   uint64   `json:"free"`
	Disks  []string `json:"disks,omitempty"`
	Counts bool     `json:"counts"`
	Path   string   `json:"-"`
	// MinFree is a floor set for this volume, taken as it is.
	MinFree uint64 `json:"-"`
}

// gateReason is one number past a threshold.
type gateReason struct {
	Kind  string      `json:"kind"`
	Level gateVerdict `json:"level"`
	Value float64     `json:"value"`
	Limit float64     `json:"limit"`
	// Subject is the volume's label or the disk's name.
	Subject string `json:"subject,omitempty"`
	// Full: the volume is under the floor below which nothing starts.
	Full bool `json:"full,omitempty"`
}

// gateResult is a reading judged with one gate's settings.
type gateResult struct {
	Verdict gateVerdict  `json:"verdict"`
	Reasons []gateReason `json:"reasons"`
}

// blockers are the reasons a new command waits for. A build uses every core
// it finds, so while another gated command runs (others) a high CPU share is
// that command's own work and does not keep the next slot empty.
func (r gateResult) blockers(others bool) []gateReason {
	var out []gateReason
	for _, x := range r.Reasons {
		if x.Level == gateHold && (x.Kind != loadCPU || !others) {
			out = append(out, x)
		}
	}
	return out
}

// space returns the volumes that are almost full; with full, only those
// under the hard floor.
func (r gateResult) space(full bool) []gateReason {
	var out []gateReason
	for _, x := range r.Reasons {
		if x.Kind == loadSpace && x.Full == full {
			out = append(out, x)
		}
	}
	return out
}

// judgeGate is the verdict of a reading under cfg, for a command writing to
// vols. A value at a threshold is past it.
func judgeGate(r gateReading, vols []gateVolume, cfg gateConfig) gateResult {
	res := gateResult{Verdict: gateGo}
	known := false
	add := func(x gateReason) {
		res.Reasons = append(res.Reasons, x)
		if gateSeverity[x.Level] > gateSeverity[res.Verdict] {
			res.Verdict = x.Level
		}
	}
	// past compares one number; hold 0 means it can only throttle.
	past := func(kind, subject string, v *float64, throttle, hold float64) {
		if v == nil {
			return
		}
		known = true
		switch {
		case hold > 0 && *v >= hold:
			add(gateReason{Kind: kind, Level: gateHold, Value: *v, Limit: hold, Subject: subject})
		case *v >= throttle:
			add(gateReason{Kind: kind, Level: gateThrottle, Value: *v, Limit: throttle, Subject: subject})
		}
	}
	past(loadCPU, "", r.CPU, cfg.CPUThrottle, cfg.CPUHold)
	past(loadMemory, "", r.Memory, cfg.MemoryThrottle, cfg.MemoryHold)
	mine := map[string]bool{}
	for _, v := range vols {
		if v.Counts {
			for _, d := range v.Disks {
				mine[d] = true
			}
		}
	}
	for _, d := range r.Disks {
		// Another disk's work (a backup to a USB disk) slows nothing here.
		if mine[d.Name] {
			past(loadDisk, d.Name, d.Busy, cfg.DiskThrottle, cfg.DiskHold)
			past(loadLatency, d.Name, d.LatencyMs, cfg.LatencyThrottle, cfg.LatencyHold)
		}
	}
	if p := r.PSI; p != nil {
		past(loadPSIMemory, "", p.Memory, cfg.PSIMemoryThrottle, cfg.PSIMemoryHold)
		past(loadPSIIO, "", p.IO, cfg.PSIIOThrottle, cfg.PSIIOHold)
		past(loadPSICPU, "", p.CPU, cfg.PSICPUThrottle, 0)
	}
	for _, v := range vols {
		if !v.Counts || v.Total == 0 {
			continue
		}
		known = true
		warn, hard := gateFloors(v, cfg)
		switch {
		case v.Free < hard:
			add(gateReason{Kind: loadSpace, Level: gateClean, Value: float64(v.Free), Limit: float64(hard), Subject: v.Label, Full: true})
		case v.Free < warn:
			add(gateReason{Kind: loadSpace, Level: gateClean, Value: float64(v.Free), Limit: float64(warn), Subject: v.Label})
		}
	}
	if !known {
		res.Verdict = gateUnknown
	}
	return res
}

// gateFloors are the free bytes under which v is almost full (a warning) and
// full (nothing starts). Both shrink on a small filesystem, to a tenth and a
// fiftieth of it; a floor set for the volume itself is kept as it is.
func gateFloors(v gateVolume, cfg gateConfig) (warn, hard uint64) {
	hard = min(uint64(cfg.HardFree), v.Total/50)
	if v.MinFree > 0 {
		return v.MinFree, hard
	}
	return min(uint64(cfg.MinFree), v.Total/10), hard
}

// gateSampler measures the machine. The fields are replaced in tests.
type gateSampler struct {
	scope   string
	system  func(scope string, prev cpuTimes) (systemStats, cpuTimes, sysErrors)
	disks   func() (gateDiskTable, error)
	psi     func() (*gatePSI, error)
	between time.Duration
}

// gateSampleGap is how far apart the two samples of a reading are.
const gateSampleGap = time.Second

// newGateSampler measures this machine. A variable for tests.
var newGateSampler = func() gateSampler {
	return gateSampler{scope: systemScope(), system: collectSystem, disks: readGateDisks, psi: readGatePSI, between: gateSampleGap}
}

// read takes two samples and returns what the machine did between them. It
// stops early, with ctx's error, when ctx ends.
func (s gateSampler) read(ctx context.Context) (gateReading, error) {
	_, cpu, _ := s.system(s.scope, cpuTimes{})
	before, beforeErr := s.disks()
	select {
	case <-ctx.Done():
		return gateReading{}, ctx.Err()
	case <-time.After(s.between):
	}
	stats, _, errs := s.system(s.scope, cpu)
	r := gateReading{At: time.Now(), Scope: s.scope, Missing: map[string]string{}}
	miss := func(kind string, err error, code string) {
		if err != nil {
			code = gateMissFailed
		}
		r.Missing[kind] = code
	}
	if stats.CPU != nil {
		r.CPU = &stats.CPU.Percent
	} else {
		miss(loadCPU, errs[sysCPU], gateMissFirst)
	}
	if stats.Memory != nil {
		r.Memory = &stats.Memory.Percent
	} else {
		miss(loadMemory, errs[sysMemory], gateMissUnsupported)
	}
	after, err := s.disks()
	if err == nil {
		err = beforeErr
	}
	if err == nil {
		r.Disks = diskActivity(before, after)
	}
	if len(r.Disks) == 0 {
		miss(loadDisk, err, gateMissNoDisk)
	}
	if r.PSI, err = s.psi(); r.PSI == nil {
		miss("psi", err, gateMissUnsupported)
	}
	return r, nil
}

// gateVolumes lists the filesystems a command run in dir writes to: that
// directory's, the home directory's and the temporary directory's, then the
// ones the settings add. A filesystem holding two of them is listed once,
// under its first label. Drive C: is shown under WSL and on Windows without
// counting.
func gateVolumes(dir, home, temp string, extra []gateVolumeFloor) []gateVolume {
	type place struct {
		label, path string
		minFree     uint64
		counts      bool
	}
	places := []place{{"workdir", dir, 0, true}, {"home", home, 0, true}, {"temp", temp, 0, true}}
	for _, e := range extra {
		places = append(places, place{"extra", e.Path, uint64(e.MinFree), true})
	}
	if drive := gateDriveC(); drive != "" {
		places = append(places, place{"drive-c", drive, 0, false})
	}
	var out []gateVolume
	seen := map[string]int{}
	for _, p := range places {
		if p.path == "" {
			continue
		}
		d, err := diskStatsOf(p.path, p.label)
		if err != nil {
			continue
		}
		id := gateVolumeID(p.path)
		if i, ok := seen[id]; ok && id != "" {
			// The strictest floor named for a filesystem is its floor.
			out[i].MinFree = max(out[i].MinFree, p.minFree)
			continue
		}
		seen[id] = len(out)
		out = append(out, gateVolume{Label: p.label, Total: d.Total, Free: d.Free, Counts: p.counts, Path: p.path, MinFree: p.minFree, Disks: gateDisksOf(p.path)})
	}
	return out
}

// gateDriveC is the Windows system drive as this process sees it, "" when
// there is none.
func gateDriveC() string {
	switch {
	case runtime.GOOS == "windows":
		return filepath.VolumeName(os.Getenv("SystemRoot")) + `\`
	case onWSL(runtime.GOOS) && isDir("/mnt/c"):
		return "/mnt/c"
	}
	return ""
}
