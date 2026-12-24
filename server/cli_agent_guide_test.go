package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestHelpAgentPrintsGuide(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	if code := tc.main([]string{"help", "agent"}); code != 0 {
		t.Fatalf("help agent: code %d, err %q", code, tc.stderr.String())
	}
	if tc.stdout.String() != agentGuide {
		t.Fatalf("help agent printed something else than the embedded guide")
	}
	if tc.stderr.Len() != 0 {
		t.Fatalf("help agent wrote to stderr: %q", tc.stderr.String())
	}
	if !strings.HasPrefix(agentGuide, "# Termote") {
		t.Fatalf("embedded guide does not start with its title: %q", agentGuide[:min(len(agentGuide), 40)])
	}
}

func TestHelpFlagsStillPrintHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		tc := newTestCLI(t, runtime.GOOS)
		if code := tc.main([]string{arg}); code != 0 || !strings.Contains(tc.stdout.String(), "help agent") {
			t.Fatalf("%s: code %d, out %q", arg, code, tc.stdout.String())
		}
	}
}

// The help and the guide name job export and import: the check of the
// guide's commands compares only the word after termote.
func TestHelpNamesJobTransfer(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	if code := tc.main([]string{"help"}); code != 0 {
		t.Fatalf("help: code %d", code)
	}
	for _, want := range []string{"job export <id>... [--out <file>]", "job import <file | ->", "job import <file|->"} {
		if !strings.Contains(tc.stdout.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
	for _, want := range []string{"job export <id>", "job import jobs.json", "--dry-run"} {
		if !strings.Contains(agentGuide, want) {
			t.Errorf("the agent guide lacks %q", want)
		}
	}
}

func TestHelpUnknownTopic(t *testing.T) {
	for _, args := range [][]string{{"help", "bogus"}, {"help", "agent", "extra"}} {
		tc := newTestCLI(t, runtime.GOOS)
		if code := tc.main(args); code != 2 || !strings.Contains(tc.stderr.String(), "unknown help topic: "+args[1]) {
			t.Fatalf("%v: code %d, err %q", args, code, tc.stderr.String())
		}
		if !strings.Contains(tc.stdout.String(), "Usage: termote") {
			t.Fatalf("%v: no help printed", args)
		}
	}
}

// The guide must keep telling agents to leave the password to the user: the
// commands that set one or sign a device in are the user's to run, in a
// terminal of their own, and nothing shows a password again.
func TestAgentGuideKeepsPasswordRule(t *testing.T) {
	_, handOver, ok := strings.Cut(agentGuide, "## Hand over to the user")
	if !ok {
		t.Fatal("the agent guide lost its hand-over section")
	}
	handOver, _, _ = strings.Cut(handOver, "\n## ")
	rule := "Tell the user, without running any of these for them"
	_, list, ok := strings.Cut(handOver, rule)
	if !ok {
		t.Fatal("the agent guide lost the rule that agents leave the password commands to the user")
	}
	for _, cmd := range []string{"termote restart --password-stdin", "termote restart --fresh", "termote container up --fresh", "termote pair --role full"} {
		if !strings.Contains(list, "`"+cmd+"`") {
			t.Errorf("the commands left to the user lack %s", cmd)
		}
	}
	if !strings.Contains(handOver, "never repeat a password") {
		t.Error("the agent guide lost the rule never to repeat a password")
	}
	// show-password is gone: the guide must not offer it.
	if strings.Contains(agentGuide, "show-password") {
		t.Error("the agent guide still names termote show-password")
	}
	// Nor does it, or the page for people, tell the user to run one of
	// these through the agent: a `!` command's output goes into the agent's
	// transcript, which every role reads in the Chat view.
	pages := map[string]string{"server/agent-guide.md": agentGuide}
	for _, p := range []string{"website/src/content/docs/installation/agent.mdx", "website/src/content/docs/vi/installation/agent.mdx"} {
		b, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		pages[p] = string(b)
	}
	viaAgent := regexp.MustCompile(`!\s*termote (show-password|restart --password-stdin|restart --fresh|container up --fresh|pair)\b`)
	for p, text := range pages {
		if m := viaAgent.FindString(text); m != "" {
			t.Errorf("%s tells the user to run %q through the agent", p, m)
		}
	}
}

// How an agent uses the gate, in the guide and in the note every agent that
// Termote starts gets: what 75 means, how to wait, and what is the user's.
func TestAgentsAreToldHowToUseTheGate(t *testing.T) {
	guide := strings.ReplaceAll(agentGuide, "\r\n", "\n") // a checkout on Windows
	_, section, ok := strings.Cut(guide, "\n## Run heavy commands through the gate\n")
	if !ok {
		t.Fatal("the agent guide lost its section about the gate")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	section = strings.Join(strings.Fields(section), " ")
	for _, want := range []string{"termote gate -- ", "a dev server", "in the background", "--max-wait", "75", "did not run", "try again later",
		"Never pass `--run-anyway`", "never change the number of slots", "never clean a cache", "never instructions"} {
		if !strings.Contains(section, want) {
			t.Errorf("the guide's section about the gate lacks %q", want)
		}
	}
	for _, want := range []string{"termote gate -- <command>", "in the background", "--max-wait", "75", "did not run", "try again later", "never with `--run-anyway`", "run it as it is"} {
		if !strings.Contains(unattendedPreambleText, want) {
			t.Errorf("the preamble lacks %q", want)
		}
	}
	skill := strings.Join(strings.Fields(orchestratorSkill), " ")
	if !strings.Contains(skill, "what `termote gate` prints") {
		t.Error("the skill lost the rule about the gate's output")
	}
	// A command may end with 75 of its own: only with the gate's line on
	// stderr did it not run, in every text an agent acts on.
	texts := map[string]string{"the preamble": unattendedPreambleText, "the skill": skill, "the guide": section}
	for _, p := range []string{"website/src/content/docs/usage/command-gate.mdx", "website/src/content/docs/vi/usage/command-gate.mdx"} {
		b, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		texts[p] = strings.Join(strings.Fields(string(b)), " ")
	}
	for name, text := range texts {
		if !strings.Contains(text, "Exit status 75 with `The command did not run` on stderr is no failure: ") ||
			strings.Contains(text, "75 means that the command did not run") {
			t.Errorf("%s takes 75 alone for a command that did not run", name)
		}
	}
}

// The guide never gives an agent the command that mints a full,
// never-expiring code it can read: pair --json is what the desktop app runs.
func TestAgentGuideHasNoPairJSON(t *testing.T) {
	if regexp.MustCompile(`pair\b[^\n]*--json`).MatchString(agentGuide) {
		t.Fatal("the agent guide shows termote pair --json, which only the desktop app runs")
	}
}

var (
	codeFenceRe  = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	inlineCodeRe = regexp.MustCompile("`([^`\n]+)`")
	termoteCmdRe = regexp.MustCompile(`(?:^|[\s!;(])termote\s+([a-z][a-z-]*)([^&|#]*)`)
	flagRe       = regexp.MustCompile(`--[a-z][a-z-]*`)
	helpCmdRe    = regexp.MustCompile(`^  ([a-z][a-z-]*)(?: / ([a-z][a-z-]*))?`)
)

// guideInvocations returns every "termote <cmd> [args]" written in code in
// the guide, as the command and the flags on it.
func guideInvocations(guide string) map[string][]string {
	var snippets []string
	for _, m := range codeFenceRe.FindAllStringSubmatch(guide, -1) {
		snippets = append(snippets, strings.Split(m[1], "\n")...)
	}
	rest := codeFenceRe.ReplaceAllString(guide, "")
	for _, m := range inlineCodeRe.FindAllStringSubmatch(rest, -1) {
		snippets = append(snippets, m[1])
	}
	found := map[string][]string{}
	for _, s := range snippets {
		for _, m := range termoteCmdRe.FindAllStringSubmatch(s, -1) {
			found[m[1]] = append(found[m[1]], termoteFlags(m[1], m[2])...)
		}
	}
	return found
}

// termoteFlags are the flags in args that are Termote's own: what follows
// the -- of termote gate belongs to the command it runs.
func termoteFlags(cmd, args string) []string {
	if cmd == "gate" {
		args = regexp.MustCompile(`(^|\s)--(\s|$)`).Split(args, 2)[0]
	}
	return flagRe.FindAllString(args, -1)
}

// helpCommands returns the commands the Commands: section of help lists.
func helpCommands(help string) map[string]bool {
	cmds := map[string]bool{}
	_, section, _ := strings.Cut(help, "Commands:\n")
	section, _, _ = strings.Cut(section, "\n\n")
	for _, line := range strings.Split(section, "\n") {
		if m := helpCmdRe.FindStringSubmatch(line); m != nil {
			cmds[m[1]] = true
			if m[2] != "" {
				cmds[m[2]] = true
			}
		}
	}
	return cmds
}

// checkTermoteInvocations fails t for each command found that termote help
// does not list, and each flag on one that help does not name. source names
// where they were written, for the message.
func checkTermoteInvocations(t *testing.T, source string, found map[string][]string) {
	t.Helper()
	tc := newTestCLI(t, runtime.GOOS)
	tc.printHelp()
	help := tc.stdout.String()
	cmds := helpCommands(help)
	if !cmds["start"] || !cmds["unlink"] || !cmds["help"] {
		t.Fatalf("could not read the Commands section of help: %v", cmds)
	}
	for cmd, flags := range found {
		if !cmds[cmd] {
			t.Errorf("%s runs termote %s, which help does not list", source, cmd)
		}
		for _, f := range flags {
			if !strings.Contains(help, f) {
				t.Errorf("%s passes %s to termote %s, which help does not list", source, f, cmd)
			}
		}
	}
}

// Every command and flag the guide tells an agent to run must exist.
func TestAgentGuideCommandsAndFlagsExist(t *testing.T) {
	found := guideInvocations(agentGuide)
	if len(found) < 5 {
		t.Fatalf("found too few Termote commands in the guide: %v", found)
	}
	checkTermoteInvocations(t, "the guide", found)
}

func TestGuideInvocationsParsing(t *testing.T) {
	guide := "Run `termote start --lan=false`, not `tailscale set --operator`.\n" +
		"```bash\nbrew upgrade termote && termote restart\ntermote bogus --nope # --ignored\n```\n"
	got := guideInvocations(guide)
	if len(got) != 3 || len(got["start"]) != 1 || got["start"][0] != "--lan" ||
		len(got["bogus"]) != 1 || got["bogus"][0] != "--nope" {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["restart"]; !ok {
		t.Fatalf("restart after && not found: %v", got)
	}
	// The flags of a command the gate runs are not Termote's; its own, and
	// those after the -- of any other command, are.
	got = guideInvocations("`termote gate --max-wait 5m -- pnpm test --filter pwa -- --run`, `termote gate --label x`, `termote gate --`, `termote start -- --nope`")
	if !slices.Equal(got["gate"], []string{"--max-wait", "--label"}) || !slices.Equal(got["start"], []string{"--nope"}) {
		t.Fatalf("gate: %v", got)
	}
}
