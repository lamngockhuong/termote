package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// The Files, Chat and Tasks views of an hc pane, when the terminal's shell is
// not known yet, its folder is not absolute, or the core refuses.

func TestHcAgentPaneDirAndShellLookups(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	if _, _, err := s.m.PaneDir(ctx, "t99"); err != errUnknownPane {
		t.Fatalf("unknown pane: %v", err)
	}
	// A folder that is not absolute is no folder to offer.
	editHcTerm(t, s, "t2", func(h *hcTerminal) { h.Cwd = "relative" })
	if _, _, err := s.m.PaneDir(ctx, "t2"); err != errUnsupported {
		t.Fatalf("relative folder: %v", err)
	}
	// Without its shell's pid there is no agent session to find.
	editHcTerm(t, s, "t2", func(h *hcTerminal) { h.Pid = ptr(0) })
	for _, fresh := range []bool{false, true} {
		if _, ok, err := s.m.agentSession(ctx, "t2", fresh); err != nil || ok {
			t.Fatalf("fresh %v: ok %v err %v", fresh, ok, err)
		}
	}

	// No pid yet: no shell, and it is not the foreground program.
	editHcTerm(t, s, "t2", func(h *hcTerminal) { h.Pid = nil })
	if shell, pid, idle, err := s.m.IdleShell(ctx, "t2"); err != nil || shell != "" || pid != 0 || idle {
		t.Fatalf("no pid: %q %d %v %v", shell, pid, idle, err)
	}
	// A shell whose executable is unknown is named by its foreground program.
	editHcTerm(t, s, "t2", func(h *hcTerminal) {
		h.Pid = ptr(999999999) // no such process
		h.Foreground = &hcForeground{Pid: 5, Name: "vim"}
	})
	if shell, pid, idle, err := s.m.IdleShell(ctx, "t2"); err != nil || shell != "vim" || pid != 999999999 || idle {
		t.Fatalf("named by foreground: %q %d %v %v", shell, pid, idle, err)
	}

	// A core that does not run is not a missing terminal.
	down := newHcMuxDown(t)
	if _, _, _, err := down.IdleShell(ctx, "t1"); err != errHcUnavailable {
		t.Fatalf("core down: %v", err)
	}
}

func TestHcAgentCaptureErrors(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	if _, err := s.m.Capture(ctx, "t99"); err != errUnknownPane {
		t.Fatalf("unknown pane: %v", err)
	}

	// A RESIZE before the first paint is not part of the screen.
	attachTo(s.core, func(core *fakeHcCore, ch uint32) {
		core.frame(ch, hcKindResize, hcSizePayload(80, 24))
		core.send(ch, []byte("x\x1b[?9001"))
	})
	if screen, err := s.m.Capture(ctx, "t2"); err != nil || screen != "x" {
		t.Fatalf("screen %q %v", screen, err)
	}

	// The core ends the attach before its first paint.
	attachTo(s.core, func(core *fakeHcCore, ch uint32) { core.closeChannel(ch, "exited") })
	var closed *hcClosed
	if _, err := s.m.Capture(ctx, "t2"); !errors.As(err, &closed) || !closed.final() {
		t.Fatalf("closed before the paint: %v", err)
	}

	// A first paint that never ends is cut off.
	attachTo(s.core, func(core *fakeHcCore, ch uint32) {
		core.send(ch, bytes.Repeat([]byte("a"), hcCaptureMax+1))
	})
	if _, err := s.m.Capture(ctx, "t2"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("endless paint: %v", err)
	}

	refuseAttach(s.core, "not_found")
	if _, err := s.m.Capture(ctx, "t2"); err != errUnknownPane {
		t.Fatalf("refused attach: %v", err)
	}
	// The state still follows the core, but the client holds no connection.
	dropHcClient(s)
	if _, err := s.m.Capture(ctx, "t2"); err != errHcUnavailable {
		t.Fatalf("no connection: %v", err)
	}
}

// Typing into a pane that is gone fails before anything is sent.
func TestHcAgentTypingIntoAGonePane(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	if err := s.m.Paste(ctx, "t99", "x"); err != errUnknownPane {
		t.Errorf("Paste: %v", err)
	}
	if err := s.m.SendKeySequence(ctx, "t99", []string{"Enter"}); err != errUnknownPane {
		t.Errorf("SendKeySequence: %v", err)
	}
	if err := s.m.Interrupt(ctx, "t99"); err != errUnknownPane {
		t.Errorf("Interrupt: %v", err)
	}
	if err := s.m.TypeLine(ctx, "t99", "ls"); err != errUnknownPane {
		t.Errorf("TypeLine: %v", err)
	}
	if n := len(s.core.callsOf("terminal.attach")); n != 0 {
		t.Errorf("%d attaches for a gone pane", n)
	}
}

