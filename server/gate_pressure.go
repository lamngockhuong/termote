package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	gateMissSlow        = "timed_out"   // no answer in time
	gateMissNotAsked    = "not_asked"   // what would know it was not asked
)

// errGateFirst: there is no sample yet.
var errGateFirst = errors.New("still measuring")

// gateMissCode is why a look gave no number.
func gateMissCode(err error) string {
	switch {
	case errors.Is(err, errGateSlow), errors.Is(err, context.DeadlineExceeded):
		return gateMissSlow
	case errors.Is(err, errors.ErrUnsupported):
		return gateMissUnsupported
	case errors.Is(err, errGateFirst):
		return gateMissFirst
	case errors.Is(err, errCacheNotAsked):
		return gateMissNotAsked
	}
	return gateMissFailed
}

// gateReading is one measurement of the machine: raw numbers only.
type gateReading struct {
	At     time.Time          `json:"at"`
	Scope  string             `json:"scope"`
	CPU    *float64           `json:"cpu"`
	Memory *float64           `json:"memory"`
	Disks  []gateDiskActivity `json:"disks"`
	PSI    *gatePSI           `json:"psi"`
	// IO lists the programs that read and wrote most, most first; only a
	// watcher and gate status look for them.
	IO []gateIOProc `json:"io,omitempty"`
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
	// MinFree is a floor the user set for this volume, taken as it is.
	// AtLeast is a project's, which only raises the one in effect.
	MinFree uint64 `json:"-"`
	AtLeast uint64 `json:"-"`
}

// whole reports whether r has every number of the load this system gives. One
// that could not be read this time is not known to be low.
func (r gateReading) whole() bool {
	for _, kind := range []string{loadCPU, loadMemory, loadDisk, "psi"} {
		switch r.Missing[kind] {
		case "", gateMissUnsupported, gateMissNoDisk:
		default:
			return false
		}
	}
	return true
}

// has reports whether the number x was about is there in r, or for a disk's
// free space among vols.
func (r gateReading) has(x gateReason, vols volumeLooks) bool {
	switch x.Kind {
	case loadCPU:
		return r.CPU != nil
	case loadMemory:
		return r.Memory != nil
	case loadDisk, loadLatency:
		return slices.ContainsFunc(r.Disks, func(d gateDiskActivity) bool {
			return d.Name == x.Subject && (x.Kind == loadDisk && d.Busy != nil || x.Kind == loadLatency && d.LatencyMs != nil)
		})
	case loadSpace:
		label := func(v gateVolume) bool { return v.Label == x.Subject }
		return slices.ContainsFunc(vols.there, label) && !slices.ContainsFunc(vols.missed, func(m missedVolume) bool { return label(m.gateVolume) })
	}
	p := cmp.Or(r.PSI, &gatePSI{})
	return map[string]*float64{loadPSIMemory: p.Memory, loadPSIIO: p.IO, loadPSICPU: p.CPU}[x.Kind] != nil
}

// gateVolumeExtra labels a volume the settings add.
const gateVolumeExtra = "extra"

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

