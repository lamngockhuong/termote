//go:build linux || darwin

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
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
	if _, err := startGateChild(t.Context(), gateSpec{exe: truth, path: truth, argv: []string{"true"}, low: true}); err == nil || !strings.Contains(err.Error(), "ended early") {
		t.Errorf("a guard that ends at once = %v", err)
	}
	if _, err := startGateChild(t.Context(), gateSpec{exe: filepath.Join(t.TempDir(), "gone"), path: truth}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no guard = %v", err)
	}
}

func TestGateGuardUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"64,65", "low", "x", "p", "a"}, {"64,x", "low", "--", "p", "a"}, {"3,4", "low", "--", "p", "a"}, {"900", "low", "--", "p", "a"}} {
		if code := runGateGuard(args); code != 2 {
			t.Errorf("%q = %d", args, code)
		}
	}
	for _, args := range [][]string{nil, {"64,65", "x", "p", "a"}, {"64", "--", "p", "a"}} {
		if code := runGateHeld(args); code != 2 {
			t.Errorf("held %q = %d", args, code)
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
	g := &guardedChild{orders: w, paused: make(chan bool, 1), ended: make(chan gateExit, 1)}
	g.paused <- true // late, for an earlier pause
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
	if got, whole := freezeTree(testProc(t, pids[0]), false); len(got) != 0 || !whole {
		t.Errorf("stopped twice: %+v", got)
	}
	got, whole := freezeTree(testProc(t, pids[1]), false)
	if len(got) != 1 || !whole || state(pids[1]) != 'T' {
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
	stopped, _ := freezeTree(testProc(t, same.Process.Pid), false)
	more, _ := freezeTree(testProc(t, other.Process.Pid), false)
	stopped = append(stopped, more...)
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
	g, err := startGateChild(t.Context(), gateSpec{exe: self, path: self, argv: []string{self, "do", "tree", dir, "2"},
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
	if _, err := startGateChild(t.Context(), gateSpec{exe: "x", path: "x", locks: []*os.File{here, gone}}); !errors.As(err, new(errGateGuard)) {
		t.Errorf("a closed lock = %v", err)
	}
}

func testProc(t *testing.T, pid int) gateProc {
	t.Helper()
	p, known := lookProc(pid)
	if !known || p.pid != pid || p.start == 0 {
		t.Fatalf("process %d = %+v, %v", pid, p, known)
	}
	return p
}

// testGuardHooks breaks the guard of a test's own gate. GATE_TEST_GUARD_DIES is
// "<when> <file>": when the guard is killed, with "stuck-" before it only stopped, and where the command's PID goes
// just before, followed by those the command has started, if it runs. While the file GATE_TEST_BLIND names is there, no process can be
// listed or looked up; with "partly" in it, one list still comes, without what
// the command started, and with "briefly" that ends after some lookups. Each
// lookup refused adds a line to the file's name with ".asked". With
// GATE_TEST_KERNEL the list has PID 0 too, as on macOS. The processes that count
// in the directory GATE_TEST_ROOTED are another user's to a signal. For
// GATE_TEST_START see startHooks.
func testGuardHooks() {
	if when, file, ok := strings.Cut(os.Getenv("GATE_TEST_START"), " "); ok {
		startHooks(when, file)
	}
	if dir := os.Getenv("GATE_TEST_ROOTED"); dir != "" {
		gateKill = func(pid int, sig syscall.Signal) error {
			if slices.Contains(tickers(dir), pid) {
				return syscall.EPERM
			}
			return syscall.Kill(pid, sig)
		}
	}
	if os.Getenv("GATE_TEST_KERNEL") != "" {
		gateProcs = func() []gateProc { return append(listProcs(), gateProc{state: 'R', start: 1}) }
	}
	if when, file, ok := strings.Cut(os.Getenv("GATE_TEST_GUARD_DIES"), " "); ok {
		when, stuck := strings.CutPrefix(when, "stuck-")
		sig := syscall.SIGKILL
		if stuck {
			sig = syscall.SIGSTOP
		}
		guardHold = func(low bool, path string, argv []string) (heldCommand, error) {
			if when == "unheld" {
				return heldCommand{}, holdWithoutFiles(path, argv)
			}
			h, err := holdCommand(low, path, argv)
			appendLine(file, strconv.Itoa(h.pid))
			if when == "untold" {
				dieNow(sig)
			}
			h.goOn = &dyingGuard{h.goOn, h.pid, when == "running", file, sig}
			return h, err
		}
	}
	if file := os.Getenv("GATE_TEST_BLIND"); file != "" {
		lists, refused := 0, 0
		blind := func() bool {
			b, err := os.ReadFile(file)
			return err == nil && (string(b) != "partly" || lists > 1) && (string(b) != "briefly" || refused < 5)
		}
		gateProcs = func() []gateProc {
			if !fileExists(file) {
				return listProcs()
			}
			lists++
			if blind() {
				return nil
			}
			return slices.DeleteFunc(listProcs(), func(p gateProc) bool { return p.pid != os.Getpid() && p.ppid != os.Getpid() })
		}
		gateProcNow = func(pid int) (gateProc, bool) {
			if blind() {
				refused++
				appendLine(file+".asked", strconv.Itoa(pid))
				return gateProc{}, false
			}
			return lookProc(pid)
		}
	}
}

// startHooks holds up the start of a command at one point, until there is a file
// with ".go" after file's name:
//
//	unmade     before the command's process is made
//	unstarted  the command runs, and the gate is not told
//	untold     before the gate knows the process; the gate is stopped instead,
//	           and nothing waits for the file
//
// file gets a line once that point is reached, and file with ".took" one for each signal the
// gate has taken.
func startHooks(when, file string) {
	guardStartWait = time.Minute // the test decides how long it takes
	if len(os.Args) < 3 || os.Args[2] != "guard" {
		took := make(chan os.Signal, 8)
		signal.Notify(took, gateSignals()...)
		go func() {
			for sig := range took {
				appendLine(file+".took", sig.String())
			}
		}()
		return
	}
	reached := func() {
		appendLine(file, "reached")
		for !fileExists(file + ".go") {
			time.Sleep(time.Millisecond)
		}
	}
	guardHold = func(low bool, path string, argv []string) (heldCommand, error) {
		if when == "unmade" {
			reached()
		}
		h, err := holdCommand(low, path, argv)
		if err != nil {
			return h, err
		}
		switch when {
		case "unstarted":
			failed, tell, err := os.Pipe()
			if err != nil {
				return h, err
			}
			told := h.failed
			h.failed = failed
			go func() {
				_, _ = io.Copy(tell, told)
				reached()
				tell.Close()
			}()
		case "untold":
			gate := os.Getppid()
			_ = syscall.Kill(gate, syscall.SIGSTOP)
			for p := (gateProc{}); p.state != 'T'; time.Sleep(time.Millisecond) {
				p, _ = lookProc(gate)
			}
			appendLine(file, strconv.Itoa(h.pid))
		}
		return h, nil
	}
}

func dieNow(sig syscall.Signal) {
	_ = syscall.Kill(os.Getpid(), sig)
	time.Sleep(time.Minute) // the signal comes first
}

// dyingGuard is the guard killed as it lets the command run, or once it does.
type dyingGuard struct {
	io.WriteCloser
	pid     int
	running bool
	file    string
	sig     syscall.Signal
}

func (d *dyingGuard) Write(b []byte) (int, error) {
	if d.running {
		_, _ = d.WriteCloser.Write(b)
		for began := false; !began; time.Sleep(time.Millisecond) {
			for _, p := range listProcs() {
				if p.ppid == d.pid {
					appendLine(d.file, strconv.Itoa(p.pid))
					began = true
				}
			}
		}
	}
	dieNow(d.sig)
	return 0, nil
}

// holdWithoutFiles tries with every number of open files that is too few.
func holdWithoutFiles(path string, argv []string) (err error) {
	free, _ := os.Open(os.DevNull)
	first := uint64(free.Fd())
	free.Close()
	var was syscall.Rlimit
	_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &was)
	defer syscall.Setrlimit(syscall.RLIMIT_NOFILE, &was)
	for n := first; n <= guardFirstFile; n++ {
		few := was
		few.Cur = n
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &few)
		if _, err = holdCommand(false, path, argv); err == nil {
			return syscall.EDOM // which the test does not expect
		}
	}
	return syscall.EMFILE
}

// The guard killed at any point of the start: the gate says the command did not
// run, so nothing of it may be left, and before the gate knows the command it
// does not even begin.
func TestGateProcessGuardKilledStarting(t *testing.T) {
	t.Parallel()
	for when, said := range map[string]string{"untold": "ended early", "told": "ended early", "running": "ended early", "unheld": "could not start its own process (too many open files"} {
		t.Run(when, func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			file, work := filepath.Join(h.dir, "pid"), t.TempDir()
			h.vars = append(h.vars, "GATE_TEST_GUARD_DIES="+when+" "+file)
			// A file, which a command left behind cannot keep the test waiting for.
			errOut, err := os.Create(filepath.Join(h.dir, "said"))
			if err != nil {
				t.Fatal(err)
			}
			defer errOut.Close()
			cmd := h.gate(nil, "tree", work, "2")
			cmd.Stderr = errOut
			code := gateExitCode(cmd.Run())
			if text, _ := os.ReadFile(errOut.Name()); code != gateExitCannotRun || !strings.Contains(string(text), said) {
				t.Errorf("status = %d, %q", code, text)
			}
			if !h.slotsFree() {
				t.Error("a slot is still taken")
			}
			pids := fileLines(file)
			if when == "unheld" {
				if len(pids) != 0 {
					t.Errorf("held = %q", pids)
				}
				return
			}
			if len(pids) == 0 {
				t.Fatal("nothing was held")
			}
			pid, _ := strconv.Atoi(pids[0])
			var started []int
			for _, s := range pids[1:] {
				n, _ := strconv.Atoi(s)
				started = append(started, n)
			}
			defer func() {
				for _, p := range append(started, pid) {
					if testAlive(p) {
						testKill(p)
					}
				}
			}()
			if when != "untold" && testAlive(pid) {
				t.Error("the command runs on without a slot")
			}
			gateUntil(t, "it is gone", func() bool { return !testAlive(pid) })
			// The command may be ended before it has written anything.
			ran := tickers(work)
			if (len(started) > 0) != (when == "running") || anyAlive(append(started, ran...)) || when != "running" && len(ran) > 0 {
				t.Errorf("processes of the command = %v, of them wrote %v", started, ran)
			}
		})
	}
}

// stuckGuard waits until the guard that wrote file has stopped, and returns the
// PIDs in it, the guard's last.
func stuckGuard(file string, stop <-chan struct{}) (pids []int) {
	for ; ; time.Sleep(5 * time.Millisecond) {
		select {
		case <-stop:
			return nil
		default:
		}
		pids = nil
		for _, s := range fileLines(file) {
			n, _ := strconv.Atoi(s)
			pids = append(pids, n)
		}
		if len(pids) == 0 {
			continue
		}
		guard := parentOf(pids[0])
		for _, p := range gateProcs() {
			if p.pid == guard && p.state == 'T' {
				return append(pids, guard)
			}
		}
	}
}

// The guard stopped at any point of the start, for good: a signal to the gate
// ends the start, and the slot is free only once nothing of it is left.
func TestGateProcessGuardStuckStarting(t *testing.T) {
	t.Parallel()
	for _, when := range []string{"untold", "told", "running"} {
		t.Run(when, func(t *testing.T) {
			t.Parallel()
			h := newGateHome(t)
			file, work := filepath.Join(h.dir, "pid"), t.TempDir()
			h.vars = append(h.vars, "GATE_TEST_GUARD_DIES=stuck-"+when+" "+file)
			errOut, err := os.Create(filepath.Join(h.dir, "said"))
			if err != nil {
				t.Fatal(err)
			}
			defer errOut.Close()
			cmd := h.gate(nil, "tree", work, "2")
			cmd.Stderr = errOut
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			late := make(chan struct{})
			defer time.AfterFunc(20*time.Second, func() { close(late) }).Stop()
			pids := stuckGuard(file, late)
			if pids == nil {
				_ = cmd.Process.Kill()
				t.Fatal("the guard did not stop")
			}
			if h.slotsFree() {
				t.Error("no slot is taken")
			}
			_ = cmd.Process.Signal(syscall.SIGTERM)
			for free := false; !free && !t.Failed(); time.Sleep(5 * time.Millisecond) {
				free = h.slotsFree() // first: both may change in between
				if free && anyAlive(append(pids, tickers(work)...)) {
					t.Error("the slot is free beside the command")
				}
				select {
				case <-late:
					t.Error("the slot stays taken")
				default:
				}
			}
			select {
			case err := <-ended:
				if text, _ := os.ReadFile(errOut.Name()); gateExitCode(err) != gateExitSignalBase+int(syscall.SIGTERM) || !strings.Contains(string(text), "Interrupted") {
					t.Errorf("status = %d, %q", gateExitCode(err), text)
				}
			case <-late:
				t.Error("the gate goes on")
				_ = cmd.Process.Kill()
			}
			if ran := tickers(work); when != "running" && len(ran) > 0 {
				t.Errorf("the command ran: %v", ran)
			}
			pids = append(pids, tickers(work)...)
			for _, p := range pids {
				testKill(p)
			}
			gateGone(t, pids)
		})
	}
}

// Nothing is signalled that is not known to be the same process.
func TestGateSignalSame(t *testing.T) {
	c := exec.Command("sleep", "60")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = c.Wait(); close(done) }()
	defer func() { _ = c.Process.Kill(); <-done }()
	p := testProc(t, c.Process.Pid)
	defer func() { gateProcNow = lookProc }()

	other, unknown := p, p
	other.start++
	unknown.start = 0
	for _, q := range []gateProc{other, unknown, {}} {
		if sent, known := q.signal(syscall.SIGKILL); sent || !known {
			t.Errorf("%+v = %v, %v", q, sent, known)
		}
		endTree(q)
	}
	gateProcNow = func(int) (gateProc, bool) { return gateProc{}, false }
	if sent, known := p.signal(syscall.SIGKILL); sent || known {
		t.Errorf("not looked up = %v, %v", sent, known)
	}
	if left := continueProcs([]gateProc{p}, 0); len(left) != 1 {
		t.Errorf("left to continue = %+v", left)
	}
	gateProcNow = lookProc
	select {
	case <-done:
		t.Fatal("it was ended")
	case <-time.After(50 * time.Millisecond):
	}
	if q, known := lookProc(1 << 30); !known || q.pid != 0 {
		t.Errorf("a PID nobody has = %+v, %v", q, known)
	}
	endTree(p)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("it was not ended")
	}
}

