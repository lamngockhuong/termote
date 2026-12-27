package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// termote skills: the orchestrator skill embedded in the binary, SKILL.md and
// the references/*.md it sends the agent to, installed for Claude Code and
// Codex only when the user runs skills install. After an update the new
// binary rewrites a skill Termote installed and nobody changed (skills
// refresh); nothing else in Termote writes to an agent's directory, and the
// server never does. The skill goes in a directory of its own, with a marker
// file that lists what Termote wrote there; a directory of that name without
// the marker is the user's and is never written to or removed.

//go:embed skills/orchestrator/SKILL.md skills/orchestrator/references/*.md
var skillFS embed.FS

const skillFSRoot = "skills/orchestrator/"

// skillMainFile is the file an agent loads; skillRefsDir holds the others.
const (
	skillMainFile = "SKILL.md"
	skillRefsDir  = "references"
)

// skillFileRe is every name a file of the skill may have, relative to its
// directory: what a marker lists is trusted with nothing else.
var skillFileRe = regexp.MustCompile(`^(?:SKILL\.md|references/[a-z0-9][a-z0-9-]*\.md)$`)

// orchestratorSkill is the embedded SKILL.md, skillFiles every embedded file
// by name.
var (
	skillFiles        = embeddedSkillFiles()
	orchestratorSkill = skillFiles[skillMainFile]
)

func embeddedSkillFiles() map[string]string {
	files := map[string]string{}
	err := fs.WalkDir(skillFS, strings.TrimSuffix(skillFSRoot, "/"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := skillFS.ReadFile(p)
		files[strings.TrimPrefix(p, skillFSRoot)] = string(b)
		return err
	})
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	return files
}

const (
	// skillDirName is the skill's directory under an agent's skills dir.
	skillDirName = "termote-orchestrator"
	// skillMarkerName marks a skill directory Termote wrote, with the
	// version that wrote it.
	skillMarkerName = ".termote-skill.json"
)

const skillsUsage = `usage: termote skills install [--agent claude|codex|all]
       termote skills uninstall [--agent claude|codex|all]
       termote skills refresh
       termote skills status [--json]`

// skillAgent is an agent a skill can be installed for.
type skillAgent struct {
	id    string // claude | codex
	label string
	// dir is the agent's config dir (CLAUDE_CONFIG_DIR or ~/.claude,
	// CODEX_HOME or ~/.codex); the skill goes in dir/skills.
	dir string
}

func (a skillAgent) skillDir() string { return filepath.Join(a.dir, "skills", skillDirName) }

// configured reports whether the agent is set up on this machine: its
// config dir exists.
func (a skillAgent) configured() bool { return isDir(a.dir) }

func (c *cli) skillAgents() []skillAgent {
	return []skillAgent{
		{id: "claude", label: "Claude Code", dir: c.envDir("CLAUDE_CONFIG_DIR", filepath.Join(c.home, ".claude"))},
		{id: "codex", label: "Codex", dir: c.envDir("CODEX_HOME", filepath.Join(c.home, ".codex"))},
	}
}

// skillMarker is what the marker file holds.
type skillMarker struct {
	Version string `json:"version"`
	// Files are the files Termote wrote, by name, with their hex SHA-256.
	// None in a marker from before the skill had references.
	Files map[string]string `json:"files,omitempty"`
}

// known are the files the marker lists under a name a skill file may have.
func (m skillMarker) known() map[string]string {
	files := maps.Clone(m.Files)
	maps.DeleteFunc(files, func(name, _ string) bool { return !skillFileRe.MatchString(name) })
	return files
}

// installedSkill reads the marker of a's skill: ok when Termote wrote the
// directory, exists when anything is at its path.
func installedSkill(a skillAgent) (m skillMarker, ok, exists bool) {
	dir := a.skillDir()
	st, err := os.Lstat(dir)
	if err != nil {
		return m, false, false
	}
	if !st.IsDir() {
		return m, false, true
	}
	m, ok = readSkillMarker(dir)
	return m, ok, true
}

func readSkillMarker(dir string) (m skillMarker, ok bool) {
	b := readRegular(filepath.Join(dir, skillMarkerName))
	if b == nil || json.Unmarshal(b, &m) != nil {
		return skillMarker{}, false
	}
	return m, true
}

