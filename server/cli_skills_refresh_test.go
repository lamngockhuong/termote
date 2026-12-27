package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// earlierSkill rewrites a's installed skill as an earlier Termote would have
// left it: other text, a reference no longer shipped, and a marker that lists
// both. It returns that reference's path.
func earlierSkill(t *testing.T, a skillAgent) (gone string) {
	t.Helper()
	dir := a.skillDir()
	files := map[string]string{skillMainFile: "earlier\n", "references/errors.md": "earlier errors\n", "references/gone.md": "no longer shipped\n"}
	os.RemoveAll(dir)
	m := skillMarker{Version: "0.9.0", Files: map[string]string{}}
	for name, text := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), text)
		m.Files[name] = skillSHA256([]byte(text))
	}
	if err := writeSkillMarker(dir, m); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "references", "gone.md")
}

// releaseSkillsCLI is skillsCLI for the binary of an installed release.
func releaseSkillsCLI(t *testing.T, agents ...string) *testCLI {
	t.Helper()
	tc := skillsCLI(t, agents...)
	tc.exe = tc.versionBinary("1.0.0")
	return tc
}

// An install over an earlier one removes the files that one listed and this
// one no longer has, and no other.
func TestSkillsInstallRemovesFilesNoLongerShipped(t *testing.T) {
	tc := skillsCLI(t, "claude")
	a := tc.skillAgents()[0]
	gone := earlierSkill(t, a)
	notes := filepath.Join(a.skillDir(), "references", "my-notes.md")
	writeFile(t, notes, "mine")
	if err := tc.dispatch("skills", []string{"install"}); err != nil {
		t.Fatalf("%v %s", err, tc.stderr)
	}
	if fileExists(gone) || !fileExists(notes) || !skillCurrent(a) {
		t.Errorf("gone %v notes %v current %v", fileExists(gone), fileExists(notes), skillCurrent(a))
	}
	if m, _, _ := installedSkill(a); m.Files["references/gone.md"] != "" || len(m.Files) != len(skillFiles) {
		t.Errorf("marker %+v", m)
	}
	// The user's file keeps the whole directory from being removed.
	if err := tc.dispatch("skills", []string{"uninstall"}); exitCode(err) != 1 || !fileExists(notes) || !skillCurrent(a) || !strings.Contains(tc.stderr.String(), "references/my-notes.md") {
		t.Errorf("uninstall: %v %s", err, tc.stderr)
	}
}

// A file of the user's where a new reference goes, or a link in place of
// references/, is never written over nor followed.
func TestSkillsInstallRefusesWhatStandsInItsPlace(t *testing.T) {
	tc := skillsCLI(t, "claude")
	a := tc.skillAgents()[0]
	dir := a.skillDir()
	oldMarker := func() {
		os.RemoveAll(dir)
		writeFile(t, filepath.Join(dir, "SKILL.md"), "earlier")
		writeFile(t, filepath.Join(dir, skillMarkerName), `{"version":"0.9.0"}`)
	}
	oldMarker()
	mine := filepath.Join(dir, "references", "errors.md")
	writeFile(t, mine, "mine")
	if err := tc.dispatch("skills", []string{"install"}); exitCode(err) != 1 || string(mustRead(t, mine)) != "mine" || string(mustRead(t, filepath.Join(dir, "SKILL.md"))) != "earlier" {
		t.Errorf("a file of the user's: %v", err)
	}
	oldMarker()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "references")); err != nil {
		t.Fatal(err)
	}
	if err := tc.dispatch("skills", []string{"install"}); exitCode(err) != 1 {
		t.Errorf("references is a link: %v", err)
	}
	if err := tc.dispatch("skills", []string{"uninstall"}); exitCode(err) != 1 || !fileExists(filepath.Join(dir, "SKILL.md")) {
		t.Errorf("uninstall with a link: %v", err)
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Errorf("wrote through the link: %v", entries)
	}
	// The files behind the link are not the installed skill, even the same.
	for name, text := range skillFiles {
		if name != skillMainFile {
			writeFile(t, filepath.Join(target, filepath.Base(name)), text)
		}
	}
	writeFile(t, filepath.Join(dir, "SKILL.md"), orchestratorSkill)
	if skillCurrent(a) {
		t.Error("read through the link")
	}
}