// What a pause may be said of: every process stopped, or told to stop and held
// by the kernel.
func TestGateFreezeWhole(t *testing.T) {
	c := exec.Command("sleep", "60")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	defer func() { gateProcs = listProcs }()
	root := testProc(t, c.Process.Pid)
	for state, want := range map[byte]bool{'T': true, 'D': true, 'R': false, 0: false} {
		gateProcs = func() []gateProc {
			if state == 0 {
				return nil
			}
			return []gateProc{{pid: root.pid, ppid: os.Getpid(), state: state, start: root.start}}
		}
		if _, whole := freezeTree(root, false); whole != want {
			t.Errorf("state %q = %v", state, whole)
		}
	}
	// One that was not told to stop is not.
	gone := gateProc{pid: 1 << 30, ppid: os.Getpid(), state: 'D', start: 1}
	gateProcs = func() []gateProc { return []gateProc{gone} }
	if got, whole := freezeTree(gone, false); whole || len(got) != 0 {
		t.Errorf("not told to stop = %+v, %v", got, whole)
	}
}

// A killed process whose parent ended first is another's child from then on, as
// macOS has it, and still counts until it is gone.
func TestGateEndTreeOrphan(t *testing.T) {
	defer func() { gateProcs, gateProcNow, gateKill = listProcs, lookProc, syscall.Kill }()
	parent := gateProc{pid: 1 << 30, ppid: os.Getpid(), state: 'R', start: 1}
	child := gateProc{pid: parent.pid + 1, ppid: parent.pid, state: 'R', start: 2}
	procs := []gateProc{{pid: os.Getpid(), state: 'R', start: 3}, parent, child}
	looks := 0 // since the parent ended
	gateProcs = func() []gateProc {
		if len(procs) == 2 {
			if looks++; looks > 5 {
				procs = procs[:1]
			}
		}
		return slices.Clone(procs)
	}
	gateProcNow = func(pid int) (gateProc, bool) {
		for _, p := range procs {
			if p.pid == pid {
				return p, true
			}
		}
		return gateProc{}, true
	}
	gateKill = func(pid int, sig syscall.Signal) error {
		for i := range procs {
			if procs[i].pid == pid && sig == syscall.SIGSTOP {
				procs[i].state = 'T'
			}
		}
		if pid == parent.pid && sig == syscall.SIGKILL {
			child.ppid = 1
			procs = []gateProc{procs[0], child}
		}
		return nil
	}
	endTree(gateProc{pid: os.Getpid()})
	if len(procs) != 1 {
		t.Errorf("it returned while %+v ran", procs[1:])
	}
}

