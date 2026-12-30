//go:build !windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// gateGuardHoldsSlot: the guard keeps the slot until every process has ended.
const gateGuardHoldsSlot = true

func testPauseTree(t *testing.T, pids []int) {
	t.Helper()
	for _, p := range pids {
		if err := syscall.Kill(p, syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
	}
}

func fileLines(file string) []string {
	b, _ := os.ReadFile(file)
	return strings.Fields(strings.ReplaceAll(string(b), "\n", " "))
}

// drainTerminal reads what a terminal shows until the test ends. macOS holds
// the exit of a session's first process until that is read, an echoed Ctrl-C
// too.
func drainTerminal(t *testing.T, ptmx *os.File) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, ptmx)
	}()
	t.Cleanup(func() {
		ptmx.Close()
		<-done
	})
}

// startSignals runs the command that writes down its signals.
func startSignals(t *testing.T, h *gateHome, start func(*exec.Cmd) error, flags ...string) (*exec.Cmd, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "signals")
	cmd := h.gate(flags, "signals", file)
	if err := start(cmd); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the command runs", func() bool { return len(fileLines(file)) == 1 })
	return cmd, file
}

// A signal sent to the gate alone reaches the command, once.
func TestGateProcessForwardsSignals(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	cmd, file := startSignals(t, h, func(c *exec.Cmd) error {
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		return c.Start()
	})
	for i, s := range []syscall.Signal{syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT} {
		_ = cmd.Process.Signal(s)
		gateUntil(t, s.String()+" arrives", func() bool { return len(fileLines(file)) == i+2 })
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	if code := gateExitCode(cmd.Wait()); code != 3 {
		t.Errorf("status = %d, want the command's 3", code)
	}
	if got := strings.Join(fileLines(file), " "); got != "ready interrupt hangup quit terminated" {
		t.Errorf("signals = %q", got)
	}
}

func TestGateProcessKilledCommand(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	if code := gateExitCode(h.command("gate", "--", "/bin/sh", "-c", "kill -SEGV $$").Run()); code != 128+11 {
		t.Errorf("status of a command ended by a signal = %d", code)
	}
}

func TestGateProcessInterruptedWaiting(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.reading(gateReading{Memory: ptr(99.0)})
	for sig, want := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		work := t.TempDir()
		cmd := h.gate(nil, "tree", work, "1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		gateUntil(t, "it waits", func() bool {
			e := h.gates().entries(time.Now())
			return len(e) == 1 && e[0].State == gateWaitLoad && e[0].Reason == loadMemory
		})
		_ = cmd.Process.Signal(sig)
		if code := gateExitCode(cmd.Wait()); code != want || len(tickers(work)) != 0 {
			t.Errorf("%v while waiting = %d with %d commands run, want %d and none", sig, code, len(tickers(work)), want)
		}
	}
}

// Ctrl-C at the terminal reaches the command once, whatever its input is.
func TestGateProcessTerminal(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"terminal", "file", "pipe", "paused"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			var tty *os.File
			var flags []string
			if input == "paused" {
				h.reading(gateReading{})
				h.vars = append(h.vars, "GATE_TEST_PAUSE=20ms")
				flags = []string{"--pause-on-hold"}
			}
			cmd, file := startSignals(t, h, func(c *exec.Cmd) (err error) {
				ptmx, slave, err := pty.Open()
				if err != nil {
					return err
				}
				defer slave.Close()
				drainTerminal(t, ptmx)
				tty = ptmx
				c.Stdin, c.Stdout, c.Stderr = slave, slave, slave
				c.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
				if input == "pipe" {
					r, w, err := os.Pipe()
					if err != nil {
						return err
					}
					defer r.Close()
					t.Cleanup(func() { w.Close() })
					c.Stdin = r
				}
				if input == "file" {
					null, err := os.Open(os.DevNull)
					if err != nil {
						return err
					}
					defer null.Close()
					c.Stdin = null
				}
				return c.Start()
			}, flags...)
			if input == "paused" {
				h.reading(gateReading{Memory: ptr(99.0)})
				gateUntil(t, "it is paused", func() bool {
					e := h.gates().entries(time.Now())
					return len(e) == 1 && e[0].State == gatePaused
				})
			}
			if _, err := tty.Write([]byte{3}); err != nil {
				t.Fatal(err)
			}
			gateUntil(t, "Ctrl-C arrives", func() bool { return len(fileLines(file)) > 1 })
			time.Sleep(200 * time.Millisecond)
			if got := strings.Join(fileLines(file), " "); got != "ready interrupt" {
				t.Errorf("signals = %q, want one interrupt", got)
			}
			_ = cmd.Process.Signal(syscall.SIGTERM)
			if code := gateExitCode(cmd.Wait()); code != 3 {
				t.Errorf("status = %d", code)
			}
		})
	}
}

// startOnTerminal starts cmd in the foreground of a terminal of its own.
func startOnTerminal(t *testing.T, cmd *exec.Cmd) *os.File {
	t.Helper()
	ptmx, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	drainTerminal(t, ptmx)
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return ptmx
}

