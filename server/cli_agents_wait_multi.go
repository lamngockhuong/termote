package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
)

// termote agents wait over several machines: a pane or a job named
// <machine>::<pane>@<seq> or --job <machine>::<id> is one of that machine's,
// and wait --mine takes the jobs this pane made or started on every machine
// (this server's index of them, never what a machine says). Each machine
// (and this server) is one part: the single-target wait on its own copy of
// the CLI, writing to its own buffer, polling as it always does. One
// dispatcher reads what each part reports, prints every result, and ends the
// wait: the first part that ended (a turn, a dialog, an agent gone, a reset)
// stops the others; idle needs every part that answers idle; a machine that
// has not answered for machineOfflineAfter is offline, which never hides a
// result of another (agentsExitOffline only when nothing else ended); a
// disabled machine's part ends at once and counts the same. One
// next: line names what is left, each with its machine.

// agentsExitOffline: every machine the wait was left with stopped answering
// (or, at idle or the timeout, one did), and nothing ended.
const agentsExitOffline = 12

// machineOfflineAfter without an answer makes a machine's part offline: a
// machine that restarts (an update) comes back well within it.
var machineOfflineAfter = time.Minute

// errWaitStopped: another part of the wait ended it.
var errWaitStopped = errors.New("another part of the wait ended it")

// waitDispatch is what the parts of one wait share with its dispatcher.
type waitDispatch struct {
	mu      sync.Mutex
	stop    chan struct{} // closed: every part ends
	stopped bool
	// wake is closed once every part that answers is idle: an idle part
	// polls once more and ends.
	wake    chan struct{}
	allIdle bool
	// changed tells the dispatcher that a part's state changed.
	changed chan struct{}
}

func (d *waitDispatch) poke() {
	select {
	case d.changed <- struct{}{}:
	default:
	}
}

// halt ends every part; d.mu is held.
func (d *waitDispatch) halt() {
	if !d.stopped {
		d.stopped = true
		close(d.stop)
	}
}

// waitPart is one machine's (or this server's) part of a wait.
type waitPart struct {
	target agentsTarget // its id is "" for this server
	run    func(c *cli) error
	out    bytes.Buffer
	errOut bytes.Buffer
	// Under waitDispatch.mu:
	idle      bool
	failSince time.Time
	offline   bool
	next      []string // what is left of it, with its machine
	mine      bool     // what is left is wait --mine
	done      bool
	err       error
	printed   bool
}

// ref names p's pane or job id x in a command: <machine>::x on a machine.
func (p *waitPart) ref(x string) string {
	if p.target.id == "" {
		return x
	}
	return p.target.ref + machineSep + x
}

func (p *waitPart) refs(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = p.ref(x)
	}
	return out
}

// waitControl is a part's link to its dispatcher (cli.waitCtl).
type waitControl struct {
	d *waitDispatch
	p *waitPart
}

// nextPanes records the panes left of the part, each pane@seq.
func (w *waitControl) nextPanes(refs []string) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.p.next = w.p.refs(refs)
}

// nextJobs records the jobs left of the part (with mine: wait --mine).
func (w *waitControl) nextJobs(ids []string, mine bool) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.p.mine = mine
	w.p.next = nil
	if !mine {
		w.p.next = w.p.refs(ids)
	}
}

// failing: a read of the part's machine failed; offline once it has failed
// for machineOfflineAfter without an answer in between.
func (w *waitControl) failing() {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	if w.p.failSince.IsZero() {
		w.p.failSince = time.Now()
	}
	if !w.p.offline && time.Since(w.p.failSince) >= machineOfflineAfter {
		w.p.offline = true
		w.d.poke()
	}
}

func (w *waitControl) answered() {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.p.failSince = time.Time{}
	if w.p.offline {
		w.p.offline = false
		w.d.poke()
	}
}

// waitRead runs fn, a read before the wait starts. A machine's part tries
// again until it answers (offline meanwhile, which the dispatcher weighs);
// alone, or for this server, a failure ends the wait as it always did.
func (c *cli) waitRead(fn func() error) error {
	if c.waitCtl == nil || c.machine.id == "" {
		return fn()
	}
	failures := 0
	for {
		err := fn()
		if err == nil {
			c.waitReadOK()
			return nil
		}
		if c.waitGivesUp(err, &failures) {
			return err
		}
		if !c.waitPause() {
			return errWaitStopped
		}
	}
}

