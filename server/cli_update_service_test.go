package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// registeredService is fakeService whose registration runs exe.
type registeredService struct {
	*fakeService
	exe string
}

func (r *registeredService) RegisteredExe() (string, bool) { return r.exe, r.exe != "" }

// A service registered from elsewhere (a checkout's dev shim) would keep
// running its own binary after the switch, and the update would roll back:
// it is refused before anything is downloaded or changed.
func TestUpdateRefusesAServiceRunningAnotherBinary(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: "/src/termote/server/termote-dev"}}
	if code := tc.main([]string{"update"}); code != 1 || !strings.Contains(tc.stderr.String(), "the service runs /src/termote/server/termote-dev, not this install") ||
		!strings.Contains(tc.stderr.String(), tc.currentExe()+" start") {
		t.Fatalf("code %d stderr %s", code, tc.stderr.String())
	}
	if fileExists(filepath.Join(tc.versionsDir(), "1.0.1")) || tc.currentVersion() != "1.0.0" || len(svc.calls) != 0 {
		t.Fatalf("the install changed (calls %v)", svc.calls)
	}
}

// A service that runs this install's current binary, under its own path or
// another path to the same file, updates.
func TestUpdateWithTheServiceOfThisInstall(t *testing.T) {
	for _, alias := range []bool{false, true} {
		tc, _, svc := setupUpdate(t)
		exe := tc.currentExe()
		if alias {
			if runtime.GOOS == "windows" {
				continue
			}
			link := filepath.Join(t.TempDir(), "data")
			if err := os.Symlink(tc.dataDir(), link); err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(tc.dataDir(), exe)
			exe = filepath.Join(link, rel)
		}
		tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: exe}}
		if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "1.0.1" {
			t.Fatalf("alias %v: code %d stderr %s", alias, code, tc.stderr.String())
		}
	}
}

func TestSystemdRegisteredExe(t *testing.T) {
	tc := newSystemdCLI(t)
	s := &systemdSupervisor{c: tc.cli}
	if _, ok := s.RegisteredExe(); ok {
		t.Fatal("no unit, yet an exe")
	}
	exe := `/home/u/a "b" $c %d\e/termote`
	writeFile(t, s.unitPath(), systemdUnitFile(exe, "/l.log", nil))
	if got, ok := s.RegisteredExe(); !ok || got != exe {
		t.Fatalf("got %q, %v", got, ok)
	}
	writeFile(t, s.unitPath(), "[Service]\nExecStart=/bin/true\n")
	if _, ok := s.RegisteredExe(); ok {
		t.Fatal("unquoted ExecStart taken")
	}
}

func TestLaunchdRegisteredExe(t *testing.T) {
	tc := newTestCLI(t, "darwin")
	l := &launchdSupervisor{c: tc.cli}
	if _, ok := l.RegisteredExe(); ok {
		t.Fatal("no plist, yet an exe")
	}
	exe := "/Users/u/a & <b>/termote"
	writeFile(t, l.plistPath(), launchdPlist(exe, "/l.log", map[string]string{"PATH": "/usr/bin"}))
	if got, ok := l.RegisteredExe(); !ok || got != exe {
		t.Fatalf("got %q, %v", got, ok)
	}
	for _, body := range []string{"<plist></plist>", "<key>ProgramArguments</key><array>", "<key>ProgramArguments</key><string>a &bad; b</string>"} {
		writeFile(t, l.plistPath(), body)
		if got, ok := l.RegisteredExe(); ok {
			t.Errorf("%q: got %q", body, got)
		}
	}
}

