package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newTestInstaller(t *testing.T) (*statuslineInstaller, string) {
	t.Helper()
	claude := filepath.Join(t.TempDir(), ".claude")
	if err := os.MkdirAll(claude, 0o700); err != nil {
		t.Fatal(err)
	}
	s := newStatuslineInstaller(filepath.Join(t.TempDir(), "plan-limits"), "/opt/termote/current/bin/termote", "release")
	s.goos = "linux"
	s.managed = []string{filepath.Join(t.TempDir(), "managed-settings.json")}
	return s, canonicalDir(claude)
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const userSettings = `{
  "model": "opus",
  "statusLine": {
    "type": "command",
    "command": "printf \"%s\\n\" \"$(jq -r .model.display_name)\"",
    "padding": 1
  },
  "permissions": {
    "allow": ["Bash(ls:*)"]
  },
  "zeta": true
}
`

func TestStatuslineInstallAndRestore(t *testing.T) {
	s, dir := newTestInstaller(t)
	path := filepath.Join(dir, "settings.json")
	writeFile(t, path, userSettings)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	got := readTestFile(t, path)
	var v map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("not JSON after install: %v\n%s", err, got)
	}
	if c := statusLineCommand(v["statusLine"]); c != "'/opt/termote/current/bin/termote' statusline" || !isStatuslineWrapper(c) {
		t.Fatalf("command = %q", c)
	}
	// The other keys and their order stay; padding is kept.
	if i, j, k := strings.Index(got, `"model"`), strings.Index(got, `"permissions"`), strings.Index(got, `"zeta"`); !(i < j && j < k) {
		t.Fatalf("order changed:\n%s", got)
	}
	if !strings.Contains(got, `"padding": 1`) || !strings.Contains(got, `"allow": ["Bash(ls:*)"]`) {
		t.Fatalf("lost content:\n%s", got)
	}
	if bak := readTestFile(t, path+statuslineBackupSuffix); bak != userSettings {
		t.Fatal("backup is not the original")
	}
	// Installing again changes nothing.
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if again := readTestFile(t, path); again != got {
		t.Fatalf("second install changed the file:\n%s", again)
	}
	if m := loadStatuslineManifest(s.dir); len(m.Entries) != 1 || isStatuslineWrapper(statusLineCommand(m.Entries[0].StatusLine)) {
		t.Fatalf("manifest = %+v", m)
	}
	// Removing puts the original command back, quotes and all.
	o, err := s.uninstall(dir)
	if err != nil || o != statuslineRestored {
		t.Fatalf("= %v, %v", o, err)
	}
	json.Unmarshal([]byte(readTestFile(t, path)), &v)
	var orig map[string]json.RawMessage
	json.Unmarshal([]byte(userSettings), &orig)
	if statusLineCommand(v["statusLine"]) != statusLineCommand(orig["statusLine"]) {
		t.Fatalf("restored %s", v["statusLine"])
	}
	if len(loadStatuslineManifest(s.dir).Entries) != 0 {
		t.Fatal("manifest still lists the dir")
	}
}

func TestStatuslineWithoutSettings(t *testing.T) {
	s, dir := newTestInstaller(t)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "settings.json")
	if !isStatuslineWrapper(statusLineCommand(json.RawMessage(mustMember(t, path, "statusLine")))) {
		t.Fatal("no wrapper in a new settings.json")
	}
	if _, err := s.uninstall(dir); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(readTestFile(t, path)); got != "{}" {
		t.Fatalf("after removing: %s", got)
	}
}

func mustMember(t *testing.T, path, key string) string {
	t.Helper()
	var v map[string]json.RawMessage
	if err := json.Unmarshal([]byte(readTestFile(t, path)), &v); err != nil {
		t.Fatal(err)
	}
	return string(v[key])
}

func TestStatuslineChangedByTheUserIsKept(t *testing.T) {
	s, dir := newTestInstaller(t)
	path := filepath.Join(dir, "settings.json")
	writeFile(t, path, userSettings)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	mine := `{"statusLine":{"type":"command","command":"my-new-line"}}`
	writeFile(t, path, mine)
	o, err := s.uninstall(dir)
	if err != nil || o != statuslineChanged {
		t.Fatalf("= %v, %v", o, err)
	}
	if readTestFile(t, path) != mine {
		t.Fatal("the user's status line was overwritten")
	}
}

func TestStatuslineSymlinkedSettings(t *testing.T) {
	s, dir := newTestInstaller(t)
	dotfiles := t.TempDir()
	target := filepath.Join(dotfiles, "claude-settings.json")
	writeFile(t, target, userSettings)
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
	if !isStatuslineWrapper(statusLineCommand(json.RawMessage(mustMember(t, target, "statusLine")))) {
		t.Fatal("the target was not written")
	}
}

