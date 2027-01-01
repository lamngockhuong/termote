package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Real gates, guards and commands, on every OS.

func TestGateProcessPassesThrough(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.config(`{"slots": "many", "nonsense": 1`)
	cmd := h.gate([]string{"--label", "mine"}, "args", "--label", "y", "-test.v", "", "a b", `q"q`, "--", "é")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	want := "\"--label\"\n\"y\"\n\"-test.v\"\n\"\"\n\"a b\"\n\"q\\\"q\"\n\"--\"\n\"é\"\n"
	if out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	if !strings.Contains(errOut.String(), "gate.json: not a JSON object") {
		t.Errorf("a damaged settings file was not told on stderr: %q", errOut.String())
	}

	cmd = h.gate(nil, "cat")
	cmd.Stdin = strings.NewReader("over stdin\n")
	out.Reset()
	errOut.Reset()
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil || out.String() != "over stdin\n" || !strings.HasSuffix(errOut.String(), "to stderr") {
		t.Errorf("cat = %v, %q, %q", err, out.String(), errOut.String())
	}
	if code := gateExitCode(h.gate(nil, "exit", "7").Run()); code != 7 {
		t.Errorf("exit status = %d, want 7", code)
	}
	if code := gateExitCode(h.command("gate", "--", "no-such-program-here").Run()); code != gateExitNotFound {
		t.Errorf("a missing program = %d", code)
	}
	if !h.slotsFree() || len(h.gates().entries(time.Now())) != 0 {
		t.Error("something is left of the commands that ended")
	}
}

// holds runs n commands at once, each through a gate of its own, and returns
// how many each of those that ran saw run. It tells a gate that failed from one
// that ended well although its command did not run, or not to its end.
func (h *gateHome) holds(n int, d string) (saw []int) {
	h.t.Helper()
	work := h.t.TempDir()
	cmds, errOut := make([]*exec.Cmd, n), make([]bytes.Buffer, n)
	for i := range cmds {
		cmds[i] = h.gate(nil, "hold", work, d, strconv.Itoa(i))
		cmds[i].Stderr = &errOut[i]
		if err := cmds[i].Start(); err != nil {
			h.t.Fatal(err)
		}
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			h.t.Errorf("command %d: %v: %s", i, err, errOut[i].String())
		}
	}
	for i, cmd := range cmds {
		b, err := os.ReadFile(filepath.Join(work, "saw-"+strconv.Itoa(i)))
		if err != nil {
			h.t.Errorf("command %d did not run to its end (begun: %v), its gate's status is %d: %s",
				i, fileExists(filepath.Join(work, "run-"+strconv.Itoa(i))), cmd.ProcessState.ExitCode(), errOut[i].String())
			continue
		}
		v, err := strconv.Atoi(string(b))
		if err != nil {
			h.t.Errorf("command %d wrote %q", i, b)
		}
		saw = append(saw, v)
	}
	return saw
}

// Many gates at once never run more commands than there are slots.
func TestGateProcessLimit(t *testing.T) {
	t.Parallel()
	many := 50
	if runtime.GOOS == "windows" {
		many = 15 // each start is slow there
	}
	for _, n := range []int{5, many} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			if n > 5 && testing.Short() {
				t.Skip("many processes")
			}
			saw := newGateHome(t).holds(n, "60ms")
			most := 0
			for _, v := range saw {
				most = max(most, v)
			}
			if len(saw) != n || most != 2 {
				t.Errorf("%d commands ran, at most %d at once; want %d, 2", len(saw), most, n)
			}
		})
	}
}

// A disk that takes its time for every record: still never more than two.
func TestGateProcessSlowDisk(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.vars = append(h.vars, "GATE_TEST_SLOW=100ms")
	saw := h.holds(5, "50ms")
	for _, v := range saw {
		if v != 1 && v != 2 {
			t.Errorf("%d commands at once", v)
		}
	}
	if len(saw) != 5 {
		t.Errorf("%d commands ran", len(saw))
	}
}

