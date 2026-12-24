//go:build linux || darwin

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestGateGuardStart(t *testing.T) {
	noShebang := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(noShebang, []byte("echo no\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := newGateHome(t)
	var errOut bytes.Buffer
	for _, nested := range []bool{false, true} {
		cmd := h.command("gate", "--", noShebang)
		if nested {
			cmd.Env = append(cmd.Env, gateEnvEntry+"="+gateDirectMark+"1", gateEnvEntry+"="+gateDirectMark+strconv.Itoa(os.Getpid()))
		}
		cmd.Stderr = &errOut
		if code := gateExitCode(cmd.Run()); code != gateExitCannotRun {
			t.Errorf("a script without #!, nested %v = %d, %s", nested, code, errOut.String())
		}
	}
	if strings.Count(errOut.String(), "needs a #! line") != 2 {
		t.Errorf("said %q", errOut.String())
	}
	if !h.slotsFree() {
		t.Error("a command that did not start holds a slot")
	}

	truth, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := startGateChild(gateSpec{exe: truth, path: truth, argv: []string{"true"}, low: true}); err == nil || !strings.Contains(err.Error(), "ended early") {
		t.Errorf("a guard that ends at once = %v", err)
	}
	if _, err := startGateChild(gateSpec{exe: filepath.Join(t.TempDir(), "gone"), path: truth}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no guard = %v", err)
	}
}

func TestGateGuardUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"64,65", "low", "x", "p", "a"}, {"64,x", "low", "--", "p", "a"}, {"3,4", "low", "--", "p", "a"}, {"900", "low", "--", "p", "a"}} {
		if code := runGateGuard(args); code != 2 {
			t.Errorf("%q = %d", args, code)
		}
	}
	// The gate went before it said to run: nothing starts.
	var events bytes.Buffer
	if code := guardCommand(strings.NewReader(""), &events, false, "/no/such", nil); code != 1 || events.Len() != 0 {
		t.Errorf("without a gate = %d, %q", code, events.String())
	}
}

func TestGateGuardPauseAnswer(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	was := guardPauseWait
	guardPauseWait = 20 * time.Millisecond
	t.Cleanup(func() { guardPauseWait = was })
	g := &guardedChild{orders: w, paused: make(chan struct{}, 1), ended: make(chan gateExit, 1)}
	g.paused <- struct{}{} // late, for an earlier pause
	if err := g.pause(); err == nil {
		t.Error("a pause nobody answered was taken for one")
	}
	w.Close()
	g.orders = nil
	g.resume() // the guard is gone: nothing is written
	b := make([]byte, 100)
	n, _ := r.Read(b)
	if got := string(b[:n]); got != "pause\nresume\n" {
		t.Errorf("orders = %q", got)
	}
}

// A stopped process is stopped by somebody else: a pause leaves it so.
func TestGateGuardFreeze(t *testing.T) {
	var pids []int
	for range 2 {
		c := exec.Command("sleep", "60")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		pids = append(pids, c.Process.Pid)
		defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	}
	state := func(pid int) byte {
		for _, p := range gateProcs() {
			if p.pid == pid {
				return p.state
			}
		}
		return 0
	}
	_ = syscall.Kill(pids[0], syscall.SIGSTOP)
	gateUntil(t, "it is stopped", func() bool { return state(pids[0]) == 'T' })
	if got := freezeTree(pids[0], false); len(got) != 0 {
		t.Errorf("stopped twice: %+v", got)
	}
	got := freezeTree(pids[1], false)
	if len(got) != 1 || state(pids[1]) != 'T' {
		t.Fatalf("stopped = %+v", got)
	}
	reused := got[0]
	reused.start++
	continueProcs([]gateProc{reused}, 0)
	continueProcs(nil, 0)
	time.Sleep(20 * time.Millisecond)
	if state(pids[1]) != 'T' {
		t.Error("another process with the same PID was continued")
	}
	continueProcs(got, 0)
	gateUntil(t, "it goes on", func() bool { return state(pids[1]) != 'T' })
	if state(pids[0]) != 'T' {
		t.Error("somebody else's stopped process was continued")
	}
}