// forNext is the result as the next command through the gate meets it: with
// another one running, a busy CPU only lowers its priority (see blockers).
func (r gateResult) forNext(others bool) gateResult {
	if !others {
		return r
	}
	out := gateResult{Verdict: gateGo}
	if len(r.Reasons) == 0 {
		return r
	}
	for _, x := range r.Reasons {
		if x.Kind == loadCPU && x.Level == gateHold {
			x.Level = gateThrottle
		}
		out.Reasons = append(out.Reasons, x)
		if gateSeverity[x.Level] > gateSeverity[out.Verdict] {
			out.Verdict = x.Level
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
// fiftieth of it; a floor the user set for the volume itself is kept as it is.
func gateFloors(v gateVolume, cfg gateConfig) (warn, hard uint64) {
	hard = min(uint64(cfg.HardFree), v.Total/50)
	warn = min(uint64(cfg.MinFree), v.Total/10)
	if v.MinFree > 0 {
		warn = v.MinFree
	}
	return max(warn, v.AtLeast), hard
}

// gateSampler measures the machine. The fields are replaced in tests.
type gateSampler struct {
	scope   string
	system  collectFunc
	disks   func() (gateDiskTable, error)
	psi     func() (*gatePSI, error)
	between time.Duration
	// io is nil where nobody asks which programs read and write.
	io    func() (gateIOTable, error)
	looks *gateLooks // bounds each of the above; nil for this process's
}

// gateSampleGap is how far apart the two samples of a reading are.
const gateSampleGap = time.Second

// newGateSampler measures this machine. A variable for tests.
var newGateSampler = func() gateSampler {
	return gateSampler{scope: systemScope(), system: collectLoad, disks: readGateDisks, psi: readGatePSI, between: gateSampleGap}
}

// withIO also looks for the programs that read and write most.
func (s gateSampler) withIO() gateSampler {
	s.io = readGateIO
	return s
}

func (s gateSampler) bounds() *gateLooks {
	if s.looks == nil {
		return machineLooks
	}
	return s.looks
}

// load, table, stall and programs are one look each, which ends when its time
// is over.
func (s gateSampler) load(ctx context.Context, prev cpuTimes) (systemStats, cpuTimes, sysErrors) {
	type sample struct {
		stats systemStats
		cpu   cpuTimes
		errs  sysErrors
	}
	x, err := startGateLook(s.bounds(), "load", func() sample {
		stats, cpu, errs := s.system(s.scope, prev)
		return sample{stats, cpu, errs}
	}).answer(ctx)
	if err != nil {
		x.errs = sysErrors{sysCPU: err, sysMemory: err}
	}
	return x.stats, x.cpu, x.errs
}

func (s gateSampler) table(ctx context.Context) (gateDiskTable, error) {
	return gateTry(ctx, s.bounds(), "disks", s.disks)
}

func (s gateSampler) stall(ctx context.Context) (*gatePSI, error) {
	return gateTry(ctx, s.bounds(), "psi", s.psi)
}

func (s gateSampler) programs(ctx context.Context) (gateIOTable, error) {
	return gateTry(ctx, s.bounds(), "io", s.io)
}

// gateSample is the counters a later sample is compared with.
type gateSample struct {
	cpu     cpuTimes
	disks   gateDiskTable
	diskErr error
	io      gateIOTable
	ioErr   error
}

// sample takes the counters now.
func (s gateSampler) sample(ctx context.Context) gateSample {
	_, cpu, _ := s.load(ctx, cpuTimes{})
	return s.counters(ctx, cpu)
}

func (s gateSampler) counters(ctx context.Context, cpu cpuTimes) gateSample {
	x := gateSample{cpu: cpu}
	x.disks, x.diskErr = s.table(ctx)
	if s.io != nil {
		x.io, x.ioErr = s.programs(ctx)
	}
	return x
}

// since returns what the machine did since prev, and the sample to compare
// the next one with. What does not answer in time is missing.
func (s gateSampler) since(ctx context.Context, prev gateSample) (gateReading, gateSample) {
	stats, cpu, errs := s.load(ctx, prev.cpu)
	r := gateReading{At: time.Now(), Scope: s.scope, Missing: map[string]string{}}
	miss := func(kind string, err error, code string) {
		if err != nil {
			code = gateMissCode(err)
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
	cur := s.counters(ctx, cpu)
	err := errors.Join(prev.diskErr, cur.diskErr)
	if err == nil {
		r.Disks = diskActivity(prev.disks, cur.disks)
	}
	if len(r.Disks) == 0 {
		miss(loadDisk, err, gateMissNoDisk)
	}
	if r.PSI, err = s.stall(ctx); r.PSI == nil || err != nil {
		miss("psi", err, gateMissUnsupported)
	}
	if s.io != nil {
		if err := errors.Join(prev.ioErr, cur.ioErr); err != nil {
			miss("io", err, "")
		} else {
			top := ioActivity(prev.io, cur.io, gateIOProc.total)
			r.IO = identifyIO(ctx, s.bounds(), top[:min(len(top), gateTopIO)])
		}
	}
	return r, cur
}

// read takes two samples and returns what the machine did between them. It
// stops early, with ctx's error, when ctx ends.
func (s gateSampler) read(ctx context.Context) (gateReading, error) {
	first := s.sample(ctx)
	select {
	case <-ctx.Done():
		return gateReading{}, ctx.Err()
	case <-time.After(s.between):
	}
	r, _ := s.since(ctx, first)
	return r, ctx.Err()
}

// volumeLooks are filesystems as they were looked at: the ones that answered,
// and the ones that did not.
type volumeLooks struct {
	there  []gateVolume
	missed []missedVolume
}

// missedVolume could not be measured; why is a gateMiss code.
type missedVolume struct {
	gateVolume
	why string
}

// gatePlaces are the directories a command run in dir writes to: dir itself,
// the home directory and the temporary directory, then the ones the settings
// add. Drive C: is shown under WSL and on Windows without counting.
func gatePlaces(dir, home, temp string, extra []gateVolumeFloor) []gateVolume {
	places := []gateVolume{{Label: "workdir", Path: dir, Counts: true}, {Label: "home", Path: home, Counts: true}, {Label: "temp", Path: temp, Counts: true}}
	for _, e := range extra {
		v := gateVolume{Label: gateVolumeExtra, Path: e.Path, Counts: true}
		if e.Project {
			v.AtLeast = uint64(e.MinFree)
		} else {
			v.MinFree = uint64(e.MinFree)
		}
		places = append(places, v)
	}
	return append(places, gateVolume{Label: gateDriveLabel, Path: gateDriveC()})
}

const gateDriveLabel = "drive-c"

// lookAtVolumes measures the filesystems of gatePlaces.
func lookAtVolumes(ctx context.Context, dir, home, temp string, extra []gateVolumeFloor) volumeLooks {
	return askVolumes(ctx, machineLooks, measureVolume, gatePlaces(dir, home, temp, extra))
}

// gateVolumes are the ones of lookAtVolumes that answered: one that gives no
// answer in time is left out, like one that cannot be measured.
func gateVolumes(ctx context.Context, dir, home, temp string, extra []gateVolumeFloor) []gateVolume {
	return lookAtVolumes(ctx, dir, home, temp, extra).there
}

// measuredVolume is what the system says of the filesystem holding a path.
type measuredVolume struct {
	total, free uint64
	id          string // tells filesystems apart, "" when it cannot
	disks       []string
}

func measureVolume(path string) (measuredVolume, error) {
	d, err := diskStatsOf(path, "")
	if err != nil {
		return measuredVolume{}, err
	}
	return measuredVolume{total: d.Total, free: d.Free, id: gateVolumeID(path), disks: gateDisksOf(path)}, nil
}

// askVolumes measures places side by side, so one that hangs costs the wait for
// one look however many there are. A filesystem holding two of them is listed
// once, under its first label.
func askVolumes(ctx context.Context, looks *gateLooks, measure func(string) (measuredVolume, error), places []gateVolume) (out volumeLooks) {
	places = slices.DeleteFunc(places, func(p gateVolume) bool { return p.Path == "" })
	var asked []func() (measuredVolume, error)
	for _, p := range places {
		asked = append(asked, gateAsk(ctx, looks, "volume "+p.Path, func() (measuredVolume, error) { return measure(p.Path) }))
	}
	seen := map[string]int{}
	for i, p := range places {
		m, err := asked[i]()
		if err != nil {
			// WSL may be set up without the Windows drives.
			if p.Label != gateDriveLabel || !errors.Is(err, os.ErrNotExist) {
				out.missed = append(out.missed, missedVolume{p, gateMissCode(err)})
			}
			continue
		}
		if i, ok := seen[m.id]; ok && m.id != "" {
			// The strictest floor named for a filesystem is its floor.
			v := &out.there[i]
			v.MinFree, v.AtLeast = max(v.MinFree, p.MinFree), max(v.AtLeast, p.AtLeast)
			continue
		}
		seen[m.id] = len(out.there)
		p.Total, p.Free, p.Disks = m.total, m.free, m.disks
		out.there = append(out.there, p)
	}
	return out
}

// gateDriveC is where this process sees the Windows system drive, "" outside
// Windows and WSL.
func gateDriveC() string {
	switch {
	case runtime.GOOS == "windows":
		return filepath.VolumeName(os.Getenv("SystemRoot")) + `\`
	case onWSL(runtime.GOOS):
		return "/mnt/c"
	}
	return ""
}
