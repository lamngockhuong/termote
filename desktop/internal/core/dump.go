package core

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A goroutine dump: every goroutine's stack, written into the logs folder
// on demand, so a hang leaves evidence. It needs no main thread: another
// launch asks for one over the instance channel (termote-desktop --dump),
// the page from Settings > Desktop app, the watchdog when the main thread
// stops answering.
//
// A dump holds stacks (function names, file:line, argument words), never
// heap content; its header holds the time, the version, the reason and, on
// Windows, the process's GDI and USER object counts.

// The reasons a dump is written, as its header names them.
const (
	DumpCLI      = "cli"
	DumpSettings = "settings"
	DumpWatchdog = "watchdog"
)

const (
	// dumpPrefix and dumpSuffix frame a dump's name, its time between.
	dumpPrefix = "goroutines-"
	dumpSuffix = ".txt"
	// dumpTimeLayout has no ':', which Windows refuses in a name.
	dumpTimeLayout = "20060102-150405.000"
	// dumpKeep: the newest dumps kept, the others removed.
	dumpKeep = 5
	// dumpManualGap: the least time between two dumps asked by the user
	// (the watchdog's are not bound by it).
	dumpManualGap = 10 * time.Second
	// dumpClashMax bounds the names tried for one time.
	dumpClashMax = 100
)

var (
	// ErrDumpBusy: another dump is being written.
	ErrDumpBusy = errors.New("a goroutine dump is being written")
	// ErrDumpTooFast: the user asked for one less than dumpManualGap ago.
	ErrDumpTooFast = errors.New("a goroutine dump was written just now")
)

// Dumper writes goroutine dumps into a logs folder, one at a time.
type Dumper struct {
	dir     string
	version string
	now     func() time.Time
	// stacks writes every goroutine's stack; guiCounts is the header's
	// line of GUI object counts ("" for none).
	stacks    func(io.Writer) error
	guiCounts func() string

	busy       atomic.Bool
	mu         sync.Mutex
	lastManual time.Time
}

// NewDumper writes dumps of the app at version into the logs folder dir
// (LogsDir).
func NewDumper(dir, version string) *Dumper {
	return &Dumper{dir: dir, version: version, now: time.Now, stacks: goroutineStacks, guiCounts: guiObjectCounts}
}

func goroutineStacks(w io.Writer) error { return pprof.Lookup("goroutine").WriteTo(w, 2) }

// Write writes a dump for reason and returns its base name: ErrDumpBusy
// while another is written, ErrDumpTooFast for a dump the user asked for
// less than dumpManualGap after the last one. Only the 5 newest dumps are
// kept.
func (d *Dumper) Write(reason string) (string, error) {
	if !d.busy.CompareAndSwap(false, true) {
		return "", ErrDumpBusy
	}
	defer d.busy.Store(false)
	now := d.now()
	manual := reason != DumpWatchdog
	if manual {
		d.mu.Lock()
		last := d.lastManual
		d.mu.Unlock()
		if !last.IsZero() && now.Sub(last) < dumpManualGap {
			return "", ErrDumpTooFast
		}
	}
	name, err := d.write(now, reason)
	if err != nil {
		// Not counted: the user may try again at once.
		log.Printf("dump: cannot write a goroutine dump (%s): %s", reason, ErrKind(err))
		return "", err
	}
	if manual {
		d.mu.Lock()
		d.lastManual = now
		d.mu.Unlock()
	}
	log.Printf("dump: wrote %s (%s)", name, reason)
	d.prune(name)
	return name, nil
}

func (d *Dumper) write(now time.Time, reason string) (string, error) {
	f, name, err := d.create(now)
	if err != nil {
		return "", err
	}
	w := bufio.NewWriter(f)
	fmt.Fprintf(w, "Termote desktop goroutine dump\ntime: %s\nversion: %s\nos: %s/%s\nreason: %s\n",
		now.Format(time.RFC3339Nano), d.version, runtime.GOOS, runtime.GOARCH, reason)
	if c := d.guiCounts(); c != "" {
		fmt.Fprintf(w, "%s\n", c)
	}
	w.WriteString("\n")
	err = d.stacks(w)
	if ferr := w.Flush(); err == nil {
		err = ferr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(filepath.Join(d.dir, name))
		return "", err
	}
	return name, nil
}