func (c *cli) cmdSkills(args []string) error {
	if len(args) == 0 {
		return usageError(skillsUsage)
	}
	switch args[0] {
	case "install":
		return c.skillsInstall(args[1:])
	case "uninstall":
		return c.skillsUninstall(args[1:])
	case "refresh":
		return c.skillsRefresh(args[1:])
	case "status":
		return c.skillsStatus(args[1:])
	}
	return usageError("unknown skills command: %s\n%s", args[0], skillsUsage)
}

// skillTargets parses --agent: the agents named, or with all (the default)
// every agent set up on this machine.
func (c *cli) skillTargets(name string, args []string) ([]skillAgent, error) {
	agent := "all"
	fs := c.newFlagSet(name)
	fs.StringVar(&agent, "agent", agent, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return nil, flagErr(err)
	} else if len(pos) > 0 {
		return nil, usageError(skillsUsage)
	}
	var out []skillAgent
	for _, a := range c.skillAgents() {
		switch {
		case agent == a.id:
			if !a.configured() {
				return nil, fmt.Errorf("%s is not set up on this machine (no %s)", a.label, a.dir)
			}
			return []skillAgent{a}, nil
		case agent == "all" && a.configured():
			out = append(out, a)
		}
	}
	if agent != "all" {
		return nil, usageError("--agent is claude, codex or all")
	}
	if len(out) == 0 {
		return nil, errors.New("neither Claude Code (~/.claude) nor Codex (~/.codex) is set up on this machine; install one first")
	}
	return out, nil
}

func (c *cli) skillsInstall(args []string) error {
	targets, err := c.skillTargets("skills install", args)
	if err != nil {
		return err
	}
	failed := false
	for _, a := range targets {
		if err := c.installSkill(a); err != nil {
			c.errorf("%s: %v", a.label, err)
			failed = true
			continue
		}
		c.infof("Installed the termote-orchestrator skill v%s for %s: %s", c.version, a.label, a.skillDir())
		if c.termotePluginInstalled(a) {
			c.warnf("%s also has the Termote plugin installed, which brings the same skill: keep one of the two (termote skills uninstall --agent %s, or remove the plugin)", a.label, a.id)
		}
	}
	if failed {
		return &exitError{code: 1}
	}
	fmt.Fprintln(c.out, "Start a new session of the agent to load it; ask it to coordinate your termote agents.")
	return nil
}

// installSkill writes a's skill, refusing a directory Termote did not write,
// and a file in it that Termote did not write where one of its own goes.
func (c *cli) installSkill(a skillAgent) error {
	dir := a.skillDir()
	m, ok, exists := installedSkill(a)
	if exists && !ok && !emptyDir(dir) {
		return fmt.Errorf("%s exists and Termote did not write it; it is left as it is (rename or remove it to install)", dir)
	}
	old := m.known()
	if name, err := skillCollision(dir, old); err != nil {
		return err
	} else if name != "" {
		return fmt.Errorf("%s was not written by Termote; the skill is left as it is (rename or remove that to install)", filepath.Join(dir, filepath.FromSlash(name)))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The marker first, naming the old files and the new: an install cut
	// short leaves a directory whose every file Termote still knows as its
	// own, which the next install or uninstall finishes.
	files := map[string]string{}
	for name, text := range skillFiles {
		files[name] = skillSHA256([]byte(text))
	}
	both := maps.Clone(files)
	for name, sum := range old {
		if _, ok := files[name]; !ok {
			both[name] = sum
		}
	}
	if err := writeSkillMarker(dir, skillMarker{Version: c.version, Files: both}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, skillRefsDir), 0o755); err != nil {
		return err
	}
	// SKILL.md last: it never names a reference that is not there yet.
	for _, name := range slices.Sorted(maps.Keys(skillFiles)) {
		if name == skillMainFile {
			continue
		}
		if err := writeFileReplace(filepath.Join(dir, filepath.FromSlash(name)), []byte(skillFiles[name])); err != nil {
			return err
		}
	}
	if err := writeFileReplace(filepath.Join(dir, skillMainFile), []byte(orchestratorSkill)); err != nil {
		return err
	}
	for name := range old {
		if _, ok := files[name]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return writeSkillMarker(dir, skillMarker{Version: c.version, Files: files})
}

func writeSkillMarker(dir string, m skillMarker) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeFileReplace(filepath.Join(dir, skillMarkerName), append(b, '\n'))
}

