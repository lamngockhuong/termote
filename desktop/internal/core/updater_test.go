package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

// fakeSpawn answers each command by its last two words: what it prints and
// how it ends; a hold blocks its end until released (nothing kills it).
type fakeSpawn struct {
	mu    sync.Mutex
	runs  [][]string
	out   map[string]string
	fail  map[string]bool
	hold  map[string]chan struct{}
	start map[string]error
}

func newFakeSpawn() *fakeSpawn {
	return &fakeSpawn{out: map[string]string{}, fail: map[string]bool{}, hold: map[string]chan struct{}{}, start: map[string]error{}}
}

func spawnKey(argv []string) string {
	if len(argv) < 2 {
		return strings.Join(argv, " ")
	}
	return strings.Join(argv[len(argv)-2:], " ")
}

func (f *fakeSpawn) spawn(argv []string, out io.Writer) (func() error, error) {
	f.mu.Lock()
	f.runs = append(f.runs, argv)
	k := spawnKey(argv)
	text, fail, hold, err := f.out[k], f.fail[k], f.hold[k], f.start[k]
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return func() error {
		_, _ = io.WriteString(out, text)
		if hold != nil {
			<-hold
		}
		if fail {
			return errors.New("exit status 1")
		}
		return nil
	}, nil
}

func (f *fakeSpawn) ran() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.runs...)
}

// testUpdater is an updater with the fake spawn, a status answering
// version, and a clock; done receives each run's end.
func testUpdater(t *testing.T, version string) (*Updater, *fakeSpawn, *fakeClock, chan bool) {
	t.Helper()
	sp := newFakeSpawn()
	u := NewUpdater(sp.spawn, func(ctx context.Context, argv []string) ([]byte, error) {
		return []byte(`{"running":true,"version":"` + version + `"}`), nil
	})
	clock := newFakeClock()
	u.now = clock.now
	done := make(chan bool, 4)
	u.Done = func(_ Target, ok bool) { done <- ok }
	return u, sp, clock, done
}

func waitDone(t *testing.T, done chan bool) bool {
	t.Helper()
	select {
	case ok := <-done:
		return ok
	case <-time.After(5 * time.Second):
		t.Fatal("the run did not end")
		return false
	}
}

func TestUpdaterRunsUpdate(t *testing.T) {
	u, sp, _, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	sp.out["/x/termote update"] = "[INFO] Checking for updates...\n\x1b[32m[INFO]\x1b[0m Updating v2.37.0 -> v2.40.0\n"
	if st := u.Status(tg); st.State != UpdateIdle || st.Target != "This computer" {
		t.Fatalf("idle: %+v", st)
	}
	if !u.Begin(tg, "2.37.0") || u.Begin(tg, "2.37.0") || !u.Busy(tg) {
		t.Fatal("begin: one at a time")
	}
	if st := u.Status(tg); st.State != UpdateConfirming || st.From != "2.37.0" {
		t.Fatalf("confirming: %+v", st)
	}
	u.Start(tg, false)
	if !waitDone(t, done) {
		t.Fatal("not ok")
	}
	st := u.Status(tg)
	if st.State != UpdateDone || st.Message != "Termote on This computer now runs v2.40.0." ||
		!reflect.DeepEqual(st.Lines, []string{"[INFO] Checking for updates...", "[INFO] Updating v2.37.0 -> v2.40.0"}) {
		t.Fatalf("done: %+v", st)
	}
	if runs := sp.ran(); len(runs) != 1 || !reflect.DeepEqual(runs[0], []string{"/x/termote", "update"}) {
		t.Fatalf("runs %q", runs)
	}
	if u.Busy(tg) {
		t.Fatal("busy after the end")
	}
}

// A dialog left unanswered (or never shown) stops blocking the target.
func TestUpdaterAskExpires(t *testing.T) {
	u, _, clock, _ := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	u.Begin(tg, "2.37.0")
	clock.add(updateAskWait - time.Second)
	if !u.Busy(tg) || u.Begin(tg, "2.37.0") || u.Status(tg).State != UpdateConfirming {
		t.Fatal("asked")
	}
	clock.add(2 * time.Second)
	if u.Busy(tg) || u.Status(tg).State != UpdateIdle {
		t.Fatal("still asked")
	}
	if !u.Begin(tg, "2.37.0") {
		t.Fatal("not asked again")
	}
}

