package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeServerCLI is a target's Termote: status, start, stop and restart.
type fakeServerCLI struct {
	mu          sync.Mutex
	running     bool
	supervisor  string
	configured  bool
	noProbe     bool // a CLI before --no-probe refuses it
	startFails  string
	restartFail string
	neverUp     bool // start and restart succeed, the server never answers
	statuses    atomic.Int32
	calls       []string
	envs        [][]string
	block       chan struct{} // status waits on it when set
	// upStatus is the running server's health; "" is ok.
	upStatus string
	// dryRun is what start --dry-run --json prints; dryRunFail its refusal.
	dryRun     string
	dryRunFail string
}

func (f *fakeServerCLI) run(ctx context.Context, argv []string) ([]byte, error) {
	return f.runEnv(ctx, argv, nil)
}

func (f *fakeServerCLI) runEnv(_ context.Context, argv, env []string) ([]byte, error) {
	args := strings.Join(argv[1:], " ")
	if argv[0] == "wsl.exe" && argv[6] == wslStartScript {
		args = strings.Join(argv[9:], " ")
	} else if argv[0] == "wsl.exe" {
		args = strings.Join(argv[8:], " ")
	}
	if strings.HasPrefix(args, "status") {
		f.statuses.Add(1)
		if f.block != nil {
			<-f.block
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.HasPrefix(args, "status") {
		f.calls = append(f.calls, args)
		f.envs = append(f.envs, env)
	}
	switch {
	case args == "status --json --no-probe" && f.noProbe:
		return nil, &CommandError{Message: "flag provided but not defined: -no-probe"}
	case strings.HasPrefix(args, "status --json"):
		out := fmt.Appendf(nil, `{"running":%v,"status":%q,"supervisor":%q,"configured":%v,"backend":"tmux","version":"2.40.0"}`,
			f.running, map[bool]string{true: cmp.Or(f.upStatus, "ok"), false: "not running"}[f.running], f.supervisor, f.configured)
		if !f.running {
			return out, &CommandError{Message: ""}
		}
		return out, nil
	case strings.HasPrefix(args, "start --dry-run --json"):
		if f.dryRunFail != "" {
			return nil, &CommandError{Message: f.dryRunFail}
		}
		return []byte(f.dryRun), nil
	case strings.HasPrefix(args, "start"):
		if f.startFails != "" {
			return nil, &CommandError{Message: f.startFails}
		}
		f.supervisor, f.configured, f.running = "systemd", true, !f.neverUp
		return nil, nil
	case args == "restart":
		if f.restartFail != "" {
			return nil, &CommandError{Message: f.restartFail}
		}
		f.running = !f.neverUp
		return nil, nil
	case args == "stop":
		f.running = false
		return nil, nil
	}
	return nil, errors.New("unknown " + args)
}

func newTestControl(f *fakeServerCLI, up UserPath) *ServerControl {
	return &ServerControl{
		Run: f.run, RunEnv: f.runEnv,
		Path: func(context.Context, Target) UserPath { return up },
		Wait: 50 * time.Millisecond, Poll: 5 * time.Millisecond,
	}
}

// Start picks restart with a service, start with saved options, else
// start --web=false; start runs with the PATH read from the user's shell.
// setWindows makes this computer's target Windows or not for one test.
func setWindows(t *testing.T, on bool) {
	t.Helper()
	was, wasGOOS := goosIsWindows, localGOOS
	goosIsWindows, localGOOS = on, "linux"
	if on {
		localGOOS = "windows"
	}
	t.Cleanup(func() { goosIsWindows, localGOOS = was, wasGOOS })
}

func TestServerControlStart(t *testing.T) {
	setWindows(t, false)
	ctx := context.Background()
	tg := NativeTarget("/opt/termote")

	f := &fakeServerCLI{}
	s := newTestControl(f, UserPath{Path: "/home/u/.nvm/bin:/usr/bin", Full: true})
	warning, err := s.Do(ctx, tg, ActionStart)
	if err != nil || warning != "" || !slices.Equal(f.calls, []string{"start --web=false"}) {
		t.Fatalf("fresh: %v %q %v", err, warning, f.calls)
	}
	if !slices.Contains(f.envs[0], "PATH=/home/u/.nvm/bin:/usr/bin") {
		t.Fatalf("env %q", f.envs[0])
	}
	if op := s.Op(tg); op.State != OpDone || op.Action != ActionStart || op.Target != "This computer" {
		t.Fatalf("op %+v", op)
	}

	// Running already: nothing runs.
	f.calls = nil
	if _, err := s.Do(ctx, tg, ActionStart); err != nil || len(f.calls) != 0 {
		t.Fatalf("running: %v %v", err, f.calls)
	}

	// A service: restart, never start.
	f = &fakeServerCLI{supervisor: "systemd", configured: true}
	s = newTestControl(f, UserPath{})
	if _, err := s.Do(ctx, tg, ActionStart); err != nil || !slices.Equal(f.calls, []string{"restart"}) {
		t.Fatalf("service: %v %v", err, f.calls)
	}
	// It went away since status: restart's refusal moves on to start,
	// which keeps the saved options; no PATH read is said.
	f = &fakeServerCLI{supervisor: "systemd", configured: true, restartFail: "Termote is not set up yet; run: termote start"}
	s = newTestControl(f, UserPath{Path: "/usr/bin"})
	warning, err = s.Do(ctx, tg, ActionStart)
	if err != nil || !slices.Equal(f.calls, []string{"restart", "start"}) || !strings.Contains(warning, "PATH of your shell") {
		t.Fatalf("not set up: %v %v %q", err, f.calls, warning)
	}
	if op := s.Op(tg); op.Warning != warning {
		t.Fatalf("op warning %+v", op)
	}
	// The service runs a binary removed since (a worktree whose dev shim
	// ran start): restart refuses in the same words, and start registers
	// the binary on the user's PATH.
	f = &fakeServerCLI{supervisor: "systemd", configured: true, restartFail: "Termote is not set up yet here: the service runs /wt/server/termote-dev, which no longer exists (a checkout or worktree removed since?); register it again with: termote start"}
	s = newTestControl(f, UserPath{Path: "/usr/bin"})
	if _, err = s.Do(ctx, tg, ActionStart); err != nil || !slices.Equal(f.calls, []string{"restart", "start"}) {
		t.Fatalf("binary gone: %v %v", err, f.calls)
	}
	// On Windows this computer's target reads no PATH: nothing to say.
	setWindows(t, true)
	f = &fakeServerCLI{supervisor: "systemd", configured: true, restartFail: "Termote is not set up yet; run: termote start"}
	s = newTestControl(f, UserPath{Path: "/usr/bin"})
	if warning, err = s.Do(ctx, tg, ActionStart); err != nil || warning != "" {
		t.Fatalf("windows: %v %q", err, warning)
	}
	setWindows(t, false)
	// Another refusal is the answer.
	f = &fakeServerCLI{supervisor: "systemd", restartFail: "port 7680 is in use"}
	s = newTestControl(f, UserPath{})
	if _, err := s.Do(ctx, tg, ActionStart); err == nil || err.Error() != "port 7680 is in use" {
		t.Fatalf("refused: %v", err)
	}
	if op := s.Op(tg); op.State != OpFailed || op.Message != "port 7680 is in use" || op.Warning != "" {
		t.Fatalf("failed op %+v", op)
	}

	// Saved options without a service: start alone.
	f = &fakeServerCLI{configured: true}
	s = newTestControl(f, UserPath{Path: "/usr/bin", Full: true})
	if _, err := s.Do(ctx, tg, ActionStart); err != nil || !slices.Equal(f.calls, []string{"start"}) {
		t.Fatalf("configured: %v %v", err, f.calls)
	}
	// start's refusal, and a server that never answers.
	f = &fakeServerCLI{startFails: "tmux is not installed"}
	s = newTestControl(f, UserPath{Full: true})
	if _, err := s.Do(ctx, tg, ActionStart); err == nil || !strings.Contains(err.Error(), "tmux") {
		t.Fatalf("start refused: %v", err)
	}
	f = &fakeServerCLI{neverUp: true}
	s = newTestControl(f, UserPath{Full: true})
	if _, err := s.Do(ctx, tg, ActionStart); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("never up: %v", err)
	}
	// No status at all (not installed).
	s = newTestControl(&fakeServerCLI{}, UserPath{})
	s.Run = func(context.Context, []string) ([]byte, error) { return nil, errors.New("exec: not found") }
	if _, err := s.Do(ctx, tg, ActionStart); err == nil {
		t.Fatal("no status: started")
	}
}

// Inside WSL the PATH goes to the start script as an argument.
func TestServerControlStartWSL(t *testing.T) {
	f := &fakeServerCLI{}
	s := newTestControl(f, UserPath{Path: "/home/u/bin:/usr/bin", Full: true})
	var argv []string
	s.RunEnv = func(ctx context.Context, a, env []string) ([]byte, error) {
		if a[0] == "wsl.exe" && a[5] == "-lc" && a[6] == wslStartScript {
			argv = a
		}
		return f.runEnv(ctx, a, env)
	}
	if _, err := s.Do(context.Background(), WSLTarget("Ubuntu"), ActionStart); err != nil {
		t.Fatal(err)
	}
	if len(argv) == 0 || argv[8] != "/home/u/bin:/usr/bin" || argv[9] != "start" || argv[10] != "--web=false" {
		t.Fatalf("argv %q", argv)
	}
}

func TestServerControlStopRestart(t *testing.T) {
	ctx := context.Background()
	tg := NativeTarget("termote")
	f := &fakeServerCLI{running: true, supervisor: "systemd"}
	s := newTestControl(f, UserPath{})
	if _, err := s.Do(ctx, tg, ActionRestart); err != nil || !slices.Equal(f.calls, []string{"restart"}) {
		t.Fatalf("restart: %v %v", err, f.calls)
	}
	if _, err := s.Do(ctx, tg, ActionStop); err != nil || f.running {
		t.Fatalf("stop: %v", err)
	}
	if op := s.Op(tg); op.State != OpDone || op.Action != ActionStop {
		t.Fatalf("op %+v", op)
	}
	f.neverUp = true
	if _, err := s.Do(ctx, tg, ActionRestart); err == nil {
		t.Fatal("restart never up: no error")
	}
	f.restartFail = "Termote is not set up yet"
	if _, err := s.Do(ctx, tg, ActionRestart); err == nil {
		t.Fatal("restart refused: no error")
	}
	if _, err := s.Do(ctx, tg, "uninstall"); err == nil {
		t.Fatal("unknown action ran")
	}
	s.ClearOp(tg)
	if op := s.Op(tg); op.State != OpIdle || op.Target != tg.Label {
		t.Fatalf("cleared %+v", op)
	}
	s.Begin(tg, ActionStart)
	if op := s.Op(tg); op.State != OpRunning {
		t.Fatalf("begun %+v", op)
	}
}

// One status read at a time per target, kept statusKeep; a ctx that ends
// first answers its error.
func TestServerControlStatusCache(t *testing.T) {
	f := &fakeServerCLI{running: true, block: make(chan struct{})}
	s := newTestControl(f, UserPath{})
	now := time.Unix(100, 0)
	var nowMu sync.Mutex
	s.now = func() time.Time { nowMu.Lock(); defer nowMu.Unlock(); return now }
	tg := NativeTarget("termote")
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st, err := s.Status(context.Background(), tg); err != nil || !st.Running || st.Backend != "tmux" {
				t.Errorf("status %+v %v", st, err)
			}
		}()
	}
	for f.statuses.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Status(ctx, tg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	close(f.block)
	wg.Wait()
	f.block = nil
	if n := f.statuses.Load(); n != 1 {
		t.Fatalf("%d reads for 3 callers", n)
	}
	s.Status(context.Background(), tg)
	if n := f.statuses.Load(); n != 1 {
		t.Fatalf("kept answer read again: %d", n)
	}
	nowMu.Lock()
	now = now.Add(statusKeep)
	nowMu.Unlock()
	s.Status(context.Background(), tg)
	if n := f.statuses.Load(); n != 2 {
		t.Fatalf("stale answer not read again: %d", n)
	}
	// An action forgets it.
	s.forget(tg)
	s.Status(context.Background(), tg)
	if n := f.statuses.Load(); n != 3 {
		t.Fatalf("forgotten answer kept: %d", n)
	}
}

