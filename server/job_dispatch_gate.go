package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The dispatcher's settings and its admission gate. The settings live in
// <jobs dir>/dispatch.json, off until the user turns them on: only a
// signed-in browser, here or on another Termote that forwards it (canGrant),
// changes them (PUT /api/mux/dispatch, writeGuard, a body limit, audit
// dispatch_config), and the local socket may only turn it off (POST
// /api/mux/dispatch/off, termote agents automation off), so a machine
// without a browser of its own can always be stopped where it runs. The gate
// admits a job only
// while the machine has room: CPU and memory below their thresholds on
// average over the last minute (at least half of its samples read), fewer
// job agents working than maxWorking (the user's own agents weigh through
// the load only), and no plan limit window at or above planPercent.

// dispatchSettings is dispatch.json.
type dispatchSettings struct {
	Enabled     bool `json:"enabled"`
	MaxWorking  int  `json:"maxWorking"`
	CPUPercent  int  `json:"cpuPercent"`
	MemPercent  int  `json:"memPercent"`
	PlanPercent int  `json:"planPercent"`
}

var defaultDispatchSettings = dispatchSettings{MaxWorking: 2, CPUPercent: 70, MemPercent: 80, PlanPercent: 90}

const (
	dispatchSettingsFile = "dispatch.json"
	// gatePoints: the samples the gate averages (a minute, 5 s apart);
	// gateMinPoints of them must have read.
	gatePoints    = 12
	gateMinPoints = 6
	// gateWindow: how old a sample may be to count (a minute and a sample):
	// after a suspension, the history from before it says nothing of now.
	gateWindow = (gatePoints + 1) * systemInterval
	// codexQuietFor: a Codex on tmux whose rollout grew no longer for this
	// long is not counted as working: its rollout records no dialog, so one
	// waiting on the user reads as a turn that never ends (checked on Codex
	// 0.177.4: the rollout stays the same size while an approval waits).
	codexQuietFor = 10 * time.Minute
)

// dispatchOffRoute turns Automation off (handleDispatchOff).
const dispatchOffRoute = "/api/mux/dispatch/off"

// errDispatchChanged: the settings are not the ones the page read (was).
var errDispatchChanged = &codedError{"dispatch_changed", "Automation's settings changed since they were read", http.StatusConflict}

var errDispatchSettings = &codedError{"dispatch_invalid", "maxWorking is 1 to 8; the percentages are 10 to 100", http.StatusBadRequest}

// dispatchConfig keeps the settings in memory and on disk.
type dispatchConfig struct {
	dir string
	mu  sync.Mutex
	cur dispatchSettings
}

// loadDispatchConfig reads dir's dispatch.json; a missing or unreadable
// file is the defaults, off.
func loadDispatchConfig(dir string) *dispatchConfig {
	c := &dispatchConfig{dir: dir, cur: defaultDispatchSettings}
	if dir == "" {
		return c
	}
	b, err := readStateFile(filepath.Join(dir, dispatchSettingsFile))
	if err != nil {
		return c
	}
	var s dispatchSettings
	if json.Unmarshal(b, &s) == nil && s.valid() {
		c.cur = s
	}
	return c
}

func (s dispatchSettings) valid() bool {
	pct := func(n int) bool { return n >= 10 && n <= 100 }
	return s.MaxWorking >= 1 && s.MaxWorking <= 8 && pct(s.CPUPercent) && pct(s.MemPercent) && pct(s.PlanPercent)
}

