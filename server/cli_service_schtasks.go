package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The Windows supervisors live in a file without a _windows suffix: they only run
// commands through c.run and write files, so their tests run on every OS.

const windowsTaskName = "Termote"

// taskSupervisor runs serve as a Scheduled Task started at logon. The task
// restarts it after a failure (3 times, a minute apart).
type taskSupervisor struct{ c *cli }

func (t *taskSupervisor) Name() string    { return "scheduled task" }
func (t *taskSupervisor) AutoStart() bool { return true }

func (t *taskSupervisor) Available() bool {
	_, err := t.c.run.LookPath("schtasks")
	return err == nil
}

func (t *taskSupervisor) Installed() bool {
	_, err := t.schtasks("/Query", "/TN", windowsTaskName)
	return err == nil
}

func (t *taskSupervisor) schtasks(args ...string) ([]byte, error) {
	return t.c.run.Output("", nil, "schtasks", args...)
}

// windowsTaskXML is the task definition. The logon trigger and interactive
// token need no administrator rights. The action is wscript running a
// hidden launcher (a console program started by the task would open a
// window), which waits for serve and passes its exit status on.
func windowsTaskXML(user, launcher string) string {
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Termote server (written by termote start)</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + esc(user) + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + esc(user) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>StopExisting</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>wscript.exe</Command>
      <Arguments>` + esc(`"`+launcher+`"`) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// utf16File encodes s as UTF-16LE with a BOM, which schtasks /XML expects.
func utf16File(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for i, r := range u {
		b[2+2*i], b[3+2*i] = byte(r), byte(r>>8)
	}
	return b
}

// Install creates or replaces the task. The environment is inherited from the
// user's logon session, which already has the PATH psmux was installed to.
func (t *taskSupervisor) Install(exe string, _ map[string]string) error {
	user := t.c.commandLine("whoami")
	if user == "" {
		return errors.New("cannot tell the current user (whoami)")
	}
	if err := t.c.ensureStateDir(); err != nil {
		return err
	}
	launcher := t.launcherPath()
	if err := os.WriteFile(launcher, []byte(hiddenLauncher(exe, true)), 0o644); err != nil {
		return err
	}
	path := filepath.Join(t.c.stateDir(), "termote-task.xml")
	if err := os.WriteFile(path, utf16File(windowsTaskXML(user, launcher)), 0o600); err != nil {
		return err
	}
	defer os.Remove(path)
	if out, err := t.schtasks("/Create", "/TN", windowsTaskName, "/XML", path, "/F"); err != nil {
		return fmt.Errorf("schtasks /Create: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (t *taskSupervisor) Start() error {
	t.Stop()
	if _, err := t.schtasks("/Run", "/TN", windowsTaskName); err != nil {
		return fmt.Errorf("schtasks /Run: %w", err)
	}
	return nil
}

// Stop ends the task and, since /End may leave the server itself running,
// the server recorded in the PID file.
func (t *taskSupervisor) Stop() error {
	t.schtasks("/End", "/TN", windowsTaskName)
	return (&detachedSupervisor{c: t.c}).Stop()
}

func (t *taskSupervisor) Status() (bool, int, error) {
	p, ok := t.c.serverProcess()
	return ok, p.PID, nil
}

// RegisteredExe reads the binary the task runs, so update refuses a task
// another install registered: every install of this user shares the one
// task name. The task's action runs wscript on a launcher, whose path names
// the install's state dir, and the launcher names the binary. Task names are
// machine-wide and an elevated token reads every user's task, so a task
// whose principal is another account is never trusted: machine whereami
// runs the binary this returns.
func (t *taskSupervisor) RegisteredExe() (string, bool) {
	principal, command, args, ok := t.registeredAction()
	if !ok || !t.isCurrentUser(principal) {
		return "", false
	}
	if !strings.EqualFold(strings.TrimSuffix(windowsBase(command), ".exe"), "wscript") {
		// Not a launcher: the task runs the binary itself.
		return unquoteWindowsArg(command), command != ""
	}
	b, err := os.ReadFile(unquoteWindowsArg(args))
	if err != nil {
		return "", false
	}
	return launcherExe(string(b))
}

// isCurrentUser reports whether a task's principal is the user running this
// command: the task file names it as whoami prints it (start registers it
// so), schtasks /Query /XML by its SID.
func (t *taskSupervisor) isCurrentUser(id string) bool {
	if id == "" {
		return false
	}
	if strings.HasPrefix(strings.ToUpper(id), "S-1-") {
		// "domain\user","S-1-5-21-..."
		_, sid, ok := strings.Cut(t.c.commandLine("whoami", "/user", "/fo", "csv", "/nh"), `","`)
		return ok && strings.EqualFold(strings.TrimSuffix(sid, `"`), id)
	}
	return strings.EqualFold(t.c.commandLine("whoami"), id)
}

// registeredAction returns the principal of the task and the Command and
// Arguments of its action.
// The task file under %SystemRoot%\System32\Tasks is UTF-16 and readable
// by the user who registered it; schtasks /Query /XML is the fallback, but
// it prints in the console's code page while declaring UTF-16, so a path
// that is not valid UTF-8 there is not trusted.
func (t *taskSupervisor) registeredAction() (principal, command, args string, ok bool) {
	if b, err := os.ReadFile(t.taskFile()); err == nil {
		if text, ok := decodeUTF16(b); ok {
			return parseTaskAction(text)
		}
	}
	out, err := t.schtasks("/Query", "/TN", windowsTaskName, "/XML")
	if err != nil || !utf8.Valid(out) {
		return "", "", "", false
	}
	return parseTaskAction(string(out))
}