// A references/ whose files cannot be looked at is an error before the marker
// is written: taken for empty, the marker would list the user's file there
// and the next install would write over it.
func TestSkillsInstallCannotLook(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory this user cannot search")
	}
	tc := skillsCLI(t, "claude")
	a := tc.skillAgents()[0]
	dir := a.skillDir()
	refs := filepath.Join(dir, "references")
	mine := filepath.Join(refs, "errors.md")
	marker := filepath.Join(dir, skillMarkerName)
	writeFile(t, filepath.Join(dir, "SKILL.md"), "earlier")
	writeFile(t, marker, `{"version":"0.9.0"}`)
	writeFile(t, mine, "mine")
	t.Cleanup(func() { os.Chmod(dir, 0o755); os.Chmod(refs, 0o755) })

	os.Chmod(refs, 0)
	if err := tc.installSkill(a); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("install: %v", err)
	}
	if got := string(mustRead(t, marker)); got != `{"version":"0.9.0"}` {
		t.Errorf("the marker was written: %s", got)
	}
	os.Chmod(refs, 0o755)
	if err := tc.installSkill(a); err == nil || !strings.Contains(err.Error(), "errors.md was not written by Termote") || string(mustRead(t, mine)) != "mine" {
		t.Errorf("the next install: %v", err)
	}

	// references/ itself cannot be looked at.
	os.Chmod(dir, 0)
	if name, err := skillCollision(dir, nil); name != "" || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("references: %q %v", name, err)
	}
	os.Chmod(dir, 0o755)
	os.RemoveAll(refs)
	if name, err := skillCollision(dir, nil); name != "" || err != nil {
		t.Errorf("absent: %q %v", name, err)
	}
}

// A name in the marker that no skill file can have is never opened or
// removed, and such a marker is no ground for a refresh.
func TestSkillMarkerBadNames(t *testing.T) {
	tc := releaseSkillsCLI(t, "claude")
	a := tc.skillAgents()[0]
	outside := filepath.Join(tc.home, ".claude", "settings.json")
	for _, name := range []string{"../../settings.json", "references/../../../settings.json", "/etc/hosts", `references\errors.md`,
		"references/a/b.md", "references/.md", "references/x.txt", "notes.md", "references/errors.md\n"} {
		writeFile(t, outside, "{}")
		earlierSkill(t, a)
		m, _, _ := installedSkill(a)
		m.Files[name] = skillSHA256([]byte("{}"))
		if err := writeSkillMarker(a.skillDir(), m); err != nil {
			t.Fatal(err)
		}
		if installedSkillFile(a, name) != nil {
			t.Errorf("%q was read", name)
		}
		if skillUnchanged(a, m) {
			t.Errorf("%q: unchanged", name)
		}
		if !tc.refreshSkills() || string(mustRead(t, filepath.Join(a.skillDir(), "SKILL.md"))) != "earlier\n" {
			t.Errorf("%q: refreshed", name)
		}
		if err := tc.installSkill(a); err != nil || !fileExists(outside) {
			t.Errorf("%q: install %v, outside kept %v", name, err, fileExists(outside))
		}
		if err := removeSkill(a.skillDir()); err != nil || !fileExists(outside) {
			t.Errorf("%q: uninstall %v, outside kept %v", name, err, fileExists(outside))
		}
	}
}

// An install cut short leaves nothing the next one, or uninstall, takes for
// the user's.
func TestSkillsRecoverWithReferences(t *testing.T) {
	tc := skillsCLI(t, "claude")
	a := tc.skillAgents()[0]
	for name, run := range map[string]func() error{
		"install":   func() error { return tc.installSkill(a) },
		"uninstall": func() error { return removeSkill(a.skillDir()) },
	} {
		os.RemoveAll(a.skillDir())
		if err := tc.installSkill(a); err != nil {
			t.Fatal(err)
		}
		os.Remove(filepath.Join(a.skillDir(), "SKILL.md"))
		os.Remove(filepath.Join(a.skillDir(), "references", "waiting.md"))
		writeFile(t, filepath.Join(a.skillDir(), "references", skillTempPrefix+"1"), "half")
		if err := run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if name == "install" && !skillCurrent(a) || name == "uninstall" && fileExists(a.skillDir()) {
			t.Errorf("%s did not finish", name)
		}
	}
}

