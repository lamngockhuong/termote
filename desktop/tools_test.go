package main

import (
	"context"
	"errors"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Without a target nothing runs; a change while another kind of operation
// holds the target is refused before anything is asked or run.
func TestToolsAPIGate(t *testing.T) {
	td := newServerDesktop(t)
	ran := 0
	run := func(context.Context, []string) ([]byte, error) { ran++; return []byte(`{}`), nil }
	td.machines, td.logs, td.skills = &core.Machines{Run: run}, &core.Logs{Run: run}, &core.Skills{Run: run}
	api := td.toolsAPI()
	hold, _ := td.gate.Hold(td.current().Target.ID, core.OpUpdate, 0)
	if _, err := api.ScanMachine(context.Background(), "box"); !core.IsBusy(err) {
		t.Fatalf("scan under an update: %v", err)
	}
	if _, err := api.CheckMachine(context.Background(), true); !core.IsBusy(err) {
		t.Fatalf("check: %v", err)
	}
	if _, err := api.AddMachine(context.Background(), ""); !core.IsBusy(err) {
		t.Fatalf("add: %v", err)
	}
	if _, err := api.RemoveMachine(context.Background(), "0123456789abcdef"); !core.IsBusy(err) {
		t.Fatalf("remove: %v", err)
	}
	if _, err := api.CleanLogs(context.Background()); !core.IsBusy(err) {
		t.Fatalf("clean: %v", err)
	}
	if _, err := api.ChangeSkill(context.Background(), core.SkillsRequest{Agent: "claude", Action: "install"}); !core.IsBusy(err) {
		t.Fatalf("skill: %v", err)
	}
	if ran != 0 {
		t.Fatalf("ran %d", ran)
	}
	hold.Release()
	// Reads run while nothing holds it; the add in progress is forgotten.
	if _, err := api.Machines(context.Background()); err != nil {
		t.Fatalf("list: %v", err)
	}
	if c, err := api.CheckMachine(context.Background(), true); err != nil || c.Asked {
		t.Fatalf("cancel: %+v %v", c, err)
	}
	if _, err := api.Skills(context.Background()); err != nil {
		t.Fatalf("skills: %v", err)
	}
	td.backend = nil
	if _, err := api.Machines(context.Background()); !errors.Is(err, errNoTarget) {
		t.Fatalf("no target: %v", err)
	}
	if _, err := api.Logs(context.Background(), "server", 50); !errors.Is(err, errNoTarget) {
		t.Fatalf("no target logs: %v", err)
	}
	if _, err := api.UserKey(context.Background(), false); !errors.Is(err, errNoTarget) {
		t.Fatalf("no target key: %v", err)
	}
}
