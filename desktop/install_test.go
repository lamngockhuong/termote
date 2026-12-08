package main

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// newInstallDesktop is a desktop whose installer writes lines and ends with
// failed's error, and whose CLI reads a running server.
func newInstallDesktop(t *testing.T, failed error) (*testDesktop, *[][]string) {
	td := newServerDesktop(t)
	var mu sync.Mutex
	var ran [][]string
	td.servers.Run = func(_ context.Context, argv []string) ([]byte, error) {
		mu.Lock()
		ran = append(ran, argv)
		mu.Unlock()
		return []byte(`{"running":true,"status":"ok","version":"2.40.0"}`), nil
	}
	td.installs = core.NewInstalls()
	td.installs.Environ = func() []string { return []string{"TERMOTE_VERSION=1.0.0"} }
	td.installs.Spawn = func(argv, env []string, _ *os.File, out io.Writer) (func() error, error) {
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "TERMOTE_") }) {
			t.Errorf("env %q", env)
		}
		out.Write([]byte("Termote 2.40.0 is installed\n"))
		return func() error { return failed }, nil
	}
	return td, &ran
}

// After the installer, the app starts the new install (here it already
// answers, so nothing more runs) and the page reads it as done.
func TestInstall(t *testing.T) {
	td, ran := newInstallDesktop(t, nil)
	tg := core.WSLTarget("Other") // not the current target: no check, no refresh
	if !td.installs.Begin(tg) {
		t.Fatal("Begin")
	}
	td.install(tg)
	st := td.installs.Status(tg)
	if st.State != core.InstallDone || st.Lines[0] != "Termote 2.40.0 is installed" {
		t.Fatalf("%+v", st)
	}
	if len(*ran) == 0 || !slices.Contains((*ran)[0], "status") {
		t.Fatalf("the start read no status: %q", *ran)
	}
	if op := td.servers.Op(tg); op.State != core.OpIdle {
		t.Fatalf("the server page keeps the start: %+v", op)
	}
}

// An installer that fails starts nothing.
func TestInstallFails(t *testing.T) {
	td, ran := newInstallDesktop(t, io.ErrUnexpectedEOF)
	tg := core.WSLTarget("Other")
	td.installs.Begin(tg)
	td.install(tg)
	if st := td.installs.Status(tg); st.State != core.InstallFailed || st.Installed {
		t.Fatalf("%+v", st)
	}
	if len(*ran) != 0 {
		t.Fatalf("ran %q", *ran)
	}
}

// The page reads the current target's install; without a target, nothing.
// The offline page's Install is refused without a target, while another
// kind of operation holds the target, and while an install is asked.
func TestInstallFromPageRefused(t *testing.T) {
	td, _ := newInstallDesktop(t, nil)
	cur := td.current().Target
	if !td.isCurrent(cur) || td.isCurrent(core.WSLTarget("Other")) {
		t.Fatal("isCurrent")
	}
	td.installs.Begin(cur)
	if st := td.installStatus(); st.State != core.InstallConfirming {
		t.Fatalf("%+v", st)
	}
	if td.startInstallFromPage(context.Background()) {
		t.Fatal("a second install while one is asked")
	}
	td.installs.Cancel(cur)
	hold, _ := td.gate.Hold(cur.ID, core.OpServer, 0)
	if td.startInstallFromPage(context.Background()) {
		t.Fatal("install while the server starts")
	}
	hold.Release()
	if td.gate.Busy(cur.ID) != "" {
		t.Fatal("a refused install holds the target")
	}
	td.backend = nil
	if td.startInstallFromPage(context.Background()) || td.isCurrent(cur) {
		t.Fatal("install without a target")
	}
	if st := td.installStatus(); st.State != core.InstallIdle || st.Target != "" {
		t.Fatalf("%+v", st)
	}
}

// After the install, a target with more than one backend asks which; Cancel
// starts nothing, and the install's page says it did not start.
func TestInstallMuxChoice(t *testing.T) {
	dry := `{"command":"start","port":7680,"mux":"tmux","availableMuxes":["tmux","hc"]}`
	for _, c := range []struct {
		answer int
		want   []string
		state  string
	}{
		// The server never answers here: the start that ran ends failed.
		{1, []string{"start --web=false --mux=hc"}, core.InstallFailed},
		{2, nil, core.InstallFailed},
	} {
		td, starts, asked := newFirstStartDesktop(t, dry, c.answer)
		td.installs = core.NewInstalls()
		td.installs.Spawn = func(_, _ []string, _ *os.File, _ io.Writer) (func() error, error) {
			return func() error { return nil }, nil
		}
		tg := core.WSLTarget("Other")
		td.installs.Begin(tg)
		td.install(tg)
		if len(*asked) != 1 || len((*asked)[0].buttons) != 3 || !slices.Equal(*starts, c.want) {
			t.Fatalf("answer %d: asked %+v, starts %q", c.answer, *asked, *starts)
		}
		if st := td.installs.Status(tg); st.State != c.state || !st.Installed {
			t.Fatalf("answer %d: %+v", c.answer, st)
		}
	}
}
