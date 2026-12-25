package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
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
	IOCounts string `json:"ioCounts"` // see gateIOCounts
	// IO is the reading's, always there: null when it is missing.
	IO      []gateIOProc       `json:"io"`
	Volumes []gateStatusVolume `json:"volumes"`
	Slots   gateStatusSlots    `json:"slots"`
	// Running and Waiting are null, and so is Watcher, when they could not be
	// read: then missing holds "queue" or "watcher".
	Running  []gateStatusEntry  `json:"running"`
	Waiting  []gateStatusEntry  `json:"waiting"`
	Watcher  *gateStatusWatcher `json:"watcher"`
	Warnings []string           `json:"warnings"`
	// Caches is there with --caches only.
	Caches *[]gateCacheRow `json:"caches,omitempty"`
}

// gateStatusVolume is a filesystem. Total and Free are null when it could not
// be measured, and Missing says why.
type gateStatusVolume struct {
	gateVolume
	Total   *uint64 `json:"total"`
	Free    *uint64 `json:"free"`
	Missing string  `json:"missing,omitempty"`
	Path    string  `json:"path"`
}

// gateStatusSlots: Used is null when it could not be read ("slots" in missing).
type gateStatusSlots struct {
	Limit int  `json:"limit"`
	Used  *int `json:"used"`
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
	caches := fs.Bool("caches", false, "measure the caches of build tools too")
	machine := fs.String("machine", "", "the status of one of your machines, by its label or id")
	all := fs.Bool("all-machines", false, "the status of this machine and of every other one")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 {
		return usageError("%s", gateUsage)
	}
	one := false
	fs.Visit(func(f *flag.Flag) { one = one || f.Name == "machine" })
	if one || *all {
		if one && (*all || *machine == "") || *fresh || *caches {
			return usageError("--machine takes a machine's label or id, --all-machines nothing, and only --json goes with either\n%s", gateUsage)
		}
		return c.gateStatusMachines(*machine, *all, *asJSON)
	}
	ctx := context.Background()
	// The folder may be on a disk that gives no answer.
	dir, err := gateTry(ctx, machineLooks, "this directory", os.Getwd)
	if err != nil {
		return fmt.Errorf("cannot read this directory: %w", err)
	}
	s := c.gateStatus(ctx, machineLooks, dir, *fresh)
	if *caches {
		rows := cacheRows(c.findCaches(ctx, gateCaches))
		s.Caches = &rows
	}
	if *asJSON {
		return c.printGateJSON(s)
	}
	c.printGateStatus(s, time.Now())
	return nil
}

