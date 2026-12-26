package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// termote gate advise: what the commands of the last two weeks say of the
// number of slots (gate_advice.go). It changes nothing.

// readGateAdvice judges the user's own settings: neither a project's file nor
// a variable of the shell it runs in changes the answer, so the server gives
// the same one.
func (c *cli) readGateAdvice(ctx context.Context, looks *gateLooks, set gateResolved) (gateAdvice, error) {
	now := time.Now()
	rows, err := gateTry(ctx, looks, "the history of the gate", func() ([]gateHistoryRow, error) { return c.gateDir().history(now) })
	if err != nil {
		return gateAdvice{}, err
	}
	return adviseGate(rows, now, gateHardware(), set.cfg), nil
}

func (c *cli) cmdGateAdvise(args []string) error {
	fs := c.newFlagSet("gate advise")
	asJSON := fs.Bool("json", false, "print JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 {
		return usageError("%s", gateUsage)
	}
	set, err := gateTry(context.Background(), machineLooks, "the gate's own settings", func() (gateResolved, error) { return c.ownGate(), nil })
	if err != nil { // not from the defaults: they are not what the commands ran with
		return errors.New("your settings of the gate gave no answer in time: try again")
	}
	if set.userErr != nil {
		return fmt.Errorf("%s: %w", c.gateConfigFile(), set.userErr)
	}
	c.gateNotes(set)
	a, err := c.readGateAdvice(context.Background(), machineLooks, set)
	switch {
	case errors.Is(err, errStateLockTimeout), errors.Is(err, errGateSlow):
		return errors.New("the history of the gate gave no answer in time: try again")
	case err != nil:
		return fmt.Errorf("the history of the gate cannot be read: %w", err)
	}
	if w, _ := gateTry(context.Background(), machineLooks, "the server's state directory", func() (string, error) { return c.otherGateDir(), nil }); w != "" {
		c.gatef("%s.", plainText(w)) // on stderr: stdout is the answer's alone
	}
	if *asJSON {
		return c.printGateJSON(a)
	}
	c.printGateAdvice(a)
	return nil
}

func (c *cli) printGateAdvice(a gateAdvice) {
	b := a.Basis
	switch a.Action {
	case gateRaise:
		fmt.Fprintf(c.out, "Raise: try %d slots instead of %d. Commands wait for a slot while the machine has room for one more.\n", *a.Suggested, a.Slots)
	case gateLower:
		fmt.Fprintf(c.out, "Lower: try %s instead of %d. With every slot in use the machine is often short of memory, other programs included.\n", plural(*a.Suggested, "slot"), a.Slots)
	case gateKeep:
		fmt.Fprintf(c.out, "Keep %s: the numbers do not call for a change that would suit this machine.\n", plural(a.Slots, "slot"))
	case gateNotEnough:
		fmt.Fprintf(c.out, "Not enough yet to judge %s: it takes %d commands on %d days with the same number on the same machine.\n",
			plural(a.Slots, "slot"), gateAdviceCommands, gateAdviceDays)
	case gateNotMeasured:
		fmt.Fprintf(c.out, "Not measured, so %s cannot be judged: too little is known of how busy the machine was meanwhile.\n", plural(a.Slots, "slot"))
		fmt.Fprintln(c.out, "Readings need the Termote server or `termote gate watch` running, of this version and with this state directory. The checks of jobs, and commands that do not wait, have none.")
	}
	row := func(name, format string, args ...any) {
		fmt.Fprintf(c.out, "  %-9s %s\n", name, fmt.Sprintf(format, args...))
	}
	span := func(ms int64) string { return gateSeconds(time.Duration(ms) * time.Millisecond) }
	row("Commands", "%d on %s", b.Commands, plural(b.Days, "day"))
	if b.Waited > 0 {
		row("Waited", "%d (%.0f%%) for a slot, half of them up to %s, nine in ten up to %s", b.Waited, *b.WaitedPercent, span(*b.WaitMedianMs), span(*b.WaitP90Ms))
	}
	if b.WaitMeasured > 0 {
		row("Room", "%.0f%% of %d measured waits were on a machine that was not busy", *b.IdlePercent, b.WaitMeasured)
	}
	if b.FullMeasured > 0 {
		row("Memory", "short during %d of %s measured with every slot in use", b.MemoryShort, plural(b.FullMeasured, "command"))
	}
	if b.MemoryP90 != nil {
		row("Peak", "up to %.0f%% of memory in use, for nine in ten of the commands with a reading", *b.MemoryP90)
	}
	if why := gateWaitShares(b.WaitMs); why != "" {
		row("Waiting", "%s", why)
	}
	if a.Suggested != nil {
		fmt.Fprintf(c.out, "To change it: termote gate config set slots %d\n", *a.Suggested)
	}
}

// gateWaitShares says what the time spent waiting was for, the longest first.
func gateWaitShares(waits map[string]int64) string {
	sums, all := map[string]float64{}, 0.0
	for kind, ms := range waits {
		what := "for a slot"
		if kind != tallySlot {
			what = cmp.Or(gateWaitText(gateWaitLoad, kind), "for another reason")
		}
		sums[what] += float64(ms)
		all += float64(ms)
	}
	var out []string
	for what, ms := range sums {
		if percent := 100 * ms / all; percent >= 1 {
			out = append(out, fmt.Sprintf("%3.0f%% of the time %s", percent, what))
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return strings.Join(out, ", ")
}