// A run that left the version as it was says so (brew had nothing newer).
func TestUpdaterDoneSameVersion(t *testing.T) {
	u, _, _, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	u.Begin(tg, "2.40.0")
	u.Start(tg, false)
	waitDone(t, done)
	if st := u.Status(tg); st.State != UpdateDone || st.Message != "Termote on This computer still runs v2.40.0: it was already the newest release." {
		t.Fatalf("%+v", st)
	}
}

// A status without a version still ends as updated.
func TestUpdaterDoneWithoutVersion(t *testing.T) {
	u, _, _, done := testUpdater(t, "")
	tg := NativeTarget("/x/termote")
	u.Begin(tg, "")
	u.Start(tg, false)
	waitDone(t, done)
	if st := u.Status(tg); st.Message != "Termote on This computer was updated." {
		t.Fatalf("%+v", st)
	}
}

// A refusal (a checkout) is shown as written, without a retry; a failed
// attempt (it rolled back) offers one.
func TestUpdaterFailures(t *testing.T) {
	u, sp, clock, done := testUpdater(t, "2.37.0")
	tg := NativeTarget("/x/termote")
	sp.fail["/x/termote update"] = true
	sp.out["/x/termote update"] = "[ERROR] cannot update a git checkout; pull and rebuild instead\n"
	u.Begin(tg, "")
	u.Start(tg, false)
	if waitDone(t, done) {
		t.Fatal("ok")
	}
	st := u.Status(tg)
	if st.State != UpdateFailed || st.Retry || !strings.Contains(strings.Join(st.Lines, "\n"), "git checkout") ||
		st.Message != "The update did not complete. Termote said:" {
		t.Fatalf("refusal: %+v", st)
	}

	clock.add(updateGap)
	sp.out["/x/termote update"] = "[INFO] Updating v2.37.0 -> v2.40.0\n[ERROR] update to v2.40.0 failed; rolled back to v2.37.0, which is running\n"
	if !u.Begin(tg, "") {
		t.Fatal("begin after a failure")
	}
	u.Start(tg, false)
	waitDone(t, done)
	if st := u.Status(tg); !st.Retry || st.State != UpdateFailed {
		t.Fatalf("rolled back: %+v", st)
	}

	clock.add(updateGap)
	sp.start["/x/termote update"] = errors.New("exec: no such file")
	u.Begin(tg, "")
	u.Start(tg, false)
	waitDone(t, done)
	if st := u.Status(tg); st.State != UpdateFailed || !strings.Contains(strings.Join(st.Lines, "\n"), "no such file") {
		t.Fatalf("start failed: %+v", st)
	}
}

// update's Homebrew refusal leads to brew after a second yes; no is a
// cancelled run, and no brew found names the command.
func TestUpdaterHomebrewFromRefusal(t *testing.T) {
	u, sp, clock, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	sp.fail["/x/termote update"] = true
	sp.out["/x/termote update"] = "[ERROR] Termote was installed with Homebrew; update it with: brew upgrade termote && termote restart\n"
	steps := [][]string{{"/p/bin/brew", "upgrade", "termote"}, {"/p/bin/termote", "restart"}}
	u.Homebrew = func(Target) ([][]string, bool) { return steps, true }
	var asked int
	answer := true
	u.Confirm = func(Target) bool { asked++; return answer }

	u.Begin(tg, "")
	u.Start(tg, false)
	if !waitDone(t, done) || asked != 1 {
		t.Fatalf("brew: asked %d", asked)
	}
	if runs := sp.ran(); len(runs) != 3 || !reflect.DeepEqual(runs[1:], steps) {
		t.Fatalf("runs %q", runs)
	}

	clock.add(updateGap)
	answer = false
	u.Begin(tg, "")
	u.Start(tg, false)
	if waitDone(t, done) {
		t.Fatal("ok after no")
	}
	if st := u.Status(tg); st.Message != "Not updated: the brew update was cancelled." || len(sp.ran()) != 4 {
		t.Fatalf("no: %+v", st)
	}

	clock.add(updateGap)
	answer = true
	u.Homebrew = func(Target) ([][]string, bool) { return nil, false }
	u.Begin(tg, "")
	u.Start(tg, false)
	waitDone(t, done)
	if st := u.Status(tg); !strings.Contains(st.Message, "brew upgrade termote && termote restart") || st.Retry {
		t.Fatalf("no brew: %+v", st)
	}

	clock.add(updateGap)
	u.Confirm = nil
	u.Begin(tg, "")
	u.Start(tg, false)
	if waitDone(t, done) {
		t.Fatal("ok without a dialog")
	}
}