// skillCollision names what stands in dir where a reference goes and is not
// Termote's: references/ itself when it is a link or no directory, else a
// file known, the files Termote wrote, does not list. "" when there is none.
// What cannot be looked at is an error, never taken for absent: the marker
// would claim a file of the user's.
func skillCollision(dir string, known map[string]string) (string, error) {
	refs := filepath.Join(dir, skillRefsDir)
	st, err := os.Lstat(refs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return skillRefsDir, nil
	}
	for _, name := range slices.Sorted(maps.Keys(skillFiles)) {
		if _, ok := known[name]; ok || name == skillMainFile {
			continue
		}
		_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", nil
}

// emptyDir reports whether dir is a directory (not a link) with nothing in
// it: one Termote made and an install left before writing anything.
func emptyDir(dir string) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 0
}

// skillTempPrefix starts the temporary files writeFileReplace makes.
const skillTempPrefix = ".tmp-termote-"

// writeFileReplace writes data to path through a temporary file renamed
// over it, so an agent never reads half a skill.
func writeFileReplace(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), skillTempPrefix+"*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp.Name(), 0o644)
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), path)
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}

// termotePluginInstalled reports whether a has the Termote plugin of the
// termote-plugins marketplace installed, which carries the same skill.
func (c *cli) termotePluginInstalled(a skillAgent) bool {
	var file, needle string
	switch a.id {
	case "claude":
		file, needle = filepath.Join(a.dir, "plugins", "installed_plugins.json"), `"termote@termote"`
	case "codex":
		file, needle = filepath.Join(a.dir, "config.toml"), "termote@termote"
	}
	b, err := os.ReadFile(file)
	return err == nil && strings.Contains(string(b), needle)
}

func (c *cli) skillsUninstall(args []string) error {
	targets, err := c.skillTargets("skills uninstall", args)
	if err != nil {
		return err
	}
	failed := false
	for _, a := range targets {
		_, ok, exists := installedSkill(a)
		switch {
		case !exists:
			c.infof("%s: the termote-orchestrator skill is not installed", a.label)
			continue
		case !ok:
			c.errorf("%s: %s was not written by Termote; it is left as it is", a.label, a.skillDir())
			failed = true
			continue
		}
		if err := removeSkill(a.skillDir()); err != nil {
			c.errorf("%s: %v", a.label, err)
			failed = true
			continue
		}
		c.infof("Removed the termote-orchestrator skill for %s", a.label)
	}
	if failed {
		return &exitError{code: 1}
	}
	return nil
}

