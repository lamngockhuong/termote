package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// testShim is a batch file that runs this binary, as npm's do.
func testShim(t *testing.T, h *gateHome) string {
	t.Helper()
	dir := filepath.Join(h.dir, "a b & %PATH%")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "tool.cmd")
	if err := os.WriteFile(shim, []byte("@echo off\r\n\"%GATE_TEST_EXE%\" do %*\r\nexit /b %ERRORLEVEL%\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.vars = append(h.vars, "GATE_TEST_EXE="+h.exe)
	return shim
}

func TestGateProcessBatchFile(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	shim := testShim(t, h)
	args := []string{"a b", "", "a&b|c<d>e^f", "%PATH%", "100%", "!x!", `end\`, `a b\`, "(x)", "é", "a,b;c=d"}
	var out, errOut, want bytes.Buffer
	for _, a := range args {
		want.WriteString(quoteLine(a))
	}
	cmd := h.command(append([]string{"gate", "--", shim, "args"}, args...)...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil || out.String() != want.String() {
		t.Errorf("run = %v\n%s\nwant\n%s\n%s", err, out.String(), want.String(), errOut.String())
	}
	if code := gateExitCode(h.command("gate", "--", shim, "exit", "7").Run()); code != 7 {
		t.Errorf("status = %d", code)
	}
	// Nothing an argument holds is run by cmd.exe.
	mark := filepath.Join(h.dir, "mark")
	for _, a := range []string{`"&echo x>` + mark + `&"`, `" & echo x > ` + mark, `\"&echo x>` + mark, `%CMDCMDLINE:~-1%&echo x>` + mark, `""&echo x>` + mark} {
		_ = h.command("gate", "--", shim, "args", a).Run()
		if fileExists(mark) {
			t.Fatalf("%q ran a command of its own", a)
		}
	}
	if code := gateExitCode(h.command("gate", "--", shim, "args", "a\nb").Run()); code != gateExitCannotRun {
		t.Errorf("a line break = %d", code)
	}
}

func quoteLine(s string) string { return "\"" + strings.ReplaceAll(s, `\`, `\\`) + "\"\n" }

func TestGateProcessPause(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.reading(gateReading{})
	h.vars = append(h.vars, "GATE_TEST_PAUSE=20ms")
	work := t.TempDir()
	cmd := h.gate([]string{"--pause-on-hold", "--low-priority=off"}, "tree", work, "3")
	said := &syncText{}
	cmd.Stderr = said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		testKill(cmd.Process.Pid)
		_ = cmd.Wait()
		gateGone(t, tickers(work))
	}()
	gateUntil(t, "three levels run", func() bool { return len(tickers(work)) == 3 })
	counts := func() map[string]string {
		files, _ := filepath.Glob(filepath.Join(work, "tick-*"))
		m := map[string]string{}
		for _, f := range files {
			b, _ := os.ReadFile(f)
			m[f] = string(b)
		}
		return m
	}
	moved := func(since map[string]string) int {
		n := 0
		for f, v := range counts() {
			if since[f] != v {
				n++
			}
		}
		return n
	}
	h.reading(gateReading{Memory: ptr(99.0)})
	gateUntil(t, "all are stopped", func() bool {
		was := counts()
		time.Sleep(200 * time.Millisecond)
		return strings.Contains(said.String(), "Paused") && moved(was) == 0
	})
	was := counts()
	h.reading(gateReading{})
	gateUntil(t, "all go on", func() bool { return moved(was) == 3 })
}

func TestGateProcessPriority(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	// Off leaves the caller's own priority, which a command inherits: a CI
	// runner may run its tests at a low one already.
	for flag, want := range map[string]string{"on": "0x4000 1", "off": testPriority()} {
		out, err := h.gate([]string{"--low-priority=" + flag}, "priority").Output()
		if err != nil || string(out) != want {
			t.Errorf("%s = %q, %v; want %q", flag, out, err, want)
		}
	}
}

func TestGateWindowsCmd(t *testing.T) {
	if _, err := gateCmd(gateSpec{path: "x.cmd", argv: []string{"x", "a\nb"}}); err == nil {
		t.Error("a line break was passed")
	}
	if _, err := startGateChild(t.Context(), gateSpec{path: "x.cmd", argv: []string{"x", "a\nb"}}); err == nil {
		t.Error("a line break was started")
	}
	if err := runNested(gateSpec{path: "x.cmd", argv: []string{"x", "a\nb"}}); err == nil {
		t.Error("a line break was run nested")
	}
	if err := runNested(gateSpec{path: filepath.Join(t.TempDir(), "gone.exe"), argv: []string{"gone"}}); err == nil {
		t.Error("a missing program ran nested")
	}
	if runGateGuard(nil) != 2 || !fromTerminal(syscall.SIGINT) || len(gateStopSignals()) != 0 {
		t.Error("what Windows has no use for")
	}
	stopSelf()
	if err := releaseProcess(0xfffffff0, false); err == nil {
		t.Error("a missing process was released")
	}
	c := &jobChild{}
	if err := c.pause(); err == nil {
		t.Error("an ended command was paused")
	}
}

func TestGateWindowsCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir())
	_, err := findGateCommand("git")
	wantExit(t, err, gateExitNotFound, "current directory")
}

func TestGateWindowsDisks(t *testing.T) {
	c := windowsDiskCounters(diskPerformance{BytesRead: 1, BytesWritten: 2, ReadTime: 3, WriteTime: 4, IdleTime: 10, QueryTime: 30, ReadCount: 5, WriteCount: 6})
	if want := (diskCounters{ReadBytes: 1, WriteBytes: 2, Ops: 11, IOTime: 700, Busy: 2000, HasBusy: true}); c != want {
		t.Errorf("counters = %+v", c)
	}
	if gateLocalFS(`\\server\share\x`) || gateVolumeID("a\x00b") != "" || gateDisksOf("a\x00b") != nil {
		t.Error("a share or a damaged path is a local disk")
	}
	dir := t.TempDir()
	disks := gateDisksOf(dir)
	table, err := readGateDisks()
	if err != nil {
		t.Skipf("no disk counters here: %v", err)
	}
	if len(disks) == 0 {
		t.Fatalf("no disk behind %s", dir)
	}
	if _, ok := table.Disks[disks[0]]; !ok {
		t.Errorf("%v is not in %v", disks, table.Disks)
	}
	if !gateOwnFile(dir) || gateOwnFile(filepath.Join(dir, "gone")) || gateOwnFile(os.Getenv("SystemRoot")) {
		t.Error("whose file it is")
	}
}

// shutProcess denies everybody the right to suspend this process.
func shutProcess() error {
	sd, err := windows.SecurityDescriptorFromString("D:(D;;GA;;;WD)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(windows.CurrentProcess(), windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// A pause that cannot stop every process of the command stops none, and says
// so.
func TestGateProcessPauseRefused(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.reading(gateReading{})
	h.vars = append(h.vars, "GATE_TEST_PAUSE=20ms")
	work := t.TempDir()
	cmd := h.gate([]string{"--pause-on-hold", "--low-priority=off"}, "shut", work)
	said := &syncText{}
	cmd.Stderr = said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		testKill(cmd.Process.Pid)
		_ = cmd.Wait()
		gateGone(t, tickers(work))
	}()
	gateUntil(t, "both run", func() bool { return len(tickers(work)) == 2 })
	may := 0
	for _, pid := range tickers(work) {
		if p, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME, false, uint32(pid)); err == nil {
			windows.CloseHandle(p)
			may++
		}
	}
	if may == 2 {
		t.Skip("this session may open any process")
	}
	h.reading(gateReading{Memory: ptr(99.0)})
	gateUntil(t, "it says so", func() bool {
		return strings.Contains(said.String(), "could not be paused: one of its processes cannot be suspended")
	})
	if strings.Contains(said.String(), "Paused") {
		t.Errorf("said %q", said)
	}
	was := map[int]string{}
	read := func(pid int) string {
		b, _ := os.ReadFile(filepath.Join(work, "tick-"+strconv.Itoa(pid)))
		return string(b)
	}
	for _, pid := range tickers(work) {
		was[pid] = read(pid)
	}
	gateUntil(t, "both go on", func() bool {
		n := 0
		for pid, v := range was {
			if now := read(pid); now != "" && now != v {
				n++
			}
		}
		return n == 2
	})
}

// cmd.exe would start a batch file in the Windows directory instead of a
// network one: the tool is then not asked, and so not run.
func TestCacheToolFromNetworkHome(t *testing.T) {
	x := newCacheTest(t)
	x.tool(x.bin, "go", map[string]string{"env GOCACHE": x.dir})
	x.c.home = `\\localhost\none`
	x.set("LOCALAPPDATA", "") // that of another home
	if r := x.row("go-build"); r.CanClean || !strings.Contains(r.Why, "did not answer") {
		t.Errorf("row = %+v", r)
	}
	if l := x.calls("go"); len(l) != 0 {
		t.Errorf("it ran: %q", l)
	}
}
