package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

func newServerDesktop(t *testing.T) *testDesktop {
	td := newTestDesktop(t)
	td.gate = core.NewOpGate()
	td.servers = &core.ServerControl{
		Run: func(context.Context, []string) ([]byte, error) {
			return []byte(`{"running":true,"status":"ok","version":"2.40.0"}`), nil
		},
	}
	return td
}

// The page reads the current target's status with the kind of operation
// holding it; without a target, nothing.
func TestServerInfo(t *testing.T) {
	td := newServerDesktop(t)
	hold, _ := td.gate.Hold(td.current().Target.ID, core.OpWeb, 0)
	info, err := td.serverInfo(context.Background())
	if err != nil || !info.Running || info.Version != "2.40.0" || info.Busy != core.OpWeb {
		t.Fatalf("info %+v %v", info, err)
	}
	hold.Release()
	if op := td.serverOp(); op.State != core.OpIdle {
		t.Fatalf("op %+v", op)
	}
	td.backend = nil
	if _, err := td.serverInfo(context.Background()); !errors.Is(err, errNoTarget) {
		t.Fatalf("no target: %v", err)
	}
	if op := td.serverOp(); op != (core.ServerOpStatus{}) {
		t.Fatalf("no target op %+v", op)
	}
	if _, err := td.serverAction(context.Background(), core.ActionStart); !errors.Is(err, errNoTarget) {
		t.Fatalf("no target action: %v", err)
	}
	if td.startServerFromPage(context.Background(), core.OfflineChoice{}) {
		t.Fatal("started without a target")
	}
}

// An action while another kind of operation holds the target is refused
// before anything is asked or run.
func TestServerActionBusy(t *testing.T) {
	td := newServerDesktop(t)
	hold, _ := td.gate.Hold(td.current().Target.ID, core.OpUpdate, 0)
	defer hold.Release()
	if _, err := td.serverAction(context.Background(), core.ActionStop); !core.IsBusy(err) {
		t.Fatalf("stop under an update: %v", err)
	}
	if td.startServerFromPage(context.Background(), core.OfflineChoice{}) {
		t.Fatal("start from the page under an update")
	}
}

// A failed action, or one of a target the user left, leaves the window
// where it is (refresh would need the app: it must not run).
func TestAfterServerActionStays(t *testing.T) {
	td := newServerDesktop(t)
	td.afterServerAction(td.current().Target, core.ActionStop, errors.New("failed"))
	td.afterServerAction(core.WSLTarget("Other"), core.ActionStop, nil)
}

// newFirstStartDesktop is a desktop whose target was never started; its
// dry run prints dry. It keeps the start commands the app runs, and each
// question it shows answers with answer (the index of a button). Its
// target is a WSL distro, so the backends are Linux's anywhere. The server
// never answers after a start, so the start ends failed and nothing
// refreshes (refresh would need the app).
func newFirstStartDesktop(t *testing.T, dry string, answer int) (*testDesktop, *[]string, *[]question) {
	td := newServerDesktop(t)
	// A WSL distro runs Linux on every OS running the test.
	td.backend = &core.Backend{Target: core.WSLTarget("Ubuntu")}
	var mu sync.Mutex
	var starts []string
	var asked []question
	run := func(_ context.Context, argv, _ []string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case slices.Contains(argv, "status"):
			return []byte(`{"running":false,"status":"not running"}`), &core.CommandError{}
		case slices.Contains(argv, "--dry-run"):
			return []byte(dry), nil
		case slices.Contains(argv, "start"):
			i := slices.Index(argv, "start")
			starts = append(starts, strings.Join(argv[i:], " "))
			return nil, nil
		}
		return nil, errors.New("unknown")
	}
	td.servers.Run = func(ctx context.Context, argv []string) ([]byte, error) { return run(ctx, argv, nil) }
	td.servers.RunEnv = run
	td.servers.Wait, td.servers.Poll = 20*time.Millisecond, time.Millisecond
	origShow, origMax := showQuestion, maxButtons
	t.Cleanup(func() { showQuestion, maxButtons = origShow, origMax })
	maxButtons = func() int { return 5 }
	showQuestion = func(_ *desktop, _ context.Context, q question) int {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, q)
		return answer
	}
	return td, &starts, &asked
}

// waitStarts waits until the start the page asked for ran (it runs in the
// background): its hold is released once it ended.
func waitStarts(t *testing.T, td *testDesktop, starts *[]string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for td.gate.Busy(td.current().Target.ID) != "" {
		if time.Now().After(deadline) {
			t.Fatalf("starts %q", *starts)
		}
		time.Sleep(time.Millisecond)
	}
}