func (c *dispatchConfig) get() dispatchSettings {
	if c == nil {
		return dispatchSettings{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cur
}

func (c *dispatchConfig) set(s dispatchSettings) error {
	if !s.valid() {
		return errDispatchSettings
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir == "" {
		return errJobsUnavailable
	}
	b, _ := json.Marshal(s)
	if err := writeStateFile("dispatch", c.dir, "dispatch", filepath.Join(c.dir, dispatchSettingsFile), b, true); err != nil {
		return err
	}
	c.cur = s
	return nil
}

// unattended is what this server can do for a kind with nobody watching:
// start it (a backend that starts agents and types into them) and resume
// one of its sessions in a new tab (not psmux, a kind with a history).
type unattended struct{ start, resume bool }

func (a *agentAPI) unattendedSupport(kind string) unattended {
	return unattendedFor(a.m, kind)
}

// unattendedFor is unattendedSupport; tests replace it.
var unattendedFor = unattendedSupport

func unattendedSupport(m Mux, kind string) unattended {
	if m == nil {
		return unattended{}
	}
	_, writes := m.(agentWriter)
	_, starts := shellStarterOf(m)
	if _, ok := m.(agentStarter); ok {
		starts = true
	}
	ok := writes && starts && m.Caps().AgentStart && agentStartKind(kind)
	if _, known := agentStartArgs[kind]; !known {
		ok = false
	}
	// Codex's Chat view and status come from the process (codexProcSupported):
	// without it nothing tells when it may be sent its prompt.
	if kind == "codex" && !codexProcSupported {
		ok = false
	}
	return unattended{start: ok, resume: ok && runsTasks(m) && slices.Contains(historyAgents, kind)}
}

// gateStatus is the gate as the PWA shows it, and why it is closed.
type gateStatus struct {
	Enabled bool     `json:"enabled"`
	Open    bool     `json:"open"`
	Reason  string   `json:"reason,omitempty"`
	CPU     *float64 `json:"cpu,omitempty"`
	Mem     *float64 `json:"mem,omitempty"`
	Working int      `json:"working"`
	// Plan: the highest share used of a plan limit window; PlanUnknown, no
	// reading at all (the gate admits, and says so).
	Plan        *float64 `json:"plan,omitempty"`
	PlanStale   bool     `json:"planStale,omitempty"`
	PlanUnknown bool     `json:"planUnknown,omitempty"`
}

// Why the gate is closed.
const (
	gateOff        = "off"
	gateUnmeasured = "unmeasured"
	gateCPU        = "cpu"
	gateMemory     = "memory"
	gateWorking    = "working"
	gatePlan       = "plan"
)

// average is the mean of the non-null values among the last gatePoints
// points taken within gateWindow of now, nil with fewer than gateMinPoints
// of them.
func average(points []sysPoint, now time.Time, pick func(sysPoint) *float64) *float64 {
	if len(points) > gatePoints {
		points = points[len(points)-gatePoints:]
	}
	sum, n := 0.0, 0
	for _, p := range points {
		if now.Sub(p.T) > gateWindow {
			continue
		}
		if v := pick(p); v != nil {
			sum += *v
			n++
		}
	}
	if n < gateMinPoints {
		return nil
	}
	avg := round1(sum / float64(n))
	return &avg
}

// gate reads the gate now: the samples, the job agents working in snap,
// the plan limits (asking for the readings that are due).
func (a *agentAPI) gate(s dispatchSettings, snap Snapshot, list []job) gateStatus {
	g := gateStatus{Enabled: s.Enabled}
	if a.system != nil {
		h := a.system.report().History
		now := time.Now()
		g.CPU = average(h, now, func(p sysPoint) *float64 { return p.CPU })
		g.Mem = average(h, now, func(p sysPoint) *float64 { return p.Mem })
	}
	g.Working = a.jobsWorking(snap, list)
	var u planUse
	if a.planLimits != nil {
		u = a.planLimits.gateUse()
	}
	return gateOf(s, g, u)
}

// gateOf decides the gate from what was read: g's samples and working
// agents, and the plan limits' use u.
func gateOf(s dispatchSettings, g gateStatus, u planUse) gateStatus {
	g.Enabled = s.Enabled
	if u.Known {
		v := u.Highest
		g.Plan, g.PlanStale = &v, u.Stale
	} else {
		g.PlanUnknown = true
	}
	switch {
	case !s.Enabled:
		g.Reason = gateOff
	case g.CPU == nil || g.Mem == nil:
		g.Reason = gateUnmeasured
	case *g.CPU >= float64(s.CPUPercent):
		g.Reason = gateCPU
	case *g.Mem >= float64(s.MemPercent):
		g.Reason = gateMemory
	case g.Working >= s.MaxWorking:
		g.Reason = gateWorking
	case g.Plan != nil && *g.Plan >= float64(s.PlanPercent):
		g.Reason = gatePlan
	default:
		g.Open = true
	}
	return g
}

// jobsWorking counts the agents of unfinished jobs working in snap: not
// idle, not waiting on a dialog or a question. A Codex whose rollout has
// not grown for codexQuietFor waits on the user, whatever its status says.
func (a *agentAPI) jobsWorking(snap Snapshot, list []job) int {
	n := 0
	for _, j := range list {
		// A start under way, or an agent the dispatcher started that still
		// waits for its prompt (a trust dialog among them), counts: neither
		// shows as working yet.
		if !jobFinished(j.State) && j.Dispatch != nil && (j.leasing() || j.Dispatch.Prompt) {
			n++
			continue
		}
		if j.Agent == nil || jobFinished(j.State) {
			continue
		}
		if j.checking() {
			// Its check commands use the machine as an agent does.
			n++
			continue
		}
		live := a.jobLiveIn(snap, j)
		if live.Status != "working" && live.Status != "background" {
			continue
		}
		if j.Agent.Kind == "codex" && a.codexQuiet(live.PaneID) {
			continue
		}
		n++
	}
	return n
}

// codexQuiet: the Codex in paneID writes a rollout that has not changed for
// codexQuietFor (none known: not quiet).
func (a *agentAPI) codexQuiet(paneID string) bool {
	s, err := a.session(paneID)
	if err != nil || s.Agent != "codex" || s.Rollout == "" {
		return false
	}
	fi, err := os.Stat(s.Rollout)
	return err == nil && time.Since(fi.ModTime()) >= codexQuietFor
}

// handleDispatch serves GET /api/mux/dispatch (the settings and the gate
// now, for a full client) and PUT (new settings, the user's own say). A PUT
// with was, the settings the page showed, saves only while they still hold:
// else 409 dispatch_changed with the settings as they are, so a page left
// open never turns Automation back on unseen. A PUT without was (a page of an
// older Termote) is refused the same way when it would turn Automation on.
func (a *agentAPI) handleDispatch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if !requireWriteRole(w, r) {
			return
		}
	case http.MethodPut:
		if !requireWriteRole(w, r) {
			return
		}
		if !canGrant(r) {
			writeJobError(w, errRunUserOnly)
			return
		}
		var in struct {
			dispatchSettings
			Was *dispatchSettings `json:"was"`
		}
		if !decodeJobBodyOnly(w, r, &in) {
			return
		}
		if a.jobs == nil || a.dispatch == nil {
			writeJobError(w, errJobsUnavailable)
			return
		}
		// An error of the disk is logged by writeJobError, never sent.
		if err := a.dispatch.setSettings(in.dispatchSettings, in.Was); errors.Is(err, errDispatchChanged) {
			writeDispatchChanged(w, a.dispatch.cfg.get())
			return
		} else if err != nil {
			writeJobError(w, err)
			return
		}
		auditDispatchConfig(r, in.dispatchSettings)
		a.dispatch.wake()
	default:
		w.Header().Set("Allow", "GET, PUT")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.jobs == nil || a.dispatch == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	s := a.dispatch.cfg.get()
	snap, _ := a.activity.lastSnapshot()
	list, _ := a.jobs.jobs()
	jsonOK(w, map[string]any{"settings": s, "gate": a.gate(s, snap, list), "canGrant": canGrant(r)})
}

func auditDispatchConfig(r *http.Request, s dispatchSettings) {
	by, via := auditWho(r)
	auditf("dispatch_config", "enabled", s.Enabled, "max_working", s.MaxWorking, "cpu", s.CPUPercent,
		"mem", s.MemPercent, "plan", s.PlanPercent, "by", by, "via", via)
}

func writeDispatchChanged(w http.ResponseWriter, s dispatchSettings) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(errDispatchChanged.status)
	json.NewEncoder(w).Encode(map[string]any{"code": errDispatchChanged.code, "error": errDispatchChanged.msg, "settings": s})
}

// handleDispatchOff serves POST /api/mux/dispatch/off: it only turns
// Automation off, so it takes no browser, but only from this machine's local
// socket (termote agents automation off). An agent here can call it too: it
// can only make less run on its own. Nothing over the local socket turns it
// on.
func (a *agentAPI) handleDispatchOff(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "socket_only", "only termote agents on this machine turns Automation off this way", http.StatusForbidden)
		return
	}
	if a.jobs == nil || a.dispatch == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	s, changed, err := a.dispatch.turnOff()
	if err != nil {
		writeJobError(w, err)
		return
	}
	if changed {
		auditDispatchConfig(r, s)
		a.dispatch.wake()
	}
	jsonOK(w, map[string]any{"settings": s, "changed": changed})
}
