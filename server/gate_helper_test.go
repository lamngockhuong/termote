package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The gate's tests run the test binary itself as `termote` (helperGate), in a
// home and state directory of their own, and as the commands it starts
// (`do ...`). The machine it sees is made up: GATE_TEST_READING names a file
// with a gateReading, read at each measurement; without it nothing is busy.

const gateTestReading = "GATE_TEST_READING"

func helperGate() {
	args := os.Args[1:]
	if len(args) > 1 && args[0] == "do" {
		gateDo(args[1], args[2:])
		os.Exit(0)
	}
	gateSlotPoll = 20 * time.Millisecond
	if d, err := time.ParseDuration(os.Getenv("GATE_TEST_PAUSE")); err == nil {
		gatePauseEvery, gatePauseCheck = d, d
	}
	if d, err := time.ParseDuration(os.Getenv("GATE_TEST_KILL_WAIT")); err == nil {
		setupKillWait = d
	}
	if d, err := time.ParseDuration(os.Getenv("GATE_TEST_SLOW")); err == nil {
		gateRename = func(from, to string) error { time.Sleep(d); return renameEntry(from, to) }
	}
	if state := os.Getenv("GATE_TEST_UNSAVED"); state != "" {
		gateRename = failSaving(state)
	}
	testGuardHooks()
	newGateSampler = func() gateSampler { return testSampler(os.Getenv(gateTestReading)) }
	gatePowerShell = func() string { return "" } // no real notification
	if v := os.Getenv("GATE_TEST_VERSION"); v != "" {
		cliVersion = v
	}
	os.Exit(runCLI(args))
}

// failSaving is a disk that refuses the records in one state.
func failSaving(state string) func(from, to string) error {
	return func(from, to string) error {
		if b, _ := os.ReadFile(from); bytes.Contains(b, []byte(`"state":"`+state+`"`)) {
			return errors.New("refused")
		}
		return renameEntry(from, to)
	}
}

func testSampler(file string) gateSampler {
	read := func() (r gateReading) {
		if b, err := os.ReadFile(file); err == nil {
			_ = json.Unmarshal(b, &r)
		}
		return r
	}
	return gateSampler{
		system: func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
			s := systemStats{CPU: &cpuStats{}, Memory: &memStats{}}
			if r := read(); r.CPU != nil {
				s.CPU.Percent = *r.CPU
			}
			if r := read(); r.Memory != nil {
				s.Memory.Percent = *r.Memory
			}
			return s, cpuTimes{}, nil
		},
		disks:   func() (gateDiskTable, error) { return gateDiskTable{}, nil },
		psi:     func() (*gatePSI, error) { return read().PSI, nil },
		between: time.Millisecond,
	}
}