func heldStart(h *gateHome, when string) (file string) {
	file = filepath.Join(h.dir, "start")
	h.vars = append(h.vars, "GATE_TEST_START="+when+" "+file)
	return file
}

// The command runs and the gate was not told yet: Ctrl-C at the terminal still
// reaches the command once, and a signal to the gate after it is not lost.
func TestGateProcessSignalsWhileStarting(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	start, file := heldStart(h, "unstarted"), filepath.Join(h.dir, "signals")
	cmd := h.gate(nil, "signals", file)
	tty := startOnTerminal(t, cmd)
	gateUntil(t, "the command runs", func() bool { return len(fileLines(file)) == 1 && len(fileLines(start)) == 1 })
	if _, err := tty.Write([]byte{3}); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "Ctrl-C arrives", func() bool { return len(fileLines(file)) > 1 && len(fileLines(start+".took")) == 1 })
	_ = cmd.Process.Signal(syscall.SIGTERM)
	gateUntil(t, "the gate has SIGTERM", func() bool { return len(fileLines(start+".took")) == 2 })
	appendLine(start+".go", "go")
	ended := make(chan int, 1)
	go func() { ended <- gateExitCode(cmd.Wait()) }()
	select {
	case code := <-ended:
		if code != 3 {
			t.Errorf("status = %d, want the command's 3", code)
		}
	case <-time.After(20 * time.Second):
		t.Error("the command goes on: SIGTERM is lost")
	}
	if got := strings.Join(fileLines(file), " "); got != "ready interrupt terminated" {
		t.Errorf("signals = %q", got)
	}
}

// A signal the gate took before the command's process was made is passed on:
// that process never got it.
func TestGateProcessSignalBeforeCommand(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{"Ctrl-C": 130, "SIGTERM": 143} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			start := heldStart(h, "unmade")
			cmd := h.command("gate", "--", "/bin/sleep", "60")
			tty := startOnTerminal(t, cmd)
			gateUntil(t, "the guard is about to make it", func() bool { return len(fileLines(start)) == 1 })
			if name == "Ctrl-C" {
				_, _ = tty.Write([]byte{3})
			} else {
				_ = cmd.Process.Signal(syscall.SIGTERM)
			}
			gateUntil(t, "the gate has it", func() bool { return len(fileLines(start+".took")) == 1 })
			appendLine(start+".go", "go")
			began := time.Now()
			if code := gateExitCode(cmd.Wait()); code != want || time.Since(began) > 50*time.Second {
				t.Errorf("status = %d after %v, want %d", code, time.Since(began), want)
			}
		})
	}
}

// While the gate does not know the command's process, the command does not run:
// a gate that dies then leaves nothing of it, and one that goes on runs it.
func TestGateProcessNotReleased(t *testing.T) {
	t.Parallel()
	for name, sig := range map[string]syscall.Signal{"killed": syscall.SIGKILL, "goes on": syscall.SIGCONT} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			start, work := heldStart(h, "untold"), t.TempDir()
			cmd := h.gate(nil, "tree", work, "1")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			gateUntil(t, "the gate is stopped", func() bool { return len(fileLines(start)) == 1 })
			pid, _ := strconv.Atoi(fileLines(start)[0])
			time.Sleep(500 * time.Millisecond) // more than a command takes to begin
			if ran := tickers(work); len(ran) > 0 {
				t.Errorf("%v runs, and its gate does not know it", ran)
			}
			if h.slotsFree() {
				t.Error("no slot is taken")
			}
			_ = cmd.Process.Signal(sig)
			if sig == syscall.SIGCONT {
				gateUntil(t, "the command runs", func() bool { return len(tickers(work)) == 1 })
				testKill(pid)
			}
			if code := gateExitCode(cmd.Wait()); sig == syscall.SIGCONT && code != 137 {
				t.Errorf("status = %d", code)
			}
			gateUntil(t, "nothing of it is left", func() bool { return !testAlive(pid) && h.slotsFree() })
			if ran := tickers(work); sig == syscall.SIGKILL && len(ran) > 0 {
				t.Errorf("%v ran without a gate", ran)
			}
		})
	}
}

// The command gets none of the files the gate and the guard share. The caller's
// own do reach it, and a CI runner leaves some open: a shell lists what it has
// and then becomes the gate.
func TestGateProcessHidesItsFiles(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	before := filepath.Join(h.dir, "before")
	cmd := h.command()
	cmd.Path, cmd.Args = "/bin/sh", []string{"sh", "-c", `ls /dev/fd > "$1"; exec "$2" gate -- /bin/sh -c "ls /dev/fd"`, "sh", before, h.exe}
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("%q, %v", out, err)
	}
	callers := fileLines(before)
	for _, s := range strings.Fields(string(out)) {
		if n, err := strconv.Atoi(s); err != nil || n >= guardFirstFile && !slices.Contains(callers, s) {
			t.Errorf("the command has file %s of %q, its caller %q", s, out, callers)
		}
	}
}