// A CLI before --no-probe is read again without it.
func TestReadStatusOldCLI(t *testing.T) {
	f := &fakeServerCLI{running: true, noProbe: true}
	st, err := ReadStatus(context.Background(), f.run, NativeTarget("termote"))
	if err != nil || !st.Running || f.statuses.Load() != 2 {
		t.Fatalf("%+v %v %d", st, err, f.statuses.Load())
	}
}

func TestServerConfirmText(t *testing.T) {
	for action, want := range map[string]string{
		ActionStart:   "Start Termote on WSL: Ubuntu?",
		ActionStop:    "Stop Termote on WSL: Ubuntu?",
		ActionRestart: "Restart Termote on WSL: Ubuntu?",
	} {
		if got := ServerConfirmText("en", "WSL: Ubuntu", action); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q", action, got)
		}
	}
	if !ValidAction(ActionStop) || ValidAction("uninstall") || ValidAction("") {
		t.Fatal("ValidAction")
	}
}

func TestNewServerControl(t *testing.T) {
	s := NewServerControl()
	if s.Run == nil || s.RunEnv == nil || s.Path == nil || s.Wait == 0 || s.clock().IsZero() {
		t.Fatalf("%+v", s)
	}
}

// MuxOffer offers the backends the dry run lists, in a fixed order, only
// before a first start, with the PATH start runs with; anything it cannot
// read offers nothing (start goes as before).
func TestServerControlMuxOffer(t *testing.T) {
	setWindows(t, false)
	ctx := context.Background()
	tg := NativeTarget("/opt/termote")
	dry := func(mux string, avail ...string) string {
		b, _ := json.Marshal(StartOptionsInfo{Command: "start", Port: 7680, Mux: mux, AvailableMuxes: avail})
		return string(b)
	}
	f := &fakeServerCLI{dryRun: dry("tmux", "zellij", "tmux", "herdr", "bogus")}
	s := newTestControl(f, UserPath{Path: "/home/u/bin:/usr/bin", Full: true})
	o := s.MuxOffer(ctx, tg)
	if !slices.Equal(o.Choices, []string{"herdr", "tmux", "zellij"}) || o.Recommended != "tmux" {
		t.Fatalf("offer %+v", o)
	}
	if !slices.Equal(f.calls, []string{"start --dry-run --json --web=false"}) || !slices.Contains(f.envs[0], "PATH=/home/u/bin:/usr/bin") {
		t.Fatalf("dry run %q %q", f.calls, f.envs)
	}
	// The recommended one is the dry run's own pick when offered.
	f.dryRun = dry("herdr", "tmux", "herdr")
	if o := s.MuxOffer(ctx, tg); o.Recommended != "herdr" {
		t.Fatalf("recommended %+v", o)
	}
	// zellij is never offered on a Windows target.
	setWindows(t, true)
	f.dryRun = dry("zellij", "zellij", "hc")
	if o := s.MuxOffer(ctx, tg); !slices.Equal(o.Choices, []string{"hc"}) || o.Recommended != "hc" {
		t.Fatalf("windows %+v", o)
	}
	setWindows(t, false)
	for name, f := range map[string]*fakeServerCLI{
		"running":    {running: true, dryRun: dry("tmux", "tmux", "herdr")},
		"configured": {configured: true, dryRun: dry("tmux", "tmux", "herdr")},
		"service":    {supervisor: "systemd", dryRun: dry("tmux", "tmux", "herdr")},
		"old":        {dryRun: dry("tmux")},
		"none":       {dryRun: dry("tmux", []string{}...)},
		"refused":    {dryRunFail: "no terminal backend found"},
		"garbage":    {dryRun: "not json"},
	} {
		if o := newTestControl(f, UserPath{}).MuxOffer(ctx, tg); len(o.Choices) != 0 || o.Recommended != "" {
			t.Errorf("%s: %+v", name, o)
		}
	}
}