// gateDo is a command run through the gate.
func gateDo(what string, args []string) {
	self, _ := os.Executable()
	switch what {
	case "exit":
		n, _ := strconv.Atoi(args[0])
		os.Exit(n)
	case "args":
		for _, a := range args {
			fmt.Printf("%q\n", a)
		}
	case "cat":
		_, _ = io.Copy(os.Stdout, os.Stdin)
		fmt.Fprint(os.Stderr, "to stderr")
	case "hold": // <dir> <duration> <id>: writes how many of its kind run at most
		d, _ := time.ParseDuration(args[1])
		// Named by the caller, and written once: a PID may be a later command's too.
		mine := filepath.Join(args[0], "run-"+args[2])
		gateWriteNew(mine, nil)
		// The first one stays until a second runs beside it.
		pair, most := filepath.Join(args[0], "pair"), 0
		for began := time.Now(); ; time.Sleep(5 * time.Millisecond) {
			runs, _ := filepath.Glob(filepath.Join(args[0], "run-*"))
			if most = max(most, len(runs)); most > 1 {
				_ = os.WriteFile(pair, nil, 0o600)
			}
			_, err := os.Stat(pair)
			if past := time.Since(began); past > d && err == nil || past > 10*time.Second {
				break
			}
		}
		gateWriteNew(filepath.Join(args[0], "saw-"+args[2]), []byte(strconv.Itoa(most)))
		os.Remove(mine)
	case "tree": // <dir> <levels>: a process of each level, counting
		n, _ := strconv.Atoi(args[1])
		if n > 1 {
			c := exec.Command(self, "do", "tree", args[0], strconv.Itoa(n-1))
			_ = c.Start()
		}
		gateTick(filepath.Join(args[0], "tick-"+strconv.Itoa(os.Getpid())))
	case "shut": // <dir>: counts beside a child, which nobody may suspend
		if len(args) == 1 {
			c := exec.Command(self, "do", "shut", args[0], "child")
			_ = c.Start()
		} else if shutProcess() != nil {
			os.Exit(9)
		}
		gateTick(filepath.Join(args[0], "tick-"+strconv.Itoa(os.Getpid())))
	case "check": // <dir>: a server that runs a job's check in dir
		c, _ := newCLI()
		s, err := (&checkGate{c}).wait(context.Background(), args[0], nil, os.Stderr)
		if err != nil {
			os.Exit(1)
		}
		s.begun()
		tree := "'" + self + "' do tree '" + args[0] + "' 3"
		line := shellLines(tree, "& "+tree)
		if len(args) > 1 {
			line = args[1]
		}
		_, _ = s.run(context.Background(), args[0], s.environ(os.Environ()), line, os.Stderr)
	case "daemon": // <dir> [group|session]: leaves a counting process behind
		c := exec.Command(self, append([]string{"do", "stray", args[0]}, args[1:]...)...)
		if c.Start() == nil {
			// It has written before this one ends.
			file := filepath.Join(args[0], "tick-"+strconv.Itoa(c.Process.Pid))
			for began := time.Now(); !fileExists(file) && time.Since(began) < 30*time.Second; {
				time.Sleep(time.Millisecond)
			}
		}
	case "stray": // <dir> [group|session]: counts, outside the group it began in
		if len(args) > 1 {
			leaveGroup(args[1] == "session")
		}
		gateTick(filepath.Join(args[0], "tick-"+strconv.Itoa(os.Getpid())))
	case "signals": // <file>: writes each signal it gets; TERM ends it
		ch := make(chan os.Signal, 8)
		signal.Notify(ch, gateSignals()...)
		appendLine(args[0], "ready")
		for sig := range ch {
			appendLine(args[0], sig.String())
			if sig.String() == "terminated" {
				os.Exit(3)
			}
		}
	case "admit": // <gate dir> <file>: holds the queue's lock for good
		f, err := tryStateLock(filepath.Join(args[0], "admit.lock"))
		if err == nil {
			defer f.Close() // else a garbage collection closes it, and frees the lock
			appendLine(args[1], "held")
			time.Sleep(gateTestMost) // select {} may end as a deadlock, which frees the lock too
		}
	case "deaf": // <gate dir> <version>: a watcher that never answers
		w := newGateWatch(gateDir(args[0]), watchStandalone, args[1], testSampler(""))
		// The test looks at the lock while this starts, and a look holds it
		// for a moment: one try could meet it.
		err := w.take(time.Now())
		for end := time.Now().Add(10 * time.Second); err != nil && time.Now().Before(end); err = w.take(time.Now()) {
			time.Sleep(time.Millisecond)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "deaf:", err)
			os.Exit(1)
		}
		defer w.release() // keeps the lock's file from a garbage collection
		time.Sleep(gateTestMost)
	case "write": // <dir>: writes to the disk without end
		for i := 0; ; i++ {
			if f, err := os.Create(filepath.Join(args[0], "data")); err == nil {
				_, _ = f.Write(make([]byte, 4<<20))
				_ = f.Sync()
				f.Close()
			}
			_ = os.WriteFile(filepath.Join(args[0], "tick-"+strconv.Itoa(os.Getpid())), []byte(strconv.Itoa(i)), 0o600)
			time.Sleep(10 * time.Millisecond)
		}
	case "priority":
		fmt.Print(testPriority())
	case "line": // reads one line of the terminal
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Printf("got %s\n", strings.TrimSpace(line))
	}
}

// gateWriteNew writes a file that must not be there yet; a command that cannot
// ends with a status of its own, not as if it had run well.
func gateWriteNew(file string, b []byte) {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(b)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hold:", err)
		os.Exit(9)
	}
}

func gateTick(file string) {
	for i := 1; ; i++ {
		_ = os.WriteFile(file, []byte(strconv.Itoa(i)), 0o600)
		time.Sleep(10 * time.Millisecond)
	}
}

