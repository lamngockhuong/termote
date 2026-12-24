package core

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// The app's own updater runs `termote update` on a target where the PWA
// cannot: the old-termote page (no PWA loads there), or a shell the PWA's
// task cannot type into. It starts only after the user said yes in a native
// dialog (main.go), one run at a time per target, and never kills what it
// runs: killing `update` after it switched the current version would skip
// its rollback. A Homebrew install (named by the check, or by update's own
// refusal) updates through brew and `termote restart`, by absolute path
// from the Homebrew prefix on this computer; a run update's refusal names
// another reason is shown as the CLI wrote it.

const (
	// updateLines is how many lines of the run's output are kept.
	updateLines = 200
	// updateLineMax bounds one kept line, in runes.
	updateLineMax = 500
	// updateSlow is when the page says the run is still going.
	updateSlow = 10 * time.Minute
	// updateGap is the least time between two starts (a dialog each).
	updateGap = 2 * time.Second
	// updateAskWait is how long a dialog left unanswered keeps the target
	// asked: a dialog the platform never showed must not block it until
	// the app restarts.
	updateAskWait = 10 * time.Minute
	// statusTimeout bounds the status read after a run.
	statusTimeout = 30 * time.Second
)

// UpdateState is where the app's update of a target is.
type UpdateState string

const (
	UpdateIdle       UpdateState = ""
	UpdateConfirming UpdateState = "confirming"
	UpdateRunning    UpdateState = "running"
	UpdateDone       UpdateState = "done"
	UpdateFailed     UpdateState = "failed"
)

// UpdateStatus is what the progress page shows of a run.
type UpdateStatus struct {
	State   UpdateState
	Target  string // the target's label
	From    string // the version it ran before, when known
	Lines   []string
	Message string
	// Done and Total are the bytes of the download update is at, as the
	// target told them (Total 0: not downloading, or unknown).
	Done, Total int64
	// Slow: still running past updateSlow; the app keeps waiting.
	Slow bool
	// Retry: the update ran and failed (not a refusal), so trying again
	// may help.
	Retry bool
}

// Spawner starts argv with its stdout and stderr written to out, and
// returns what waits for its end. Nothing it starts is ever killed.
type Spawner func(argv []string, out io.Writer) (wait func() error, err error)

// spawnPoll is how often SpawnCommand reads what the run wrote.
const spawnPoll = 200 * time.Millisecond

// spawnOpen opens the run's file for reading (a test makes it fail).
var spawnOpen = os.Open

// SpawnCommand starts argv without a console window. Its stdout and stderr
// go to a temporary file, never a pipe: a pipe's read end would be the
// app's, so quitting the app would end the run with SIGPIPE (or EPIPE) at
// its next write, which may be just before update's rollback. The file is
// read as it grows into out, and removed once the run ended; a run that
// outlives the app keeps writing to it. The environment of
// `termote update` asks for its progress (askProgress).
func SpawnCommand(argv []string, out io.Writer) (func() error, error) {
	return spawnWith(argv, askProgress(argv, os.Environ()), nil, out)
}

// spawnWith is SpawnCommand with env (nil: the app's own) and stdin (nil:
// none).
func spawnWith(argv, env []string, stdin *os.File, out io.Writer) (func() error, error) {
	if len(argv) == 0 {
		return nil, os.ErrInvalid
	}
	env = wslEnv(argv[0], env)
	f, err := os.CreateTemp("", "termote-update-*.log")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	// A reader of its own: the child shares f's offset.
	rd, err := spawnOpen(name)
	if err != nil {
		f.Close()
		os.Remove(name)
		return nil, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	hideWindow(cmd)
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = stdin
	}
	cmd.Stdout, cmd.Stderr = f, f
	err = cmd.Start()
	f.Close() // the child holds its own copy
	if err != nil {
		rd.Close()
		os.Remove(name)
		return nil, err
	}
	ended := make(chan struct{})
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		buf := make([]byte, 32<<10)
		for {
			if n, _ := rd.Read(buf); n > 0 {
				out.Write(buf[:n])
				continue
			}
			select {
			case <-ended:
				_, _ = io.CopyBuffer(out, rd, buf)
				return
			case <-time.After(spawnPoll):
			}
		}
	}()
	return func() error {
		err := cmd.Wait()
		close(ended)
		<-copied
		rd.Close()
		os.Remove(name)
		return err
	}, nil
}