// writeTask registers, in tc's fake Windows, the task start writes for the
// user whoami names, its launcher running exe. viaFile false leaves only
// schtasks /Query /XML.
func writeTask(t *testing.T, tc *testCLI, exe string, viaFile bool) *taskSupervisor {
	t.Helper()
	tc.runner.outputs["whoami"] = `BOX\u` + "\n"
	ts := &taskSupervisor{c: tc.cli}
	launcher := filepath.Join(t.TempDir(), "state dir", "termote-task.vbs")
	writeFile(t, launcher, hiddenLauncher(exe, true))
	def := windowsTaskXML(`BOX\u`, launcher)
	tc.runner.outputs["schtasks /Query /TN Termote"] = "Termote"
	if viaFile {
		writeFile(t, ts.taskFile(), string(utf16File(def)))
	} else {
		tc.runner.outputs["schtasks /Query /TN Termote /XML"] = def
	}
	return ts
}

func TestTaskRegisteredExe(t *testing.T) {
	tc := newTestCLI(t, "windows")
	ts := &taskSupervisor{c: tc.cli}
	if !strings.HasPrefix(ts.taskFile(), tc.env["SystemRoot"]) {
		t.Fatalf("task file %s outside the test's SystemRoot", ts.taskFile())
	}
	if _, ok := ts.RegisteredExe(); ok {
		t.Fatal("no task, yet an exe")
	}
	exe := `C:\Users\u\AppData\Local\other "x"\bin\termote.cmd`
	for _, viaFile := range []bool{true, false} {
		tc := newTestCLI(t, "windows")
		ts := writeTask(t, tc, exe, viaFile)
		if got, ok := ts.RegisteredExe(); !ok || got != exe {
			t.Fatalf("viaFile %v: got %q, %v", viaFile, got, ok)
		}
	}

	// Task names are machine-wide and an elevated token reads every user's
	// task: one whose principal is another account is never trusted.
	for _, viaFile := range []bool{true, false} {
		tc := newTestCLI(t, "windows")
		ts := writeTask(t, tc, exe, viaFile)
		tc.runner.outputs["whoami"] = `BOX\admin` + "\n"
		if got, ok := ts.RegisteredExe(); ok {
			t.Fatalf("viaFile %v: another user's task taken: %q", viaFile, got)
		}
		tc.runner.outputs["whoami"] = `box\U` + "\n"
		if _, ok := ts.RegisteredExe(); !ok {
			t.Fatalf("viaFile %v: whoami's case differs, yet refused", viaFile)
		}
	}
	// schtasks /Query /XML names the principal by its SID.
	tc = newTestCLI(t, "windows")
	ts = writeTask(t, tc, exe, false)
	sidTask := strings.Replace(tc.runner.outputs["schtasks /Query /TN Termote /XML"], "<UserId>BOX\\u</UserId>\n      <LogonType>", "<UserId>S-1-5-21-1-1001</UserId>\n      <LogonType>", 1)
	if sidTask == tc.runner.outputs["schtasks /Query /TN Termote /XML"] {
		t.Fatal("no principal to replace")
	}
	tc.runner.outputs["schtasks /Query /TN Termote /XML"] = sidTask
	for sid, want := range map[string]bool{"S-1-5-21-1-1001": true, "S-1-5-21-1-1002": false, "": false} {
		delete(tc.runner.outputs, "whoami /user /fo csv /nh")
		if sid != "" {
			tc.runner.outputs["whoami /user /fo csv /nh"] = `"box\u","` + sid + `"` + "\r\n"
		}
		if _, ok := ts.RegisteredExe(); ok != want {
			t.Errorf("sid %q: ok %v", sid, ok)
		}
	}
	tc.runner.outputs["schtasks /Query /TN Termote /XML"] = `<Task><Principals><Principal><UserId></UserId></Principal></Principals><Actions><Exec><Command>C:\x.exe</Command></Exec></Actions></Task>`
	if _, ok := ts.RegisteredExe(); ok {
		t.Error("a task without a principal taken")
	}

	// schtasks prints in the console code page while declaring UTF-16: a
	// path that is not UTF-8 there is not trusted.
	tc = newTestCLI(t, "windows")
	ts = &taskSupervisor{c: tc.cli}
	tc.runner.outputs["schtasks /Query /TN Termote /XML"] = "<Task><Actions><Exec><Command>wscript.exe</Command><Arguments>\"C:\\\x9an\\t.vbs\"</Arguments></Exec></Actions></Task>"
	if got, ok := ts.RegisteredExe(); ok {
		t.Fatalf("code page text taken: %q", got)
	}

	// A task file that is not UTF-16 falls back to schtasks.
	writeFile(t, ts.taskFile(), "<Task/>")
	if _, ok := ts.RegisteredExe(); ok {
		t.Fatal("exe from nothing")
	}

	tc.runner.outputs["whoami"] = `BOX\u` + "\n"
	const principal = `<Principals><Principal><UserId>BOX\u</UserId></Principal></Principals>`
	for name, def := range map[string]string{
		"direct":    `<Task>` + principal + `<Actions><Exec><Command>"C:\Tools\termote.exe"</Command><Arguments>serve</Arguments></Exec></Actions></Task>`,
		"no action": `<Task>` + principal + `<Actions></Actions></Task>`,
		"bad xml":   `<Task><Actions>`,
		"no file":   `<Task>` + principal + `<Actions><Exec><Command>C:\Windows\System32\WScript.exe</Command><Arguments>"` + filepath.Join(t.TempDir(), "gone.vbs") + `"</Arguments></Exec></Actions></Task>`,
	} {
		writeFile(t, ts.taskFile(), string(utf16File(def)))
		got, ok := ts.RegisteredExe()
		if want := name == "direct"; ok != want || want && got != `C:\Tools\termote.exe` {
			t.Errorf("%s: got %q, %v", name, got, ok)
		}
	}
	for _, b := range [][]byte{{0xFF}, {0xFF, 0xFE, 'a'}, {0xFE, 0xFF, 0, 'a'}} {
		if _, ok := decodeUTF16(b); ok {
			t.Errorf("decodeUTF16(%v) ok", b)
		}
	}
	for _, vbs := range []string{"", `Run("C:\x serve")`, `Run("""C:\x"" other")`, `Run("""" serve --service")`} {
		if got, ok := launcherExe(vbs); ok {
			t.Errorf("launcherExe(%q) = %q", vbs, got)
		}
	}
	if got, ok := launcherExe(hiddenLauncher(`C:\a b\termote.exe`, false)); !ok || got != `C:\a b\termote.exe` {
		t.Errorf("startup launcher: %q %v", got, ok)
	}
}