func TestGateProcessReadsTerminal(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	cmd := h.gate(nil, "line")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	if _, err := ptmx.WriteString("typed\n"); err != nil {
		t.Fatal(err)
	}
	var seen strings.Builder
	buf := make([]byte, 256)
	for !strings.Contains(seen.String(), "got typed") {
		n, err := ptmx.Read(buf)
		seen.Write(buf[:n])
		if err != nil {
			t.Fatalf("%v after %q", err, seen.String())
		}
	}
	drainTerminal(t, ptmx)
	_ = cmd.Wait()
}

// A gate stopped at the head of the queue is passed over; it runs once it goes
// on.
func TestGateProcessStoppedWaiter(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.config(`{"slots": 1}`)
	work := t.TempDir()
	holder := h.gate(nil, "tree", work, "1")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the slot is taken", func() bool { return len(tickers(work)) == 1 })
	waiting := func(n int) func() bool {
		return func() bool {
			c := 0
			for _, e := range h.gates().entries(time.Now()) {
				if e.State == gateWaitSlot {
					c++
				}
			}
			return c == n
		}
	}
	first := h.gate(nil, "exit", "11")
	// A job of its own, as a shell with job control starts one.
	first.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the first waits", waiting(1))
	_ = first.Process.Signal(syscall.SIGTSTP)
	gateUntil(t, "the first is stopped", func() bool {
		for _, p := range gateProcs() {
			if p.pid == first.Process.Pid {
				return p.state == 'T'
			}
		}
		return false
	})
	second := h.gate(nil, "exit", "12")
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "the second waits too", waiting(2))
	testKill(tickers(work)[0])
	_ = holder.Wait()
	if code := gateExitCode(second.Wait()); code != 12 {
		t.Errorf("behind a stopped gate = %d, want 12", code)
	}
	_ = first.Process.Signal(syscall.SIGCONT)
	if code := gateExitCode(first.Wait()); code != 11 {
		t.Errorf("the stopped gate, going on = %d, want 11", code)
	}
}

// Ctrl-Z where no shell could continue the gate: like the command it goes on,
// and lets go of its slot.
func TestGateProcessStopWithoutShell(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	work := t.TempDir()
	cmd := h.gate(nil, "tree", work, "1")
	ptmx, err := pty.Start(cmd) // a session of its own
	if err != nil {
		t.Fatal(err)
	}
	drainTerminal(t, ptmx)
	gateUntil(t, "the command runs", func() bool { return len(tickers(work)) == 1 })
	if _, err := ptmx.Write([]byte{26}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	for _, p := range gateProcs() {
		if p.pid == cmd.Process.Pid && p.state == 'T' {
			t.Error("the gate is stopped for good")
			testKill(p.pid)
		}
	}
	testKill(tickers(work)[0])
	if code := gateExitCode(cmd.Wait()); code != 137 {
		t.Errorf("status = %d", code)
	}
	if !h.slotsFree() {
		t.Error("a slot is still taken")
	}
}

// Files the caller opened for the command reach it under their own numbers.
func TestGateProcessCallerFiles(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	cmd := h.command("gate", "--", "/bin/sh", "-c", "cat <&3; cat <&6")
	for _, text := range []string{"three ", "", "", "six"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		_, _ = w.WriteString(text)
		w.Close()
		cmd.ExtraFiles = append(cmd.ExtraFiles, r)
	}
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "three six" {
		t.Errorf("%q, %v", out, err)
	}
}

// The guard killed on its own: the gate ends the command it left.
func TestGateProcessGuardKilled(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	work := t.TempDir()
	cmd := h.gate(nil, "tree", work, "2")
	var errOut strings.Builder
	cmd.Stderr = &errOut
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "both levels run", func() bool { return len(tickers(work)) == 2 })
	pids := tickers(work)
	for _, p := range gateProcs() {
		if p.ppid == cmd.Process.Pid {
			testKill(p.pid)
		}
	}
	if code := gateExitCode(cmd.Wait()); code != 137 || !strings.Contains(errOut.String(), "was killed") {
		t.Errorf("status = %d, %q", code, errOut.String())
	}
	if anyAlive(pids) {
		t.Error("the command outlived its guard and its gate")
	}
}

// A state directory that cannot be written (an agent's sandbox): the command
// runs, with one warning, and a gate inside it does not wait.
func TestGateProcessReadOnlyState(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	h := newGateHome(t)
	state := filepath.Join(h.dir, "state")
	if err := os.Mkdir(state, 0o500); err != nil {
		t.Fatal(err)
	}
	h.reading(gateReading{})
	cmd := h.command("gate", "--", "/bin/sh", "-c", `printf '{"memory": 99}' > "$1"; exec "$2" gate --max-wait 1ms -- "$2" do exit 6`, "sh", filepath.Join(h.dir, "reading.json"), h.exe)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	if code := gateExitCode(cmd.Run()); code != 6 || strings.Count(errOut.String(), "not limited") != 1 {
		t.Errorf("status = %d, %q", code, errOut.String())
	}
}