// A process killed while it holds the queue's lock keeps nobody waiting.
func TestGateProcessKilledHoldingQueue(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	c, _, _ := h.cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	said := filepath.Join(h.dir, "held")
	holder := h.command("do", "admit", string(d), said)
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the lock is held", func() bool { return fileExists(said) })
	next := h.gate(nil, "exit", "5")
	if err := next.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(d.entries(time.Now())); got != 0 {
		t.Errorf("%d records made without the lock", got)
	}
	testKill(holder.Process.Pid)
	_ = holder.Wait()
	if code := gateExitCode(next.Wait()); code != 5 {
		t.Errorf("status = %d", code)
	}
}

func TestGateProcessNested(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.config(`{"slots": 1}`)
	// The outer command starts on an idle machine; the inner gate finds it
	// overloaded and its only slot taken, and must not wait for either.
	inner := filepath.Join(h.dir, "inner")
	cmd := h.command("gate", "--", h.exe, "gate", "--max-wait", "1ms", "--", h.exe, "do", "tree", inner, "1")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	h.reading(gateReading{})
	cmd.Env = append([]string(nil), h.vars...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the inner command runs", func() bool { return len(tickers(inner)) == 1 })
	h.reading(gateReading{Memory: ptr(99.0)})
	entry := h.gates().entries(time.Now())
	if len(entry) != 1 || entry[0].State != gateRunning {
		t.Fatalf("records = %+v, want the outer one alone", entry)
	}
	again := h.command("gate", "--max-wait", "1ms", "--", h.exe, "do", "exit", "4")
	again.Env = append(again.Env, gateEnvEntry+"="+entry[0].ID)
	if code := gateExitCode(again.Run()); code != 4 {
		t.Errorf("nested on an overloaded machine = %d, want 4", code)
	}
	again = h.command("gate", "--", "no-such-program-here")
	again.Env = append(again.Env, gateEnvEntry+"="+entry[0].ID)
	if code := gateExitCode(again.Run()); code != gateExitNotFound {
		t.Errorf("nested, a missing program = %d", code)
	}
	// A mark of a command that is over counts for nothing.
	stale := h.command("gate", "--max-wait", "1ms", "--", h.exe, "do", "exit", "4")
	stale.Env = append(stale.Env, gateEnvEntry+"=0123456789abcdef")
	if code := gateExitCode(stale.Run()); code != gateExitNotRun {
		t.Errorf("a dead mark = %d, want %d", code, gateExitNotRun)
	}
	testKill(tickers(inner)[0])
	_ = cmd.Wait()
}

// Two commands that use every core run side by side, but a third machine load
// that is not theirs keeps a command waiting.
func TestGateProcessBusyCPU(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	work := t.TempDir()
	first := h.gate(nil, "tree", work, "1")
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the first command runs", func() bool { return len(tickers(work)) == 1 })
	h.reading(gateReading{CPU: ptr(100.0)})
	if code := gateExitCode(h.gate([]string{"--max-wait", "5s"}, "exit", "5").Run()); code != 5 {
		t.Errorf("beside a command that uses the CPU = %d, want 5", code)
	}
	h.reading(gateReading{CPU: ptr(100.0), PSI: &gatePSI{Memory: ptr(50.0)}})
	if code := gateExitCode(h.gate([]string{"--max-wait", "1ms"}, "exit", "5").Run()); code != gateExitNotRun {
		t.Errorf("short of memory = %d, want %d", code, gateExitNotRun)
	}
	testKill(tickers(work)[0])
	_ = first.Wait()
	h.reading(gateReading{CPU: ptr(100.0)})
	var errOut bytes.Buffer
	alone := h.gate([]string{"--max-wait", "1ms"}, "exit", "5")
	alone.Stderr = &errOut
	if code := gateExitCode(alone.Run()); code != gateExitNotRun || !strings.Contains(errOut.String(), "the CPU is 100% busy") {
		t.Errorf("a CPU busy with other work = %d, %q", code, errOut.String())
	}
}

// Killing the gate ends its whole command, and the slot is free only then.
func TestGateProcessKilled(t *testing.T) {
	t.Parallel()
	for _, paused := range []bool{false, true} {
		t.Run(fmt.Sprintf("paused=%v", paused), func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			work := t.TempDir()
			cmd := h.gate(nil, "tree", work, "3")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			gateUntil(t, "three levels run", func() bool { return len(tickers(work)) == 3 })
			pids := tickers(work)
			if h.slotsFree() {
				t.Fatal("a running command holds no slot")
			}
			if paused {
				testPauseTree(t, pids)
			}
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			gateUntil(t, "the slot is free", h.slotsFree)
			if gateGuardHoldsSlot && anyAlive(pids) {
				t.Error("the slot was free while a process of the command ran")
			}
			freed := time.Now()
			gateUntil(t, "every process is gone", func() bool { return !anyAlive(pids) })
			if !gateGuardHoldsSlot {
				t.Logf("a process outlived the slot by at most %v", time.Since(freed))
			}
			// The next gate clears the record away.
			if code := gateExitCode(h.gate(nil, "exit", "0").Run()); code != 0 {
				t.Errorf("the next command = %d", code)
			}
			if left, _ := filepath.Glob(filepath.Join(string(h.gates()), "entry-*")); len(left) != 0 {
				t.Errorf("records left: %v", left)
			}
		})
	}
}

