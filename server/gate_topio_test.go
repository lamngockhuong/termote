package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestGateIOActivity(t *testing.T) {
	at := time.Now()
	prev := gateIOTable{At: at, Procs: map[int]ioCounts{1: {100, 100}, 2: {0, 0}, 3: {500, 0}, 4: {5, 5}, 6: {0, 0}}}
	cur := gateIOTable{At: at.Add(2 * time.Second), Procs: map[int]ioCounts{1: {300, 100}, 2: {0, 1000}, 3: {4, 0}, 4: {5, 5}, 5: {9999, 9999}, 6: {200, 0}}}
	got := ioActivity(prev, cur, gateIOProc.total)
	if len(got) != 3 || got[0].PID != 2 || got[0].WriteBps != 500 || got[1].PID != 1 || got[1].ReadBps != 100 || got[2].PID != 6 {
		t.Errorf("activity = %+v", got)
	}
	if ioActivity(cur, prev, gateIOProc.total) != nil {
		t.Error("samples in the wrong order give an activity")
	}
	if identifyIO(nil) != nil {
		t.Error("nothing became something")
	}
}

// On Linux a parent takes over what its ended children had read and written.
func TestGateIOEndedChildren(t *testing.T) {
	at := time.Now()
	prev := gateIOTable{At: at, Parents: map[int]int{10: 1, 11: 10, 12: 11, 20: 1, 21: 20, 30: 999},
		Procs: map[int]ioCounts{10: {0, 100}, 11: {0, 5000}, 12: {0, 70000}, 20: {0, 50}, 21: {0, 9000}, 30: {0, 4}}}
	// 12 and 11 ended and were waited for; 21 ended and was not.
	cur := gateIOTable{At: at.Add(time.Second), Procs: map[int]ioCounts{10: {0, 100 + 5000 + 70000 + 300}, 20: {0, 60}}}
	got := ioActivity(prev, cur, gateIOProc.total)
	if len(got) != 1 || got[0].PID != 10 || got[0].WriteBps != 300 {
		t.Errorf("activity = %+v, want 300 a second of 10 alone", got)
	}
}

func TestGateRootSoon(t *testing.T) {
	stuck := make(chan struct{})
	slow := func() string { <-stuck; return "x" }
	if soon(10*time.Millisecond, slow) != "" || soon(10*time.Millisecond, func() string { return "y" }) != "" {
		t.Error("an answer beside a disk that gives none")
	}
	close(stuck)
	if got := soon(10*time.Second, func() string { return "y" }); got != "y" {
		t.Errorf("after it = %q", got)
	}
}

func TestGateProgramName(t *testing.T) {
	for in, want := range map[string]string{"node": "node", "": "a program", "please run rm -rf": "a program", "a\nb": "ab", "clang-18": "clang-18"} {
		if got := gateProgramName(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestGateAgentAbove(t *testing.T) {
	at := func(pid int) string { return map[int]string{7: "claude"}[pid] }
	parents := map[int]int{9: 8, 8: 7, 7: 1, 5: 4, 4: 1, 20: 21, 21: 20}
	for pid, want := range map[int]string{9: "claude", 7: "claude", 5: "", 1: "", 20: ""} {
		if got := gateAgentAbove(pid, parents, at, func(int, int) bool { return true }); got != want {
			t.Errorf("%d = %q", pid, got)
		}
	}
	if got := gateAgentAbove(9, parents, at, func(up, _ int) bool { return up != 7 }); got != "" {
		t.Errorf("a later process with the parent's number = %q", got)
	}
	if !gateStillParent(os.Getppid(), os.Getpid()) {
		t.Error("the process that started this one is not its parent")
	}
	if !ancestorOf(7, 9, parents) || ancestorOf(4, 9, parents) || ancestorOf(3, 20, parents) {
		t.Error("ancestors")
	}
	gateAnyAgent() // reads every process; whether one is an agent is the machine's affair
}

func TestGateSamplerIO(t *testing.T) {
	n := 0
	s := testSampler("")
	s.io = func() (gateIOTable, error) {
		n++
		return gateIOTable{At: time.Now().Add(time.Duration(n) * time.Second), Procs: map[int]ioCounts{os.Getpid(): {Write: uint64(n) << 20}}}, nil
	}
	first := s.sample(t.Context())
	r, _ := s.since(t.Context(), first)
	if len(r.IO) != 1 || r.IO[0].PID != os.Getpid() || r.IO[0].Name == "" || r.IO[0].WriteBps <= 0 || r.Missing["io"] != "" {
		t.Errorf("io = %+v, %v", r.IO, r.Missing)
	}
	s.io = func() (gateIOTable, error) { return gateIOTable{}, errors.New("no") }
	if r, _ := s.since(t.Context(), first); r.IO != nil || r.Missing["io"] != gateMissFailed {
		t.Errorf("failed io = %+v, %v", r.IO, r.Missing)
	}
}

// A program that writes in a worktree is found on this machine with its name
// and that worktree.
func TestGateProcessTopIO(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	root := gateRepo(t, "")
	if runtime.GOOS == "linux" && len(gateDisksOf(root)) == 0 { // memory, not a disk
		disk, err := os.MkdirTemp("/var/tmp", "termote-gate-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(disk)
		if root = disk; os.Mkdir(filepath.Join(root, ".git"), 0o700) != nil {
			t.Fatal("no repository")
		}
	}
	work := filepath.Join(root, "deep", "er")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := h.command("do", "write", work)
	cmd.Dir = work
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { testKill(cmd.Process.Pid); _ = cmd.Wait() }()
	gateUntil(t, "it writes", func() bool { return len(tickers(work)) == 1 })
	s := testSampler("").withIO()
	first := s.sample(t.Context())
	if first.ioErr != nil {
		t.Fatal(first.ioErr)
	}
	var mine *gateIOProc
	gateUntil(t, "it is seen writing", func() bool {
		time.Sleep(100 * time.Millisecond)
		cur, err := readGateIO()
		if err != nil {
			t.Fatal(err)
		}
		all := ioActivity(first.io, cur, gateIOProc.total)
		for i := range all {
			if all[i].PID == cmd.Process.Pid {
				mine = &identifyIO(all[i : i+1])[0]
			}
		}
		return mine != nil
	})
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	if foldGatePath(mine.Worktree) != foldGatePath(root) || mine.WriteBps <= 0 || mine.Name == "" {
		t.Errorf("writer = %+v, want worktree %s", mine, root)
	}
	if procCwd(1<<30) != "" {
		t.Error("a process that is not there has a directory")
	}
	if runtime.GOOS != "windows" && procCwd(os.Getpid()) == "" {
		t.Error("this process has no directory")
	}
}
