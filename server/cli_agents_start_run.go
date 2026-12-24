package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// agents start --job of a job whose run the user approved: the server makes
// the start itself, as approved (job_run_start.go), and this command follows
// it in the job.

// agentsRunStartWait is how long the start may take: a worktree's setup, then
// the agent; agentsRunStartEvery is how often the job is read meanwhile.
var (
	agentsRunStartWait  = dispatchSetupMost + 5*time.Minute
	agentsRunStartEvery = 2 * time.Second
)

// startJob is the job to do start --job names, or why it cannot start.
func (c *cli) startJob(port int, id string) (*jobView, error) {
	list, err := c.jobsGet(port, true)
	if err != nil {
		return nil, err
	}
	j, ok := findJob(list, id)
	switch {
	case !ok:
		return nil, fmt.Errorf("no job %s; see: termote agents jobs", plainText(id))
	case j.State != "todo" || j.Agent != nil:
		return nil, fmt.Errorf("job %s is %s, not a job waiting for an agent (todo); see: termote agents job show %s", plainText(id), plainText(j.State), shellArg(id))
	case j.BlockedBy == blockDispatching:
		return nil, fmt.Errorf("Termote is starting job %s's agent now (job_dispatching); see when it has one: termote agents job show %s, then follow it with wait --job",
			plainText(id), shellArg(id))
	case j.chained() && c.machine.id != "":
		return nil, fmt.Errorf("job %s goes on from the jobs it waits on: only the Termote it is on starts it, once the user approved its run; nothing was started", plainText(id))
	case j.chained():
		// Not the plain rule: done is not enough, and in review may be. What
		// the ledger does not hold (a merge, work that changed since) only the
		// server tells, as it is asked.
		var waits []string
		for _, w := range j.AutoWaits {
			if !slices.Contains([]string{chainWaitMerge, chainWaitChanged, chainWaitUnread, chainWaitRepo}, w.Reason) {
				waits = append(waits, autoWaitText(w))
			}
		}
		if len(waits) > 0 {
			return nil, fmt.Errorf("job %s goes on from checked jobs and waits for %s (job_waits); nothing was started", plainText(id), strings.Join(waits, "; "))
		}
	case len(j.WaitsOn) > 0:
		return nil, fmt.Errorf("job %s waits on %s; start it when they are done, or drop them: termote agents job set %s --no-after %s",
			plainText(id), waitsText(list, j.WaitsOn, j.WaitsOnFailed), shellArg(id), shellArg(j.WaitsOn[0]))
	}
	if j.BlockedBy == blockOpenAsk || len(j.OpenAsks) > 0 {
		return nil, fmt.Errorf("job %s waits for the user to answer %s (job_open_ask); start it once they are answered or dismissed in the PWA",
			plainText(id), plainText(strings.Join(j.OpenAsks, " ")))
	}
	return &j, nil
}

// approvedStart reports whether j starts as its approved run says; an error
// when it may not start at all. A machine's job starts as one without a run:
// the approved mode is never used from another Termote.
func (c *cli) approvedStart(j jobView) (bool, error) {
	v := j.RunView
	if j.Run == nil || v == nil {
		return false, nil
	}
	bypass := modeBypasses(j.Run.Kind, j.Run.Mode)
	if c.machine.id != "" {
		if v.Approved || bypass {
			c.warnf("job %s starts without the run proposed for it: a run's mode is used only by the Termote it is on", plainText(j.ID))
		}
		return false, nil
	}
	id, mode := plainText(j.ID), plainText(runModeName(j.Run.Mode))
	if j.Run.ApprovedFrom != nil && (v.CLIStart == errRunUsed.code || v.CLIStart == errRunUnapproved.code) {
		// Approved with its template, never by itself.
		return false, fmt.Errorf("job %s cannot start again: its approval is its schedule's or trigger's, which changed, is off, or was good for one start in %s mode, made already (%s); the user looks at it in the PWA; nothing was started",
			id, mode, v.CLIStart)
	}
	switch v.CLIStart {
	case errRunApproved.code:
		return true, nil
	case errRunUsed.code:
		return false, fmt.Errorf("job %s waits for the user to approve it again in the PWA: its approval for %s mode was good for one start, made already (run_used); nothing was started", id, mode)
	case errRunUnapproved.code:
		why := ""
		if v.Blocked != "" {
			why = " (it cannot be approved as it is: " + plainText(v.Blocked) + ")"
		}
		return false, fmt.Errorf("job %s waits for the user to approve its run (%s, %s mode) in the PWA%s (run_unapproved); nothing was started", id, plainText(j.Run.Kind), mode, why)
	}
	if v.Approved || bypass {
		return false, fmt.Errorf("the running server is older than this command and cannot start job %s in the mode of its run; restart it (termote restart); nothing was started", id)
	}
	return false, nil
}

