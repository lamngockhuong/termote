package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Skills: Settings > Skills shows, for Claude Code and Codex on the target,
// whether the orchestrator skill Termote carries is installed, and installs
// or removes it, with the target's own CLI: `termote skills status --json`,
// `termote skills install|uninstall --agent=<claude|codex>`. The skill goes
// only into a directory Termote writes (marked as its own); uninstall
// removes nothing else (server/cli_skills.go).
//
//   - GET /desktop/skills: the status.
//   - POST /desktop/skills {agent, action}: action install or uninstall, then
//     the status again.

const skillsTimeout = 30 * time.Second

var errSkillsOld = phoneErr(http.StatusUpgradeRequired, "old", "this Termote is too old to install its skill from the app; update it, then try again")

// SkillAgent is one agent's line of the status.
type SkillAgent struct {
	Agent string `json:"agent"`
	// Configured: the agent is set up on the target (its config dir).
	Configured bool `json:"configured"`
	Installed  bool `json:"installed"`
	// Foreign: a directory of the skill's name Termote did not write.
	Foreign bool   `json:"foreign"`
	Version string `json:"version,omitempty"`
	// Current: the installed skill is this Termote's.
	Current bool `json:"current"`
	// Plugin: the Termote plugin, which carries the same skill, is
	// installed for the agent too.
	Plugin bool   `json:"plugin"`
	Path   string `json:"path"`
}

// SkillsStatus is what the skill routes answer.
type SkillsStatus struct {
	Version string       `json:"version"`
	Agents  []SkillAgent `json:"agents"`
}

// SkillsRequest is what POST /desktop/skills takes.
type SkillsRequest struct {
	Agent  string `json:"agent"`
	Action string `json:"action"`
}

// Skills reads and changes the targets' skill.
type Skills struct{ Run Runner }

// NewSkills returns the skills of the targets, run with their CLI.
func NewSkills() *Skills { return &Skills{Run: RunCommand} }

func (s *Skills) run(ctx context.Context, t Target, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), skillsTimeout)
	defer cancel()
	out, err := s.Run(ctx, t.Command(args...))
	var ce *CommandError
	if errors.As(err, &ce) && strings.Contains(ce.Message, "unknown command: skills") {
		return nil, errSkillsOld
	}
	return out, err
}

// Status reads t's skill status.
func (s *Skills) Status(ctx context.Context, t Target) (SkillsStatus, error) {
	out, err := s.run(ctx, t, "skills", "status", "--json")
	if err != nil {
		if errors.Is(err, errSkillsOld) {
			return SkillsStatus{}, err
		}
		return SkillsStatus{}, cliRefusal(err)
	}
	var st SkillsStatus
	if json.Unmarshal(out, &st) != nil {
		return SkillsStatus{}, errors.New("termote gave no answer to read")
	}
	known := st.Agents[:0]
	for _, a := range st.Agents {
		if a.Agent == "claude" || a.Agent == "codex" {
			known = append(known, a)
		}
	}
	st.Agents = known
	return st, nil
}

// Change installs or removes the skill of one agent on t, then reads the
// status again.
func (s *Skills) Change(ctx context.Context, t Target, r SkillsRequest) (SkillsStatus, error) {
	if r.Agent != "claude" && r.Agent != "codex" || r.Action != "install" && r.Action != "uninstall" {
		return SkillsStatus{}, phoneErr(http.StatusBadRequest, "bad_request", "agent: claude or codex; action: install or uninstall")
	}
	if _, err := s.run(ctx, t, "skills", r.Action, "--agent="+r.Agent); err != nil {
		if errors.Is(err, errSkillsOld) {
			return SkillsStatus{}, err
		}
		return SkillsStatus{}, cliRefusal(err)
	}
	return s.Status(ctx, t)
}
