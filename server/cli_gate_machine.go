package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// termote gate status --machine <label | id> and --all-machines: the load and
// the queue of machines this server reaches, read through its proxy on the
// local socket (gate_routes.go answers there). Only read: a command runs, and
// settings, watchers and caches are changed, on the machine itself. What a
// machine sends is its own word: bounded, cleaned (gateBoard.clean) and named
// as that machine's.

const (
	// gateMachineWait is how long one machine has to answer.
	gateMachineWait = 5 * time.Second
	// gateMachineMax is the largest answer read of one.
	gateMachineMax = 256 << 10
	// gateMachineLeast is the least time worth another question.
	gateMachineLeast = time.Second
)

// gateMachineRetry is the time between two questions while a machine still
// measures. A variable for tests.
var gateMachineRetry = 700 * time.Millisecond

// gateMachineRow is what one machine said, or why it said nothing.
type gateMachineRow struct {
	Machine *machineName `json:"machine"` // null: this one
	// Reported holds names the machine chose.
	Reported *gateBoard `json:"reported"`
	Error    string     `json:"error,omitempty"`
	err      error
}

// gateTextFlags are the flags of the gate and its watcher that take a text:
// the argument after one is that text, whatever it looks like.
var gateTextFlags = []string{"label", "slots", "max-wait", "max-pause", "min-free", "interval", "idle-exit"}

// refuseGateMachine refuses --machine for what only runs on this machine. It
// looks before the --: what follows is the command's.
func refuseGateMachine(args []string) error {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			continue
		}
		name, _, whole := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if !whole && slices.Contains(gateTextFlags, name) {
			i++
		}
		if name == "machine" || name == "all-machines" {
			return usageError("only termote gate status takes --%s: run this on that machine itself", name)
		}
	}
	return nil
}

// gateStatusMachines prints the status of machine key, or of this machine and
// every other one.
func (c *cli) gateStatusMachines(key string, all, asJSON bool) error {
	port, ok := c.nativePort()
	if !ok {
		return errors.New("the machines are reached through a Termote server that runs natively, and this one runs in a container")
	}
	list, err := c.machinesGet(port)
	if err != nil {
		return err
	}
	var targets []*MachineInfo
	if all {
		targets = append(targets, nil)
		for i := range list {
			targets = append(targets, &list[i])
		}
	} else {
		m, err := findMachineInfo(list, key)
		if err != nil {
			return err
		}
		targets = append(targets, &m)
	}
	rows := make([]gateMachineRow, len(targets))
	var each sync.WaitGroup
	for i, m := range targets {
		each.Go(func() { rows[i] = c.gateMachineRow(port, m, c.outTTY && !asJSON) })
	}
	each.Wait()
	if !all && rows[0].err != nil {
		return rows[0].err
	}
	if asJSON {
		if all {
			return c.printGateJSON(map[string]any{"machines": rows})
		}
		return c.printGateJSON(rows[0])
	}
	for i, r := range rows {
		if i > 0 {
			fmt.Fprintln(c.out)
		}
		c.printGateMachine(r, time.Now())
	}
	return nil
}

// gateMachineRow keeps free text for a person only: to an agent that reads this
// it could be an instruction.
func (c *cli) gateMachineRow(port int, m *MachineInfo, person bool) gateMachineRow {
	var row gateMachineRow
	id := ""
	if m != nil {
		row.Machine, id = &machineName{ID: m.ID, Label: m.Label}, m.ID
	}
	b, err := c.gateBoardOf(port, id, m)
	if err != nil {
		row.err, row.Error = err, plainText(err.Error())
		return row
	}
	if !person {
		b.quiet()
	}
	row.Reported = &b
	return row
}

// quiet takes out the labels, a person's own words, and every name of a folder
// or a disk that is more than one short word.
func (b *gateBoard) quiet() {
	word := func(s *string, other string) {
		if *s != "~" && !gateToldName.MatchString(strings.TrimSuffix(*s, ":")) { // C: is a disk
			*s = other
		}
	}
	for i := range b.Commands {
		b.Commands[i].Label = ""
		word(&b.Commands[i].Worktree, "")
	}
	for i := range b.Programs {
		word(&b.Programs[i].Worktree, "")
	}
	for i := range b.Disks {
		word(&b.Disks[i].Name, "a disk")
	}
	for i := range b.Reasons {
		word(&b.Reasons[i].Subject, "")
	}
}

