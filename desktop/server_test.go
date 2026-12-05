package main

import (
	"context"
	"errors"
	"testing"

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
	if td.startServerFromPage(context.Background()) {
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
	if td.startServerFromPage(context.Background()) {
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