// create makes the dump's file for now, never over another: a name taken
// gets a -<n> suffix.
func (d *Dumper) create(now time.Time) (*os.File, string, error) {
	base := dumpPrefix + now.Format(dumpTimeLayout)
	for n := 1; ; n++ {
		name := base + dumpSuffix
		if n > 1 {
			name = base + "-" + strconv.Itoa(n) + dumpSuffix
		}
		f, err := os.OpenFile(filepath.Join(d.dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return f, name, nil
		}
		if !errors.Is(err, fs.ErrExist) || n == dumpClashMax {
			return nil, "", err
		}
	}
}

// removeDump removes an old dump; a test replaces it.
var removeDump = os.Remove

// prune removes all but the dumpKeep newest dumps, never kept, the one just
// written. Only files named as Write names them count: nothing else of the
// folder is removed. Their names order them by time.
func (d *Dumper) prune(kept string) {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return
	}
	var dumps []string
	for _, e := range entries {
		if n := e.Name(); e.Type().IsRegular() && validDumpName(n) && n != kept {
			dumps = append(dumps, n)
		}
	}
	// The newest first.
	slices.SortFunc(dumps, func(a, b string) int { return compareDumpNames(b, a) })
	for _, n := range dumps[min(len(dumps), dumpKeep-1):] {
		if err := removeDump(filepath.Join(d.dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("dump: cannot remove an old dump: %s", ErrKind(err))
		}
	}
}

// compareDumpNames orders two dump names by their time, then by their
// suffix (none before -2, -2 before -10).
func compareDumpNames(a, b string) int {
	ta, na := dumpNameKey(a)
	tb, nb := dumpNameKey(b)
	if c := strings.Compare(ta, tb); c != 0 {
		return c
	}
	return na - nb
}

// dumpNameKey is a valid dump name's time and suffix number (1 for none).
func dumpNameKey(name string) (string, int) {
	mid := strings.TrimSuffix(strings.TrimPrefix(name, dumpPrefix), dumpSuffix)
	t, n := mid[:len(dumpTimeLayout)], 1
	if s, ok := strings.CutPrefix(mid[len(dumpTimeLayout):], "-"); ok {
		n, _ = strconv.Atoi(s)
	}
	return t, n
}

// dumpFlag asks the running copy for a goroutine dump (DumpCommand).
const dumpFlag = "--dump"

// DumpArg reports whether args ask for a goroutine dump: --dump, and no
// termote:// link (a link is never read among other arguments).
func DumpArg(args []string) bool {
	return !hasLinkArg(args) && slices.Contains(args, dumpFlag)
}

// validDumpName reports whether name is a dump's base name as Write makes
// it: no folder, no other file's.
func validDumpName(name string) bool {
	mid, ok := strings.CutPrefix(name, dumpPrefix)
	if !ok {
		return false
	}
	mid, ok = strings.CutSuffix(mid, dumpSuffix)
	if !ok || len(mid) < len(dumpTimeLayout) {
		return false
	}
	if _, err := time.Parse(dumpTimeLayout, mid[:len(dumpTimeLayout)]); err != nil {
		return false
	}
	rest := mid[len(dumpTimeLayout):]
	if rest == "" {
		return true
	}
	n, ok := strings.CutPrefix(rest, "-")
	if !ok || n == "" || len(n) > 3 {
		return false
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// DumpCommand is termote-desktop --dump: it asks the copy running with the
// config dir for a goroutine dump and writes the dump's path to out, or why
// there is none to errOut; the exit code is 0 once written, else 1.
func DumpCommand(configDir string, out, errOut io.Writer) int {
	name, err := SendDump(configDir)
	if err == nil {
		path := filepath.Join(realFolder(LogsDir(configDir)), name)
		log.Printf("dump: the running copy wrote %s", name)
		fmt.Fprintln(out, path)
		return 0
	}
	log.Printf("dump: no goroutine dump: %s", ErrKind(err))
	fmt.Fprintln(errOut, dumpErrorText(err))
	return 1
}

// dumpErrorText tells the user why --dump wrote no dump.
func dumpErrorText(err error) string {
	switch {
	case errors.Is(err, errNoPrimary):
		return "Termote desktop is not running: no goroutine dump was written."
	case errors.Is(err, errDumpOld):
		return "The running Termote desktop is too old to write a goroutine dump: update it first."
	case errors.Is(err, errDumpNoAnswer):
		return "The running Termote desktop did not answer in time: no goroutine dump was written."
	case errors.Is(err, ErrDumpBusy):
		return "The running Termote desktop is busy: try again in a moment."
	case errors.Is(err, ErrDumpTooFast):
		return "A goroutine dump was written a few seconds ago: try again in a moment."
	}
	return "The running Termote desktop could not write a goroutine dump: see its log."
}
