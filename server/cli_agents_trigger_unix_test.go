//go:build !windows

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

const triggerProposal = `{"title":"Reviews","authors":["alice"],"base":"main","prompt":"termote agents list {pr} & <b>","run":{"kind":"claude"}}`

// The orchestrator here proposes a trigger on a machine; it makes none, and
// what the machine sent is written as it is.
func TestAgentsTriggerOnMachine(t *testing.T) {
	m, f := newScheduleMachine(t)
	gitRun(t, m.repo, "remote", "add", "origin", "https://github.com/o/r.git")
	f.reply(baseMainArgs, fakeGhReply{Out: "refs/heads/main"})
	tc := cliOn(t, m.h)
	if code, out := onMachineRun(t, tc, "--machine", "Box", "trigger", "propose", triggerProposal); code != 2 || !strings.Contains(out, "--workspace") {
		t.Errorf("without a workspace = %d %s", code, out)
	}
	code, out := onMachineRun(t, tc, "--machine", "Box", "trigger", "propose", "--workspace", "$1", triggerProposal)
	if code != 0 || !strings.Contains(out, "open machine Box in Termote") || !strings.Contains(out, "Plan > Pull request triggers") {
		t.Fatalf("propose = %d %s", code, out)
	}
	props, err := m.machine.prProposals.list()
	if err != nil || len(props) != 1 || props[0].From != originKey(m.main.instanceID) || props[0].Pane != nil || props[0].Repo != m.repo {
		t.Fatalf("on the machine: %+v %v", props, err)
	}
	if made, _, _ := m.machine.schedules.triggers(); len(made) != 0 {
		t.Errorf("triggers made %+v", made)
	}
	if here, _ := m.main.prProposals.list(); len(here) != 0 {
		t.Errorf("proposed here %+v", here)
	}
	var l triggersListing
	code, out = onMachineRun(t, tc, "--machine", "Box", "trigger", "list", "--json")
	if code != 0 || json.Unmarshal([]byte(out), &l) != nil || l.Machine == nil || l.Machine.ID != m.id || len(l.Proposals) != 1 ||
		l.Proposals[0].Prompt != "termote agents list {pr} & <b>" {
		t.Errorf("list --json = %d %s", code, out)
	}
	code, out = onMachineRun(t, tc, "--machine", "Box", "trigger", "list")
	for _, want := range []string{"Machine Box (" + m.id + ")", "No pull request triggers", "1 proposal(s)", props[0].ID + "  Reviews"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("list = %d, no %q in %s", code, want, out)
		}
	}
	if _, out = onMachineRun(t, tc, "--machine", "Box", "schedule", "list"); !strings.Contains(out, "0 pull request trigger(s) on, 1 proposed") {
		t.Errorf("schedule list %s", out)
	}
	// Refused at once, with the server's code
	bad := strings.Replace(triggerProposal, "{pr}", "{title}", 1)
	if code, out = onMachineRun(t, tc, "--machine", "Box", "trigger", "propose", "--workspace", "$1", bad); code == 0 || !strings.Contains(out, "pr_trigger_placeholder") {
		t.Errorf("a bad prompt = %d %s", code, out)
	}
}

