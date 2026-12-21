package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// planWebOff turns web access off with LAN when the options say LAN is on,
// gives no plan for a Termote before --dry-run (plain --web=false), and
// keeps any other failure to read the options: plain --web=false would be
// refused for the LAN it could not see.
func TestPlanWebOff(t *testing.T) {
	target := core.WSLTarget("Ubuntu")
	plan := func(run core.EnvRunner) webOffPlan {
		d := &desktop{startOpts: &core.StartOptions{RunEnv: run}}
		return d.planWebOff(context.Background(), target)
	}
	answer := func(lan bool) core.EnvRunner {
		return func(_ context.Context, argv, _ []string) ([]byte, error) {
			web := !strings.Contains(strings.Join(argv, " "), "--web=false")
			on := lan && web
			return []byte(`{"command":"restart","port":7682,"web":` + boolJSON(web) + `,"lan":` + boolJSON(on) +
				`,"mux":"herdr","hasService":true}`), nil
		}
	}

	if p := plan(answer(true)); !p.ok || p.err != nil || !p.info.LAN || !strings.Contains(strings.Join(p.p.Flags, " "), "--lan=false") {
		t.Fatalf("LAN on: %+v", p)
	}
	if p := plan(answer(false)); p.ok || p.err != nil {
		t.Fatalf("nothing beyond this computer: %+v", p)
	}
	old := func(context.Context, []string, []string) ([]byte, error) {
		return nil, &core.CommandError{Message: "flag provided but not defined: -dry-run"}
	}
	if p := plan(old); p.ok || p.err != nil {
		t.Fatalf("old Termote: %+v", p)
	}
	failed := func(context.Context, []string, []string) ([]byte, error) {
		return nil, &core.CommandError{Message: "Build failed", Stderr: "[ERROR] Build failed\n", Err: errors.New("exit status 1")}
	}
	if p := plan(failed); p.ok || p.err == nil || !strings.Contains(p.err.Error(), "Build failed") {
		t.Fatalf("read failed: %+v", p)
	}
}

func boolJSON(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
