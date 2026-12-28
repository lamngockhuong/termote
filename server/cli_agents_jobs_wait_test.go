package main

import (
	"strings"
	"testing"
	"time"
)

// wait --job follows a job Termote is starting (its lease) until it has an
// agent; one without an agent and no start under way is refused at once,
// with why.
func TestJobEndsWithoutAgent(t *testing.T) {
	c := &cli{}
	starting := jobView{job: job{ID: "a1", State: "todo", Run: &jobRun{Kind: "claude"},
		Dispatch: &jobDispatch{Lease: &jobLease{At: time.Now(), Step: leaseAgent}}}}
	ends, rest, _, err := c.jobEnds(0, []jobView{starting}, []string{"a1"}, false)
	if err != nil || len(ends) != 0 || len(rest) != 1 {
		t.Errorf("starting: %v %v %v", ends, rest, err)
	}
	for _, c2 := range []struct {
		j    jobView
		want string
	}{
		{jobView{job: job{ID: "b1", State: "todo", Run: &jobRun{Kind: "claude"}, Dispatch: &jobDispatch{Failed: true, Error: "start"}}},
			"Termote could not start it: " + startFailureText("start") + "; the user retries it"},
		{jobView{job: job{ID: "h1", State: "todo", Run: &jobRun{Kind: "claude"}, Dispatch: &jobDispatch{Failed: true, Error: tabLeft, Cause: paneOtherFolder}}},
			startFailureText(tabLeft) + "; cause: " + startFailureText(paneOtherFolder) + "; the user retries it"},
		{jobView{job: job{ID: "c1", State: "todo", Run: &jobRun{Kind: "claude"}}}, "Automation is off"},
		{jobView{job: job{ID: "d1", State: "todo", Run: &jobRun{Kind: "claude"}}, BlockedBy: blockOpenAsk}, "it is blocked (open_ask)"},
		{jobView{job: job{ID: "f1", State: "todo", Run: &jobRun{Kind: "claude"}}, RunView: &runView{Blocked: "prompt_too_long"}}, "it cannot start as it is (prompt_too_long)"},
		{jobView{job: job{ID: "g1", State: "todo", Run: &jobRun{Kind: "claude"}}, RunView: &runView{Blocked: "run_no_folder", Waits: "run_no_folder"}},
			"not started it yet (" + startWaitText("run_no_folder") + ")"},
		{jobView{job: job{ID: "e1", State: "todo"}}, "give it one: termote agents start --job e1"},
	} {
		_, _, _, err := c.jobEnds(0, []jobView{c2.j}, []string{c2.j.ID}, false)
		if err == nil || !strings.Contains(err.Error(), c2.want) {
			t.Errorf("%s: %v", c2.j.ID, err)
		}
	}
	var out strings.Builder
	c.out = &out
	c.jobsStill([]jobView{{job: job{ID: "a1", Title: "T"}}}, []string{"a1"}, time.Second, jobWait{})
	if !strings.Contains(out.String(), "Job a1 (T): Termote is still starting its agent") {
		t.Errorf("still: %s", out.String())
	}
}
