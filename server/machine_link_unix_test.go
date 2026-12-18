//go:build !windows

package main

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSSH replaces startSSH: a master is helperSSHMaster (or masterScript
// when set), -O exit succeeds, and a bridge greets and echoes. It records
// every argv.
type fakeSSH struct {
	mu           sync.Mutex
	argvs        [][]string
	masterScript string
	bridgeScript string // "": greet and echo
}

func (f *fakeSSH) install(t *testing.T) {
	old := startSSH
	t.Cleanup(func() { startSSH = old })
	startSSH = func(argv []string) (*sshProc, error) {
		f.mu.Lock()
		f.argvs = append(f.argvs, argv)
		script, bridge := f.masterScript, f.bridgeScript
		f.mu.Unlock()
		switch {
		case slices.Contains(argv, "-M") && script == "":
			return startHelperMaster(argv[slices.Index(argv, "-S")+1])
		case slices.Contains(argv, "-M"):
			return old(shArgv(script))
		case slices.Contains(argv, "-O"):
			return old(shArgv("exit 0"))
		}
		if bridge != "" {
			return old(shArgv(bridge))
		}
		return old(shArgv(`printf 'TERMOTE-BRIDGE 1 x\n'; exec cat`))
	}
}

func (f *fakeSSH) count(flag string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.argvs {
		if slices.Contains(a, flag) {
			n++
		}
	}
	return n
}

// startHelperMaster runs the test binary as a master on ctl, in an sshProc.
func startHelperMaster(ctl string) (*sshProc, error) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=ssh-master", "TEST_SSH_CTL="+ctl)
	cmd.SysProcAttr = observerSysProcAttr()
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	p := &sshProc{cmd: cmd, stdin: in, stderr: &lockedCapped{}, waited: make(chan struct{})}
	p.stdout = bufio.NewReader(out)
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { cmd.Wait(); close(p.waited) }()
	return p, nil
}

// The first connection starts the master, later ones reuse it; a master
// that died is started again; forget and stop end it.
func TestSSHDialerMaster(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	dir := filepath.Join(shortDir(t), "ssh")
	d := newSSHDialer(testSSHPaths, dir)
	m := testMachine("0123456789abcdef", "Box", "box")
	for i := 0; i < 3; i++ {
		c, _, err := d.dial(context.Background(), m)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		c.Close()
	}
	if n := f.count("-M"); n != 1 {
		t.Errorf("%d masters started for 3 connections", n)
	}
	ctl := filepath.Join(dir, m.ID)
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("control dir: %v %v", fi, err)
	}
	d.mu.Lock()
	p := d.masters[m.ID]
	d.mu.Unlock()
	p.stop()
	c, _, err := d.dial(context.Background(), m)
	if err != nil {
		t.Fatalf("dial after the master died: %v", err)
	}
	c.Close()
	if n := f.count("-M"); n != 2 {
		t.Errorf("a dead master was not started again (%d)", n)
	}
	// A socket left at ctl (an earlier server's master) is asked to exit.
	exits := f.count("-O")
	d.forget(m)
	os.WriteFile(ctl, nil, 0o600)
	if c, _, err := d.dial(context.Background(), m); err != nil {
		t.Fatalf("dial over a stale control path: %v", err)
	} else {
		c.Close()
	}
	if f.count("-O") != exits+1 {
		t.Error("the stale master was not asked to exit")
	}
	d.idle(m)
	d.mu.Lock()
	n := len(d.masters)
	d.mu.Unlock()
	if n != 0 {
		t.Error("idle left the master running")
	}
	d.dial(context.Background(), m)
	d.stop()
	if len(d.masters) != 0 {
		t.Error("stop left a master")
	}
}

// A master is started and registered for a current record only: one
// removed or replaced before its start is refused without an ssh, and one
// retired while its master started is stopped, never registered, so the
// master of the record that replaced it stays.
func TestSSHDialerRetiredRecord(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	d := newSSHDialer(testSSHPaths, filepath.Join(shortDir(t), "ssh"))
	t.Cleanup(d.stop)
	old := testMachine("0123456789abcdef", "Box", "box")
	repl := testMachine("0123456789abcdef", "Box", "pi")
	var mu sync.Mutex
	stored := repl
	checks := 0
	d.current = func(m machineRecord) bool {
		mu.Lock()
		defer mu.Unlock()
		checks++
		return m == stored
	}
	if _, _, err := d.dial(context.Background(), old); !errors.Is(err, errMachineRetired) || f.count("-M") != 0 {
		t.Fatalf("a replaced record: %v, %d masters started", err, f.count("-M"))
	}
	c, _, err := d.dial(context.Background(), repl)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	d.mu.Lock()
	kept := d.masters[repl.ID]
	d.mu.Unlock()
	if _, _, err := d.dial(context.Background(), old); !errors.Is(err, errMachineRetired) {
		t.Errorf("a replaced record beside its replacement's master: %v", err)
	}
	if kept.exited(0) {
		t.Error("the replacement's master was stopped")
	}
	// Retired while its master starts: the first check passes, the one
	// before registering does not.
	d.forget(repl)
	mu.Lock()
	checks = 0
	mu.Unlock()
	d.current = func(m machineRecord) bool {
		mu.Lock()
		defer mu.Unlock()
		checks++
		return checks == 1
	}
	if _, _, err := d.dial(context.Background(), repl); !errors.Is(err, errMachineRetired) {
		t.Errorf("retired during its start: %v", err)
	}
	d.mu.Lock()
	n := len(d.masters)
	d.mu.Unlock()
	if n != 0 {
		t.Error("a master of a retired record was registered")
	}
}

