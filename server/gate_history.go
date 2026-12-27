package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The history of the gate: one line in <gate dir>/history.jsonl for each
// command that asked for a slot, once it has ended. It says how long the
// command waited, for what, and how loaded the machine was, so the number of
// slots can be judged later. It holds no text of a user's or a repository's:
// the name is one of Termote's own list, and there is no argument, path,
// label, worktree, agent or PID.
//
// Nothing depends on it. A line that cannot be written is left out.

const (
	gateHistoryVersion = 1
	gateHistoryName    = "history.jsonl"
	// A line is read for gateHistoryKeep, and removed from the file by the
	// next one written once it is gateHistorySweep old.
	gateHistoryKeep  = 30 * 24 * time.Hour
	gateHistorySweep = gateHistoryKeep + 24*time.Hour
	// Past gateHistoryFull the file is cut to its newest gateHistoryLeft.
	// Where it cannot be replaced (Windows, while another program holds it) it
	// grows to gateHistoryMost and no further. No more than that is read.
	gateHistoryFull = 1 << 20
	gateHistoryLeft = 512 << 10
	gateHistoryMost = 2 << 20
	gateHistoryLine = 4 << 10
	// gateHistoryLock is how long a line waits for its turn, gateHistoryRead
	// how long a reader does.
	gateHistoryLock = 200 * time.Millisecond
	gateHistoryRead = 2 * time.Second
	// gateHistoryReadings is more readings than a line can have: one a second,
	// the most a watcher takes, for as long as a line is kept. Sums and products
	// of such counts do not overflow.
	gateHistoryReadings = int(gateHistoryKeep / time.Second)
)

// gateHistoryWrite is how long the end of a command waits for its line, on a
// disk that may not answer. A variable for tests.
var gateHistoryWrite = time.Second

// How a command ended for the gate.
const (
	gateRan         = "ran"         // it started, however it ended
	gateNotStarted  = "not_started" // Blocked says why
	gateInterrupted = "interrupted" // a signal came before it started
)

// Why a command did not start.
const (
	gateBlockedSlot  = "slot"
	gateBlockedLoad  = "load"
	gateBlockedSpace = "space"
	gateBlockedStart = "start" // the program itself did not start
	gateBlockedTime  = "time"  // looking at the machine took the longest wait
)

// gateHistoryRow is one line. A number that is not known is null, never 0.
type gateHistoryRow struct {
	V  int       `json:"v"`
	At time.Time `json:"at"`
	// Admitted is when it got its slot.
	Admitted *time.Time `json:"admitted"`
	Name     string     `json:"name"`
	Outcome  string     `json:"outcome"`
	Blocked  string     `json:"blocked,omitempty"`
	// Over: it ran past the limit, as --run-anyway asked.
	Over bool `json:"over,omitempty"`
	// Slots is the limit it got its slot under, or the last one it waited
	// under. LimitChanged: there was another one during the wait.
	Slots        *int    `json:"slots"`
	LimitChanged bool    `json:"limitChanged,omitempty"`
	CPUs         *int    `json:"cpus"`
	Memory       *uint64 `json:"memory"`
	SlotWaitMs   int64   `json:"slotWaitMs"`
	// LoadWaitMs is the wait for the machine by what was in the way.
	LoadWaitMs map[string]int64 `json:"loadWaitMs,omitempty"`
	RunMs      *int64           `json:"runMs"`
	// MemoryStart is the machine's used memory, in percent, last seen before
	// the command started.
	MemoryStart *float64         `json:"memoryStart"`
	Waiting     *gateWaitSamples `json:"waiting"`
	Running     *gateRunSamples  `json:"running"`
}

// gateWaitSamples are the watcher's readings during the wait for a slot.
type gateWaitSamples struct {
	N int `json:"n"`
	// Go counts those of a machine with room.
	Go        int     `json:"go"`
	MemoryMax float64 `json:"memoryMax"`
}

// gateRunSamples are the watcher's readings while the command ran.
type gateRunSamples struct {
	N int `json:"n"`
	// Alone counts those with no other command through the gate, Full those
	// with every slot in use, FullMemoryHold the ones of Full with too little
	// memory for another command.
	Alone          int     `json:"alone"`
	Full           int     `json:"full"`
	FullMemoryHold int     `json:"fullMemoryHold"`
	MemoryMax      float64 `json:"memoryMax"`
}

// gateHistoryTools are the programs a line may name beside gateSubcommands.
var gateHistoryTools = []string{"ant", "bash", "biome", "clang", "cmake", "deno", "eslint", "gcc", "ginkgo", "golangci-lint",
	"javac", "jest", "just", "mypy", "ninja", "node", "npx", "nx", "pip", "playwright", "pwsh", "pytest", "python", "python3", "ruff",
	"rustc", "sbt", "sh", "tox", "tsc", "turbo", "vite", "vitest", "webpack", "xcodebuild", "zig", "zsh"}

// gateUnnamed stands for every other program: a script's name is its user's.
const gateUnnamed = "a command"

