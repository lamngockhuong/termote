package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"strconv"
)

// runFlags are job add's and job set's flags that propose a job's run
// configuration (job_run.go): the agent Termote starts for it on its own once
// the user approved it in the PWA. job set starts from the run the job has.
type runFlags struct {
	kind, mode, branch, base, setup string
	check                           bool
	noRun                           bool
	// checkSet: --check was given, on or off
	checkSet bool
}

func (f *runFlags) register(fs *flag.FlagSet, set bool) {
	fs.StringVar(&f.kind, "kind", "", "")
	fs.StringVar(&f.mode, "mode", "", "")
	fs.StringVar(&f.branch, "worktree", "", "")
	fs.StringVar(&f.base, "base", "", "")
	fs.StringVar(&f.setup, "setup", "", "")
	fs.BoolFunc("check", "", func(v string) error {
		on, err := strconv.ParseBool(v)
		f.check, f.checkSet = on, err == nil
		return err
	})
	if set {
		fs.BoolVar(&f.noRun, "no-run", false, "")
	}
}

func (f *runFlags) given() bool {
	return f.kind != "" || f.mode != "" || f.branch != "" || f.base != "" || f.setup != "" || f.checkSet
}

// body is the request's run: nil when no flag names one, prev (the job's
// run, nil for none) under the flags given.
func (f *runFlags) body(prev *jobRun) (any, bool, error) {
	if f.noRun {
		if f.given() {
			return nil, false, usageError("--no-run goes without --kind, --mode, --worktree, --base, --setup and --check")
		}
		return nil, true, nil
	}
	if !f.given() {
		return nil, false, nil
	}
	run := map[string]any{}
	check := f.check
	kind, mode, setup, branch, base := f.kind, f.mode, f.setup, f.branch, f.base
	if prev != nil {
		kind = cmp.Or(kind, prev.Kind)
		if f.kind == "" || f.kind == prev.Kind {
			mode = cmp.Or(mode, prev.Mode)
		}
		setup = cmp.Or(setup, prev.Setup)
		if !f.checkSet {
			check = prev.Check
		}
		if prev.Worktree != nil && branch == "" {
			branch = prev.Worktree.Branch
			base = cmp.Or(base, prev.Worktree.Base)
		}
	}
	switch {
	case kind == "":
		return nil, false, usageError("--kind claude|codex|opencode names the agent Termote starts for the job")
	case base != "" && branch == "":
		return nil, false, usageError("--base needs --worktree <branch>")
	case check && branch == "":
		return nil, false, usageError("--check needs --worktree <branch>: the check runs in the job's own worktree")
	}
	run["kind"] = kind
	for k, v := range map[string]string{"mode": mode, "setup": setup, "branch": branch, "base": base} {
		if v != "" {
			run[k] = v
		}
	}
	if check {
		// Left out when off: a server from before it refuses the name.
		run["check"] = true
	}
	return run, false, nil
}

// printRun prints j's run for job show.
func printRun(w io.Writer, j jobView) {
	r := j.Run
	if r == nil {
		return
	}
	line := plainText(r.Kind) + ", mode " + plainText(cmp.Or(r.Mode, "default"))
	if r.Worktree != nil {
		line += ", worktree " + plainText(r.Worktree.Branch)
		if r.Worktree.Base != "" {
			line += " from " + plainText(r.Worktree.Base)
		}
		line += ", setup " + plainText(cmp.Or(r.Setup, runSetupFull))
	}
	if r.Check {
		line += ", checked once done"
	}
	state := "waits for the user's approval in the PWA"
	if v := j.RunView; v != nil {
		switch {
		case v.Unsupported:
			state = "this server cannot start it on its own"
		case v.Approved:
			state = "approved; Termote starts it while the automation is on and the machine has room, or now with start --job"
			if modeLoosens(r.Kind, r.Mode) {
				state += ", once"
			}
		case v.Used && r.ApprovedFrom != nil:
			state = "the approval of its schedule or trigger was good for one start of it, made already"
		case v.Used:
			state = "its approval was good for one start, made already; waits for the user's approval in the PWA"
		case r.Approval != nil:
			state = "changed since its approval; waits for the user's approval in the PWA"
		}
	}
	fmt.Fprintf(w, "Run: %s (%s)\n", line, state)
	if d := j.Dispatch; d != nil {
		switch {
		case d.Lease != nil:
			fmt.Fprintf(w, "  Termote is starting its agent (%s)\n", plainText(d.Lease.Step))
		case d.Failed && j.RunView != nil && j.RunView.Used:
			fmt.Fprintf(w, "  Termote stopped starting it (%s)\n", plainText(d.Error))
		case d.Failed:
			fmt.Fprintf(w, "  Termote stopped starting it after %d failures (%s); the user retries it in the PWA\n", d.Fails, plainText(d.Error))
		case d.Prompt:
			fmt.Fprintln(w, "  Its prompt is sent once its agent is at rest")
		}
	}
	if r.Check && j.Check != nil {
		fmt.Fprintf(w, "Check: %s\n", checkLine(*j.Check))
	}
}

// checkLine is how c goes, in a few words.
func checkLine(c jobCheck) string {
	switch c.State {
	case checkRunning:
		return "running at " + plainText(shortSHA(c.Head))
	case checkPassed:
		return "passed at " + plainText(shortSHA(c.Head))
	case checkFailed, checkStopped:
		return plainText(c.State) + " (" + plainText(c.Error) + ")"
	}
	if c.Error != "" {
		return fmt.Sprintf("did not pass (%s); %d of %d messages sent to the agent", plainText(c.Error), c.Rounds, checkRoundsMost)
	}
	return "waits for the agent to be done"
}

// autoJob: a job Termote starts on its own (a run) or started.
func autoJob(j jobView) bool {
	return j.Run != nil || j.StartedBy == startedByDispatcher
}