// A replacement record takes the machine's master over: the master of the
// record it replaced is stopped, never reused, and forgetting that old
// record leaves the replacement's master up.
func TestSSHDialerReplacedRecord(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	d := newSSHDialer(testSSHPaths, filepath.Join(shortDir(t), "ssh"))
	t.Cleanup(d.stop)
	old := testMachine("0123456789abcdef", "Box", "box")
	repl := testMachine("0123456789abcdef", "Box", "pi")
	c, _, err := d.dial(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	d.mu.Lock()
	first := d.masters[old.ID]
	d.mu.Unlock()
	// The replacement dials before reload forgot the old record.
	c, _, err = d.dial(context.Background(), repl)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if !first.exited(time.Second) {
		t.Error("the replaced record's master was kept")
	}
	if n := f.count("-M"); n != 2 {
		t.Errorf("%d masters started, want one per record", n)
	}
	d.forget(old)
	d.mu.Lock()
	p, rec := d.masters[repl.ID], d.masterRec[repl.ID]
	d.mu.Unlock()
	if p == nil || p.exited(0) || rec != repl {
		t.Errorf("forgetting the old record stopped its replacement's master: %v %+v", p, rec)
	}
	// idle is record-aware too
	d.idle(old)
	if p.exited(0) {
		t.Error("an idle stop of the old record stopped its replacement's master")
	}
	d.forget(repl)
	if !p.exited(time.Second) {
		t.Error("forget left the record's own master")
	}
}

// A wait for another request's master start ends with its own request,
// and starts no ssh.
func TestSSHDialerMasterStartWaitCancelled(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	d := newSSHDialer(testSSHPaths, filepath.Join(shortDir(t), "ssh"))
	t.Cleanup(d.stop)
	m := testMachine("0123456789abcdef", "Box", "box")
	gate := make(chan struct{}, 1)
	gate <- struct{}{}
	d.mu.Lock()
	d.starting[m.ID] = gate
	d.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := d.dial(ctx, m); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("waiting for another start: %v after %v", err, time.Since(start))
	}
	if n := f.count("-M"); n != 0 {
		t.Errorf("%d masters started", n)
	}
	// Free again, a request already over starts nothing either
	<-gate
	done, stop := context.WithCancel(context.Background())
	stop()
	if _, _, err := d.dial(done, m); !errors.Is(err, context.Canceled) || f.count("-M") != 0 {
		t.Errorf("a cancelled request: %v", err)
	}
}

// Without multiplexing, a link retired while its bridge has not greeted yet
// ends that dial at once, not at the greeting's timeout, its ssh stopped.
func TestMachineLinkRetiredStalledGreeting(t *testing.T) {
	f := &fakeSSH{bridgeScript: "exec sleep 30"}
	f.install(t)
	d := newSSHDialer(testSSHPaths, "")
	t.Cleanup(d.stop)
	l := newMachineLink(testMachine("0123456789abcdef", "Box", "box"), d)
	go func() {
		time.Sleep(100 * time.Millisecond)
		l.retire()
	}()
	start := time.Now()
	_, err := l.connect(context.Background(), false)
	if !errors.Is(err, errMachineRetired) || time.Since(start) > bridgeGreetingWait/2 {
		t.Errorf("a stalled greeting at retirement: %v after %v", err, time.Since(start))
	}
	if s, _ := l.state(); s != machineConnecting {
		t.Errorf("the retirement recorded a failure: %q", s)
	}
}

// Without multiplexing (Windows), a retired record starts no ssh either.
func TestSSHDialerRetiredWithoutMaster(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	d := newSSHDialer(testSSHPaths, "")
	t.Cleanup(d.stop)
	m := testMachine("0123456789abcdef", "Box", "box")
	d.current = func(machineRecord) bool { return false }
	if _, _, err := d.dial(context.Background(), m); !errors.Is(err, errMachineRetired) {
		t.Errorf("retired record: %v", err)
	}
	f.mu.Lock()
	n := len(f.argvs)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("%d ssh started for a retired record", n)
	}
	d.current = func(machineRecord) bool { return true }
	c, _, err := d.dial(context.Background(), m)
	if err != nil {
		t.Fatalf("current record: %v", err)
	}
	c.Close()
}

