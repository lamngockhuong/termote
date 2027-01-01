package main

import (
	"context"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// Nothing moves without the user's yes, nor while another operation holds
// the target.
func TestSwitchBackend(t *testing.T) {
	connected := make(chan struct{}, 4)
	td := newStartingHarness(t, func(context.Context, *core.Backend) (string, error) {
		connected <- struct{}{}
		return "2.60.0", nil
	})
	td.backend = newReachableBackend(t, core.NativeTarget(""))
	td.gate = core.NewOpGate()
	td.servers = &core.ServerControl{}
	var ran []string
	td.servers.RunEnv = func(_ context.Context, argv, _ []string) ([]byte, error) {
		cmd := strings.Join(argv, " ")
		ran = append(ran, cmd[strings.Index(cmd, "backend "):])
		if strings.Contains(cmd, "backend list") {
			return []byte(`{"saved":"tmux","switch":{"to":["hc"]}}`), nil
		}
		return []byte(`{"ok":true,"backend":"hc","from":"tmux"}`), nil
	}
	old := showQuestion
	t.Cleanup(func() { showQuestion = old })
	press, asked := 1, question{}
	showQuestion = func(_ *desktop, _ context.Context, q question) int { asked = q; return press }
	ctx := context.Background()

	if o := td.backendOffer(ctx); len(o.To) != 1 {
		t.Fatalf("offer %+v", o)
	}
	ran = nil
	a, err := td.switchBackend(ctx, "hc")
	if err != nil || a.State != core.SwitchCancelled || len(ran) != 2 || strings.Contains(strings.Join(ran, " "), "--yes") {
		t.Fatalf("cancel: %+v %v %q", a, err, ran)
	}
	if asked.def != 1 || !strings.Contains(asked.message, "every connected device drops") {
		t.Errorf("asked %+v", asked)
	}
	press = 0
	if a, err = td.switchBackend(ctx, "hc"); err != nil || a.State != core.SwitchDone || ran[len(ran)-1] != "backend switch hc --yes --json" {
		t.Fatalf("yes: %+v %v %q", a, err, ran)
	}
	// The app connects again after a move.
	<-connected
	td.bg.Wait()
	hold, _ := td.gate.Hold(td.current().Target.ID, core.OpOptions, 0)
	defer hold.Release()
	n := len(ran)
	if _, err = td.switchBackend(ctx, "hc"); !core.IsBusy(err) || len(ran) != n {
		t.Errorf("busy: %v %q", err, ran[n:])
	}
}
