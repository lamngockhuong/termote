package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"
)

// GET /api/mux/gate: how loaded this machine is, and what `termote gate` runs
// and keeps waiting. A view-only client gets numbers and fixed words only, in a
// type of its own (gateBoardView): a field added to gateBoard does not reach it.
// Neither names a full path, a PID or an error of the system.

const (
	// gateBoardKeep is how long one look at the queue and the volumes serves
	// every client.
	gateBoardKeep = time.Second
	// gateBoardMost is how long one look may take: less than a machine has to
	// answer (gateMachineWait). What gave no answer by then is told as missing.
	// Each of its three parts has a time of its own, so a disk that hangs in one
	// takes nothing from the next.
	gateBoardMost = 4 * time.Second
	gateBoardPart = gateBoardMost / 3
	// gateBoardCommands is how many commands an answer lists; the counts are
	// of all.
	gateBoardCommands = 50
	// gateBoardItems bounds every other list.
	gateBoardItems = 16
)

// gateBoard is the answer to a client with full access.
type gateBoard struct {
	Verdict gateVerdict `json:"verdict"`
	// Measuring: the machine is being measured for the first time in a while.
	// What is not known yet is null, with gateMissFirst in Missing.
	Measuring bool               `json:"measuring"`
	Reasons   []gateReason       `json:"reasons"`
	CPU       *float64           `json:"cpu"`
	Memory    *float64           `json:"memory"`
	Disks     []gateDiskActivity `json:"disks"`
	PSI       *gatePSI           `json:"psi"`
	Missing   map[string]string  `json:"missing"`
	Volumes   []gateBoardVolume  `json:"volumes"`
	Slots     gateStatusSlots    `json:"slots"`
	// Running and Waiting are null, with "queue" in Missing, when the queue
	// could not be read. Unread counts its commands that could not.
	Running *int `json:"running"`
	Waiting *int `json:"waiting"`
	Unread  int  `json:"unread"`
	// Commands are the running ones, then the waiting ones as the queue goes.
	Commands []gateBoardCommand `json:"commands"`
	// Programs read and write most; null when that is not known.
	Programs []gateBoardProgram `json:"programs"`
	IOCounts string             `json:"ioCounts"`
}

// gateBoardVolume has no numbers when Missing says why.
type gateBoardVolume struct {
	Label   string  `json:"label"`
	Total   *uint64 `json:"total"`
	Free    *uint64 `json:"free"`
	Missing string  `json:"missing,omitempty"`
	Counts  bool    `json:"counts"`
}

