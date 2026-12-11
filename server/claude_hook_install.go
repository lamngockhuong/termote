package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"time"
)

// The hook entries Termote adds to the hooks key of a Claude config dir's
// settings.json, once a signed-in browser turned Claude Code questions on:
// PermissionRequest and PostToolUse for AskUserQuestion, and Stop, each
// running `<stableExe> claude-hook` in exec form (no shell). What was added,
// and whether the hooks key existed, is kept in a manifest,
// <stateDir>/claude-hook/manifest.json (writeStateFile), written before
// settings.json is touched. Removing them, from the PWA or `termote
// uninstall`, takes out only entries equal to those the manifest lists: an
// entry the user changed since stays, and every other hook and key is left
// as it was. An administrator's policy that sets hooks refuses the install.

const (
	claudeHookManifestFile = "manifest.json"
	claudeHookArg          = "claude-hook"
)

var (
	errClaudeHookNativeOnly = &codedError{"claude_hook_native_only",
		"Claude Code questions reach only a native server", http.StatusConflict}
	errClaudeHookUnreadable = &codedError{"claude_hook_settings_unreadable",
		"Claude Code's settings.json could not be read", http.StatusConflict}
	errClaudeHookManaged = &codedError{"claude_hook_managed",
		"Claude Code's hooks are set by an administrator's policy", http.StatusConflict}
	errClaudeHookBusy = &codedError{"claude_hook_busy",
		"settings.json kept changing while it was written", http.StatusConflict}
	errClaudeHookUnstable = &codedError{"claude_hook_unstable_install",
		"this Termote is not installed where an update keeps it", http.StatusConflict}
	errClaudeHookOldClaude = &codedError{"claude_hook_old_claude",
		"Claude Code " + claudeHookMinVersion + " or later is needed on the server's PATH", http.StatusConflict}
)

// claudeHookMinVersion is the first Claude Code measured to run a hook's
// command with its args and no shell: an older one could run Termote
// without them, which is no hook and fails the question.
const claudeHookMinVersion = "2.1.330"

var claudeVersionRe = regexp.MustCompile(`^\s*(\d+\.\d+\.\d+)\b`)

// claudeCodeVersion is the version `claude --version` prints, the claude
// found on the server's PATH ("" when there is none or it says nothing
// that reads as one).
func claudeCodeVersion() string {
	p, err := exec.LookPath("claude")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "--version")
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &out, n: 256}
	if cmd.Run() != nil {
		return ""
	}
	m := claudeVersionRe.FindSubmatch(out.Bytes())
	if m == nil {
		return ""
	}
	return string(m[1])
}

// checkClaude refuses turning the hook on for a Claude Code that is not
// known to run its exec form.
func (s *claudeHookInstaller) checkClaude() error {
	if v := s.claudeVersion(); v == "" || compareVersions(v, claudeHookMinVersion) < 0 {
		return errClaudeHookOldClaude
	}
	return nil
}

// claudeHookEvents are the events Termote's hook takes, with their matcher
// and timeout in seconds (PermissionRequest: claudeHookMaxAge).
var claudeHookEvents = []struct {
	name    string
	matcher string
	timeout int
}{
	{"PermissionRequest", "^AskUserQuestion$", int(claudeHookMaxAge / time.Second)},
	{"PostToolUse", "^AskUserQuestion$", 10},
	{"Stop", "", 10},
}

// claudeHookAdded is one entry Termote added to an event's array.
type claudeHookAdded struct {
	Event string          `json:"event"`
	Entry json.RawMessage `json:"entry"`
}

// claudeHookDirEntry is one Claude config dir the hook is installed in.
type claudeHookDirEntry struct {
	Dir string `json:"dir"`
	// HooksExisted: settings.json had a hooks key before.
	HooksExisted bool              `json:"hooksExisted"`
	Added        []claudeHookAdded `json:"added"`
	InstalledAt  string            `json:"installedAt"`
}

type claudeHookManifest struct {
	Entries []claudeHookDirEntry `json:"entries"`
}