// refresh rewrites an unchanged skill and leaves every other one as it is.
func TestSkillsRefresh(t *testing.T) {
	refresh := func(t *testing.T, tc *testCLI) string {
		t.Helper()
		tc.stdout.Reset()
		if err := tc.dispatch("skills", []string{"refresh"}); err != nil {
			t.Fatalf("%v %s", err, tc.stderr)
		}
		return tc.stdout.String()
	}
	t.Run("unchanged", func(t *testing.T) {
		tc := releaseSkillsCLI(t, "claude", "codex")
		a := tc.skillAgents()[0]
		gone := earlierSkill(t, a)
		if out := refresh(t, tc); !strings.Contains(out, "Refreshed the termote-orchestrator skill for Claude Code: v1.0.0") || strings.Contains(out, "Codex") {
			t.Errorf("out %s", out)
		}
		if m, _, _ := installedSkill(a); !skillCurrent(a) || fileExists(gone) || m.Version != "1.0.0" {
			t.Errorf("marker %+v", m)
		}
		if fileExists(codexSkillDir(tc)) {
			t.Error("installed a skill that was not there")
		}
		if out := refresh(t, tc); out != "" {
			t.Errorf("again: %s", out)
		}
	})
	t.Run("changed", func(t *testing.T) {
		for name, change := range map[string]func(dir string){
			"SKILL.md":        func(dir string) { writeFile(t, filepath.Join(dir, "SKILL.md"), "edited") },
			"a reference":     func(dir string) { writeFile(t, filepath.Join(dir, "references", "errors.md"), "edited") },
			"one is gone":     func(dir string) { os.Remove(filepath.Join(dir, "references", "gone.md")) },
			"a file in place": func(dir string) { writeFile(t, filepath.Join(dir, "references", "waiting.md"), "mine") },
			"an old marker":   func(dir string) { writeFile(t, filepath.Join(dir, skillMarkerName), `{"version":"0.9.0"}`) },
		} {
			tc := releaseSkillsCLI(t, "claude")
			a := tc.skillAgents()[0]
			earlierSkill(t, a)
			change(a.skillDir())
			before := string(mustRead(t, filepath.Join(a.skillDir(), "SKILL.md")))
			hint := "is v0.9.0 and was changed since, so it is left as it is; to replace it: termote skills install --agent claude"
			if name == "an old marker" {
				hint = "is v0.9.0; update it: termote skills install --agent claude"
			}
			if out := refresh(t, tc); !strings.Contains(out, hint) {
				t.Errorf("%s: out %s", name, out)
			}
			if string(mustRead(t, filepath.Join(a.skillDir(), "SKILL.md"))) != before {
				t.Errorf("%s: rewritten", name)
			}
		}
	})
	const differs = "The termote-orchestrator skill for Claude Code is v1.0.0, but its files are not the ones this Termote carries, so it is left as it is; to replace it: termote skills install --agent claude"
	t.Run("changed, this version", func(t *testing.T) {
		tc := releaseSkillsCLI(t, "claude")
		tc.dispatch("skills", []string{"install"})
		writeFile(t, filepath.Join(claudeSkillDir(tc), "SKILL.md"), "edited")
		if out := refresh(t, tc); strings.Count(out, differs) != 1 || strings.Count(out, "\n") != 1 || string(mustRead(t, filepath.Join(claudeSkillDir(tc), "SKILL.md"))) != "edited" {
			t.Errorf("out %q", out)
		}
	})
	t.Run("cut short, this version", func(t *testing.T) {
		tc := releaseSkillsCLI(t, "claude")
		a := tc.skillAgents()[0]
		earlierSkill(t, a)
		// A directory where a reference goes stops the install halfway: the
		// marker and some references are new, SKILL.md is not.
		inTheWay := filepath.Join(a.skillDir(), "references", "errors.md")
		os.Remove(inTheWay)
		writeFile(t, filepath.Join(inTheWay, "x"), "x")
		if err := tc.installSkill(a); err == nil {
			t.Fatal("the install was not cut short")
		}
		os.RemoveAll(inTheWay)
		if m, _, _ := installedSkill(a); m.Version != "1.0.0" || !fileExists(filepath.Join(a.skillDir(), "references", "automation.md")) {
			t.Fatalf("not halfway: marker %+v", m)
		}
		if out := refresh(t, tc); strings.Count(out, differs) != 1 || strings.Count(out, "\n") != 1 || string(mustRead(t, filepath.Join(a.skillDir(), "SKILL.md"))) != "earlier\n" || fileExists(inTheWay) {
			t.Errorf("out %q", out)
		}
		// The command it names finishes the install, and refresh is silent again.
		if err := tc.dispatch("skills", []string{"install", "--agent", "claude"}); err != nil || !skillCurrent(a) {
			t.Fatalf("install: %v %s", err, tc.stderr)
		}
		if out := refresh(t, tc); out != "" {
			t.Errorf("after the install: %q", out)
		}
	})
	t.Run("foreign", func(t *testing.T) {
		tc := releaseSkillsCLI(t, "claude")
		mine := filepath.Join(claudeSkillDir(tc), "SKILL.md")
		writeFile(t, mine, "mine")
		if out := refresh(t, tc); out != "" || string(mustRead(t, mine)) != "mine" {
			t.Errorf("out %q", out)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		tc := releaseSkillsCLI(t, "claude", "codex")
		if out := refresh(t, tc); out != "" || fileExists(filepath.Join(tc.home, ".claude", "skills")) {
			t.Errorf("out %q", out)
		}
	})
	t.Run("failure", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Getuid() == 0 {
			t.Skip("needs a directory this user cannot write")
		}
		tc := releaseSkillsCLI(t, "claude")
		a := tc.skillAgents()[0]
		earlierSkill(t, a)
		os.Chmod(a.skillDir(), 0o555)
		defer os.Chmod(a.skillDir(), 0o755)
		err := tc.dispatch("skills", []string{"refresh"})
		if exitCode(err) != 1 || !strings.Contains(tc.stdout.String()+tc.stderr.String(), "Could not refresh the termote-orchestrator skill for Claude Code") {
			t.Errorf("%v %s", err, tc.stdout)
		}
	})
	t.Run("a checkout's build", func(t *testing.T) {
		tc := skillsCLI(t, "claude")
		a := tc.skillAgents()[0]
		earlierSkill(t, a)
		if err := tc.dispatch("skills", []string{"refresh"}); err == nil || !strings.Contains(err.Error(), "only an installed release") {
			t.Errorf("command: %v", err)
		}
		tc.refreshSkillsOnStart()
		if skillCurrent(a) {
			t.Error("a checkout refreshed the skill")
		}
	})
	t.Run("arguments", func(t *testing.T) {
		tc := releaseSkillsCLI(t)
		for _, args := range [][]string{{"refresh", "x"}, {"refresh", "--nope"}} {
			if err := tc.dispatch("skills", args); exitCode(err) != 2 {
				t.Errorf("%v: %v", args, err)
			}
		}
	})
}

