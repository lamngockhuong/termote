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

// Agents go along only by a button of their own, or a question of their own
// where the dialog shows too few buttons.
func TestSwitchBackendAgents(t *testing.T) {
	td := newTestDesktop(t)
	oldShow, oldMax := showQuestion, maxButtons
	t.Cleanup(func() { showQuestion, maxButtons = oldShow, oldMax })
	var asked []question
	var press []int
	showQuestion = func(_ *desktop, _ context.Context, q question) int {
		asked = append(asked, q)
		return press[len(asked)-1]
	}
	for _, c := range []struct {
		n, max     int
		press      []int
		agents, ok bool
	}{
		{0, 3, []int{0}, false, true},
		{0, 3, []int{1}, false, false},
		{2, 3, []int{0}, false, true},
		{2, 3, []int{1}, true, true},
		{2, 3, []int{2}, false, false},
		{2, 3, []int{-1}, false, false},
		{2, 2, []int{1}, false, false},
		{2, 2, []int{0, 0}, true, true},
		{2, 2, []int{0, 1}, false, true},
		{2, 2, []int{0, -1}, false, true},
	} {
		asked, press = nil, c.press
		maxButtons = func() int { return c.max }
		agents, ok := td.askSwitch(context.Background(), "m", "Move", c.n)
		if agents != c.agents || ok != c.ok || len(asked) != len(c.press) {
			t.Errorf("%+v: %v %v, asked %d", c, agents, ok, len(asked))
		}
		for _, q := range asked {
			if q.def == 0 || q.cancel == 0 {
				t.Errorf("%+v: a yes is the default: %+v", c, q)
			}
		}
	}
}