func TestStatuslineRefusals(t *testing.T) {
	s, dir := newTestInstaller(t)
	writeFile(t, filepath.Join(dir, "settings.json"), `{"broken": `)
	if err := s.install(dir); !errors.Is(err, errStatuslineUnreadable) {
		t.Fatalf("unreadable = %v", err)
	}
	if len(loadStatuslineManifest(s.dir).Entries) != 0 {
		t.Fatal("manifest written for a refused install")
	}
	writeFile(t, s.managed[0], `{"statusLine":{"type":"command","command":"corp"}}`)
	if err := s.install(dir); !errors.Is(err, errStatuslineManaged) {
		t.Fatalf("managed = %v", err)
	}
	for _, kind := range []string{"unknown", "container"} {
		s.kind = kind
		if err := s.install(dir); !errors.Is(err, errStatuslineUnstable) {
			t.Fatalf("%s = %v", kind, err)
		}
	}
	// A checkout gets past the install kind (the policy still refuses it).
	s.kind = "checkout"
	if err := s.install(dir); !errors.Is(err, errStatuslineManaged) {
		t.Fatalf("checkout = %v", err)
	}
}

func TestStatuslineWrapperWithoutManifest(t *testing.T) {
	s, dir := newTestInstaller(t)
	path := filepath.Join(dir, "settings.json")
	writeFile(t, path, `{"statusLine":{"type":"command","command":"\"/old/termote\" statusline"}}`)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	m := loadStatuslineManifest(s.dir)
	if len(m.Entries) != 1 || string(m.Entries[0].StatusLine) != "null" {
		t.Fatalf("manifest = %+v", m)
	}
}

func TestStatuslineRetriesARacingWrite(t *testing.T) {
	_, dir := newTestInstaller(t)
	path := filepath.Join(dir, "settings.json")
	writeFile(t, path, `{"a":1}`)
	tries := 0
	err := editClaudeSettings(path, func(old json.RawMessage, exists bool) (json.RawMessage, bool, error) {
		tries++
		if tries == 1 {
			// Claude Code writes in between.
			future := time.Now().Add(time.Hour)
			writeFile(t, path, `{"a":2}`)
			os.Chtimes(path, future, future)
		}
		return json.RawMessage(`{"command":"x"}`), true, nil
	}, false)
	if err != nil || tries != 2 {
		t.Fatalf("= %v after %d tries", err, tries)
	}
	if !strings.Contains(readTestFile(t, path), `"a": 2`) {
		t.Fatalf("the racing write was lost: %s", readTestFile(t, path))
	}
	err = editClaudeSettings(path, func(json.RawMessage, bool) (json.RawMessage, bool, error) {
		future := time.Now().Add(time.Duration(tries) * time.Hour)
		tries++
		writeFile(t, path, `{"a":3}`)
		os.Chtimes(path, future, future)
		return json.RawMessage(`{"command":"x"}`), true, nil
	}, false)
	if !errors.Is(err, errStatuslineBusy) {
		t.Fatalf("always racing = %v", err)
	}
}

func TestIsStatuslineWrapper(t *testing.T) {
	for cmd, want := range map[string]bool{
		"'/home/u/.local/share/termote/current/bin/termote' statusline":         true,
		`"C:\Users\u\AppData\Local\termote\current\bin\termote.exe" statusline`: true,
		"/opt/homebrew/opt/termote/bin/termote statusline":                      true,
		"termote-dev statusline":          true,
		"my-statusline":                   false,
		"/usr/bin/other statusline":       false,
		"'/x/termote' statusline --extra": false,
	} {
		if got := isStatuslineWrapper(cmd); got != want {
			t.Errorf("%q = %v", cmd, got)
		}
	}
}

func TestStatuslineHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs the user's command with /bin/sh")
	}
	tc := newTestCLI(t, runtime.GOOS)
	claude := filepath.Join(tc.home, ".claude")
	os.MkdirAll(claude, 0o700)
	dir := canonicalDir(claude)
	s := newStatuslineInstaller(filepath.Join(tc.stateDir(), "plan-limits"), "/x/termote", "release")
	s.mu.Lock()
	s.saveManifest(statuslineManifest{Entries: []statuslineEntry{{Dir: dir,
		StatusLine: json.RawMessage(`{"type":"command","command":"read l; echo \"mine:$l:$TERMOTE_STATUSLINE\"; exit 3"}`)}}})
	s.mu.Unlock()
	tc.in = bufio.NewReader(strings.NewReader("hello\n"))
	err := tc.cmdStatusline(nil)
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 3 {
		t.Fatalf("exit = %v", err)
	}
	if got := tc.stdout.String(); got != "mine:hello:1\n" {
		t.Fatalf("stdout = %q", got)
	}
	// Run by itself (a status line pointing back at Termote): an empty line.
	tc.stdout.Reset()
	tc.env[statuslineEnvGuard] = "1"
	if err := tc.cmdStatusline(nil); err != nil || tc.stdout.String() != "\n" {
		t.Fatalf("guarded = %v %q", err, tc.stdout.String())
	}
}

