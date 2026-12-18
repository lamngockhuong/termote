package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
)

// runFlags are job add's and job set's flags that propose a job's run
// configuration (job_run.go): the agent Termote starts for it on its own once
// the user approved it in the PWA. job set starts from the run the job has.
type runFlags struct {
	kind, mode, branch, base, setup string
	noRun                           bool
}

func (f *runFlags) register(fs *flag.FlagSet, set bool) {
	fs.StringVar(&f.kind, "kind", "", "")
	fs.StringVar(&f.mode, "mode", "", "")
	fs.StringVar(&f.branch, "worktree", "", "")
	fs.StringVar(&f.base, "base", "", "")
	fs.StringVar(&f.setup, "setup", "", "")
	if set {
		fs.BoolVar(&f.noRun, "no-run", false, "")
	}
}

func (f *runFlags) given() bool {
	return f.kind != "" || f.mode != "" || f.branch != "" || f.base != "" || f.setup != ""
}

// body is the request's run: nil when no flag names one, prev (the job's
// run, nil for none) under the flags given.
func (f *runFlags) body(prev *jobRun) (any, bool, error) {
	if f.noRun {
		if f.given() {
			return nil, false, usageError("--no-run goes without --kind, --mode, --worktree, --base and --setup")
		}
		return nil, true, nil
	}
	if !f.given() {
		return nil, false, nil
	}
	run := map[string]any{}
	kind, mode, setup, branch, base := f.kind, f.mode, f.setup, f.branch, f.base
	if prev != nil {
		kind = cmp.Or(kind, prev.Kind)
		if f.kind == "" || f.kind == prev.Kind {
			mode = cmp.Or(mode, prev.Mode)
		}
		setup = cmp.Or(setup, prev.Setup)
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
	}
	run["kind"] = kind
	for k, v := range map[string]string{"mode": mode, "setup": setup, "branch": branch, "base": base} {
		if v != "" {
			run[k] = v
		}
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
	state := "waits for the user's approval in the PWA"
	if v := j.RunView; v != nil {
		switch {
		case v.Unsupported:
			state = "this server cannot start it on its own"
		case v.Approved:
			state = "approved; Termote starts it while the automation is on and the machine has room"
		case r.Approval != nil:
			state = "changed since its approval; waits for the user's approval in the PWA"
		}
	}
	fmt.Fprintf(w, "Run: %s (%s)\n", line, state)
	if d := j.Dispatch; d != nil {
		switch {
		case d.Lease != nil:
			fmt.Fprintf(w, "  Termote is starting its agent (%s)\n", plainText(d.Lease.Step))
		case d.Failed:
			fmt.Fprintf(w, "  Termote stopped starting it after %d failures (%s); the user retries it in the PWA\n", d.Fails, plainText(d.Error))
		case d.Prompt:
			fmt.Fprintln(w, "  Its prompt is sent once its agent is at rest")
		}
	}
}

// autoJob: a job Termote starts on its own (a run) or started.
func autoJob(j jobView) bool {
	return j.Run != nil || j.StartedBy == startedByDispatcher
}
