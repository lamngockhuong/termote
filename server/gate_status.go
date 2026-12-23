package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// gateReport is what `termote gate status` prints: how loaded the machine is
// for a command started in this directory, and what the gate runs. Paths and
// PIDs are for this machine's own terminal.
type gateReport struct {
	Version  string       `json:"version"`
	Verdict  gateVerdict  `json:"verdict"`
	Reasons  []gateReason `json:"reasons"`
	Measured string       `json:"measured"` // "watcher" or "now"
	gateReading
	// IOCounts says what the figures of io hold: "disk", or "all" with pipes
	// and the network.
	IOCounts string `json:"ioCounts"`
	// IO is the reading's, always there: null when it is missing.
	IO       []gateIOProc       `json:"io"`
	Volumes  []gateStatusVolume `json:"volumes"`
	Slots    gateStatusSlots    `json:"slots"`
	Running  []gateStatusEntry  `json:"running"`
	Waiting  []gateStatusEntry  `json:"waiting"`
	Watcher  *gateStatusWatcher `json:"watcher"`
	Warnings []string           `json:"warnings"`
}

type gateStatusVolume struct {
	gateVolume
	Path string `json:"path"`
}

type gateStatusSlots struct {
	Limit int `json:"limit"`
	Used  int `json:"used"`
}

// gateStatusEntry is one command. Name is Termote's own word for it. Label is
// what its user wrote, shown in a terminal only: to an agent that reads the
// status it could be an instruction.
type gateStatusEntry struct {
	Name     string    `json:"name"`
	Label    string    `json:"-"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	Since    time.Time `json:"since"`
	Worktree string    `json:"worktree,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	PID      int       `json:"pid"`
}

type gateStatusWatcher struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
	Notify  bool   `json:"notify"`
}