func (c *cli) gateStatus(ctx context.Context, looks *gateLooks, dir string, fresh bool) gateReport {
	d, now := c.gateDir(), time.Now()
	sampler := newGateSampler().withIO()
	s := gateReport{Version: c.version, Measured: "watcher", IOCounts: gateIOCounts(), Reasons: []gateReason{}, Volumes: []gateStatusVolume{}, Warnings: []string{}}
	warn := func(w string) { s.Warnings = append(s.Warnings, plainText(w)) }

	settings := func(dir string) func() (gateResolved, error) {
		return func() (gateResolved, error) { set, _ := c.resolveGate(dir, nil); return set, nil } // only a flag can be wrong
	}
	set, err := gateTry(ctx, looks, "settings of "+dir, settings(dir))
	if err != nil {
		if set, err = gateTry(ctx, looks, "your settings", settings("")); err == nil {
			warn("this project's settings gave no answer in time: they are not used here")
		} else {
			set.cfg = gateDefaults()
			warn("the settings gave no answer in time: the defaults are used here")
		}
	}
	for _, w := range set.warnings {
		warn(w)
	}

	type kept struct {
		gateReading
		ok bool
	}
	r, _ := gateTry(ctx, looks, "shared reading", func() (kept, error) {
		r, ok := d.shared(c.version, sampler.scope, now)
		return kept{r, ok}, nil
	})
	if !r.ok || fresh {
		s.Measured = "now"
		r.gateReading, _ = sampler.read(ctx)
	}
	vols := lookAtVolumes(ctx, dir, c.home, os.TempDir(), set.cfg.Volumes)
	for _, v := range vols.there {
		s.Volumes = append(s.Volumes, gateStatusVolume{gateVolume: v, Total: &v.Total, Free: &v.Free, Path: plainText(v.Path)})
	}
	for _, v := range vols.missed {
		s.Volumes = append(s.Volumes, gateStatusVolume{gateVolume: v.gateVolume, Missing: v.why, Path: plainText(v.Path)})
	}
	s.gateReading = r.told()
	if s.IO = s.gateReading.IO; s.IO == nil && r.Missing["io"] == "" {
		s.IO = []gateIOProc{}
	}

	q, err := gateTry(ctx, looks, "queue", func() (gateQueue, error) { return d.queue(now), nil })
	if err != nil {
		q = gateQueue{err: err, slotsErr: err, watcherErr: err}
	}
	s.queue(q)
	if o := s.Watcher; o != nil && o.Version != gateToldWord(c.version) {
		warn(fmt.Sprintf("the watcher (PID %d) is of Termote %s, this is %s: its readings are not used", o.PID, o.Version, c.version))
	}
	if q.unread > 0 {
		warn(fmt.Sprintf("%s more in the queue cannot be read", plural(q.unread, "command")))
	}
	res := judgeGate(s.gateReading, vols.there, set.cfg).forNext(len(s.Running) > 0)
	s.Verdict, s.Reasons = res.Verdict, append(s.Reasons, res.Reasons...)
	s.Slots.Limit = set.cfg.Slots
	if s.Slots.Used != nil && *s.Slots.Used > s.Slots.Limit && q.cleaning() {
		s.Slots.Used = &s.Slots.Limit // it holds them all, also those past the limit
	}
	if w, _ := gateTry(ctx, looks, "the server's state directory", func() (string, error) { return c.otherGateDir(), nil }); w != "" {
		warn(w)
	}
	return s
}

// told is r fit to show to anybody: names and paths come from other processes,
// which may have put hidden characters or a sentence into them.
func (r gateReading) told() gateReading {
	missing := map[string]string{}
	for what, why := range r.Missing {
		missing[gateToldWord(what)] = gateToldWord(why)
	}
	r.Missing, r.IO, r.Disks = missing, slices.Clone(r.IO), slices.Clone(r.Disks)
	for i := range r.IO {
		p := &r.IO[i]
		p.Name, p.Worktree, p.Agent = gateProgramName(p.Name), plainText(p.Worktree), gateToldWord(p.Agent)
	}
	for i := range r.Disks {
		r.Disks[i].Name = plainText(r.Disks[i].Name)
	}
	return r
}

// gateQueue is what the gate directory says now. An error stands for what could
// not be read, which is not the same as nothing.
type gateQueue struct {
	entries    []gateEntry
	unread     int
	err        error
	used       int
	slotsErr   error
	owner      gateOwner
	watched    bool
	watcherErr error
}

func (d gateDir) queue(now time.Time) (q gateQueue) {
	q.entries, q.unread, q.err = d.list(now)
	// The longest waiting first, as the queue goes.
	slices.SortStableFunc(q.entries, func(a, b gateEntry) int { return cmp.Or(a.Queued.Compare(b.Queued), a.Created.Compare(b.Created)) })
	for n := range gateMaxSlots {
		held, err := probeStateLock(d.slotLock(n))
		if held {
			q.used++
		}
		q.slotsErr = errors.Join(q.slotsErr, err)
	}
	held, err := probeStateLock(d.watchLock())
	if held {
		if q.owner, _, q.watched = d.owner(); !q.watched {
			err = errors.New("the watcher has not said who it is")
		}
	}
	q.watcherErr = err
	return q
}