// While the processes cannot be listed, a pause fails and a paused command is
// not forgotten.
func TestGateGuardBlind(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var asked func(n int)
	spec := func(work, file string) gateSpec {
		return gateSpec{exe: self, path: self, argv: []string{self, "do", "tree", work, "2"},
			vars: append(os.Environ(), helperEnv+"=gate", "GATE_TEST_BLIND="+file)}
	}
	start := func(t *testing.T, how string) (g gateChild, pids []int, blind func(string)) {
		work, file := t.TempDir(), filepath.Join(t.TempDir(), "blind")
		blind = func(how string) {
			if how == "" {
				os.Remove(file)
			} else if err := os.WriteFile(file, []byte(how), 0o600); err != nil {
				t.Fatal(err)
			}
			if how == "all" { // from here on
				os.Remove(file + ".asked")
			}
		}
		blind(how)
		g, err := startGateChild(t.Context(), spec(work, file))
		if err != nil {
			t.Fatal(err)
		}
		gateUntil(t, "both processes run", func() bool { return len(tickers(work)) == 2 })
		pids = tickers(work)
		t.Cleanup(func() {
			for _, p := range pids {
				testKill(p)
			}
		})
		asked = func(n int) {
			gateUntil(t, "the guard has asked in vain", func() bool { return len(fileLines(file+".asked")) >= n })
		}
		return g, pids, blind
	}
	t.Run("starting", func(t *testing.T) {
		g, pids, _ := start(t, "briefly")
		// The gate knows the command: without its guard it ends it.
		for _, p := range listProcs() {
			if p.pid == pids[0] && p.ppid != pids[1] || p.pid == pids[1] && p.ppid != pids[0] {
				testKill(p.ppid)
			}
		}
		if end := <-g.done(); end.code != gateExitSignalBase+int(syscall.SIGKILL) || anyAlive(pids) {
			t.Errorf("ended with %+v, alive %v", end, anyAlive(pids))
		}
	})
	t.Run("starting in vain", func(t *testing.T) {
		work, file := t.TempDir(), filepath.Join(t.TempDir(), "blind")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		g, err := startGateChild(t.Context(), spec(work, file))
		if err == nil {
			for _, p := range tickers(work) {
				testKill(p)
			}
			t.Fatalf("it runs unknown: %v", g)
		}
		if !errors.As(err, new(errGateGuard)) || !strings.Contains(err.Error(), "does not tell when it began") {
			t.Errorf("error = %v", err)
		}
		pid, _ := strconv.Atoi(fileLines(file + ".asked")[0])
		if testAlive(pid) || len(tickers(work)) != 0 {
			t.Error("the held process is left, or ran")
		}
	})
	t.Run("told to end", func(t *testing.T) {
		g, pids, blind := start(t, "")
		blind("all")
		g.signal(syscall.SIGTERM)
		asked(3)
		if !testAlive(pids[0]) || !testAlive(pids[1]) {
			t.Error("a process nobody could look up got the signal")
		}
		blind("")
		if end := <-g.done(); end.code != gateExitSignalBase+int(syscall.SIGTERM) {
			t.Errorf("ended with %d", end.code)
		}
	})
	stopped := func(pids []int) int {
		n := 0
		for _, p := range gateProcs() {
			for _, pid := range pids {
				if p.pid == pid && p.state == 'T' {
					n++
				}
			}
		}
		return n
	}
	t.Run("pausing", func(t *testing.T) {
		g, pids, blind := start(t, "")
		blind("all")
		began := time.Now()
		if err := g.pause(); err == nil || time.Since(began) >= guardPauseWait {
			t.Errorf("paused = %v after %v", err, time.Since(began))
		}
		if n := stopped(pids); n != 0 {
			t.Errorf("%d processes stopped", n)
		}
		blind("")
		if err := g.pause(); err != nil || stopped(pids) != 2 {
			t.Errorf("paused = %v, %d stopped", err, stopped(pids))
		}
	})
	t.Run("going on", func(t *testing.T) {
		g, pids, blind := start(t, "")
		if err := g.pause(); err != nil {
			t.Fatal(err)
		}
		blind("all")
		g.resume()
		asked(6)
		if n := stopped(pids); n != 2 {
			t.Errorf("%d processes stopped, want both still", n)
		}
		// Nobody can tell that all are stopped still.
		if err := g.pause(); err == nil {
			t.Error("paused again without looking")
		}
		blind("")
		gateUntil(t, "both go on", func() bool { return stopped(pids) == 0 })
	})
	ended := func(t *testing.T, seen bool) {
		g, pids, blind := start(t, "")
		if err := g.pause(); err != nil {
			t.Fatal(err)
		}
		if seen {
			blind("briefly")
		} else {
			blind("all")
		}
		command := pids[0]
		for _, p := range gateProcs() {
			if p.pid == pids[0] && p.ppid == pids[1] {
				command = pids[1]
			}
		}
		testKill(command)
		<-g.done()
		if seen {
			gateUntil(t, "the process left goes on", func() bool { return stopped(pids) == 0 })
		} else if stopped(pids) != 1 {
			t.Error("a process nobody could look up was continued")
		}
	}
	t.Run("ended", func(t *testing.T) { ended(t, true) })
	t.Run("ended for good", func(t *testing.T) { ended(t, false) })
	t.Run("stopped in part", func(t *testing.T) {
		g, pids, blind := start(t, "")
		blind("partly")
		for try := range 2 {
			if err := g.pause(); err == nil {
				t.Errorf("pause %d counts, with one process running", try)
			}
			if n := stopped(pids); n != 1 {
				t.Errorf("%d processes stopped, want the one seen", n)
			}
		}
		blind("")
		gateUntil(t, "it goes on", func() bool { return stopped(pids) == 0 })
		if err := g.pause(); err != nil || stopped(pids) != 2 {
			t.Errorf("paused = %v, %d stopped", err, stopped(pids))
		}
		g.resume()
		gateUntil(t, "both go on", func() bool { return stopped(pids) == 0 })
	})
}