// waitGivesUp: a read failed with err, *failures in a row before it. Alone,
// or for this server, agentsWaitFailures in a row end the wait. A machine
// that does not answer is offline after a while instead, its part still
// polling; one removed or disabled ends its part.
func (c *cli) waitGivesUp(err error, failures *int) bool {
	if c.waitCtl != nil && c.machine.id != "" {
		switch code := machineCallCode(err); {
		case code == "machine_unknown", code == "machine_disabled":
			return true
		case code != "" || errors.Is(err, errAgentsMaybeSent):
			*failures = 0
			c.waitCtl.failing()
			return false
		}
	}
	*failures++
	return *failures >= agentsWaitFailures
}

// waitReadOK: a read answered.
func (c *cli) waitReadOK() {
	if c.waitCtl != nil {
		c.waitCtl.answered()
	}
}

// waitIdle tells whether the part has nothing to wait for (idle) and,
// when it has not, whether it keeps polling: alone it ends the wait; in a
// wait over several machines it ends only once every part is idle.
func (c *cli) waitIdle(idle bool) bool {
	w := c.waitCtl
	if w == nil {
		return false
	}
	w.d.mu.Lock()
	changed := w.p.idle != idle
	w.p.idle = idle
	all := w.d.allIdle
	w.d.mu.Unlock()
	if changed {
		w.d.poke()
	}
	return idle && !all
}

// waitPause waits for the next poll; false when another part ended the
// wait.
func (c *cli) waitPause() bool { return c.waitPauseFor(agentsWaitEvery) }

func (c *cli) waitPauseFor(d time.Duration) bool {
	w := c.waitCtl
	if w == nil {
		time.Sleep(d)
		return true
	}
	stop, wake := w.ends()
	select {
	case <-stop:
		return false
	default:
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-stop:
		return false
	case <-wake:
	case <-t.C:
	}
	return true
}

// waitKind is what a wait waits on.
type waitKind int

const (
	waitOnPanes waitKind = iota
	waitOnJobs
	waitOnMine
)

// agentsWaitRoute runs wait: on this server alone as it always did, or over
// several machines (a <machine>:: reference, --machine, or wait --mine with
// jobs this pane made or started on a machine).
func (c *cli) agentsWaitRoute(args []string) error {
	mine := waitMineArg(args)
	kind := waitOnPanes
	switch {
	case mine:
		kind = waitOnMine
	case slices.Contains(args, "--job") || slices.Contains(args, "-job"):
		kind = waitOnJobs
	}
	named := slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, machineSep) })
	if c.machine.id == "" && !named {
		switch kind {
		case waitOnPanes:
			return c.agentsWait(args)
		case waitOnJobs:
			return c.agentsWaitJobs(args)
		}
	}
	if c.machine.id != "" {
		// What this wait prints names each machine itself.
		out, errOut := c.out, c.errOut
		if hw, ok := out.(*machineHintWriter); ok {
			c.out = hw.w
		}
		if ew, ok := errOut.(*machineHintWriter); ok {
			c.errOut = ew.w
		}
		defer func() { c.out, c.errOut = out, errOut }()
	}
	return c.agentsWaitMulti(args, kind)
}

