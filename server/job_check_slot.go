package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"sync"
	"time"
)

// The check of a job takes one of the slots `termote gate` shares out
// (gate_slots.go), so checks and the commands run by hand never use more than
// the user allows together. It waits for a slot only, never for the machine's
// load or for disk space.

// checkSlotLabel names a check in the gate's queue.
const checkSlotLabel = "job check"

// Variables for tests: how long a check waits for a slot, and how long a record
// that cannot be read may be the one of a check still ending in its worktree.
var (
	checkSlotWait   = time.Hour
	checkUnsureMost = 10 * time.Second
)

var (
	// errCheckNoRoom: no slot was free in checkSlotWait.
	errCheckNoRoom = errors.New("no slot was free")
	// errCheckUnwaited: the wait was ended from outside.
	errCheckUnwaited = errors.New("the wait was ended")
)

// checkGate gives the checks of this server their slots; c names the gate's
// directory and the user's own settings.
type checkGate struct{ c *cli }

// checkSlot is a check's place in the queue and then its slot, held over all
// of its commands.
type checkSlot struct {
	exe    string      // the Termote binary, for the guard
	ticket *gateTicket // nil when slots cannot be used here
	marker string      // TERMOTE_GATE_ENTRY of the commands
	stop   chan struct{}
	hist   *checkHistory
	began  bool // a command was run
	kept   bool // a guard still holds the slot, for a process that does not end
}

// wait returns once the check of the worktree wt has a slot: errCheckNoRoom
// after checkSlotWait, errCheckUnwaited once ctx ends or off closes. Where
// slots cannot be used the check runs without one, as a command by hand does.
func (g *checkGate) wait(ctx context.Context, wt string, off <-chan struct{}, lg io.Writer) (*checkSlot, error) {
	s := &checkSlot{exe: gateSelf(g.c.stableExe()), marker: gateDirectMark + strconv.Itoa(os.Getpid())}
	// One spelling for every server: links and short names resolved. A disk that
	// does not answer keeps nobody here.
	if real, err := gateTry(ctx, machineLooks, "worktree "+wt, func() (string, error) { return setupRunKey(wt), nil }); err == nil {
		wt = real
	}
	began := time.Now()
	s.hist = &checkHistory{c: g.c, row: newGateHistoryRow(checkSlotLabel), since: began}
	deadline := began.Add(checkSlotWait)
	limit := gateDefaultSlots()
	for said := false; ; said = true {
		limit = g.c.gateSlots(limit)
		s.hist.row.limit(limit)
		ok, err := s.take(g.c, wt, limit, time.Since(began) >= checkUnsureMost)
		if err != nil && !errors.Is(err, errGateBusy) {
			log.Printf("job check: %s cannot be used (%v): the number of commands running at once is not limited", g.c.gateDir(), err)
			fmt.Fprintln(lg, "\nruns without a slot: Termote cannot use its state folder, so checks and commands are not limited")
			s.close()
			s.hist.row.Slots, s.hist.row.LimitChanged = nil, false
			s.hist.start()
			return s, nil
		}
		if ok {
			s.hist.row.admit()
			s.hist.start()
			return s, nil
		}
		if !said {
			fmt.Fprintln(lg, "\nwaiting for a free slot (termote gate status)")
		}
		if !time.Now().Before(deadline) {
			s.close()
			s.hist.noRoom()
			return nil, errCheckNoRoom
		}
		select {
		case <-time.After(gateSlotPoll):
			continue
		case <-ctx.Done():
		case <-off:
		}
		s.close()
		return nil, errCheckUnwaited
	}
}

// gateDefaultSlots is the number of slots of a user who set none.
func gateDefaultSlots() int {
	s, _ := gateSettingNamed("slots")
	v, _ := s.parse(s.def)
	return v.(int)
}

// take asks once for one of limit slots; late: a record that cannot be read was
// waited for long enough.
func (s *checkSlot) take(c *cli, wt string, limit int, late bool) (bool, error) {
	if s.ticket == nil {
		d, err := c.makeGateDir()
		if err != nil {
			return false, err
		}
		t, err := d.newTicket(gateEntry{Version: gateEntryVersion, ID: newGateID(), Name: checkSlotLabel, Worktree: wt,
			State: gateWaitLoad, PID: os.Getpid(), Created: time.Now()}, new(sync.Mutex))
		if err != nil {
			return false, err
		}
		s.ticket, s.marker, s.stop = t, t.entry.ID, make(chan struct{})
		go s.beat(t, s.stop)
	}
	if running, sure := s.runsIn(wt); running || !sure && !late {
		return false, nil
	}
	return s.ticket.take(limit)
}

