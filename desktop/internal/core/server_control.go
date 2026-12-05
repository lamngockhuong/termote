package core

import (
	"context"
	"errors"
	"runtime"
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
//   - nothing: start --web=false, the app needs no TCP port.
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
	// Warning: it started, but the user's shell gave no PATH, so the panes
	// may miss tools.
	Warning string
}

// ServerControl starts, stops and reads the targets' servers.
type ServerControl struct {
	Run    Runner
	RunEnv EnvRunner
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
	s.Begin(t, action)
	defer s.forget(t)
	switch action {
	case ActionStart:
		warning, err = s.start(ctx, t)
	case ActionStop:
		_, err = s.Run(ctx, t.Command("stop"))
	case ActionRestart:
		if _, err = s.Run(ctx, t.Command("restart")); err == nil {
			err = s.waitHealthy(ctx, t)
		}
	default:
		err = errors.New("unknown action")
	}
	op := ServerOpStatus{State: OpDone, Action: action, Target: t.Label, Warning: warning}
	if err != nil {
		op.State, op.Message, op.Warning = OpFailed, err.Error(), ""
	}
	s.setOp(t, op)
	return warning, err
}

// start starts t: restart with a service, else start (userpath.go).
func (s *ServerControl) start(ctx context.Context, t Target) (string, error) {
	s.forget(t)
	st, err := ReadStatus(ctx, s.Run, t)
	if err != nil {
		return "", err
	}
	if st.healthy() {
		// Already running: nothing to start (the page asked late).
		return "", nil
	}
	if st.Supervisor != "" {
		_, err := s.Run(ctx, t.Command("restart"))
		var ce *CommandError
		if err == nil {
			return "", s.waitHealthy(ctx, t)
		}
		if !errors.As(err, &ce) || !strings.Contains(ce.Message, notSetUp) {
			return "", err
		}
	}
	args := []string{"start"}
	if !st.Configured {
		args = append(args, "--web=false")
	}
	var up UserPath
	if s.Path != nil {
		up = s.Path(ctx, t)
	}
	argv, env := t.StartCommand(up.Path, args...)
	if _, err := s.RunEnv(ctx, argv, env); err != nil {
		return "", err
	}
	warning := ""
	if !up.Full && !isWindowsLocal(t) {
		warning = "Termote started, but the PATH of your shell could not be read: the terminals may miss some of your tools. " +
			"To start it with your own PATH, run in a terminal there: termote stop, then termote start"
	}
	return warning, s.waitHealthy(ctx, t)
}

// isWindowsLocal reports this computer's target on Windows, which reads no
// PATH (PathReader.Read).
func isWindowsLocal(t Target) bool { return t.Distro == "" && goosIsWindows }

// waitHealthy waits until t's server answers its health check.
func (s *ServerControl) waitHealthy(ctx context.Context, t Target) error {
	deadline := s.clock().Add(s.Wait)
	for {
		if st, err := ReadStatus(ctx, s.Run, t); err == nil && st.healthy() {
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

// ServerConfirmText is the question the app asks before action on target.
func ServerConfirmText(target, action string) string {
	switch action {
	case ActionStop:
		return "Stop Termote on " + target + "?\n\nEvery device connected to it (browsers, phones, this app) loses its terminals until it starts again. " +
			"The programs running in the terminals keep running."
	case ActionRestart:
		return "Restart Termote on " + target + "?\n\nEvery device connected to it reconnects after a moment. " +
			"The programs running in the terminals keep running."
	}
	return "Start Termote on " + target + "?\n\nThe first start registers it as a service of your account, without a web port: " +
		"it starts again at each login. Turn web access on later from the Termote menu."
}

// goosIsWindows is runtime.GOOS == "windows".
var goosIsWindows = runtime.GOOS == "windows"