// reload with the ssh dialer: a replaced machine's old link connects no
// more and its master goes; the new link gets a master of its own record.
func TestMachineManagerReloadReplacesMaster(t *testing.T) {
	f := &fakeSSH{}
	f.install(t)
	d := newSSHDialer(testSSHPaths, filepath.Join(shortDir(t), "ssh"))
	store := filepath.Join(t.TempDir(), "machines.json")
	old := testMachine("0123456789abcdef", "Box", "box")
	saveMachines(store, []machineRecord{old})
	mm := newMachineManager(store, d)
	t.Cleanup(mm.stop)
	d.mu.Lock()
	d.current = mm.isCurrent
	d.mu.Unlock()
	l := mm.link(old.ID)
	// The fake bridge echoes: the dialer itself, not the link's health check
	c, _, err := d.dial(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	repl := testMachine("0123456789abcdef", "Box", "pi")
	saveMachines(store, []machineRecord{repl})
	if err := mm.reload(); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	n := len(d.masters)
	d.mu.Unlock()
	if n != 0 {
		t.Error("the replaced record's master stayed")
	}
	masters := f.count("-M")
	if _, err := l.connect(context.Background(), false); !errors.Is(err, errMachineRetired) || f.count("-M") != masters {
		t.Errorf("the retired link connected again: %v", err)
	}
	if _, _, err := d.dial(context.Background(), old); !errors.Is(err, errMachineRetired) || f.count("-M") != masters {
		t.Errorf("the replaced record started a master: %v", err)
	}
	if mm.link(repl.ID) == l {
		t.Fatal("reload kept the replaced link")
	}
	c, _, err = d.dial(context.Background(), repl)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	d.mu.Lock()
	rec := d.masterRec[repl.ID]
	d.mu.Unlock()
	if rec != repl {
		t.Errorf("the new link's master is of %+v", rec)
	}
}

// A master that cannot connect names why; one that never opens its socket
// times out.
func TestSSHDialerMasterFailures(t *testing.T) {
	f := &fakeSSH{masterScript: `echo 'Permission denied (publickey).' >&2; exit 255`}
	f.install(t)
	d := newSSHDialer(testSSHPaths, filepath.Join(shortDir(t), "ssh"))
	m := testMachine("0123456789abcdef", "Box", "box")
	if _, stderr, err := d.dial(context.Background(), m); !errors.Is(err, errMachineUnauthorized) || !strings.Contains(stderr, "Permission denied") {
		t.Errorf("unauthorized master: %v %q", err, stderr)
	}
	old := masterWait
	masterWait = 100 * time.Millisecond
	t.Cleanup(func() { masterWait = old })
	f.masterScript = "exec sleep 30"
	if _, _, err := d.dial(context.Background(), m); !errors.Is(err, errMachineOffline) {
		t.Errorf("silent master: %v", err)
	}
	masterWait = 10 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, _, err := d.dial(ctx, m); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled master: %v", err)
	}
}

// Without a control dir short enough, the fallback in the temp dir is used,
// else no multiplexing at all.
func TestSSHDialerControlPath(t *testing.T) {
	file := filepath.Join(shortDir(t), "f")
	os.WriteFile(file, nil, 0o600)
	d := &sshDialer{ctlDir: filepath.Join(shortDir(t), "ssh")}
	if p := d.controlPath("0123456789abcdef"); !strings.HasPrefix(p, d.ctlDir) || len(p) > maxControlPath {
		t.Errorf("control path %q", p)
	}
	d.ctlDir = "/" + strings.Repeat("d", 90)
	if p := d.controlPath("0123456789abcdef"); p != "" && !strings.HasPrefix(p, os.TempDir()) {
		t.Errorf("fallback control path %q", p)
	}
	t.Setenv("TMPDIR", "/"+strings.Repeat("t", 90))
	if p := d.controlPath("0123456789abcdef"); p != "" {
		t.Errorf("no short dir, still %q", p)
	}
	d.ctlDir = ""
	if d.controlPath("x") != "" {
		t.Error("no control dir gave a path")
	}
	t.Setenv("TMPDIR", file)
	d.ctlDir = filepath.Join(file, "ssh")
	if p := d.controlPath("0123456789abcdef"); p != "" {
		t.Errorf("unusable dirs gave %q", p)
	}
}

func TestIsMachineSSHCmdline(t *testing.T) {
	if !isMachineSSHCmdline("ssh -M -N -S /x -o HostKeyAlias=termote-0123 -- box") || isMachineSSHCmdline("ssh box") || isMachineSSHCmdline("vim HostKeyAlias=termote-") {
		t.Error("isMachineSSHCmdline")
	}
}