// runsIn reports whether another check runs in the worktree wt: the one of a
// server that was killed, whose guard still ends the commands. sure is false
// when a record that may be its own cannot be read.
func (s *checkSlot) runsIn(wt string) (running, sure bool) {
	list, unread, err := s.ticket.dir.list(time.Now())
	for _, e := range list {
		// With a slot it is out of the queue, also when the record could not be
		// saved once more to say that it runs.
		has := e.hasCommand() || e.State == gateWaitLoad && !e.Queued.IsZero()
		if has && e.ID != s.ticket.entry.ID && e.Name == checkSlotLabel && sameSetupKey(e.Worktree, wt) {
			return true, true
		}
	}
	return false, unread == 0 && err == nil
}

// beat keeps the record of t alive until stop closes.
func (s *checkSlot) beat(t *gateTicket, stop <-chan struct{}) {
	tick := time.NewTicker(gateBeat)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			t.beat(time.Now())
		case <-stop:
			return
		}
	}
}

// begun shows the check as running in the queue. A gate inside a command that
// could not see so would wait for the slot of its own parent: it looks for this
// process instead.
func (s *checkSlot) begun() {
	if s.ticket == nil {
		return
	}
	s.ticket.update(func(e *gateEntry) { e.State, e.Started = gateRunning, time.Now() })
	if !s.ticket.saved() {
		s.marker = gateDirectMark + strconv.Itoa(os.Getpid())
	}
}

// environ is the environment of the commands: a `termote gate` inside one of
// them runs under this slot and waits for no other.
func (s *checkSlot) environ(env []string) []string { return withGateEntry(env, s.marker) }

// run runs one command line of the check as runSetupCommand does, the slot
// shared with what guards its processes. None runs beside what an earlier one
// left and nobody can end: the check has then failed.
func (s *checkSlot) run(ctx context.Context, dir string, env []string, line string, lg io.Writer) (int, error) {
	if s.kept {
		return 0, errors.New("a process of an earlier command cannot be ended")
	}
	var locks []*os.File
	if s.ticket != nil {
		locks = []*os.File{s.ticket.lock, s.ticket.slot}
	}
	code, kept, err := runGuardedCommand(ctx, s.exe, locks, dir, env, line, lg)
	s.kept = kept
	if err == nil { // else the command could not start
		s.began = true
	}
	return code, err
}

// ended writes the check's line of the history. A check whose commands never
// began has none.
func (s *checkSlot) ended() {
	if s.began {
		s.hist.ran()
	}
}

// checkHistory is the line of a check (gate_history.go): it waits for a slot
// only, and the machine's load is not looked at. It does not need the ticket,
// which is gone where slots cannot be used.
type checkHistory struct {
	c     *cli
	row   gateHistoryRow
	since time.Time
}

// start ends the wait.
func (h *checkHistory) start() {
	now := time.Now()
	h.row.SlotWaitMs, h.since = now.Sub(h.since).Milliseconds(), now
}

func (h *checkHistory) ran() {
	h.row.Outcome, h.row.RunMs = gateRan, new(time.Since(h.since).Milliseconds())
	h.write()
}

func (h *checkHistory) noRoom() {
	h.start()
	h.row.Outcome, h.row.Blocked = gateNotStarted, gateBlockedSlot
	h.write()
}

func (h *checkHistory) write() {
	if err := h.c.rememberGate(h.row); err != nil {
		log.Printf("job check: not in the gate's history: %v", err)
	}
}

// close frees the slot and leaves the queue, unless a guard keeps both.
func (s *checkSlot) close() {
	if s.ticket == nil {
		return
	}
	close(s.stop)
	if s.kept {
		s.ticket.leave()
	} else {
		s.ticket.close()
	}
	s.ticket, s.marker = nil, gateDirectMark+strconv.Itoa(os.Getpid())
}