// wslEnv is env for running name: for wsl.exe with WSL_UTF8=1, so that what
// it writes of its own (why it failed) comes in UTF-8, as the run's output
// is read, not in UTF-16LE. Nothing passes it into the distro (the app
// names only updateProgressEnv in WSLENV). env nil is the app's own environment.
func wslEnv(name string, env []string) []string {
	if !strings.EqualFold(filepath.Base(name), "wsl.exe") {
		return env
	}
	if env == nil {
		env = os.Environ()
	}
	return append(slices.Clip(env), "WSL_UTF8=1")
}

// Updater runs the app's updates.
type Updater struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang  func() string
	Spawn Spawner
	// Run reads `termote status --json` after a run.
	Run Runner
	// Confirm asks the user to go on with brew once update named a
	// Homebrew install it had not been told of; it blocks for the answer.
	Confirm func(t Target) bool
	// Homebrew is the steps that update t's Homebrew install; false when
	// they cannot be found.
	Homebrew func(t Target) ([][]string, bool)
	// Done runs once a run ended, ok when it updated.
	Done func(t Target, ok bool)
	// Gate keeps a run apart from the target's other operations (nil: no
	// gate); a run holds it from Begin to its end.
	Gate *OpGate
	now  func() time.Time

	mu        sync.Mutex
	runs      map[string]*updateRun
	lastBegin time.Time
}

type updateRun struct {
	state   UpdateState
	label   string
	from    string
	started time.Time
	// answered closes once the user said yes or no.
	answered chan struct{}
	out      *lineTail
	message  string
	retry    bool
}

// NewUpdater returns the updater that starts processes with spawn and reads
// the CLI's answers with run.
func NewUpdater(spawn Spawner, run Runner) *Updater {
	return &Updater{Spawn: spawn, Run: run, Homebrew: HomebrewSteps, now: time.Now, runs: map[string]*updateRun{}}
}

// Begin marks t's update as waiting for the user's answer. It refuses while
// one is asked or running for t, and within updateGap of the last Begin.
// It refuses as well while another kind of operation holds t in u.Gate.
func (u *Updater) Begin(t Target, from string) bool {
	var hold *OpHold
	if u.Gate != nil {
		h, err := u.Gate.Hold(t.ID, OpUpdate, 0)
		if err != nil {
			return false
		}
		hold = h
	}
	if !u.begin(t, from) {
		hold.Release()
		return false
	}
	// Held as long as the run is asked or running (Busy), outside u.mu:
	// the gate calls Busy with its own lock held.
	hold.While(func() bool { return u.Busy(t) })
	return true
}

func (u *Updater) begin(t Target, from string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	if u.active(u.runs[t.ID], now) {
		return false
	}
	if !u.lastBegin.IsZero() && now.Sub(u.lastBegin) < updateGap {
		return false
	}
	u.lastBegin = now
	u.runs[t.ID] = &updateRun{state: UpdateConfirming, label: t.Label, from: from, started: now, out: &lineTail{progress: true}, answered: make(chan struct{})}
	return true
}

// Answered waits for the user's answer to t's dialog: true once they said
// yes (or a run already went past it), false after no, after updateAskWait
// without an answer, or when ctx ends first. The page that asked moves to
// the progress page only after yes, so a no leaves it where it was.
func (u *Updater) Answered(ctx context.Context, t Target) bool {
	u.mu.Lock()
	r := u.runs[t.ID]
	if r == nil || r.state != UpdateConfirming {
		u.mu.Unlock()
		return r != nil
	}
	left := updateAskWait - u.now().Sub(r.started)
	u.mu.Unlock()
	timer := time.NewTimer(left)
	defer timer.Stop()
	select {
	case <-r.answered:
	case <-timer.C:
	case <-ctx.Done():
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.runs[t.ID] == r && r.state != UpdateConfirming
}

// active reports r asked (within updateAskWait) or running; u.mu held.
func (u *Updater) active(r *updateRun, now time.Time) bool {
	if r == nil {
		return false
	}
	return r.state == UpdateRunning || r.state == UpdateConfirming && now.Sub(r.started) < updateAskWait
}

// Cancel drops t's update the user said no to.
func (u *Updater) Cancel(t Target) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r := u.runs[t.ID]; r != nil && r.state == UpdateConfirming {
		delete(u.runs, t.ID)
		close(r.answered)
	}
}

// Clear drops t's run once it ended, so it shows no more.
func (u *Updater) Clear(t Target) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r := u.runs[t.ID]; r != nil && (r.state == UpdateDone || r.state == UpdateFailed) {
		delete(u.runs, t.ID)
	}
}

