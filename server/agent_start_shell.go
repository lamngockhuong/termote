package main

import (
	"context"
	"errors"
	"strings"
	"time"
)

// shellStarter starts an agent on a backend without Herdr's agent.start
// (tmux, Zellij, herdr-core): it types the agent's command line into the
// pane's shell, as resumeHere types a resume line, and follows the start by
// pane id from what the Chat view already reads (the agent process under the
// pane's shell, its session file or rollout). There is no alias: the name it
// returns only tells this server's starts apart.
type shellStarter struct {
	tm taskMux
	wr agentWriter
	// typing runs when nothing is left to refuse, right before the line is
	// typed; its error types nothing and is returned. nil for none.
	typing func() error
}

// shellStarterOf is m's shellStarter when it runs tasks (not psmux) and can
// find an agent under a pane's shell.
func shellStarterOf(m Mux) (shellStarter, bool) {
	tm, ok := m.(taskMux)
	if !ok || isPsmux(m) {
		return shellStarter{}, false
	}
	wr, ok := m.(agentWriter)
	return shellStarter{tm: tm, wr: wr}, ok
}

// canShellStart is what the Caps of a backend with a shellStarter offer: a
// start where the agent is found under a pane's shell (agentProcSupported),
// Codex too where it has a Chat view.
func canShellStart() (start, codex bool) {
	return agentProcSupported, agentProcSupported && agentStartKind("codex")
}

// requirePane checks that the pane exists through its shell.
func (s shellStarter) requirePane(ctx context.Context, id string) (Size, error) {
	_, _, _, err := s.tm.IdleShell(ctx, id)
	if errors.Is(err, errTaskTargetGone) {
		return Size{}, errStartNotFound
	}
	return Size{}, err
}

// StartAgent waits for a shell still starting, clears the input line with
// C-c (half-typed text, a continuation prompt, a heredoc or a read would
// otherwise take the command), checks the shell again and types the
// command line, its arguments quoted for the shell. Nothing is typed into a
// busy pane or a shell whose quoting is not known, and nothing at all is
// sent for a prompt to a shell that cannot read it from a file (pwsh). The
// prompt itself is never typed: it goes to a file (writeStartPrompt) that
// the line reads back, kept startPromptKeep once the line is typed. A
// newTab pane gets no C-c (its shell may still run its rc files): the line
// is typed once its prompt shows and its text stopped changing.
func (s shellStarter) StartAgent(ctx context.Context, paneID, kind string, args []string, prompt string, newTab bool) (name string, err error) {
	return s.startWith(ctx, paneID, kind, args, prompt, "", newTab)
}

// startWith is StartAgent with system, text the agent takes as its system
// instructions (agentSystemFlag), "" for none. It goes to a file as a prompt
// does and is refused (errStartPromptShell) where a prompt is: the caller
// starts the agent without it then.
func (s shellStarter) startWith(ctx context.Context, paneID, kind string, args []string, prompt, system string, newTab bool) (name string, err error) {
	var systemText string
	if system != "" {
		var ok bool
		if systemText, ok = systemFileText(kind, system); !ok {
			return "", errStartPromptShell
		}
	}
	// A shell whose quoting is not known gets nothing, not even the C-c.
	var shell string
	if newTab {
		shell, err = waitNewTabShell(ctx, s.tm, paneID)
	} else {
		shell, err = s.waitIdle(ctx, paneID)
	}
	if err != nil {
		return "", err
	}
	if err := startShellOK(shell, prompt+systemText); err != nil {
		return "", err
	}
	typing := false
	// Once typing began, part of the line may wait in the shell's input even
	// when the call failed: a file is kept for it.
	keep := func(path string) {
		if typing {
			time.AfterFunc(startPromptKeep, func() { removeStartPrompt(path) })
		} else {
			removeStartPrompt(path) // nothing of the line was typed
		}
	}
	files := startFiles{}
	if prompt != "" {
		if files.prompt, err = writeStartPrompt(prompt); err != nil {
			return "", err
		}
		defer func() { keep(files.prompt) }()
	}
	if systemText != "" {
		if files.system, err = writeStartPrompt(systemText); err != nil {
			return "", err
		}
		defer func() { keep(files.system) }()
	}
	if !newTab {
		if err := callStep(ctx, func(ctx context.Context) error { return s.tm.Interrupt(ctx, paneID) }); err != nil {
			return "", startStepError(err)
		}
		if err := taskSleep(ctx, agentStartClearWait); err != nil {
			return "", err
		}
		if shell, err = s.waitIdle(ctx, paneID); err != nil {
			return "", err
		}
		if err := startShellOK(shell, prompt+systemText); err != nil {
			return "", err
		}
	}
	line := agentStartLine(resumeShellKind(shell), kind, args, files)
	if s.typing != nil {
		if err := s.typing(); err != nil {
			return "", err
		}
	}
	name = agentStartName(kind)
	typing = true
	err = callStep(ctx, func(ctx context.Context) error { return s.tm.TypeLine(ctx, paneID, line) })
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return name, errStartUnknown // part of the line may have been typed
	}
	return name, startStepError(err)
}