func TestAgentsTriggerCommands(t *testing.T) {
	m, f := newScheduleMachine(t)
	gitRun(t, m.repo, "remote", "add", "origin", "https://github.com/o/r.git")
	f.reply(baseMainArgs, fakeGhReply{Out: "refs/heads/main"})
	tc := m.cli
	for _, args := range [][]string{
		{"trigger"}, {"trigger", "run"}, {"trigger", "propose"}, {"trigger", "propose", "--what"}, {"trigger", "propose", `{"title":"x","enabled":true}`},
		{"trigger", "propose", `{"title":"x","what":1}`}, {"trigger", "propose", "--workspace", "$1", triggerProposal + " {}"},
		{"trigger", "propose", "--workspace", "$1", triggerProposal + " x"}, {"schedule", "propose", "--workspace", "$1", `{"title":"x"} {}`}, {"trigger", "propose", "--workspace", "no-such", triggerProposal},
		{"trigger", "list", "extra"}, {"trigger", "list", "--what"},
	} {
		if err := tc.dispatch("agents", args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
	tc.in = bufio.NewReader(strings.NewReader(triggerProposal))
	if code, out := onMachineRun(t, tc, "trigger", "propose", "--workspace", "$1", "-"); code != 0 || !strings.Contains(out, "to open Termote and save it") {
		t.Fatalf("propose = %d %s", code, out)
	}
	if err := m.machine.schedules.change(func(sf *scheduleFile) error {
		sf.Triggers = append(sf.Triggers,
			prTrigger{ID: "00000000000000aa", Title: "On it", Enabled: true, Base: "main", Repo: m.repo, RepoLabel: "r", Authors: []prAuthor{{ID: 1, Login: "bob"}}, Reviewers: []prAuthor{{ID: 2, Login: "carol"}, {ID: 3, Login: "dan"}}, Run: jobRun{Kind: "claude"}},
			prTrigger{ID: "00000000000000bb", Title: "Off", Base: "dev", Repo: m.repo, Error: "gh_failed", Run: jobRun{Kind: "claude"}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	code, out := onMachineRun(t, tc, "trigger", "ls")
	for _, want := range []string{`On it +r +main +bob +carol,dan +yes`, `Off +\S* *dev +- +no .*gh_failed`, `1 proposal\(s\)`} {
		if code != 0 || !regexp.MustCompile(want).MatchString(out) {
			t.Errorf("list = %d, no %q in %s", code, want, out)
		}
	}
	m.machine.prProposals = nil
	if _, out = onMachineRun(t, tc, "trigger", "list"); !strings.Contains(out, "proposed triggers were not read") {
		t.Errorf("without proposals %s", out)
	}
}

// An older machine is named with the command that updates it; a proposal
// that may have gone through is looked for before it is sent again.
func TestAgentsTriggerOnOlderMachine(t *testing.T) {
	refused, status := "", http.StatusNotFound
	tc := cliOn(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/mux/machines":
			jsonOK(w, map[string]any{"machines": []MachineInfo{{ID: "0123456789abcdef", Label: "Box"}}})
		case strings.HasSuffix(r.URL.Path, "/snapshot"):
			jsonOK(w, Snapshot{Groups: []Group{{ID: "$1", Name: "web"}}})
		case refused == "":
			jsonError(w, "not found", status)
		default:
			jsonErrorCode(w, refused, "refused", status)
		}
	}))
	propose := []string{"--machine", "Box", "trigger", "propose", "--workspace", "web", triggerProposal}
	for _, code := range []string{"", "machine_forbidden"} {
		if refused = code; code != "" {
			status = http.StatusForbidden
		}
		if code, out := onMachineRun(t, tc, propose...); code != 1 || !strings.Contains(out, "termote machine update Box") {
			t.Errorf("%q = %d %s", refused, code, out)
		}
	}
	refused, status = "machine_maybe_sent", http.StatusBadGateway
	if code, out := onMachineRun(t, tc, propose...); code != 1 || !strings.Contains(out, "before proposing it again: termote agents --machine Box trigger list") {
		t.Errorf("maybe sent = %d %s", code, out)
	}
}

// A proposal with reviewers goes where only a server that knows them takes it,
// here and on a machine; an older one keeps nothing.
func TestAgentsTriggerReviewers(t *testing.T) {
	m, f := newScheduleMachine(t)
	gitRun(t, m.repo, "remote", "add", "origin", "https://github.com/o/r.git")
	f.reply(baseMainArgs, fakeGhReply{Out: "refs/heads/main"})
	tc := cliOn(t, m.h)
	asked := strings.Replace(triggerProposal, `"base"`, `"reviewers":["bob"],"base"`, 1)
	on := []string{"--machine", "Box", "trigger", "propose", "--workspace", "$1"}
	if code, out := onMachineRun(t, tc, append(on, asked)...); code != 0 {
		t.Fatalf("propose = %d %s", code, out)
	}
	var l triggersListing
	code, out := onMachineRun(t, tc, "--machine", "Box", "trigger", "list", "--json")
	if code != 0 || json.Unmarshal([]byte(out), &l) != nil || len(l.Proposals) != 1 || len(l.Proposals[0].Reviewers) != 1 || l.Proposals[0].Reviewers[0] != "bob" {
		t.Errorf("list --json = %d %s", code, out)
	}
	// Refused by a server that knows them: its own words
	if code, out = onMachineRun(t, tc, append(on, strings.Replace(asked, "bob", "o/team", 1))...); code == 0 || !strings.Contains(out, "never a team") {
		t.Errorf("a team = %d %s", code, out)
	}

	var status int
	var posted []string
	old := cliOn(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/mux/machines":
			jsonOK(w, map[string]any{"machines": []MachineInfo{{ID: "0123456789abcdef", Label: "Box"}}})
		case strings.HasSuffix(r.URL.Path, "/snapshot"):
			jsonOK(w, Snapshot{Groups: []Group{{ID: "$1", Name: "web"}}})
		case strings.HasSuffix(r.URL.Path, "/pr-trigger-proposals"):
			jsonOK(w, map[string]any{"id": "00000000000000aa"})
		default:
			jsonError(w, "no", status)
		}
		if r.Method == http.MethodPost {
			posted = append(posted, r.URL.Path)
		}
	}))
	for _, status = range []int{http.StatusMethodNotAllowed, http.StatusNotFound} {
		for want, args := range map[string][]string{
			"termote machine update Box": {"--machine", "Box", "trigger", "propose", "--workspace", "web", asked},
			"termote restart":            {"trigger", "propose", "--workspace", "web", asked},
		} {
			if code, out := onMachineRun(t, old, args...); code != 1 || !strings.Contains(out, "nothing was proposed") || !strings.Contains(out, want) {
				t.Errorf("%d %q = %d %s", status, want, code, out)
			}
		}
	}
	// No answer at all
	gone := cliOn(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			panic(http.ErrAbortHandler)
		}
		jsonOK(w, Snapshot{Groups: []Group{{ID: "$1", Name: "web"}}})
	}))
	if code, out := onMachineRun(t, gone, "trigger", "propose", "--workspace", "web", asked); code != 1 || strings.Contains(out, "Proposed") {
		t.Errorf("no answer = %d %s", code, out)
	}
	for _, p := range posted {
		if !strings.HasSuffix(p, "/pr-trigger-proposals/reviewers") {
			t.Errorf("posted to %s", p)
		}
	}
}

// The proposal the guide shows is one the server takes.
func TestAgentGuideTriggerProposal(t *testing.T) {
	m := regexp.MustCompile(`trigger propose '(\{.*\})'`).FindStringSubmatch(agentGuide)
	if m == nil {
		t.Fatal("the guide shows no trigger proposal")
	}
	var in prTriggerInput
	dec := json.NewDecoder(strings.NewReader(strings.ReplaceAll(m[1], "<login>", "alice")))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		t.Fatal(err)
	}
	if _, err := checkPRTriggerInput(in); err != nil {
		t.Errorf("refused: %v", err)
	}
}