// The first start asks which backend when the target runs more than one:
// a button each, the dry run's pick the default, Cancel last.
func TestStartServerFromPageMuxChoice(t *testing.T) {
	dry := `{"command":"start","port":7680,"mux":"herdr","availableMuxes":["tmux","herdr","zellij"]}`
	td, starts, asked := newFirstStartDesktop(t, dry, 0)
	if !td.startServerFromPage(context.Background(), core.OfflineChoice{}) {
		t.Fatal("not started")
	}
	waitStarts(t, td, starts)
	if len(*asked) != 1 || !slices.Equal((*asked)[0].buttons[:3], []string{"Herdr", "tmux", "Zellij"}) ||
		(*asked)[0].def != 0 || (*asked)[0].cancel != 3 || len((*asked)[0].buttons) != 4 {
		t.Fatalf("asked %+v", *asked)
	}
	if !slices.Equal(*starts, []string{"start --web=false --mux=herdr"}) {
		t.Fatalf("starts %q", *starts)
	}

	// Cancel starts nothing and lets the target go.
	td, starts, _ = newFirstStartDesktop(t, dry, 3)
	if td.startServerFromPage(context.Background(), core.OfflineChoice{}) || len(*starts) != 0 || td.gate.Busy(td.current().Target.ID) != "" {
		t.Fatalf("cancelled: %q", *starts)
	}
	// No answer (the dialog went away) is Cancel too.
	td, starts, _ = newFirstStartDesktop(t, dry, -1)
	if td.startServerFromPage(context.Background(), core.OfflineChoice{}) || len(*starts) != 0 {
		t.Fatalf("no answer: %q", *starts)
	}
}

// With one backend, or none the CLI lists (an older Termote), the page
// asks the confirmation it always did; a platform that shows two buttons
// at most asks it too, and starts with the dry run's pick.
func TestStartServerFromPageConfirm(t *testing.T) {
	for _, c := range []struct {
		name, dry string
		max       int
		want      string
	}{
		{"one", `{"command":"start","port":7680,"mux":"zellij","availableMuxes":["zellij"]}`, 5, "start --web=false --mux=zellij"},
		{"old", `{"command":"start","port":7680,"mux":"tmux"}`, 5, "start --web=false"},
		{"two buttons", `{"command":"start","port":7680,"mux":"herdr","availableMuxes":["tmux","herdr"]}`, 2, "start --web=false --mux=herdr"},
		// macOS keeps 4 buttons: four backends and Cancel do not fit.
		{"four of four", `{"command":"start","port":7680,"mux":"tmux","availableMuxes":["tmux","herdr","zellij","hc"]}`, 4, "start --web=false --mux=tmux"},
	} {
		t.Run(c.name, func(t *testing.T) {
			td, starts, asked := newFirstStartDesktop(t, c.dry, 0)
			maxButtons = func() int { return c.max }
			if !td.startServerFromPage(context.Background(), core.OfflineChoice{}) {
				t.Fatal("not started")
			}
			waitStarts(t, td, starts)
			if len(*asked) != 1 || len((*asked)[0].buttons) != 2 || (*asked)[0].title != td.tr("server.title.start") {
				t.Fatalf("asked %+v", *asked)
			}
			if !slices.Equal(*starts, []string{c.want}) {
				t.Fatalf("starts %q", *starts)
			}
			// Cancel of the confirmation starts nothing.
			td, starts, _ = newFirstStartDesktop(t, c.dry, 1)
			maxButtons = func() int { return c.max }
			if td.startServerFromPage(context.Background(), core.OfflineChoice{}) || len(*starts) != 0 {
				t.Fatalf("cancelled: %q", *starts)
			}
		})
	}
}

// A link that names the backend asks once and starts with it: no choice in
// a dialog, no dry run.
func TestStartServerWithBackend(t *testing.T) {
	dry := `{"mux":"tmux","availableMuxes":["tmux","herdr"]}`
	td, starts, asked := newFirstStartDesktop(t, dry, 0)
	failed := ""
	td.servers.Failed = func(tg core.Target) { failed = tg.ID + " " + td.servers.Op(tg).State }
	if !td.startServerFromPage(context.Background(), core.OfflineChoice{Mux: "herdr"}) {
		t.Fatal("not started")
	}
	waitStarts(t, td, starts)
	if len(*asked) != 1 || len((*asked)[0].buttons) != 2 || !strings.Contains((*asked)[0].message, "Herdr") ||
		!slices.Equal(*starts, []string{"start --web=false --mux=herdr"}) {
		t.Fatalf("asked %+v, starts %q", *asked, *starts)
	}
	// The server never answers: told before the page shows the failure.
	if op := td.serverOp(); failed != "wsl:Ubuntu "+core.OpRunning || op.Mux != "herdr" || op.State != core.OpFailed {
		t.Fatalf("%q %+v", failed, op)
	}
	td, starts, _ = newFirstStartDesktop(t, dry, 1)
	if td.startServerFromPage(context.Background(), core.OfflineChoice{Mux: "herdr"}) || len(*starts) != 0 {
		t.Fatalf("no: %q", *starts)
	}
}