// agentsWaitMulti reads the wait's arguments, makes one part per machine
// and runs them.
func (c *cli) agentsWaitMulti(args []string, kind waitKind) error {
	timeout, after, hasAfter := time.Duration(0), "", false
	var refs []string
	switch kind {
	case waitOnMine:
		t, err := c.parseWaitMine(args)
		if err != nil {
			return err
		}
		timeout = t
	case waitOnJobs:
		timeout = agentsJobsWait
		fs := c.newFlagSet("agents wait")
		fs.DurationVar(&timeout, "timeout", agentsJobsWait, "")
		fs.Bool("job", true, "")
		pos, err := parseArgs(fs, args)
		if err != nil {
			return flagErr(err)
		}
		switch {
		case len(pos) == 0:
			return usageError("wait --job needs at least one job id\n%s", waitJobUsage)
		case timeout <= 0:
			return usageError("--timeout must be more than 0\n%s", waitJobUsage)
		}
		refs = pos
	default:
		timeout = 30 * time.Minute
		fs := c.newFlagSet("agents wait")
		fs.DurationVar(&timeout, "timeout", timeout, "")
		fs.Func("after", "", func(v string) error { after, hasAfter = v, true; return nil })
		pos, err := parseArgs(fs, args)
		if err != nil {
			return flagErr(err)
		}
		if len(pos) == 0 || timeout <= 0 {
			return usageError(agentsUsage)
		}
		if len(pos) > agentsWaitMost {
			return usageError("wait takes at most %d panes", agentsWaitMost)
		}
		refs = pos
	}

	base := c.machine
	defer func() { c.machine = base }()
	port := base.port
	if port == 0 {
		p, err := c.agentsPort()
		if err != nil {
			return err
		}
		port = p
	}
	// This pane and the index are read once, before the parts copy the CLI.
	c.machine = agentsTarget{port: port}
	o, index := c.originSelfInfo(), c.remoteIndex()
	c.machine = base
	var machines []MachineInfo
	machinesRead := false
	targetOf := func(key string) (agentsTarget, error) {
		if !machinesRead {
			list, err := c.machinesGet(port)
			if err != nil {
				return agentsTarget{}, err
			}
			machines, machinesRead = list, true
		}
		m, err := findMachineInfo(machines, key)
		if err != nil {
			return agentsTarget{}, err
		}
		return agentsTarget{id: m.ID, label: m.Label, ref: machineRefFor(machines, m), port: port}, nil
	}

	// The parts, in the order first named: each with its references
	// (without the machine) or, for --mine, this server and each machine
	// with jobs of this pane in the index.
	var targets []agentsTarget
	partRefs := map[string][]string{}
	add := func(t agentsTarget, ref string) {
		if !slices.ContainsFunc(targets, func(o agentsTarget) bool { return o.id == t.id }) {
			targets = append(targets, t)
		}
		if ref != "" {
			partRefs[t.id] = append(partRefs[t.id], ref)
		}
	}
	var off []string // the disabled machines with unfinished jobs of --mine
	if kind == waitOnMine {
		switch {
		case base.id == "" && c.originOwnerOf(o) == "":
			// Nothing of this pane's can be on a machine: the wait on
			// this server alone, with its own refusals.
			return c.agentsWaitMine(args)
		case c.originOwnerOf(o) == "":
			return errWaitMineSelf
		case base.id != "":
			add(base, "")
		default:
			add(agentsTarget{}, "")
			for _, r := range index {
				if r.Owner != o.key || slices.ContainsFunc(targets, func(t agentsTarget) bool { return t.id == r.Machine }) {
					continue
				}
				t, err := targetOf(r.Machine)
				if err != nil {
					continue // removed since: its jobs went with it
				}
				if slices.ContainsFunc(machines, func(m MachineInfo) bool { return m.ID == t.id && m.Status == machineDisabled }) {
					if !r.Finished && !slices.Contains(off, t.id) {
						off = append(off, t.id)
						c.warnf("machine %s is disabled: your jobs there are not waited on", plainText(t.label))
					}
					continue
				}
				add(t, "")
			}
			if len(targets) == 1 {
				return waitLeftOut(c.agentsWaitMine(args), off)
			}
		}
	} else {
		for _, r := range refs {
			key, rest, named := strings.Cut(r, machineSep)
			if !named {
				add(base, r)
				continue
			}
			if key == "" || rest == "" {
				return usageError("%q names no machine or no %s; write <machine>%s<id>", plainText(r), map[bool]string{true: "job", false: "pane"}[kind == waitOnJobs], machineSep)
			}
			t, err := targetOf(key)
			if err != nil {
				return err
			}
			add(t, rest)
		}
		if hasAfter && len(targets) > 1 {
			return usageError("--after is one server's number: name each pane with its own mark (<machine>%s<pane>@<seq>)", machineSep)
		}
	}

	d := &waitDispatch{stop: make(chan struct{}), wake: make(chan struct{}), changed: make(chan struct{}, 1)}
	var parts []*waitPart
	for _, t := range targets {
		t.port, t.self, t.index, t.read = port, &o, index, true
		p := &waitPart{target: t}
		own := partRefs[t.id]
		switch kind {
		case waitOnPanes:
			a := []string{"--timeout=" + timeout.String()}
			if hasAfter {
				a = append(a, "--after="+after)
			}
			a = append(a, own...)
			p.next = p.refs(own)
			p.run = func(cc *cli) error { return cc.agentsWait(a) }
		case waitOnJobs:
			a := append([]string{"--job", "--timeout=" + timeout.String()}, own...)
			p.next = p.refs(own)
			p.run = func(cc *cli) error { return cc.agentsWaitJobs(a) }
		case waitOnMine:
			p.mine = true
			w := jobWait{self: o.key, pane: o.pane}
			if t.id != "" {
				id := t.id
				w = jobWait{self: c.originOwnerOf(o), owner: func(j jobView) bool { return remoteOwner(index, id, j.ID) == o.key }}
			}
			p.run = func(cc *cli) error { return cc.waitJobs(port, w, timeout) }
		}
		parts = append(parts, p)
	}
	return waitLeftOut(c.runWaitParts(d, parts, kind), off)
}