// A task tab the core refuses to start, or starts without a local terminal,
// is not reported as made.
func TestHcAgentTaskTabFailures(t *testing.T) {
	s := newHcSim(t)
	ctx := ctx5s(t)
	s.core.handle("terminal.run", func(core *fakeHcCore, id uint64, _ json.RawMessage) {
		core.replyError(id, "conflict", "no room")
	})
	if _, err := s.m.NewTaskTab(ctx, "sp1", "build", "/w"); hcErrorKind(err) != "conflict" {
		t.Fatalf("refused run: %v", err)
	}
	s.core.handle("terminal.run", func(core *fakeHcCore, id uint64, _ json.RawMessage) {
		core.reply(id, map[string]any{"address": "box/t1"})
	})
	if _, err := s.m.NewTaskTab(ctx, "sp1", "build", "/w"); err == nil {
		t.Fatal("a reply without a local terminal was taken")
	}
}

// fakeHcAgents makes the process walk under a terminal's program find
// session (when found) and the agent starting (when starting is not nil),
// and records the pids it walked.
func fakeHcAgents(t *testing.T, session AgentSession, found bool, starting *AgentSession) *[]int {
	t.Helper()
	prev := hcAgentFinders
	t.Cleanup(func() { hcAgentFinders = prev })
	var walked []int
	sessionAt := func(pid int) (AgentSession, bool) {
		walked = append(walked, pid)
		return session, found
	}
	startingAt := func(pid int) (AgentSession, bool) {
		walked = append(walked, pid)
		if starting == nil {
			return AgentSession{}, false
		}
		return *starting, true
	}
	hcAgentFinders.session = func(_ string, pid int) (AgentSession, bool) { return sessionAt(pid) }
	hcAgentFinders.sessionNow = sessionAt
	hcAgentFinders.starting = func(_ string, pid int) (AgentSession, bool) { return startingAt(pid) }
	hcAgentFinders.startingNow = startingAt
	return &walked
}

// Claude Code or Codex starting under the terminal's program, before its
// session is known, is found by the process walk alone (Codex reports no
// 7501 status); a session, no agent or a gone pane is none.
func TestHcStartingAgent(t *testing.T) {
	ctx := ctx5s(t)
	for _, agent := range []string{"claude", "codex"} {
		t.Run(agent, func(t *testing.T) {
			s := newHcSim(t)
			walked := fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: agent, Status: "unknown", Starting: true, PID: 7})
			for _, now := range []bool{false, true} {
				find := s.m.StartingAgent
				if now {
					find = s.m.StartingAgentNow
				}
				got, ok, err := find(ctx, "t2")
				if err != nil || !ok || got.Agent != agent || !got.Starting || got.Target != "t2" || got.PID != 7 {
					t.Fatalf("now %v: %+v %v %v", now, got, ok, err)
				}
			}
			if slices.ContainsFunc(*walked, func(pid int) bool { return pid != 1001 }) {
				t.Errorf("walked %v, want only the terminal's pid 1001", *walked)
			}
		})
	}

	t.Run("a session exists", func(t *testing.T) {
		s := newHcSim(t)
		fakeHcAgents(t, AgentSession{Agent: "claude", ID: testSessionID}, true, &AgentSession{Agent: "claude", Starting: true})
		for _, find := range []func(context.Context, string) (AgentSession, bool, error){s.m.StartingAgent, s.m.StartingAgentNow} {
			if got, ok, err := find(ctx, "t2"); ok || err != nil {
				t.Errorf("starting beside a session: %+v %v %v", got, ok, err)
			}
		}
	})

	t.Run("nothing starting", func(t *testing.T) {
		s := newHcSim(t)
		fakeHcAgents(t, AgentSession{}, false, nil)
		if got, ok, err := s.m.StartingAgentNow(ctx, "t2"); ok || err != nil {
			t.Errorf("none: %+v %v %v", got, ok, err)
		}
	})

	t.Run("no program", func(t *testing.T) {
		s := newHcSim(t)
		walked := fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: "claude", Starting: true})
		editHcTerm(t, s, "t2", func(h *hcTerminal) { h.Pid = nil })
		if got, ok, err := s.m.StartingAgent(ctx, "t2"); ok || err != nil || len(*walked) != 0 {
			t.Errorf("no pid: %+v %v %v walked %v", got, ok, err, *walked)
		}
	})

	t.Run("a gone pane", func(t *testing.T) {
		s := newHcSim(t)
		fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: "claude", Starting: true})
		if _, ok, err := s.m.StartingAgentNow(ctx, "t99"); ok || err != errUnknownPane {
			t.Errorf("gone pane: %v %v", ok, err)
		}
		if _, ok, err := s.m.StartingAgent(ctx, "bad id"); ok || err == nil {
			t.Errorf("bad id: %v %v", ok, err)
		}
	})
}