// Told of Homebrew by the check, brew runs at once; a failed step stops
// the run and offers a retry; a step Tool refused runs nothing.
func TestUpdaterHomebrewKnown(t *testing.T) {
	u, sp, clock, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	u.Homebrew = func(Target) ([][]string, bool) {
		return [][]string{{"/p/bin/brew", "upgrade", "termote"}, {"/p/bin/termote", "restart"}}, true
	}
	sp.fail["upgrade termote"] = true
	u.Begin(tg, "")
	u.Start(tg, true)
	if waitDone(t, done) {
		t.Fatal("ok")
	}
	st := u.Status(tg)
	if runs := sp.ran(); len(runs) != 1 || runs[0][0] != "/p/bin/brew" || !st.Retry || st.Message != "The Homebrew update did not complete:" {
		t.Fatalf("runs %q, %+v", runs, st)
	}

	clock.add(updateGap)
	u.Homebrew = func(Target) ([][]string, bool) { return [][]string{nil}, true }
	u.Begin(tg, "")
	u.Start(tg, true)
	if waitDone(t, done) {
		t.Fatal("ok with an empty step")
	}
}

// The app never kills a run: past updateSlow it only says so, and the run
// ends when the process does.
func TestUpdaterNeverKills(t *testing.T) {
	u, sp, clock, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	release := make(chan struct{})
	sp.hold["/x/termote update"] = release
	u.Begin(tg, "")
	u.Start(tg, false)
	clock.add(updateSlow)
	if st := u.Status(tg); st.State != UpdateRunning || !st.Slow {
		t.Fatalf("slow: %+v", st)
	}
	clock.add(24 * time.Hour)
	if u.Begin(tg, "") {
		t.Fatal("a second run while one runs")
	}
	select {
	case <-done:
		t.Fatal("ended before the process")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if !waitDone(t, done) {
		t.Fatal("not ok")
	}
}

// Starts are updateGap apart, a no drops the run, and Start without a
// question asked does nothing.
// Answered waits for the dialog: yes, no, an ask that ran out, the asking
// page gone, and no dialog at all.
func TestUpdaterAnswered(t *testing.T) {
	u, _, clock, done := testUpdater(t, "2.40.0")
	tg := NativeTarget("/x/termote")
	ctx := context.Background()
	if u.Answered(ctx, tg) {
		t.Fatal("none asked")
	}
	answer := func(say func()) bool {
		t.Helper()
		clock.add(updateGap)
		if !u.Begin(tg, "2.37.0") {
			t.Fatal("begin")
		}
		go func() { time.Sleep(20 * time.Millisecond); say() }()
		return u.Answered(ctx, tg)
	}
	if answer(func() { u.Cancel(tg) }) {
		t.Fatal("no read as yes")
	}
	if !answer(func() { u.Start(tg, false) }) {
		t.Fatal("yes read as no")
	}
	waitDone(t, done)
	if !u.Answered(ctx, tg) {
		t.Fatal("a run past its dialog")
	}
	clock.add(updateGap)
	u.Begin(tg, "2.37.0")
	clock.add(updateAskWait)
	if u.Answered(ctx, tg) {
		t.Fatal("an ask that ran out")
	}
	clock.add(updateGap)
	u.Begin(tg, "2.37.0")
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if u.Answered(gone, tg) || u.Status(tg).State != UpdateConfirming {
		t.Fatal("the page gone")
	}
}

func TestUpdaterBeginCancelStart(t *testing.T) {
	u, sp, clock, _ := testUpdater(t, "")
	a, b := NativeTarget("/x/termote"), WSLTarget("Ubuntu")
	u.Start(a, false)
	if !u.Begin(a, "") {
		t.Fatal("first")
	}
	u.Cancel(a)
	if u.Busy(a) || u.Status(a).State != UpdateIdle {
		t.Fatal("cancel")
	}
	if u.Begin(b, "") {
		t.Fatal("within the gap")
	}
	clock.add(updateGap)
	if !u.Begin(b, "") {
		t.Fatal("after the gap")
	}
	u.Cancel(a) // none asked: nothing
	if len(sp.ran()) != 0 {
		t.Fatal("ran without a yes")
	}
}

func TestWSLEnv(t *testing.T) {
	if got := wslEnv("termote", nil); got != nil {
		t.Fatalf("not wsl.exe: %q", got)
	}
	base := []string{"A=1", "WSL_UTF8=0"}
	got := wslEnv("C:/Windows/System32/WSL.EXE", base)
	if !reflect.DeepEqual(got, []string{"A=1", "WSL_UTF8=0", "WSL_UTF8=1"}) || len(base) != 2 {
		t.Fatalf("%q", got)
	}
	got = wslEnv("wsl.exe", nil)
	if len(got) == 0 || got[len(got)-1] != "WSL_UTF8=1" || len(got) != len(os.Environ())+1 {
		t.Fatalf("app env: %d", len(got))
	}
}

func TestLineTail(t *testing.T) {
	var l lineTail
	fmt.Fprint(&l, "\x1b[1;31mred\x1b[0m\tx\n10%\r50%\r100%\nbell\a‮end\npartial")
	if got := l.lines(); !reflect.DeepEqual(got, []string{"red x", "100%", "bellend", "partial"}) {
		t.Fatalf("%q", got)
	}
	// CRLF only ends the line: wsl.exe's own messages, in UTF-8 or
	// UTF-16LE (a NUL between CR and LF), the two cut between reads.
	var crlf lineTail
	fmt.Fprint(&crlf, "There is no distribution with the supplied name.\r")
	fmt.Fprint(&crlf, "\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\r\n10%\r20%")
	if got := crlf.lines(); !reflect.DeepEqual(got, []string{"There is no distribution with the supplied name.", "Error code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND", "20%"}) {
		t.Fatalf("crlf %q", got)
	}
	var wide lineTail
	for _, c := range utf16.Encode([]rune("Catastrophic failure\r\nError code: Wsl/E_UNEXPECTED\r\n")) {
		wide.Write([]byte{byte(c), byte(c >> 8)})
	}
	if got := wide.lines(); !reflect.DeepEqual(got, []string{"Catastrophic failure", "Error code: Wsl/E_UNEXPECTED"}) {
		t.Fatalf("utf-16 %q", got)
	}
	var many lineTail
	for i := range updateLines + 50 {
		fmt.Fprintf(&many, "line %d\n", i)
	}
	fmt.Fprint(&many, strings.Repeat("x", updateLineMax+10))
	got := many.lines()
	if len(got) != updateLines || got[0] != "line 51" || len([]rune(got[len(got)-1])) != updateLineMax {
		t.Fatalf("%d lines, first %q", len(got), got[0])
	}
	if !many.contains("line 249") || many.contains("line 0\n") {
		t.Fatal("contains")
	}
	// An escape and a UTF-8 character cut between two reads
	var cut lineTail
	for _, part := range []string{"a\x1b[3", "2mb\x1b", "[0mc \xe2\x9c", "\x93\n", "\x1b(B ok\n"} {
		cut.Write([]byte(part))
	}
	if got := cut.lines(); !reflect.DeepEqual(got, []string{"abc ✓", "(B ok"}) {
		t.Fatalf("cut: %q", got)
	}
}

// The prefix is found from a real Homebrew layout, symlinks and all; brew
// must be there.
func TestHomebrewSteps(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew runs on macOS and Linux")
	}
	prefix := filepath.Join(t.TempDir(), "homebrew")
	keg := filepath.Join(prefix, "Cellar", "termote", "2.40.0", "bin", "termote")
	mustWrite(t, keg)
	mustSymlink(t, "../Cellar/termote/2.40.0", filepath.Join(prefix, "opt", "termote"))
	mustSymlink(t, "../Cellar/termote/2.40.0/bin/termote", filepath.Join(prefix, "bin", "termote"))
	if _, ok := homebrewStepsOf(filepath.Join(prefix, "bin", "termote")); ok {
		t.Fatal("found without brew")
	}
	mustWrite(t, filepath.Join(prefix, "bin", "brew"))
	resolved, _ := filepath.EvalSymlinks(prefix)
	want := [][]string{{filepath.Join(resolved, "bin", "brew"), "upgrade", "termote"}, {filepath.Join(resolved, "bin", "termote"), "restart"}}
	for _, from := range []string{filepath.Join(prefix, "bin", "termote"), filepath.Join(prefix, "opt", "termote", "bin", "termote"), keg} {
		if got, ok := homebrewStepsOf(from); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q %v", from, got, ok)
		}
	}
	if got, ok := HomebrewSteps(NativeTarget(filepath.Join(prefix, "bin", "termote"))); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("target: %q", got)
	}

	// An opt dir that is no link (an older brew) is a prefix too.
	other := filepath.Join(t.TempDir(), "brew2")
	optBin := filepath.Join(other, "opt", "termote", "bin", "termote")
	mustWrite(t, optBin)
	mustWrite(t, filepath.Join(other, "bin", "brew"))
	if got, ok := homebrewStepsOf(optBin); !ok || got[0][0] != filepath.Join(mustResolve(t, other), "bin", "brew") {
		t.Errorf("opt dir: %q %v", got, ok)
	}

	installer := filepath.Join(t.TempDir(), ".local", "share", "termote", "versions", "2.40.0", "bin", "termote")
	mustWrite(t, installer)
	for _, p := range []string{installer, filepath.Join(t.TempDir(), "missing"), filepath.Join(other, "opt", "termote", "bin", "other")} {
		if _, ok := homebrewStepsOf(p); ok {
			t.Errorf("%s: found", p)
		}
	}
	for _, p := range []string{"/x/Cellar/other/1/bin/termote", "/x/Cellar/termote/1/bin/brew", "/x/Cellar/termote/1/sbin/termote"} {
		if _, ok := homebrewPrefixOf(p); ok {
			t.Errorf("%s: a prefix", p)
		}
	}

	w := WSLTarget("Ubuntu")
	if got, ok := HomebrewSteps(w); !ok || !reflect.DeepEqual(got, [][]string{w.Tool("brew", "upgrade", "termote"), w.Tool("termote", "restart")}) {
		t.Errorf("wsl: %q", got)
	}
}

