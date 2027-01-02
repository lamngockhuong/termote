package core

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server control: the app starts, stops and restarts a target's Termote by
// running its CLI, as the user would (main.go asks first in a native dialog
// where the page cannot answer for them). Start picks the command by what
// status says:
//
//   - a service is registered: restart, which keeps the environment the
//     service was registered with (the user's PATH);
//   - none, but start saved options (a removed service): start, with the
//     saved options;
//   - nothing: start --web=false, the app needs no TCP port, and --mux with
//     the backend the user chose on the offline page (backends.go), or in a
//     native dialog when the target's Termote cannot list them (MuxOffer).
//
// start runs only when no service is registered, with the PATH read from
// the user's own shell (userpath.go). restart's "not set up yet" (the
// service went away since status) moves on to start. Nothing it runs is
// ever killed: the CLI bounds its own waits. Each target runs one status
// read at a time, its answer kept statusKeep.

// The actions of POST /desktop/server.
const (
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionRestart = "restart"
)

// ValidAction reports an action the app takes from a page.
func ValidAction(a string) bool {
	return a == ActionStart || a == ActionStop || a == ActionRestart
}

const (
	// statusKeep is how long a status read answers again.
	statusKeep = 2 * time.Second
	// statusReadTimeout bounds one status read.
	statusReadTimeout = 30 * time.Second
)

// notSetUp is restart's refusal without a saved config or a service
// (server/cli_start.go).
const notSetUp = "not set up yet"

// The states of a target's last action, for the progress page.
const (
	OpIdle    = ""
	OpRunning = "running"
	OpDone    = "done"
	OpFailed  = "failed"
)

// ServerOpStatus is a target's last action.
type ServerOpStatus struct {
	State   string
	Action  string
	Target  string // the target's label
	Message string
	// Mux is the backend a first start was asked to run with, "" for none
	// named.
	Mux string
	// Warning: it started, but the user's shell gave no PATH, so the panes
	// may miss tools.
	Warning string
}

// ServerControl starts, stops and reads the targets' servers.
type ServerControl struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang   func() string
	Run    Runner
	RunEnv EnvRunner
	// Failed runs after a start that failed, before the page is told: what
	// the offline page offers is read again there (nil: nothing).
	Failed func(t Target)
	// Path reads the user's PATH before a first start (nil: none read).
	Path func(ctx context.Context, t Target) UserPath
	// Wait bounds the wait for the server after a start; Poll paces it.
	Wait, Poll time.Duration
	now        func() time.Time

	mu     sync.Mutex
	status map[string]*statusRead
	ops    map[string]*ServerOpStatus
}

type statusRead struct {
	done chan struct{}
	at   time.Time
	st   ServerStatus
	err  error
}

// NewServerControl returns the control that runs the targets' CLIs.
func NewServerControl() *ServerControl {
	pr := NewPathReader()
	return &ServerControl{
		Run:    RunCommand,
		RunEnv: RunCommandEnv,
		Path:   pr.Read,
		Wait:   45 * time.Second,
		Poll:   time.Second,
	}
}

func (s *ServerControl) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Status is t's `termote status --json`: one read at a time per target,
// answered again for statusKeep.
func (s *ServerControl) Status(ctx context.Context, t Target) (ServerStatus, error) {
	s.mu.Lock()
	if s.status == nil {
		s.status = map[string]*statusRead{}
	}
	r := s.status[t.ID]
	if r != nil {
		select {
		case <-r.done:
			if s.clock().Sub(r.at) >= statusKeep {
				r = nil
			}
		default:
		}
	}
	if r == nil {
		r = &statusRead{done: make(chan struct{})}
		s.status[t.ID] = r
		s.mu.Unlock()
		go func() {
			rctx, cancel := context.WithTimeout(context.Background(), statusReadTimeout)
			st, err := ReadStatus(rctx, s.Run, t)
			cancel()
			s.mu.Lock()
			r.st, r.err, r.at = st, err, s.clock()
			s.mu.Unlock()
			close(r.done)
		}()
	} else {
		s.mu.Unlock()
	}
	select {
	case <-r.done:
		s.mu.Lock()
		defer s.mu.Unlock()
		return r.st, r.err
	case <-ctx.Done():
		return ServerStatus{}, ctx.Err()
	}
}