// A signal the terminal gave during a pause is given again only to the
// processes of its group, which are those that got it.
func TestGateContinueWithSignal(t *testing.T) {
	start := func(own bool) (*exec.Cmd, chan struct{}) {
		c := exec.Command("sleep", "60")
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: own}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { _ = c.Wait(); close(done) }()
		t.Cleanup(func() { _ = c.Process.Kill(); <-done })
		return c, done
	}
	same, sameDone := start(false)
	other, otherDone := start(true)
	stopped := append(freezeTree(same.Process.Pid, false), freezeTree(other.Process.Pid, false)...)
	if len(stopped) != 2 {
		t.Fatalf("stopped = %+v", stopped)
	}
	continueProcs(stopped, syscall.SIGINT)
	select {
	case <-sameDone:
	case <-time.After(10 * time.Second):
		t.Error("the process of the group did not get the signal")
	}
	select {
	case <-otherDone:
		t.Error("a process of another group got the signal")
	case <-time.After(100 * time.Millisecond):
	}
	if got := lostWhileStopped(syscall.SIGINT); (got == syscall.SIGINT) != (runtime.GOOS == "darwin") {
		t.Errorf("lost while stopped = %v", got)
	}
}

// A command killed while it is paused, as the kernel does when memory runs
// out, must not leave what it started stopped for good.
func TestGateGuardKilledWhilePaused(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	g, err := startGateChild(gateSpec{exe: self, path: self, argv: []string{self, "do", "tree", dir, "2"},
		vars: append(os.Environ(), "TEST_TERMOTE_HELPER=gate")})
	if err != nil {
		t.Fatal(err)
	}
	ticks := func() []string { list, _ := filepath.Glob(filepath.Join(dir, "tick-*")); return list }
	gateUntil(t, "both processes run", func() bool { return len(ticks()) == 2 })
	procs := gateProcs()
	of := func(name string) gateProc {
		pid, _ := strconv.Atoi(name[strings.LastIndex(name, "-")+1:])
		for _, p := range procs {
			if p.pid == pid {
				return p
			}
		}
		return gateProc{}
	}
	parent, child := of(ticks()[0]), of(ticks()[1])
	if parent.ppid == child.pid {
		parent, child = child, parent
	}
	if child.pid == 0 || child.ppid != parent.pid {
		t.Fatalf("processes = %+v, %+v", parent, child)
	}
	defer testKill(child.pid)
	if err := g.pause(); err != nil {
		t.Fatal(err)
	}
	testKill(parent.pid)
	if end := <-g.done(); end.code != gateExitSignalBase+int(syscall.SIGKILL) {
		t.Errorf("ended with %d", end.code)
	}
	gateUntil(t, "the process left goes on", func() bool {
		for _, p := range gateProcs() {
			if p.pid == child.pid {
				return p.state != 'T'
			}
		}
		return false
	})
}

// Who could continue a stopped gate: a parent in the same session, in a group
// of its own, as a shell with job control is.
func TestGateOrphanedGroup(t *testing.T) {
	at := map[int][2]int{0: {20, 5}, 20: {20, 5}, 21: {20, 5}, 9: {9, 5}, 8: {8, 1}}
	of := func(n int) func(int) (int, error) {
		return func(pid int) (int, error) {
			if v, ok := at[pid]; ok {
				return v[n], nil
			}
			return 0, syscall.ESRCH
		}
	}
	for name, x := range map[string]struct {
		procs []gateProc
		want  bool
	}{
		"nothing known":       {nil, true},
		"a shell above":       {[]gateProc{{pid: 20, ppid: 9}, {pid: 21, ppid: 20}}, false},
		"through make":        {[]gateProc{{pid: 21, ppid: 20}, {pid: 20, ppid: 9}}, false},
		"another session's":   {[]gateProc{{pid: 20, ppid: 8}, {pid: 21, ppid: 20}}, true},
		"the parent is gone":  {[]gateProc{{pid: 20, ppid: 7}}, true},
		"only a dead one had": {[]gateProc{{pid: 20, ppid: 9, state: 'Z'}, {pid: 21, ppid: 20}}, true},
		"others do not count": {[]gateProc{{pid: 9, ppid: 8}, {pid: 77, ppid: 9}}, true},
	} {
		if got := orphanedGroup(x.procs, of(0), of(1)); got != x.want {
			t.Errorf("%s = %v", name, got)
		}
	}
}

func TestGateGuardFiles(t *testing.T) {
	gone, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	here, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer here.Close()
	gone.Close()
	if _, err := startGateChild(gateSpec{exe: "x", path: "x", locks: []*os.File{here, gone}}); !errors.As(err, new(errGateGuard)) {
		t.Errorf("a closed lock = %v", err)
	}
}