// startShellOK refuses a shell whose quoting is not known, and for a prompt
// pwsh and any shell on Windows: pwsh has no substitution that hands a
// native program the file's text as one argument whatever it holds, and on
// Windows an agent installed by npm is a .cmd shim that cmd.exe reparses,
// from Git Bash too.
func startShellOK(shell, prompt string) error {
	switch sh := resumeShellKind(shell); {
	case sh == "":
		return errTaskShell
	case prompt != "" && (startPromptGOOS == "windows" || sh != shellPOSIX && sh != shellFish):
		return errStartPromptShell
	}
	return nil
}

// startFiles are the files a start's line reads back, "" for none: the
// prompt, and the system instructions' argument (systemFileText).
type startFiles struct {
	prompt, system string
}

// agentStartLine is the command line that starts kind: its program, then
// each argument quoted for the shell (the server's own, never a client's),
// then, for system instructions, the flag and the word that reads its
// argument from its file, then, for a prompt, the words that read it.
func agentStartLine(shell, kind string, args []string, files startFiles) string {
	words := []string{kind}
	for _, a := range args {
		words = append(words, shellQuote(shell, a))
	}
	if flag, ok := agentSystemFlag[kind]; ok && files.system != "" {
		words = append(words, shellQuote(shell, flag), promptSubstitution(shell, files.system))
	}
	if files.prompt != "" {
		words = append(words, agentPromptWords(shell, kind, files.prompt)...)
	}
	return strings.Join(words, " ")
}

// waitIdle reads the pane's shell, again every agentStartIdlePoll for up to
// agentStartIdleWait while it is busy; errStartPaneBusy when it stays so.
func (s shellStarter) waitIdle(ctx context.Context, paneID string) (string, error) {
	deadline := time.Now().Add(agentStartIdleWait)
	for {
		var shell string
		var idle bool
		err := callStep(ctx, func(ctx context.Context) (err error) {
			shell, _, idle, err = s.tm.IdleShell(ctx, paneID)
			return err
		})
		switch {
		case err != nil:
			return "", startStepError(err)
		case idle:
			return shell, nil
		case !time.Now().Add(agentStartIdlePoll).Before(deadline):
			return "", errStartPaneBusy
		}
		if err := taskSleep(ctx, agentStartIdlePoll); err != nil {
			return "", err
		}
	}
}

// waitNewTabShell waits for the shell of a tab the client just made, as a
// task's new tab is waited for (waitTaskShell with settle): idle, its
// prompt drawn and its text unchanged between two reads, up to
// taskNewShellWait; errStartPaneBusy when it never is. A backend that
// cannot read the pane's text (an older Herdr's pane.read) gets the idle
// check alone, still without the C-c. Each backend call gets its own
// agentStartCallTimeout, as every call of a start does.
func waitNewTabShell(ctx context.Context, tm taskMux, paneID string) (string, error) {
	tm = stepTaskMux{tm}
	shell, _, err := waitTaskShell(ctx, tm, paneID, true)
	if errors.Is(err, errUnsupported) {
		shell, _, err = waitTaskShell(ctx, tm, paneID, false)
	}
	if errors.Is(err, errTaskShellBusy) {
		return "", errStartPaneBusy
	}
	return shell, startStepError(err)
}

// stepTaskMux runs the reads waitTaskShell makes through callStep.
type stepTaskMux struct{ taskMux }