// forget drops t's kept status: the next read asks the CLI again.
func (s *ServerControl) forget(t Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.status[t.ID]; r != nil {
		select {
		case <-r.done:
			delete(s.status, t.ID)
		default:
		}
	}
}

// Op is t's last action.
func (s *ServerControl) Op(t Target) ServerOpStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if op := s.ops[t.ID]; op != nil {
		return *op
	}
	return ServerOpStatus{Target: t.Label}
}

// Begin marks t's action as running, for the progress page.
func (s *ServerControl) Begin(t Target, action string) {
	s.setOp(t, ServerOpStatus{State: OpRunning, Action: action, Target: t.Label})
}

// ClearOp forgets t's last action (the page shows nothing of it).
func (s *ServerControl) ClearOp(t Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ops, t.ID)
}

func (s *ServerControl) setOp(t Target, op ServerOpStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ops == nil {
		s.ops = map[string]*ServerOpStatus{}
	}
	s.ops[t.ID] = &op
}

// Do runs action on t to its end, and keeps how it ended for the progress
// page. The caller holds t in the operation gate.
func (s *ServerControl) Do(ctx context.Context, t Target, action string) (warning string, err error) {
	return s.do(ctx, t, action, "")
}

// DoStart is Do of a start whose first start runs with --mux=mux (none
// when ""): one of MuxOffer's choices.
func (s *ServerControl) DoStart(ctx context.Context, t Target, mux string) (warning string, err error) {
	return s.do(ctx, t, ActionStart, mux)
}

func (s *ServerControl) do(ctx context.Context, t Target, action, mux string) (warning string, err error) {
	s.Begin(t, action)
	defer s.forget(t)
	switch action {
	case ActionStart:
		warning, err = s.start(ctx, t, mux)
	case ActionStop:
		_, err = s.Run(ctx, t.Command("stop"))
	case ActionRestart:
		if _, err = s.Run(ctx, t.Command("restart")); err == nil {
			err = s.waitAnswers(ctx, t)
		}
	default:
		err = errors.New("unknown action")
	}
	op := ServerOpStatus{State: OpDone, Action: action, Target: t.Label, Mux: mux, Warning: warning}
	if err != nil {
		op.State, op.Message, op.Warning = OpFailed, err.Error(), ""
		if action == ActionStart && s.Failed != nil {
			s.Failed(t)
		}
	}
	s.setOp(t, op)
	return warning, err
}

// MuxOffer is the choice of backend before t's first start: the ones
// `start --dry-run --json` says --mux would take there, and the one start
// picks without --mux.
type MuxOffer struct {
	Choices     []string
	Recommended string
}

// MuxOffer reads the backends t's first start may run with, with the PATH
// start runs with (else the list would not be the one start checks). Empty
// when t's server runs or was started before, and when the dry run fails or
// predates availableMuxes: the start then goes as before, without --mux.
// The caller holds t in the operation gate.
func (s *ServerControl) MuxOffer(ctx context.Context, t Target) MuxOffer {
	st, err := ReadStatus(ctx, s.Run, t)
	if err != nil || st.nativeAnswers() || st.Configured || st.Supervisor != "" {
		return MuxOffer{}
	}
	argv, env := t.StartCommand(s.userPath(ctx, t).Path, "start", "--dry-run", "--json", "--web=false")
	out, err := s.RunEnv(ctx, argv, env)
	var info StartOptionsInfo
	if err != nil || len(out) > commandOutMax || json.Unmarshal(out, &info) != nil || info.AvailableMuxes == nil {
		return MuxOffer{}
	}
	var offer MuxOffer
	for _, m := range muxChoices(TargetGOOS(t)) {
		if slices.Contains(info.AvailableMuxes, m) {
			offer.Choices = append(offer.Choices, m)
		}
	}
	if len(offer.Choices) == 0 {
		return MuxOffer{}
	}
	offer.Recommended = offer.Choices[0]
	if slices.Contains(offer.Choices, info.Mux) {
		offer.Recommended = info.Mux
	}
	return offer
}

// userPath is the user's PATH on t, read from their shell (none without
// Path).
func (s *ServerControl) userPath(ctx context.Context, t Target) UserPath {
	if s.Path == nil {
		return UserPath{}
	}
	return s.Path(ctx, t)
}