// gateKnownName is a label of gateAutoLabel as a line may hold it.
func gateKnownName(label string) string {
	if label == checkSlotLabel {
		return label
	}
	program, first, _ := strings.Cut(strings.ToLower(label), " ")
	words, ok := gateSubcommands[program]
	switch {
	case ok && slices.Contains(words, first):
		return program + " " + first
	case ok || slices.Contains(gateHistoryTools, program):
		return program
	}
	return gateUnnamed
}

func newGateHistoryRow(label string) gateHistoryRow {
	row := gateHistoryRow{V: gateHistoryVersion, Name: gateKnownName(label)}
	if h := gateHardware(); h.cpus > 0 {
		row.CPUs = &h.cpus
	}
	if h := gateHardware(); h.memory > 0 {
		row.Memory = &h.memory
	}
	return row
}

// limit notes the number of slots the command waits under now.
func (r *gateHistoryRow) limit(n int) {
	r.LimitChanged = r.LimitChanged || r.Slots != nil && *r.Slots != n
	r.Slots = &n
}

func (r *gateHistoryRow) admit() { r.Admitted = new(time.Now()) }

// clean reports whether r is a line this version reads, with words of its own
// lists only.
func (r *gateHistoryRow) clean(now time.Time) bool {
	if r.V != gateHistoryVersion || !gateHistoryFresh(r.At, now, gateHistoryKeep) || !gateHistoryWait(r.SlotWaitMs) || r.RunMs != nil && *r.RunMs < 0 ||
		!slices.Contains([]string{gateRan, gateNotStarted, gateInterrupted}, r.Outcome) ||
		r.Outcome == gateNotStarted && !slices.Contains([]string{gateBlockedSlot, gateBlockedLoad, gateBlockedSpace, gateBlockedStart, gateBlockedTime}, r.Blocked) {
		return false
	}
	if r.Outcome != gateNotStarted {
		r.Blocked = ""
	}
	r.Name = gateKnownName(r.Name)
	for kind, ms := range r.LoadWaitMs {
		if !slices.Contains(gateLoads, kind) || !gateHistoryWait(ms) {
			delete(r.LoadWaitMs, kind)
		}
	}
	if r.Slots != nil && (*r.Slots < 1 || *r.Slots > gateMaxSlots) {
		r.Slots = nil
	}
	if r.CPUs != nil && *r.CPUs < 1 {
		r.CPUs = nil
	}
	percent := func(v float64) bool { return v >= 0 && v <= 100 }
	if r.MemoryStart != nil && !percent(*r.MemoryStart) {
		r.MemoryStart = nil
	}
	if w := r.Waiting; w != nil && (w.N < 1 || w.N > gateHistoryReadings || w.Go < 0 || w.Go > w.N || !percent(w.MemoryMax)) {
		r.Waiting = nil
	}
	if s := r.Running; s != nil && (s.N < 1 || s.N > gateHistoryReadings || s.Alone < 0 || s.Alone > s.N || s.Full < 0 || s.Full > s.N ||
		s.FullMemoryHold < 0 || s.FullMemoryHold > s.Full || !percent(s.MemoryMax)) {
		r.Running = nil
	}
	return true
}

// gateHistoryWait reports whether ms may be a wait: none is longer than a line
// is kept, and sums of such ones do not overflow.
func gateHistoryWait(ms int64) bool { return ms >= 0 && ms <= gateHistoryKeep.Milliseconds() }

// gateHistoryFresh reports whether a line of at is at most keep old. One from a
// day ahead or more was written under a wrong clock.
func gateHistoryFresh(at, now time.Time, keep time.Duration) bool {
	age := now.Sub(at)
	return age <= keep && age > -24*time.Hour
}

func (d gateDir) historyFile() string { return filepath.Join(string(d), gateHistoryName) }