// taskFile is where Windows stores the task's definition.
func (t *taskSupervisor) taskFile() string {
	return filepath.Join(t.c.envDir("SystemRoot", `C:\Windows`), "System32", "Tasks", windowsTaskName)
}

// decodeUTF16 decodes UTF-16LE text that starts with its BOM.
func decodeUTF16(b []byte) (string, bool) {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE || len(b)%2 != 0 {
		return "", false
	}
	u := make([]uint16, 0, len(b)/2-1)
	for i := 2; i < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u)), true
}

// parseTaskAction reads the first principal and the first Exec action of a
// task definition. The text is already decoded, whatever encoding its
// declaration names.
func parseTaskAction(text string) (principal, command, args string, ok bool) {
	var task struct {
		Principals []struct {
			UserID string `xml:"UserId"`
		} `xml:"Principals>Principal"`
		Exec []struct {
			Command   string `xml:"Command"`
			Arguments string `xml:"Arguments"`
		} `xml:"Actions>Exec"`
	}
	d := xml.NewDecoder(strings.NewReader(text))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if d.Decode(&task) != nil || len(task.Exec) == 0 || len(task.Principals) == 0 {
		return "", "", "", false
	}
	e := task.Exec[0]
	return strings.TrimSpace(task.Principals[0].UserID), strings.TrimSpace(e.Command), strings.TrimSpace(e.Arguments), true
}

// windowsBase is the last element of a Windows path, quotes removed.
func windowsBase(p string) string {
	p = unquoteWindowsArg(p)
	return p[strings.LastIndexAny(p, `\/`)+1:]
}

// unquoteWindowsArg removes the quotes around one command-line argument.
func unquoteWindowsArg(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// launcherExe reads the binary out of a hiddenLauncher script, undoing its
// doubled quotes.
func launcherExe(vbs string) (string, bool) {
	_, rest, ok := strings.Cut(vbs, `"""`)
	if !ok {
		return "", false
	}
	quoted, _, ok := strings.Cut(rest, `"" serve --service"`)
	if !ok || quoted == "" {
		return "", false
	}
	return strings.ReplaceAll(quoted, `""`, `"`), true
}

// launcherPath is the hidden launcher the task runs.
func (t *taskSupervisor) launcherPath() string {
	return filepath.Join(t.c.stateDir(), "termote-task.vbs")
}

func (t *taskSupervisor) Uninstall() error {
	t.Stop()
	removeFile(t.launcherPath())
	if t.Installed() {
		if _, err := t.schtasks("/Delete", "/TN", windowsTaskName, "/F"); err != nil {
			return fmt.Errorf("schtasks /Delete: %w", err)
		}
	}
	return nil
}

// startupSupervisor is the fallback when a Scheduled Task cannot be created
// (company policy): a hidden launcher in the user's Startup folder starts
// serve at logon. Nothing restarts it after a crash.
type startupSupervisor struct{ c *cli }

func (s *startupSupervisor) Name() string    { return "startup folder" }
func (s *startupSupervisor) AutoStart() bool { return true }

// Available is false: it is only chosen when the task fails (see start).
func (s *startupSupervisor) Available() bool { return false }

func (s *startupSupervisor) launcherPath() string {
	appData := s.c.envDir("APPDATA", filepath.Join(s.c.home, "AppData", "Roaming"))
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "Termote.vbs")
}

func (s *startupSupervisor) Installed() bool { return fileExists(s.launcherPath()) }

// hiddenLauncher is a VBScript that runs `<exe> serve --service` without a
// window; with wait it waits and exits with serve's status (for the task).
func hiddenLauncher(exe string, wait bool) string {
	cmd := `"""` + strings.ReplaceAll(exe, `"`, `""`) + `"" serve --service"`
	head := "' Written by termote start; termote uninstall removes it.\r\n"
	if wait {
		return head + `WScript.Quit CreateObject("WScript.Shell").Run(` + cmd + `, 0, True)` + "\r\n"
	}
	return head + `CreateObject("WScript.Shell").Run ` + cmd + `, 0, False` + "\r\n"
}

func (s *startupSupervisor) Install(exe string, _ map[string]string) error {
	if err := ensureDir(filepath.Dir(s.launcherPath())); err != nil {
		return err
	}
	return os.WriteFile(s.launcherPath(), []byte(hiddenLauncher(exe, false)), 0o644)
}

func (s *startupSupervisor) Start() error {
	s.Stop()
	if err := s.c.run.Run("", nil, "wscript.exe", s.launcherPath()); err != nil {
		return fmt.Errorf("start %s: %w", s.launcherPath(), err)
	}
	return nil
}

func (s *startupSupervisor) Stop() error { return (&detachedSupervisor{c: s.c}).Stop() }

func (s *startupSupervisor) Status() (bool, int, error) {
	p, ok := s.c.serverProcess()
	return ok, p.PID, nil
}

func (s *startupSupervisor) Uninstall() error {
	s.Stop()
	return removeFile(s.launcherPath())
}