func appendLine(file, line string) {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintln(f, line)
		f.Close()
	}
}

// gateHome is a home of a test's own, for processes and for a cli in this one.
type gateHome struct {
	t    *testing.T
	dir  string
	vars []string
	exe  string
}

func newGateHome(t *testing.T) *gateHome {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &gateHome{t: t, dir: t.TempDir(), exe: exe}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CODEX_CI", "OPENCODE":
			continue
		}
		if !isTermoteEnv(kv) {
			h.vars = append(h.vars, kv)
		}
	}
	h.vars = append(h.vars, helperEnv+"=gate", "HOME="+h.dir, "USERPROFILE="+h.dir,
		"XDG_STATE_HOME="+filepath.Join(h.dir, "state"), "XDG_CONFIG_HOME="+filepath.Join(h.dir, "config"),
		"LOCALAPPDATA="+filepath.Join(h.dir, "state"), "APPDATA="+filepath.Join(h.dir, "config"))
	return h
}

// cli is a cli of this home in this process.
func (h *gateHome) cli() (*cli, *strings.Builder, *strings.Builder) {
	var out, errOut strings.Builder
	c := &cli{out: &out, errOut: &errOut, home: h.dir, exe: h.exe, goos: "linux", getenv: func(k string) string {
		return gateVar(h.vars, k)
	}}
	if os.PathSeparator == '\\' {
		c.goos = "windows"
	}
	return c, &out, &errOut
}

func gateVar(vars []string, key string) string {
	for i := len(vars) - 1; i >= 0; i-- {
		if k, v, _ := strings.Cut(vars[i], "="); k == key {
			return v
		}
	}
	return ""
}

func (h *gateHome) gates() gateDir {
	c, _, _ := h.cli()
	return c.gateDir()
}

// gateTestMost ends a process that hangs, so its test fails on its own and not
// the whole run at go test's timeout.
const gateTestMost = 3 * time.Minute

// command is `termote <args>` in a directory outside any repository.
func (h *gateHome) command(args ...string) *exec.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), gateTestMost)
	h.t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, h.exe, args...)
	cmd.Env = append([]string(nil), h.vars...)
	cmd.Dir = h.dir
	return cmd
}

// gate is `termote gate <flags> -- <this binary> do <what>`.
func (h *gateHome) gate(flags []string, what ...string) *exec.Cmd {
	args := append([]string{"gate"}, flags...)
	return h.command(append(append(args, "--", h.exe, "do"), what...)...)
}

func (h *gateHome) config(settings string) {
	h.t.Helper()
	c, _, _ := h.cli()
	if err := os.MkdirAll(c.configDir(), 0o700); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(c.gateConfigFile(), []byte(settings), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// reading makes the machine of the next commands look as r says; the file can
// be written again while they run.
func (h *gateHome) reading(r gateReading) string {
	h.t.Helper()
	file := filepath.Join(h.dir, "reading.json")
	b, _ := json.Marshal(r)
	if err := os.WriteFile(file+".new", b, 0o600); err != nil {
		h.t.Fatal(err)
	}
	// On Windows a gate that reads it just then is in the way for a moment.
	if err := renameEntry(file+".new", file); err != nil {
		h.t.Fatal(err)
	}
	if gateVar(h.vars, gateTestReading) == "" {
		h.vars = append(h.vars, gateTestReading+"="+file)
	}
	return file
}

// slotsFree reports whether no process holds a slot.
func (h *gateHome) slotsFree() bool {
	for n := range gateMaxSlots {
		if stateLockHeld(h.gates().slotLock(n)) {
			return false
		}
	}
	return true
}

func gateExitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

func gateUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}

// tickers lists the PIDs of the counting processes under dir.
func tickers(dir string) []int {
	files, _ := filepath.Glob(filepath.Join(dir, "tick-*"))
	var out []int
	for _, f := range files {
		if n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(f), "tick-")); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// gateGone waits until the processes are gone: one still counting would write
// to the test's directory while that is removed.
func gateGone(t *testing.T, pids []int) {
	t.Helper()
	gateUntil(t, "every process is gone", func() bool { return !anyAlive(pids) })
}

func anyAlive(pids []int) bool {
	for _, p := range pids {
		if testAlive(p) {
			return true
		}
	}
	return false
}