// An agent start on hc whose agent shows its trust dialog is blocked, not
// ready; another agent kind starting there has exited; the Chat view shows
// the trust card.
func TestHcAgentStartStateTrustDialog(t *testing.T) {
	trust := fixtureScreen(t, "2.1.332-trust-folder")
	for _, c := range []struct {
		name, kind, agent, screen, state string
	}{
		{"trust dialog", "claude", "claude", trust, startBlocked},
		{"trust dialog 2.1.341", "claude", "claude", fixtureScreen(t, "2.1.341-trust-folder"), startBlocked},
		{"trust dialog 2.1.355", "claude", "claude", fixtureScreen(t, "2.1.355-trust-folder"), startBlocked},
		// Bypass Permissions mode, never accepted: the user answers it.
		{"bypass dialog 2.1.346", "claude", "claude", fixtureScreen(t, "2.1.346-bypass-80"), startBlocked},
		{"codex folder access", "codex", "codex", codexCapture(t, "0.172.0-folder-access"), startBlocked},
		{"loading", "claude", "claude", "", startReady},
		{"another agent starting", "claude", "codex", trust, startExited},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newHcSim(t)
			setShellStartProc(t, c.agent)
			fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: c.agent, Status: "unknown", Starting: true, PID: 7})
			attachTo(s.core, func(core *fakeHcCore, ch uint32) { core.send(ch, []byte(c.screen+"\x1b[?9001")) })
			got, err := shellStarter{tm: s.m, wr: s.m}.AgentStartState(ctx5s(t), "t2", "", c.kind, time.Second)
			if err != nil || got != c.state {
				t.Errorf("state = %q %v, want %s", got, err, c.state)
			}
		})
	}

	t.Run("prompt route", func(t *testing.T) {
		s := newHcSim(t)
		fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: "claude", Status: "unknown", Starting: true, PID: 7, ProcStart: "1"})
		attachTo(s.core, func(core *fakeHcCore, ch uint32) { core.send(ch, []byte(trust+"\x1b[?9001")) })
		mux := http.NewServeMux()
		registerMuxRoutes(mux, s.m, newStreamTokenStore(), nil, nil)
		p := getPrompt(t, mux, "t2")
		if p == nil || p["kind"] != "trust" || p["promptId"] == nil {
			t.Fatalf("prompt = %v", p)
		}
	})
}

// An agent starting with no 7501 status (Codex reports none) is in the
// snapshot, as on tmux, so its trust dialog can be answered; a terminal that
// reports a status keeps it, and nothing starting is no agent.
func TestHcSnapshotStartingAgent(t *testing.T) {
	ctx := ctx5s(t)
	agentOf := func(snap Snapshot, id string) *AgentInfo {
		for _, g := range snap.Groups {
			for _, tab := range g.Tabs {
				for _, p := range tab.Panes {
					if p.ID == id {
						return p.Agent
					}
				}
			}
		}
		t.Fatalf("no pane %s", id)
		return nil
	}
	s := newHcSim(t)
	walked := fakeHcAgents(t, AgentSession{}, false, &AgentSession{Agent: "codex", Status: "unknown", Starting: true})
	s.emit("t1", "status", map[string]any{"status": map[string]any{"app": "claude-code", "state": "idle"}})
	waitFor(t, func() bool {
		tm, ok := s.m.state.terminal("t1")
		return ok && tm.Status != nil
	})
	snap, err := s.m.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a := agentOf(snap, "t2"); a == nil || a.Name != "codex" || a.Status != "unknown" {
		t.Errorf("t2: %+v", a)
	}
	if a := agentOf(snap, "t1"); a == nil || a.Name != "claude" || a.Status != "idle" {
		t.Errorf("t1 keeps its report: %+v", a)
	}
	if slices.Contains(*walked, 1000) {
		t.Errorf("walked t1, which reports a status: %v", *walked)
	}

	fakeHcAgents(t, AgentSession{}, false, nil)
	if snap, err = s.m.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if a := agentOf(snap, "t2"); a != nil {
		t.Errorf("nothing starting: %+v", a)
	}
}
