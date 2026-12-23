package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// preambleSums pins each version's text: a change to the preamble or the
// trigger's sentence without a new unattendedPreambleV fails here. Add the
// new version's sum, never change an old one.
var preambleSums = map[int]string{
	1: "a1648e05ebee4db3324b54b1e5d0db51705850c84493b67a1cdbb46a1bf14061",
	2: "ee302a4ea2943ddcb17543aea4139487ae58ea8df9e7bb273b7b245fa05318d0",
	3: "d682a8e843854af5286547458d45a6bc50a6e31a2913e079ff2f91906a08bd98",
}

func TestUnattendedPreambleVersionPinned(t *testing.T) {
	// From version 2 on, the sentence of a checked job is pinned too.
	sum := sha256.Sum256([]byte(unattendedPreambleText + "\x00" + unattendedTriggerText + "\x00" + unattendedCheckText))
	got := hex.EncodeToString(sum[:])
	want, ok := preambleSums[unattendedPreambleV]
	if !ok || got != want {
		t.Fatalf("preamble v%d has sha256 %s, pinned %q: a changed text needs a new unattendedPreambleV", unattendedPreambleV, got, want)
	}
}

func TestUnattendedPreambleText(t *testing.T) {
	id := "0123456789abcdef"
	p := unattendedPreamble(id, false)
	if strings.Contains(p, "%JOB%") || strings.Count(p, id) != 2 {
		t.Errorf("job id not filled in: %q", p)
	}
	if !strings.Contains(p, "termote agents ask add --job "+id) || !strings.Contains(p, "final summary") {
		t.Errorf("preamble: %q", p)
	}
	if strings.Contains(p, "pull request") {
		t.Error("a schedule's job got the trigger's sentence")
	}
	tp := unattendedPreamble(id, true)
	if !strings.HasPrefix(tp, p+" ") || !strings.HasSuffix(tp, unattendedTriggerText) {
		t.Errorf("trigger preamble: %q", tp)
	}
	// One line of fixed text: nothing a shell or a line editor acts on.
	for _, s := range []string{p, tp} {
		if strings.ContainsAny(s, "\n\r\t") || cleanText(s) != s || shellEscape([]string{s}) {
			t.Errorf("not one clean line: %q", s)
		}
	}
	if preambleMaxLen != len(tp) || runPromptMax != agentMaxText-len(tp)-len(preambleSep) {
		t.Errorf("bounds: max %d, prompt max %d", preambleMaxLen, runPromptMax)
	}
	if !triggerJob(job{CreatedBy: "pr:abc"}) || triggerJob(job{CreatedBy: "schedule:abc"}) || triggerJob(job{CreatedBy: "%1"}) {
		t.Error("triggerJob")
	}
	if got := jobPreamble(job{ID: id, CreatedBy: "pr:x"}); got != tp {
		t.Errorf("jobPreamble trigger: %q", got)
	}
	if got := jobPreamble(job{ID: id, CreatedBy: "schedule:x"}); got != p {
		t.Errorf("jobPreamble schedule: %q", got)
	}
}

func TestPreambleTyped(t *testing.T) {
	for _, c := range []struct {
		prompt   string
		system   bool
		text     string
		via      string
		describe string
	}{
		{"/review 5", true, "/review 5", preambleSystem, "system, a command"},
		{"fix it", true, "fix it", preambleSystem, "system, a prompt"},
		{"fix it", false, "PRE\n\nfix it", preamblePrefix, "no system, a prompt"},
		{"/review 5", false, "/review 5", preambleSkippedSlash, "no system, a command"},
		{" /review", false, "PRE\n\n /review", preamblePrefix, "a space first is no command"},
	} {
		text, via := preambleTyped("PRE", c.prompt, c.system)
		if text != c.text || via != c.via {
			t.Errorf("%s: %q %s", c.describe, text, via)
		}
	}
}

