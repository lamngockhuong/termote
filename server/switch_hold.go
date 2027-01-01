package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// While `termote backend switch` takes agents along, nothing else may start a
// job, run a check, deliver an answer or write to an agent that moves. The
// server restarts on the way, so this is a file (<stateDir>/<switchHoldFile>,
// 0600) of the command: it names the command's process, and counts only while
// that very process runs, so a command that dies holds nothing.

const switchHoldFile = "backend-switch-hold.json"

// switchHoldMost is how long one counts at most.
const switchHoldMost = 30 * time.Minute

type switchHold struct {
	PID   int       `json:"pid"`
	Start string    `json:"start"`
	At    time.Time `json:"at"`
	// Panes are the panes that move, in both backends; none: they are being
	// chosen, and it may be any.
	Panes []string `json:"panes,omitempty"`
}

var errAgentsMoving = &codedError{"agents_moving",
	"this agent moves to another terminal backend now (termote backend switch); try again in a moment", http.StatusConflict}

// readSwitchHold is the hold kept in dir, nil when there is none or its
// command is gone.
func readSwitchHold(dir string) *switchHold {
	if dir == "" {
		return nil
	}
	b, err := readStateFile(filepath.Join(dir, switchHoldFile))
	if err != nil {
		return nil
	}
	var h switchHold
	if json.Unmarshal(b, &h) != nil || h.PID <= 0 || h.Start == "" || time.Since(h.At) > switchHoldMost {
		return nil
	}
	if start, ok := procStartTime(h.PID); !ok || start != h.Start {
		return nil
	}
	return &h
}

func (h *switchHold) covers(pane string) bool {
	return h != nil && (len(h.Panes) == 0 || slices.Contains(h.Panes, pane))
}

// switching is the hold that counts now, nil for none.
func (a *agentAPI) switching() *switchHold { return readSwitchHold(a.holdDir) }

// holdForSwitch refuses, while agents move, what would write to one of them,
// start an agent, or finish a job.
func (a *agentAPI) holdForSwitch(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && a.holdDir != "" {
			if all, pane := heldRequest(r); all || pane != "" {
				if h := a.switching(); h != nil && (all || h.covers(pane)) {
					writeCoded(w, errAgentsMoving)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// heldRequest is what r writes to: a pane, or all for a start or a finish.
func heldRequest(r *http.Request) (all bool, pane string) {
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/mux/jobs/"); ok {
		_, op, _ := strings.Cut(rest, "/")
		return op == "run/start" || op == "finish" || op == "finish/user", ""
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/mux/panes/")
	if !ok {
		return false, ""
	}
	for _, op := range []string{"/agent/start", "/agent/message", "/agent/interrupt", "/agent/submit-draft", "/agent/answer", "/agent/resume", "/keys", "/tasks/run"} {
		if id, ok := strings.CutSuffix(rest, op); ok {
			return op == "/agent/start", id
		}
	}
	return false, ""
}
