package core

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testDumper writes into a temporary folder at a time the test moves.
func testDumper(t *testing.T) (*Dumper, *time.Time) {
	t.Helper()
	d := NewDumper(t.TempDir(), "1.2.3")
	now := time.Date(2026, 12, 18, 9, 30, 0, 123e6, time.UTC)
	d.now = func() time.Time { return now }
	d.guiCounts = func() string { return "" }
	return d, &now
}

func dumpNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// A dump holds its header and every goroutine's stack, 0600, named by its
// time without a colon.
func TestDumpWrites(t *testing.T) {
	d, _ := testDumper(t)
	d.guiCounts = func() string { return "gdi objects: 7\nuser objects: 9" }
	name, err := d.Write(DumpSettings)
	if err != nil {
		t.Fatal(err)
	}
	if name != "goroutines-20261218-093000.123.txt" || !validDumpName(name) {
		t.Fatalf("name %q", name)
	}
	path := filepath.Join(d.dir, name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"Termote desktop goroutine dump\n", "time: 2026-12-18T09:30:00.123Z\n", "version: 1.2.3\n",
		"os: " + runtime.GOOS + "/" + runtime.GOARCH + "\n", "reason: settings\n",
		"gdi objects: 7\nuser objects: 9\n\n", "goroutine ", "TestDumpWrites",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the dump", want)
		}
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", info.Mode().Perm())
		}
	}
}

// Two dumps of one time: the second gets a suffix, never the first's file.
func TestDumpNameClash(t *testing.T) {
	d, _ := testDumper(t)
	a, err := d.Write(DumpWatchdog)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Write(DumpWatchdog)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || b != "goroutines-20261218-093000.123-2.txt" || !validDumpName(b) {
		t.Fatalf("%q %q", a, b)
	}
}