// waitLeftOut is a wait's end when the jobs on machines off were left out:
// idle or timed out, it is agentsExitOffline, as those jobs were not read.
func waitLeftOut(err error, off []string) error {
	if o, _ := waitOutcomeOf(err); len(off) > 0 && (o == outcomeIdle || o == outcomeTimeout) {
		return &exitError{code: agentsExitOffline}
	}
	return err
}

// originOwnerOf is originOwner for o, this server's pane.
func (c *cli) originOwnerOf(o originSelf) string {
	if o.key == "" || !machineIDRe.MatchString(o.instance) {
		return ""
	}
	return originKey(o.instance)
}

// waitOutcome sorts what a part's wait returned.
type waitOutcome int

const (
	outcomeEnded   waitOutcome = iota // a turn, a dialog, a gone agent, a reset
	outcomeTimeout                    // agentsExitTimeout
	outcomeIdle                       // agentsExitIdle
	outcomeStopped                    // another part ended the wait
	outcomeFatal                      // an error: the part is dropped
)

func waitOutcomeOf(err error) (waitOutcome, int) {
	var ee *exitError
	switch {
	case err == nil:
		return outcomeEnded, 0
	case errors.Is(err, errWaitStopped):
		return outcomeStopped, 0
	case errors.As(err, &ee) && ee == err && ee.msg == "":
		switch ee.code {
		case agentsExitGone, agentsExitDialog, agentsExitReset:
			return outcomeEnded, ee.code
		case agentsExitTimeout:
			return outcomeTimeout, ee.code
		case agentsExitIdle:
			return outcomeIdle, ee.code
		}
	}
	return outcomeFatal, 1
}

// waitEndRank orders the ends of a wait, gravest first: an agent gone, a
// dialog, the history reset, a turn ended.
func waitEndRank(code int) int {
	switch code {
	case agentsExitGone:
		return 3
	case agentsExitDialog:
		return 2
	case agentsExitReset:
		return 1
	}
	return 0
}