func (s stepTaskMux) IdleShell(ctx context.Context, target string) (shell string, pid int, idle bool, err error) {
	err = callStep(ctx, func(ctx context.Context) (err error) {
		shell, pid, idle, err = s.taskMux.IdleShell(ctx, target)
		return err
	})
	return shell, pid, idle, err
}

func (s stepTaskMux) ReadTaskText(ctx context.Context, target string, lines int) (text string, err error) {
	err = callStep(ctx, func(ctx context.Context) (err error) {
		text, err = s.taskMux.ReadTaskText(ctx, target, lines)
		return err
	})
	return text, err
}

// startStepError maps a gone pane to not_found.
func startStepError(err error) error {
	if errors.Is(err, errTaskTargetGone) {
		return errStartNotFound
	}
	return err
}

// shellStartProc names the agent running in the foreground under rootPID, a
// fresh walk: Codex has no session to read before its first message, and
// Claude Code none before it writes its session file. Tests replace it.
var shellStartProc = func(rootPID int) (string, bool) {
	if rootPID <= 0 || !agentProcSupported {
		return "", false
	}
	children, err := procChildrenFunc()
	if err != nil {
		return "", false
	}
	p, ok := walkForClaude(rootPID, children)
	if !ok || !procForeground(p.pid) {
		return "", false
	}
	return p.agent, true
}

// AgentStartState reads the pane as it is now: the agent started is ready
// once its process runs there in the foreground, blocked when its status
// says so or, before it has a session, it shows its trust dialog; the pane showing only its shell again agentStartSettle after the
// line was typed, with no agent seen, or another agent there, is exited.
// Each read gets its own agentStartCallTimeout.
func (s shellStarter) AgentStartState(ctx context.Context, paneID, _, kind string, elapsed time.Duration) (string, error) {
	var sess AgentSession
	var found bool
	err := callStep(ctx, func(ctx context.Context) (err error) {
		sess, found, err = s.wr.AgentSessionNow(ctx, paneID)
		return err
	})
	if paneMissing(err) || errors.Is(err, errTaskTargetGone) {
		return startExited, nil
	}
	if err != nil {
		return "", err
	}
	switch {
	case found && sess.Agent != kind:
		return startExited, nil
	case found && sess.Status == "blocked":
		return startBlocked, nil
	case found:
		return startReady, nil
	}
	// Its trust dialog at start, before it has a session: it asks the user
	// (answered from the Chat), it is not ready.
	if s.trustWaits(ctx, paneID, kind) {
		return startBlocked, nil
	}
	var pid int
	var idle bool
	err = callStep(ctx, func(ctx context.Context) (err error) {
		_, pid, idle, err = s.tm.IdleShell(ctx, paneID)
		return err
	})
	if paneMissing(err) || errors.Is(err, errTaskTargetGone) {
		return startExited, nil
	}
	if err != nil {
		return "", err
	}
	if agent, ok := shellStartProc(pid); ok {
		if agent != kind {
			return startExited, nil
		}
		return startReady, nil
	}
	if idle && elapsed >= agentStartSettle {
		return startExited, nil
	}
	return startStarting, nil
}

// trustWaits: the agent of kind starting in the pane (no session yet) shows
// its trust dialog at start.
func (s shellStarter) trustWaits(ctx context.Context, paneID, kind string) bool {
	sl, ok := s.wr.(startingAgentLocator)
	if !ok {
		return false
	}
	var st AgentSession
	var starting bool
	if err := callStep(ctx, func(ctx context.Context) (err error) {
		st, starting, err = sl.StartingAgentNow(ctx, paneID)
		return err
	}); err != nil || !starting || st.Agent != kind {
		return false
	}
	var screen string
	if err := callStep(ctx, func(ctx context.Context) (err error) {
		screen, err = s.wr.Capture(ctx, st.Target)
		return err
	}); err != nil {
		return false
	}
	p := readAgentScreen(kind, screen).prompt
	return p != nil && p.Kind == "trust"
}

// callStep runs one backend call of a start with its own timeout. A call
// cut short reports the context's error, whatever the backend made of it (a
// killed tmux is an exit error).
func callStep(ctx context.Context, call func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, agentStartCallTimeout)
	defer cancel()
	err := call(ctx)
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