// The gate is killed while no process can be looked up: the guard ends none it
// cannot tell apart, and does not hold the slot for good.
func TestGateProcessGoneBlind(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	blind := filepath.Join(h.dir, "blind")
	h.vars = append(h.vars, "GATE_TEST_BLIND="+blind)
	work := t.TempDir()
	cmd := h.gate(nil, "tree", work, "2")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "both levels run", func() bool { return len(tickers(work)) == 2 })
	pids := tickers(work)
	defer func() {
		for _, p := range pids {
			testKill(p)
		}
		gateGone(t, pids)
	}()
	if err := os.WriteFile(blind, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	testKill(cmd.Process.Pid)
	_ = cmd.Wait()
	gateUntil(t, "the slot is free", h.slotsFree)
	for _, p := range pids {
		if !testAlive(p) {
			t.Errorf("process %d was ended", p)
		}
	}
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, syscall.EPIPE }

// noGoAhead is the guard's end of the pipe a held command waits at.
type noGoAhead struct {
	io.WriteCloser
	t *testing.T
}

func (n noGoAhead) Write([]byte) (int, error) {
	n.t.Error("the command was let run")
	return 0, syscall.EPIPE
}

// The gate goes before it could be told which process the command is.
func TestGateGuardUnheard(t *testing.T) {
	t.Setenv(helperEnv, "gate")
	truth, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	pid := 0
	guardHold = func(low bool, path string, argv []string) (heldCommand, error) {
		h, err := holdCommand(low, path, argv)
		h.goOn, pid = noGoAhead{h.goOn, t}, h.pid
		return h, err
	}
	defer func() { guardHold = holdCommand }()
	if code := guardCommand(strings.NewReader("hold\n"), closedPipe{}, false, truth, []string{"true"}); code != 1 {
		t.Errorf("status = %d", code)
	}
	if pid == 0 || testAlive(pid) {
		t.Errorf("held process %d is left", pid)
	}
}