// Every name of a time taken: no dump, and an error.
func TestDumpNameClashBounded(t *testing.T) {
	d, _ := testDumper(t)
	base := dumpPrefix + d.now().Format(dumpTimeLayout)
	for n := 1; n <= dumpClashMax; n++ {
		name := base + dumpSuffix
		if n > 1 {
			name = base + "-" + strconv.Itoa(n) + dumpSuffix
		}
		if err := os.WriteFile(filepath.Join(d.dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Write(DumpWatchdog); !errors.Is(err, os.ErrExist) {
		t.Fatalf("%v", err)
	}
}

// Only the 5 newest dumps are kept; other files of the folder stay.
func TestDumpKeepsNewest(t *testing.T) {
	d, now := testDumper(t)
	other := filepath.Join(d.dir, AppLogName)
	if err := os.WriteFile(other, []byte("log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(d.dir, "goroutines-dir.txt"), 0o700); err != nil {
		t.Fatal(err)
	}
	var written []string
	for i := range 7 {
		name, err := d.Write(DumpWatchdog)
		if err != nil {
			t.Fatal(err)
		}
		mod := now.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(filepath.Join(d.dir, name), mod, mod); err != nil {
			t.Fatal(err)
		}
		written = append(written, name)
		*now = now.Add(time.Second)
	}
	got := dumpNames(t, d.dir)
	want := append([]string{AppLogName, "goroutines-dir.txt"}, written[2:]...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

// The dump just written is kept even when its time reads older than others'.
func TestDumpKeepsTheOneWritten(t *testing.T) {
	d, _ := testDumper(t)
	future := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range dumpKeep {
		name := dumpPrefix + "20261218-1" + strconv.Itoa(i) + "0000.000" + dumpSuffix
		p := filepath.Join(d.dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, future, future); err != nil {
			t.Fatal(err)
		}
	}
	name, err := d.Write(DumpWatchdog)
	if err != nil {
		t.Fatal(err)
	}
	got := dumpNames(t, d.dir)
	if len(got) != dumpKeep || !slices.Contains(got, name) {
		t.Fatalf("%q", got)
	}
}

// One dump at a time; the user's at most once per dumpManualGap, the
// watchdog's whenever.
func TestDumpBusyAndRate(t *testing.T) {
	d, now := testDumper(t)
	d.busy.Store(true)
	if _, err := d.Write(DumpWatchdog); !errors.Is(err, ErrDumpBusy) {
		t.Fatalf("busy: %v", err)
	}
	d.busy.Store(false)
	if _, err := d.Write(DumpSettings); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(dumpManualGap - time.Millisecond)
	if _, err := d.Write(DumpCLI); !errors.Is(err, ErrDumpTooFast) {
		t.Fatalf("too fast: %v", err)
	}
	if _, err := d.Write(DumpWatchdog); err != nil {
		t.Fatalf("watchdog: %v", err)
	}
	*now = now.Add(time.Millisecond)
	if _, err := d.Write(DumpCLI); err != nil {
		t.Fatalf("later: %v", err)
	}
	if d.busy.Load() {
		t.Fatal("still busy")
	}
}

// A dump whose stacks cannot be written leaves no file; nor does a folder
// that is gone.
func TestDumpFails(t *testing.T) {
	d, _ := testDumper(t)
	d.stacks = func(io.Writer) error { return errors.New("no stacks") }
	if _, err := d.Write(DumpSettings); err == nil {
		t.Fatal("written")
	}
	if got := dumpNames(t, d.dir); len(got) != 0 {
		t.Fatalf("%q", got)
	}
	// A dump that failed does not count: the user tries again at once.
	d.stacks = goroutineStacks
	if _, err := d.Write(DumpCLI); err != nil {
		t.Fatalf("again: %v", err)
	}
	d.stacks = func(io.Writer) error { return errors.New("no stacks") }
	d.dir = filepath.Join(d.dir, "gone")
	if _, err := d.Write(DumpWatchdog); err == nil {
		t.Fatal("written into a missing folder")
	}
	// A folder that cannot be listed is not pruned, and nothing breaks.
	d.prune("x")
}

func TestValidDumpName(t *testing.T) {
	for name, want := range map[string]bool{
		"goroutines-20261218-093000.123.txt":      true,
		"goroutines-20261218-093000.123-2.txt":    true,
		"goroutines-20261218-093000.12.txt":       false,
		"goroutines-20261218-093000.123-.txt":     false,
		"goroutines-20261218-093000.123-1234.txt": false,
		"goroutines-20261218-093000.123-x.txt":    false,
		"goroutines-20261318-093000.123.txt":      false,
		"goroutines-20261218-093000.1234.txt":     false,
		"goroutines-notes.txt":                    false,
		"goroutines-../../etc/passwd.txt":         false,
		"goroutines-20261218-093000.123/x.txt":    false,
		"goroutines-20261218-0930..00.123.txt":    false,
		"desktop.log":                             false,
		"goroutines-20261218-093000.123.log":      false,
		"":                                        false,
	} {
		if validDumpName(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}

func TestDumpArg(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"--dump"}, true},
		{[]string{"--debug", "--dump"}, true},
		{nil, false},
		{[]string{"--debug"}, false},
		{[]string{"termote://open?target=local", "--dump"}, false},
		{[]string{"--dump=1"}, false},
	} {
		if got := DumpArg(c.args); got != c.want {
			t.Errorf("%q: %v", c.args, got)
		}
	}
}

func TestDumpErrorText(t *testing.T) {
	for err, want := range map[error]string{
		errNoPrimary:          "not running",
		errDumpOld:            "too old",
		errDumpNoAnswer:       "did not answer",
		ErrDumpBusy:           "busy: try again",
		ErrDumpTooFast:        "a few seconds ago",
		errDumpFailed:         "see its log",
		errors.New("unknown"): "see its log",
	} {
		if got := dumpErrorText(err); !strings.Contains(got, want) {
			t.Errorf("%v: %q", err, got)
		}
	}
}

// --dump prints the path of the dump the running copy wrote, or why there
// is none, with its exit code.
func TestDumpCommand(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if got := DumpCommand(dir, &out, &errOut); got != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "not running") {
		t.Fatalf("no copy: %d %q %q", got, out.String(), errOut.String())
	}
	l := openLock(t, dir)
	if got := l.Claim(""); got != ClaimPrimary {
		t.Fatal(got)
	}
	d := NewDumper(LogsDir(dir), "1.2.3")
	if err := os.MkdirAll(LogsDir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	l.SetDump(func() (string, error) { return d.Write(DumpCLI) })
	if err := l.ServeShow(func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if got := DumpCommand(dir, &out, &errOut); got != 0 || errOut.Len() != 0 {
		t.Fatalf("%d %q", got, errOut.String())
	}
	path := strings.TrimSuffix(out.String(), "\n")
	if filepath.Dir(path) != realFolder(LogsDir(dir)) || !validDumpName(filepath.Base(path)) {
		t.Fatalf("path %q", path)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), "reason: cli\n") {
		t.Fatalf("%v", err)
	}
	// At once again: too fast.
	out.Reset()
	errOut.Reset()
	if got := DumpCommand(dir, &out, &errOut); got != 1 || !strings.Contains(errOut.String(), "a few seconds ago") {
		t.Fatalf("again: %d %q", got, errOut.String())
	}
}

// Only the app's own dumps are pruned, in the order of their names' time
// and suffix; a dump that cannot be removed is logged and left.
func TestDumpPruneByName(t *testing.T) {
	d, _ := testDumper(t)
	for _, n := range []string{
		"goroutines-notes.txt",
		"goroutines-20261218-080000.000.txt",
		"goroutines-20261218-080000.000-2.txt",
		"goroutines-20261218-080000.000-10.txt",
		"goroutines-20261218-090000.000.txt",
		"goroutines-20261218-100000.000.txt",
		"goroutines-20261218-110000.000.txt",
	} {
		if err := os.WriteFile(filepath.Join(d.dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d.prune("goroutines-20261218-110000.000.txt")
	want := []string{
		"goroutines-20261218-080000.000-10.txt",
		"goroutines-20261218-080000.000-2.txt",
		"goroutines-20261218-090000.000.txt",
		"goroutines-20261218-100000.000.txt",
		"goroutines-20261218-110000.000.txt",
		"goroutines-notes.txt",
	}
	// The one written and the 4 newest others: the -10 and the -2 are newer
	// than the one of their time without a suffix.
	got := dumpNames(t, d.dir)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	orig := removeDump
	t.Cleanup(func() { removeDump = orig })
	var tried []string
	removeDump = func(p string) error {
		tried = append(tried, filepath.Base(p))
		return errors.New("locked")
	}
	for i := range dumpKeep {
		n := "goroutines-20261218-12000" + strconv.Itoa(i) + ".000.txt"
		if err := os.WriteFile(filepath.Join(d.dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d.prune("goroutines-20261218-120004.000.txt")
	if len(tried) != 5 || len(dumpNames(t, d.dir)) != 11 {
		t.Fatalf("tried %q, left %q", tried, dumpNames(t, d.dir))
	}
}