func mustWrite(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func mustResolve(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// SpawnCommand runs a real process to its end, its output kept.
func TestSpawnCommand(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERMOTE_TEST_SPAWN", "1")
	var l lineTail
	// As `termote update`: the last word asks for its progress
	wait, err := SpawnCommand([]string{exe, "-test.run=^TestHelperPrints$", "update"}, &l)
	if err != nil {
		t.Fatal(err)
	}
	if err := wait(); err != nil {
		t.Fatalf("wait: %v", err)
	}
	// Written before and after a pause longer than a poll, then PASS.
	if !l.contains("stdout is a file") || !l.contains("stderr is a file") || !l.contains("after the pause") || !l.contains("asked 1") || !l.contains("PASS") {
		t.Fatalf("%q", l.lines())
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "termote-update-*.log")); len(left) > 0 {
		for _, name := range left {
			if st, err := os.Stat(name); err == nil && time.Since(st.ModTime()) < time.Minute {
				t.Fatalf("left behind: %s", name)
			}
		}
	}
	if _, err := SpawnCommand([]string{filepath.Join(t.TempDir(), "none")}, &l); err == nil {
		t.Fatal("started nothing")
	}
	// The file cannot be read back: nothing starts, nothing is left
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	spawnOpen = func(string) (*os.File, error) { return nil, os.ErrPermission }
	_, err = SpawnCommand([]string{exe, "-test.run=^TestHelperPrints$"}, &l)
	spawnOpen = os.Open
	if left, _ := os.ReadDir(tmp); err == nil || len(left) != 0 {
		t.Fatalf("%v %v", err, left)
	}
	// No temporary directory to write to
	t.Setenv("TMPDIR", filepath.Join(tmp, "none"))
	t.Setenv("TMP", filepath.Join(tmp, "none"))
	t.Setenv("TEMP", filepath.Join(tmp, "none"))
	if _, err := SpawnCommand([]string{exe}, &l); err == nil {
		t.Fatal("no temporary file")
	}
}

// TestHelperPrints is what TestSpawnCommand runs: it says whether its
// stdout and stderr are files (no pipe the app could close), and the test
// binary prints PASS for it.
func TestHelperPrints(t *testing.T) {
	if os.Getenv("TERMOTE_TEST_SPAWN") != "1" {
		return
	}
	fmt.Println("asked", os.Getenv(updateProgressEnv))
	for name, f := range map[string]*os.File{"stdout": os.Stdout, "stderr": os.Stderr} {
		if st, err := f.Stat(); err == nil && st.Mode().IsRegular() {
			fmt.Fprintf(f, "%s is a file\n", name)
		} else {
			fmt.Fprintf(f, "%s is not a file\n", name)
		}
	}
	time.Sleep(2 * spawnPoll)
	fmt.Println("after the pause")
}
