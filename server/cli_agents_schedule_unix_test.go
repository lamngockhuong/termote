//go:build !windows

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentsScheduleCommands(t *testing.T) {
	tc, dir := socketCLI(t)
	shortConfirm(t)
	f := newAgentsFake(t, lines(0, 1))
	agent := startAgentsServerWith(t, tc, dir, f, nil)
	stubUnattended(t, true)
	if agent.schedules == nil {
		t.Fatal("no schedules on a native server")
	}
	proposal := `{"title":"Nightly","cron":"0 3 * * *","timezone":"UTC","prompt":"update the dependencies","run":{"kind":"claude","branch":"deps"}}`
	// A workspace whose repository the server does not know is refused
	if err := tc.dispatch("agents", []string{"schedule", "propose", "--workspace", "$1", proposal}); err == nil ||
		!strings.Contains(err.Error(), "schedule_no_repo") && !strings.Contains(err.Error(), "git repository") {
		t.Fatalf("no repo: %v", err)
	}
	fr := &fakeRepos{repos: map[string]gitRepoInfo{"/src/web": {Top: "/src/web"}}}
	agent.nester = newTestNester(fr.lookup)
	snap, _ := peekSnapshot(t.Context(), f)
	agent.activity.observe(agent.activity.begin(), snap)
	for range 200 {
		if agent.workspaceMainRepo("$1") != "" {
			break
		}
		settle()
	}
	for _, args := range [][]string{
		{"schedule"},
		{"schedule", "run"},
		{"schedule", "propose"},
		{"schedule", "propose", `{"title":"x","enabled":true}`},
		{"schedule", "propose", `{"title":"x","what":1}`},
		{"schedule", "list", "extra"},
	} {
		if err := tc.dispatch("agents", args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"schedule", "propose", "--workspace", "$1", proposal}); err != nil {
		t.Fatalf("propose: %v (%s)", err, tc.stderr)
	}
	if !strings.Contains(tc.stdout.String(), "Plan > Schedules") {
		t.Errorf("propose said %s", tc.stdout)
	}
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"schedule", "list", "--json"}); err != nil {
		t.Fatalf("list: %v (%s)", err, tc.stderr)
	}
	var l schedulesListing
	if err := json.Unmarshal(tc.stdout.Bytes(), &l); err != nil {
		t.Fatalf("%v: %s", err, tc.stdout)
	}
	if len(l.Schedules) != 0 || len(l.Proposals) != 1 || l.Proposals[0].RepoLabel != "web" || l.Proposals[0].Run.Branch != "deps" {
		t.Fatalf("listing %+v", l)
	}
	// A workspace named by its name, as by its id; an unknown name is refused
	name := ""
	for _, g := range snap.Groups {
		if g.ID == "$1" {
			name = g.Name
		}
	}
	if name == "" || name == "$1" {
		t.Fatalf("workspace name %q", name)
	}
	if err := tc.dispatch("agents", []string{"schedule", "propose", "--workspace", name, proposal}); err != nil {
		t.Errorf("propose by name %q: %v", name, err)
	}
	if err := tc.dispatch("agents", []string{"schedule", "propose", "--workspace", "no-such-workspace", proposal}); err == nil {
		t.Error("an unknown name was taken")
	}
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"schedule", "list"}); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "No schedules") || !strings.Contains(out, "1 proposal(s)") ||
		!strings.Contains(out, l.Proposals[0].ID+"  Nightly") || !strings.Contains(out, "0 pull request trigger(s) on, 0 proposed;") {
		t.Errorf("list:\n%s", out)
	}
	// Proposals not read (an older server sends none) are not said to be none
	kept := agent.prProposals
	agent.prProposals = nil
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"schedule", "list"}); err != nil || !strings.Contains(tc.stdout.String(), "0 pull request trigger(s) on;") {
		t.Errorf("without proposals: %v\n%s", err, tc.stdout.String())
	}
	agent.prProposals = kept
	tc.stdout.Reset()
	// A schedule the user made shows in the table
	if err := agent.schedules.change(func(sf *scheduleFile) error {
		sf.Schedules = append(sf.Schedules, schedule{ID: "00000000000000aa", Title: "Weekly", Cron: "0 9 * * 1", Timezone: "UTC",
			RepoLabel: "web", Enabled: true, Keep: 5, Run: jobRun{Kind: "claude"}, Missed: &scheduleMissed{Count: 2, Reason: missedLate}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tc.stdout.Reset()
	if err := tc.dispatch("agents", []string{"schedule", "ls"}); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String(); !strings.Contains(out, "Weekly") || !strings.Contains(out, "2 (late)") || !strings.Contains(out, "0 9 * * 1") {
		t.Errorf("list:\n%s", out)
	}
}