// An update runs skills refresh of the version it installed, only with a
// skill to refresh, and nothing that goes wrong there fails the update.
func TestUpdateRefreshesSkills(t *testing.T) {
	old := runSkillsRefresh
	t.Cleanup(func() { runSkillsRefresh = old })
	exit := func(code string) error {
		if runtime.GOOS == "windows" {
			return exec.Command("cmd", "/c", "exit "+code).Run()
		}
		return exec.Command("sh", "-c", "exit "+code).Run()
	}
	for _, tt := range []struct {
		name          string
		out           string
		err           error
		want, wantNot string
	}{
		{"done", "refreshed by the new one\n", nil, "refreshed by the new one", "skills install"},
		{"its own warning", "its warning\n", exit("1"), "its warning", "skills install"},
		{"no such command", "unknown skills command\n", exit("2"), "is v0.9.0; update it: termote skills install --agent claude", "unknown skills command"},
		{"did not run", "", errors.New("killed"), "Could not refresh the termote-orchestrator skill with v1.0.1: killed", "Codex"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc, _, _ := setupUpdate(t)
			earlierSkill(t, tc.skillAgents()[0])
			var ran []string
			runSkillsRefresh = func(bin string) ([]byte, error) {
				if tc.currentVersion() != "1.0.1" {
					t.Error("before the new version was current")
				}
				ran = append(ran, bin)
				return []byte(tt.out), tt.err
			}
			if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "1.0.1" {
				t.Fatalf("code %d %s%s", code, tc.stdout, tc.stderr)
			}
			if !slices.Equal(ran, []string{tc.versionBinary("1.0.1")}) {
				t.Errorf("ran %v", ran)
			}
			if out := tc.stdout.String() + tc.stderr.String(); !strings.Contains(out, tt.want) || strings.Contains(out, tt.wantNot) {
				t.Errorf("out %s", out)
			}
		})
	}
	runSkillsRefresh = func(string) ([]byte, error) { t.Error("ran"); return nil, nil }
	t.Run("no skill installed", func(t *testing.T) {
		tc, _, _ := setupUpdate(t)
		if code := tc.main([]string{"update"}); code != 0 {
			t.Errorf("code %d", code)
		}
	})
	t.Run("rolled back", func(t *testing.T) {
		tc, _, svc := setupUpdate(t)
		earlierSkill(t, tc.skillAgents()[0])
		svc.broken["1.0.1"] = "dead"
		if code := tc.main([]string{"update"}); code != 1 || tc.currentVersion() != "1.0.0" {
			t.Errorf("code %d current %s\n%s", code, tc.currentVersion(), tc.stderr)
		}
	})
}

// restart, by the new binary, is where a Homebrew upgrade reaches the skill.
func TestRestartRefreshesSkills(t *testing.T) {
	for _, args := range [][]string{{"restart"}, {"restart", "--allow-host", "x.lan"}} {
		tc, _, _ := setupUpdate(t)
		tc.runner.paths["tmux"] = true
		a := tc.skillAgents()[0]
		earlierSkill(t, a)
		if code := tc.main(args); code != 0 || !skillCurrent(a) {
			t.Errorf("%v: code %d current %v\n%s%s", args, code, skillCurrent(a), tc.stdout, tc.stderr)
		}
	}
}