// Start runs t's update the user said yes to; homebrew: the check named a
// Homebrew install, so brew runs instead of update.
func (u *Updater) Start(t Target, homebrew bool) {
	u.mu.Lock()
	r := u.runs[t.ID]
	if r == nil || r.state != UpdateConfirming {
		u.mu.Unlock()
		return
	}
	r.state, r.started = UpdateRunning, u.now()
	close(r.answered)
	u.mu.Unlock()
	go u.run(t, r, homebrew)
}

// Busy reports an update of t asked or running.
func (u *Updater) Busy(t Target) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.active(u.runs[t.ID], u.now())
}

// Status is t's last update, as the page shows it.
func (u *Updater) Status(t Target) UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.runs[t.ID]
	if r == nil || r.state == UpdateConfirming && !u.active(r, u.now()) {
		return UpdateStatus{Target: t.Label}
	}
	done, total := r.out.download()
	return UpdateStatus{
		State:   r.state,
		Target:  r.label,
		From:    r.from,
		Lines:   r.out.lines(),
		Message: r.message,
		Done:    done,
		Total:   total,
		Slow:    r.state == UpdateRunning && u.now().Sub(r.started) >= updateSlow,
		Retry:   r.retry,
	}
}

// brewRefusal is what update says on a Homebrew install (server/cli_update.go).
const brewRefusal = "installed with Homebrew"

// attempted is the line update writes once it goes past its refusals, just
// before it downloads.
const attempted = "Updating v"

func (u *Updater) run(t Target, r *updateRun, homebrew bool) {
	if !homebrew {
		if err := u.step(r, t.Command("update")); err == nil {
			u.finish(t, r, true, "")
			return
		}
		if !r.out.contains(brewRefusal) {
			u.mu.Lock()
			r.retry = r.out.contains(attempted)
			u.mu.Unlock()
			u.finish(t, r, false, NativeText(langOf(u.Lang), "update.msg.failed"))
			return
		}
		if u.Confirm == nil || !u.Confirm(t) {
			u.finish(t, r, false, NativeText(langOf(u.Lang), "update.msg.brewCancelled"))
			return
		}
	}
	steps, ok := u.Homebrew(t)
	if !ok {
		u.finish(t, r, false, NativeText(langOf(u.Lang), "update.msg.noBrew", t.Label))
		return
	}
	for _, s := range steps {
		if err := u.step(r, s); err != nil {
			u.mu.Lock()
			r.retry = true
			u.mu.Unlock()
			u.finish(t, r, false, NativeText(langOf(u.Lang), "update.msg.brewFailed"))
			return
		}
	}
	u.finish(t, r, true, "")
}

// step runs argv to its end, its output kept; never killed.
func (u *Updater) step(r *updateRun, argv []string) error {
	if len(argv) == 0 {
		return os.ErrInvalid
	}
	wait, err := u.Spawn(argv, r.out)
	if err != nil {
		r.out.Write([]byte(err.Error() + "\n"))
		return err
	}
	// A run that ended in the middle of its download downloads no more.
	defer r.out.endDownload()
	return wait()
}

// finish ends the run: on success it reads the version the target now runs.
func (u *Updater) finish(t Target, r *updateRun, ok bool, message string) {
	if ok {
		lang := langOf(u.Lang)
		message = NativeText(lang, "update.msg.updated", t.Label)
		ctx, cancel := context.WithTimeout(context.Background(), statusTimeout)
		out, _ := u.Run(ctx, t.Command("status", "--json"))
		cancel()
		var st ServerStatus
		if json.Unmarshal(out, &st) == nil && releaseVersionRe.MatchString(st.Version) {
			message = NativeText(lang, "update.msg.now", t.Label, st.Version)
			if st.Version == r.from {
				message = NativeText(lang, "update.msg.same", t.Label, st.Version)
			}
		}
	}
	u.mu.Lock()
	r.state, r.message = UpdateFailed, message
	if ok {
		r.state = UpdateDone
	}
	u.mu.Unlock()
	if u.Done != nil {
		u.Done(t, ok)
	}
}

// HomebrewSteps is how t's Homebrew install updates: brew's upgrade, then
// termote's restart. Inside WSL by name through the login shell's PATH (as
// Termote itself is found there); on this computer by absolute path from
// the Homebrew prefix of the Termote the app runs, found as the server
// finds it (homebrewOpt in server/install_layout.go).
func HomebrewSteps(t Target) ([][]string, bool) {
	if t.Distro != "" {
		return [][]string{t.Tool("brew", "upgrade", "termote"), t.Tool("termote", "restart")}, true
	}
	return homebrewStepsOf(t.Command()[0])
}