// runWaitParts runs every part at once and prints what they report.
func (c *cli) runWaitParts(d *waitDispatch, parts []*waitPart, kind waitKind) error {
	for _, p := range parts {
		cc := *c
		cc.machine = p.target
		cc.waitCtl = &waitControl{d: d, p: p}
		cc.out, cc.errOut = &p.out, &p.errOut
		if p.target.id != "" {
			cc.out = &machineHintWriter{w: &p.out, ref: p.target.ref}
			cc.errOut = &machineHintWriter{w: &p.errOut, ref: p.target.ref}
		}
		go func() {
			err := p.run(&cc)
			if p.target.id != "" && err != nil && !errors.Is(err, errWaitStopped) {
				err = machineHintError(err, p.target.ref)
			}
			d.mu.Lock()
			p.done, p.err = true, err
			d.mu.Unlock()
			d.poke()
		}()
	}
	offlineEnd := false
	for {
		<-d.changed
		d.mu.Lock()
		var ready []*waitPart
		remaining := 0
		allOffline, liveIdle, live := true, true, 0
		ended := false
		for _, p := range parts {
			if p.done {
				if !p.printed {
					p.printed = true
					ready = append(ready, p)
				}
				if o, _ := waitOutcomeOf(p.err); o == outcomeEnded {
					ended = true
				}
				continue
			}
			remaining++
			if !p.offline {
				allOffline = false
				live++
				liveIdle = liveIdle && p.idle
			}
		}
		if !d.stopped {
			switch {
			case ended:
				d.halt()
			case remaining > 0 && allOffline:
				offlineEnd = true
				d.halt()
			case !d.allIdle && live > 0 && liveIdle:
				d.allIdle = true
				close(d.wake)
			}
		}
		d.mu.Unlock()
		for _, p := range ready {
			c.printWaitPart(p)
		}
		if remaining == 0 {
			break
		}
	}
	return c.endWaitParts(parts, kind, offlineEnd)
}

// printWaitPart prints what a part wrote; a machine's lines name it.
func (c *cli) printWaitPart(p *waitPart) {
	prefix := ""
	if p.target.id != "" {
		prefix = "[" + p.target.ref + "] "
	}
	for _, b := range []struct {
		buf *bytes.Buffer
		w   io.Writer
	}{{&p.out, c.out}, {&p.errOut, c.errOut}} {
		for line := range strings.Lines(b.buf.String()) {
			io.WriteString(b.w, prefix+line)
		}
	}
	o, _ := waitOutcomeOf(p.err)
	if o == outcomeFatal {
		fmt.Fprintf(c.errOut, "%s%s %v\n", prefix, c.paint(ansiRed, "[ERROR]"), p.err)
	}
}

// endWaitParts prints the machines that did not answer and the one next:
// line, and gives the wait's exit status.
func (c *cli) endWaitParts(parts []*waitPart, kind waitKind, offlineEnd bool) error {
	best, anyEnded, anyOffline, anyTimeout, anyIdle := 0, false, false, false, false
	var fatal []*waitPart
	var next []string
	mine := false
	for _, p := range parts {
		o, code := waitOutcomeOf(p.err)
		switch o {
		case outcomeEnded:
			if !anyEnded || waitEndRank(code) > waitEndRank(best) {
				best = code
			}
			anyEnded = true
		case outcomeTimeout:
			anyTimeout = true
		case outcomeIdle:
			anyIdle = true
		case outcomeFatal:
			fatal = append(fatal, p)
			// Its jobs or panes were not read: never a plain idle.
			anyOffline = anyOffline || machineCallCode(p.err) == "machine_disabled"
			continue
		}
		if p.offline {
			anyOffline = true
			fmt.Fprintf(c.out, "Machine %s (%s) has not answered for %s; check it: termote machine status\n",
				plainText(p.target.label), p.target.id, machineOfflineAfter)
		}
		next = append(next, p.next...)
		mine = mine || p.mine
	}
	if len(fatal) == len(parts) {
		// Nothing to wait on is left: the last error ends the wait, as
		// for a wait on one server (the others are printed).
		return fatal[len(fatal)-1].err
	}
	switch {
	case kind == waitOnMine && mine:
		fmt.Fprintln(c.out, "next: termote agents wait --mine")
	case kind == waitOnJobs && len(next) > 0:
		fmt.Fprintf(c.out, "next: termote agents wait --job %s\n", shellArgs(next))
	case kind == waitOnPanes && len(next) > 0:
		fmt.Fprintf(c.out, "next: termote agents wait %s\n", shellArgs(next))
	case kind == waitOnPanes:
		fmt.Fprintln(c.out, "next: no pane left to wait on (send and start print the pane@seq to wait on for the pane they give work to)")
	}
	code := 0
	switch {
	case anyEnded:
		code = best
	case offlineEnd || anyOffline:
		code = agentsExitOffline
	case anyTimeout:
		code = agentsExitTimeout
	case anyIdle:
		code = agentsExitIdle
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}