// removeSkill removes dir, which Termote wrote, when it holds only the files
// Termote writes there; otherwise it removes nothing, so the directory keeps
// its marker and a later install or uninstall still knows it.
func removeSkill(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	m, _ := readSkillMarker(dir)
	known := m.known()
	foreign := func(name string) error {
		return fmt.Errorf("%s holds files Termote did not write (%s); it is left as it is", dir, name)
	}
	var files []string // relative to dir, removed in this order
	refs := false
	for _, e := range entries {
		n := e.Name()
		switch {
		case n == skillMarkerName:
		case n == skillMainFile || strings.HasPrefix(n, skillTempPrefix):
			files = append(files, n)
		case n == skillRefsDir && e.IsDir():
			refs = true
			inside, err := os.ReadDir(filepath.Join(dir, n))
			if err != nil {
				return err
			}
			for _, r := range inside {
				name := skillRefsDir + "/" + r.Name()
				if _, ok := known[name]; !ok && !strings.HasPrefix(r.Name(), skillTempPrefix) {
					return foreign(name)
				}
				files = append(files, filepath.FromSlash(name))
			}
		default:
			return foreign(n)
		}
	}
	if refs {
		files = append(files, skillRefsDir)
	}
	// The marker last, so a removal cut short is still Termote's to finish.
	for _, n := range append(files, skillMarkerName) {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Remove(dir)
}

// skillsRefresh is skills refresh: what an update runs with the binary it
// installed, whose skill the old one does not carry.
func (c *cli) skillsRefresh(args []string) error {
	if pos, err := parseArgs(c.newFlagSet("skills refresh"), args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(skillsUsage)
	}
	if !c.isInstalledRelease() && !c.isHomebrew() {
		return errors.New("only an installed release refreshes the skill; to install the one this binary carries: termote skills install")
	}
	if !c.refreshSkills() {
		return &exitError{code: 1}
	}
	return nil
}

// refreshSkills rewrites each agent's skill that Termote installed, that
// nobody changed since and that is not the one this binary carries. It
// installs none that was not there, and leaves a directory Termote did not
// write alone, saying nothing of either. One that was changed, or whose marker
// has no hashes to tell, is named with the command that replaces it. So is one
// whose marker already has this binary's version while its files are others: an
// install cut short and an edit by hand leave the same marker, so what is said
// is true of both. A failure is a warning; false when there was one.
func (c *cli) refreshSkills() bool {
	done := true
	for _, a := range c.skillAgents() {
		m, ok, _ := installedSkill(a)
		if !ok || m.Version == c.version && skillCurrent(a) {
			continue
		}
		if !skillUnchanged(a, m) {
			switch {
			case m.Version == c.version:
				c.infof("The termote-orchestrator skill for %s is v%s, but its files are not the ones this Termote carries, so it is left as it is; to replace it: termote skills install --agent %s", a.label, m.Version, a.id)
			case len(m.Files) > 0:
				c.infof("The termote-orchestrator skill for %s is v%s and was changed since, so it is left as it is; to replace it: termote skills install --agent %s", a.label, m.Version, a.id)
			default:
				c.skillInstallHint(a, m)
			}
			continue
		}
		if err := c.installSkill(a); err != nil {
			c.warnf("Could not refresh the termote-orchestrator skill for %s (%v); update it: termote skills install --agent %s", a.label, err, a.id)
			done = false
			continue
		}
		c.infof("Refreshed the termote-orchestrator skill for %s: v%s; a session already open keeps the one it loaded", a.label, c.version)
	}
	return done
}

// refreshSkillsOnStart is what start and restart do once the server answers:
// an update that did not go through termote update (Homebrew, install.sh run
// again) reaches the skill here. Never from a checkout's build, nor when the
// service runs another install.
func (c *cli) refreshSkillsOnStart() {
	if (c.isInstalledRelease() || c.isHomebrew()) && c.registeredOtherExe(c.stableExe()) == "" {
		c.refreshSkills()
	}
}

// skillUnchanged reports that every file m lists is as Termote wrote it. A
// marker with no hashes, or with a name a skill file cannot have, tells
// nothing, so it is not.
func skillUnchanged(a skillAgent, m skillMarker) bool {
	if m.Files[skillMainFile] == "" || len(m.known()) != len(m.Files) {
		return false
	}
	for name, sum := range m.Files {
		if b := installedSkillFile(a, name); b == nil || skillSHA256(b) != sum {
			return false
		}
	}
	name, err := skillCollision(a.skillDir(), m.Files)
	return name == "" && err == nil
}

// skillsRefreshTimeout bounds the new binary's skills refresh.
const skillsRefreshTimeout = 30 * time.Second

// runSkillsRefresh runs skills refresh of the binary bin and returns what it
// printed. A variable for tests.
var runSkillsRefresh = func(bin string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), skillsRefreshTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "skills", "refresh")
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

// refreshSkillsAfterUpdate has the version an update just installed refresh
// the skill: the text is embedded in that binary, not in this one. The update
// is done by then, so a failure is only a warning. A version from before
// skills refresh is named instead, with the command to run.
func (c *cli) refreshSkillsAfterUpdate(version string) {
	if !slices.ContainsFunc(c.skillAgents(), func(a skillAgent) bool { _, ok, _ := installedSkill(a); return ok }) {
		return
	}
	out, err := runSkillsRefresh(c.versionBinary(version))
	var ee *exec.ExitError
	if err == nil || errors.As(err, &ee) && ee.ExitCode() == 1 {
		c.out.Write(out) // its own lines, a warning for what failed
		return
	}
	if ee == nil || ee.ExitCode() != 2 { // 2: it has no such command
		c.warnf("Could not refresh the termote-orchestrator skill with v%s: %v", version, err)
	}
	for _, a := range c.skillAgents() {
		if m, ok, _ := installedSkill(a); ok && m.Version != version {
			c.skillInstallHint(a, m)
		}
	}
}

// skillInstallHint names a skill Termote wrote for another version, which
// only the user replaces.
func (c *cli) skillInstallHint(a skillAgent, m skillMarker) {
	c.infof("The termote-orchestrator skill for %s is v%s; update it: termote skills install --agent %s", a.label, m.Version, a.id)
}

