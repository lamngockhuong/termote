package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A service registered by a checkout's dev shim keeps running that binary;
// once the checkout (a worktree) is removed, the service manager cannot
// start it and a restart only waited for a server that never answered.
// Every restart refuses first, before the service is touched, with the
// words the desktop app reads to run start instead.
func TestRestartRefusesAServiceWhoseBinaryIsGone(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Port: freePort(t), PasswordHash: testHash("pw"), Mux: "tmux"})
	gone := filepath.Join(t.TempDir(), "worktree", "server", "termote-dev")
	svc := &fakeService{c: tc.cli}
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: gone}}
	for _, args := range [][]string{
		{"restart"},
		{"restart", "--web=false"},
		{"restart", "--lan"},
		{"restart", "--dry-run", "--json"},
	} {
		tc.stderr.Reset()
		tc.stdout.Reset()
		code := tc.main(args)
		msg := tc.stderr.String()
		if code != 1 || !strings.Contains(msg, "not set up yet") || !strings.Contains(msg, "the service runs "+gone+", which no longer exists") ||
			!strings.Contains(msg, "register it again with: termote start") {
			t.Errorf("%v: code %d stderr %q", args, code, msg)
		}
	}
	if len(svc.calls) != 0 {
		t.Errorf("service touched: %v", svc.calls)
	}
	if cfg, _ := tc.loadConfig(); cfg.LAN || cfg.NoWeb {
		t.Errorf("config changed by a refused restart: %+v", cfg)
	}
}

// serviceExeGone refuses only a registered binary that does not exist: not
// one that exists, an unreadable registration, nor a supervisor that cannot
// name its binary.
func TestServiceExeGoneOnlyForAMissingBinary(t *testing.T) {
	tc := newTestCLI(t, "linux")
	present := filepath.Join(t.TempDir(), "termote")
	if err := os.WriteFile(present, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, sup := range []supervisor{
		&registeredService{fakeService: &fakeService{c: tc.cli}, exe: present},
		&registeredService{fakeService: &fakeService{c: tc.cli}, exe: ""},
		&fakeService{c: tc.cli},
	} {
		tc.testSupervisors = []supervisor{sup}
		if err := tc.serviceExeGone(); err != nil {
			t.Errorf("%T: %v", sup, err)
		}
	}
}

// failingService is fakeService whose supervisor says why it stopped.
type failingService struct {
	*fakeService
	why string
}

func (f *failingService) LastFailure() string { return f.why }

// A start that does not become healthy names what the supervisor reports
// and only the log lines written after the start: lines of an earlier run
// read as this one's.
func TestStartFailureShowsOnlyNewLogLines(t *testing.T) {
	tc := newTestCLI(t, "linux")
	logPath := tc.serverLog()
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("old run\nshutting down\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sup := &failingService{fakeService: &fakeService{c: tc.cli}, why: "systemd could not run /x (status 203/EXEC)"}
	cause := errors.New("the server did not become healthy within 15s (no answer)")

	mark := tc.logMark()
	got := tc.startFailure(cause, sup, mark).Error()
	if !strings.Contains(got, "(no answer); systemd could not run /x (status 203/EXEC); last log lines:\n") ||
		!strings.Contains(got, "wrote nothing to its log") || strings.Contains(got, "shutting down") {
		t.Errorf("nothing new: %q", got)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("new run\nlistening\n")
	f.Close()
	got = tc.startFailure(cause, &fakeService{c: tc.cli}, mark).Error()
	if !strings.HasSuffix(got, "last log lines:\nnew run\nlistening") || strings.Contains(got, "old run") {
		t.Errorf("new lines: %q", got)
	}

	// Emptied since the mark (termote logs clean): all of it is new.
	if err := os.WriteFile(logPath, []byte("fresh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := tc.startFailure(cause, sup, mark).Error(); !strings.HasSuffix(got, "last log lines:\nfresh") {
		t.Errorf("emptied: %q", got)
	}

	os.Remove(logPath)
	if got := tc.startFailure(cause, sup, mark).Error(); !strings.HasSuffix(got, "last log lines:\n(no log)") {
		t.Errorf("no log: %q", got)
	}
}

// systemd's failed run is reported with its result and exit status, and
// 203 (the binary could not be run) names the registered binary and how
// to register it again. A unit that runs, or never failed, says nothing.
func TestSystemdLastFailure(t *testing.T) {
	tc := newTestCLI(t, "linux")
	s := &systemdSupervisor{c: tc.cli}
	const show = "systemctl --user show termote.service -p ActiveState -p Result -p ExecMainStatus"
	if err := os.MkdirAll(filepath.Dir(s.unitPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.unitPath(), []byte(systemdUnitFile("/gone/termote-dev", tc.serverLog(), nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ out, want string }{
		{"ActiveState=failed\nResult=exit-code\nExecMainStatus=203\n", "systemd could not run /gone/termote-dev (status 203/EXEC); register the service again with: termote start"},
		{"ActiveState=activating\nResult=exit-code\nExecMainStatus=1\n", "systemd reports the service activating (exit-code, exit status 1; see: journalctl --user -u termote.service)"},
		{"ActiveState=active\nResult=success\nExecMainStatus=0\n", ""},
		{"ActiveState=inactive\nResult=success\nExecMainStatus=0\n", ""},
	} {
		tc.runner.outputs[show] = c.out
		if got := s.LastFailure(); got != c.want {
			t.Errorf("%q: got %q, want %q", c.out, got, c.want)
		}
	}
	delete(tc.runner.outputs, show)
	if got := s.LastFailure(); got != "" {
		t.Errorf("systemctl failing: %q", got)
	}
}

// A worktree that holds the binary this server runs is never removed: the
// service could not start again at the next reboot or stop.
func TestRunsFromTree(t *testing.T) {
	tree := t.TempDir()
	exe := filepath.Join(tree, "server", "termote-dev")
	old := runningExe
	t.Cleanup(func() { runningExe = old })
	runningExe = func() string { return exe }
	if err := runsFromTree(tree); err != errWorktreeRunsTermote {
		t.Errorf("inside: %v", err)
	}
	if err := runsFromTree(t.TempDir()); err != nil {
		t.Errorf("elsewhere: %v", err)
	}
	runningExe = func() string { return "" }
	if err := runsFromTree(tree); err != nil {
		t.Errorf("unknown binary: %v", err)
	}
}