func TestExpectedPreambleVia(t *testing.T) {
	prev := startPromptGOOS
	t.Cleanup(func() { startPromptGOOS = prev })
	startPromptGOOS = "linux"
	if expectedPreambleVia("claude", "/x") != preambleSystem || expectedPreambleVia("codex", "x") != preambleSystem {
		t.Error("claude and codex take it as system instructions")
	}
	if expectedPreambleVia("opencode", "x") != preamblePrefix || expectedPreambleVia("opencode", "/x") != preambleSkippedSlash {
		t.Error("opencode")
	}
	startPromptGOOS = "windows"
	if expectedPreambleVia("claude", "x") != preamblePrefix || expectedPreambleVia("codex", "/x") != preambleSkippedSlash {
		t.Error("windows falls back")
	}
	v := schedulePreambleView()
	if v.V != unattendedPreambleV || !strings.Contains(v.Text, "--job <job>") || len(v.System) != 0 {
		t.Errorf("schedule view on windows: %+v", v)
	}
	startPromptGOOS = "linux"
	if v := schedulePreambleView(); !slices.Equal(v.System, []string{"claude", "codex"}) {
		t.Errorf("schedule view: %+v", v)
	}
}

func TestSystemFileText(t *testing.T) {
	if got, ok := systemFileText("claude", "a 'b'"); !ok || got != "a 'b'" {
		t.Errorf("claude: %q", got)
	}
	got, ok := systemFileText("codex", "say \"hi\" \\ `x`\n\x01")
	if !ok || got != `developer_instructions="say \"hi\" \\ `+"`x`"+`\u000A\u0001"` {
		t.Errorf("codex: %q", got)
	}
	if _, ok := systemFileText("opencode", "x"); ok {
		t.Error("opencode has no flag")
	}
	// The TOML string reads back as the text (TOML's basic string escapes
	// are a subset of Go's).
	text := unattendedPreamble("0123456789abcdef", true)
	if back, err := strconv.Unquote(tomlString(text)); err != nil || back != text {
		t.Errorf("round trip: %q %v", back, err)
	}
	if got := tomlString("\x7f"); got != `"\u007F"` {
		t.Errorf("DEL: %q", got)
	}
}

// The line, run by each real shell found, hands the agent its system
// instructions as one argument after the kind's flag, and the prompt after
// them, and runs nothing in either.
func TestAgentStartLineSystemRealShells(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX shells and fish")
	}
	shells := map[string][]string{
		"bash": {"--norc", "--noprofile", "-c"},
		"zsh":  {"-f", "-c"},
		"sh":   {"-c"},
		"fish": {"--no-config", "-c"},
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	os.Mkdir(bin, 0o700)
	stub := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\000' \"$a\"; done > \"$ARGV_OUT\"\n"
	for _, k := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, k), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	useStartPromptDir(t, "it's $(touch x) `y` dir")
	canary := filepath.Join(tmp, "canary")
	systems := []string{unattendedPreamble("0123456789abcdef", true), "`touch " + canary + "` $(touch " + canary + ") 'q' \"d\""}
	ran := 0
	for name, flags := range shells {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		ran++
		sh := resumeShellKind(name)
		for _, kind := range []string{"claude", "codex"} {
			for _, system := range systems {
				content, _ := systemFileText(kind, system)
				sysFile, err := writeStartPrompt(content)
				if err != nil {
					t.Fatal(err)
				}
				promptFile, err := writeStartPrompt("/review 5")
				if err != nil {
					t.Fatal(err)
				}
				args := agentStartArgs[kind]()
				out := filepath.Join(tmp, "argv")
				os.Remove(out)
				cmd := exec.Command(path, append(slices.Clone(flags), agentStartLine(sh, kind, args, startFiles{prompt: promptFile, system: sysFile}))...)
				cmd.Dir = tmp
				cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
					"HOME=" + tmp, "XDG_CONFIG_HOME=" + tmp, "XDG_DATA_HOME=" + tmp, "ARGV_OUT=" + out}
				if b, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s %s: %v %s", name, kind, err, b)
				}
				b, err := os.ReadFile(out)
				if err != nil {
					t.Fatalf("%s %s: the agent did not run: %v", name, kind, err)
				}
				got := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
				want := append(slices.Clone(args), agentSystemFlag[kind], content, "--", "/review 5")
				if !slices.Equal(got, want) {
					t.Errorf("%s %s: argv = %q, want %q", name, kind, got, want)
				}
				removeStartPrompt(sysFile)
				removeStartPrompt(promptFile)
			}
		}
	}
	if _, err := os.Stat(canary); err == nil {
		t.Fatal("system instructions ran a command")
	}
	if ran == 0 {
		t.Skip("no shell found")
	}
}