// gateBoardCommand is one command. Name is Termote's word for it, Label what
// its user wrote: for a person's eyes, never for an agent's (gate status).
// Seconds is how long it has run or waited, so no two clocks are compared.
type gateBoardCommand struct {
	Name     string `json:"name"`
	Label    string `json:"label,omitempty"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	Seconds  int64  `json:"seconds"`
	Worktree string `json:"worktree,omitempty"`
	Agent    string `json:"agent,omitempty"`
}

type gateBoardProgram struct {
	Name     string  `json:"name"`
	ReadBps  float64 `json:"readBps"`
	WriteBps float64 `json:"writeBps"`
	Worktree string  `json:"worktree,omitempty"`
	Agent    string  `json:"agent,omitempty"`
}

// gateBoardView is the answer to a view-only client. Its parts are types of
// their own too.
type gateBoardView struct {
	Verdict   gateVerdict       `json:"verdict"`
	Measuring bool              `json:"measuring"`
	Reasons   []gateViewReason  `json:"reasons"`
	CPU       *float64          `json:"cpu"`
	Memory    *float64          `json:"memory"`
	Disks     []gateViewDisk    `json:"disks"`
	PSI       *gateViewPSI      `json:"psi"`
	Missing   map[string]string `json:"missing"`
	Volumes   []gateViewVolume  `json:"volumes"`
	Slots     gateViewSlots     `json:"slots"`
	Running   *int              `json:"running"`
	Waiting   *int              `json:"waiting"`
	Unread    int               `json:"unread"`
}

type gateViewReason struct {
	Kind  string      `json:"kind"`
	Level gateVerdict `json:"level"`
}

type gateViewDisk struct {
	Busy      *float64 `json:"busy"`
	LatencyMs *float64 `json:"latencyMs"`
	ReadBps   float64  `json:"readBps"`
	WriteBps  float64  `json:"writeBps"`
}

type gateViewPSI struct {
	CPU    *float64 `json:"cpu"`
	Memory *float64 `json:"memory"`
	IO     *float64 `json:"io"`
}

type gateViewVolume struct {
	Label   string  `json:"label"`
	Total   *uint64 `json:"total"`
	Free    *uint64 `json:"free"`
	Missing string  `json:"missing,omitempty"`
	Counts  bool    `json:"counts"`
}

type gateViewSlots struct {
	Limit int  `json:"limit"`
	Used  *int `json:"used"`
}

// view is b for a view-only client: a volume the user added is left out.
func (b gateBoard) view() gateBoardView {
	v := gateBoardView{Verdict: b.Verdict, Measuring: b.Measuring, Reasons: []gateViewReason{}, CPU: b.CPU, Memory: b.Memory, Disks: []gateViewDisk{},
		Missing: b.Missing, Volumes: []gateViewVolume{}, Slots: gateViewSlots{b.Slots.Limit, b.Slots.Used}, Running: b.Running, Waiting: b.Waiting, Unread: b.Unread}
	for _, r := range b.Reasons {
		v.Reasons = append(v.Reasons, gateViewReason{r.Kind, r.Level})
	}
	for _, d := range b.Disks {
		v.Disks = append(v.Disks, gateViewDisk{d.Busy, d.LatencyMs, d.ReadBps, d.WriteBps})
	}
	if b.PSI != nil {
		v.PSI = &gateViewPSI{b.PSI.CPU, b.PSI.Memory, b.PSI.IO}
	}
	for _, x := range b.Volumes {
		if x.Label != gateVolumeExtra {
			v.Volumes = append(v.Volumes, gateViewVolume(x))
		}
	}
	return v
}

// The words an answer may hold.
var (
	gateVerdicts      = []gateVerdict{gateGo, gateThrottle, gateClean, gateHold, gateUnknown}
	gateLoads         = []string{loadCPU, loadMemory, loadDisk, loadLatency, loadSpace, loadPSIMemory, loadPSIIO, loadPSICPU}
	gateMissKinds     = []string{loadCPU, loadMemory, loadDisk, "psi", "io", "queue", "slots", "settings"}
	gateMissCodes     = []string{gateMissUnsupported, gateMissFailed, gateMissFirst, gateMissNoDisk, gateMissSlow}
	gateVolumeLabels  = []string{"workdir", "home", "temp", gateVolumeExtra, gateDriveLabel}
	gateCommandStates = []string{gateWaitLoad, gateWaitSlot, gateRunning, gatePaused, gateOver}
	gateAgents        = []string{"claude", codexExeName, opencodeExeName}
)

// gateWord is v when it is one of words, else other.
func gateWord[T comparable](v T, words []T, other T) T {
	if slices.Contains(words, v) {
		return v
	}
	return other
}

// clean is b with fixed words where they belong, names without paths or hidden
// characters, and lists of a bounded length. It runs on what this server sends
// and on what another machine sent: neither the records' files nor another
// computer is taken at its word.
func (b gateBoard) clean() gateBoard {
	b.Verdict = gateWord(b.Verdict, gateVerdicts, gateUnknown)
	b.Slots = gateStatusSlots{max(b.Slots.Limit, 0), gateCount(b.Slots.Used)}
	b.Running, b.Waiting, b.Unread = gateCount(b.Running), gateCount(b.Waiting), max(b.Unread, 0)
	b.IOCounts = gateWord(b.IOCounts, []string{"disk", "all"}, "all")
	reasons := []gateReason{}
	for _, r := range b.Reasons[:min(len(b.Reasons), gateBoardItems)] {
		if slices.Contains(gateLoads, r.Kind) {
			r.Level, r.Subject = gateWord(r.Level, gateVerdicts, gateUnknown), gatePlace(r.Subject)
			reasons = append(reasons, r)
		}
	}
	disks := []gateDiskActivity{}
	for _, d := range b.Disks[:min(len(b.Disks), gateBoardItems)] {
		d.Name = gatePlace(d.Name)
		disks = append(disks, d)
	}
	volumes := []gateBoardVolume{}
	for _, v := range b.Volumes[:min(len(b.Volumes), gateBoardItems)] {
		v.Label = gateWord(v.Label, gateVolumeLabels, gateVolumeExtra)
		if v.Total == nil || v.Free == nil {
			v.Total, v.Free, v.Missing = nil, nil, gateWord(v.Missing, gateMissCodes, gateMissFailed)
		} else {
			v.Missing = ""
		}
		volumes = append(volumes, v)
	}
	missing := map[string]string{}
	for _, kind := range gateMissKinds {
		if code, ok := b.Missing[kind]; ok {
			missing[kind] = gateWord(code, gateMissCodes, gateMissFailed)
		}
	}
	// A count that is not there has a reason.
	if b.Slots.Used == nil && missing["slots"] == "" {
		missing["slots"] = gateMissFailed
	}
	if (b.Running == nil || b.Waiting == nil) && missing["queue"] == "" {
		missing["queue"] = gateMissFailed
	}
	commands := []gateBoardCommand{}
	for _, c := range b.Commands[:min(len(b.Commands), gateBoardCommands)] {
		commands = append(commands, gateBoardCommand{Name: gateToldLabel(c.Name), Label: gateGivenLabel(c.Label), State: gateWord(c.State, gateCommandStates, gateWaitLoad),
			Reason: gateWord(c.Reason, gateLoads, ""), Seconds: max(c.Seconds, 0), Worktree: gatePlace(c.Worktree), Agent: gateWord(c.Agent, gateAgents, "")})
	}
	var programs []gateBoardProgram
	if b.Programs != nil {
		programs = []gateBoardProgram{}
	}
	for _, p := range b.Programs[:min(len(b.Programs), gateBoardItems)] {
		programs = append(programs, gateBoardProgram{Name: gateProgramName(p.Name), ReadBps: p.ReadBps, WriteBps: p.WriteBps,
			Worktree: gatePlace(p.Worktree), Agent: gateWord(p.Agent, gateAgents, "")})
	}
	b.Reasons, b.Disks, b.Volumes, b.Missing, b.Commands, b.Programs = reasons, disks, volumes, missing, commands, programs
	return b
}

// gateCount is n without a negative number.
func gateCount(n *int) *int {
	if n == nil {
		return nil
	}
	return new(max(*n, 0))
}

// gatePlace is a folder by its last name.
func gatePlace(dir string) string { return cutLabel(baseName(dir)) }

// gateBoards answers the route: one look serves everybody who asks within
// gateBoardKeep, and the machine is measured by the watcher.
type gateBoards struct {
	watch *gateWatch

	mu   sync.Mutex
	at   time.Time
	last gateBoard
	busy *gateBoardLook // the look going on; nil without one
}

// gateBoardLook is one look: board is there once done is closed.
type gateBoardLook struct {
	done  chan struct{}
	board gateBoard
}

// changed: the settings are others now. A look that began before may hold the
// old ones: it answers who waits for it already and nobody after.
func (g *gateBoards) changed() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.at, g.busy = time.Time{}, nil
}

// get is the board of now, false when ctx ended first. A look goes on without
// the request that began it, for the others that wait.
func (g *gateBoards) get(ctx context.Context) (gateBoard, bool) {
	g.mu.Lock()
	if g.busy == nil && time.Since(g.at) < gateBoardKeep {
		defer g.mu.Unlock()
		return g.last, true
	}
	if g.busy == nil {
		g.busy = &gateBoardLook{done: make(chan struct{})}
		go func(look *gateBoardLook) {
			ctx, cancel := context.WithTimeout(context.Background(), gateBoardMost)
			defer cancel()
			look.board = g.watch.board(ctx)
			g.mu.Lock()
			if g.busy == look {
				g.last, g.at, g.busy = look.board, time.Now(), nil
			}
			g.mu.Unlock()
			close(look.done)
		}(g.busy)
	}
	look := g.busy
	g.mu.Unlock()
	select {
	case <-ctx.Done():
		return gateBoard{}, false
	case <-look.done:
		return look.board, true
	}
}

// board is the machine and its queue now, judged as the next command started
// in no project meets it. A disk that gives no answer ends the wait for it, not
// the board.
func (w *gateWatch) board(ctx context.Context) gateBoard {
	now, looks := w.now(), w.sampler.bounds()
	first, cancel := context.WithTimeout(ctx, gateBoardPart)
	defer cancel()
	type kept struct {
		gateReading
		ok bool
	}
	// Side by side: a hanging home directory costs one wait.
	settings := gateAsk(first, looks, "your settings", w.settings)
	queue := gateAsk(first, looks, "queue", func() (gateQueue, error) { return w.dir.queue(now), nil })
	r, ok := w.ask()
	overdue := false
	if !ok {
		shared := gateAsk(first, looks, "shared reading", func() (kept, error) {
			r, ok := w.dir.shared(w.version, w.sampler.scope, now)
			return kept{r, ok}, nil
		})
		overdue = w.overdue(now)
		r = w.soFar(first, overdue)
		if k, _ := shared(); k.ok {
			r, ok = k.gateReading, true
		}
	}
	b := gateBoard{Measuring: !ok && !overdue, CPU: r.CPU, Memory: r.Memory, Disks: r.Disks, PSI: r.PSI, Missing: map[string]string{}, IOCounts: gateIOCounts()}
	maps.Copy(b.Missing, r.Missing) // the reading is everybody's
	cfg, err := settings()
	if err != nil {
		cfg, b.Missing["settings"] = gateDefaults(), gateMissCode(err)
	}
	q, err := queue()
	if err != nil {
		q = gateQueue{err: err, slotsErr: err}
	}
	var running, waiting []gateEntry
	for _, e := range q.entries {
		if e.hasCommand() {
			running = append(running, e)
		} else {
			waiting = append(waiting, e)
		}
	}
	b.Unread = q.unread
	if q.err != nil {
		b.Missing["queue"] = gateMissCode(q.err)
	} else {
		b.Running, b.Waiting = new(len(running)), new(len(waiting))
	}
	b.Slots.Limit = cfg.Slots
	switch {
	case q.slotsErr != nil:
		b.Missing["slots"] = gateMissCode(q.slotsErr)
	case q.cleaning():
		b.Slots.Used = new(min(q.used, cfg.Slots)) // it holds them all, also those past the limit
	default:
		b.Slots.Used = &q.used
	}
	// The folders of the commands that are told, then the volumes.
	listed := slices.Concat(running, waiting)
	listed = listed[:min(len(listed), gateBoardCommands)]
	var dirs []string
	for _, e := range listed {
		dirs = append(dirs, e.Worktree)
	}
	for _, p := range r.IO {
		dirs = append(dirs, p.Worktree)
	}
	place := w.places(ctx, dirs)
	third, cancel := context.WithTimeout(ctx, gateBoardPart)
	defer cancel()
	vols := w.volumes(third, cfg)
	for _, v := range vols.there {
		b.Volumes = append(b.Volumes, gateBoardVolume{Label: v.Label, Total: &v.Total, Free: &v.Free, Counts: v.Counts})
	}
	for _, v := range vols.missed {
		b.Volumes = append(b.Volumes, gateBoardVolume{Label: v.Label, Missing: v.why, Counts: v.Counts})
	}
	res := judgeGate(r, vols.there, cfg).forNext(len(running) > 0)
	if !ok && res.Verdict == gateGo {
		res.Verdict = gateUnknown // the disk may say otherwise in a second
	}
	b.Verdict, b.Reasons = res.Verdict, res.Reasons

	for _, e := range listed {
		since := e.Created
		if e.hasCommand() {
			since = e.Started
		}
		b.Commands = append(b.Commands, gateBoardCommand{Name: e.Name, Label: e.Label, State: e.State, Reason: e.Reason,
			Seconds: int64(now.Sub(since).Seconds()), Worktree: place[e.Worktree], Agent: e.Agent})
	}
	if r.Missing["io"] == "" {
		b.Programs = []gateBoardProgram{}
	}
	for _, p := range r.IO {
		b.Programs = append(b.Programs, gateBoardProgram{p.Name, p.ReadBps, p.WriteBps, place[p.Worktree], p.Agent})
	}
	return b.clean()
}

// gateHomeForm is a home directory by where it lies.
var gateHomeForm = regexp.MustCompile(`(?i)(^|[/\\])(users|home)[/\\][^/\\]+[/\\]?$`)

// places are dirs as they are told: ~ for the home directory, whose last name
// is the user's, however it is spelled (a link, a short name of Windows), and
// for one that is a home directory by where it lies: Windows' own under WSL.
// One that cannot be looked at may be it, and is left out.
func (w *gateWatch) places(ctx context.Context, dirs []string) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, gateBoardPart)
	defer cancel()
	ask := func(dir string) func() (string, error) {
		return gateAsk(ctx, w.sampler.bounds(), "folder "+dir, func() (string, error) {
			if _, err := filepath.EvalSymlinks(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
			return foldGatePath(filepath.Clean(dir)), nil
		})
	}
	asked := map[string]func() (string, error){}
	for _, dir := range dirs {
		if dir != "" && asked[dir] == nil {
			asked[dir] = ask(dir)
		}
	}
	out := map[string]string{}
	if len(asked) == 0 {
		return out
	}
	home, homeErr := "", error(nil)
	if w.home != "" {
		home, homeErr = ask(w.home)()
	}
	for dir, answer := range asked {
		real, err := answer()
		switch {
		case gateHomeForm.MatchString(dir), err == nil && gateHomeForm.MatchString(real),
			w.home != "" && filepath.Clean(dir) == filepath.Clean(w.home), err == nil && homeErr == nil && w.home != "" && real == home:
			out[dir] = "~"
		case err == nil && homeErr == nil:
			out[dir] = dir
		}
	}
	return out
}

// soFar is what is known without waiting for a measurement: the CPU and memory
// the server reads anyway. The rest is still being measured, or overdue: it
// gave no answer in time.
func (w *gateWatch) soFar(ctx context.Context, overdue bool) gateReading {
	code := gateMissFirst
	if overdue {
		code = gateMissSlow
	}
	r := gateReading{Missing: map[string]string{loadDisk: code, "psi": code, "io": code}}
	why := func(err error) string {
		if err != nil {
			return gateMissCode(err)
		}
		return code
	}
	stats, _, errs := w.sampler.load(ctx, cpuTimes{})
	if stats.CPU != nil {
		r.CPU = &stats.CPU.Percent
	} else {
		r.Missing[loadCPU] = why(errs[sysCPU])
	}
	if stats.Memory != nil {
		r.Memory = &stats.Memory.Percent
	} else {
		r.Missing[loadMemory] = why(errs[sysMemory])
	}
	return r
}

func registerGateRoute(mux *http.ServeMux, w *gateWatch, allowed hostAllowlist) {
	boards := &gateBoards{watch: w}
	if w.own != nil {
		registerGateSlotsRoute(mux, w.own, boards, allowed)
	}
	mux.HandleFunc("/api/mux/gate", func(rw http.ResponseWriter, r *http.Request) {
		if !requireMethod(rw, r, http.MethodGet) {
			return
		}
		if msg := crossSiteRejection(allowed, r); msg != "" {
			jsonError(rw, msg, http.StatusForbidden)
			return
		}
		b, ok := boards.get(r.Context())
		if !ok {
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		if isViewOnly(r) {
			jsonOK(rw, b.view())
			return
		}
		jsonOK(rw, b)
	})
}