// DoStart runs the first start with the backend chosen, as one argument;
// one the app does not know is refused before anything runs, and a target
// started before keeps its saved backend.
func TestServerControlDoStartMux(t *testing.T) {
	setWindows(t, false)
	ctx := context.Background()
	tg := NativeTarget("/opt/termote")
	f := &fakeServerCLI{}
	s := newTestControl(f, UserPath{Full: true})
	if _, err := s.DoStart(ctx, tg, "herdr"); err != nil || !slices.Equal(f.calls, []string{"start --web=false --mux=herdr"}) {
		t.Fatalf("herdr: %v %q", err, f.calls)
	}
	f = &fakeServerCLI{}
	s = newTestControl(f, UserPath{Full: true})
	if _, err := s.DoStart(ctx, tg, "tmux --lan"); err == nil || len(f.calls) != 0 {
		t.Fatalf("unknown: %v %q", err, f.calls)
	}
	setWindows(t, true)
	if _, err := s.DoStart(ctx, tg, "zellij"); err == nil || len(f.calls) != 0 {
		t.Fatalf("zellij on windows: %v %q", err, f.calls)
	}
	setWindows(t, false)
	f = &fakeServerCLI{configured: true}
	s = newTestControl(f, UserPath{Full: true})
	if _, err := s.DoStart(ctx, tg, "zellij"); err != nil || !slices.Equal(f.calls, []string{"start"}) {
		t.Fatalf("configured: %v %q", err, f.calls)
	}
}

// The question names the target and has a line for each backend, psmux
// standing for tmux on Windows.
func TestMuxChoiceText(t *testing.T) {
	for _, lang := range locales {
		q := MuxChoiceText(lang, "Box", "linux", []string{"tmux", "herdr", "zellij", "hc"})
		for _, w := range []string{"Box", "• tmux: ", "• Herdr: ", "• Zellij: ", "• herdr-core (hc): "} {
			if !strings.Contains(q, w) || strings.Contains(q, "%!") {
				t.Errorf("%s: %q lacks %q", lang, q, w)
			}
		}
		if q := MuxChoiceText(lang, "PC", "windows", []string{"tmux", "hc"}); !strings.Contains(q, "• psmux: ") || strings.Contains(q, "tmux:") {
			t.Errorf("%s windows: %q", lang, q)
		}
	}
	if MuxLabel("windows", "tmux") != "psmux" || MuxLabel("linux", "tmux") != "tmux" || MuxLabel("linux", "hc") != "herdr-core (hc)" {
		t.Fatal("labels")
	}
}