func loadClaudeHookManifest(dir string) claudeHookManifest {
	var m claudeHookManifest
	if b, err := readStateFile(filepath.Join(dir, claudeHookManifestFile)); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func (m claudeHookManifest) entry(dir string) (claudeHookDirEntry, bool) {
	for _, e := range m.Entries {
		if e.Dir == dir {
			return e, true
		}
	}
	return claudeHookDirEntry{}, false
}

// claudeHookInstaller adds and removes Termote's hook entries.
type claudeHookInstaller struct {
	dir     string // <stateDir>/claude-hook
	exe     string // the stable executable (stableExe)
	kind    string // installKind
	goos    string
	managed []string
	now     func() time.Time
	// claudeVersion is Claude Code's version (claudeCodeVersion).
	claudeVersion func() string
	mu            sync.Mutex
}

func newClaudeHookInstaller(dir, exe, kind string) *claudeHookInstaller {
	return &claudeHookInstaller{dir: dir, exe: exe, kind: kind, goos: runtime.GOOS, managed: claudeManagedSettings(runtime.GOOS), now: time.Now,
		claudeVersion: claudeCodeVersion}
}

// entryFor is the entry Termote adds to event.
func (s *claudeHookInstaller) entryFor(event string) json.RawMessage {
	for _, e := range claudeHookEvents {
		if e.name != event {
			continue
		}
		h := map[string]any{"type": "command", "command": s.exe, "args": []string{claudeHookArg}, "timeout": e.timeout}
		if s.goos == "windows" {
			// Exec form spawns only a real executable, and the Windows
			// launcher is a .cmd: PowerShell runs it, and passes its exit code on.
			h = map[string]any{"type": "command", "command": s.windowsCommand(), "shell": "powershell", "timeout": e.timeout}
		}
		v := map[string]any{"hooks": []any{h}}
		if e.matcher != "" {
			v["matcher"] = e.matcher
		}
		return compactJSON(v)
	}
	return nil
}

// windowsCommand is the PowerShell command a Windows entry runs.
func (s *claudeHookInstaller) windowsCommand() string {
	return "& " + psQuote(s.exe) + " " + claudeHookArg + "; exit $LASTEXITCODE"
}

// compactJSON encodes v without escaping HTML characters.
func compactJSON(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// runsHook reports whether an event's entry runs this install's hook: a
// command naming s.exe (or the same file) with the single argument
// claude-hook. Another program called termote… is not taken for it.
func (s *claudeHookInstaller) runsHook(raw json.RawMessage) bool {
	var e struct {
		Hooks []struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Shell   string   `json:"shell"`
		} `json:"hooks"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return false
	}
	for _, h := range e.Hooks {
		if s.goos == "windows" {
			if h.Args == nil && h.Shell == "powershell" && h.Command == s.windowsCommand() {
				return true
			}
			continue
		}
		if slices.Equal(h.Args, []string{claudeHookArg}) && h.Command != "" && sameFile(h.Command, s.exe) {
			return true
		}
	}
	return false
}

func (s *claudeHookInstaller) saveManifest(m claudeHookManifest) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeStateFile("claude hook", s.dir, "manifest", filepath.Join(s.dir, claudeHookManifestFile), append(b, '\n'), true)
}

// installedDirs are the dirs the manifest lists.
func (s *claudeHookInstaller) installedDirs() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range loadClaudeHookManifest(s.dir).Entries {
		out = append(out, e.Dir)
	}
	return out
}

// managedHooks reports whether an administrator's policy sets hooks, or
// turns them off or limits them to its own.
func (s *claudeHookInstaller) managedHooks() bool {
	for _, p := range s.managed {
		b, err := readSmallRegular(p, claudeSettingsMaxSize)
		if err != nil {
			continue
		}
		var v map[string]json.RawMessage
		if json.Unmarshal(b, &v) != nil {
			continue
		}
		for _, k := range []string{"hooks", "disableAllHooks", "allowManagedHooksOnly"} {
			if _, ok := v[k]; ok {
				return true
			}
		}
	}
	return false
}

// hookCodedError is err with the hook's own code where the settings editor
// gave the status line's.
func hookCodedError(err error) error {
	switch {
	case errors.Is(err, errStatuslineUnreadable):
		return errClaudeHookUnreadable
	case errors.Is(err, errStatuslineBusy):
		return errClaudeHookBusy
	}
	return err
}

// eventArrays splits a hooks object into its members, each event's array
// as its entries (nil hooks: none).
func eventArrays(hooks json.RawMessage) ([]jsonMember, map[string][]json.RawMessage, error) {
	if len(hooks) == 0 || string(hooks) == "null" {
		return nil, map[string][]json.RawMessage{}, nil
	}
	ms, err := parseObjectMembers(hooks)
	if err != nil {
		return nil, nil, err
	}
	arrays := map[string][]json.RawMessage{}
	for _, m := range ms {
		var list []json.RawMessage
		if json.Unmarshal(m.raw, &list) == nil {
			arrays[m.key] = list
		}
	}
	return ms, arrays, nil
}

// hooksValue writes the members back: the events in changed from arrays
// (an empty one removed, a new one last), every other member as it was.
func hooksValue(ms []jsonMember, arrays map[string][]json.RawMessage, changed []string) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	put := func(k string, raw json.RawMessage) {
		if !first {
			b.WriteByte(',')
		}
		first = false
		b.Write(compactJSON(k))
		b.WriteByte(':')
		b.Write(raw)
	}
	done := map[string]bool{}
	for _, m := range ms {
		done[m.key] = true
		switch list := arrays[m.key]; {
		case !slices.Contains(changed, m.key):
			put(m.key, m.raw)
		case len(list) > 0:
			put(m.key, arrayJSON(list))
		}
	}
	for _, k := range changed {
		if list := arrays[k]; !done[k] && len(list) > 0 {
			done[k] = true
			put(k, arrayJSON(list))
		}
	}
	b.WriteByte('}')
	return b.Bytes()
}

func arrayJSON(list []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, e := range list {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(bytes.TrimSpace(e))
	}
	b.WriteByte(']')
	return b.Bytes()
}

// install adds Termote's entries to dir's settings.json (dir canonical),
// skipping an event that already runs Termote's hook.
func (s *claudeHookInstaller) install(dir string) error {
	if !settingsMayRunExe(s.kind) {
		return errClaudeHookUnstable
	}
	if s.managedHooks() {
		return errClaudeHookManaged
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := loadClaudeHookManifest(s.dir)
	saved := false
	err := editClaudeSettingsKey(filepath.Join(dir, claudeSettingsFile), "hooks", func(old json.RawMessage, exists bool) (json.RawMessage, bool, error) {
		ms, arrays, err := eventArrays(old)
		if err != nil {
			return nil, false, errStatuslineUnreadable
		}
		m := loadClaudeHookManifest(s.dir)
		e, had := m.entry(dir)
		if !had {
			e = claudeHookDirEntry{Dir: dir, HooksExisted: exists}
		}
		var changed []string
		var added []claudeHookAdded
		for _, ev := range claudeHookEvents {
			if slices.ContainsFunc(arrays[ev.name], s.runsHook) {
				continue
			}
			changed = append(changed, ev.name)
			// An entry added before in another form (a Windows .cmd in
			// exec form) does not run: the new one takes its place.
			for _, a := range e.Added {
				if a.Event == ev.name {
					want := canonicalJSON(a.Entry)
					arrays[ev.name] = slices.DeleteFunc(arrays[ev.name], func(x json.RawMessage) bool { return canonicalJSON(x) == want })
				}
			}
			entry := s.entryFor(ev.name)
			arrays[ev.name] = append(arrays[ev.name], entry)
			added = append(added, claudeHookAdded{Event: ev.name, Entry: entry})
		}
		if had && len(added) == 0 {
			return nil, false, nil
		}
		// An entry added before whose event got a new one is replaced.
		e.Added = slices.DeleteFunc(e.Added, func(a claudeHookAdded) bool {
			return slices.ContainsFunc(added, func(b claudeHookAdded) bool { return a.Event == b.Event })
		})
		e.Added = append(e.Added, added...)
		e.InstalledAt = s.now().UTC().Format(time.RFC3339)
		m.Entries = slices.DeleteFunc(m.Entries, func(x claudeHookDirEntry) bool { return x.Dir == dir })
		m.Entries = append(m.Entries, e)
		// The manifest first: a crash after it still lets the entries go.
		if err := s.saveManifest(m); err != nil {
			return nil, false, err
		}
		saved = true
		if len(added) == 0 {
			return nil, false, nil
		}
		return hooksValue(ms, arrays, changed), true, nil
	}, true)
	if err != nil && saved {
		// settings.json was not written: the manifest goes back to what
		// it listed, so it never names entries that are not there.
		s.saveManifest(prev)
	}
	return hookCodedError(err)
}

// claudeHookOutcome is what removing the entries from one dir did.
type claudeHookOutcome string

const (
	claudeHookRemoved claudeHookOutcome = "removed"
	// claudeHookChanged: none of the entries was there as added; nothing
	// was written.
	claudeHookChanged claudeHookOutcome = "changed"
	// claudeHookMissing: the dir or its settings.json is gone.
	claudeHookMissing claudeHookOutcome = "missing"
)

// uninstall removes the entries the manifest lists from dir's
// settings.json, and forgets dir.
func (s *claudeHookInstaller) uninstall(dir string) (claudeHookOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := loadClaudeHookManifest(s.dir)
	e, ok := m.entry(dir)
	if !ok {
		return claudeHookMissing, nil
	}
	outcome := claudeHookChanged
	path := filepath.Join(dir, claudeSettingsFile)
	err := editClaudeSettingsKey(path, "hooks", func(old json.RawMessage, exists bool) (json.RawMessage, bool, error) {
		if !exists {
			return nil, false, nil
		}
		ms, arrays, err := eventArrays(old)
		if err != nil {
			return nil, false, nil
		}
		var changed []string
		for _, a := range e.Added {
			want := canonicalJSON(a.Entry)
			list := arrays[a.Event]
			if i := slices.IndexFunc(list, func(x json.RawMessage) bool { return canonicalJSON(x) == want }); i >= 0 {
				arrays[a.Event] = slices.Delete(list, i, i+1)
				changed = append(changed, a.Event)
				outcome = claudeHookRemoved
			}
		}
		if outcome != claudeHookRemoved {
			return nil, false, nil
		}
		v := hooksValue(ms, arrays, changed)
		if string(v) == "{}" && !e.HooksExisted {
			return nil, true, nil
		}
		return v, true, nil
	}, false)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		outcome, err = claudeHookMissing, nil
	case err != nil:
		return "", hookCodedError(err)
	}
	m.Entries = slices.DeleteFunc(m.Entries, func(x claudeHookDirEntry) bool { return x.Dir == dir })
	if err := s.saveManifest(m); err != nil {
		return "", err
	}
	if outcome == claudeHookRemoved && !statuslineLists(filepath.Join(filepath.Dir(s.dir), "plan-limits"), dir) {
		// The copy of settings.json goes with the last of Termote's changes.
		removeSettingsBackup(path)
	}
	return outcome, nil
}

// statuslineLists and claudeHookLists report whether the status line's or
// the hook's manifest (its dir under the state dir) still lists dir: the
// copy of its settings.json stays while either does.
func statuslineLists(manifestDir, dir string) bool {
	return slices.ContainsFunc(loadStatuslineManifest(manifestDir).Entries, func(x statuslineEntry) bool { return x.Dir == dir })
}

func claudeHookLists(manifestDir, dir string) bool {
	_, ok := loadClaudeHookManifest(manifestDir).entry(dir)
	return ok
}

// uninstallAll removes the entries from every dir of the manifest.
func (s *claudeHookInstaller) uninstallAll() map[string]claudeHookOutcome {
	out := map[string]claudeHookOutcome{}
	for _, dir := range s.installedDirs() {
		o, err := s.uninstall(dir)
		if err != nil {
			o = claudeHookOutcome("failed")
		}
		out[dir] = o
	}
	return out
}

// installedFor reports whether path (a transcript) lies under a dir the
// hook is installed in, as given or with its symlinks resolved.
func (s *claudeHookInstaller) installedFor(path string) bool {
	if s == nil || !filepath.IsAbs(path) {
		return false
	}
	paths := []string{filepath.Clean(path)}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		paths = append(paths, real)
	}
	for _, dir := range s.installedDirs() {
		for _, p := range paths {
			if pathWithin(dir, p) {
				return true
			}
		}
	}
	return false
}

// restoreClaudeHooks removes, for uninstall, Termote's hook entries from
// every Claude config dir they were added to, and says what it did.
func (c *cli) restoreClaudeHooks() {
	dir := filepath.Join(c.stateDir(), "claude-hook")
	if len(loadClaudeHookManifest(dir).Entries) == 0 {
		return
	}
	s := newClaudeHookInstaller(dir, c.stableExe(), c.installKind())
	for d, o := range s.uninstallAll() {
		switch o {
		case claudeHookRemoved:
			c.infof("Removed Termote's hook for Claude Code questions from %s", filepath.Join(d, claudeSettingsFile))
		case claudeHookChanged:
			c.infof("Left the hooks in %s alone: Termote's entries were changed or removed after they were added", filepath.Join(d, claudeSettingsFile))
		case claudeHookMissing:
		default:
			c.warnf("Could not remove Termote's hook for Claude Code questions from %s (a copy of settings.json is kept beside it as %s)", filepath.Join(d, claudeSettingsFile), claudeSettingsFile+statuslineBackupSuffix)
		}
	}
}