// rememberGate writes row, ended now, and waits a moment for that at most: a
// disk that hangs keeps no command from ending.
func (c *cli) rememberGate(row gateHistoryRow) error {
	row.At = time.Now()
	done := make(chan error, 1)
	go func() {
		// Not there yet when the first command of all found a full disk.
		d, err := c.makeGateDir()
		if err == nil {
			err = d.appendHistory(row)
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(gateHistoryWrite):
		return errGateSlow
	}
}

// lockHistory takes the lock a writer of the history holds, and a reader while
// it opens the file.
func (d gateDir) lockHistory(wait time.Duration) (*os.File, error) {
	for deadline := time.Now().Add(wait); ; time.Sleep(gateAdmitRetry) {
		f, err := tryStateLock(filepath.Join(string(d), "history.lock"))
		if err == nil || !errors.Is(err, errStateLockTimeout) || time.Now().After(deadline) {
			return f, err
		}
	}
}

func (d gateDir) appendHistory(row gateHistoryRow) error {
	line, err := json.Marshal(row)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if len(line) > gateHistoryLine {
		return errors.New("the line is too long")
	}
	lock, err := d.lockHistory(gateHistoryLock)
	if err != nil {
		return err
	}
	defer closeGateLock(lock)
	file, size, made := d.historyFile(), int64(0), false
	switch fi, err := os.Lstat(file); {
	case errors.Is(err, os.ErrNotExist):
		made = true
	case err != nil:
		return err
	case !fi.Mode().IsRegular():
		return errors.New("the history is not a regular file")
	default:
		size = fi.Size()
	}
	if size > 0 && (size+int64(len(line)) > gateHistoryFull || gateHistoryStale(file, row.At)) {
		if err := d.cutHistory(row.At); err != nil && size+int64(len(line)) > gateHistoryMost {
			return err
		}
	}
	if made {
		if err := makeOwnerOnly(file); err != nil {
			return err
		}
	} else if size == 0 {
		// Left by a writer that ended before it could restrict it.
		if err := restrictToOwner(file); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(file, os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	// A line cut short, by a kill or a full disk, takes none after it along.
	if end, err := f.Seek(0, io.SeekEnd); err == nil && end > 0 {
		last := []byte{0}
		if _, err := f.ReadAt(last, end-1); err == nil && last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(line)
	return errors.Join(err, f.Close())
}

// makeOwnerOnly makes an empty file only its owner may read. On Windows the mode
// does not say so, and it would take over who may read the folder.
func makeOwnerOnly(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(restrictToOwner(path), f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// gateHistoryStale reports whether the first line, the oldest, is past its
// time or no line at all.
func gateHistoryStale(file string, now time.Time) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, gateHistoryLine))
	if err != nil {
		return false
	}
	first, _, _ := bytes.Cut(b, []byte{'\n'})
	return !gateHistoryKept(first, now, gateHistorySweep)
}

// gateHistoryKept reports whether line is one of any version, at most keep old.
func gateHistoryKept(line []byte, now time.Time, keep time.Duration) bool {
	var r struct {
		At time.Time `json:"at"`
	}
	return json.Unmarshal(line, &r) == nil && gateHistoryFresh(r.At, now, keep)
}

// gateHistoryDated reports whether line has a time, whichever.
func gateHistoryDated(line []byte) bool {
	var r struct {
		At time.Time `json:"at"`
	}
	return json.Unmarshal(line, &r) == nil
}

// cutHistory leaves the newest lines that are not too old. With a newest line
// from the future the clock is wrong, not the file, and nothing is cut. The
// caller holds the lock.
func (d gateDir) cutHistory(now time.Time) error {
	b, err := readStateFile(d.historyFile())
	if err != nil {
		return err
	}
	var kept [][]byte
	size := 0
	for _, line := range slices.Backward(bytes.Split(b, []byte{'\n'})) {
		if len(kept) == 0 && gateHistoryKept(line, now, math.MaxInt64) != gateHistoryDated(line) {
			return errors.New("the clock is behind the newest line")
		}
		if !gateHistoryKept(line, now, gateHistoryKeep) {
			continue
		}
		if size += len(line) + 1; size > gateHistoryLeft {
			break
		}
		kept = append(kept, line)
	}
	slices.Reverse(kept)
	var out []byte
	for _, line := range kept {
		out = append(append(out, line...), '\n')
	}
	part := filepath.Join(string(d), ".history.part")
	os.Remove(part)
	if err := makeOwnerOnly(part); err != nil {
		return err
	}
	if err := os.WriteFile(part, out, 0o600); err != nil {
		os.Remove(part)
		return err
	}
	if err := gateRename(part, d.historyFile()); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// openHistory opens the history and says how long it is up to its last whole
// line. The lock is free again before anything is read: a writer waits a moment
// only, and a slow read would cost it its line. What is written meanwhile comes
// after size, or in a new file.
func (d gateDir) openHistory() (f *os.File, size int64, err error) {
	lock, err := d.lockHistory(gateHistoryRead)
	if errors.Is(err, errStateLockTimeout) {
		return nil, 0, err
	}
	// Any other error: a directory that is not there, or cannot be written.
	if err == nil {
		defer closeGateLock(lock)
	}
	// Through a root: opened so, Windows lets the file be replaced meanwhile.
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	fi, err := root.Lstat(gateHistoryName)
	if err != nil {
		return nil, 0, err
	}
	if !fi.Mode().IsRegular() {
		return nil, 0, errors.New("the history is not a regular file")
	}
	f, err = root.Open(gateHistoryName)
	return f, fi.Size(), err
}

// history reads the lines of the last gateHistoryKeep, in the order they were
// written; damaged ones and those of another version are left out.
func (d gateDir) history(now time.Time) ([]gateHistoryRow, error) {
	f, size, err := d.openHistory()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The newest lines of one that something else made larger. A first line cut
	// in two is no line.
	from := max(size-gateHistoryMost, 0)
	b, err := io.ReadAll(io.NewSectionReader(f, from, size-from))
	if err != nil {
		return nil, err
	}
	var out []gateHistoryRow
	for line := range bytes.Lines(b) {
		var r gateHistoryRow
		if json.Unmarshal(line, &r) == nil && r.clean(now) {
			out = append(out, r)
		}
	}
	return out, nil
}

// gateRounded is a percentage with one digit after the point.
func gateRounded(v float64) float64 { return math.Round(v*10) / 10 }