// skillStatus is one agent's line of skills status.
type skillStatus struct {
	Agent      string `json:"agent"`
	Configured bool   `json:"configured"`
	Installed  bool   `json:"installed"`
	// Foreign: a directory of the skill's name that Termote did not write.
	Foreign bool   `json:"foreign,omitempty"`
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
	// Current: every installed file is this Termote's, the same version
	// and the same text (a checkout's build keeps the version of its last
	// release while the skill changes).
	Current bool `json:"current"`
	// Differs: the version is this Termote's but a file is not.
	Differs bool `json:"differs,omitempty"`
	Plugin  bool `json:"plugin"`
	// SHA256: the hex SHA-256 of the installed SKILL.md (a regular file
	// Termote wrote), to compare with the top level sha256, the one this
	// Termote carries.
	SHA256 string `json:"sha256,omitempty"`
}

func (c *cli) skillsStatus(args []string) error {
	asJSON := false
	fs := c.newFlagSet("skills status")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError(skillsUsage)
	}
	var rows []skillStatus
	for _, a := range c.skillAgents() {
		m, ok, exists := installedSkill(a)
		sameVersion := ok && m.Version == c.version
		var text []byte
		if ok {
			text = installedSkillFile(a, skillMainFile)
		}
		sameText := ok && skillCurrent(a)
		sum := ""
		if text != nil {
			sum = skillSHA256(text)
		}
		rows = append(rows, skillStatus{Agent: a.id, Configured: a.configured(), Installed: ok, Foreign: exists && !ok,
			Path: a.skillDir(), Version: m.Version, Current: sameVersion && sameText, Differs: sameVersion && !sameText,
			Plugin: c.termotePluginInstalled(a), SHA256: sum})
	}
	if asJSON {
		return writeJSON(c.out, map[string]any{"version": c.version, "sha256": skillSHA256([]byte(orchestratorSkill)), "agents": rows})
	}
	for i, r := range rows {
		label := c.skillAgents()[i].label
		switch {
		case !r.Configured:
			fmt.Fprintf(c.out, "%s: not set up on this machine\n", label)
		case r.Foreign:
			fmt.Fprintf(c.out, "%s: %s exists but Termote did not write it\n", label, r.Path)
		case !r.Installed:
			fmt.Fprintf(c.out, "%s: not installed (termote skills install --agent %s)\n", label, r.Agent)
		case r.Current:
			fmt.Fprintf(c.out, "%s: v%s installed, matches this Termote (%s)\n", label, r.Version, r.Path)
		case r.Differs:
			fmt.Fprintf(c.out, "%s: v%s installed, but its files are not the ones this Termote carries; update it: termote skills install --agent %s\n", label, r.Version, r.Agent)
		default:
			fmt.Fprintf(c.out, "%s: v%s installed, this Termote is v%s; update it: termote skills install --agent %s\n", label, r.Version, c.version, r.Agent)
		}
		if r.Plugin {
			fmt.Fprintf(c.out, "  the Termote plugin is installed for %s too\n", label)
		}
	}
	return nil
}

// skillTextMax bounds an installed file that is read: far above the embedded
// ones, so a larger file is not Termote's and is not read whole.
const skillTextMax = 1 << 20

// readRegular reads path: a regular file only, never through a link, up to
// skillTextMax; nil otherwise.
func readRegular(path string) []byte {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > skillTextMax {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > skillTextMax {
		return nil
	}
	return b
}

// installedSkillFile is one file of a's installed skill, by its name in the
// marker; nil when it is not a regular file, or references/ is a link.
func installedSkillFile(a skillAgent, name string) []byte {
	if !skillFileRe.MatchString(name) {
		return nil
	}
	if name != skillMainFile {
		if st, err := os.Lstat(filepath.Join(a.skillDir(), skillRefsDir)); err != nil || !st.IsDir() {
			return nil
		}
	}
	return readRegular(filepath.Join(a.skillDir(), filepath.FromSlash(name)))
}

// skillCurrent: each file embedded in this binary is installed for a as it
// is.
func skillCurrent(a skillAgent) bool {
	for name, text := range skillFiles {
		if b := installedSkillFile(a, name); b == nil || string(b) != text {
			return false
		}
	}
	return true
}

func skillSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