func (c *cli) cmdGateStatus(args []string) error {
	fs := c.newFlagSet("gate status")
	asJSON := fs.Bool("json", false, "print JSON")
	fresh := fs.Bool("fresh", false, "measure now")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 {
		return usageError("%s", gateUsage)
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	s := c.gateStatus(dir, *fresh)
	if *asJSON {
		return c.printGateJSON(s)
	}
	c.printGateStatus(s, time.Now())
	return nil
}

func (c *cli) gateStatus(dir string, fresh bool) gateReport {
	set, _ := c.resolveGate(dir, nil) // only a flag can be wrong
	d, now := c.gateDir(), time.Now()
	sampler := newGateSampler().withIO()
	s := gateReport{Version: c.version, Measured: "watcher", IOCounts: "all", Reasons: []gateReason{}, Volumes: []gateStatusVolume{},
		Running: []gateStatusEntry{}, Waiting: []gateStatusEntry{}, Warnings: append([]string{}, set.warnings...)}
	if gateIODiskOnly {
		s.IOCounts = "disk"
	}
	r, ok := d.shared(c.version, sampler.scope, now)
	if !ok || fresh {
		s.Measured = "now"
		r, _ = sampler.read(context.Background())
	}
	s.gateReading, s.IO = r, r.IO
	if s.IO == nil && r.Missing["io"] == "" {
		s.IO = []gateIOProc{}
	}
	vols := gateVolumes(context.Background(), dir, c.home, os.TempDir(), set.cfg.Volumes)
	for _, v := range vols {
		s.Volumes = append(s.Volumes, gateStatusVolume{v, v.Path})
	}
	entries := d.entries(now)
	// The longest waiting first, as the queue goes.
	slices.SortStableFunc(entries, func(a, b gateEntry) int { return cmp.Or(a.Queued.Compare(b.Queued), a.Created.Compare(b.Created)) })
	for _, e := range entries {
		x := gateStatusEntry{Name: gateToldLabel(e.Name), Label: e.Label, State: e.State, Reason: e.Reason, Since: e.Created, Worktree: e.Worktree, Agent: e.Agent, PID: e.PID}
		if e.hasCommand() {
			x.Since = e.Started
			s.Running = append(s.Running, x)
		} else {
			s.Waiting = append(s.Waiting, x)
		}
	}
	res := judgeGate(r, vols, set.cfg).forNext(len(s.Running) > 0)
	s.Verdict, s.Reasons = res.Verdict, append(s.Reasons, res.Reasons...)
	s.Slots.Limit = c.gateSlots(set.cfg.Slots)
	for n := range gateMaxSlots {
		if stateLockHeld(d.slotLock(n)) {
			s.Slots.Used++
		}
	}
	if o, _, ok := d.owner(); ok {
		s.Watcher = &gateStatusWatcher{o.Kind, o.Version, o.PID, o.Notify}
		if o.Version != c.version {
			s.Warnings = append(s.Warnings, fmt.Sprintf("the watcher (PID %d) is of Termote %s, this is %s: its readings are not used", o.PID, o.Version, c.version))
		}
	}
	if w := c.otherGateDir(); w != "" {
		s.Warnings = append(s.Warnings, w)
	}
	return s
}

// gateToldLabel is another command's label, fit to show to anybody.
func gateToldLabel(name string) string {
	if gateToldName.MatchString(name) {
		return name
	}
	return "a command"
}

// otherGateDir warns when the running server keeps its state in another folder
// than this shell (XDG_STATE_HOME set for one of them): each has slots of its
// own then.
func (c *cli) otherGateDir() string {
	if c.goos == "windows" {
		return "" // %LOCALAPPDATA% is one for every program of the user
	}
	if _, ok := c.serverProcess(); ok {
		return ""
	}
	procs, err := c.procs()
	if err != nil {
		return ""
	}
	for _, p := range procs {
		if p.PID == c.pid || !c.isServeProcess(p) {
			continue
		}
		dir := serverStateDir(func(name string) string { return procEnvVar(p.PID, name) })
		// One in a container names a folder that is not here.
		if dir != "" && isDir(dir) && !sameFile(dir, c.stateDir()) {
			return fmt.Sprintf("the Termote server (PID %d) keeps its state in %s, this shell in %s: commands of the two do not share slots; set XDG_STATE_HOME alike", p.PID, dir, c.stateDir())
		}
	}
	return ""
}

// serverStateDir is the state directory of a process with this environment, ""
// when it cannot be read.
func serverStateDir(getenv func(string) string) string {
	if x := getenv("XDG_STATE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "termote")
	}
	if home := getenv("HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "state", "termote")
	}
	return ""
}

// gateVerdictLine is a verdict with its reasons.
func gateVerdictLine(r gateResult) string {
	what := map[gateVerdict]string{gateGo: "room for a heavy command", gateThrottle: "busy: a command starts at a low priority",
		gateClean: "a disk is almost full", gateHold: "overloaded: a command waits", gateUnknown: "nothing could be measured"}[r.Verdict]
	var why []string
	for _, x := range r.Reasons {
		if x.Level == r.Verdict {
			why = append(why, gateReasonText(x))
		}
	}
	if len(why) > 0 {
		what += " (" + strings.Join(why, "; ") + ")"
	}
	return string(r.Verdict) + ": " + what
}

// gateWaitText says what a waiting command waits for.
func gateWaitText(state, reason string) string {
	if state == gateWaitSlot {
		return "for a slot"
	}
	return map[string]string{loadCPU: "for the CPU", loadMemory: "for memory", loadPSIMemory: "for memory",
		loadDisk: "for the disk", loadLatency: "for the disk", loadPSIIO: "for the disk"}[reason]
}

// gateMissing says why a number is not there.
func gateMissing(code string) string {
	return "not known (" + cmp.Or(map[string]string{gateMissUnsupported: "this system does not give it", gateMissFailed: "it could not be read",
		gateMissFirst: "still measuring", gateMissNoDisk: "no disk was found"}[code], "no reason given") + ")"
}

func (c *cli) printGateStatus(s gateReport, now time.Time) {
	for _, w := range s.Warnings {
		c.warnf("%s", plainText(w))
	}
	row := func(name, format string, a ...any) {
		fmt.Fprintf(c.out, "%-9s %s\n", name, plainText(fmt.Sprintf(format, a...)))
	}
	percent := func(v *float64, key string) string {
		if v == nil {
			return gateMissing(s.Missing[key])
		}
		return fmt.Sprintf("%.0f%%", *v)
	}
	row("Verdict", "%s", gateVerdictLine(gateResult{s.Verdict, s.Reasons}))
	row("CPU", "%s", percent(s.CPU, loadCPU))
	row("Memory", "%s", percent(s.Memory, loadMemory))
	if len(s.Disks) == 0 {
		row("Disk", "%s", gateMissing(s.Missing[loadDisk]))
	}
	for _, d := range s.Disks {
		text := d.Name + ":"
		if d.Busy != nil {
			text += fmt.Sprintf(" %.0f%% busy,", *d.Busy)
		}
		if d.LatencyMs != nil {
			text += fmt.Sprintf(" %.0f ms a request,", *d.LatencyMs)
		}
		row("Disk", "%s read %s/s, write %s/s", text, gateBytesText(d.ReadBps), gateBytesText(d.WriteBps))
	}
	if p := s.PSI; p != nil {
		var parts []string
		for _, x := range []struct {
			name string
			v    *float64
		}{{"memory", p.Memory}, {"disk", p.IO}, {"CPU", p.CPU}} {
			if x.v != nil {
				parts = append(parts, fmt.Sprintf("%s %.0f%%", x.name, *x.v))
			}
		}
		row("Stalled", "%s of the time", strings.Join(parts, ", "))
	}
	for _, v := range s.Volumes {
		row("Free", "%s of %s in %s", gateSize(v.Free), gateSize(v.Total), v.Path)
	}
	row("Slots", "%d of %d in use", s.Slots.Used, s.Slots.Limit)
	entry := func(name string, e gateStatusEntry) {
		text := e.Name
		if e.Label != "" && c.outTTY {
			text += fmt.Sprintf(" %q", e.Label)
		}
		text += ", " + gateSeconds(now.Sub(e.Since))
		if e.State == gatePaused {
			text += ", paused"
		}
		if why := gateWaitText(e.State, e.Reason); why != "" && name == "Waiting" {
			text += ", " + why
		}
		row(name, "%s%s", text, gateWhose(e.Worktree, e.Agent))
	}
	for _, e := range s.Running {
		entry("Running", e)
	}
	for _, e := range s.Waiting {
		entry("Waiting", e)
	}
	if code := s.Missing["io"]; code != "" {
		row("Programs", "%s", gateMissing(code))
	}
	for _, p := range s.IO {
		note := ""
		if s.IOCounts != "disk" {
			note = " (with pipes and the network)"
		}
		row("Program", "%s (PID %d): read %s/s, write %s/s%s%s", p.Name, p.PID, gateBytesText(p.ReadBps), gateBytesText(p.WriteBps), note, gateWhose(p.Worktree, p.Agent))
	}
	from := "now, by this command"
	if s.Measured == "watcher" {
		from = gateSeconds(now.Sub(s.At)) + " ago, by the watcher"
	}
	row("Measured", "%s", from)
}

// gateWhose names the worktree and the agent of a process.
func gateWhose(worktree, agent string) string {
	out := ""
	if worktree != "" {
		out += ", in " + worktree
	}
	if agent != "" {
		out += ", " + agent
	}
	return out
}