// start starts t: restart with a service, else start (userpath.go), with
// --mux=mux on a first start when mux is not "".
func (s *ServerControl) start(ctx context.Context, t Target, mux string) (string, error) {
	if mux != "" && !slices.Contains(muxChoices(TargetGOOS(t)), mux) {
		return "", errors.New("unknown terminal backend")
	}
	s.forget(t)
	st, err := ReadStatus(ctx, s.Run, t)
	if err != nil {
		return "", err
	}
	if st.nativeAnswers() {
		// Already running: nothing to start (the page asked late).
		return "", nil
	}
	if st.Supervisor != "" {
		_, err := s.Run(ctx, t.Command("restart"))
		var ce *CommandError
		if err == nil {
			return "", s.waitAnswers(ctx, t)
		}
		if !errors.As(err, &ce) || !strings.Contains(ce.Message, notSetUp) {
			return "", err
		}
	}
	args := []string{"start"}
	if !st.Configured {
		args = append(args, "--web=false")
		if mux != "" {
			args = append(args, "--mux="+mux)
		}
	}
	up := s.userPath(ctx, t)
	argv, env := t.StartCommand(up.Path, args...)
	if _, err := s.RunEnv(ctx, argv, env); err != nil {
		return "", err
	}
	warning := ""
	if !up.Full && !isWindowsLocal(t) {
		warning = NativeText(langOf(s.Lang), "server.msg.path")
	}
	return warning, s.waitAnswers(ctx, t)
}

// isWindowsLocal reports this computer's target on Windows, which reads no
// PATH (PathReader.Read).
func isWindowsLocal(t Target) bool { return t.Distro == "" && goosIsWindows }

// waitAnswers waits until t's server answers its health check, its terminal
// backend running or not (ServerStatus.answers).
func (s *ServerControl) waitAnswers(ctx context.Context, t Target) error {
	deadline := s.clock().Add(s.Wait)
	for {
		if st, err := ReadStatus(ctx, s.Run, t); err == nil && st.answers() {
			return nil
		}
		if !s.clock().Before(deadline) || ctx.Err() != nil {
			return errors.New("the Termote server did not answer after it was started; see termote logs there")
		}
		select {
		case <-ctx.Done():
		case <-time.After(s.Poll):
		}
	}
}

// StartWithText is the question the app asks, in lang, before the first
// start of t with backend mux.
func StartWithText(lang string, t Target, mux string) string {
	return NativeText(lang, "server.confirm.startWith", t.Label, BackendName(TargetGOOS(t), mux))
}

// ServerConfirmText is the question the app asks, in lang, before action
// on target.
func ServerConfirmText(lang, target, action string) string {
	switch action {
	case ActionStop, ActionRestart:
		return NativeText(lang, "server.confirm."+action, target)
	}
	return NativeText(lang, "server.confirm.start", target)
}

// MuxLabel is the name of backend mux on a target running goos, for a
// button: psmux stands for tmux on Windows.
func MuxLabel(goos, mux string) string {
	switch mux {
	case "tmux":
		if goos == "windows" {
			return "psmux"
		}
	case "herdr":
		return "Herdr"
	case "zellij":
		return "Zellij"
	case "hc":
		return "herdr-core (hc)"
	}
	return mux
}

// MuxChoiceText is the question the app asks, in lang, before the first
// start of target (running goos) with one of choices: a line for each.
func MuxChoiceText(lang, target, goos string, choices []string) string {
	lines := make([]string, len(choices))
	for i, m := range choices {
		key := m
		if m == "tmux" && goos == "windows" {
			key = "psmux"
		}
		lines[i] = "• " + MuxLabel(goos, m) + marksOf(lang).colon + NativeText(lang, "mux."+key)
	}
	return NativeText(lang, "server.confirm.mux", target, strings.Join(lines, "\n"))
}

// TargetGOOS is the OS t's Termote runs on.
func TargetGOOS(t Target) string { return targetGOOS(t, localGOOS) }

// localGOOS is runtime.GOOS, and goosIsWindows whether it is "windows";
// tests set both.
var (
	localGOOS     = runtime.GOOS
	goosIsWindows = localGOOS == "windows"
)