// startAsApproved asks the server to start j as approved and follows it until
// its agent runs. given holds what the command named, only compared there.
func (c *cli) startAsApproved(port int, s Snapshot, j jobView, given map[string]any, name string) error {
	given["digest"], given["startedBy"], given["name"] = j.RunView.Digest, c.selfKey(s), name
	r, err := c.agentsCall(port, http.MethodPost, "/api/mux/jobs/"+url.PathEscape(j.ID)+"/run/start", given, agentsReadTimeout)
	if err != nil {
		return err
	}
	if r.status != http.StatusAccepted {
		return fmt.Errorf("%w; nothing was started", agentsRefusal(r))
	}
	id, mode := plainText(j.ID), plainText(runModeName(j.Run.Mode))
	what := plainText(j.Run.Kind) + " in " + mode + " mode"
	c.infof("Starting %s for job %s, as the user approved it", what, id)
	step, fails := "", 0
	for until := time.Now().Add(agentsRunStartWait); time.Now().Before(until); time.Sleep(agentsRunStartEvery) {
		list, err := c.jobsGet(port, true)
		if err != nil {
			if fails++; fails >= agentsWaitFailures {
				return fmt.Errorf("%w; the start of job %s goes on: termote agents job show %s", err, id, shellArg(j.ID))
			}
			continue
		}
		fails = 0
		now, ok := findJob(list, j.ID)
		if !ok {
			return fmt.Errorf("job %s was removed while its agent was starting; see: termote agents list", id)
		}
		d := now.Dispatch
		switch {
		case now.Agent != nil:
			c.infof("Started %s in pane %s", what, plainText(now.Agent.PaneID))
			if d != nil && d.Prompt {
				c.infof("Termote sends it the prompt once it is at rest")
			}
			c.infof("Job %s: %s; wait for it: termote agents wait --job %s", id, plainText(now.Title), shellArg(j.ID))
			return nil
		case jobFinished(now.State):
			return fmt.Errorf("job %s was set to %s while its agent was starting; a tab or an agent of it may be left: termote agents list", id, plainText(now.State))
		case d == nil || d.Lease == nil:
			why := "unknown"
			if d != nil {
				why = cmp.Or(d.Error, why)
			}
			if why == errRunMismatch {
				why = "the job is no longer in the workspace asked for (" + why + ")"
			}
			again := "; try again once the cause is fixed"
			if d != nil && (d.Failed || d.Used) {
				again = "; the user looks at it in the PWA"
			}
			return fmt.Errorf("%s did not start for job %s: %s%s", what, id, plainText(why), again)
		case d.Lease.Step == leaseDialog && d.Lease.Pane != "":
			c.infof("%s runs in pane %s and waits on a dialog: termote agents answer %s; then Termote gives it job %s", what, plainText(d.Lease.Pane), shellArg(d.Lease.Pane), id)
			return &exitError{code: agentsExitDialog}
		case d.Lease.Step != step:
			step = d.Lease.Step
			c.infof("  %s", plainText(step))
		}
	}
	return errors.New("the start of job " + id + " is still under way; see: termote agents job show " + shellArg(j.ID))
}