// A process that cannot be looked up is not ended, and one that does not end is
// said.
func TestGateEndProcessUnknown(t *testing.T) {
	defer func() { gateProcNow = lookProc }()
	const nobody = 1 << 30
	gateProcNow = func(int) (gateProc, bool) { return gateProc{}, false }
	if err := endGateProcess(nobody, 7, time.Second); !errors.Is(err, errGateUncertain) {
		t.Errorf("not looked up = %v", err)
	}
	gateProcNow = func(pid int) (gateProc, bool) { return gateProc{pid: pid, start: 7, state: 'R'}, true }
	if err := endGateProcess(nobody, 7, time.Millisecond); err == nil || errors.Is(err, errGateUncertain) {
		t.Errorf("one that stays = %v", err)
	}
	// So a watcher is not said to have stopped.
	shortAskWait(t, time.Millisecond)
	h := newGateHome(t)
	c := watchCLI(h)
	d, _ := c.makeGateDir()
	w := testWatch(t, d, watchStandalone)
	if err := w.take(time.Now()); err != nil {
		t.Fatal(err)
	}
	defer w.release()
	o, _, _ := d.owner()
	o.PID, o.Start = nobody, 7
	looks := 0
	gateProcNow = func(pid int) (gateProc, bool) { looks++; return gateProc{pid: pid, start: 7}, looks == 1 }
	if err := c.endGateWatch(t.Context(), d, o); err == nil || !strings.Contains(err.Error(), "could not be ended") {
		t.Errorf("watcher = %v", err)
	}
	// Nor one that gave no reading.
	old := gateFirstWait
	gateFirstWait = 50 * time.Millisecond
	defer func() { gateFirstWait = old }()
	w.release()
	t.Setenv(helperEnv, "sleep")
	gateProcNow = func(int) (gateProc, bool) { return gateProc{}, false }
	err := c.detachGateWatch(d, time.Second, 0, false, false)
	gateProcNow = lookProc
	if err == nil || !strings.Contains(err.Error(), "could not be stopped") {
		t.Fatalf("detach = %v", err)
	}
	for _, p := range gateProcs() {
		if p.ppid == os.Getpid() && strings.Contains(err.Error(), "PID "+strconv.Itoa(p.pid)+")") {
			testKill(p.pid)
			gateGone(t, []int{p.pid})
		}
	}
}

// A lock that may not be opened is not a free one.
func TestGateLockUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens every file")
	}
	path := filepath.Join(t.TempDir(), "x.lock")
	if err := os.WriteFile(path, nil, 0); err != nil {
		t.Fatal(err)
	}
	if held, err := probeStateLock(path); held || err == nil {
		t.Errorf("probe = %v, %v", held, err)
	}
}