// Every install of a Windows user shares the task named Termote: update
// from an install whose task another one registered refuses before it
// downloads, changes or restarts anything.
func TestUpdateRefusesTheTaskOfAnotherInstall(t *testing.T) {
	tc := newTestCLI(t, "windows")
	writeFile(t, tc.versionBinary("1.0.0"), "MZ 1.0.0")
	if err := tc.setPointer("current", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	tc.exe = tc.versionBinary("1.0.0")
	tc.runner.paths["schtasks"] = true
	other := `C:\Users\u\AppData\Local\termote\bin\termote.cmd`
	writeTask(t, tc, other, true)
	if code := tc.main([]string{"update"}); code != 1 || !strings.Contains(tc.stderr.String(), "the service runs "+other+", not this install") ||
		!strings.Contains(tc.stderr.String(), tc.currentExe()+" start") {
		t.Fatalf("code %d stderr %s", code, tc.stderr.String())
	}
	for _, call := range tc.runner.calls {
		if strings.HasPrefix(call, "schtasks ") && !strings.HasPrefix(call, "schtasks /Query ") {
			t.Errorf("update ran %q", call)
		}
	}
	if fileExists(filepath.Join(tc.versionsDir(), "1.0.1")) || tc.currentVersion() != "1.0.0" {
		t.Fatal("the install changed")
	}
}

// taskService is fakeService whose registration a task supervisor reads.
type taskService struct {
	*fakeService
	task *taskSupervisor
}

func (s *taskService) RegisteredExe() (string, bool) { return s.task.RegisteredExe() }

// The task of this install, whose launcher runs its current binary, updates.
func TestUpdateWithTheTaskOfThisInstall(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	tc.testSupervisors = []supervisor{&taskService{fakeService: svc, task: writeTask(t, tc, tc.currentExe(), true)}}
	if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "1.0.1" {
		t.Fatalf("code %d stderr %s", code, tc.stderr.String())
	}
}

// A path no longer there (the other install removed) still compares by name
// on Windows, ignoring case like its file system.
func TestSameFileIgnoresCaseOnWindows(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "Gone", "termote.cmd"), ""
	b = strings.ToUpper(a)
	if got := sameFile(a, b); got != (runtime.GOOS == "windows") {
		t.Fatalf("sameFile(%q, %q) = %v on %s", a, b, got, runtime.GOOS)
	}
}

