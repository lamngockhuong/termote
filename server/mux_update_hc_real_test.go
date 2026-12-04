//go:build !windows

package main

import (
	"context"
	"testing"
	"time"
)

// The run of hc update in its tab is followed across the core restart the
// update makes: the tab's shell keeps running, keeps its id and pid, and the
// run ends as exited with its code, not gone. Restarting the core while the
// line runs is what hc update does once it swapped the binary.
func TestHcRealTaskRunSurvivesCoreRestart(t *testing.T) {
	c := newHcRealCore(t)
	m := c.mux()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	g := newHcRealGroup(t, c, m)
	pane := g.Tabs[0].Panes[0].ID
	ta := &tasksAPI{runs: newTaskRuns(), input: newAgentInput()}
	task := resolvedTask{Kind: taskKindTermote, Name: taskNameMuxUpdate, Steps: [][]string{{"sleep", "5"}, {"sh", "-c", "exit 3"}}}
	nonce := newTaskNonce()
	pid, err := ta.typeTask(ctx, m, pane, task, nonce, false)
	if err != nil || pid <= 0 {
		t.Fatalf("typeTask = %d, %v", pid, err)
	}
	run := &taskRun{id: newTaskNonce(), key: taskRunKey("", taskKindTermote), clientKey: task.clientKey(),
		target: pane, nonce: nonce, shellPID: pid, started: time.Now(), state: taskStateRunning, typed: true}
	ta.runs.add(run)
	waitHc(t, "the line to run", func() bool {
		ta.check(ctx, m, run, true)
		ta.runs.mu.Lock()
		defer ta.runs.mu.Unlock()
		return run.sawBusy
	})

	c.server("restart")
	deadline := time.Now().Add(45 * time.Second)
	for {
		info := ta.check(ctx, m, run, true)
		if info.State != taskStateRunning {
			if info.State != taskStateExited || info.Code == nil || *info.Code != 3 {
				t.Fatalf("after the core restarted: state %s, code %v", info.State, info.Code)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the run was still running long after its line ended")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, p, _, err := m.IdleShell(ctx, pane); err != nil || p != pid {
		t.Errorf("the tab's shell after the restart: pid %d (was %d), %v", p, pid, err)
	}
}