func homebrewStepsOf(termote string) ([][]string, bool) {
	resolved, err := filepath.EvalSymlinks(termote)
	if err != nil {
		return nil, false
	}
	prefix, ok := homebrewPrefixOf(resolved)
	if !ok {
		return nil, false
	}
	brew := filepath.Join(prefix, "bin", "brew")
	if st, err := os.Stat(brew); err != nil || st.IsDir() {
		return nil, false
	}
	return [][]string{{brew, "upgrade", "termote"}, {filepath.Join(prefix, "bin", "termote"), "restart"}}, true
}

// homebrewPrefixOf is <prefix> of <prefix>/Cellar/termote/<v>/bin/termote
// or <prefix>/opt/termote/bin/termote.
func homebrewPrefixOf(exe string) (string, bool) {
	bin := filepath.Dir(exe)
	up := filepath.Dir(bin)
	formula := filepath.Dir(up)
	if filepath.Base(exe) != "termote" || filepath.Base(bin) != "bin" {
		return "", false
	}
	if filepath.Base(formula) == "termote" && filepath.Base(filepath.Dir(formula)) == "Cellar" {
		return filepath.Dir(filepath.Dir(formula)), true
	}
	if filepath.Base(up) == "termote" && filepath.Base(formula) == "opt" {
		return filepath.Dir(formula), true
	}
	return "", false
}

// lineTail keeps the last updateLines lines written to it: terminal escapes
// and control characters removed, a carriage return starting the line
// again (a progress line), each line bounded. A carriage return right before
// a line feed only ends the line: wsl.exe ends its own messages with CRLF
// (in UTF-16LE, a NUL between the two), which would otherwise leave them
// blank. With progress, update's progress lines are kept out of the lines:
// the last one tells the download, which any other line ends.
type lineTail struct {
	progress bool // set before the first write

	mu   sync.Mutex
	done []string
	cur  []rune
	// pend is the end of the last write that may go on in the next: an
	// escape or a UTF-8 character cut between two reads.
	pend []byte
	// cr: a carriage return came last; the next character kept starts the
	// line again, unless it is a line feed.
	cr bool
	// got and total are the download's bytes (total 0: none).
	got, total int64
}

// ansiOpenRe is the start of an escape that has not ended yet.
var ansiOpenRe = regexp.MustCompile(`\x1b(\[[0-9;?]*)?$`)

func (l *lineTail) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	data := append(l.pend, p...)
	cut := len(data)
	if loc := ansiOpenRe.FindIndex(data); loc != nil && cut-loc[0] <= 32 {
		cut = loc[0]
	}
	for k := 1; k <= 3 && k <= cut; k++ {
		if utf8.RuneStart(data[cut-k]) {
			if !utf8.FullRune(data[cut-k : cut]) {
				cut -= k
			}
			break
		}
	}
	l.pend = append([]byte(nil), data[cut:]...)
	for _, r := range ansiRe.ReplaceAllString(string(data[:cut]), "") {
		switch {
		case r == '\n':
			line := string(l.cur)
			l.cur, l.cr = l.cur[:0], false
			if l.progress {
				rest, ok := strings.CutPrefix(line, updateProgressPrefix)
				l.got, l.total = 0, 0
				if ok {
					l.got, l.total = parseUpdateProgress(rest)
					continue
				}
			}
			l.done = append(l.done, line)
			if len(l.done) > updateLines {
				l.done = l.done[len(l.done)-updateLines:]
			}
		case r == '\r':
			l.cr = true
		case r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf)):
		default:
			if l.cr {
				l.cur, l.cr = l.cur[:0], false
			}
			if r == '\t' {
				r = ' '
			}
			if len(l.cur) < updateLineMax {
				l.cur = append(l.cur, r)
			}
		}
	}
	return len(p), nil
}

// download is the bytes of the download under way and its size; 0, 0 when
// there is none.
func (l *lineTail) download() (got, total int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.got, l.total
}

func (l *lineTail) endDownload() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got, l.total = 0, 0
}

// lines is the kept lines, the one still being written last (never a part
// of a progress line).
func (l *lineTail) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]string(nil), l.done...)
	if len(l.cur) > 0 && !(l.progress && partOfProgress(string(l.cur))) {
		out = append(out, string(l.cur))
	}
	if len(out) > updateLines {
		out = out[len(out)-updateLines:]
	}
	return out
}

func (l *lineTail) contains(s string) bool {
	for _, line := range l.lines() {
		if strings.Contains(line, s) {
			return true
		}
	}
	return false
}