// The check of an install whose service runs another binary names no
// command and no update, as update itself refuses: the desktop app, which
// runs this install's CLI for the server it reaches, then updates only
// itself. The service of this install keeps the command.
func TestUpdateCheckWithAServiceRunningAnotherBinary(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: "/src/termote/server/termote-dev"}}
	want := updateCheck{Current: "1.0.0", Latest: "1.0.1", Install: "release", Reason: "service_elsewhere"}
	if got := readCheck(t, tc); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	tc.stdout.Reset()
	if code := tc.main([]string{"update", "--check"}); code != 0 ||
		tc.stdout.String() != "The service runs another Termote than this install (v1.0.0), so termote update does not update it; the newest release is v1.0.1.\n" {
		t.Fatalf("text: %d %q", code, tc.stdout.String())
	}

	tc.apiBase = "http://127.0.0.1:1"
	if got := readCheck(t, tc); got.Reason != "unreachable" || got.Command != "" {
		t.Errorf("unreachable: %+v", got)
	}

	tc, _, svc = setupUpdate(t)
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: tc.currentExe()}}
	if got := readCheck(t, tc); got.Command != updateCommandRelease || !got.UpdateAvailable || got.Reason != "" {
		t.Errorf("this install's service: %+v", got)
	}
}

// restart never registers the service again: when the registration runs
// another binary (a checkout's dev shim), that binary answers with its own
// version, and restart takes any. Only its own registration must answer
// with this binary's version.
func TestRestartTakesTheVersionOfAServiceRunningAnotherBinary(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	svc.broken["1.0.0"] = "wrong" // answers 0.0.1, the other binary's version
	dev := filepath.Join(t.TempDir(), "server", "termote-dev")
	writeFile(t, dev, "ELF dev")
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: dev}}
	for _, args := range [][]string{{"restart"}, {"restart", "--allow-host=c.lan"}} {
		tc.stdout.Reset()
		tc.stderr.Reset()
		if code := tc.main(args); code != 0 || !strings.Contains(tc.stdout.String(), "Termote restarted") {
			t.Fatalf("%v: code %d\n%s%s", args, code, tc.stdout.String(), tc.stderr.String())
		}
	}
	if cfg, _ := tc.loadConfig(); !slices.Contains(cfg.AllowHosts, "c.lan") {
		t.Errorf("options not saved: %+v", cfg)
	}

	// On Windows the install's own binary is a termote.cmd the test layout
	// lacks, and restart refuses a registration naming a missing binary.
	if !fileExists(tc.currentExe()) {
		writeFile(t, tc.currentExe(), "@echo off")
	}
	tc.testSupervisors = []supervisor{&registeredService{fakeService: svc, exe: tc.currentExe()}}
	tc.stderr.Reset()
	if code := tc.main([]string{"restart"}); code == 0 || !strings.Contains(tc.stderr.String(), "version 0.0.1 answers, expected 1.0.0") {
		t.Fatalf("own registration: code %d stderr %s", code, tc.stderr.String())
	}
}