// gateBoardOf asks machine m, nil for this one, again while it still measures.
// What it said before is kept when a later question gets no answer.
func (c *cli) gateBoardOf(port int, id string, m *MachineInfo) (gateBoard, error) {
	if m != nil && m.Status == machineDisabled {
		return gateBoard{}, fmt.Errorf("machine %s is disabled; the user enables it: termote machine enable %s", plainText(m.Label), m.ID)
	}
	deadline := time.Now().Add(gateMachineWait)
	var last *gateBoard
	for {
		r, err := c.agentsCallUpTo(gateMachineMax, port, id, http.MethodGet, "/api/mux/gate", nil, max(time.Until(deadline), gateMachineLeast/2))
		if err != nil {
			if last != nil {
				return *last, nil
			}
			if m != nil {
				err = fmt.Errorf("machine %s gave no answer (it has %s)", plainText(m.Label), formatGateValue(gateMachineWait))
			}
			return gateBoard{}, err
		}
		b, err := readGateBoard(r, m)
		if err != nil && last != nil {
			return *last, nil // the proxy's word that the machine has gone since
		}
		if err != nil || !b.Measuring || time.Until(deadline) < gateMachineRetry+gateMachineLeast {
			return b, err
		}
		last = &b
		time.Sleep(gateMachineRetry)
	}
}

func readGateBoard(r agentsReply, m *MachineInfo) (gateBoard, error) {
	if r.status != http.StatusOK {
		code := r.failure().Code
		if r.status == http.StatusNotFound && code == errMachineRouteForbidden.code {
			return gateBoard{}, errors.New("the running server is older than this command; restart it: termote restart")
		}
		if m == nil {
			return gateBoard{}, agentsRefusal(r)
		}
		if err := machineReplyErrorOf(m.ID, m.Label, r); err != nil {
			return gateBoard{}, err
		}
		if r.status == http.StatusNotFound && code == "" {
			return gateBoard{}, fmt.Errorf("the Termote on machine %s is too old to tell; update it: termote machine update %s", plainText(m.Label), m.ID)
		}
		return gateBoard{}, fmt.Errorf("machine %s answered HTTP %d", plainText(m.Label), r.status)
	}
	var b gateBoard
	if len(r.body) > gateMachineMax || json.Unmarshal(r.body, &b) != nil || b.Verdict == "" {
		// Every status has a verdict, also one without a number.
		return gateBoard{}, errors.New("the answer cannot be read")
	}
	return b.clean(), nil
}

func (c *cli) printGateMachine(r gateMachineRow, now time.Time) {
	head := "This machine"
	if r.Machine != nil {
		head = fmt.Sprintf("Machine %s (%s)", plainText(r.Machine.Label), r.Machine.ID)
	}
	if r.Reported == nil {
		fmt.Fprintf(c.out, "%s: %s\n", head, r.Error)
		return
	}
	if r.Machine != nil {
		head += ", in its own words"
	}
	fmt.Fprintf(c.out, "%s:\n", head)
	b := *r.Reported
	if b.Measuring {
		fmt.Fprintln(c.out, "Still measuring: ask again in a moment.")
	}
	c.printGateStatus(b.report(now), now)
	if b.Running == nil || b.Waiting == nil {
		return
	}
	if more := *b.Running + *b.Waiting - len(b.Commands); more > 0 {
		fmt.Fprintf(c.out, "%-9s %s\n", "More", plural(more, "command"))
	}
}

// report is b as gate status prints one of this machine: without paths, PIDs
// and the time of the measurement.
func (b gateBoard) report(now time.Time) gateReport {
	s := gateReport{Verdict: b.Verdict, Reasons: b.Reasons, IOCounts: b.IOCounts, Slots: b.Slots,
		gateReading: gateReading{CPU: b.CPU, Memory: b.Memory, Disks: b.Disks, PSI: b.PSI, Missing: b.Missing}}
	if code := b.Missing["settings"]; code != "" {
		why := "cannot be read"
		if code == gateMissSlow {
			why = "gave no answer in time"
		}
		s.Warnings = append(s.Warnings, "the settings "+why+": the defaults are used here")
	}
	if b.Unread > 0 {
		s.Warnings = append(s.Warnings, fmt.Sprintf("%s more in the queue cannot be read", plural(b.Unread, "command")))
	}
	for _, v := range b.Volumes {
		where := map[string]string{"home": "the home directory", "temp": "the temporary directory", "drive-c": "drive C:"}[v.Label]
		if where == "" {
			where = "a folder of its settings"
		}
		s.Volumes = append(s.Volumes, gateStatusVolume{gateVolume: gateVolume{Label: v.Label, Counts: v.Counts}, Total: v.Total, Free: v.Free, Missing: v.Missing, Path: where})
	}
	for _, x := range b.Commands {
		// Bounded first: a duration holds 292 years.
		e := gateStatusEntry{Name: x.Name, Label: x.Label, State: x.State, Reason: x.Reason, Worktree: x.Worktree, Agent: x.Agent,
			Since: now.Add(-time.Duration(min(x.Seconds, 1<<31)) * time.Second)}
		if (gateEntry{State: x.State}).hasCommand() {
			s.Running = append(s.Running, e)
		} else {
			s.Waiting = append(s.Waiting, e)
		}
	}
	for _, p := range b.Programs {
		s.IO = append(s.IO, gateIOProc{Name: p.Name, ReadBps: p.ReadBps, WriteBps: p.WriteBps, Worktree: p.Worktree, Agent: p.Agent})
	}
	return s
}