// Killed at any moment of its start, a gate leaves no process and no slot.
func TestGateProcessKilledWhileStarting(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.config(`{"slots": 16}`)
	work := t.TempDir()
	// How long a start takes here, to spread the kills over it and past it.
	began := time.Now()
	probe := t.TempDir()
	first := h.gate(nil, "tree", probe, "2")
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "both levels run", func() bool { return len(tickers(probe)) == 2 })
	span := time.Since(began) * 3 / 2
	_ = first.Process.Kill()
	_ = first.Wait()
	const kills = 40
	var all sync.WaitGroup
	few := make(chan struct{}, 10)
	for i := range kills {
		all.Go(func() {
			few <- struct{}{}
			defer func() { <-few }()
			cmd := h.gate(nil, "tree", work, "2")
			if err := cmd.Start(); err != nil {
				t.Error(err)
				return
			}
			time.Sleep(span * time.Duration(i) / kills)
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			gateUntil(t, "nothing it started is left", func() bool { return !testHasChild(cmd.Process.Pid) })
		})
	}
	all.Wait()
	gateUntil(t, "every slot is free", h.slotsFree)
	gateUntil(t, "every process is gone", func() bool { return !anyAlive(tickers(work)) })
	time.Sleep(200 * time.Millisecond)
	if pids := tickers(work); anyAlive(pids) {
		t.Error("a command started after its gate was gone")
	} else {
		t.Logf("%d processes had started", len(pids))
	}
}

func TestGateProcessLeavesDaemon(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	work := t.TempDir()
	cmd := h.gate(nil, "daemon", work)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the daemon counts", func() bool { return len(tickers(work)) == 1 })
	pid := tickers(work)[0]
	defer func() { testKill(pid); gateGone(t, []int{pid}) }()
	if !h.slotsFree() {
		t.Error("a daemon left behind holds the slot")
	}
	time.Sleep(100 * time.Millisecond)
	if !testAlive(pid) {
		t.Error("a daemon left by a command that ended well was killed")
	}
}

// The outer gate cannot save that its command runs: the gate inside it still
// must not wait for the only slot, its parent's.
func TestGateProcessNestedUnsaved(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.config(`{"slots": 1}`)
	h.vars = append(h.vars, "GATE_TEST_UNSAVED="+gateRunning)
	var errOut bytes.Buffer
	cmd := h.command("gate", "--", h.exe, "gate", "--max-wait", "2s", "--", h.exe, "do", "exit", "6")
	cmd.Stderr = &errOut
	if code := gateExitCode(cmd.Run()); code != 6 {
		t.Errorf("status = %d, %s", code, errOut.String())
	}
}