func TestStatuslineHookSendsWithin(t *testing.T) {
	tc := newTestCLI(t, runtime.GOOS)
	orig := dialLocalServer
	block, called := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(block); dialLocalServer = orig })
	dialLocalServer = func(string, int) (net.Conn, error) {
		close(called)
		<-block
		return nil, errors.New("closed")
	}
	b, err := os.ReadFile("testdata/plan_limits/claude_statusline.json")
	if err != nil {
		t.Fatal(err)
	}
	tc.in = bufio.NewReader(strings.NewReader(string(b)))
	start := time.Now()
	if err := tc.cmdStatusline(nil); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	// The hook's goroutine outlives it: it has read dialLocalServer once it
	// calls it, and only then may the variable be put back.
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("the hook never called the server")
	}
	if took > statuslineReportWait+100*time.Millisecond {
		t.Fatalf("the hook took %v with a server that never answers", took)
	}
}

func TestStatuslineShell(t *testing.T) {
	none := func(string) string { return "" }
	noGit := func(string) (string, error) { return "", errors.New("no") }
	exists := func(p string) bool { return strings.HasSuffix(p, "bash.exe") }
	if n, a := statuslineShell("linux", none, noGit, exists); n != "/bin/sh" || a[0] != "-c" {
		t.Fatal(n, a)
	}
	git := func(string) (string, error) { return `C:\Program Files\Git\cmd\git.exe`, nil }
	if n, _ := statuslineShell("windows", none, git, exists); !strings.HasSuffix(n, `bin\bash.exe`) && !strings.HasSuffix(n, "bin/bash.exe") {
		t.Fatal(n)
	}
	env := func(k string) string {
		if k == "CLAUDE_CODE_GIT_BASH_PATH" {
			return `D:\Git\bin\bash.exe`
		}
		return ""
	}
	if n, _ := statuslineShell("windows", env, git, exists); n != `D:\Git\bin\bash.exe` {
		t.Fatal(n)
	}
	if n, _ := statuslineShell("windows", none, noGit, func(string) bool { return false }); n != "cmd.exe" {
		t.Fatal(n)
	}
}

func TestLightSavedPort(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if p := tc.lightSavedPort(); p != tc.defaultPort() {
		t.Fatalf("no config = %d", p)
	}
	writeFile(t, tc.configFile(), "# x\nTERMOTE_SAVED_PASS=\"enc\"\nTERMOTE_PORT=\"7799\"\n")
	if p := tc.lightSavedPort(); p != 7799 {
		t.Fatalf("= %d", p)
	}
	tw := newTestCLI(t, "windows")
	writeFile(t, tw.configFile(), "\xef\xbb\xbf{\"Port\": 7811, \"EncryptedPass\": \"x\"}")
	if p := tw.lightSavedPort(); p != 7811 {
		t.Fatalf("windows = %d", p)
	}
}

func TestUninstallRestoresStatusline(t *testing.T) {
	tc := newTestCLI(t, "linux")
	claude := filepath.Join(tc.home, ".claude")
	writeFile(t, filepath.Join(claude, "settings.json"), userSettings)
	dir := canonicalDir(claude)
	s := newStatuslineInstaller(filepath.Join(tc.stateDir(), "plan-limits"), "/x/termote", "release")
	s.goos = "linux"
	s.managed = nil
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if err := savePlanConsent(s.dir, planConsent{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	tc.restoreStatuslines()
	tc.revokePlanLimits()
	if c := statusLineCommand(json.RawMessage(mustMember(t, filepath.Join(claude, "settings.json"), "statusLine"))); isStatuslineWrapper(c) {
		t.Fatal("uninstall left the wrapper")
	}
	if loadPlanConsent(s.dir).Enabled {
		t.Fatal("uninstall left the consent")
	}
	if !strings.Contains(tc.stdout.String(), "Put back Claude Code's status line") {
		t.Fatalf("stdout = %s", tc.stdout.String())
	}
}

// The copy of settings.json goes once the original is back, and the
// user's command comes back byte for byte (& is not escaped).
func TestStatuslineRestoreRemovesTheCopy(t *testing.T) {
	s, dir := newTestInstaller(t)
	path := filepath.Join(dir, "settings.json")
	orig := `{"statusLine":{"type":"command","command":"a > b && c"}}`
	writeFile(t, path, orig)
	if err := s.install(dir); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readTestFile(t, filepath.Join(s.dir, statuslineManifestFile)), `\u0026`) {
		t.Fatalf("the manifest escaped the user's command: %s", readTestFile(t, filepath.Join(s.dir, statuslineManifestFile)))
	}
	if _, err := s.uninstall(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + statuslineBackupSuffix); !os.IsNotExist(err) {
		t.Fatal("the copy of settings.json stayed")
	}
	if !strings.Contains(readTestFile(t, path), `"a > b && c"`) {
		t.Fatalf("restored %s", readTestFile(t, path))
	}
}

// helperStatuslineHook is `termote statusline` with the real process
// environment (HOME, XDG_*, CLAUDE_CONFIG_DIR set by the test).
func helperStatuslineHook() {
	c := &cli{
		out:    os.Stdout,
		errOut: os.Stderr,
		in:     bufio.NewReader(os.Stdin),
		home:   os.Getenv("HOME"),
		goos:   runtime.GOOS,
		getenv: os.Getenv,
	}
	if err := c.cmdStatusline(nil); err != nil {
		os.Exit(1)
	}
}