// cleaning reports whether a cache is being cleaned, which holds every slot.
func (q gateQueue) cleaning() bool {
	return slices.ContainsFunc(q.entries, func(e gateEntry) bool { return e.Cleaning && e.hasCommand() })
}

// queue fills in what q says.
func (s *gateReport) queue(q gateQueue) {
	if q.err != nil {
		s.Missing["queue"] = gateMissCode(q.err)
	} else {
		s.Running, s.Waiting = []gateStatusEntry{}, []gateStatusEntry{}
	}
	for _, e := range q.entries {
		x := gateStatusEntry{Name: gateToldLabel(e.Name), Label: e.Label, State: gateToldWord(e.State), Reason: gateToldWord(e.Reason),
			Since: e.Created, Worktree: plainText(e.Worktree), Agent: gateToldWord(e.Agent), PID: e.PID}
		if e.hasCommand() {
			x.Since = e.Started
			s.Running = append(s.Running, x)
		} else {
			s.Waiting = append(s.Waiting, x)
		}
	}
	if q.slotsErr != nil {
		s.Missing["slots"] = gateMissCode(q.slotsErr)
	} else {
		s.Slots.Used = &q.used
	}
	if q.watcherErr != nil {
		s.Missing["watcher"] = gateMissCode(q.watcherErr)
	} else if q.watched {
		s.Watcher = &gateStatusWatcher{gateToldWord(q.owner.Kind), gateToldWord(q.owner.Version), q.owner.PID, q.owner.Notify}
	}
}

// gateToldWord is a word of one of the gate's files, fit to show to anybody.
func gateToldWord(s string) string {
	if s == "" || gateToldName.MatchString(s) {
		return s
	}
	return "unknown"
}

// gateToldLabel is another command's label, fit to show to anybody: a program,
// with a second word only where Termote itself writes that one.
func gateToldLabel(name string) string {
	program, word, two := strings.Cut(name, " ")
	switch {
	case name == checkSlotLabel, name == cacheSlotLabel,
		gateToldName.MatchString(program) && (!two || slices.Contains(gateSubcommands[strings.ToLower(program)], word)):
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
	what := map[gateVerdict]string{gateGo: "the machine is not busy", gateThrottle: "busy: a command starts at a low priority",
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
	return "not known (" + cmp.Or(map[string]string{gateMissUnsupported: "this system does not give it", gateMissFailed: "it could not be read", gateMissSlow: "no answer in time",
		gateMissFirst: "still measuring", gateMissNoDisk: "no disk was found", gateMissNotAsked: "not asked for"}[code], "no reason given") + ")"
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
		if v.Free == nil {
			row("Free", "%s in %s", gateMissing(v.Missing), v.Path)
			continue
		}
		row("Free", "%s of %s in %s", gateSize(*v.Free), gateSize(*v.Total), v.Path)
	}
	if s.Slots.Used == nil {
		row("Slots", "%s, of %d", gateMissing(s.Missing["slots"]), s.Slots.Limit)
	} else {
		row("Slots", "%d of %d in use", *s.Slots.Used, s.Slots.Limit)
	}
	if code := s.Missing["queue"]; code != "" {
		row("Commands", "%s", gateMissing(code))
	}
	if code := s.Missing["watcher"]; code != "" {
		row("Watcher", "%s", gateMissing(code))
	}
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
		name := p.Name
		if p.PID != 0 { // another machine's has none
			name += fmt.Sprintf(" (PID %d)", p.PID)
		}
		row("Program", "%s: read %s/s, write %s/s%s%s", name, gateBytesText(p.ReadBps), gateBytesText(p.WriteBps), note, gateWhose(p.Worktree, p.Agent))
	}
	if s.Caches != nil {
		for _, r := range *s.Caches {
			row("Cache", "%s", cacheLine(r))
		}
		if len(*s.Caches) == 0 {
			row("Cache", "none found")
		}
	}
	if s.Measured == "" { // another machine's
		return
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
